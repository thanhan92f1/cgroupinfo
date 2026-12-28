package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"proc/self/cgroup":                 "0::/\n",
		"sys/fs/cgroup/cgroup.controllers": "cpu memory\n",
		"sys/fs/cgroup/cpu.max":            "300000 100000\n",
		"sys/fs/cgroup/memory.max":         "1073741824\n",
		"sys/devices/system/cpu/online":    "0-7\n",
	}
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

func runCLI(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestOutputs(t *testing.T) {
	root := fakeRoot(t)
	code, out, _ := runCLI("-root", root)
	if code != 0 || !strings.Contains(out, "limit 3.00 CPUs") || !strings.Contains(out, "max 1.0 GiB") {
		t.Fatalf("%d %s", code, out)
	}
	code, out, _ = runCLI("-root", root, "-json")
	var v map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &v) != nil || v["version"] != float64(2) {
		t.Fatalf("%d %s", code, out)
	}
	if code, out, _ = runCLI("-root", root, "-workers"); code != 0 || out != "3\n" {
		t.Fatalf("%d %q", code, out)
	}
	if code, out, _ = runCLI("-version"); code != 0 || !strings.HasPrefix(out, "cgroupinfo ") {
		t.Fatalf("%d %q", code, out)
	}
}

func TestErrors(t *testing.T) {
	if code, _, _ := runCLI("-root", t.TempDir()); code != 1 {
		t.Errorf("missing cgroup: code %d", code)
	}
	if code, _, _ := runCLI("extra"); code != 2 {
		t.Errorf("extra arg: code %d", code)
	}
	if code, _, _ := runCLI("-nope"); code != 2 {
		t.Errorf("bad flag: code %d", code)
	}
}
