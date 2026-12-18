package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trebi-ai/trebi-connectors/connectors/mailbox/cmd"
)

func run(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	app := newApp()
	var out bytes.Buffer
	app.Reader, app.Writer, app.ErrWriter = strings.NewReader(stdin), &out, &out
	err := app.Run(append([]string{"mailbox"}, args...))
	return out.String(), err
}

func TestOpMissingInputInTrebi(t *testing.T) {
	t.Setenv("TREBI_STATE_DIR", t.TempDir())
	t.Setenv("MAILBOX_ADDRESS", "")
	t.Setenv("MAILBOX_PASSWORD", "")
	_, err := run(t, `{"query":"x"}`, "--provider", "gmail", "op", "search")
	if err == nil || !strings.Contains(err.Error(), "Email address (MAILBOX_ADDRESS) is missing: set it in the connection settings") {
		t.Fatalf("got %v", err)
	}
}

func TestOpUnknownField(t *testing.T) {
	t.Setenv("TREBI_STATE_DIR", "")
	t.Setenv("MAILBOX_ADDRESS", "me@example.com")
	t.Setenv("MAILBOX_PASSWORD", "pw")
	_, err := run(t, `{"query":"x","bogus":1}`, "--provider", "gmail", "op", "search")
	if err == nil || !strings.Contains(err.Error(), `unknown field "bogus"`) {
		t.Fatalf("got %v", err)
	}
}

func TestUnknownProvider(t *testing.T) {
	if _, err := run(t, "", "--provider", "aol", "op", "search"); err == nil {
		t.Fatal("want an error")
	}
}

// badEnv sets HOME to an empty temp folder, clears the account and the mode
// env vars, and sets a provider that does not exist, so that a command that
// reads the settings fails.
func badEnv(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	for _, k := range []string{"TREBI_STATE_DIR", "TREBI_CACHE_DIR", "MAILBOX_ADDRESS", "MAILBOX_PASSWORD"} {
		t.Setenv(k, "")
		os.Unsetenv(k) //nolint:errcheck // t.Setenv restores it
	}
	t.Setenv("MAILBOX_PROVIDER", "aol")
}

func TestSkills(t *testing.T) {
	badEnv(t)
	setupDir := t.TempDir()
	if _, err := run(t, "", "skills", "--setup", setupDir); err != nil {
		t.Fatalf("skills --setup: %v", err)
	}
	wantPtr, err := cmd.NewSkill(newApp()).Pointer()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(setupDir, "mailbox", "SKILL.md")); err != nil || string(got) != string(wantPtr) {
		t.Fatalf("skills --setup = %q, %v; want %q", got, err, wantPtr)
	}
	exportDir := t.TempDir()
	if _, err := run(t, "", "skills", "--export", exportDir); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	if des, err := os.ReadDir(exportDir); err != nil || len(des) != 1 || des[0].Name() != "mailbox" || !des[0].IsDir() {
		t.Fatalf("skills --export layout: %v, %v", des, err)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "mailbox", "SKILL.md")); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	if _, err := run(t, "", "op", "folders"); err == nil {
		t.Fatal("op folders must fail with a bad provider")
	}
	for _, args := range [][]string{
		{"skills"},
		{"skills", "--json"},
		{"skills", "commands"},
		{"skills", "commands", "op"},
		{"skills", "commands", "op", "search"},
	} {
		out, err := run(t, "", args...)
		if err != nil || out == "" {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	out, _ := run(t, "", "skills")
	if !strings.Contains(out, "mailbox skills mailbox") || !strings.Contains(out, "mailbox skills commands") {
		t.Fatalf("skills: no reference pointer or no standalone text:\n%s", out)
	}
	if _, err := run(t, "", "skills", "nope"); err == nil {
		t.Fatal("skills nope must fail")
	}
}

func TestSkillsValidate(t *testing.T) {
	if err := cmd.NewSkill(newApp()).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSkillsTrebiMode(t *testing.T) {
	badEnv(t)
	state := t.TempDir()
	t.Setenv("TREBI_STATE_DIR", state)
	out, err := run(t, "", "skills")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "mailbox op search") || strings.Contains(out, "mailbox watch") {
		t.Errorf("skills has standalone text:\n%s", out)
	}
	out, err = run(t, "", "skills", "commands")
	if err != nil || strings.Contains(out, "`watch`") || strings.Contains(out, "`serve`") || !strings.Contains(out, "`op`") {
		t.Errorf("skills commands: %v\n%s", err, out)
	}
	if entries, _ := os.ReadDir(state); len(entries) != 0 {
		t.Fatalf("skills wrote the state folder: %v", entries)
	}
}
