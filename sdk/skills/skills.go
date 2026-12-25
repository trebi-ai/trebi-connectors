// Package skills prints the skill of a connector program: a guide by task
// (SKILL.md), optional topics (references/*.md), and a command reference that
// comes from the command tree of the program. It is the `<bin> skills`
// command. The package uses no CLI library: the packages cliv2 and cliv3
// convert the tree of urfave/cli to a Command.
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
	Name    string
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
var Reserved = []string{"commands", "export", "ls", "scan", "undo"}

var (
	topicName   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	skillNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
)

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
	Name     string  `json:"name"`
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

// SkillName gives the name of the skill: Name, else the name of the guide
// front matter, else Bin.
func (s *Skill) SkillName() (string, error) {
	if s.Name != "" {
		return checkSkillName(s.Name)
	}
	if s.Files == nil {
		return "", errors.New("the skill has no files")
	}
	guide, err := fs.ReadFile(s.Files, "SKILL.md")
	if err != nil {
		return "", fmt.Errorf("the skill has no SKILL.md: %w", err)
	}
	return s.guideSkillName(guide)
}

func (s *Skill) guideSkillName(guide []byte) (string, error) {
	if s.Name != "" {
		return checkSkillName(s.Name)
	}
	meta, err := frontmatter("SKILL.md", guide)
	if err != nil {
		return "", err
	}
	name := meta["name"]
	if name == "" {
		name = s.Bin
	}
	return checkSkillName(name)
}

func checkSkillName(name string) (string, error) {
	if !skillNameRE.MatchString(name) {
		return "", fmt.Errorf("the skill name %q must match %s", name, skillNameRE)
	}
	return name, nil
}

// Run runs `<bin> skills` with the arguments after `skills`. The CLI command
// must not parse flags.
func (s *Skill) Run(w io.Writer, args []string) error {
	var raw, asJSON, help bool
	var setupDir, exportDir string
	var haveSetup, haveExport bool
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--raw":
			raw = true
		case "--json":
			asJSON = true
		case "-h", "--help":
			help = true
		case "--setup", "--export":
			if i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "-") {
				return fmt.Errorf("%s needs one folder: %s skills %s <dir>", a, s.Bin, a)
			}
			i++
			if a == "--setup" {
				if haveExport {
					return errors.New("use --setup or --export, not both")
				}
				haveSetup, setupDir = true, args[i]
			} else {
				if haveSetup {
					return errors.New("use --setup or --export, not both")
				}
				haveExport, exportDir = true, args[i]
			}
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
	if raw && asJSON {
		return errors.New("use --raw or --json, not both")
	}
	if haveSetup || haveExport {
		flag := "--setup"
		if haveExport {
			flag = "--export"
		}
		if raw {
			return fmt.Errorf("--raw does not work with %s", flag)
		}
		if asJSON {
			return fmt.Errorf("--json does not work with %s", flag)
		}
		if len(pos) > 0 {
			return fmt.Errorf("%s takes no other word: %s", flag, strings.Join(pos, " "))
		}
		l, err := s.load()
		if err != nil {
			return err
		}
		if haveSetup {
			return s.setup(l, setupDir)
		}
		return Export(s.Files, exportDir, l.name)
	}
	verb := ""
	if len(pos) > 0 {
		verb = pos[0]
	}
	if verb == "export" {
		return errors.New("use --export <dir>")
	}
	if asJSON {
		if len(pos) > 0 {
			if pos[0] == "commands" {
				return errors.New("--json does not work with commands")
			}
			return errors.New("--json takes no topic")
		}
		l, err := s.load()
		if err != nil {
			return err
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(s.doc(l))
	}
	if verb == "commands" {
		if raw {
			return errors.New("--raw does not work with commands")
		}
		l, err := s.load()
		if err != nil {
			return err
		}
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
	}
	l, err := s.load()
	if err != nil {
		return err
	}
	if verb == "" {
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
	}
	if len(pos) > 1 {
		return fmt.Errorf("too many arguments: %s", strings.Join(pos[1:], " "))
	}
	if verb == l.name {
		if raw {
			_, err := w.Write(l.guide)
			return err
		}
		body, err := renderGuide("SKILL.md", l.guide, s.OmitStandalone)
		if err != nil {
			return err
		}
		_, err = io.WriteString(w, rewriteLinks(body, "SKILL.md", s.Bin, l.name))
		return err
	}
	var topicName string
	if t, ok := subFileTopic(verb, l.name); ok {
		topicName = t
	} else if !strings.Contains(verb, "/") {
		topicName = verb
	} else {
		return s.refError(l, verb)
	}
	t, found, err := l.findTopic(topicName, s.OmitStandalone)
	if err != nil {
		return err
	}
	if !found {
		return s.refError(l, verb)
	}
	if raw {
		_, err := w.Write(t.raw)
		return err
	}
	out, err := s.renderTopic(t, l.name)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, out)
	return err
}

