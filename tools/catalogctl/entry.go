package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"gopkg.in/yaml.v3"
)

// ManifestFile is the manifest name in an entry folder.
const ManifestFile = "trebi-connector.yaml"

// ProtocolConnector is the events protocol of an adapter process.
const ProtocolConnector = "trebi-connector/1"

// maxEntrySize bounds the files of one entry.
const maxEntrySize = 5 << 20

var (
	templateRE = regexp.MustCompile(`\{[^}]*\}`)
	semverRE   = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
)

// Manifest holds the manifest fields that the tool reads. The JSON Schema
// checks the full document.
type Manifest struct {
	Name        string   `yaml:"name"`
	Title       string   `yaml:"title"`
	Description string   `yaml:"description"`
	Icon        string   `yaml:"icon"`
	Version     string   `yaml:"version"`
	Publisher   string   `yaml:"publisher"`
	Platforms   []string `yaml:"platforms"`
	Install     *Install `yaml:"install"`
	Setup       *struct {
		Inputs []Input       `yaml:"inputs"`
		Login  []LoginMethod `yaml:"login"`
	} `yaml:"setup"`
	Skill *struct {
		Path string `yaml:"path"`
	} `yaml:"skill"`
	Actions *struct {
		MCP *struct {
			URL string `yaml:"url"`
		} `yaml:"mcp"`
		Operations []struct {
			Name    string   `yaml:"name"`
			Command []string `yaml:"command"`
		} `yaml:"operations"`
	} `yaml:"actions"`
	Events *struct {
		Protocol string `yaml:"protocol"`
		Types    []struct {
			Type   string `yaml:"type"`
			Schema string `yaml:"schema"`
		} `yaml:"types"`
		Format   string     `yaml:"format"`
		Poll     string     `yaml:"poll"`
		ID       string     `yaml:"id"`
		TS       string     `yaml:"ts"`
		Identity string     `yaml:"identity"`
		Catchup  *yaml.Node `yaml:"catchup"`
	} `yaml:"events"`
	Channel *Channel `yaml:"channel"`
}

// Channel is the channel block. yaml.v3 leaves a *yaml.Node field empty, so
// the tool decodes the fields that it reads.
type Channel struct {
	Features []string `yaml:"features"`
}

// Install is the install block.
type Install struct {
	Catalog       bool           `yaml:"catalog"`
	GitHubRelease *GitHubRelease `yaml:"github_release"`
	Brew          string         `yaml:"brew"`
	Go            string         `yaml:"go"`
	Bin           string         `yaml:"bin"`
}

// GitHubRelease is the github_release install method.
type GitHubRelease struct {
	Repo      string `yaml:"repo"`
	Tag       string `yaml:"tag"`
	Asset     string `yaml:"asset"`
	Checksums string `yaml:"checksums"`
}

// Input is one setup.inputs entry.
type Input struct {
	Name     string `yaml:"name"`
	Label    string `yaml:"label"`
	Secret   bool   `yaml:"secret"`
	Required bool   `yaml:"required"`
}

// LoginMethod is one setup.login entry. A method with an input belongs to
// the daemon; the adapter owns the others.
type LoginMethod struct {
	ID    string     `yaml:"id"`
	Type  string     `yaml:"type"`
	Label string     `yaml:"label"`
	Input string     `yaml:"input"`
	Test  string     `yaml:"test"`
	OAuth *yaml.Node `yaml:"oauth"` // an OAuth login to actions.mcp.url; the daemon owns it
}

// Capabilities lists the blocks the manifest has.
func (m Manifest) Capabilities() []string {
	out := []string{}
	if m.Actions != nil {
		out = append(out, "actions")
	}
	if m.Events != nil {
		out = append(out, "events")
	}
	if m.Channel != nil {
		out = append(out, "channel")
	}
	return out
}

// ChannelFeatures returns channel.features, or nil with no channel block.
func (m Manifest) ChannelFeatures() []string {
	if m.Channel == nil {
		return nil
	}
	return m.Channel.Features
}

// Runs is where the connector runs: "online" for an online MCP server with
// nothing to install and no events, else "local".
func (m Manifest) Runs() string {
	if m.Install != nil || m.Events != nil || m.Actions == nil || m.Actions.MCP == nil || m.Actions.MCP.URL == "" {
		return RunsLocal
	}
	return RunsOnline
}

