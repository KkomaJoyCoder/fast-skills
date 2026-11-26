package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"fastskills/internal/core"
)

func TestCLIRealInstallFlow(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	t.Setenv("FAST_SKILLS_USER_HOME", home)
	t.Setenv("FAST_SKILLS_HOME", filepath.Join(root, "state"))
	source := filepath.Join(root, "alpha")
	if err := os.MkdirAll(source, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("---\nname: alpha\n---\ncontent"), 0o600); err != nil {
		t.Fatal(err)
	}
	call := func(args ...string) []byte {
		t.Helper()
		var out, stderr bytes.Buffer
		if status := Run(context.Background(), append(args, "--json"), &out, &stderr); status != 0 {
			t.Fatalf("%v: %d %s", args, status, stderr.String())
		}
		return out.Bytes()
	}
	var scan core.ScanResult
	if err := json.Unmarshal(call("source", "inspect", source), &scan); err != nil {
		t.Fatal(err)
	}
	if len(scan.Skills) != 1 {
		t.Fatal(scan)
	}
	if _, err := os.Stat(filepath.Join(root, "state")); !os.IsNotExist(err) {
		t.Fatal("inspect wrote metadata")
	}
	call("source", "add", source)
	var state core.State
	if err := json.Unmarshal(call("list"), &state); err != nil {
		t.Fatal(err)
	}
	call("preview", state.Skills[0].ID, "--agent", "claude,qoder")
	call("install", state.Skills[0].ID, "--agent", "claude,qoder")
	if _, err := os.Readlink(filepath.Join(home, ".claude/skills/alpha")); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(call("list"), &state); err != nil {
		t.Fatal(err)
	}
	ids := []string{"uninstall"}
	for _, i := range state.Installs {
		ids = append(ids, i.ID)
	}
	call(ids...)
	call("source", "remove", state.Sources[0].ID)
	if _, err := os.ReadFile(filepath.Join(root, "state", "skills/alpha/SKILL.md")); err != nil {
		t.Fatal("source not preserved", err)
	}
}

func TestCLIInvalidRequests(t *testing.T) {
	t.Setenv("FAST_SKILLS_USER_HOME", t.TempDir())
	t.Setenv("FAST_SKILLS_HOME", filepath.Join(t.TempDir(), "state"))
	for _, args := range [][]string{{"unknown"}, {"source", "add"}, {"install", "missing"}, {"--unknown"}, {"source", "set", "x", "--pin", "--unpin"}, {"watch", "--interval", "zero"}, {"--home"}, {"serve"}} {
		t.Run(args[0], func(t *testing.T) {
			var out, stderr bytes.Buffer
			if Run(context.Background(), args, &out, &stderr) != 1 {
				t.Fatal("expected nonzero")
			}
			var response struct {
				Error core.Error `json:"error"`
			}
			if err := json.Unmarshal(stderr.Bytes(), &response); err != nil || response.Error.Code == "" {
				t.Fatalf("invalid structured error %s", stderr.String())
			}
		})
	}
}

func TestFlagsAndWatchCancellation(t *testing.T) {
	o, args, err := parse([]string{"source", "add", "somewhere", "--skill=.", "--git", "--home", "/tmp/state"})
	if err != nil || !o.skillSet || o.skill != "." || o.home != "/tmp/state" || len(args) != 3 {
		t.Fatal(o, args, err)
	}
	t.Setenv("FAST_SKILLS_USER_HOME", t.TempDir())
	t.Setenv("FAST_SKILLS_HOME", filepath.Join(t.TempDir(), "state"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, stderr bytes.Buffer
	if Run(ctx, []string{"watch", "--interval", "1", "--json"}, &out, &stderr) != 0 {
		t.Fatal(stderr.String())
	}
	var help bytes.Buffer
	if Run(context.Background(), []string{"--help"}, &help, &stderr) != 0 || help.Len() == 0 {
		t.Fatal("missing help")
	}
}
