package skill

import (
	"bytes"
	"io/fs"
	"os"
	"testing"
)

const catalogDir = "../../../../catalog/infisical/skill"

func TestFilesMatchCatalog(t *testing.T) {
	read := func(fsys fs.FS) map[string][]byte {
		t.Helper()
		out := map[string][]byte{}
		err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			out[p], err = fs.ReadFile(fsys, p)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	got, want := read(Files()), read(os.DirFS(catalogDir))
	for p, w := range want {
		if !bytes.Equal(got[p], w) {
			t.Errorf("internal/skill/files/%s differs from catalog/infisical/skill/%s; run go generate ./internal/skill", p, p)
		}
	}
	for p := range got {
		if _, ok := want[p]; !ok {
			t.Errorf("internal/skill/files/%s is not in catalog/infisical/skill; run go generate ./internal/skill", p)
		}
	}
}
