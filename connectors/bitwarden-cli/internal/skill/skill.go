// Package skill holds the bitwarden-cli reference (SKILL.md).
// catalog/bitwarden/skill/SKILL.md is the file that people edit. This folder
// keeps a byte-identical copy, because go:embed cannot read a file outside
// the module.
package skill

import (
	_ "embed"
	"strings"
)

//go:generate cp ../../../../catalog/bitwarden/skill/SKILL.md SKILL.md

//go:embed SKILL.md
var raw []byte

// Raw gives a copy of the embedded file, with the frontmatter.
func Raw() []byte { return append([]byte(nil), raw...) }

// Body gives the reference without the frontmatter.
func Body() string {
	s := string(raw)
	if rest, ok := strings.CutPrefix(s, "---\n"); ok {
		if _, body, found := strings.Cut(rest, "\n---\n"); found {
			s = body
		}
	}
	return strings.TrimLeft(s, "\n")
}
