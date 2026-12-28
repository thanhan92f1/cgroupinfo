// Command cgroupinfo shows the resource limits a process actually gets from
// its Linux control groups.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"github.com/thanhan92f1/cgroupinfo"
)

// version is set at release time with -ldflags "-X main.version=v1.2.3".
var version = ""

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func resolveVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

const usage = `usage: cgroupinfo [flags]

Show the effective CPU, memory, PID and I/O limits, usage and pressure of a
process from its cgroups (v2, or v1 on legacy systems). Limits set on parent
cgroups are taken into account.

Flags:
`

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cgroupinfo", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
	}
	pid := fs.Int("pid", 0, "process to inspect (default: cgroupinfo itself, i.e. its container or service)")
	root := fs.String("root", "/", "filesystem root to read /proc and /sys from")
	jsonOut := fs.Bool("json", false, "print JSON")
	workers := fs.Bool("workers", false, "print only the suggested worker count (floor of effective CPUs, at least 1)")
	showVersion := fs.Bool("version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, "cgroupinfo", resolveVersion())
		return 0
	}
	if fs.NArg() > 0 {
		fs.Usage()
		return 2
	}
	info, err := cgroupinfo.Read(cgroupinfo.Options{Root: *root, PID: *pid})
	if err != nil {
		fmt.Fprintln(stderr, "cgroupinfo:", err)
		return 1
	}
	switch {
	case *workers:
		fmt.Fprintln(stdout, info.SuggestedWorkers())
	case *jsonOut:
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(info); err != nil {
			fmt.Fprintln(stderr, "cgroupinfo:", err)
			return 1
		}
	default:
		info.WriteText(stdout)
	}
	return 0
}
