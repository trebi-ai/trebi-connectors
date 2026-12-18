package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// SkillsDoc is the output of "<bin> skills --json" (sdk/skills Doc).
type SkillsDoc struct {
	Bin      string        `json:"bin"`
	Name     string        `json:"name"`
	Version  string        `json:"version"`
	Topics   []SkillsTopic `json:"topics"`
	Commands SkillsNode    `json:"commands"`
}

// SkillsTopic is one topic of the skill.
type SkillsTopic struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Size        int    `json:"size"`
}

// SkillsNode is one command of the tree. Marks are the effective marks.
type SkillsNode struct {
	Path      string       `json:"path"`
	Name      string       `json:"name"`
	Usage     string       `json:"usage,omitempty"`
	ArgsUsage string       `json:"args_usage,omitempty"`
	Aliases   []string     `json:"aliases,omitempty"`
	Marks     []string     `json:"marks,omitempty"`
	Flags     []SkillsFlag `json:"flags,omitempty"`
	Commands  []SkillsNode `json:"commands,omitempty"`
}

// SkillsFlag is one flag of a command.
type SkillsFlag struct {
	Name       string   `json:"name"`
	Aliases    []string `json:"aliases,omitempty"`
	Usage      string   `json:"usage,omitempty"`
	Required   bool     `json:"required,omitempty"`
	TakesValue bool     `json:"takes_value,omitempty"`
	Marks      []string `json:"marks,omitempty"`
}

const (
	markHidden = "hidden"
	markCore   = "core"
)

func (n *SkillsNode) has(mark string) bool { return slices.Contains(n.Marks, mark) }

func (n *SkillsNode) child(word string) *SkillsNode {
	for i := range n.Commands {
		c := &n.Commands[i]
		if c.Name == word || slices.Contains(c.Aliases, word) {
			return c
		}
	}
	return nil
}

// walk calls fn for each node under n, with its path from the root.
func (n *SkillsNode) walk(path []string, fn func(*SkillsNode, []string)) {
	for i := range n.Commands {
		c := &n.Commands[i]
		p := append(slices.Clone(path), c.Name)
		fn(c, p)
		c.walk(p, fn)
	}
}

// Example is one command of the guide that runs the program. Args are the
// words after the program name.
type Example struct {
	File string
	Line int
	Args []string
}

var envAssignRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// Examples finds the commands that run bin in the fenced code blocks of the
// guide. "<stem>-op X" is "<bin> op X". Other programs are skipped.
func Examples(files []GuideFile, bin string) []Example {
	op := strings.TrimSuffix(bin, "-cli") + "-op"
	var out []Example
	for _, f := range files {
		lines := strings.Split(strings.ReplaceAll(string(f.Data), "\r\n", "\n"), "\n")
		fence := ""
		for i := 0; i < len(lines); i++ {
			t := strings.TrimSpace(lines[i])
			if fence == "" {
				fence = fenceOf(t)
				continue
			}
			if strings.HasPrefix(t, fence) {
				fence = ""
				continue
			}
			start := i
			for strings.HasSuffix(t, `\`) && i+1 < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i+1]), fence) {
				i++
				t = strings.TrimSuffix(t, `\`) + " " + strings.TrimSpace(lines[i])
			}
			t = strings.TrimPrefix(t, "$ ")
			for _, words := range shellCommands(t) {
				for len(words) > 0 && envAssignRE.MatchString(words[0]) {
					words = words[1:]
				}
				switch {
				case len(words) == 0:
				case words[0] == bin:
					out = append(out, Example{File: f.Rel, Line: start + 1, Args: words[1:]})
				case words[0] == op:
					out = append(out, Example{File: f.Rel, Line: start + 1, Args: append([]string{"op"}, words[1:]...)})
				}
			}
		}
	}
	return out
}

// shellCommands splits one shell line into commands, with shell quotes. A
// command ends at |, &&, ;, and &. A redirect (> or <) ends the words of a
// command, and # starts a comment. A <placeholder> is one word.
func shellCommands(s string) [][]string {
	var (
		cmds  [][]string
		words []string
		cur   strings.Builder
		word  bool // cur holds a word, maybe empty ("")
		skip  bool // after a redirect, until the next command
	)
	flush := func() {
		if word && !skip {
			words = append(words, cur.String())
		}
		cur.Reset()
		word = false
	}
	end := func() {
		flush()
		if len(words) > 0 {
			cmds = append(cmds, words)
		}
		words, skip = nil, false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\'':
			j := strings.IndexByte(s[i+1:], '\'')
			if j < 0 {
				j = len(s) - i - 1
			}
			cur.WriteString(s[i+1 : i+1+j])
			word = true
			i += j + 1
		case c == '"':
			word = true
			for i++; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' && i+1 < len(s) && strings.IndexByte("\"\\$`", s[i+1]) >= 0 {
					i++
				}
				cur.WriteByte(s[i])
			}
		case c == '\\' && i+1 < len(s):
			i++
			cur.WriteByte(s[i])
			word = true
		case c == ' ' || c == '\t':
			flush()
		case c == '#' && !word:
			end()
			return cmds
		case c == '|' || c == ';' || c == '&':
			end()
			if i+1 < len(s) && s[i+1] == c {
				i++
			}
		case c == '<':
			if j := strings.IndexAny(s[i+1:], " \t<>"); j >= 0 && s[i+1+j] == '>' {
				cur.WriteString(s[i : i+j+2])
				word = true
				i += j + 1
				continue
			}
			if word {
				cur.WriteByte(c)
				continue
			}
			skip = true
		case c == '>':
			if word && strings.Trim(cur.String(), "0123456789") == "" {
				cur.Reset() // the fd of 2>
				word = false
			}
			flush()
			skip = true
			for i+1 < len(s) && (s[i+1] == '>' || s[i+1] == '&') {
				i++
			}
		default:
			cur.WriteByte(c)
			word = true
		}
	}
	end()
	return cmds
}

