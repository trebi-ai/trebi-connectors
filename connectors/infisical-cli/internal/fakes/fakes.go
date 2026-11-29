// Package fakes puts the fake infisical of scripts/fakes on PATH for the
// tests. A test never reaches the real infisical or a real login.
package fakes

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Install copies the fake infisical to a temp folder, puts that folder first
// on PATH, and gives the test its own HOME and store folder. It returns the
// store folder: calls.log and the secrets are there.
func Install(t testing.TB) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	src := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "scripts", "fakes", "infisical")
	body, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "infisical"), body, 0o755); err != nil {
		t.Fatal(err)
	}
	store := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir())
	t.Setenv("FAKE_INFISICAL_DIR", store)
	for _, name := range []string{"INFISICAL_TOKEN", "INFISICAL_PROFILE", "INFISICAL_DOMAIN", "TREBI_STATE_DIR", "TREBI_CACHE_DIR"} {
		t.Setenv(name, "")
	}
	return store
}

// LogOut makes the fake login end, as if infisical logout ran.
func LogOut(t testing.TB, store string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(store, "loggedout"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Calls returns the log of the calls that the fake got: argv and env.
func Calls(t testing.TB, store string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(store, "calls.log"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// Count returns the number of calls whose argv starts with prefix, for
// example "export".
func Count(t testing.TB, store, prefix string) int {
	t.Helper()
	n := 0
	for _, line := range strings.Split(Calls(t, store), "\n") {
		if strings.HasPrefix(line, "ARGV "+prefix) {
			n++
		}
	}
	return n
}

// SetFiles returns the log of the value files that the fake saw.
func SetFiles(t testing.TB, store string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(store, "setfile.log"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return strings.Fields(strings.ReplaceAll(string(b), "SETFILE ", ""))
}