// LoginLabel is the label of the first login method, or "".
func (m Manifest) LoginLabel() string {
	if m.Setup == nil || len(m.Setup.Login) == 0 {
		return ""
	}
	return m.Setup.Login[0].Label
}

// Protocol returns the events protocol, or "" with no events block.
func (m Manifest) Protocol() string {
	switch {
	case m.Events == nil:
		return ""
	case m.Events.Protocol == "":
		return "lines"
	}
	return m.Events.Protocol
}

// checkLogin checks the rules of setup.login that the schema cannot hold:
// unique ids, input only on a key method and only for a secret input, test
// only with input, and a protocol connector for an adapter method.
func (m Manifest) checkLogin(add func(string, ...any)) {
	if m.Setup == nil {
		return
	}
	ids := map[string]bool{}
	for i, l := range m.Setup.Login {
		field := fmt.Sprintf("setup.login[%d]", i)
		if ids[l.ID] {
			add("%s.id: duplicate %s", field, l.ID)
		}
		ids[l.ID] = true
		if l.OAuth != nil {
			continue // the daemon checks an OAuth method
		}
		if l.Input == "" {
			if l.Test != "" {
				add("%s.test: is allowed only with input", field)
			}
			if m.Protocol() != ProtocolConnector {
				add("%s: a method with no input needs events.protocol: %s", field, ProtocolConnector)
			}
			continue
		}
		if l.Type != "key" {
			add("%s.input: is allowed only with type: key", field)
		}
		if !slices.ContainsFunc(m.Setup.Inputs, func(in Input) bool { return in.Name == l.Input && in.Secret }) {
			add("%s.input: must name a secret input of setup.inputs", field)
		}
	}
}

// CatalogBin returns the program that the catalog builds and hosts, or ""
// when the entry has no install.catalog.
func (m Manifest) CatalogBin() string {
	if m.Install == nil || !m.Install.Catalog {
		return ""
	}
	return m.Install.Bin
}

// Targets returns the platforms of the entry.
func (m Manifest) Targets() []string {
	if len(m.Platforms) > 0 {
		return m.Platforms
	}
	return DefaultPlatforms
}

// SkillDir is the skill folder relative to the entry folder.
func (m Manifest) SkillDir() string {
	if m.Skill != nil && m.Skill.Path != "" {
		return m.Skill.Path
	}
	return "skill"
}

// Entry is one catalog folder.
type Entry struct {
	Dir      string
	Manifest Manifest
	doc      any // the JSON form, for the schema
}

// LoadEntry reads the manifest of the folder dir.
func LoadEntry(dir string) (*Entry, error) {
	data, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		return nil, err
	}
	e := &Entry{Dir: dir}
	var raw any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", ManifestFile, err)
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ManifestFile, err)
	}
	if err := json.Unmarshal(b, &e.doc); err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(data, &e.Manifest); err != nil {
		return nil, fmt.Errorf("%s: %w", ManifestFile, err)
	}
	return e, nil
}

// SourceDir is connectors/<bin> of the repository, where the source of a
// catalog-built program lives.
func (e *Entry) SourceDir() string {
	return filepath.Join(e.Dir, "..", "..", "connectors", e.Manifest.CatalogBin())
}

// Name is the folder name, which must equal the manifest name.
func (e *Entry) Name() string { return filepath.Base(e.Dir) }

