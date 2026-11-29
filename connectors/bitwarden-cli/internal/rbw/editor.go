package rbw

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// EditorName is the program name that selects the editor mode.
const EditorName = "bitwarden-editor"

// editorFD is the pipe of the value in the process of rbw and in its editor.
const editorFD = 3

// The modes of the editor. The pipe starts with the mode and a newline, and
// the rest is the value.
const (
	ModeAdd      = "add"      // a new item: the file holds only the password
	ModePassword = "password" // replace the password and keep the notes
	ModeNotes    = "notes"    // replace the notes and keep the password
)

// RunEditor runs the editor mode when the program name is EditorName. rbw
// gives the file of the item as the only argument. It reports whether it
// handled the call.
func RunEditor(args []string) (bool, error) {
	if len(args) == 0 || filepath.Base(args[0]) != EditorName {
		return false, nil
	}
	if len(args) != 2 {
		return true, errors.New("usage: " + EditorName + " FILE")
	}
	return true, WriteEditorFile(args[1], os.NewFile(editorFD, "value"))
}

// WriteEditorFile reads the mode and the value from in and writes them into
// the file that rbw made. The first line of the file is the password, and the
// rest is the notes.
func WriteEditorFile(path string, in io.Reader) error {
	payload, err := io.ReadAll(in)
	if err != nil {
		return fmt.Errorf("read the value: %w", err)
	}
	mode, value, _ := strings.Cut(string(payload), "\n")
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	first, rest, _ := strings.Cut(string(old), "\n")
	var out string
	switch mode {
	case ModeAdd:
		out = value + "\n"
	case ModePassword:
		out = value + "\n" + rest
	case ModeNotes:
		out = first + "\n\n" + value + "\n"
	default:
		return fmt.Errorf("unknown editor mode %q", mode)
	}
	return os.WriteFile(path, []byte(out), 0o600)
}
