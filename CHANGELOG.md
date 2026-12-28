# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-28

### Added

- cgroup v2 reader: CPU quota and cpuset, weight, cpu.stat throttling,
  memory.max/high/swap.max, current and peak memory, memory events, PID
  limits, io.max and PSI, with limits taken as the minimum over all
  ancestor cgroups and the cgroup that sets them.
- cgroup v1 fallback (also on hybrid systems) for CPU, cpuacct, cpuset,
  memory (including memsw) and pids.
- Cgroup namespaces and containers without them are resolved via
  `/proc/PID/mountinfo`.
- `cgroupinfo` CLI with text and JSON output, `-pid`, `-root` and
  `-workers`.
- CI (go vet, tests on Linux and Windows, golangci-lint, cross-build,
  gitleaks) and a release workflow with Linux binaries.

[Unreleased]: https://github.com/thanhan92f1/cgroupinfo/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/thanhan92f1/cgroupinfo/releases/tag/v0.1.0
