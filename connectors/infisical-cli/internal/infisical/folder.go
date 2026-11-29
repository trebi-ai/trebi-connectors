package infisical

import (
	"errors"
	"slices"
	"strings"
)

// RootSegment stands for the root path in a ref and in a folder name.
const RootSegment = "_"

// Folder is one folder of one environment of one project. The project is
// the slug, the name, or the id. Path is "/" for the root, else "/a/b".
type Folder struct {
	Project string
	Env     string
	Path    string
}

// String is the name of the folder: project/env/path, with _ for the root.
func (f Folder) String() string {
	return f.Project + "/" + f.Env + "/" + pathName(f.Path)
}

// Ref is the ref of the secret with this name in the folder.
func (f Folder) Ref(name string) string { return f.String() + "/" + name }

func pathName(path string) string {
	if path == "/" || path == "" {
		return RootSegment
	}
	return strings.TrimPrefix(path, "/")
}

// ParseRef splits project/env/path/NAME. The root path is written _. It
// reports false when the ref has fewer than four segments or an empty one.
func ParseRef(ref string) (Folder, string, bool) {
	parts := strings.Split(ref, "/")
	if len(parts) < 4 || slices.Contains(parts, "") {
		return Folder{}, "", false
	}
	path := "/"
	if mid := parts[2 : len(parts)-1]; !(len(mid) == 1 && mid[0] == RootSegment) {
		path = "/" + strings.Join(mid, "/")
	}
	return Folder{Project: parts[0], Env: parts[1], Path: path}, parts[len(parts)-1], true
}

// ParseFolder reads project/env/path, with _ for the root.
func ParseFolder(s string) (Folder, bool) {
	f, _, ok := ParseRef(strings.Trim(s, "/") + "/x")
	return f, ok
}

// Scope is a folder prefix: project, project/env, or project/env/path. It
// holds the folder and all folders below it. The path _ holds only the root.
type Scope struct {
	Project string
	Env     string
	Path    string // empty: any path
}

// ParseScope reads a folder prefix.
func ParseScope(s string) (Scope, error) {
	s = strings.Trim(s, "/")
	if s == "" {
		return Scope{}, nil
	}
	parts := strings.Split(s, "/")
	if slices.Contains(parts, "") {
		return Scope{}, errors.New("the folder " + s + " has an empty part")
	}
	sc := Scope{Project: parts[0]}
	if len(parts) > 1 {
		sc.Env = parts[1]
	}
	if len(parts) > 2 {
		sc.Path = "/"
		if !(len(parts) == 3 && parts[2] == RootSegment) {
			sc.Path = "/" + strings.Join(parts[2:], "/")
		}
	}
	return sc, nil
}

// MatchesEnv reports whether the environment of the project can hold a
// folder of the scope. The scope names the project by slug, name, or id.
func (sc Scope) MatchesEnv(project Project, env string) bool {
	return (sc.Project == "" || project.Has(sc.Project)) && (sc.Env == "" || sc.Env == env)
}

// ContainsPath reports whether a path of a matching environment is the
// scope path or lies below it.
func (sc Scope) ContainsPath(path string) bool {
	switch {
	case sc.Path == "" || sc.Path == path:
		return true
	case sc.Path == "/":
		return false
	}
	return strings.HasPrefix(path, sc.Path+"/")
}
