package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trebi-ai/trebi-connectors/connectors/axiom-cli/cmd"
)

// badHome sets HOME to a temp folder with a config file that is not JSON,
// and clears the token and mode env.
func badHome(t *testing.T) {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	for _, k := range []string{"TREBI_STATE_DIR", "TREBI_CACHE_DIR", "AXIOM_TOKEN", "AXIOM_ORG_ID", "AXIOM_URL"} {
		t.Setenv(k, "")
		os.Unsetenv(k) //nolint:errcheck // t.Setenv restores it
	}
	dir := filepath.Join(h, ".cli-tools", "axiom-cli")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// runApp runs the app in this process and returns what it prints.
func runApp(t *testing.T, args ...string) (string, error) {
	t.Helper()
	app := newApp()
	var out bytes.Buffer
	app.Writer, app.ErrWriter = &out, &out
	err := app.Run(append([]string{"axiom-cli"}, args...))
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
	if got, err := os.ReadFile(filepath.Join(setupDir, "axiom-cli", "SKILL.md")); err != nil || string(got) != string(wantPtr) {
		t.Fatalf("skills --setup = %q, %v; want %q", got, err, wantPtr)
	}
	exportDir := t.TempDir()
	if _, err := runApp(t, "skills", "--export", exportDir); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	if des, err := os.ReadDir(exportDir); err != nil || len(des) != 1 || des[0].Name() != "axiom-cli" || !des[0].IsDir() {
		t.Fatalf("skills --export layout: %v, %v", des, err)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "axiom-cli", "SKILL.md")); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	if _, err := runApp(t, "auth", "status"); err == nil {
		t.Fatal("auth status must fail with a bad config file")
	}
	for _, args := range [][]string{
		{"skills"},
		{"skills", "--json"},
		{"skills", "apl"},
		{"skills", "admin"},
		{"skills", "ingest"},
		{"skills", "trebi"},
		{"skills", "commands"},
		{"skills", "commands", "query", "apl"},
	} {
		if out, err := runApp(t, args...); err != nil || out == "" {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	out, _ := runApp(t, "skills")
	if !strings.Contains(out, "axiom-cli skills axiom-cli") || !strings.Contains(out, "axiom-cli skills commands") {
		t.Fatalf("skills: no topic command or no reference pointer:\n%s", out)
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
	for _, s := range []string{"--token", "--org-id", "--api-url", "auth set", "auth clear"} {
		if strings.Contains(out, s) {
			t.Errorf("skills has %q", s)
		}
	}
	out, err = runApp(t, "skills", "commands")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"--token", "--org-id", "--api-url", "`serve`"} {
		if strings.Contains(out, s) {
			t.Errorf("skills commands has %q", s)
		}
	}
	out, err = runApp(t, "skills", "commands", "auth")
	if err != nil || strings.Contains(out, "`set`") || strings.Contains(out, "`clear`") {
		t.Errorf("skills commands auth has a standalone command: %v\n%s", err, out)
	}
	if entries, _ := os.ReadDir(state); len(entries) != 0 {
		t.Fatalf("skills wrote the state folder: %v", entries)
	}
}
