// Package cgroupinfo reports the resource limits a Linux process actually
// gets from its control groups: CPU quota and cpuset, memory and swap
// limits, PID limits, I/O limits, current usage and pressure (PSI).
//
// Limits set on ancestor cgroups apply too, so every limit is the minimum
// over the process's cgroup and all of its ancestors up to the mount root,
// together with the cgroup that sets it.
//
// All paths are read below a configurable root directory, which makes the
// package testable with fixture trees and usable on mounted host images.
package cgroupinfo

import (
	"bufio"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Options select what to inspect.
type Options struct {
	// Root is prefixed to every path ("/" by default).
	Root string
	// PID is the process to inspect; 0 or negative means "self".
	PID int
}

// Limit is a numeric limit that may be unlimited.
type Limit struct {
	// Value is the limit; meaningless when Unlimited is true.
	Value uint64 `json:"value"`
	// Unlimited is true when no cgroup on the path sets a limit.
	Unlimited bool `json:"unlimited"`
	// Source is the cgroup path that sets the effective limit.
	Source string `json:"source,omitempty"`
}

// CPU describes CPU limits and usage.
type CPU struct {
	// Cores is the CPU bandwidth limit (quota / period) in CPUs, 0 when
	// unlimited.
	Cores float64 `json:"cores"`
	// Quota and Period are in microseconds; Quota is 0 when unlimited.
	QuotaUsec  uint64 `json:"quota_usec"`
	PeriodUsec uint64 `json:"period_usec"`
	// QuotaSource is the cgroup that sets the effective quota.
	QuotaSource string `json:"quota_source,omitempty"`
	// Cpuset is the list of CPUs the process may run on, e.g. "0-3,8".
	Cpuset string `json:"cpuset,omitempty"`
	// CpusetCount is the number of CPUs in Cpuset.
	CpusetCount int `json:"cpuset_count"`
	// Weight is cpu.weight (v2) or cpu.shares (v1).
	Weight uint64 `json:"weight,omitempty"`
	// Effective is min(Cores, CpusetCount, host CPUs).
	Effective float64 `json:"effective_cpus"`
	// UsageUsec, Throttled and ThrottledUsec come from cpu.stat.
	UsageUsec     uint64 `json:"usage_usec"`
	NrPeriods     uint64 `json:"nr_periods"`
	NrThrottled   uint64 `json:"nr_throttled"`
	ThrottledUsec uint64 `json:"throttled_usec"`
}

// Memory describes memory limits and usage in bytes.
type Memory struct {
	Max     Limit  `json:"max"`
	High    Limit  `json:"high"`
	SwapMax Limit  `json:"swap_max"`
	Current uint64 `json:"current"`
	Peak    uint64 `json:"peak,omitempty"`
	Swap    uint64 `json:"swap_current,omitempty"`
	// Events from memory.events (v2): oom, oom_kill, max, high.
	Events map[string]uint64 `json:"events,omitempty"`
	// Host is MemTotal from /proc/meminfo.
	Host uint64 `json:"host"`
}

// IOLimit is one io.max line.
type IOLimit struct {
	Device string            `json:"device"`
	Limits map[string]string `json:"limits"`
	Source string            `json:"source"`
}

// Pressure holds one PSI line ("some" or "full").
type Pressure struct {
	Avg10  float64 `json:"avg10"`
	Avg60  float64 `json:"avg60"`
	Avg300 float64 `json:"avg300"`
	// Total stall time in microseconds.
	Total uint64 `json:"total"`
}

// Info is the full report.
type Info struct {
	PID int `json:"pid"`
	// Version is 2 for the unified hierarchy, 1 for legacy hierarchies.
	Version int `json:"version"`
	// Path is the cgroup path of the process (from /proc/PID/cgroup).
	Path string `json:"path"`
	// Dir is the directory the values were read from.
	Dir      string    `json:"dir"`
	HostCPUs int       `json:"host_cpus"`
	CPU      CPU       `json:"cpu"`
	Memory   Memory    `json:"memory"`
	PidsMax  Limit     `json:"pids_max"`
	PidsCur  uint64    `json:"pids_current"`
	IO       []IOLimit `json:"io,omitempty"`
	// Pressure maps "cpu", "memory", "io" to "some"/"full" lines.
	Pressure map[string]map[string]Pressure `json:"pressure,omitempty"`
	// Warnings lists values that could not be read.
	Warnings []string `json:"warnings,omitempty"`
}

// ErrNoCgroup is returned when no cgroup information is found.
var ErrNoCgroup = errors.New("no cgroup information found (not Linux, or /proc not mounted?)")

// mount is a cgroup filesystem mount from mountinfo.
type mount struct {
	root, point, fstype string
	controllers         []string
}

type reader struct {
	root     string
	warnings []string
}

func (r *reader) path(p string) string {
	return filepath.Join(r.root, filepath.FromSlash(p))
}

func (r *reader) read(p string) (string, bool) {
	b, err := os.ReadFile(p)
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(b)), true
}