// builtinFlags are the flags that a converter leaves out of the tree.
var builtinFlags = []string{"help", "h", "version", "v"}

// placeholder reports whether a word stands for a value: <id>, {x}, [x],
// $VAR, or ... .
func placeholder(w string) bool {
	return w == "" || strings.ContainsAny(w[:1], "<{[$") || strings.Contains(w, "...") || strings.Contains(w, "…")
}

// Resolve walks the command tree with the words of an example. It returns
// the last command that the words name.
func (d SkillsDoc) Resolve(args []string) (*SkillsNode, error) {
	n, _, err := d.resolve(args)
	return n, err
}

func (d SkillsDoc) resolve(args []string) (*SkillsNode, []string, error) {
	n := &d.Commands
	chain := []*SkillsNode{n}
	var path []string
	label := func() string { return strings.Join(append([]string{d.Bin}, path...), " ") }
	for i := 0; i < len(args); i++ {
		w := args[i]
		if w == "--" {
			break
		}
		if len(w) > 1 && w[0] == '-' {
			name, _, eq := strings.Cut(strings.TrimLeft(w, "-"), "=")
			f := findFlag(chain, name)
			if f == nil {
				if slices.Contains(builtinFlags, name) {
					continue
				}
				flag, _, _ := strings.Cut(w, "=")
				return n, path, fmt.Errorf("unknown flag %s for %s", flag, label())
			}
			if f.TakesValue && !eq {
				i++
			}
			continue
		}
		if c := n.child(w); c != nil {
			n = c
			chain = append(chain, c)
			path = append(path, c.Name)
			continue
		}
		if len(n.Commands) > 0 && w != "help" && !placeholder(w) {
			return n, path, fmt.Errorf("unknown command %s under %s", w, label())
		}
		break
	}
	return n, path, nil
}

func findFlag(chain []*SkillsNode, name string) *SkillsFlag {
	for _, n := range slices.Backward(chain) {
		for i := range n.Flags {
			if f := &n.Flags[i]; f.Name == name || slices.Contains(f.Aliases, name) {
				return f
			}
		}
	}
	return nil
}

// CheckAccuracy fails each example that does not resolve in the tree.
func CheckAccuracy(d SkillsDoc, ex []Example) []error {
	var errs []error
	for _, e := range ex {
		if _, err := d.Resolve(e.Args); err != nil {
			errs = append(errs, fmt.Errorf("%s:%d: %s %s: %w", e.File, e.Line, d.Bin, strings.Join(e.Args, " "), err))
		}
	}
	return errs
}

