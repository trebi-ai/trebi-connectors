// Package rbw runs the rbw program, the unofficial Bitwarden CLI. rbw keeps
// the vault open in its agent, so each call is fast. A secret value is
// never on argv, never in the env, and never in a log line: a value goes
// to rbw through a pipe that only the editor helper reads.
package rbw

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/trebi-ai/trebi-connectors/sdk"
)

// Names and limits.
const (
	Bin            = "rbw"
	DefaultTimeout = 30 * time.Second
	UnlockTimeout  = 5 * time.Minute
	stderrMax      = 512
)

var (
	// ErrMissing means that rbw is not on PATH.
	ErrMissing = errors.New("rbw is not installed")
	// ErrNotFound means that the entry or the field does not exist.
	ErrNotFound = errors.New("no such entry or field")
)

// ExitError is a failed rbw call. Stderr holds the first line that rbw wrote.
type ExitError struct {
	Sub    string
	Stderr string
}

func (e *ExitError) Error() string {
	if e.Stderr == "" {
		return "rbw " + e.Sub + " failed"
	}
	return "rbw " + e.Sub + " failed: " + e.Stderr
}

// Entry names one vault item. It never holds a value.
type Entry struct {
	ID     string
	Name   string
	Folder string
}

// Ref is the ref of the item: Folder/Name, or Name for an item with no folder.
func (e Entry) Ref() string {
	if e.Folder == "" {
		return e.Name
	}
	return e.Folder + "/" + e.Name
}

// Client runs rbw.
type Client struct {
	env    []string
	tmpDir string // for the editor link; empty is the default temp folder
}

// New makes a client. In Trebi mode it removes RBW_PROFILE, so that only the
// default login of the machine is in use, and it makes the editor link under
// the state folder. Standalone, a profile selects another login.
func New(profile string, trebi bool) *Client {
	env := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "RBW_PROFILE=") {
			env = append(env, kv)
		}
	}
	if profile != "" && !trebi {
		env = append(env, "RBW_PROFILE="+profile)
	}
	c := &Client{env: env}
	if t, ok := sdk.FromEnv(); ok && trebi {
		c.tmpDir = t.StateDir
	}
	return c
}

// capWriter keeps the start of what a program writes.
type capWriter struct {
	buf bytes.Buffer
	max int
}

