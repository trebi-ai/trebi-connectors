// Package skills prints the skill of a connector program: a guide by task
// (SKILL.md), optional topics (references/*.md), and a command reference that
// comes from the command tree of the program. It is the `<bin> skills`
// command. The package uses no CLI library: each program converts its own
// tree to a Command.
package skills

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Mark tags a command or a flag. A mark on a group applies to each node and
// flag under it.
type Mark string

const (
	// Hidden keeps a node or a flag out of the reference.
	Hidden Mark = "hidden"
	// Standalone keeps a node or a flag out of the reference in Trebi mode.
	Standalone Mark = "standalone"
	// Core marks a command that the guide must show with an example.
	Core Mark = "core"
)

// Command is one node of the command tree. Hidden has the same effect as the
// hidden mark.
type Command struct {
	Name      string
	Aliases   []string
	Usage     string
	ArgsUsage string
	Hidden    bool
	Flags     []Flag
	Commands  []Command
}

// Flag is one flag of a command. Name is the long name with no dashes.
type Flag struct {
	Name       string
	Aliases    []string
	Usage      string
	Required   bool
	TakesValue bool
}

// Marks maps a key to its marks. A key is a path of command names from the
// root with one space between names ("work-item comment create"). A flag key
// ends with the long flag ("--api-key" for a root flag, "listen --since").
type Marks map[string][]Mark

// Skill is the skill of one program.
type Skill struct {
	Bin     string
	Version string
	// Files is the skill folder: SKILL.md and references/*.md.
	Files fs.FS
	Root  Command
	Marks Marks
	// OmitStandalone leaves out the standalone topics, nodes, flags, and text
	// blocks. Set it in Trebi mode and in other managed modes.
	OmitStandalone bool
}

// The size budgets. catalogctl owns the size check and keeps a copy of these
// values.
const (
	MaxGuideSize = 8 << 10
	MaxTopicSize = 10 << 10
	MaxTopics    = 10
)

// Reserved holds the words that a topic cannot use as its name.
var Reserved = []string{"commands", "export"}

var topicName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// Topic is one file in references/. Size is the raw byte count.
type Topic struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Size        int    `json:"size"`
}

// Doc is the output of `skills --json`. Commands holds all nodes with their
// effective marks; the consumer filters the tree.
type Doc struct {
	Bin      string  `json:"bin"`
	Version  string  `json:"version"`
	Topics   []Topic `json:"topics"`
	Commands Node    `json:"commands"`
}

// Node is one command in a Doc. Path is empty for the root.
type Node struct {
	Path      string     `json:"path"`
	Name      string     `json:"name"`
	Usage     string     `json:"usage,omitempty"`
	ArgsUsage string     `json:"args_usage,omitempty"`
	Aliases   []string   `json:"aliases,omitempty"`
	Marks     []Mark     `json:"marks,omitempty"`
	Flags     []FlagNode `json:"flags,omitempty"`
	Commands  []Node     `json:"commands,omitempty"`
}

// FlagNode is one flag in a Doc.
type FlagNode struct {
	Name       string   `json:"name"`
	Aliases    []string `json:"aliases,omitempty"`
	Usage      string   `json:"usage,omitempty"`
	Required   bool     `json:"required,omitempty"`
	TakesValue bool     `json:"takes_value,omitempty"`
	Marks      []Mark   `json:"marks,omitempty"`
}

// Requested reports if the command line runs `skills`. A program uses it to
// skip its config load in main.
func Requested(args []string) bool {
	return len(args) > 1 && args[1] == "skills"
}