// CheckReference fails each visible command and flag with no usage.
func CheckReference(d SkillsDoc) []error {
	var errs []error
	check := func(n *SkillsNode, path []string) {
		if n.has(markHidden) {
			return
		}
		label := strings.Join(append([]string{d.Bin}, path...), " ")
		if strings.TrimSpace(n.Usage) == "" {
			errs = append(errs, fmt.Errorf("%s has no usage", label))
		}
		for _, f := range n.Flags {
			if !slices.Contains(f.Marks, markHidden) && strings.TrimSpace(f.Usage) == "" {
				errs = append(errs, fmt.Errorf("%s --%s has no usage", label, f.Name))
			}
		}
	}
	check(&d.Commands, nil)
	d.Commands.walk(nil, check)
	return errs
}

// codeWords returns the words of the code spans and the code blocks of the
// guide.
func codeWords(guide []GuideFile) map[string]bool {
	var code strings.Builder
	for _, g := range guide {
		fence := ""
		for _, line := range strings.Split(strings.ReplaceAll(string(g.Data), "\r\n", "\n"), "\n") {
			t := strings.TrimSpace(line)
			switch {
			case fence != "" && strings.HasPrefix(t, fence):
				fence = ""
			case fence != "":
				code.WriteString(line + "\n")
			case fenceOf(t) != "":
				fence = fenceOf(t)
			default:
				_, spans := splitCodeSpans(line)
				for _, sp := range spans {
					code.WriteString(sp + "\n")
				}
			}
		}
	}
	words := map[string]bool{}
	for _, w := range strings.FieldsFunc(code.String(), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '.' && r != '-'
	}) {
		words[strings.TrimRight(w, ".")] = true
	}
	return words
}

// CheckSurface fails each item of the Trebi surface that the guide does not
// name in code: the operations, the event types, the required inputs, the
// channel features, and an example of each core command.
func CheckSurface(m Manifest, guide []GuideFile, d SkillsDoc, ex []Example) []error {
	var errs []error
	words := codeWords(guide)
	need := func(kind, name string) {
		if !words[name] {
			errs = append(errs, fmt.Errorf("the guide does not name the %s %s in code", kind, name))
		}
	}
	if m.Actions != nil {
		for _, op := range m.Actions.Operations {
			need("operation", op.Name)
		}
	}
	if m.Events != nil {
		for _, t := range m.Events.Types {
			need("event type", t.Type)
		}
	}
	if m.Setup != nil {
		for _, in := range m.Setup.Inputs {
			if in.Required {
				need("required input", in.Name)
			}
		}
	}
	for _, f := range m.ChannelFeatures() {
		need("channel feature", f)
	}
	resolved := map[string]bool{}
	for _, e := range ex {
		if _, p, err := d.resolve(e.Args); err == nil {
			resolved[strings.Join(p, " ")] = true
		}
	}
	d.Commands.walk(nil, func(n *SkillsNode, path []string) {
		if n.has(markCore) && !n.has(markHidden) && !resolved[strings.Join(path, " ")] {
			errs = append(errs, fmt.Errorf("no example runs the core command %s %s", d.Bin, strings.Join(path, " ")))
		}
	})
	return errs
}

// BreadthReport counts the visible top-level commands with an example, and
// gives the size of each guide file.
type BreadthReport struct {
	Groups, Covered int
	Sizes           map[string]int
}

// Breadth reports how much of the command tree the guide shows.
func Breadth(d SkillsDoc, ex []Example, guide []GuideFile) BreadthReport {
	r := BreadthReport{Sizes: map[string]int{}}
	for _, g := range guide {
		r.Sizes[g.Rel] = len(g.Data)
	}
	covered := map[string]bool{}
	for _, e := range ex {
		if _, p, err := d.resolve(e.Args); err == nil && len(p) > 0 {
			covered[p[0]] = true
		}
	}
	for _, c := range d.Commands.Commands {
		if c.has(markHidden) {
			continue
		}
		r.Groups++
		if covered[c.Name] {
			r.Covered++
		}
	}
	return r
}

const noSkillsCommand = "no skills command"

// contractRun runs a program with a clean env for the contract check.
type contractRun struct {
	prog string
	env  []string
}

// run runs the program with args and extra env. It returns the output and
// an error for a non-zero exit, a timeout, or a start failure.
func (c contractRun) run(ctx context.Context, extra []string, args ...string) (stdout, stderr string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.prog, args...)
	cmd.Env = append(slices.Clone(c.env), extra...)
	cmd.WaitDelay = 5 * time.Second
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	if ctx.Err() != nil {
		err = fmt.Errorf("timeout after 30s")
	}
	return out.String(), errb.String(), err
}

