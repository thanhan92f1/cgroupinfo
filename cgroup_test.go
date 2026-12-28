package cgroupinfo

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTree creates a fake filesystem root. Keys are slash paths.
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const v2Mountinfo = `22 1 8:1 / / rw,relatime shared:1 - ext4 /dev/sda1 rw
30 22 0:26 / /sys/fs/cgroup rw,nosuid,nodev,noexec,relatime shared:4 - cgroup2 cgroup2 rw,nsdelegate
`

const psi = "some avg10=1.50 avg60=0.75 avg300=0.10 total=2500000\nfull avg10=0.00 avg60=0.00 avg300=0.00 total=0\n"

func hostV2(t *testing.T) string {
	return writeTree(t, map[string]string{
		"proc/4242/cgroup":                                             "0::/system.slice/web.service\n",
		"proc/4242/mountinfo":                                          v2Mountinfo,
		"proc/meminfo":                                                 "MemTotal:       16384000 kB\nMemFree: 1 kB\n",
		"sys/devices/system/cpu/online":                                "0-7\n",
		"sys/fs/cgroup/cgroup.controllers":                             "cpuset cpu io memory pids\n",
		"sys/fs/cgroup/system.slice/cgroup.controllers":                "cpuset cpu io memory pids\n",
		"sys/fs/cgroup/system.slice/memory.max":                        "2147483648\n",
		"sys/fs/cgroup/system.slice/memory.high":                       "1073741824\n",
		"sys/fs/cgroup/system.slice/cpu.max":                           "max 100000\n",
		"sys/fs/cgroup/system.slice/pids.max":                          "max\n",
		"sys/fs/cgroup/system.slice/io.max":                            "8:0 rbps=max wbps=10485760 riops=max wiops=max\n",
		"sys/fs/cgroup/system.slice/web.service/cgroup.controllers":    "cpu io memory pids\n",
		"sys/fs/cgroup/system.slice/web.service/cpu.max":               "150000 100000\n",
		"sys/fs/cgroup/system.slice/web.service/cpuset.cpus.effective": "0-3\n",
		"sys/fs/cgroup/system.slice/web.service/cpu.weight":            "100\n",
		"sys/fs/cgroup/system.slice/web.service/cpu.stat":              "usage_usec 12500000\nuser_usec 10000000\nsystem_usec 2500000\nnr_periods 400\nnr_throttled 25\nthrottled_usec 800000\n",
		"sys/fs/cgroup/system.slice/web.service/memory.max":            "536870912\n",
		"sys/fs/cgroup/system.slice/web.service/memory.high":           "max\n",
		"sys/fs/cgroup/system.slice/web.service/memory.swap.max":       "0\n",
		"sys/fs/cgroup/system.slice/web.service/memory.current":        "134217728\n",
		"sys/fs/cgroup/system.slice/web.service/memory.peak":           "201326592\n",
		"sys/fs/cgroup/system.slice/web.service/memory.events":         "low 0\nhigh 0\nmax 3\noom 1\noom_kill 1\n",
		"sys/fs/cgroup/system.slice/web.service/pids.max":              "512\n",
		"sys/fs/cgroup/system.slice/web.service/pids.current":          "12\n",
		"sys/fs/cgroup/system.slice/web.service/io.max":                "8:16 rbps=1048576 wbps=max riops=max wiops=max\n",
		"sys/fs/cgroup/system.slice/web.service/cpu.pressure":          psi,
		"sys/fs/cgroup/system.slice/web.service/memory.pressure":       psi,
		"sys/fs/cgroup/system.slice/web.service/io.pressure":           psi,
	})
}

func TestV2HostService(t *testing.T) {
	info, err := Read(Options{Root: hostV2(t), PID: 4242})
	if err != nil {
		t.Fatal(err)
	}
	if info.Version != 2 || info.Path != "/system.slice/web.service" {
		t.Fatalf("version %d path %q", info.Version, info.Path)
	}
	c := info.CPU
	if c.Cores != 1.5 || c.QuotaSource != "/system.slice/web.service" || c.CpusetCount != 4 || c.Effective != 1.5 {
		t.Errorf("cpu %+v", c)
	}
	if c.NrThrottled != 25 || c.UsageUsec != 12500000 || c.Weight != 100 {
		t.Errorf("cpu stat %+v", c)
	}
	m := info.Memory
	if m.Max.Value != 512<<20 || m.Max.Source != "/system.slice/web.service" {
		t.Errorf("memory.max %+v", m.Max)
	}
	// memory.high is only set on the parent slice: it still applies.
	if m.High.Unlimited || m.High.Value != 1<<30 || m.High.Source != "/system.slice" {
		t.Errorf("memory.high %+v", m.High)
	}
	if m.SwapMax.Unlimited || m.SwapMax.Value != 0 {
		t.Errorf("swap %+v", m.SwapMax)
	}
	if m.Current != 128<<20 || m.Peak != 192<<20 || m.Events["oom_kill"] != 1 || m.Host != 16384000*1024 {
		t.Errorf("memory %+v", m)
	}
	if info.PidsMax.Value != 512 || info.PidsCur != 12 || info.HostCPUs != 8 {
		t.Errorf("pids %+v host %d", info.PidsMax, info.HostCPUs)
	}
	if len(info.IO) != 2 || info.IO[0].Device != "8:16" || info.IO[1].Source != "/system.slice" {
		t.Errorf("io %+v", info.IO)
	}
	if p := info.Pressure["memory"]["some"]; p.Avg10 != 1.5 || p.Total != 2500000 {
		t.Errorf("psi %+v", info.Pressure)
	}
	if info.SuggestedWorkers() != 1 {
		t.Errorf("workers %d", info.SuggestedWorkers())
	}

	var b bytes.Buffer
	info.WriteText(&b)
	out := b.String()
	for _, want := range []string{
		"cgroup v2  /system.slice/web.service  (pid 4242)",
		"limit 1.50 CPUs (quota 150000/100000 us) (set at /system.slice/web.service)",
		"cpuset 0-3 (4 CPUs)",
		"max 512.0 MiB (set at /system.slice/web.service)",
		"current 128.0 MiB (25% of max), peak 192.0 MiB",
		"events high=0 low=0 max=3 oom=1 oom_kill=1",
		"PIDs      max 512 (set at /system.slice/web.service), current 12",
		"IO        8:0 rbps=max riops=max wbps=10485760 wiops=max (set at /system.slice)",
		"throttled in 25 of 400 periods (0.8 s)",
		"Pressure  memory some avg10=1.50",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("text output lacks %q:\n%s", want, out)
		}
	}
}

