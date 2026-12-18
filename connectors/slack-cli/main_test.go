package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trebi-ai/trebi-connectors/connectors/slack-cli/cmd"
	"github.com/trebi-ai/trebi-connectors/connectors/slack-cli/internal/config"
	"github.com/trebi-ai/trebi-connectors/connectors/slack-cli/internal/spec"
)

// runCLI runs the CLI against a fake Slack server and returns stdout.
func runCLI(t *testing.T, h http.HandlerFunc, args ...string) (string, error) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	t.Setenv("SLACK_API_URL", srv.URL)

	// A config with one session workspace so no selection flag is needed.
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	t.Setenv("SLACK_CLI_CONFIG", path)
	cfg := &config.Config{Workspace: "acme"}
	cfg.Set("acme", config.Workspace{Token: "xoxb-test", TeamID: "T1", Domain: "acme", URL: "https://acme.slack.com/", UserID: "U1"})
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	s, err := spec.Load()
	if err != nil {
		t.Fatal(err)
	}
	app := newApp(cfg, s)
	var buf bytes.Buffer
	app.Writer = &buf
	err = app.Run(context.Background(), append([]string{"slack-cli"}, args...))
	return buf.String(), err
}

func TestE2EAPIPassthrough(t *testing.T) {
	out, err := runCLI(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/auth.test") {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.Write([]byte(`{"ok":true,"team":"Acme","user":"bot"}`))
	}, "--json", "api", "auth.test")
	if err != nil {
		t.Fatal(err)
	}
	var resp map[string]any
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		t.Fatalf("output not JSON: %q", out)
	}
	if resp["team"] != "Acme" {
		t.Errorf("team = %v", resp["team"])
	}
}

func TestE2ETypedFlags(t *testing.T) {
	// chat.postMessage with typed flags from the spec.
	out, err := runCLI(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat.postMessage") {
			t.Errorf("path = %s", r.URL.Path)
		}
		_ = r.ParseForm()
		if r.PostForm.Get("channel") != "C123" {
			t.Errorf("channel = %q", r.PostForm.Get("channel"))
		}
		if r.PostForm.Get("text") != "hello" {
			t.Errorf("text = %q", r.PostForm.Get("text"))
		}
		w.Write([]byte(`{"ok":true,"ts":"1.2","channel":"C123"}`))
	}, "--json", "--no-resolve", "chat", "post-message", "--channel", "C123", "--text", "hello")
	if err != nil {
		t.Fatal(err)
	}
	var resp map[string]any
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		t.Fatalf("output not JSON: %q", out)
	}
	if resp["ts"] != "1.2" {
		t.Errorf("ts = %v", resp["ts"])
	}
}

func TestE2EAPIError(t *testing.T) {
	_, err := runCLI(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ok":false,"error":"channel_not_found"}`))
	}, "api", "conversations.info", "--param", "channel=C0")
	if err == nil || !strings.Contains(err.Error(), "channel_not_found") {
		t.Fatalf("want channel_not_found error, got %v", err)
	}
}

func TestE2EListenCount(t *testing.T) {
	// A bot token cannot open a socket; poll mode needs --channel. One message
	// then --count 1 stops. The baseline is the first poll (emits nothing), so
	// the new message arrives on the second poll.
	var phase int
	out, err := runCLI(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if !strings.HasSuffix(r.URL.Path, "/conversations.history") {
			w.Write([]byte(`{"ok":true}`))
			return
		}
		if phase == 0 {
			phase = 1
			w.Write([]byte(`{"ok":true,"messages":[]}`))
			return
		}
		w.Write([]byte(`{"ok":true,"messages":[{"type":"message","ts":"5.5","user":"U2","text":"ping","channel":"C1"}]}`))
	}, "--no-resolve", "listen", "--channel", "C1", "--poll-interval", "100ms", "--count", "1", "--timeout", "5s")
	if err != nil {
		t.Fatal(err)
	}
	var e map[string]any
	line := strings.TrimSpace(out)
	if err := json.Unmarshal([]byte(line), &e); err != nil {
		t.Fatalf("listen output not JSON line: %q", out)
	}
	if e["text"] != "ping" || e["channel"] != "C1" {
		t.Errorf("event = %v", e)
	}
}

