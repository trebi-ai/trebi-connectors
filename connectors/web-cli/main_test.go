package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trebi-ai/trebi-connectors/connectors/web-cli/cmd"
)

// badHome sets HOME to a temp folder with a state file that does not parse,
// sets bad inputs, and sends each request to a closed port.
func badHome(t *testing.T) {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	for _, k := range []string{"TREBI_STATE_DIR", "TREBI_CACHE_DIR"} {
		t.Setenv(k, "")
		os.Unsetenv(k) //nolint:errcheck // t.Setenv restores it
	}
	t.Setenv("WEB_URLS", "")
	t.Setenv("WEB_EVERY", "not-a-duration")
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		t.Setenv(k, "http://127.0.0.1:9")
	}
	dir := filepath.Join(h, ".cli-tools", "web-cli")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "trebi-sdk-state.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// runApp runs the CLI and returns what it prints on stdout.
func runApp(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	app := newApp()
	app.Writer = &out
	err := app.Run(append([]string{"web-cli"}, args...))
	return out.String(), err
}

func TestSkills(t *testing.T) {
	badHome(t)
	setupDir := t.TempDir()
	if _, err := runApp(t, "skills", "--setup", setupDir); err != nil {
		t.Fatalf("skills --setup: %v", err)
	}
	wantPtr, err := cmd.NewSkill(newApp()).Pointer()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(setupDir, "web-cli", "SKILL.md")); err != nil || string(got) != string(wantPtr) {
		t.Fatalf("skills --setup = %q, %v; want %q", got, err, wantPtr)
	}
	exportDir := t.TempDir()
	if _, err := runApp(t, "skills", "--export", exportDir); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	if des, err := os.ReadDir(exportDir); err != nil || len(des) != 1 || des[0].Name() != "web-cli" || !des[0].IsDir() {
		t.Fatalf("skills --export layout: %v, %v", des, err)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "web-cli", "SKILL.md")); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	for _, args := range [][]string{
		{"skills"},
		{"skills", "--json"},
		{"skills", "commands"},
		{"skills", "commands", "read"},
	} {
		out, err := runApp(t, args...)
		if err != nil || out == "" {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	out, _ := runApp(t, "skills")
	if !strings.Contains(out, "web-cli skills web-cli") || !strings.Contains(out, "web-cli skills commands") {
		t.Fatalf("skills: no reference pointer or no standalone text:\n%s", out)
	}
	if _, err := runApp(t, "skills", "nope"); err == nil {
		t.Fatal("skills nope must fail")
	}
}

func TestSkillsValidate(t *testing.T) {
	if err := cmd.NewSkill(newApp()).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSkillsTrebiMode(t *testing.T) {
	badHome(t)
	state := t.TempDir()
	t.Setenv("TREBI_STATE_DIR", state)
	out, err := runApp(t, "skills")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "~/.cli-tools/web-cli/") {
		t.Errorf("skills has standalone text:\n%s", out)
	}
	out, err = runApp(t, "skills", "commands")
	if err != nil || strings.Contains(out, "`serve`") || strings.Contains(out, "`skills`") {
		t.Errorf("skills commands: %v\n%s", err, out)
	}
	if entries, _ := os.ReadDir(state); len(entries) != 0 {
		t.Fatalf("skills wrote the state folder: %v", entries)
	}
}
