package cgroupinfo

import (
	"fmt"
	"io"
	"strings"
)

// HumanBytes formats a byte count with binary units.
func HumanBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit && exp < 5; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func (l Limit) bytes() string {
	if l.Unlimited {
		return "unlimited"
	}
	return HumanBytes(l.Value) + from(l.Source)
}

func (l Limit) count() string {
	if l.Unlimited {
		return "unlimited"
	}
	return fmt.Sprintf("%d%s", l.Value, from(l.Source))
}

func from(src string) string {
	if src == "" {
		return ""
	}
	return " (set at " + src + ")"
}

func pct(part uint64, whole Limit) string {
	if whole.Unlimited || whole.Value == 0 {
		return ""
	}
	return fmt.Sprintf(" (%.0f%% of max)", 100*float64(part)/float64(whole.Value))
}

// WriteText prints a human-readable report.
func (i *Info) WriteText(w io.Writer) {
	pid := "self"
	if i.PID > 0 {
		pid = fmt.Sprint(i.PID)
	}
	fmt.Fprintf(w, "cgroup v%d  %s  (pid %s)\n", i.Version, i.Path, pid)

	c := i.CPU
	limit := "unlimited"
	if c.Cores > 0 {
		limit = fmt.Sprintf("%.2f CPUs (quota %d/%d us)%s", c.Cores, c.QuotaUsec, c.PeriodUsec, from(c.QuotaSource))
	}
	fmt.Fprintf(w, "CPU       limit %s\n", limit)
	if c.Cpuset != "" {
		fmt.Fprintf(w, "          cpuset %s (%d CPUs)\n", c.Cpuset, c.CpusetCount)
	}
	host := ""
	if i.HostCPUs > 0 {
		host = fmt.Sprintf(", host %d", i.HostCPUs)
	}
	fmt.Fprintf(w, "          effective %.2f CPUs%s; suggested worker count %d\n", c.Effective, host, i.SuggestedWorkers())
	if c.Weight > 0 {
		label := "weight"
		if i.Version == 1 {
			label = "shares"
		}
		fmt.Fprintf(w, "          %s %d\n", label, c.Weight)
	}
	if c.UsageUsec > 0 || c.NrPeriods > 0 {
		throttle := ""
		if c.NrPeriods > 0 {
			throttle = fmt.Sprintf(", throttled in %d of %d periods (%.1f s)", c.NrThrottled, c.NrPeriods, float64(c.ThrottledUsec)/1e6)
		}
		fmt.Fprintf(w, "          used %.1f s%s\n", float64(c.UsageUsec)/1e6, throttle)
	}

	m := i.Memory
	fmt.Fprintf(w, "Memory    max %s\n", m.Max.bytes())
	fmt.Fprintf(w, "          high %s, swap max %s\n", m.High.bytes(), m.SwapMax.bytes())
	cur := "current " + HumanBytes(m.Current) + pct(m.Current, m.Max)
	if m.Peak > 0 {
		cur += ", peak " + HumanBytes(m.Peak)
	}
	if m.Swap > 0 {
		cur += ", swap " + HumanBytes(m.Swap)
	}
	fmt.Fprintf(w, "          %s\n", cur)
	if m.Host > 0 {
		fmt.Fprintf(w, "          host total %s\n", HumanBytes(m.Host))
	}
	if len(m.Events) > 0 {
		var ev []string
		for _, k := range sortedKeys(m.Events) {
			ev = append(ev, fmt.Sprintf("%s=%d", k, m.Events[k]))
		}
		fmt.Fprintf(w, "          events %s\n", strings.Join(ev, " "))
	}

	fmt.Fprintf(w, "PIDs      max %s, current %d\n", i.PidsMax.count(), i.PidsCur)

	for _, io := range i.IO {
		var parts []string
		for _, k := range sortedKeys(io.Limits) {
			parts = append(parts, k+"="+io.Limits[k])
		}
		fmt.Fprintf(w, "IO        %s %s%s\n", io.Device, strings.Join(parts, " "), from(io.Source))
	}

	for _, res := range sortedKeys(i.Pressure) {
		for _, kind := range []string{"some", "full"} {
			p, ok := i.Pressure[res][kind]
			if !ok {
				continue
			}
			fmt.Fprintf(w, "Pressure  %-6s %-4s avg10=%.2f avg60=%.2f avg300=%.2f total=%.1fs\n",
				res, kind, p.Avg10, p.Avg60, p.Avg300, float64(p.Total)/1e6)
		}
	}
	for _, warn := range i.Warnings {
		fmt.Fprintf(w, "warning: %s\n", warn)
	}
}
