package config

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trebi-ai/trebi-connectors/sdk"
)

// fakeGH writes a gh script to a new folder. It prints token, or fails
// when token is empty. It also fails when it sees a token env, so a test
// proves that the child env has none.
func fakeGH(t *testing.T, token string) string {
	t.Helper()
	dir := t.TempDir()
	body := "#!/bin/sh\n[ -n \"$GH_TOKEN$GITHUB_TOKEN$TREBI_STATE_DIR\" ] && { echo leak >&2; exit 3; }\n[ \"$*\" = \"auth token -h github.com\" ] || exit 2\n"
	if token == "" {
		body += "echo 'not logged in' >&2\nexit 1\n"
	} else {
		body += "echo " + token + "\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(body), 0o755); err != nil { //nolint:gosec // a test script must run
		t.Fatal(err)
	}
	return dir
}

func TestResolveTrebiMode(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv(sdk.EnvStateDir, dir)
	t.Setenv(sdk.EnvLoginDir, dir)
	t.Setenv(EnvToken, "")
	t.Setenv(EnvGHToken, "gh-standalone")
	t.Setenv("PATH", fakeGH(t, "from-gh"))
	if _, err := Resolve(ctx, "flag"); !errors.Is(err, sdk.ErrTrebiSets) {
		t.Fatalf("--token in Trebi mode: %v", err)
	}
	s, err := Resolve(ctx, "")
	if err != nil || s.Token != "" || !s.Trebi || s.Login == nil {
		t.Fatalf("empty state must give no token, and GH_TOKEN is standalone only: %+v %v", s, err)
	}
	if err := s.Login.Save(LoginRecord{Source: SourceDevice, Token: "from-device"}); err != nil {
		t.Fatal(err)
	}
	if s, _ := Resolve(ctx, ""); s.Token != "from-device" || s.Source != SourceDevice || s.Input() {
		t.Fatalf("device login: %+v", s)
	}
	if err := s.Login.Save(LoginRecord{Source: SourceGH}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, AuthFile)); strings.Contains(string(data), "token") { //nolint:errcheck // checked by content
		t.Fatalf("a gh login must keep no token: %s", data)
	}
	if s, _ := Resolve(ctx, ""); s.Token != "from-gh" || s.Source != SourceGH {
		t.Fatalf("gh login: %+v", s)
	}
	t.Setenv("PATH", t.TempDir())
	if s, err := ResolveStored(ctx, ""); err != nil || s.Token != "" || s.Source != SourceGH {
		t.Fatalf("ResolveStored must not run gh: %+v %v", s, err)
	}
	t.Setenv(EnvToken, "from-input")
	if s, _ := Resolve(ctx, ""); s.Token != "from-input" || !s.Input() {
		t.Fatalf("the input wins over the login: %+v", s)
	}
}

func TestResolveLoginHome(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	state := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(sdk.EnvStateDir, state)
	t.Setenv(sdk.EnvLoginDir, "")
	t.Setenv(EnvToken, "")
	t.Setenv("PATH", t.TempDir())
	s, err := Resolve(ctx, "")
	if err != nil || s.Login == nil {
		t.Fatalf("resolve: %+v %v", s, err)
	}
	if err := s.Login.Save(LoginRecord{Source: SourceDevice, Token: "from-home"}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(home, ".cli-tools", "github-cli", AuthFile)); err != nil || !strings.Contains(string(data), "from-home") {
		t.Fatalf("machine login file: %s %v", data, err)
	}
	if s, _ := Resolve(ctx, ""); s.Token != "from-home" {
		t.Fatalf("machine login: %+v", s)
	}
	login := t.TempDir()
	t.Setenv(sdk.EnvLoginDir, login)
	s, _ = Resolve(ctx, "")
	if s.Token != "" {
		t.Fatalf("separate login must start empty: %+v", s)
	}
	if err := s.Login.Save(LoginRecord{Source: SourceDevice, Token: "from-own"}); err != nil {
		t.Fatal(err)
	}
	if s, _ := Resolve(ctx, ""); s.Token != "from-own" {
		t.Fatalf("separate login: %+v", s)
	}
}

func TestResolveGHLoggedOut(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv(sdk.EnvStateDir, dir)
	t.Setenv(sdk.EnvLoginDir, dir)
	t.Setenv(EnvToken, "")
	t.Setenv("PATH", fakeGH(t, ""))
	if err := NewLoginStore(dir).Save(LoginRecord{Source: SourceGH}); err != nil {
		t.Fatal(err)
	}
	s, err := Resolve(ctx, "")
	if err != nil || s.Token != "" || s.Source != SourceGH {
		t.Fatalf("a gh that logged out gives no token and no error: %+v %v", s, err)
	}
}

func TestLegacyLoginIsDevice(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, AuthFile), []byte(`{"token":"old"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	rec, err := NewLoginStore(dir).Load()
	if err != nil || rec.Source != SourceDevice || rec.Token != "old" {
		t.Fatalf("legacy: %+v %v", rec, err)
	}
}

// ghLoginIn searches only path, and skips the folder skip.
func ghLoginIn(path, skip string) *GHLogin {
	return &GHLogin{path: path, skip: skip, wait: ghTimeout}
}

func TestGHLoginSkipsProgramFolder(t *testing.T) {
	ctx := context.Background()
	own := fakeGH(t, "shim")
	user := fakeGH(t, "user")
	g := ghLoginIn(own+string(os.PathListSeparator)+user, own)
	if tok, err := g.Token(ctx); err != nil || tok != "user" {
		t.Fatalf("token: %q %v", tok, err)
	}
	links := t.TempDir()
	if err := os.Symlink(filepath.Join(own, "gh"), filepath.Join(links, "gh")); err != nil {
		t.Fatal(err)
	}
	if tok, err := ghLoginIn(links+string(os.PathListSeparator)+user, own).Token(ctx); err != nil || tok != "user" {
		t.Fatalf("a link to the program gh must not count: %q %v", tok, err)
	}
	if _, err := ghLoginIn(own, own).Token(ctx); !errors.Is(err, ErrGHLoggedOut) {
		t.Fatalf("only the program folder: %v", err)
	}
	t.Setenv(EnvGHToken, "env")
	if tok, err := g.Token(ctx); err != nil || tok != "user" {
		t.Fatalf("the child must get no token env: %q %v", tok, err)
	}
}

func TestGHLoginSlow(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte("#!/bin/sh\nexec sleep 5\n"), 0o755); err != nil { //nolint:gosec // a test script must run
		t.Fatal(err)
	}
	g := ghLoginIn(dir, "")
	g.wait = 100 * time.Millisecond
	if _, err := g.Token(context.Background()); !errors.Is(err, ErrGHSlow) {
		t.Fatalf("a slow gh is not a logout: %v", err)
	}
}

func TestResolveStandalone(t *testing.T) {
	ctx := context.Background()
	t.Setenv(sdk.EnvStateDir, "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv(EnvToken, "")
	t.Setenv(EnvGHToken, "gh")
	if s, _ := Resolve(ctx, "flag"); s.Token != "flag" {
		t.Fatalf("flag: %+v", s)
	}
	if s, _ := Resolve(ctx, ""); s.Token != "gh" || s.Login != nil {
		t.Fatalf("GH_TOKEN: %+v", s)
	}
}