// Validate checks the entry against the schema and the rules the schema
// cannot express. It returns every problem it finds.
// A Warning in the result is a rule that does not fail yet.
func (e *Entry) Validate(schema *jsonschema.Resolved) []error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	warn := func(format string, args ...any) {
		if skillsStrictFn() {
			add(format, args...)
			return
		}
		errs = append(errs, Warning{Msg: fmt.Sprintf(format, args...)})
	}
	m := e.Manifest
	if err := schema.Validate(e.doc); err != nil {
		add("schema: %v", err)
	}
	if m.Name != e.Name() {
		add("name %q must equal the folder name %q", m.Name, e.Name())
	}
	if !semverRE.MatchString(m.Version) {
		add("version %q is not semver", m.Version)
	}
	if m.Icon != "" {
		e.checkFile(add, "icon", m.Icon)
	}
	if in := m.Install; in != nil {
		if gh := in.GitHubRelease; gh != nil {
			for _, s := range []string{gh.Tag, gh.Asset} {
				for _, k := range templateRE.FindAllString(s, -1) {
					if k != "{version}" && k != "{os}" && k != "{arch}" {
						add("install.github_release: unknown template %s", k)
					}
				}
			}
		}
		if (in.Catalog || in.GitHubRelease != nil || in.Brew != "" || in.Go != "") && in.Bin == "" {
			add("install.bin is required with an install method")
		}
		if in.Catalog && in.Bin != "" {
			if st, err := os.Stat(filepath.Join(e.SourceDir(), "scripts", "build.sh")); err != nil || !st.Mode().IsRegular() {
				add("install.catalog: connectors/%s/scripts/build.sh is missing", in.Bin)
			}
		}
	}
	m.checkLogin(add)
	if m.Channel != nil && m.Protocol() != ProtocolConnector {
		add("channel needs events.protocol: %s", ProtocolConnector)
	}
	if ev := m.Events; ev != nil {
		if m.Protocol() == ProtocolConnector && (ev.Format != "" || ev.Poll != "" || ev.ID != "" || ev.TS != "" || ev.Identity != "" || ev.Catchup != nil) {
			add("events: format, poll, id, ts, identity, and catchup are only for protocol: lines")
		}
		for _, t := range ev.Types {
			if t.Schema == "" {
				continue
			}
			if e.checkFile(add, "events.types["+t.Type+"].schema", t.Schema) {
				e.checkJSONSchema(add, t.Schema)
			}
		}
	}
	e.checkSkill(add, warn)
	e.checkSkillCopy(add)
	e.checkTree(add)
	return errs
}

// checkFile reports whether rel is a regular file in the entry folder.
func (e *Entry) checkFile(add func(string, ...any), field, rel string) bool {
	if filepath.IsAbs(rel) || strings.HasPrefix(filepath.Clean(rel), "..") {
		add("%s: %q must be a path in the entry folder", field, rel)
		return false
	}
	st, err := os.Lstat(filepath.Join(e.Dir, rel))
	if err != nil || !st.Mode().IsRegular() {
		add("%s: %q is not a file in the entry folder", field, rel)
		return false
	}
	return true
}

func (e *Entry) checkJSONSchema(add func(string, ...any), rel string) {
	data, err := os.ReadFile(filepath.Join(e.Dir, rel))
	if err != nil {
		add("%s: %v", rel, err)
		return
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(data, &s); err != nil {
		add("%s: %v", rel, err)
		return
	}
	if _, err := s.Resolve(nil); err != nil {
		add("%s: %v", rel, err)
	}
}

// The skill layout. The SDK (sdk/skills) has the same values; this module
// keeps its own copy because it requires no SDK.
const (
	maxGuideSize = 8 << 10
	maxTopicSize = 10 << 10
	maxTopics    = 10
	topicsDir    = "references"
)

var (
	reservedTopics = []string{"commands", "export"}
	topicRE        = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	linkRE         = regexp.MustCompile(`!?\[[^\]]*\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)`)
	schemeRE       = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
)

// skillsStrict makes "no skills command" and the size budgets fail. Until
// then they are a Warning.
const skillsStrict = false

// skillsStrictFn is a test hook.
var skillsStrictFn = func() bool { return skillsStrict }

// Warning is a problem of a rule that does not fail yet.
type Warning struct{ Msg string }

func (w Warning) Error() string { return w.Msg }

// GuideFile is one Markdown file of the skill folder.
type GuideFile struct {
	Rel  string // SKILL.md or references/<topic>.md
	Data []byte
}

// Guide reads SKILL.md and references/*.md of the skill folder.
func (e *Entry) Guide() ([]GuideFile, error) {
	dir := filepath.Join(e.Dir, e.Manifest.SkillDir())
	data, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return nil, err
	}
	out := []GuideFile{{Rel: "SKILL.md", Data: data}}
	des, err := os.ReadDir(filepath.Join(dir, topicsDir))
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, d := range des {
		if !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".") || !strings.HasSuffix(d.Name(), ".md") {
			continue
		}
		rel := topicsDir + "/" + d.Name()
		data, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			return nil, err
		}
		out = append(out, GuideFile{Rel: rel, Data: data})
	}
	return out, nil
}

