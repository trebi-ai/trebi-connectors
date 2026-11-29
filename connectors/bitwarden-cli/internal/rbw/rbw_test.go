package rbw

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditorHelperWritesValue(t *testing.T) {
	cases := []struct{ name, mode, old, value, want string }{
		{"add", ModeAdd, "\n# help\n", "pw-not-real", "pw-not-real\n"},
		{"password keeps notes", ModePassword, "old\n\nthe notes\n", "pw-not-real", "pw-not-real\n\nthe notes\n"},
		{"notes keep password", ModeNotes, "old\n\nthe notes\n", "new notes\nline two", "old\n\nnew notes\nline two\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "edit")
			if err := os.WriteFile(path, []byte(c.old), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := WriteEditorFile(path, strings.NewReader(c.mode+"\n"+c.value)); err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(path)
			if string(got) != c.want {
				t.Errorf("file %q, want %q", got, c.want)
			}
			if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
				t.Errorf("mode %v", fi.Mode().Perm())
			}
		})
	}
}

func TestEditorHelperRefusesUnknownMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "edit")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteEditorFile(path, strings.NewReader("other\nx")); err == nil {
		t.Fatal("an unknown mode worked")
	}
}

func TestRunEditorIgnoresOtherNames(t *testing.T) {
	if handled, _ := RunEditor([]string{"/bin/bitwarden-cli", "get"}); handled {
		t.Fatal("handled a call with another name")
	}
	if handled, err := RunEditor([]string{"/tmp/x/" + EditorName}); !handled || err == nil {
		t.Fatalf("no file argument: handled %v, err %v", handled, err)
	}
}

func TestLookup(t *testing.T) {
	ix := NewIndex([]Entry{
		{ID: "1", Name: "A", Folder: "F"},
		{ID: "2", Name: "Loose"},
		{ID: "3", Name: "Dup", Folder: "F"},
		{ID: "4", Name: "Dup", Folder: "F"},
		{ID: "5", Name: "x#y", Folder: "F"},
	})
	cases := []struct {
		ref, id, field string
		found          Found
	}{
		{"F/A", "1", "password", Unique},
		{"F/A#username", "1", "username", Unique},
		{"F/A#", "1", "password", Unique},
		{"Loose", "2", "password", Unique},
		{"F/Dup", "3", "password", Ambiguous},
		{"F/x#y", "5", "password", Unique},
		{"F/None", "", "", Missing},
	}
	for _, c := range cases {
		e, field, found := ix.Lookup(c.ref)
		if found != c.found || e.ID != c.id || field != c.field {
			t.Errorf("%s: %+v %q %v", c.ref, e, field, found)
		}
	}
}