// fail formats the error of one step, with the end of stderr.
func fail(step string, err error, stderr string) error {
	if s := strings.TrimSpace(stderr); s != "" {
		if len(s) > 300 {
			s = "…" + s[len(s)-300:]
		}
		return fmt.Errorf("%s: %v: %s", step, err, s)
	}
	return fmt.Errorf("%s: %v", step, err)
}

// onlyDir checks that root holds one folder, named name.
func onlyDir(root, name string) error {
	des, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	if len(des) == 1 && des[0].Name() == name && des[0].IsDir() {
		return nil
	}
	var names []string
	for _, d := range des {
		n := d.Name()
		if d.IsDir() {
			n += "/"
		}
		names = append(names, n)
	}
	slices.Sort(names)
	return fmt.Errorf("%s must hold only %s/ (found %s)", root, name, strings.Join(names, ", "))
}

// readSetup checks that root holds only <bin>/SKILL.md and returns its bytes.
func readSetup(root, bin string) ([]byte, error) {
	if err := onlyDir(root, bin); err != nil {
		return nil, err
	}
	dir := filepath.Join(root, bin)
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	if len(des) != 1 || des[0].Name() != "SKILL.md" || des[0].IsDir() {
		var names []string
		for _, d := range des {
			names = append(names, d.Name())
		}
		slices.Sort(names)
		return nil, fmt.Errorf("%s must hold only SKILL.md (found %s)", dir, strings.Join(names, ", "))
	}
	return os.ReadFile(filepath.Join(dir, "SKILL.md"))
}

// frontmatterLines returns the lines between the frontmatter fences.
func frontmatterLines(data []byte) []string {
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil
	}
	var out []string
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			return out
		}
		out = append(out, strings.TrimRight(line, " \t"))
	}
	return nil
}

// fieldBlock returns the lines of a top-level frontmatter key, from its key
// line to the line before the next top-level key. It drops trailing blank
// lines.
func fieldBlock(lines []string, key string) []string {
	for i, line := range lines {
		if line == "" || line[0] == ' ' || line[0] == '\t' || line[0] == '#' {
			continue
		}
		k, _, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(k) != key {
			continue
		}
		end := i + 1
		for end < len(lines) {
			l := lines[end]
			if l != "" && l[0] != ' ' && l[0] != '\t' {
				break
			}
			end++
		}
		for end > i+1 && strings.TrimSpace(lines[end-1]) == "" {
			end--
		}
		return lines[i:end]
	}
	return nil
}

// frontmatterName gives the unquoted value of the name line.
func frontmatterName(lines []string) string {
	b := fieldBlock(lines, "name")
	if len(b) == 0 {
		return ""
	}
	_, v, _ := strings.Cut(b[0], ":")
	v = strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		v = v[1 : len(v)-1]
	}
	return v
}

func sameLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if strings.TrimRight(a[i], " \t") != strings.TrimRight(b[i], " \t") {
			return false
		}
	}
	return true
}

// tableCommands returns the command words of each backtick cell in the
// Markdown table of a pointer skill.
func tableCommands(ptr []byte) [][]string {
	var out [][]string
	for _, line := range strings.Split(strings.ReplaceAll(string(ptr), "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, "|") {
			continue
		}
		for _, cell := range strings.Split(t, "|") {
			cell = strings.TrimSpace(cell)
			if len(cell) < 2 || cell[0] != '`' || cell[len(cell)-1] != '`' {
				continue
			}
			out = append(out, shellCommands(cell[1:len(cell)-1])...)
		}
	}
	return out
}