func subFileTopic(ref, name string) (string, bool) {
	prefix := name + "/references/"
	if !strings.HasPrefix(ref, prefix) || !strings.HasSuffix(ref, ".md") {
		return "", false
	}
	return strings.TrimSuffix(strings.TrimPrefix(ref, prefix), ".md"), true
}

func (s *Skill) refError(l *loaded, word string) error {
	refs := []string{l.name}
	for _, t := range l.topics {
		if t.standalone && s.OmitStandalone {
			continue
		}
		refs = append(refs, l.name+"/"+t.path)
	}
	for _, t := range l.topics {
		if t.standalone && s.OmitStandalone {
			continue
		}
		refs = append(refs, t.Name)
	}
	return fmt.Errorf("unknown ref %q; valid refs: %s", word, strings.Join(refs, ", "))
}

func (s *Skill) usage() string {
	b := s.Bin
	return "Usage: " + b + " skills [--raw] [--json] [<name> | <name>/<FILE> | <topic> | commands [path...] | --setup <dir> | --export <dir>]\n\n" +
		"Print the skill of " + b + ". It needs no login and no config.\n\n" +
		"  " + b + " skills                        the index of skills and sub-files\n" +
		"  " + b + " skills <name>                 the guide\n" +
		"  " + b + " skills <name>/<FILE>          one sub-file, for example <name>/references/<topic>.md\n" +
		"  " + b + " skills <topic>                one topic (short form)\n" +
		"  " + b + " skills commands [path]        one level of the command reference\n" +
		"  " + b + " skills --json                 the index and the full command tree as JSON\n" +
		"  " + b + " skills --setup <dir>          write pointer skills to <dir>/<name>/SKILL.md\n" +
		"  " + b + " skills --export <dir>         write the full skill files to <dir>/<name>/\n\n" +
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
	return Doc{Bin: s.Bin, Name: l.name, Version: s.Version, Topics: l.index(s.OmitStandalone), Commands: l.root}
}