func (w *capWriter) Write(p []byte) (int, error) {
	if room := w.max - w.buf.Len(); room > 0 {
		w.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (c *Client) run(ctx context.Context, timeout time.Duration, extra []*os.File, env []string, args ...string) ([]byte, error) {
	path, err := exec.LookPath(Bin)
	if err != nil {
		return nil, ErrMissing
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = env
	cmd.ExtraFiles = extra
	var out bytes.Buffer
	stderr := &capWriter{max: stderrMax}
	cmd.Stdout, cmd.Stderr = &out, stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("rbw %s: %w", args[0], ctx.Err())
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			line, _, _ := strings.Cut(strings.TrimSpace(stderr.buf.String()), "\n")
			return nil, &ExitError{Sub: args[0], Stderr: line}
		}
		return nil, err
	}
	return out.Bytes(), nil
}

// Unlocked asks the agent whether the vault is open. It never opens the
// vault, so it never shows a prompt.
func (c *Client) Unlocked(ctx context.Context) (bool, error) {
	_, err := c.run(ctx, DefaultTimeout, nil, c.env, "unlocked")
	var ee *ExitError
	switch {
	case err == nil:
		return true, nil
	case errors.As(err, &ee):
		return false, nil
	}
	return false, err
}

// Unlock runs rbw unlock. The prompt of rbw opens on this machine, and the
// call waits until the user answers.
func (c *Client) Unlock(ctx context.Context) error {
	_, err := c.run(ctx, UnlockTimeout, nil, c.env, "unlock")
	return err
}

// List gives the id, the name, and the folder of each item. The caller
// must know that the vault is open.
func (c *Client) List(ctx context.Context) ([]Entry, error) {
	out, err := c.run(ctx, DefaultTimeout, nil, c.env, "list", "--fields", "id,name,folder")
	if err != nil {
		return nil, err
	}
	var entries []Entry
	for _, line := range strings.Split(string(out), "\n") {
		cols := strings.Split(line, "\t")
		if len(cols) < 2 || cols[0] == "" || cols[1] == "" {
			continue
		}
		e := Entry{ID: cols[0], Name: cols[1]}
		if len(cols) > 2 {
			e.Folder = cols[2]
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// Get reads one field of the item with this id. The default field is the
// password.
func (c *Client) Get(ctx context.Context, id, field string) (string, error) {
	args := []string{"get"}
	if field != "" && field != "password" {
		args = append(args, "--field", field)
	}
	out, err := c.run(ctx, DefaultTimeout, nil, c.env, append(args, "--", id)...)
	if err != nil {
		var ce *ExitError
		if errors.As(err, &ce) {
			low := strings.ToLower(ce.Stderr)
			if strings.Contains(low, "not found") || strings.Contains(low, "no entry") || strings.Contains(low, "no such") {
				return "", ErrNotFound
			}
		}
		return "", err
	}
	value := strings.TrimSuffix(string(out), "\n")
	if value == "" {
		return "", ErrNotFound
	}
	return value, nil
}

// Remove deletes the item with this id.
func (c *Client) Remove(ctx context.Context, id string) error {
	_, err := c.run(ctx, DefaultTimeout, nil, c.env, "remove", "--", id)
	return err
}

// Sync updates the local copy of the vault.
func (c *Client) Sync(ctx context.Context) error {
	_, err := c.run(ctx, DefaultTimeout, nil, c.env, "sync")
	return err
}

// Add makes a new item with a password. A folder that does not exist is
// made by rbw.
func (c *Client) Add(ctx context.Context, folder, name, value string) error {
	args := []string{"add"}
	if folder != "" {
		args = append(args, "--folder", folder)
	}
	return c.edit(ctx, ModeAdd, value, append(args, "--", name)...)
}

// Edit changes the password or the notes of the item with this id.
func (c *Client) Edit(ctx context.Context, id, field, value string) error {
	mode := ModePassword
	if field == "notes" {
		mode = ModeNotes
	}
	return c.edit(ctx, mode, value, "edit", "--", id)
}

// edit runs rbw with this program as the editor. The value goes through
// the pipe on file descriptor 3, which rbw passes on to its editor.
func (c *Client) edit(ctx context.Context, mode, value string, args ...string) error {
	link, cleanup, err := editorLink(c.tmpDir)
	if err != nil {
		return err
	}
	defer cleanup()
	pr, pw, err := os.Pipe()
	if err != nil {
		return err
	}
	defer pr.Close() //nolint:errcheck // a pipe
	go func() {
		_, _ = io.WriteString(pw, mode+"\n"+value)
		_ = pw.Close()
	}()
	env := make([]string, 0, len(c.env)+2)
	for _, kv := range c.env {
		if !strings.HasPrefix(kv, "VISUAL=") && !strings.HasPrefix(kv, "EDITOR=") {
			env = append(env, kv)
		}
	}
	env = append(env, "VISUAL="+link, "EDITOR="+link)
	_, err = c.run(ctx, DefaultTimeout, []*os.File{pr}, env, args...)
	return err
}

// editorLink makes a link to this program under the name that selects the
// editor mode. rbw runs the editor as one program path with no arguments,
// so the mode comes from the name. The folder is private to this call.
func editorLink(parent string) (string, func(), error) {
	self, err := os.Executable()
	if err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp(parent, "bwe")
	if err != nil {
		return "", nil, err
	}
	link := filepath.Join(dir, EditorName)
	if err := os.Symlink(self, link); err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, err
	}
	return link, func() { _ = os.RemoveAll(dir) }, nil
}

// Installed reports whether rbw is on PATH.
func (c *Client) Installed() bool {
	_, err := exec.LookPath(Bin)
	return err == nil
}
