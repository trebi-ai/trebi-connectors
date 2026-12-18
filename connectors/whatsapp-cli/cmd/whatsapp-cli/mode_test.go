package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// storeOf runs `doctor --json` with args and returns the store folder that
// the command used.
func storeOf(t *testing.T, args ...string) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	runErr := execute(append([]string{"doctor", "--json"}, args...))
	os.Stdout = stdout
	w.Close()               //nolint:errcheck // test pipe
	out, _ := io.ReadAll(r) //nolint:errcheck // test pipe
	if runErr != nil {
		return "", runErr
	}
	var rep struct {
		Data struct {
			StoreDir string `json:"store_dir"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out, &rep); err != nil {
		t.Fatalf("doctor output %q: %v", out, err)
	}
	return rep.Data.StoreDir, nil
}

func entries(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	_ = filepath.WalkDir(dir, func(p string, _ os.DirEntry, _ error) error { //nolint:errcheck // test walk
		if p != dir {
			names = append(names, p)
		}
		return nil
	})
	return names
}

func TestTrebiMode(t *testing.T) {
	state, home, other := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".whatsapp-cli"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".env"), []byte("WHATSAPP_CLI_STORE_DIR="+other+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("TREBI_STATE_DIR", state)
	t.Setenv("TREBI_CACHE_DIR", t.TempDir())
	t.Setenv("WHATSAPP_CLI_STORE_DIR", other)

	dir, err := storeOf(t)
	if err != nil || dir != state {
		t.Fatalf("store %q %v, want %q", dir, err, state)
	}
	if _, err := os.Stat(filepath.Join(state, "whatsapp-cli.db")); err != nil {
		t.Fatal(err)
	}
	if got := entries(t, filepath.Join(home, ".whatsapp-cli")); len(got) != 0 {
		t.Fatalf("the home store changed: %v", got)
	}
	if got := entries(t, other); len(got) != 0 {
		t.Fatalf("WHATSAPP_CLI_STORE_DIR changed: %v", got)
	}
	if _, err := storeOf(t, "--store", other); err == nil || !strings.Contains(err.Error(), "Trebi sets this value") {
		t.Fatalf("--store in Trebi mode: %v", err)
	}
}

func TestStandalone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, name := range []string{"TREBI_STATE_DIR", "TREBI_CACHE_DIR"} {
		t.Setenv(name, "")
		os.Unsetenv(name) //nolint:errcheck // t.Setenv restores it
	}
	t.Setenv("WHATSAPP_CLI_STORE_DIR", "")

	if dir, err := storeOf(t); err != nil || dir != filepath.Join(home, ".whatsapp-cli") {
		t.Fatalf("default store %q %v", dir, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".whatsapp-cli", "whatsapp-cli.db")); err != nil {
		t.Fatal(err)
	}
	env := t.TempDir()
	t.Setenv("WHATSAPP_CLI_STORE_DIR", env)
	if dir, err := storeOf(t); err != nil || dir != env {
		t.Fatalf("env store %q %v", dir, err)
	}
	flag := t.TempDir()
	if dir, err := storeOf(t, "--store", flag); err != nil || dir != flag {
		t.Fatalf("flag store %q %v", dir, err)
	}
}

// runSkills runs the CLI with args and returns what it prints on stdout.
func runSkills(t *testing.T, args ...string) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r) //nolint:errcheck // test pipe
		done <- string(b)
	}()
	err = execute(append([]string{"skills"}, args...))
	os.Stdout = stdout
	w.Close() //nolint:errcheck // test pipe
	return <-done, err
}

// skillsEnv clears the mode env vars and points the store at a missing path.
func skillsEnv(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	for _, name := range []string{"TREBI_STATE_DIR", "TREBI_CACHE_DIR"} {
		t.Setenv(name, "")
		os.Unsetenv(name) //nolint:errcheck // t.Setenv restores it
	}
	missing := filepath.Join(t.TempDir(), "missing")
	t.Setenv("WHATSAPP_CLI_STORE_DIR", missing)
	return missing
}

func TestSkills(t *testing.T) {
	missing := skillsEnv(t)
	setupDir := t.TempDir()
	if _, err := runSkills(t, "--setup", setupDir); err != nil {
		t.Fatalf("skills --setup: %v", err)
	}
	wantPtr, err := newSkill(newRootCmd(&rootFlags{})).Pointer()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(setupDir, "whatsapp-cli", "SKILL.md")); err != nil || string(got) != string(wantPtr) {
		t.Fatalf("skills --setup = %q, %v; want %q", got, err, wantPtr)
	}
	exportDir := t.TempDir()
	if _, err := runSkills(t, "--export", exportDir); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	if des, err := os.ReadDir(exportDir); err != nil || len(des) != 1 || des[0].Name() != "whatsapp-cli" || !des[0].IsDir() {
		t.Fatalf("skills --export layout: %v, %v", des, err)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "whatsapp-cli", "SKILL.md")); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	for _, args := range [][]string{
		{},
		{"send"},
		{"commands"},
		{"commands", "messages", "list"},
	} {
		if out, err := runSkills(t, args...); err != nil || out == "" {
			t.Fatalf("skills %v: %v\n%s", args, err, out)
		}
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("skills made the store: %v", err)
	}

	out, err := runSkills(t, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Bin string `json:"bin"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || doc.Bin != "whatsapp-cli" {
		t.Fatalf("skills --json: %v %q", err, out)
	}

	out, _ = runSkills(t, "commands", "send")
	for _, s := range []string{"`text`", "`file`"} {
		if !strings.Contains(out, s) {
			t.Errorf("skills commands send has no %s:\n%s", s, out)
		}
	}
	out, _ = runSkills(t)
	if !strings.Contains(out, "whatsapp-cli skills whatsapp-cli") || !strings.Contains(out, "whatsapp-cli skills commands") {
		t.Fatalf("skills: no topic command or no reference pointer:\n%s", out)
	}
	if _, err := runSkills(t, "nope"); err == nil {
		t.Fatal("skills nope must fail")
	}
}

func TestSkillsValidate(t *testing.T) {
	if err := newSkill(newRootCmd(&rootFlags{})).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSkillsTrebiMode(t *testing.T) {
	skillsEnv(t)
	state := t.TempDir()
	t.Setenv("TREBI_STATE_DIR", state)
	out, err := runSkills(t)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"sync --once", "skills setup", "skills listen"} {
		if strings.Contains(out, s) {
			t.Errorf("skills has %q", s)
		}
	}
	out, err = runSkills(t, "commands")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"--store", "`listen`", "`auth`", "`sync`", "`doctor`", "`serve`"} {
		if strings.Contains(out, s) {
			t.Errorf("skills commands has %q", s)
		}
	}
	if _, err := runSkills(t, "setup"); err == nil {
		t.Error("skills setup must fail: the topic is standalone")
	}
	if got := entries(t, state); len(got) != 0 {
		t.Fatalf("skills wrote the state folder: %v", got)
	}
}
