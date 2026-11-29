package skill

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestCopyMatchesCatalog(t *testing.T) {
	want, err := os.ReadFile("../../../../catalog/bitwarden/skill/SKILL.md")
	if err != nil {
		t.Fatalf("read the catalog file: %v", err)
	}
	if !bytes.Equal(raw, want) {
		t.Fatal("internal/skill/SKILL.md differs from catalog/bitwarden/skill/SKILL.md; run go generate ./internal/skill")
	}
}

func TestBody(t *testing.T) {
	if b := Body(); strings.HasPrefix(b, "---") || !strings.HasPrefix(b, "# bitwarden-cli") {
		t.Fatalf("Body starts with %q", b[:20])
	}
}
