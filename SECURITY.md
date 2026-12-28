# Security policy

## Supported versions

Only the latest released version receives fixes.

## Reporting a vulnerability

Please do **not** open a public issue for security problems.
Report them privately through GitHub's
[private vulnerability reporting](https://github.com/thanhan92f1/cgroupinfo/security/advisories/new)
("Security" tab, "Report a vulnerability").

You can expect an initial answer within a week.

cgroupinfo only reads files below /proc and /sys and changes nothing.
Crashes or hangs caused by unusual cgroup or mountinfo contents, and limits
reported as larger than they are, are considered security issues.