// checkSkill checks the skill folder: the frontmatter of SKILL.md, the
// topic layout, the topic frontmatter, the relative links, and the sizes.
func (e *Entry) checkSkill(add, warn func(string, ...any)) {
	sd := e.Manifest.SkillDir()
	rel := filepath.Join(sd, "SKILL.md")
	data, err := os.ReadFile(filepath.Join(e.Dir, rel))
	if err != nil {
		add("skill: %s is missing", rel)
		return
	}
	fm, err := Frontmatter(data)
	if err != nil {
		add("skill: %s: %v", rel, err)
	} else {
		for _, k := range []string{"name", "description"} {
			if s, _ := fm[k].(string); strings.TrimSpace(s) == "" {
				add("skill: %s: frontmatter needs %s", rel, k)
			}
		}
	}
	if len(data) > maxGuideSize {
		warn("skill: %s is %d bytes; the limit is %d", rel, len(data), maxGuideSize)
	}

	dir := filepath.Join(e.Dir, sd)
	var topics []string
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") && p != dir {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		r, _ := filepath.Rel(dir, p)
		r = filepath.ToSlash(r)
		name, isTopic := strings.CutPrefix(r, topicsDir+"/")
		isTopic = isTopic && !strings.Contains(name, "/") && strings.HasSuffix(name, ".md")
		switch {
		case r == "SKILL.md":
		case !isTopic:
			add("skill: %s/%s: only SKILL.md and %s/*.md are allowed", sd, r, topicsDir)
		default:
			topics = append(topics, strings.TrimSuffix(name, ".md"))
		}
		return nil
	})
	if err != nil {
		add("skill: %v", err)
	}
	if len(topics) > maxTopics {
		add("skill: %d topics; the limit is %d", len(topics), maxTopics)
	}
	var valid []string
	for _, t := range topics {
		trel := filepath.Join(sd, topicsDir, t+".md")
		switch {
		case !topicRE.MatchString(t):
			add("skill: %s: the topic name must match %s", trel, topicRE)
			continue
		case slices.Contains(reservedTopics, t):
			add("skill: %s: %q is a reserved name", trel, t)
			continue
		}
		data, err := os.ReadFile(filepath.Join(e.Dir, trel))
		if err != nil {
			add("skill: %v", err)
			continue
		}
		valid = append(valid, t)
		checkTopicFrontmatter(add, trel, data)
		if len(data) > maxTopicSize {
			warn("skill: %s is %d bytes; the limit is %d", trel, len(data), maxTopicSize)
		}
	}

	guide, err := e.Guide()
	if err != nil {
		add("skill: %v", err)
		return
	}
	linked := map[string]bool{}
	for _, g := range guide {
		for _, l := range MarkdownLinks(g.Data) {
			target, ok := l.Resolve(g.Rel)
			if !ok {
				continue
			}
			if strings.HasPrefix(target, "../") || target == ".." {
				add("skill: %s/%s:%d: the link %s points outside the skill folder", sd, g.Rel, l.Line, l.Target)
				continue
			}
			if st, err := os.Stat(filepath.Join(dir, filepath.FromSlash(target))); err != nil || !st.Mode().IsRegular() {
				add("skill: %s/%s:%d: the link %s points to no file", sd, g.Rel, l.Line, l.Target)
				continue
			}
			if g.Rel == "SKILL.md" {
				linked[target] = true
			}
		}
	}
	for _, t := range valid {
		if !linked[topicsDir+"/"+t+".md"] {
			add("skill: %s/%s/%s.md has no link from SKILL.md", sd, topicsDir, t)
		}
	}
}

// checkTopicFrontmatter checks the frontmatter of a topic: a one-line
// description, and standalone as true or false. sdk/skills reads the
// description with no YAML library, so a block scalar is not allowed.
func checkTopicFrontmatter(add func(string, ...any), rel string, data []byte) {
	fm, err := Frontmatter(data)
	if err != nil {
		add("skill: %s: %v", rel, err)
		return
	}
	s, _ := fm["description"].(string)
	raw := ""
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")[1:] {
		if line == "---" {
			break
		}
		if v, ok := strings.CutPrefix(line, "description:"); ok {
			raw = strings.TrimSpace(v)
		}
	}
	if strings.TrimSpace(s) == "" || strings.HasPrefix(raw, ">") || strings.HasPrefix(raw, "|") {
		add("skill: %s: frontmatter needs a one-line description", rel)
	}
	if v, ok := fm["standalone"]; ok {
		if _, isBool := v.(bool); !isBool {
			add("skill: %s: standalone must be true or false", rel)
		}
	}
}