// Read inspects the cgroups of a process.
func Read(opts Options) (*Info, error) {
	if opts.Root == "" {
		opts.Root = "/"
	}
	r := &reader{root: opts.Root}
	pidDir := "self"
	if opts.PID > 0 {
		pidDir = strconv.Itoa(opts.PID)
	}
	cgFile, ok := r.read(r.path("/proc/" + pidDir + "/cgroup"))
	if !ok {
		return nil, ErrNoCgroup
	}
	mounts := r.mounts("/proc/" + pidDir + "/mountinfo")
	info := &Info{PID: opts.PID, HostCPUs: r.hostCPUs()}
	info.Memory.Host = r.hostMemory()

	v2Path, v1Paths := parseProcCgroup(cgFile)
	var v2Mount *mount
	for i := range mounts {
		if mounts[i].fstype == "cgroup2" {
			v2Mount = &mounts[i]
			break
		}
	}
	// Pure v2, or hybrid systems where v2 carries the controllers.
	useV2 := v2Path != "" && (len(v1Paths) == 0 || v2Mount != nil && r.hasControllers(v2Mount, v2Path))
	switch {
	case useV2:
		if v2Mount == nil {
			v2Mount = &mount{root: "/", point: "/sys/fs/cgroup", fstype: "cgroup2"}
		}
		info.Version = 2
		info.Path = v2Path
		r.readV2(info, v2Mount, v2Path)
	case len(v1Paths) > 0:
		info.Version = 1
		r.readV1(info, mounts, v1Paths)
	default:
		return nil, ErrNoCgroup
	}
	finish(info)
	info.Warnings = r.warnings
	return info, nil
}

// parseProcCgroup splits /proc/PID/cgroup into the v2 path and v1
// controller paths.
func parseProcCgroup(s string) (string, map[string]string) {
	v2 := ""
	v1 := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), ":", 3)
		if len(parts) != 3 {
			continue
		}
		if parts[0] == "0" && parts[1] == "" {
			v2 = parts[2]
			continue
		}
		for _, c := range strings.Split(parts[1], ",") {
			c = strings.TrimPrefix(c, "name=")
			if c != "" {
				v1[c] = parts[2]
			}
		}
	}
	return v2, v1
}

func (r *reader) mounts(p string) []mount {
	f, err := os.Open(r.path(p))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []mount
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		// id parent major:minor root mountpoint options [optional...] - fstype source superoptions
		fields := strings.Fields(sc.Text())
		sep := -1
		for i, f := range fields {
			if f == "-" {
				sep = i
				break
			}
		}
		if sep < 5 || sep+3 > len(fields) {
			continue
		}
		fstype := fields[sep+1]
		if fstype != "cgroup" && fstype != "cgroup2" {
			continue
		}
		m := mount{root: unescape(fields[3]), point: unescape(fields[4]), fstype: fstype}
		if fstype == "cgroup" {
			for _, o := range strings.Split(fields[sep+3], ",") {
				m.controllers = append(m.controllers, strings.TrimPrefix(o, "name="))
			}
		}
		out = append(out, m)
	}
	return out
}

