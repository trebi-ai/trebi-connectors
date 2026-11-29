// Package infisical runs the infisical program. A secret value is never on
// argv, never in the env, and never in a log line: a value goes to the
// program through a file of mode 0600 that is removed after the call.
package infisical

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/trebi-ai/trebi-connectors/sdk"
)

// Names and limits.
const (
	Bin            = "infisical"
	DefaultTimeout = 60 * time.Second
	projectsTTL    = time.Minute
	stderrMax      = 512
)

var (
	// ErrMissing means that infisical is not on PATH.
	ErrMissing = errors.New("infisical is not installed")
	// ErrNoProject means that no project has the name or the id.
	ErrNoProject = errors.New("no such project")
	// ErrNoFolder means that the project has no such environment or folder.
	ErrNoFolder = errors.New("no such environment or folder")
)

var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ExitError is a failed infisical call. Stderr holds the start of what the
// program wrote.
type ExitError struct {
	Sub    string
	Stderr string
}

func (e *ExitError) Error() string {
	if e.Stderr == "" {
		return "infisical " + e.Sub + " failed"
	}
	return "infisical " + e.Sub + " failed: " + e.Stderr
}

// NeedsLogin reports whether the call failed because no login exists or
// the login ended.
func (e *ExitError) NeedsLogin() bool {
	low := strings.ToLower(e.Stderr)
	for _, s := range []string{"logged in", "infisical login", "session has expired", "unauthor", "authenticat"} {
		if strings.Contains(low, s) {
			return true
		}
	}
	return false
}

// notFound reports whether the message says that the folder is not there.
func (e *ExitError) notFound() bool {
	low := strings.ToLower(e.Stderr)
	for _, s := range []string{"not found", "does not exist", "no such", "invalid environment", "no environment"} {
		if strings.Contains(low, s) {
			return true
		}
	}
	return false
}

// Project is one project of the organization.
type Project struct {
	ID   string
	Name string
	Slug string
	Envs []string // environment slugs
}

// Display is the name of the project in a ref that this program makes.
func (p Project) Display() string {
	if p.Slug != "" {
		return p.Slug
	}
	return p.Name
}

// Has reports whether name is the slug, the name, or the id.
func (p Project) Has(name string) bool {
	return name != "" && (name == p.Slug || name == p.Name || name == p.ID)
}

// Secret is one secret of a folder. Its value is a secret: String omits it.
type Secret struct {
	Name  string
	Value string
	Path  string
}

func (s Secret) String() string { return s.Name }

// Client runs infisical.
type Client struct {
	env    []string
	tmpDir string // for the value file; empty is the default temp folder

	mu       sync.Mutex
	projects []Project
	fetched  time.Time
}

// New makes a client. In Trebi mode it drops each INFISICAL_ variable except
// INFISICAL_DOMAIN, so that only the default login of this machine is in
// use, and it writes the value file under the state folder. Standalone,
// profile and domain select another login or server.
func New(profile, domain string, trebi bool) *Client {
	c := &Client{}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if trebi && strings.HasPrefix(name, "INFISICAL_") && name != "INFISICAL_DOMAIN" {
			continue
		}
		c.env = append(c.env, kv)
	}
	if !trebi && profile != "" {
		c.env = append(c.env, "INFISICAL_PROFILE="+profile)
	}
	if !trebi && domain != "" {
		c.env = append(c.env, "INFISICAL_DOMAIN="+domain)
	}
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