// Run runs `<bin> skills` with the arguments after `skills`. The CLI command
// must not parse flags.
func (s *Skill) Run(w io.Writer, args []string) error {
	var raw, asJSON, help bool
	var pos []string
	for _, a := range args {
		switch a {
		case "--raw":
			raw = true
		case "--json":
			asJSON = true
		case "-h", "--help":
			help = true
		default:
			if strings.HasPrefix(a, "-") {
				return fmt.Errorf("unknown flag %s\n\n%s", a, s.usage())
			}
			pos = append(pos, a)
		}
	}
	if help {
		_, err := io.WriteString(w, s.usage())
		return err
	}
	verb := ""
	if len(pos) > 0 {
		verb = pos[0]
	}
	if verb == "commands" || verb == "export" {
		if raw {
			return fmt.Errorf("--raw does not work with %s", verb)
		}
		if asJSON {
			return fmt.Errorf("--json does not work with %s", verb)
		}
	}
	if raw && asJSON {
		return errors.New("use --raw or --json, not both")
	}
	l, err := s.load()
	if err != nil {
		return err
	}
	switch {
	case asJSON:
		if len(pos) > 0 {
			return errors.New("--json takes no topic")
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(s.doc(l))
	case verb == "":
		if raw {
			_, err := w.Write(l.guide)
			return err
		}
		out, err := s.renderIndex(l)
		if err != nil {
			return err
		}
		_, err = io.WriteString(w, out)
		return err
	case verb == "commands":
		var words []string
		for _, p := range pos[1:] {
			words = append(words, strings.Fields(p)...)
		}
		n, up, err := s.lookup(l.root, words)
		if err != nil {
			return err
		}
		out := s.renderLeaf(n, up)
		if len(s.visible(n.Commands)) > 0 {
			out = s.renderLevel(n)
		}
		_, err = io.WriteString(w, out)
		return err
	case verb == "export":
		if len(pos) != 2 || pos[1] == "" {
			return fmt.Errorf("export needs one folder: %s skills export <dir>", s.Bin)
		}
		return Export(s.Files, pos[1])
	}
	if len(pos) > 1 {
		return fmt.Errorf("too many arguments: %s", strings.Join(pos[1:], " "))
	}
	t, err := l.topic(verb, s.OmitStandalone)
	if err != nil {
		return err
	}
	if raw {
		_, err := w.Write(t.raw)
		return err
	}
	out, err := s.renderTopic(t)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, out)
	return err
}

func (s *Skill) usage() string {
	b := s.Bin
	return "Usage: " + b + " skills [--raw] [--json] [<topic> | commands [path...] | export <dir>]\n\n" +
		"Print the skill of " + b + ". It needs no login and no config.\n\n" +
		"  " + b + " skills                   the guide and the list of topics\n" +
		"  " + b + " skills <topic>           one topic\n" +
		"  " + b + " skills commands [path]   one level of the command reference\n" +
		"  " + b + " skills --json            the topics and the full command tree as JSON\n" +
		"  " + b + " skills export <dir>      write the skill files to a folder\n\n" +
		"  --raw   print the file as it is, with the frontmatter\n"
}

// Validate loads SKILL.md and references/*.md and checks the layout, the
// topic frontmatter, the standalone blocks, the relative links, and the marks.
// It does not check sizes.
func (s *Skill) Validate() error {
	_, err := s.load()
	return err
}

// Topics lists the topics by name. With OmitStandalone, it leaves out the
// standalone topics.
func (s *Skill) Topics() ([]Topic, error) {
	l, err := s.load()
	if err != nil {
		return nil, err
	}
	return l.index(s.OmitStandalone), nil
}

// Doc gives the topics and the full command tree with the effective marks.
func (s *Skill) Doc() (Doc, error) {
	l, err := s.load()
	if err != nil {
		return Doc{}, err
	}
	return s.doc(l), nil
}

func (s *Skill) doc(l *loaded) Doc {
	return Doc{Bin: s.Bin, Version: s.Version, Topics: l.index(s.OmitStandalone), Commands: l.root}
}