// Link is a relative Markdown link outside code.
type Link struct {
	Line   int
	Target string
}

// MarkdownLinks returns the links of md that are not in a code block or a
// code span.
func MarkdownLinks(md []byte) []Link {
	var out []Link
	fence := ""
	for i, line := range strings.Split(strings.ReplaceAll(string(md), "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
			continue
		}
		if f := fenceOf(t); f != "" {
			fence = f
			continue
		}
		text, _ := splitCodeSpans(line)
		for _, m := range linkRE.FindAllStringSubmatch(text, -1) {
			out = append(out, Link{Line: i + 1, Target: m[1]})
		}
	}
	return out
}

// Resolve gives the slash path of the link target relative to the skill
// folder, for a link in the file from. It reports false for a URL, an
// anchor, or an absolute path.
func (l Link) Resolve(from string) (string, bool) {
	t := l.Target
	if i := strings.IndexAny(t, "#?"); i >= 0 {
		t = t[:i]
	}
	if t == "" || schemeRE.MatchString(t) || strings.HasPrefix(t, "/") {
		return "", false
	}
	if u, err := url.PathUnescape(t); err == nil {
		t = u
	}
	return path.Clean(path.Join(path.Dir(from), t)), true
}

// fenceOf returns the fence of a line that opens a code block, or "".
func fenceOf(trimmed string) string {
	for _, f := range []string{"```", "~~~"} {
		if strings.HasPrefix(trimmed, f) {
			n := len(trimmed) - len(strings.TrimLeft(trimmed, f[:1]))
			return trimmed[:n]
		}
	}
	return ""
}

// splitCodeSpans splits one line into the text outside `code` spans and
// the text of the spans.
func splitCodeSpans(line string) (text string, spans []string) {
	var b strings.Builder
	for {
		i := strings.Index(line, "`")
		if i < 0 {
			break
		}
		n := len(line[i:]) - len(strings.TrimLeft(line[i:], "`"))
		end := strings.Index(line[i+n:], line[i:i+n])
		if end < 0 {
			break
		}
		b.WriteString(line[:i])
		spans = append(spans, line[i+n:i+n+end])
		line = line[i+n+end+n:]
	}
	b.WriteString(line)
	return b.String(), spans
}

// legacySkillCopy is the one-file copy of the skill in the source folder of
// a program with a skill command. Remove it when each program has a skills
// command.
const legacySkillCopy = "internal/skill/SKILL.md"

// SkillCopyDir is the copy of the skill folder in the source folder of a
// program with a skills command. go:embed cannot read the entry folder.
const SkillCopyDir = "internal/skill/files"

// checkSkillCopy checks that a skill copy in the source folder is
// byte-identical to the skill folder of the entry. No copy is not an error.
func (e *Entry) checkSkillCopy(add func(string, ...any)) {
	bin := e.Manifest.CatalogBin()
	if bin == "" {
		return
	}
	sd := e.Manifest.SkillDir()
	copyDir := filepath.Join(e.SourceDir(), SkillCopyDir)
	if st, err := os.Stat(copyDir); err == nil && st.IsDir() {
		diff, err := DiffDirs(copyDir, filepath.Join(e.Dir, sd))
		switch {
		case err != nil:
			add("skill: %v", err)
		case diff != "":
			add("skill: connectors/%s/%s differs from %s/ (%s); run go generate ./internal/skill in connectors/%s", bin, SkillCopyDir, sd, diff, bin)
		}
		return
	}
	got, err := os.ReadFile(filepath.Join(e.SourceDir(), legacySkillCopy))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		add("skill: %v", err)
		return
	}
	want, err := os.ReadFile(filepath.Join(e.Dir, sd, "SKILL.md"))
	if err != nil {
		return // checkSkill reports a missing skill
	}
	if !bytes.Equal(got, want) {
		add("skill: connectors/%s/%s differs from %s/SKILL.md; run go generate ./internal/skill in connectors/%s", bin, legacySkillCopy, sd, bin)
	}
}