// unescape decodes the octal escapes (\040 etc.) used in mountinfo.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// chain returns the directories from the process's cgroup up to the mount
// root, leaf first, with their cgroup paths.
func (r *reader) chain(m *mount, cgPath string) (dirs, paths []string) {
	rel := cgPath
	if m.root != "/" && m.root != "" {
		// Inside a cgroup namespace the mount root is a prefix of nothing;
		// on the host the path starts with the mount root.
		rel = strings.TrimPrefix(cgPath, m.root)
	}
	rel = path.Clean("/" + rel)
	for {
		dirs = append(dirs, r.path(path.Join(m.point, rel)))
		paths = append(paths, rel)
		if rel == "/" {
			return dirs, paths
		}
		rel = path.Dir(rel)
	}
}

func (r *reader) hasControllers(m *mount, cgPath string) bool {
	dirs, _ := r.chain(m, cgPath)
	s, ok := r.read(filepath.Join(dirs[len(dirs)-1], "cgroup.controllers"))
	return ok && s != ""
}

func (r *reader) hostCPUs() int {
	s, ok := r.read(r.path("/sys/devices/system/cpu/online"))
	if !ok {
		return 0
	}
	return countCPUs(s)
}

func (r *reader) hostMemory() uint64 {
	s, ok := r.read(r.path("/proc/meminfo"))
	if !ok {
		return 0
	}
	for _, line := range strings.Split(s, "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			f := strings.Fields(line)
			if len(f) >= 2 {
				kb, _ := strconv.ParseUint(f[1], 10, 64)
				return kb * 1024
			}
		}
	}
	return 0
}

// countCPUs counts the CPUs in a list such as "0-3,8,10-11".
func countCPUs(list string) int {
	n := 0
	for _, part := range strings.Split(strings.TrimSpace(list), ",") {
		if part == "" {
			continue
		}
		lo, hi, isRange := strings.Cut(part, "-")
		a, err1 := strconv.Atoi(lo)
		if !isRange {
			if err1 == nil {
				n++
			}
			continue
		}
		b, err2 := strconv.Atoi(hi)
		if err1 == nil && err2 == nil && b >= a {
			n += b - a + 1
		}
	}
	return n
}

func parseUint(s string) (uint64, bool) {
	v, err := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	return v, err == nil
}

// minLimit walks the chain and returns the smallest limit read by get.
func minLimit(dirs, paths []string, get func(dir string) (uint64, bool)) Limit {
	best := Limit{Unlimited: true}
	for i, d := range dirs {
		if v, ok := get(d); ok && (best.Unlimited || v < best.Value) {
			best = Limit{Value: v, Source: paths[i]}
		}
	}
	return best
}

// keyed parses "key value" lines (cpu.stat, memory.events, memory.stat).
func keyed(s string) map[string]uint64 {
	out := map[string]uint64{}
	for _, line := range strings.Split(s, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 {
			if v, ok := parseUint(f[1]); ok {
				out[f[0]] = v
			}
		}
	}
	return out
}

func parsePressure(s string) map[string]Pressure {
	out := map[string]Pressure{}
	for _, line := range strings.Split(s, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 {
			continue
		}
		var p Pressure
		for _, kv := range f[1:] {
			k, v, _ := strings.Cut(kv, "=")
			switch k {
			case "avg10":
				p.Avg10, _ = strconv.ParseFloat(v, 64)
			case "avg60":
				p.Avg60, _ = strconv.ParseFloat(v, 64)
			case "avg300":
				p.Avg300, _ = strconv.ParseFloat(v, 64)
			case "total":
				p.Total, _ = strconv.ParseUint(v, 10, 64)
			}
		}
		out[f[0]] = p
	}
	return out
}

func finish(info *Info) {
	c := &info.CPU
	eff := float64(info.HostCPUs)
	if c.CpusetCount > 0 && (eff == 0 || float64(c.CpusetCount) < eff) {
		eff = float64(c.CpusetCount)
	}
	if c.Cores > 0 && (eff == 0 || c.Cores < eff) {
		eff = c.Cores
	}
	c.Effective = math.Round(eff*100) / 100
}

// SuggestedWorkers is a sensible default for thread or worker pools:
// the effective CPU count rounded down, at least 1.
func (i *Info) SuggestedWorkers() int {
	n := int(math.Floor(i.CPU.Effective))
	if n < 1 {
		return 1
	}
	return n
}

func (r *reader) warnf(format string, a ...any) {
	r.warnings = append(r.warnings, fmt.Sprintf(format, a...))
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