// Export writes SKILL.md and references/*.md of files to dir byte for byte,
// and deletes each other *.md in dir/references/. It changes no other file.
func Export(files fs.FS, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	keep := map[string]bool{}
	err := fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !inLayout(p) {
			return nil
		}
		data, err := fs.ReadFile(files, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
		keep[p] = true
		return os.Chmod(dst, 0o644)
	})
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(filepath.Join(dir, "references"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || path.Ext(e.Name()) != ".md" || keep["references/"+e.Name()] {
			continue
		}
		if err := os.Remove(filepath.Join(dir, "references", e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func inLayout(p string) bool {
	return p == "SKILL.md" || path.Dir(p) == "references" && path.Ext(p) == ".md"
}

// loaded is a checked skill folder and the command tree with its marks.
type loaded struct {
	guide  []byte
	topics []topicFile // sorted by name
	root   Node
}

type topicFile struct {
	Topic
	path       string
	raw        []byte
	standalone bool
}

func (l *loaded) index(omitStandalone bool) []Topic {
	out := []Topic{}
	for _, t := range l.topics {
		if !t.standalone || !omitStandalone {
			out = append(out, t.Topic)
		}
	}
	return out
}

func (l *loaded) topic(name string, omitStandalone bool) (topicFile, error) {
	for _, t := range l.topics {
		if t.Name != name {
			continue
		}
		if t.standalone && omitStandalone {
			return topicFile{}, fmt.Errorf("topic %q is for use outside Trebi. Trebi sets this up", name)
		}
		return t, nil
	}
	var names []string
	for _, t := range l.index(omitStandalone) {
		names = append(names, t.Name)
	}
	if len(names) == 0 {
		return topicFile{}, fmt.Errorf("unknown topic %q: this skill has no topics", name)
	}
	return topicFile{}, fmt.Errorf("unknown topic %q; topics: %s", name, strings.Join(names, ", "))
}

func (s *Skill) load() (*loaded, error) {
	if s.Files == nil {
		return nil, errors.New("the skill has no files")
	}
	guide, err := fs.ReadFile(s.Files, "SKILL.md")
	if err != nil {
		return nil, fmt.Errorf("the skill has no SKILL.md: %w", err)
	}
	l := &loaded{guide: guide}
	err = fs.WalkDir(s.Files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch {
		case p == "." || p == "SKILL.md" || p == "references" && d.IsDir():
			return nil
		case inLayout(p) && !d.IsDir():
			t, err := loadTopic(s.Files, p)
			if err != nil {
				return err
			}
			l.topics = append(l.topics, t)
			return nil
		}
		return fmt.Errorf("%s: the skill folder holds only SKILL.md and references/*.md", p)
	})
	if err != nil {
		return nil, err
	}
	if len(l.topics) > MaxTopics {
		return nil, fmt.Errorf("the skill has %d topics; the limit is %d", len(l.topics), MaxTopics)
	}
	sort.Slice(l.topics, func(i, j int) bool { return l.topics[i].Name < l.topics[j].Name })

	files := map[string][]byte{"SKILL.md": guide}
	for _, t := range l.topics {
		files[t.path] = t.raw
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		body, err := renderGuide(name, files[name], false)
		if err != nil {
			return nil, err
		}
		if err := checkLinks(s.Files, name, body); err != nil {
			return nil, err
		}
	}
	if l.root, err = s.tree(); err != nil {
		return nil, err
	}
	return l, nil
}

func loadTopic(files fs.FS, p string) (topicFile, error) {
	name := strings.TrimSuffix(path.Base(p), ".md")
	if !topicName.MatchString(name) {
		return topicFile{}, fmt.Errorf("%s: the topic name must match %s", p, topicName)
	}
	if slices.Contains(Reserved, name) {
		return topicFile{}, fmt.Errorf("%s: %q is a reserved name", p, name)
	}
	raw, err := fs.ReadFile(files, p)
	if err != nil {
		return topicFile{}, err
	}
	meta, err := frontmatter(p, raw)
	if err != nil {
		return topicFile{}, err
	}
	desc := meta["description"]
	if desc == "" || strings.HasPrefix(desc, ">") || strings.HasPrefix(desc, "|") {
		return topicFile{}, fmt.Errorf("%s: the frontmatter needs a one-line description", p)
	}
	t := topicFile{Topic: Topic{Name: name, Description: desc, Size: len(raw)}, path: p, raw: raw}
	switch v, ok := meta["standalone"]; {
	case !ok || v == "false":
	case v == "true":
		t.standalone = true
	default:
		return topicFile{}, fmt.Errorf("%s: standalone must be true or false, not %q", p, v)
	}
	return t, nil
}

// frontmatter reads the "key: value" lines of the frontmatter. A key with more
// than one line gets an empty value.
func frontmatter(file string, src []byte) (map[string]string, error) {
	meta, _, err := splitFrontmatter(file, splitLines(src))
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	last := ""
	for _, line := range meta {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "" || strings.HasPrefix(trimmed, "#"):
			continue
		case line[0] == ' ' || line[0] == '\t' || strings.HasPrefix(line, "- "):
			if last != "" {
				m[last] = ""
			}
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		last = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		m[last] = v
	}
	return m, nil
}

func checkLinks(files fs.FS, file, body string) error {
	var bad []string
	mapLinks(body, func(m link) string {
		if p, ok := relTarget(file, m.target); ok {
			if _, err := fs.Stat(files, p); err != nil {
				bad = append(bad, m.target)
			}
		}
		return m.all
	})
	if len(bad) > 0 {
		return fmt.Errorf("%s: the link %q names a file that does not exist", file, bad[0])
	}
	return nil
}

// tree builds the Node tree with the effective marks and checks the mark keys.
func (s *Skill) tree() (Node, error) {
	keys := map[string]bool{}
	root := s.node(s.Root, "", nil, keys)
	for _, k := range slices.Sorted(maps.Keys(s.Marks)) {
		if !keys[k] {
			return Node{}, fmt.Errorf("marks: %q names no command or flag", k)
		}
		for _, m := range s.Marks[k] {
			if m != Hidden && m != Standalone && m != Core {
				return Node{}, fmt.Errorf("marks: %q has the unknown mark %q", k, m)
			}
		}
	}
	return root, nil
}

func (s *Skill) node(c Command, p string, inherited []Mark, keys map[string]bool) Node {
	own := s.Marks[p]
	if c.Hidden {
		own = append([]Mark{Hidden}, own...)
	}
	marks := mergeMarks(inherited, own)
	n := Node{Path: p, Name: c.Name, Usage: c.Usage, ArgsUsage: c.ArgsUsage, Aliases: c.Aliases, Marks: marks}
	for _, f := range c.Flags {
		k := joinPath(p, "--"+f.Name)
		keys[k] = true
		n.Flags = append(n.Flags, FlagNode{
			Name: f.Name, Aliases: f.Aliases, Usage: f.Usage, Required: f.Required, TakesValue: f.TakesValue,
			Marks: mergeMarks(marks, s.Marks[k]),
		})
	}
	for _, sub := range c.Commands {
		sp := joinPath(p, sub.Name)
		keys[sp] = true
		n.Commands = append(n.Commands, s.node(sub, sp, marks, keys))
	}
	return n
}

func joinPath(p, name string) string {
	if p == "" {
		return name
	}
	return p + " " + name
}

func mergeMarks(a, b []Mark) []Mark {
	var out []Mark
	for _, m := range slices.Concat(a, b) {
		if !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	slices.Sort(out)
	return out
}

// shows reports if the reference shows a node or a flag with these marks.
func (s *Skill) shows(marks []Mark) bool {
	for _, m := range marks {
		if m == Hidden || m == Standalone && s.OmitStandalone {
			return false
		}
	}
	return true
}

func (s *Skill) visible(nodes []Node) []Node {
	var out []Node
	for _, n := range nodes {
		if s.shows(n.Marks) {
			out = append(out, n)
		}
	}
	return out
}

func (s *Skill) visibleFlags(flags []FlagNode) []FlagNode {
	var out []FlagNode
	for _, f := range flags {
		if s.shows(f.Marks) {
			out = append(out, f)
		}
	}
	return out
}

// lookup follows words from the root by name or alias. It also gives the
// ancestors of the node, root first.
func (s *Skill) lookup(root Node, words []string) (Node, []Node, error) {
	n := root
	var up []Node
	for _, w := range words {
		kids := s.visible(n.Commands)
		i := slices.IndexFunc(kids, func(c Node) bool { return c.Name == w || slices.Contains(c.Aliases, w) })
		if i < 0 {
			if len(kids) == 0 {
				return Node{}, nil, fmt.Errorf("unknown command %q: `%s` has no commands", w, s.title(n))
			}
			var names []string
			for _, c := range kids {
				names = append(names, c.Name)
			}
			return Node{}, nil, fmt.Errorf("unknown command %q in `%s`; commands: %s", w, s.title(n), strings.Join(names, ", "))
		}
		up = append(up, n)
		n = kids[i]
	}
	return n, up, nil
}

func (s *Skill) title(n Node) string {
	return strings.TrimSpace(s.Bin + " " + n.Path)
}
