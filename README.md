# cgroupinfo

[![CI](https://github.com/thanhan92f1/cgroupinfo/actions/workflows/ci.yml/badge.svg)](https://github.com/thanhan92f1/cgroupinfo/actions/workflows/ci.yml)

Show the resource limits a Linux process **actually** gets from its control
groups: CPU quota in cores, cpuset, memory, memory.high and swap limits, PID
limits, I/O limits, current usage, OOM events and pressure stall information
(PSI). Works with cgroup v2 and falls back to cgroup v1, inside containers
and for systemd services. Limits set on parent cgroups count too, and the
report says which cgroup sets each one.

```console
$ cgroupinfo -pid 4242
cgroup v2  /system.slice/web.service  (pid 4242)
CPU       limit 1.50 CPUs (quota 150000/100000 us) (set at /system.slice/web.service)
          cpuset 0-3 (4 CPUs)
          effective 1.50 CPUs, host 8; suggested worker count 1
          weight 100
          used 12.5 s, throttled in 25 of 400 periods (0.8 s)
Memory    max 512.0 MiB (set at /system.slice/web.service)
          high 1.0 GiB (set at /system.slice), swap max 0 B (set at /system.slice/web.service)
          current 128.0 MiB (25% of max), peak 192.0 MiB
          host total 15.6 GiB
          events high=0 low=0 max=3 oom=1 oom_kill=1
PIDs      max 512 (set at /system.slice/web.service), current 12
IO        8:16 rbps=1048576 riops=max wbps=max wiops=max (set at /system.slice/web.service)
IO        8:0 rbps=max riops=max wbps=10485760 wiops=max (set at /system.slice)
Pressure  cpu    some avg10=1.50 avg60=0.75 avg300=0.10 total=2.5s
Pressure  cpu    full avg10=0.00 avg60=0.00 avg300=0.00 total=0.0s
Pressure  io     some avg10=1.50 avg60=0.75 avg300=0.10 total=2.5s
Pressure  io     full avg10=0.00 avg60=0.00 avg300=0.00 total=0.0s
Pressure  memory some avg10=1.50 avg60=0.75 avg300=0.10 total=2.5s
Pressure  memory full avg10=0.00 avg60=0.00 avg300=0.00 total=0.0s
```

## Why

"Why does my service get OOM-killed at 512 MiB when the host has 16 GiB?",
"why is it throttled with 8 idle CPUs?", "how many worker threads should this
container start?" The answers are spread over a dozen files in
`/sys/fs/cgroup`, differ between cgroup v1 and v2, and depend on limits set
on parent slices. cgroupinfo collects them in one place.

## Install

Download a static binary for Linux (amd64 or arm64) from the
[releases page](https://github.com/thanhan92f1/cgroupinfo/releases) and check
it against `SHA256SUMS`, or install with Go 1.22 or newer:

```sh
go install github.com/thanhan92f1/cgroupinfo/cmd/cgroupinfo@latest
```

The binary has no dependencies, so it can be copied into a running container
(`docker cp`, `kubectl cp`) for a quick look.

## Usage

```sh
cgroupinfo                    # the cgroup cgroupinfo runs in (container, service, session)
cgroupinfo -pid 1234          # another process
cgroupinfo -json | jq .memory # machine-readable
cgroupinfo -workers           # just the suggested worker count, e.g. for entrypoints:
                              #   WORKERS=$(cgroupinfo -workers)
cgroupinfo -root /mnt/image -pid 1234   # read /proc and /sys below another root
```

| Field | v2 source | v1 source |
| --- | --- | --- |
| CPU limit | `cpu.max` (smallest quota/period on the path) | `cpu.cfs_quota_us` / `cpu.cfs_period_us` |
| cpuset | `cpuset.cpus.effective` | `cpuset.effective_cpus` |
| weight | `cpu.weight` | `cpu.shares` |
| memory max / high | `memory.max`, `memory.high` | `memory.limit_in_bytes`, `memory.soft_limit_in_bytes` |
| swap max | `memory.swap.max` | `memory.memsw.limit_in_bytes` minus the memory limit |
| PIDs | `pids.max`, `pids.current` | same |
| I/O | `io.max` of every cgroup on the path | not reported |
| pressure | `cpu.pressure`, `memory.pressure`, `io.pressure` | not available |

"Effective CPUs" is the smallest of the CPU quota, the cpuset size and the
host's online CPUs; the suggested worker count rounds it down (at least 1).

Exit status: 0 success, 1 no cgroup information (not Linux, `/proc` not
mounted, no such PID), 2 usage error.

## Library

```go
info, err := cgroupinfo.Read(cgroupinfo.Options{})
if err == nil {
    runtime.GOMAXPROCS(info.SuggestedWorkers())
}
```

## License

[MIT](LICENSE)
