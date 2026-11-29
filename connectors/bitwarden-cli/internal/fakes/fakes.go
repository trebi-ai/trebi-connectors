// Package fakes puts the fake rbw of scripts/fakes on PATH for the tests.
// A test never reaches the real rbw or the real vault.
package fakes

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Install copies the fake rbw to a temp folder, puts that folder first on
// PATH, and gives the test its own HOME and vault folder. It returns the vault
// folder: calls.log and the items are there.
func Install(t testing.TB) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	src := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "scripts", "fakes", "rbw")
	body, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "rbw"), body, 0o755); err != nil {
		t.Fatal(err)
	}
	vault := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir())
	t.Setenv("FAKE_RBW_DIR", vault)
	t.Setenv("RBW_PROFILE", "")
	t.Setenv("TREBI_STATE_DIR", "")
	t.Setenv("TREBI_CACHE_DIR", "")
	return vault
}

// Lock makes the fake vault locked, as if rbw lock ran.
func Lock(t testing.TB, vault string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(vault, "locked"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Calls returns the log of the calls that the fake got: argv and env.
func Calls(t testing.TB, vault string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(vault, "calls.log"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// Password reads the stored password of the item with this id.
func Password(t testing.TB, vault, id string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(vault, "items", id, "password"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(b), "\n")
}
