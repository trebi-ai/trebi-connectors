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

	"github.com/trebi-ai/trebi-connectors/connectors/infisical-cli/internal/fakes"
	"github.com/trebi-ai/trebi-connectors/sdk"
)

func run(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	root := New("test")
	var out bytes.Buffer
	root.Writer = &out
	root.Reader = strings.NewReader(stdin)
	err := root.Run(context.Background(), append([]string{"infisical-cli"}, args...))
	return out.String(), err
}

func TestGetListSetUpdateDelete(t *testing.T) {
	fakes.Install(t)
	out, err := run(t, "", "get", "ocral/dev/_/API_KEY", "ocral/dev/_/MAC_PASSWORD")
	if err != nil || out != "api-key-not-real\nmac-pass-not-real\n" {
		t.Fatalf("get: %q, %v", out, err)
	}
	if _, err := run(t, "", "get", "ocral/dev/_/NOPE"); err == nil {
		t.Error("get of a missing ref worked")
	}
	out, err = run(t, "", "list", "--folder", "ocral/dev", "--limit", "3")
	if err != nil {
		t.Fatal(err)
	}
	var page sdk.SecretPage
	if err := json.Unmarshal([]byte(out), &page); err != nil || page.Total != 4 || len(page.Items) != 3 || page.Next == "" {
		t.Fatalf("list: %s, %v", out, err)
	}
	if _, err := run(t, "set-value-not-real\n", "set", "--folder", "ocral/dev/_", "--from-file", "-", "CARD"); err != nil {
		t.Fatal(err)
	}
	if out, _ = run(t, "", "get", "ocral/dev/_/CARD"); out != "set-value-not-real\n" {
		t.Fatalf("after set: %q", out)
	}
	file := filepath.Join(t.TempDir(), "v")
	if err := os.WriteFile(file, []byte("second-not-real\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "", "update", "--from-file", file, "ocral/dev/_/CARD"); err != nil {
		t.Fatal(err)
	}
	if out, _ = run(t, "", "get", "ocral/dev/_/CARD"); out != "second-not-real\n" {
		t.Fatalf("after update: %q", out)
	}
	if _, err := run(t, "", "delete", "ocral/dev/_/CARD"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "", "get", "ocral/dev/_/CARD"); err == nil {
		t.Error("the secret is still there")
	}
}

func TestLoggedOutSaysLogin(t *testing.T) {
	store := fakes.Install(t)
	fakes.LogOut(t, store)
	_, err := run(t, "", "get", "ocral/dev/_/API_KEY")
	if err == nil || !strings.Contains(err.Error(), "Log in") {
		t.Fatalf("error %v", err)
	}
}

func TestTrebiModeRefusesConfigWrite(t *testing.T) {
	store := fakes.Install(t)
	t.Setenv(sdk.EnvStateDir, t.TempDir())
	for _, args := range [][]string{
		{"set", "--folder", "ocral/dev/_", "--from-file", "-", "THING"},
		{"update", "--from-file", "-", "ocral/dev/_/API_KEY"},
		{"delete", "ocral/dev/_/API_KEY"},
	} {
		if _, err := run(t, "x\n", args...); !errors.Is(err, sdk.ErrSetInTrebi) {
			t.Errorf("%v: %v", args, err)
		}
	}
	for _, flag := range []string{"--profile", "--domain"} {
		if _, err := run(t, "", flag, "x", "get", "ocral/dev/_/API_KEY"); !errors.Is(err, sdk.ErrTrebiSets) {
			t.Errorf("%s: %v", flag, err)
		}
	}
	if out, err := run(t, "", "get", "ocral/dev/_/API_KEY"); err != nil || out != "api-key-not-real\n" {
		t.Errorf("a read in Trebi mode: %q, %v", out, err)
	}
	if strings.Contains(fakes.Calls(t, store), "ARGV secrets set") || strings.Contains(fakes.Calls(t, store), "ARGV secrets delete") {
		t.Error("a refused command reached infisical")
	}
}

func TestProfileAndDomainStandalone(t *testing.T) {
	store := fakes.Install(t)
	if _, err := run(t, "", "--profile", "work", "--domain", "https://eu.example.com", "get", "ocral/dev/_/API_KEY"); err != nil {
		t.Fatal(err)
	}
	log := fakes.Calls(t, store)
	if !strings.Contains(log, "INFISICAL_PROFILE=work") || !strings.Contains(log, "INFISICAL_DOMAIN=https://eu.example.com") {
		t.Error("infisical got no profile or no domain")
	}
}

func TestTrebiModeDropsLoginEnv(t *testing.T) {
	store := fakes.Install(t)
	t.Setenv(sdk.EnvStateDir, t.TempDir())
	t.Setenv("INFISICAL_TOKEN", "token-not-real")
	t.Setenv("INFISICAL_PROFILE", "work")
	t.Setenv("INFISICAL_DOMAIN", "https://eu.example.com")
	if _, err := run(t, "", "get", "ocral/dev/_/API_KEY"); err != nil {
		t.Fatal(err)
	}
	log := fakes.Calls(t, store)
	if strings.Contains(log, "token-not-real") || strings.Contains(log, "INFISICAL_PROFILE=work") {
		t.Error("Trebi mode passed a login variable to infisical")
	}
	if !strings.Contains(log, "INFISICAL_DOMAIN=https://eu.example.com") {
		t.Error("Trebi mode dropped the domain input")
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
	if got, err := os.ReadFile(filepath.Join(setupDir, "infisical-cli", "SKILL.md")); err != nil || string(got) != string(wantPtr) {
		t.Fatalf("skills --setup = %q, %v; want %q", got, err, wantPtr)
	}
	exportDir := t.TempDir()
	if _, err := run(t, "", "skills", "--export", exportDir); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	if des, err := os.ReadDir(exportDir); err != nil || len(des) != 1 || des[0].Name() != "infisical-cli" || !des[0].IsDir() {
		t.Fatalf("skills --export layout: %v, %v", des, err)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "infisical-cli", "SKILL.md")); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	out, err := run(t, "", "skills")
	if err != nil || !strings.Contains(out, "Infisical") || !strings.Contains(out, "infisical-cli skills commands") {
		t.Fatalf("skills: %q, %v", out, err)
	}
	out, err = run(t, "", "skills", "--json")
	var doc map[string]any
	if err != nil || json.Unmarshal([]byte(out), &doc) != nil || doc["bin"] != "infisical-cli" {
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
	if err := root.Run(context.Background(), []string{"infisical-cli", "skill"}); err == nil || !strings.Contains(err.Error(), "No help topic for 'skill'") {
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
	if err != nil || strings.Contains(out, "--profile") || strings.Contains(out, "--domain") {
		t.Fatalf("skills commands in Trebi mode: %q, %v", out, err)
	}
	if out, err = run(t, "", "skills", "commands", "get"); err != nil || strings.Contains(out, "--profile") {
		t.Fatalf("skills commands get in Trebi mode: %q, %v", out, err)
	}
}