// RunContract runs the skills command of prog with an empty home, no
// network, and no state, and checks the contract. skillDir is the skill
// folder of the entry; tmp is an empty folder.
func RunContract(ctx context.Context, prog, skillDir, tmp string) (SkillsDoc, []error) {
	var doc SkillsDoc
	prog, err := filepath.Abs(prog)
	if err != nil {
		return doc, []error{err}
	}
	home := filepath.Join(tmp, "home")
	state := filepath.Join(tmp, "state")
	cache := filepath.Join(tmp, "cache")
	for _, d := range []string{home, state, cache} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return doc, []error{err}
		}
	}
	const proxy = "http://127.0.0.1:9"
	c := contractRun{prog: prog, env: []string{
		"PATH=" + filepath.Dir(prog) + ":/usr/bin:/bin",
		"HOME=" + home,
		"TMPDIR=" + tmp,
		"HTTP_PROXY=" + proxy, "HTTPS_PROXY=" + proxy, "ALL_PROXY=" + proxy,
		"http_proxy=" + proxy, "https_proxy=" + proxy, "all_proxy=" + proxy,
	}}
	var errs []error

	out, stderr, err1 := c.run(ctx, nil, "skills")
	ok1 := err1 == nil && strings.Contains(out, "skills commands")
	jsonOut, jsonErr, err2 := c.run(ctx, nil, "skills", "--json")
	if err2 == nil {
		err2 = json.Unmarshal([]byte(jsonOut), &doc)
	}
	if !ok1 && err2 != nil && !strings.Contains(out+stderr, "skills commands") {
		return SkillsDoc{}, []error{errors.New(noSkillsCommand)}
	}
	switch {
	case err1 != nil:
		errs = append(errs, fail("skills", err1, stderr))
	case !ok1:
		errs = append(errs, errors.New("skills: the output does not point to \"skills commands\""))
	}
	if err2 != nil {
		errs = append(errs, fail("skills --json", err2, jsonErr))
		return SkillsDoc{}, errs
	}
	want := filepath.Base(prog)
	if doc.Bin != want {
		errs = append(errs, fmt.Errorf("skills --json: bin is %q; install.bin is %q", doc.Bin, want))
	}
	if doc.Name != want {
		errs = append(errs, fmt.Errorf("skills --json: name is %q; install.bin is %q", doc.Name, want))
	}
	if _, stderr, err := c.run(ctx, nil, "skills", want); err != nil {
		errs = append(errs, fail("skills "+want, err, stderr))
	}

	for _, t := range doc.Topics {
		out, stderr, err := c.run(ctx, nil, "skills", t.Name)
		if err != nil {
			errs = append(errs, fail("skills "+t.Name, err, stderr))
			continue
		}
		sub := want + "/references/" + t.Name + ".md"
		subOut, subErr, err := c.run(ctx, nil, "skills", sub)
		if err != nil {
			errs = append(errs, fail("skills "+sub, err, subErr))
			continue
		}
		if subOut != out {
			errs = append(errs, fmt.Errorf("skills %s: output differs from skills %s", sub, t.Name))
		}
	}
	if _, _, err := c.run(ctx, nil, "skills", "no-such-topic"); err == nil {
		errs = append(errs, errors.New("skills no-such-topic: exit 0; an unknown topic must fail"))
	}

	paths := [][]string{nil}
	for _, g := range doc.Commands.Commands {
		if !g.has(markHidden) && len(g.Commands) > 0 {
			paths = append(paths, []string{g.Name})
		}
	}
	doc.Commands.walk(nil, func(n *SkillsNode, p []string) {
		if n.has(markCore) && !n.has(markHidden) && len(n.Commands) == 0 {
			paths = append(paths, p)
		}
	})
	for _, p := range paths {
		args := append([]string{"skills", "commands"}, p...)
		if _, stderr, err := c.run(ctx, nil, args...); err != nil {
			errs = append(errs, fail(strings.Join(args, " "), err, stderr))
		}
	}

	export := filepath.Join(tmp, "export")
	if _, stderr, err := c.run(ctx, nil, "skills", "--export", export); err != nil {
		errs = append(errs, fail("skills --export", err, stderr))
	} else {
		if err := onlyDir(export, want); err != nil {
			errs = append(errs, fmt.Errorf("skills --export: %v", err))
		} else if diff, err := DiffDirs(filepath.Join(export, want), skillDir); err != nil {
			errs = append(errs, fmt.Errorf("skills --export: %v", err))
		} else if diff != "" {
			errs = append(errs, fmt.Errorf("skills --export: %s differs from the skill folder", diff))
		}
	}

	setup := filepath.Join(tmp, "setup")
	var ptr []byte
	for run := 1; run <= 2; run++ {
		if _, stderr, err := c.run(ctx, nil, "skills", "--setup", setup); err != nil {
			errs = append(errs, fail(fmt.Sprintf("skills --setup (run %d)", run), err, stderr))
			ptr = nil
			break
		}
		got, err := readSetup(setup, want)
		if err != nil {
			errs = append(errs, fmt.Errorf("skills --setup: %v", err))
			ptr = nil
			break
		}
		if ptr == nil {
			ptr = got
		} else if !bytes.Equal(ptr, got) {
			errs = append(errs, errors.New("skills --setup: two runs gave other bytes"))
		}
	}
	if ptr != nil {
		guide, err := os.ReadFile(filepath.Join(skillDir, "SKILL.md"))
		if err != nil {
			errs = append(errs, fmt.Errorf("skills --setup: %v", err))
		} else {
			ptrLines, guideLines := frontmatterLines(ptr), frontmatterLines(guide)
			if frontmatterName(ptrLines) != frontmatterName(guideLines) {
				errs = append(errs, errors.New("skills --setup: the name line differs from SKILL.md"))
			}
			if !sameLines(fieldBlock(ptrLines, "description"), fieldBlock(guideLines, "description")) {
				errs = append(errs, errors.New("skills --setup: the description lines differ from SKILL.md"))
			}
		}
		if doc.Version != "" && strings.Contains(string(ptr), doc.Version) {
			errs = append(errs, fmt.Errorf("skills --setup: the pointer holds the version %q", doc.Version))
		}
		for _, words := range tableCommands(ptr) {
			if len(words) == 0 {
				continue
			}
			if words[0] != want {
				errs = append(errs, fmt.Errorf("skills --setup: the table command %q does not name %s", strings.Join(words, " "), want))
				continue
			}
			if _, stderr, err := c.run(ctx, nil, words[1:]...); err != nil {
				errs = append(errs, fail("skills --setup table "+strings.Join(words, " "), err, stderr))
			}
		}
	}

	if _, stderr, err := c.run(ctx, []string{"TREBI_STATE_DIR=" + state, "TREBI_CACHE_DIR=" + cache}, "skills"); err != nil {
		errs = append(errs, fail("skills in Trebi mode", err, stderr))
	}
	for _, d := range []struct{ name, dir string }{{"HOME", home}, {"TREBI_STATE_DIR", state}, {"TREBI_CACHE_DIR", cache}} {
		if des, err := os.ReadDir(d.dir); err != nil || len(des) > 0 {
			name := ""
			if len(des) > 0 {
				name = des[0].Name()
			}
			errs = append(errs, fmt.Errorf("skills wrote to %s (%s); it must keep no state", d.name, name))
		}
	}
	return doc, errs
}