// Export writes SKILL.md and references/*.md of files to <dir>/<name> byte
// for byte, and deletes each other *.md in <dir>/<name>/references/. It
// changes no other file.
func Export(files fs.FS, dir, name string) error {
	base := filepath.Join(dir, name)
	if err := os.MkdirAll(base, 0o755); err != nil {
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
		dst := filepath.Join(base, filepath.FromSlash(p))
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
	entries, err := os.ReadDir(filepath.Join(base, "references"))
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
		if err := os.Remove(filepath.Join(base, "references", e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// SharedLines is the fixed text of a pointer skill: the two paragraphs and
// the bullets. Pointer replaces <cli> and <name> with the program and skill
// names.
const SharedLines = "The `<cli>` CLI holds the full skill text for its own version. This file is only a pointer.\n\n" +
	"Before you use `<cli>`, run the command for the task and follow its output. Do not work from memory.\n\n" +
	"- Run `<cli> skills` to list all skills with their sub-files.\n" +
	"- A link such as `[<FILE>](<FILE>)` in the output means `<cli> skills <name>/<FILE>`.\n" +
	"- If the `<cli>` command is not found, ask the user to install it.\n"

// Pointer gives the pointer bytes in the standard format. It has no version.
func (s *Skill) Pointer() ([]byte, error) {
	l, err := s.load()
	if err != nil {
		return nil, err
	}
	return s.pointer(l)
}

func (s *Skill) pointer(l *loaded) ([]byte, error) {
	if s.Name == "" {
		meta, err := frontmatter("SKILL.md", l.guide)
		if err != nil {
			return nil, err
		}
		if meta["name"] == "" {
			return nil, errors.New("SKILL.md: the guide has no name")
		}
	}
	rawDesc, _, ok, err := descriptionLines(l.guide)
	if err != nil {
		return nil, err
	}
	if !ok || len(rawDesc) == 0 {
		return nil, errors.New("SKILL.md: the guide has no description")
	}
	name := l.name
	var b strings.Builder
	b.WriteString("---\nname: ")
	b.WriteString(name)
	b.WriteByte('\n')
	for _, line := range rawDesc {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	b.WriteString("---\n\n# ")
	b.WriteString(name)
	b.WriteString("\n\n")
	shared := strings.ReplaceAll(SharedLines, "<cli>", s.Bin)
	shared = strings.ReplaceAll(shared, "<name>", name)
	head, bullets, ok := strings.Cut(shared, "- Run ")
	if !ok {
		return nil, errors.New("the pointer template has no bullets")
	}
	b.WriteString(head)
	b.WriteString("| Task | Command |\n|---|---|\n")
	fmt.Fprintf(&b, "| Guide: setup and the main commands | `%s skills %s` |\n", s.Bin, name)
	for _, t := range l.topics {
		if t.standalone && s.OmitStandalone {
			continue
		}
		fmt.Fprintf(&b, "| %s | `%s skills %s/%s` |\n", t.Description, s.Bin, name, t.path)
	}
	fmt.Fprintf(&b, "| All commands and flags | `%s skills commands` |\n\n", s.Bin)
	b.WriteString("- Run ")
	b.WriteString(bullets)
	return []byte(b.String()), nil
}

// Setup writes the pointer skill of s to <dir>/<name>/SKILL.md and removes
// each *.md in <dir>/<name>/references/. It changes no other file.
func (s *Skill) Setup(dir string) error {
	l, err := s.load()
	if err != nil {
		return err
	}
	return s.setup(l, dir)
}

func (s *Skill) setup(l *loaded, dir string) error {
	ptr, err := s.pointer(l)
	if err != nil {
		return err
	}
	folder := filepath.Join(dir, l.name)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return fmt.Errorf("%s: %w", folder, err)
	}
	dst := filepath.Join(folder, "SKILL.md")
	if err := writeFileAtomic(dst, ptr); err != nil {
		return err
	}
	refs := filepath.Join(folder, "references")
	entries, err := os.ReadDir(refs)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s: %w", refs, err)
	}
	for _, e := range entries {
		if e.IsDir() || path.Ext(e.Name()) != ".md" {
			continue
		}
		p := filepath.Join(refs, e.Name())
		if err := os.Remove(p); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
	}
	return nil
}

func writeFileAtomic(dst string, data []byte) error {
	dir := filepath.Dir(dst)
	f, err := os.CreateTemp(dir, ".SKILL.md-*")
	if err != nil {
		return fmt.Errorf("%s: %w", dst, err)
	}
	tmp := f.Name()
	fail := func(err error) error {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("%s: %w", dst, err)
	}
	if _, err := f.Write(data); err != nil {
		return fail(err)
	}
	if err := f.Chmod(0o644); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("%s: %w", dst, err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("%s: %w", dst, err)
	}
	return nil
}

func inLayout(p string) bool {
	return p == "SKILL.md" || path.Dir(p) == "references" && path.Ext(p) == ".md"
}

// loaded is a checked skill folder and the command tree with its marks.
type loaded struct {
	guide  []byte
	name   string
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

func (l *loaded) findTopic(name string, omitStandalone bool) (topicFile, bool, error) {
	for _, t := range l.topics {
		if t.Name != name {
			continue
		}
		if t.standalone && omitStandalone {
			return topicFile{}, true, fmt.Errorf("topic %q is for use outside Trebi. Trebi sets this up", name)
		}
		return t, true, nil
	}
	return topicFile{}, false, nil
}

func (s *Skill) load() (*loaded, error) {
	if s.Files == nil {
		return nil, errors.New("the skill has no files")
	}
	guide, err := fs.ReadFile(s.Files, "SKILL.md")
	if err != nil {
		return nil, fmt.Errorf("the skill has no SKILL.md: %w", err)
	}
	name, err := s.guideSkillName(guide)
	if err != nil {
		return nil, err
	}
	l := &loaded{guide: guide, name: name}
	err = fs.WalkDir(s.Files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch {
		case p == "." || p == "SKILL.md" || p == "references" && d.IsDir():
			return nil
		case inLayout(p) && !d.IsDir():
			t, err := loadTopic(s.Files, p, name)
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

func loadTopic(files fs.FS, p, skillName string) (topicFile, error) {
	name := strings.TrimSuffix(path.Base(p), ".md")
	if !topicName.MatchString(name) {
		return topicFile{}, fmt.Errorf("%s: the topic name must match %s", p, topicName)
	}
	if slices.Contains(Reserved, name) {
		return topicFile{}, fmt.Errorf("%s: %q is a reserved name", p, name)
	}
	if name == skillName {
		return topicFile{}, fmt.Errorf("%s: %q is the skill name", p, name)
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

// descriptionLines gives the raw description lines of the guide frontmatter
// (from its key to the next key) and the description as one line.
func descriptionLines(guide []byte) (raw []string, text string, ok bool, err error) {
	lines := splitLines(guide)
	meta, _, err := splitFrontmatter("SKILL.md", lines)
	if err != nil {
		return nil, "", false, err
	}
	for i := range meta {
		line := meta[i]
		if len(line) == 0 || line[0] == ' ' || line[0] == '\t' {
			continue
		}
		k, v, found := strings.Cut(line, ":")
		if !found || strings.TrimSpace(k) != "description" {
			continue
		}
		raw = append(raw, line)
		for j := i + 1; j < len(meta); j++ {
			l := meta[j]
			if isKeyLine(l) {
				break
			}
			raw = append(raw, l)
		}
		for len(raw) > 0 && strings.TrimSpace(raw[len(raw)-1]) == "" {
			raw = raw[:len(raw)-1]
		}
		v = strings.TrimSpace(v)
		var parts []string
		if strings.HasPrefix(v, ">") || strings.HasPrefix(v, "|") {
			for _, l := range raw[1:] {
				if t := strings.TrimSpace(l); t != "" {
					parts = append(parts, t)
				}
			}
		} else {
			if v != "" {
				parts = append(parts, unquote(v))
			}
			for _, l := range raw[1:] {
				if t := strings.TrimSpace(l); t != "" {
					parts = append(parts, t)
				}
			}
		}
		text = strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
		if text == "" {
			return raw, "", false, nil
		}
		return raw, text, true, nil
	}
	return nil, "", false, nil
}

func isKeyLine(line string) bool {
	if line == "" || line[0] == ' ' || line[0] == '\t' || line[0] == '#' {
		return false
	}
	k, _, ok := strings.Cut(line, ":")
	if !ok {
		return false
	}
	k = strings.TrimSpace(k)
	return k != "" && !strings.ContainsAny(k, " \t")
}

func unquote(v string) string {
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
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
