package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trebi-ai/trebi-connectors/connectors/github-cli/cmd"
)

// build makes the archive layout in a new folder: github-cli, its copies
// gh and github-op, and a fake gh-bin that prints its args and token.
func build(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	out := filepath.Join(dir, "github-cli")
	if b, err := exec.Command("go", "build", "-o", out, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, b)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"gh", "github-op"} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o755); err != nil { //nolint:gosec // a program
			t.Fatal(err)
		}
	}
	bin := "#!/bin/sh\necho \"args=$* token=$GH_TOKEN host=$GH_HOST\"\n"
	if err := os.WriteFile(filepath.Join(dir, "gh-bin"), []byte(bin), 0o755); err != nil { //nolint:gosec // a program
		t.Fatal(err)
	}
	return dir
}

func runIn(dir, name, stdin string, env ...string) (string, string, int) {
	cmd := exec.Command(filepath.Join(dir, name))
	cmd.Env = append([]string{"PATH=/usr/bin:/bin", "HOME=" + dir}, env...)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	}
	return out.String(), errb.String(), code
}

func TestProgramNames(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the program")
	}
	dir := build(t)
	state := t.TempDir()

	out, errs, code := runIn(dir, "gh", "", "TREBI_STATE_DIR="+state, "GITHUB_TOKEN=conn", "GH_TOKEN=personal")
	if code != 0 || strings.TrimSpace(out) != "args= token=conn host=github.com" {
		t.Fatalf("gh in Trebi: %d %q %q", code, out, errs)
	}
	cmd := exec.Command(filepath.Join(dir, "gh"), "pr", "list")
	cmd.Env = []string{"PATH=/usr/bin:/bin", "TREBI_STATE_DIR=" + state, "GITHUB_TOKEN=conn"}
	if b, err := cmd.Output(); err != nil || strings.TrimSpace(string(b)) != "args=pr list token=conn host=github.com" {
		t.Fatalf("gh args: %q %v", b, err)
	}

	cmd = exec.Command(filepath.Join(dir, "gh"), "auth", "token")
	cmd.Env = []string{"PATH=/usr/bin:/bin", "TREBI_STATE_DIR=" + state, "GITHUB_TOKEN=conn"}
	var ee *exec.ExitError
	if b, err := cmd.CombinedOutput(); !errors.As(err, &ee) || ee.ExitCode() != 2 || !strings.Contains(string(b), "not allowed in Trebi") {
		t.Fatalf("gh auth token must be refused: %q %v", b, err)
	}

	out, _, code = runIn(dir, "gh", "", "GH_TOKEN=personal")
	if code != 0 || strings.TrimSpace(out) != "args= token=personal host=" {
		t.Fatalf("gh outside Trebi runs unchanged: %d %q", code, out)
	}

	out, _, _ = runIn(dir, "github-op", "", "GITHUB_TOKEN=x")
	if !strings.Contains(out, "rerun_workflow") {
		t.Fatalf("github-op lists the operations: %q", out)
	}
	cmd = exec.Command(filepath.Join(dir, "github-op"), "search")
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "GITHUB_TOKEN=x"}
	cmd.Stdin = strings.NewReader(`{"limit":5}`)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	var line struct {
		Error string `json:"error"`
	}
	if !errors.As(err, &ee) || ee.ExitCode() != 2 || json.Unmarshal(stderr.Bytes(), &line) != nil || line.Error != "query is required" {
		t.Fatalf("github-op search with no query: %v %q", err, stderr.String())
	}
}

// skillsEnv clears the token and mode env, and sets HOME to a temp folder
// with a config file that is not JSON.
func skillsEnv(t *testing.T) {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	for _, k := range []string{"TREBI_STATE_DIR", "TREBI_CACHE_DIR", "GITHUB_TOKEN", "GH_TOKEN"} {
		t.Setenv(k, "")
		os.Unsetenv(k) //nolint:errcheck // t.Setenv restores it
	}
	dir := filepath.Join(h, ".cli-tools", "github-cli")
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
	err := app.Run(append([]string{"github-cli"}, args...))
	return out.String(), err
}

func TestSkills(t *testing.T) {
	skillsEnv(t)
	setupDir := t.TempDir()
	if _, err := runApp(t, "skills", "--setup", setupDir); err != nil {
		t.Fatalf("skills --setup: %v", err)
	}
	wantPtr, err := cmd.NewSkill(newApp()).Pointer()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(setupDir, "github-cli", "SKILL.md")); err != nil || string(got) != string(wantPtr) {
		t.Fatalf("skills --setup = %q, %v; want %q", got, err, wantPtr)
	}
	exportDir := t.TempDir()
	if _, err := runApp(t, "skills", "--export", exportDir); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	if des, err := os.ReadDir(exportDir); err != nil || len(des) != 1 || des[0].Name() != "github-cli" || !des[0].IsDir() {
		t.Fatalf("skills --export layout: %v, %v", des, err)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "github-cli", "SKILL.md")); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	if _, err := runApp(t, "whoami"); err == nil {
		t.Fatal("whoami must fail with a bad config file")
	}

	// A gh login in Trebi mode: the root Before would run gh auth token.
	bin, state := t.TempDir(), t.TempDir()
	ran := filepath.Join(t.TempDir(), "gh-ran")
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\ntouch "+ran+"\necho tok\n"), 0o755); err != nil { //nolint:gosec // a program
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "auth.json"), []byte(`{"source":"gh"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TREBI_STATE_DIR", state)
	for _, args := range [][]string{
		{"skills"},
		{"skills", "--json"},
		{"skills", "events"},
		{"skills", "operations"},
		{"skills", "commands"},
		{"skills", "commands", "repos", "list"},
	} {
		out, err := runApp(t, args...)
		if err != nil || out == "" {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("skills ran gh")
	}

	os.Unsetenv("TREBI_STATE_DIR") //nolint:errcheck // t.Setenv restores it
	out, err := runApp(t, "skills")
	if err != nil || !strings.Contains(out, "github-cli skills github-cli") || !strings.Contains(out, "github-cli skills commands") {
		t.Fatalf("skills: no topic command or no reference pointer: %v\n%s", err, out)
	}
	out, err = runApp(t, "skills", "commands", "repos")
	if err != nil || !strings.Contains(out, "list") {
		t.Fatalf("skills commands repos must list list: %v\n%s", err, out)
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
	skillsEnv(t)
	state := t.TempDir()
	t.Setenv("TREBI_STATE_DIR", state)
	out, err := runApp(t, "skills")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "--token") || strings.Contains(out, "config.json") {
		t.Errorf("skills has standalone text:\n%s", out)
	}
	out, err = runApp(t, "skills", "commands")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"--token", "`serve`", "`skills`"} {
		if strings.Contains(out, s) {
			t.Errorf("skills commands has %q:\n%s", s, out)
		}
	}
	if entries, _ := os.ReadDir(state); len(entries) != 0 {
		t.Fatalf("skills wrote the state folder: %v", entries)
	}
}