func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	path, err := exec.LookPath(Bin)
	if err != nil {
		return nil, ErrMissing
	}
	ctx, cancel := context.WithTimeout(ctx, DefaultTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = c.env
	var out bytes.Buffer
	stderr := &capWriter{max: stderrMax}
	cmd.Stdout, cmd.Stderr = &out, stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("infisical %s: %w", args[0], ctx.Err())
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

// Installed reports whether infisical is on PATH.
func (c *Client) Installed() bool {
	_, err := exec.LookPath(Bin)
	return err == nil
}

// LoggedIn asks infisical for the state of the login. It never starts a
// login.
func (c *Client) LoggedIn(ctx context.Context) (bool, error) {
	out, err := c.run(ctx, "login", "status", "--json")
	var ee *ExitError
	switch {
	case errors.As(err, &ee):
		return false, nil
	case err != nil:
		return false, err
	}
	var st map[string]any
	if json.Unmarshal(out, &st) == nil {
		for _, k := range []string{"authenticated", "loggedIn", "logged_in", "isAuthenticated"} {
			if v, ok := st[k].(bool); ok {
				return v, nil
			}
		}
	}
	return true, nil
}

// Projects lists the projects, with their environments. It keeps the answer
// for one minute.
func (c *Client) Projects(ctx context.Context) ([]Project, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.projects != nil && time.Since(c.fetched) < projectsTTL {
		return c.projects, nil
	}
	out, err := c.run(ctx, "sm", "projects", "list", "-o", "json")
	if err != nil {
		return nil, err
	}
	ps, err := parseProjects(out)
	if err != nil {
		return nil, err
	}
	for i := range ps {
		if len(ps[i].Envs) > 0 {
			continue
		}
		out, err := c.run(ctx, "sm", "projects", "get", "--projectId", ps[i].ID, "-o", "json")
		if err != nil {
			return nil, err
		}
		one, err := parseProjects(out)
		if err != nil || len(one) != 1 {
			return nil, errors.New("infisical gave a project that this program cannot read")
		}
		ps[i].Envs = one[0].Envs
	}
	c.projects, c.fetched = ps, time.Now()
	return ps, nil
}

// Lookup finds the project that a name or an id gives.
func (c *Client) Lookup(ctx context.Context, name string) (Project, error) {
	if uuid.MatchString(name) {
		return Project{ID: name, Slug: name}, nil
	}
	ps, err := c.Projects(ctx)
	if err != nil {
		return Project{}, err
	}
	for _, p := range ps {
		if p.Has(name) {
			return p, nil
		}
	}
	return Project{}, ErrNoProject
}

func folderArgs(f Folder, id string) []string {
	return []string{"--env", f.Env, "--path", f.Path, "--projectId", id, "--silent"}
}

// Export reads the secrets of one folder with one call.
func (c *Client) Export(ctx context.Context, f Folder, projectID string) ([]Secret, error) {
	out, err := c.run(ctx, append([]string{"export", "-f", "json"}, folderArgs(f, projectID)...)...)
	return c.secrets(err, out, f.Path)
}

// ListAll reads the secrets of an environment and of all folders below the
// path. The caller drops the values.
func (c *Client) ListAll(ctx context.Context, f Folder, projectID string) ([]Secret, error) {
	out, err := c.run(ctx, append([]string{"secrets", "--recursive", "-o", "json"}, folderArgs(f, projectID)...)...)
	return c.secrets(err, out, f.Path)
}

func (c *Client) secrets(err error, out []byte, path string) ([]Secret, error) {
	var ee *ExitError
	if errors.As(err, &ee) && ee.notFound() {
		return nil, ErrNoFolder
	}
	if err != nil {
		return nil, err
	}
	return parseSecrets(out, path)
}

// Set writes a secret. The value goes through a file of mode 0600 in a
// folder that only this user can read, and the file is removed at the end.
func (c *Client) Set(ctx context.Context, f Folder, projectID, name, value string) error {
	dir, err := os.MkdirTemp(c.tmpDir, "inf")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // best effort
	file := filepath.Join(dir, "value")
	if err := os.WriteFile(file, []byte(value), 0o600); err != nil {
		return err
	}
	args := append([]string{"secrets", "set", name + "=@" + file, "--type", "shared"}, folderArgs(f, projectID)...)
	_, err = c.run(ctx, args...)
	return err
}

// Delete removes a shared secret.
func (c *Client) Delete(ctx context.Context, f Folder, projectID, name string) error {
	args := append([]string{"secrets", "delete", name, "--type", "shared"}, folderArgs(f, projectID)...)
	_, err := c.run(ctx, args...)
	return err
}
