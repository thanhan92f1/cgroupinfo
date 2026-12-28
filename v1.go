package cgroupinfo

import (
	"path/filepath"
)

// v1Unlimited: cgroup v1 reports "no limit" as a huge page-aligned value.
const v1Unlimited = uint64(1) << 62

func (r *reader) readV1(info *Info, mounts []mount, paths map[string]string) {
	find := func(controller string) (dirs, cgPaths []string) {
		p, ok := paths[controller]
		if !ok {
			return nil, nil
		}
		for i := range mounts {
			for _, c := range mounts[i].controllers {
				if c == controller {
					return r.chain(&mounts[i], p)
				}
			}
		}
		// No mountinfo: assume the conventional layout.
		m := mount{root: "/", point: "/sys/fs/cgroup/" + controller}
		return r.chain(&m, p)
	}
	file := func(dir, name string) (string, bool) { return r.read(filepath.Join(dir, name)) }
	limitFile := func(name string, unlimitedAbove uint64) func(string) (uint64, bool) {
		return func(dir string) (uint64, bool) {
			s, ok := file(dir, name)
			if !ok || s == "max" || s == "-1" {
				return 0, false
			}
			v, ok := parseUint(s)
			if !ok || (unlimitedAbove > 0 && v >= unlimitedAbove) {
				return 0, false
			}
			return v, true
		}
	}

	info.Path = paths["memory"]
	if info.Path == "" {
		info.Path = paths["cpu"]
	}

	if dirs, cgPaths := find("cpu"); dirs != nil {
		info.Dir = dirs[0]
		c := &info.CPU
		for i, d := range dirs {
			qs, ok1 := file(d, "cpu.cfs_quota_us")
			ps, ok2 := file(d, "cpu.cfs_period_us")
			if !ok1 || !ok2 || qs == "-1" {
				continue
			}
			quota, okq := parseUint(qs)
			period, okp := parseUint(ps)
			if !okq || !okp || period == 0 {
				continue
			}
			cores := float64(quota) / float64(period)
			if c.Cores == 0 || cores < c.Cores {
				c.Cores, c.QuotaUsec, c.PeriodUsec, c.QuotaSource = cores, quota, period, cgPaths[i]
			}
		}
		if s, ok := file(dirs[0], "cpu.shares"); ok {
			c.Weight, _ = parseUint(s)
		}
		if s, ok := file(dirs[0], "cpu.stat"); ok {
			st := keyed(s)
			c.NrPeriods, c.NrThrottled = st["nr_periods"], st["nr_throttled"]
			c.ThrottledUsec = st["throttled_time"] / 1000
		}
	}
	if dirs, _ := find("cpuacct"); dirs != nil {
		if s, ok := file(dirs[0], "cpuacct.usage"); ok {
			ns, _ := parseUint(s)
			info.CPU.UsageUsec = ns / 1000
		}
	}
	if dirs, _ := find("cpuset"); dirs != nil {
		for _, name := range []string{"cpuset.effective_cpus", "cpuset.cpus"} {
			if s, ok := file(dirs[0], name); ok && s != "" {
				info.CPU.Cpuset, info.CPU.CpusetCount = s, countCPUs(s)
				break
			}
		}
	}
	if dirs, cgPaths := find("memory"); dirs != nil {
		mem := &info.Memory
		mem.Max = minLimit(dirs, cgPaths, limitFile("memory.limit_in_bytes", v1Unlimited))
		mem.High = minLimit(dirs, cgPaths, limitFile("memory.soft_limit_in_bytes", v1Unlimited))
		// memsw is memory+swap; report the swap share when both are set.
		memsw := minLimit(dirs, cgPaths, limitFile("memory.memsw.limit_in_bytes", v1Unlimited))
		mem.SwapMax = Limit{Unlimited: true}
		if !memsw.Unlimited && !mem.Max.Unlimited && memsw.Value >= mem.Max.Value {
			mem.SwapMax = Limit{Value: memsw.Value - mem.Max.Value, Source: memsw.Source}
		}
		if s, ok := file(dirs[0], "memory.usage_in_bytes"); ok {
			mem.Current, _ = parseUint(s)
		}
		if s, ok := file(dirs[0], "memory.max_usage_in_bytes"); ok {
			mem.Peak, _ = parseUint(s)
		}
		if s, ok := file(dirs[0], "memory.failcnt"); ok {
			n, _ := parseUint(s)
			mem.Events = map[string]uint64{"max": n}
		}
	} else {
		info.Memory.Max, info.Memory.High, info.Memory.SwapMax =
			Limit{Unlimited: true}, Limit{Unlimited: true}, Limit{Unlimited: true}
	}
	if dirs, cgPaths := find("pids"); dirs != nil {
		info.PidsMax = minLimit(dirs, cgPaths, limitFile("pids.max", 0))
		if s, ok := file(dirs[0], "pids.current"); ok {
			info.PidsCur, _ = parseUint(s)
		}
	} else {
		info.PidsMax = Limit{Unlimited: true}
	}
}
