package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trebi-ai/trebi-connectors/connectors/host-cli/cmd"
)

// badHome sets HOME to a temp folder with a key file and a known_hosts file
// that do not parse, clears the inputs, and sets a bad interval, so that a
// command that reads the settings fails.
func badHome(t *testing.T) {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	for _, k := range []string{"TREBI_STATE_DIR", "TREBI_CACHE_DIR", "SSH_HOST", "SSH_USER", "SSH_KEY", "SSH_KEY_FILE", "SSH_AUTH_SOCK", "SSH_HOST_KEY", "HOST_SAMPLES"} {
		t.Setenv(k, "")
		os.Unsetenv(k) //nolint:errcheck // t.Setenv restores it
	}
	t.Setenv("HOST_EVERY", "not-a-duration")
	dir := filepath.Join(h, ".ssh")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"id_ed25519", "known_hosts"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("not a key"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// runApp runs the CLI and returns what it prints on stdout.
func runApp(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	app := newApp()
	app.Writer = &out
	err := app.Run(append([]string{"host-cli"}, args...))
	return out.String(), err
}

func TestSkills(t *testing.T) {
	badHome(t)
	if _, err := runApp(t, "sample"); err == nil {
		t.Fatal("sample must fail with bad settings")
	}
	for _, args := range [][]string{
		{"skills"},
		{"skills", "--json"},
		{"skills", "commands"},
		{"skills", "commands", "sample"},
	} {
		out, err := runApp(t, args...)
		if err != nil || out == "" {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	out, _ := runApp(t, "skills")
	if !strings.Contains(out, "host-cli skills commands") || !strings.Contains(out, "--key <file>") {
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
	if strings.Contains(out, "--key <file>") || strings.Contains(out, "id_ed25519") {
		t.Errorf("skills has standalone text:\n%s", out)
	}
	out, err = runApp(t, "skills", "commands")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"--host", "--user", "--key", "`serve`"} {
		if strings.Contains(out, s) {
			t.Errorf("skills commands has %q:\n%s", s, out)
		}
	}
	if entries, _ := os.ReadDir(state); len(entries) != 0 {
		t.Fatalf("skills wrote the state folder: %v", entries)
	}
}
