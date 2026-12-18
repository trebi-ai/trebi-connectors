package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trebi-ai/trebi-connectors/connectors/discord-cli/cmd"
	"github.com/trebi-ai/trebi-connectors/sdk"
)

// run runs the program in-process and returns its stdout.
func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	runErr := newApp().Run(append([]string{"discord-cli"}, args...))
	os.Stdout = stdout
	w.Close() //nolint:errcheck // a pipe close does not fail
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(out), runErr
}

// home makes a HOME with a config file and a .env file that hold tokens,
// and makes it the working folder.
func home(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	cfg := filepath.Join(h, ".cli-tools", "discord-cli")
	if err := os.MkdirAll(cfg, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "config.json"), []byte(`{"token":"from-config-file"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h, ".env"), []byte("DISCORD_BOT_TOKEN=from-dotenv-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(h)
	for _, k := range []string{"TREBI_STATE_DIR", "TREBI_CACHE_DIR", "DISCORD_TOKEN", "DISCORD_BOT_TOKEN"} {
		t.Setenv(k, "")
		os.Unsetenv(k) //nolint:errcheck // t.Setenv restores it
	}
	return h
}

func TestTrebiMode(t *testing.T) {
	home(t)
	t.Setenv("TREBI_STATE_DIR", t.TempDir())
	t.Setenv("DISCORD_BOT_TOKEN", "from-second-env-name")

	out, err := run(t, "auth", "show")
	if err != nil || !strings.Contains(out, "No token configured") {
		t.Fatalf("auth show must not find the home, .env, or second env name token: %q %v", out, err)
	}
	if _, err := run(t, "--token", "from-flag", "auth", "show"); err == nil || !strings.Contains(err.Error(), "Trebi sets this value") || !errors.Is(err, sdk.ErrTrebiSets) {
		t.Fatalf("--token in Trebi mode: %v", err)
	}
	if _, err := run(t, "auth", "set", "new-token"); err == nil || err.Error() != "Set this value in Trebi" {
		t.Fatalf("auth set in Trebi mode: %v", err)
	}
	if _, err := run(t, "auth", "test"); err == nil || err.Error() != "Bot token is not set in Trebi" {
		t.Fatalf("auth test with no input: %v", err)
	}

	t.Setenv("DISCORD_TOKEN", "from-trebi-input")
	out, err = run(t, "auth", "show")
	if err != nil || !strings.Contains(out, "Source: Trebi (DISCORD_TOKEN)") {
		t.Fatalf("auth show with the input: %q %v", out, err)
	}
}

func TestStandalone(t *testing.T) {
	h := home(t)
	source := func(args ...string) string {
		t.Helper()
		out, err := run(t, append(args, "auth", "show")...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := source(); !strings.Contains(out, ".env ("+filepath.Join(h, ".env")+")") {
		t.Fatalf("the .env file wins over the config file: %q", out)
	}
	os.Remove(filepath.Join(h, ".env")) //nolint:errcheck // the next check fails when it stays
	if out := source(); !strings.Contains(out, "config (") {
		t.Fatalf("the config file: %q", out)
	}
	t.Setenv("DISCORD_BOT_TOKEN", "from-second-env-name")
	if out := source(); !strings.Contains(out, "env (DISCORD_BOT_TOKEN)") {
		t.Fatalf("DISCORD_BOT_TOKEN: %q", out)
	}
	t.Setenv("DISCORD_TOKEN", "from-first-env-name")
	if out := source(); !strings.Contains(out, "env (DISCORD_TOKEN)") {
		t.Fatalf("DISCORD_TOKEN: %q", out)
	}
	if out := source("--token", "from-flag-value"); !strings.Contains(out, "flag (--token)") {
		t.Fatalf("--token: %q", out)
	}

	if _, err := run(t, "auth", "set", "saved-token"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(h, ".cli-tools", "discord-cli", "config.json"))
	if err != nil || !strings.Contains(string(b), "saved-token") {
		t.Fatalf("auth set must write the config file: %s %v", b, err)
	}
}

// badHome makes a HOME with a config file that does not parse and no .env
// file, and makes it the working folder.
func badHome(t *testing.T) {
	t.Helper()
	h := home(t)
	if err := os.Remove(filepath.Join(h, ".env")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h, ".cli-tools", "discord-cli", "config.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSkills(t *testing.T) {
	badHome(t)
	setupDir := t.TempDir()
	if _, err := run(t, "skills", "--setup", setupDir); err != nil {
		t.Fatalf("skills --setup: %v", err)
	}
	wantPtr, err := cmd.NewSkill(newApp()).Pointer()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(setupDir, "discord-cli", "SKILL.md")); err != nil || string(got) != string(wantPtr) {
		t.Fatalf("skills --setup = %q, %v; want %q", got, err, wantPtr)
	}
	exportDir := t.TempDir()
	if _, err := run(t, "skills", "--export", exportDir); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	if des, err := os.ReadDir(exportDir); err != nil || len(des) != 1 || des[0].Name() != "discord-cli" || !des[0].IsDir() {
		t.Fatalf("skills --export layout: %v, %v", des, err)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "discord-cli", "SKILL.md")); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	if _, err := run(t, "auth", "show"); err == nil {
		t.Fatal("auth show must fail with a bad config file")
	}
	for _, args := range [][]string{
		{"skills"},
		{"skills", "--json"},
		{"skills", "listen"},
		{"skills", "commands"},
		{"skills", "commands", "message"},
		{"skills", "commands", "message", "send"},
	} {
		out, err := run(t, args...)
		if err != nil || out == "" {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	out, _ := run(t, "skills")
	if !strings.Contains(out, "discord-cli skills discord-cli") || !strings.Contains(out, "discord-cli skills commands") {
		t.Fatalf("skills: no topic command or no reference pointer:\n%s", out)
	}
	if _, err := run(t, "skills", "nope"); err == nil {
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
	if _, err := run(t, "--token", "x", "skills"); err != nil {
		t.Fatalf("skills must skip the root Before: %v", err)
	}
	out, err := run(t, "skills")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"--token", "auth set", "skills listen", "config.json"} {
		if strings.Contains(out, s) {
			t.Errorf("skills has %q", s)
		}
	}
	out, err = run(t, "skills", "commands")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"--token", "`listen`", "`serve`"} {
		if strings.Contains(out, s) {
			t.Errorf("skills commands has %q", s)
		}
	}
	if _, err := run(t, "skills", "listen"); err == nil {
		t.Error("skills listen must fail: the topic is standalone")
	}
	if entries, _ := os.ReadDir(state); len(entries) != 0 {
		t.Fatalf("skills wrote the state folder: %v", entries)
	}
}
