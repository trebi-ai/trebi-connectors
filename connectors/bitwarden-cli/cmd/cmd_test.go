package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cli "github.com/urfave/cli/v3"

	"github.com/trebi-ai/trebi-connectors/connectors/bitwarden-cli/internal/fakes"
	"github.com/trebi-ai/trebi-connectors/connectors/bitwarden-cli/internal/rbw"
	"github.com/trebi-ai/trebi-connectors/sdk"
)

// TestMain lets the test binary act as the editor that rbw starts.
func TestMain(m *testing.M) {
	if handled, err := rbw.RunEditor(os.Args); handled {
		if err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func run(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	root := New("test")
	var out bytes.Buffer
	root.Writer = &out
	root.Reader = strings.NewReader(stdin)
	err := root.Run(context.Background(), append([]string{"bitwarden-cli"}, args...))
	return out.String(), err
}

func TestGetListSetUpdateDelete(t *testing.T) {
	fakes.Install(t)
	out, err := run(t, "", "get", "Development/Github Fritz", "Development/Github Fritz#username")
	if err != nil || out != "hunter2-not-real\nfritz\n" {
		t.Fatalf("get: %q, %v", out, err)
	}
	if _, err := run(t, "", "get", "Development/Nothing"); err == nil {
		t.Error("get of a missing ref worked")
	}
	out, err = run(t, "", "list", "--folder", "Personal", "--limit", "1")
	if err != nil {
		t.Fatal(err)
	}
	var page sdk.SecretPage
	if err := json.Unmarshal([]byte(out), &page); err != nil || page.Total != 2 || len(page.Items) != 1 || page.Next == "" {
		t.Fatalf("list: %s, %v", out, err)
	}
	if _, err := run(t, "set-value-not-real\n", "set", "--folder", "Personal", "--from-file", "-", "Card"); err != nil {
		t.Fatal(err)
	}
	if out, _ = run(t, "", "get", "Personal/Card"); out != "set-value-not-real\n" {
		t.Fatalf("after set: %q", out)
	}
	file := filepath.Join(t.TempDir(), "v")
	if err := os.WriteFile(file, []byte("second-not-real\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "", "update", "--from-file", file, "Personal/Card"); err != nil {
		t.Fatal(err)
	}
	if out, _ = run(t, "", "get", "Personal/Card"); out != "second-not-real\n" {
		t.Fatalf("after update: %q", out)
	}
	if _, err := run(t, "", "delete", "Personal/Card"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "", "get", "Personal/Card"); err == nil {
		t.Error("the item is still there")
	}
}

func TestLockedVaultSaysUnlock(t *testing.T) {
	vault := fakes.Install(t)
	fakes.Lock(t, vault)
	_, err := run(t, "", "get", "Loose item")
	if err == nil || !strings.Contains(err.Error(), "rbw unlock") {
		t.Fatalf("error %v", err)
	}
}

func TestTrebiModeRefusesConfigWrite(t *testing.T) {
	vault := fakes.Install(t)
	t.Setenv(sdk.EnvStateDir, t.TempDir())
	for _, args := range [][]string{
		{"set", "--from-file", "-", "Thing"},
		{"update", "--from-file", "-", "Loose item"},
		{"delete", "Loose item"},
	} {
		if _, err := run(t, "x\n", args...); !errors.Is(err, sdk.ErrSetInTrebi) {
			t.Errorf("%v: %v", args, err)
		}
	}
	if _, err := run(t, "", "--profile", "work", "get", "Loose item"); !errors.Is(err, sdk.ErrTrebiSets) {
		t.Errorf("--profile: %v", err)
	}
	if out, err := run(t, "", "get", "Loose item"); err != nil || out != "loose-pass-not-real\n" {
		t.Errorf("a read in Trebi mode: %q, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(vault, "items", "0a4")); err != nil {
		t.Errorf("a refused command changed the vault: %v", err)
	}
	if strings.Contains(fakes.Calls(t, vault), "ARGV delete") || strings.Contains(fakes.Calls(t, vault), "ARGV remove") {
		t.Error("a refused command reached rbw")
	}
}

func TestProfileStandalone(t *testing.T) {
	vault := fakes.Install(t)
	if _, err := run(t, "", "--profile", "work", "get", "Loose item"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fakes.Calls(t, vault), "RBW_PROFILE=work") {
		t.Error("rbw got no profile")
	}
}

func TestTrebiModeDropsProfileEnv(t *testing.T) {
	vault := fakes.Install(t)
	t.Setenv(sdk.EnvStateDir, t.TempDir())
	t.Setenv("RBW_PROFILE", "work")
	if _, err := run(t, "", "get", "Loose item"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(fakes.Calls(t, vault), "RBW_PROFILE=work") {
		t.Error("Trebi mode passed RBW_PROFILE to rbw")
	}
}

func TestSkills(t *testing.T) {
	setupDir := t.TempDir()
	if _, err := run(t, "", "skills", "--setup", setupDir); err != nil {
		t.Fatalf("skills --setup: %v", err)
	}
	wantPtr, err := newSkill(New("test")).Pointer()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(setupDir, "bitwarden-cli", "SKILL.md")); err != nil || string(got) != string(wantPtr) {
		t.Fatalf("skills --setup = %q, %v; want %q", got, err, wantPtr)
	}
	exportDir := t.TempDir()
	if _, err := run(t, "", "skills", "--export", exportDir); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	if des, err := os.ReadDir(exportDir); err != nil || len(des) != 1 || des[0].Name() != "bitwarden-cli" || !des[0].IsDir() {
		t.Fatalf("skills --export layout: %v, %v", des, err)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "bitwarden-cli", "SKILL.md")); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	out, err := run(t, "", "skills")
	if err != nil || !strings.Contains(out, "Bitwarden") || !strings.Contains(out, "bitwarden-cli skills commands") {
		t.Fatalf("skills: %q, %v", out, err)
	}
	out, err = run(t, "", "skills", "--json")
	var doc map[string]any
	if err != nil || json.Unmarshal([]byte(out), &doc) != nil || doc["bin"] != "bitwarden-cli" {
		t.Fatalf("skills --json: %q, %v", out, err)
	}
	if out, err = run(t, "", "skills", "commands", "get"); err != nil || !strings.Contains(out, "REF") {
		t.Fatalf("skills commands get: %q, %v", out, err)
	}
	if out, err = run(t, "", "skills", "commands"); err != nil || strings.Contains(out, "`serve`") || !strings.Contains(out, "--profile") {
		t.Fatalf("skills commands: %q, %v", out, err)
	}
	root := New("test")
	root.Writer, root.ErrWriter = &bytes.Buffer{}, &bytes.Buffer{}
	root.ExitErrHandler = func(context.Context, *cli.Command, error) {}
	if err := root.Run(context.Background(), []string{"bitwarden-cli", "skill"}); err == nil || !strings.Contains(err.Error(), "No help topic for 'skill'") {
		t.Fatalf("the old skill command: %v", err)
	}
}

func TestSkillsValidate(t *testing.T) {
	if err := newSkill(New("test")).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSkillsTrebiMode(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv(sdk.EnvStateDir, t.TempDir())
	if _, err := run(t, "", "skills"); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "", "skills", "commands")
	if err != nil || strings.Contains(out, "--profile") {
		t.Fatalf("skills commands in Trebi mode: %q, %v", out, err)
	}
	if out, err = run(t, "", "skills", "commands", "get"); err != nil || strings.Contains(out, "--profile") {
		t.Fatalf("skills commands get in Trebi mode: %q, %v", out, err)
	}
}