// DiffDirs compares the regular files of two folders, with no dot files.
// It returns the first file (slash path) that is in one folder only or
// that has other bytes, or "" when the folders are equal.
func DiffDirs(a, b string) (string, error) {
	list := func(root string) (map[string][]byte, error) {
		out := map[string][]byte{}
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if strings.HasPrefix(d.Name(), ".") && p != root {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			r, _ := filepath.Rel(root, p)
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			out[filepath.ToSlash(r)] = data
			return nil
		})
		return out, err
	}
	fa, err := list(a)
	if err != nil {
		return "", err
	}
	fb, err := list(b)
	if err != nil {
		return "", err
	}
	names := slices.Collect(maps.Keys(fa))
	for n := range fb {
		if _, ok := fa[n]; !ok {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	for _, n := range names {
		x, inA := fa[n]
		y, inB := fb[n]
		if !inA || !inB || !bytes.Equal(x, y) {
			return n, nil
		}
	}
	return "", nil
}

// Frontmatter reads the YAML frontmatter of a Markdown file.
func Frontmatter(data []byte) (map[string]any, error) {
	s := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") {
		return nil, errors.New("no frontmatter")
	}
	end := strings.Index(s[4:], "\n---")
	if end < 0 {
		return nil, errors.New("frontmatter is not closed")
	}
	fm := map[string]any{}
	if err := yaml.Unmarshal([]byte(s[4:4+end]), &fm); err != nil {
		return nil, fmt.Errorf("frontmatter: %w", err)
	}
	return fm, nil
}

// checkTree allows only regular files and folders, and bounds the size.
func (e *Entry) checkTree(add func(string, ...any)) {
	var total int64
	err := filepath.WalkDir(e.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			add("%s: symbolic links are not allowed", p)
			return nil
		}
		if d.Type().IsRegular() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	if err != nil {
		add("%v", err)
	}
	if total > maxEntrySize {
		add("the entry is %d bytes; the limit is %d", total, maxEntrySize)
	}
}

// files lists the snapshot files, sorted. Dot files are left out.
func (e *Entry) files() ([]string, error) {
	var out []string
	err := filepath.WalkDir(e.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(e.Dir, p)
		if err != nil {
			return err
		}
		if rel != "." && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	slices.Sort(out)
	return out, err
}

// Tar writes the entry folder as a tar stream with sorted names, zero
// times, and owner 0. The files sit at the root of the stream.
func (e *Entry) Tar() ([]byte, error) {
	files, err := e.files()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	dirs := map[string]bool{}
	for _, f := range files {
		for d := pathDir(f); d != ""; d = pathDir(d) {
			if dirs[d] {
				break
			}
			dirs[d] = true
		}
	}
	names := slices.Sorted(func(yield func(string) bool) {
		for d := range dirs {
			if !yield(d + "/") {
				return
			}
		}
		for _, f := range files {
			if !yield(f) {
				return
			}
		}
	})
	for _, name := range names {
		hdr := &tar.Header{Name: name, ModTime: time.Unix(0, 0), Format: tar.FormatUSTAR}
		if strings.HasSuffix(name, "/") {
			hdr.Typeflag, hdr.Mode = tar.TypeDir, 0o755
			if err := tw.WriteHeader(hdr); err != nil {
				return nil, err
			}
			continue
		}
		data, err := os.ReadFile(filepath.Join(e.Dir, filepath.FromSlash(name)))
		if err != nil {
			return nil, err
		}
		hdr.Typeflag, hdr.Mode, hdr.Size = tar.TypeReg, 0o644, int64(len(data))
		if err := tw.WriteHeader(hdr); err != nil {
			return nil, err
		}
		if _, err := tw.Write(data); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Snapshot returns the gzip of Tar.
func (e *Entry) Snapshot() ([]byte, error) {
	t, err := e.Tar()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := zw.Write(t); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func pathDir(p string) string {
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return ""
	}
	return p[:i]
}

// LoadSchema resolves the manifest JSON Schema at path.
func LoadSchema(path string) (*jsonschema.Resolved, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s.Resolve(nil)
}
