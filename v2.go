package cgroupinfo

import (
	"path/filepath"
	"strings"
)

func (r *reader) readV2(info *Info, m *mount, cgPath string) {
	dirs, paths := r.chain(m, cgPath)
	leaf := dirs[0]
	info.Dir = leaf
	file := func(dir, name string) (string, bool) { return r.read(filepath.Join(dir, name)) }
	limitFile := func(name string) func(string) (uint64, bool) {
		return func(dir string) (uint64, bool) {
			s, ok := file(dir, name)
			if !ok || s == "max" {
				return 0, false
			}
			return parseUint(s)
		}
	}
	if _, ok := file(leaf, "cgroup.controllers"); !ok {
		r.warnf("%s: cgroup directory not readable", leaf)
	}

	// CPU: the smallest quota/period ratio on the path wins.
	c := &info.CPU
	for i, d := range dirs {
		s, ok := file(d, "cpu.max")
		if !ok {
			continue
		}
		f := strings.Fields(s)
		if len(f) != 2 || f[0] == "max" {
			continue
		}
		quota, ok1 := parseUint(f[0])
		period, ok2 := parseUint(f[1])
		if !ok1 || !ok2 || period == 0 {
			continue
		}
		cores := float64(quota) / float64(period)
		if c.Cores == 0 || cores < c.Cores {
			c.Cores, c.QuotaUsec, c.PeriodUsec, c.QuotaSource = cores, quota, period, paths[i]
		}
	}
	if s, ok := file(leaf, "cpuset.cpus.effective"); ok && s != "" {
		c.Cpuset, c.CpusetCount = s, countCPUs(s)
	}
	if s, ok := file(leaf, "cpu.weight"); ok {
		c.Weight, _ = parseUint(s)
	}
	if s, ok := file(leaf, "cpu.stat"); ok {
		st := keyed(s)
		c.UsageUsec, c.NrPeriods, c.NrThrottled, c.ThrottledUsec =
			st["usage_usec"], st["nr_periods"], st["nr_throttled"], st["throttled_usec"]
	}

	mem := &info.Memory
	mem.Max = minLimit(dirs, paths, limitFile("memory.max"))
	mem.High = minLimit(dirs, paths, limitFile("memory.high"))
	mem.SwapMax = minLimit(dirs, paths, limitFile("memory.swap.max"))
	if s, ok := file(leaf, "memory.current"); ok {
		mem.Current, _ = parseUint(s)
	}
	if s, ok := file(leaf, "memory.peak"); ok {
		mem.Peak, _ = parseUint(s)
	}
	if s, ok := file(leaf, "memory.swap.current"); ok {
		mem.Swap, _ = parseUint(s)
	}
	if s, ok := file(leaf, "memory.events"); ok {
		mem.Events = keyed(s)
	}

	info.PidsMax = minLimit(dirs, paths, limitFile("pids.max"))
	if s, ok := file(leaf, "pids.current"); ok {
		info.PidsCur, _ = parseUint(s)
	}

	// io.max: every line on the path applies to its device.
	for i, d := range dirs {
		s, ok := file(d, "io.max")
		if !ok {
			continue
		}
		for _, line := range strings.Split(s, "\n") {
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			lim := IOLimit{Device: f[0], Limits: map[string]string{}, Source: paths[i]}
			for _, kv := range f[1:] {
				k, v, _ := strings.Cut(kv, "=")
				lim.Limits[k] = v
			}
			info.IO = append(info.IO, lim)
		}
	}

	for _, res := range []string{"cpu", "memory", "io"} {
		if s, ok := file(leaf, res+".pressure"); ok {
			if info.Pressure == nil {
				info.Pressure = map[string]map[string]Pressure{}
			}
			info.Pressure[res] = parsePressure(s)
		}
	}
}
