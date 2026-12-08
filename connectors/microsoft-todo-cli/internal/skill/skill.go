// Package skill holds a copy of catalog/microsoft-todo/skill. Edit the catalog
// folder, then run go generate ./internal/skill.
package skill

import (
	"embed"
	"io/fs"
)

//go:generate sh -c "rm -rf files && cp -R ../../../../catalog/microsoft-todo/skill files"

//go:embed files
var files embed.FS

// Files gives the skill folder: SKILL.md and references/*.md.
func Files() fs.FS {
	sub, err := fs.Sub(files, "files")
	if err != nil {
		panic(err)
	}
	return sub
}