func TestV2ContainerNamespace(t *testing.T) {
	root := writeTree(t, map[string]string{
		"proc/self/cgroup":                    "0::/\n",
		"proc/self/mountinfo":                 v2Mountinfo,
		"sys/devices/system/cpu/online":       "0-15\n",
		"sys/fs/cgroup/cgroup.controllers":    "cpu memory pids\n",
		"sys/fs/cgroup/cpu.max":               "50000 100000\n",
		"sys/fs/cgroup/cpuset.cpus.effective": "0-15\n",
		"sys/fs/cgroup/memory.max":            "268435456\n",
		"sys/fs/cgroup/memory.current":        "1048576\n",
		"sys/fs/cgroup/pids.max":              "max\n",
	})
	info, err := Read(Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if info.CPU.Cores != 0.5 || info.CPU.Effective != 0.5 || info.SuggestedWorkers() != 1 {
		t.Errorf("cpu %+v", info.CPU)
	}
	if info.Memory.Max.Value != 256<<20 || !info.PidsMax.Unlimited || !info.Memory.SwapMax.Unlimited {
		t.Errorf("memory %+v pids %+v", info.Memory, info.PidsMax)
	}
}

func TestV2WithoutNamespace(t *testing.T) {
	// Older container runtimes: the path is the host path and the mount
	// root is the container's cgroup.
	root := writeTree(t, map[string]string{
		"proc/self/cgroup":                 "0::/docker/0123abcd\n",
		"proc/self/mountinfo":              "30 22 0:26 /docker/0123abcd /sys/fs/cgroup ro - cgroup2 cgroup2 rw\n",
		"sys/fs/cgroup/cgroup.controllers": "cpu memory\n",
		"sys/fs/cgroup/cpu.max":            "200000 100000\n",
		"sys/devices/system/cpu/online":    "0-5\n",
	})
	info, err := Read(Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if info.CPU.Cores != 2 || info.CPU.Effective != 2 || info.SuggestedWorkers() != 2 {
		t.Errorf("cpu %+v", info.CPU)
	}
	if !info.Memory.Max.Unlimited {
		t.Errorf("memory %+v", info.Memory.Max)
	}
}

func TestV1Hybrid(t *testing.T) {
	mi := strings.Join([]string{
		`25 1 8:1 / / rw - ext4 /dev/sda1 rw`,
		`30 25 0:26 / /sys/fs/cgroup/unified rw shared:4 - cgroup2 cgroup2 rw`,
		`31 25 0:27 / /sys/fs/cgroup/cpu,cpuacct rw shared:5 - cgroup cgroup rw,cpu,cpuacct`,
		`32 25 0:28 / /sys/fs/cgroup/memory rw shared:6 - cgroup cgroup rw,memory`,
		`33 25 0:29 / /sys/fs/cgroup/pids rw shared:7 - cgroup cgroup rw,pids`,
		`34 25 0:30 / /sys/fs/cgroup/cpuset rw shared:8 - cgroup cgroup rw,cpuset`,
		`35 25 0:31 / /sys/fs/cgroup/systemd rw shared:9 - cgroup cgroup rw,xattr,name=systemd`,
	}, "\n")
	root := writeTree(t, map[string]string{
		"proc/77/cgroup": "12:pids:/user.slice\n11:memory:/user.slice/app\n4:cpu,cpuacct:/user.slice/app\n" +
			"3:cpuset:/\n1:name=systemd:/user.slice/app\n0::/user.slice/app\n",
		"proc/77/mountinfo":                                               mi,
		"sys/fs/cgroup/unified/cgroup.controllers":                        "\n",
		"sys/fs/cgroup/cpu,cpuacct/user.slice/app/cpu.cfs_quota_us":       "200000\n",
		"sys/fs/cgroup/cpu,cpuacct/user.slice/app/cpu.cfs_period_us":      "100000\n",
		"sys/fs/cgroup/cpu,cpuacct/user.slice/cpu.cfs_quota_us":           "-1\n",
		"sys/fs/cgroup/cpu,cpuacct/user.slice/cpu.cfs_period_us":          "100000\n",
		"sys/fs/cgroup/cpu,cpuacct/user.slice/app/cpu.shares":             "1024\n",
		"sys/fs/cgroup/cpu,cpuacct/user.slice/app/cpu.stat":               "nr_periods 10\nnr_throttled 2\nthrottled_time 3000000000\n",
		"sys/fs/cgroup/cpu,cpuacct/user.slice/app/cpuacct.usage":          "5000000000\n",
		"sys/fs/cgroup/memory/user.slice/app/memory.limit_in_bytes":       "9223372036854771712\n",
		"sys/fs/cgroup/memory/user.slice/memory.limit_in_bytes":           "1073741824\n",
		"sys/fs/cgroup/memory/user.slice/app/memory.memsw.limit_in_bytes": "1610612736\n",
		"sys/fs/cgroup/memory/user.slice/app/memory.usage_in_bytes":       "52428800\n",
		"sys/fs/cgroup/memory/user.slice/app/memory.max_usage_in_bytes":   "62914560\n",
		"sys/fs/cgroup/memory/user.slice/app/memory.failcnt":              "4\n",
		"sys/fs/cgroup/pids/user.slice/pids.max":                          "100\n",
		"sys/fs/cgroup/pids/user.slice/pids.current":                      "7\n",
		"sys/fs/cgroup/cpuset/cpuset.effective_cpus":                      "0-1\n",
	})
	info, err := Read(Options{Root: root, PID: 77})
	if err != nil {
		t.Fatal(err)
	}
	if info.Version != 1 || info.Path != "/user.slice/app" {
		t.Fatalf("version %d path %q", info.Version, info.Path)
	}
	c := info.CPU
	// Quota allows 2 CPUs and the cpuset also has 2.
	if c.Cores != 2 || c.CpusetCount != 2 || c.Effective != 2 || c.Weight != 1024 {
		t.Errorf("cpu %+v", c)
	}
	if c.UsageUsec != 5000000 || c.ThrottledUsec != 3000000 || c.NrThrottled != 2 {
		t.Errorf("cpu stat %+v", c)
	}
	m := info.Memory
	if m.Max.Value != 1<<30 || m.Max.Source != "/user.slice" {
		t.Errorf("memory.max %+v", m.Max)
	}
	if m.SwapMax.Value != 512<<20 || m.Current != 50<<20 || m.Peak != 60<<20 || m.Events["max"] != 4 {
		t.Errorf("memory %+v", m)
	}
	if info.PidsMax.Value != 100 || info.PidsCur != 7 {
		t.Errorf("pids %+v", info.PidsMax)
	}
	var b bytes.Buffer
	info.WriteText(&b)
	if !strings.Contains(b.String(), "shares 1024") {
		t.Error(b.String())
	}
}

func TestV1WithoutMountinfo(t *testing.T) {
	root := writeTree(t, map[string]string{
		"proc/self/cgroup": "5:memory:/app\n",
		"sys/fs/cgroup/memory/app/memory.limit_in_bytes": "104857600\n",
	})
	info, err := Read(Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if info.Version != 1 || info.Memory.Max.Value != 100<<20 || !info.PidsMax.Unlimited {
		t.Errorf("%+v", info)
	}
}

func TestNoCgroup(t *testing.T) {
	if _, err := Read(Options{Root: t.TempDir()}); !errors.Is(err, ErrNoCgroup) {
		t.Fatalf("err = %v", err)
	}
	root := writeTree(t, map[string]string{"proc/self/cgroup": "garbage\n"})
	if _, err := Read(Options{Root: root}); !errors.Is(err, ErrNoCgroup) {
		t.Fatalf("err = %v", err)
	}
}

func TestMissingDirectoryWarns(t *testing.T) {
	root := writeTree(t, map[string]string{"proc/self/cgroup": "0::/gone\n"})
	info, err := Read(Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Warnings) != 1 || !info.Memory.Max.Unlimited {
		t.Errorf("%+v", info)
	}
}

func TestHelpers(t *testing.T) {
	for in, want := range map[string]int{"0-3": 4, "0-3,8,10-11": 7, "": 0, "5": 1, "x,3-1": 0} {
		if got := countCPUs(in); got != want {
			t.Errorf("countCPUs(%q) = %d, want %d", in, got, want)
		}
	}
	if unescape(`/a\040b`) != "/a b" || unescape("/plain") != "/plain" {
		t.Error("unescape")
	}
	for n, want := range map[uint64]string{0: "0 B", 1023: "1023 B", 1536: "1.5 KiB", 1 << 30: "1.0 GiB"} {
		if got := HumanBytes(n); got != want {
			t.Errorf("HumanBytes(%d) = %q", n, got)
		}
	}
}