// runMain runs the CLI as main does and returns what it prints on stdout.
func runMain(t *testing.T, args ...string) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r) //nolint:errcheck // the test reads what it gets
		done <- string(b)
	}()
	err = run(context.Background(), append([]string{"slack-cli"}, args...))
	os.Stdout = stdout
	w.Close() //nolint:errcheck // a pipe
	return <-done, err
}

// badHome sets HOME to a temp folder with a config file that is not TOML,
// and clears the mode env vars.
func badHome(t *testing.T) {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	for _, k := range []string{"TREBI_STATE_DIR", "TREBI_CACHE_DIR", "SLACK_CLI_CONFIG", "SLACK_WORKSPACE"} {
		t.Setenv(k, "")
		os.Unsetenv(k) //nolint:errcheck // t.Setenv restores it
	}
	dir := filepath.Join(h, ".cli-tools", "slack-cli")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("workspace = [not toml"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSkills(t *testing.T) {
	badHome(t)
	setupDir := t.TempDir()
	if _, err := runMain(t, "skills", "--setup", setupDir); err != nil {
		t.Fatalf("skills --setup: %v", err)
	}
	s, err := spec.Load()
	if err != nil {
		t.Fatal(err)
	}
	wantPtr, err := cmd.NewSkill(newApp(config.New(""), s)).Pointer()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(setupDir, "slack-cli", "SKILL.md")); err != nil || string(got) != string(wantPtr) {
		t.Fatalf("skills --setup = %q, %v; want %q", got, err, wantPtr)
	}
	exportDir := t.TempDir()
	if _, err := runMain(t, "skills", "--export", exportDir); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	if des, err := os.ReadDir(exportDir); err != nil || len(des) != 1 || des[0].Name() != "slack-cli" || !des[0].IsDir() {
		t.Fatalf("skills --export layout: %v, %v", des, err)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "slack-cli", "SKILL.md")); err != nil {
		t.Fatalf("skills --export: %v", err)
	}
	if _, err := runMain(t, "auth", "list"); err == nil {
		t.Fatal("auth list must fail with a bad config file")
	}
	for _, args := range [][]string{
		{"skills"},
		{"skills", "--json"},
		{"skills", "setup"},
		{"skills", "trebi"},
		{"skills", "commands"},
		{"skills", "commands", "op", "search"},
	} {
		out, err := runMain(t, args...)
		if err != nil || out == "" {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	out, _ := runMain(t, "skills")
	if !strings.Contains(out, "slack-cli skills slack-cli") || !strings.Contains(out, "slack-cli skills commands") {
		t.Fatalf("skills: no topic command or no reference pointer:\n%s", out)
	}
	out, err = runMain(t, "skills", "commands", "chat")
	if err != nil || !strings.Contains(out, "`post-message`") {
		t.Fatalf("skills commands chat: %v\n%s", err, out)
	}
	if _, err := runMain(t, "skills", "nope"); err == nil {
		t.Fatal("skills nope must fail")
	}
}

func TestSkillsValidate(t *testing.T) {
	s, err := spec.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.NewSkill(newApp(config.New(""), s)).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSkillsTrebiMode(t *testing.T) {
	badHome(t)
	state := t.TempDir()
	t.Setenv("TREBI_STATE_DIR", state)
	out, err := runMain(t, "skills")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"auth import", "skills setup", "skills listen"} {
		if strings.Contains(out, s) {
			t.Errorf("skills has %q", s)
		}
	}
	out, err = runMain(t, "skills", "commands")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"`listen`", "`serve`", "`skills`"} {
		if strings.Contains(out, s) {
			t.Errorf("skills commands has %q", s)
		}
	}
	out, err = runMain(t, "skills", "commands", "auth")
	if err != nil || strings.Contains(out, "`import`") || !strings.Contains(out, "`list`") {
		t.Errorf("skills commands auth: %v\n%s", err, out)
	}
	if _, err := runMain(t, "skills", "listen"); err == nil {
		t.Error("skills listen must fail: the topic is standalone")
	}
	if entries, _ := os.ReadDir(state); len(entries) != 0 {
		t.Fatalf("skills wrote the state folder: %v", entries)
	}
}