// checkSkills runs every skills check on the program of e in binDir and
// prints one line for each result. It returns the number of failures.
func checkSkills(ctx context.Context, e *Entry, binDir string, w io.Writer) (fails int) {
	name, bin := e.Name(), e.Manifest.CatalogBin()
	report := func(check string, errs []error) {
		for _, err := range errs {
			fmt.Fprintf(w, "FAIL %s: skills %s: %v\n", name, check, err)
		}
		if len(errs) == 0 {
			fmt.Fprintf(w, "ok   %s skills %s\n", name, check)
		}
		fails += len(errs)
	}
	prog := filepath.Join(binDir, bin)
	if st, err := os.Stat(prog); err != nil || !st.Mode().IsRegular() {
		report("contract", []error{fmt.Errorf("%s is not built in %s", bin, binDir)})
		return fails
	}
	tmp, err := os.MkdirTemp("", "catalogctl-skills-")
	if err != nil {
		report("contract", []error{err})
		return fails
	}
	defer os.RemoveAll(tmp)
	doc, errs := RunContract(ctx, prog, filepath.Join(e.Dir, e.Manifest.SkillDir()), tmp)
	report("contract", errs)
	if doc.Bin == "" {
		return fails
	}
	guide, err := e.Guide()
	if err != nil {
		report("accuracy", []error{err})
		return fails
	}
	ex := Examples(guide, bin)
	report("accuracy", CheckAccuracy(doc, ex))
	report("reference", CheckReference(doc))
	report("surface", CheckSurface(e.Manifest, guide, doc, ex))
	b := Breadth(doc, ex, guide)
	var sizes []string
	for _, rel := range slices.Sorted(maps.Keys(b.Sizes)) {
		sizes = append(sizes, fmt.Sprintf("%s %.1f KB", rel, float64(b.Sizes[rel])/1024))
	}
	fmt.Fprintf(w, "info %s: skills breadth: %d of %d top-level commands have an example (%d examples); %s\n",
		name, b.Covered, b.Groups, len(ex), strings.Join(sizes, ", "))
	return fails
}
