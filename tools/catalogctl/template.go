package main

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/ed25519"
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
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"gopkg.in/yaml.v3"
)

// Names of the template catalog.
const (
	// TemplateDir is the folder in the repository root that holds the entries.
	TemplateDir = "templates"
	// PublishFile is the publish file at the root of an entry. A bundle does
	// not hold it.
	PublishFile = "trebi-template.yaml"
	// BundleFormat is the format string of the manifest in a bundle.
	BundleFormat = "trebi-template/1"
	// TemplateIndexFormat is the format string of the template index.
	TemplateIndexFormat = "trebi-template-index/1"

	templateFile = "TEMPLATE.md"
	memoryFile   = "MEMORY.md"
	toolbedFile  = "toolbed.yaml"
	jobFile      = "JOB.md"
	jobsDir      = "jobs"
	skillsDir    = "skills"
	reportDir    = "report"
	reportMain   = "trebi.json"
	bundleRoot   = "template"
	emailName    = "email"

	// maxTemplateSize bounds the files of one template entry.
	maxTemplateSize = 2 << 20
)

// TemplateTags is the closed list of tags of a catalog template. Treat it as
// read-only.
var TemplateTags = []string{"home", "work", "developer", "marketing"} //nolint:gochecknoglobals // static list

var (
	templateNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	templateIDRE   = regexp.MustCompile(`^tpl_[0-9a-f]{10}$`)
	reportFiles    = []string{reportMain, "report.md.tmpl", "schema.json", "example.json"}
	reservedNames  = []string{"catalog", "sources", "import", "check-updates"}
)

// TemplatePublish is trebi-template.yaml.
type TemplatePublish struct {
	Version   string `yaml:"version"`
	Publisher string `yaml:"publisher"`
	Featured  bool   `yaml:"featured"`
}

// TemplateJob is one jobs/<job>/JOB.md.
type TemplateJob struct {
	Name  string
	Front map[string]any
}

// TemplateEntry is one folder of templates/.
type TemplateEntry struct {
	Dir        string
	Publish    TemplatePublish
	Front      map[string]any // the frontmatter of TEMPLATE.md
	Jobs       []TemplateJob
	MemorySeed bool
	Tools      []string
}

// LoadTemplate reads one template folder. It fails on a file that it cannot
// read or parse. Validate checks the rules.
func LoadTemplate(dir string) (*TemplateEntry, error) {
	e := &TemplateEntry{Dir: dir}
	data, err := os.ReadFile(filepath.Join(dir, PublishFile))
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&e.Publish); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", PublishFile, err)
	}
	if data, err = os.ReadFile(filepath.Join(dir, templateFile)); err != nil {
		return nil, err
	}
	if e.Front, err = Frontmatter(data); err != nil {
		return nil, fmt.Errorf("%s: %w", templateFile, err)
	}
	if _, err := os.Stat(filepath.Join(dir, memoryFile)); err == nil {
		e.MemorySeed = true
	}
	if data, err := os.ReadFile(filepath.Join(dir, toolbedFile)); err == nil {
		var doc struct {
			Needs []string       `yaml:"needs"`
			Tools map[string]any `yaml:"tools"`
		}
		if yaml.Unmarshal(data, &doc) == nil {
			set := map[string]bool{}
			for _, n := range doc.Needs {
				if strings.TrimSpace(n) != "" {
					set[n] = true
				}
			}
			for n := range doc.Tools {
				if strings.TrimSpace(n) != "" {
					set[n] = true
				}
			}
			if len(set) > 0 {
				e.Tools = make([]string, 0, len(set))
				for n := range set {
					e.Tools = append(e.Tools, n)
				}
				slices.Sort(e.Tools)
			}
		}
	}
	des, err := os.ReadDir(filepath.Join(dir, jobsDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, d := range des {
		if !d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			continue
		}
		file := path.Join(jobsDir, d.Name(), jobFile)
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(file)))
		if err != nil {
			return nil, err
		}
		j := TemplateJob{Name: d.Name(), Front: map[string]any{}}
		if bytes.HasPrefix(data, []byte("---")) {
			if j.Front, err = Frontmatter(data); err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}
		}
		e.Jobs = append(e.Jobs, j)
	}
	return e, nil
}

// Name is the folder name, which is the template name.
func (e *TemplateEntry) Name() string { return filepath.Base(e.Dir) }

// Trust is official for the publisher trebi, and reviewed for each other.
func (e *TemplateEntry) Trust() string {
	if e.Publish.Publisher == "trebi" {
		return "official"
	}
	return "reviewed"
}

// connRef is one item of a connectors list.
type connRef struct{ name, send string }

// connRefs reads a connectors list: names, or {name, send} maps.
func connRefs(raw any) ([]connRef, error) {
	if raw == nil {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errors.New("connectors must be a list")
	}
	var out []connRef
	for _, it := range items {
		switch v := it.(type) {
		case map[string]any:
			name, _ := v["name"].(string)
			send, _ := v["send"].(string)
			if name == "" {
				return nil, errors.New("a connector item needs a name")
			}
			out = append(out, connRef{name, send})
		case nil:
		default:
			out = append(out, connRef{strings.TrimSpace(fmt.Sprint(v)), ""})
		}
	}
	return out, nil
}

// connectors lists the connector items of the defaults and of each job.
func (e *TemplateEntry) connectors() ([]connRef, error) {
	var out []connRef
	add := func(raw any) error {
		refs, err := connRefs(raw)
		out = append(out, refs...)
		return err
	}
	if defaults, ok := e.Front["defaults"].(map[string]any); ok {
		if kit, ok := defaults["kit"].(map[string]any); ok {
			if err := add(kit["connectors"]); err != nil {
				return nil, fmt.Errorf("defaults.kit.%w", err)
			}
		}
	}
	for _, j := range e.Jobs {
		if err := add(j.Front["connectors"]); err != nil {
			return nil, fmt.Errorf("jobs/%s/%s: %w", j.Name, jobFile, err)
		}
	}
	return out, nil
}

// reportFolder is the report folder that the layout allows for a job: the
// folder that JOB.md names, else report. It is "" for an unusable name.
func (e *TemplateEntry) reportFolder(j TemplateJob) string {
	named, _ := j.Front["report"].(string)
	if named == "" {
		return reportDir
	}
	clean := path.Clean(named)
	if clean == "." || !fs.ValidPath(clean) {
		return ""
	}
	return clean
}

// hasReport tells whether the job has a report layout.
func (e *TemplateEntry) hasReport(j TemplateJob) bool {
	if named, _ := j.Front["report"].(string); named != "" {
		return e.reportFolder(j) != ""
	}
	_, err := os.Stat(filepath.Join(e.Dir, jobsDir, j.Name, reportDir, reportMain))
	return err == nil
}

// allows tells whether a template file path may be in a bundle. The publish
// file is not part of it.
func (e *TemplateEntry) allows(rel string) bool {
	parts := strings.Split(rel, "/")
	for _, p := range parts {
		if strings.HasPrefix(p, ".") {
			return false
		}
	}
	switch parts[0] {
	case templateFile, memoryFile, toolbedFile:
		return len(parts) == 1
	case skillsDir:
		return len(parts) >= 3
	case jobsDir:
		if len(parts) < 3 {
			return false
		}
		if len(parts) == 3 && parts[2] == jobFile {
			return true
		}
		i := slices.IndexFunc(e.Jobs, func(j TemplateJob) bool { return j.Name == parts[1] })
		if i < 0 {
			return false
		}
		rep := e.reportFolder(e.Jobs[i])
		dir, file := path.Split(strings.Join(parts[2:], "/"))
		return rep != "" && dir == rep+"/" && slices.Contains(reportFiles, file)
	}
	return false
}

type templateFileInfo struct {
	rel  string
	exec bool
}

// walk lists the regular files of the folder, sorted. Dot files are left out.
func (e *TemplateEntry) walk() ([]templateFileInfo, error) {
	var out []templateFileInfo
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
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out = append(out, templateFileInfo{filepath.ToSlash(rel), info.Mode()&0o111 != 0})
		return nil
	})
	slices.SortFunc(out, func(a, b templateFileInfo) int { return strings.Compare(a.rel, b.rel) })
	return out, err
}

// Validate checks the rules of an entry. connectors holds the names of the
// connector catalog.
func (e *TemplateEntry) Validate(schema *jsonschema.Resolved, connectors map[string]bool) []error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	name, pub := e.Name(), e.Publish
	if !templateNameRE.MatchString(name) {
		add("the folder name %q must use lowercase letters, digits, and hyphens", name)
	} else if slices.Contains(reservedNames, name) {
		add("%q is a reserved name", name)
	}
	if !semverRE.MatchString(pub.Version) {
		add("%s: version %q is not semver", PublishFile, pub.Version)
	}
	if pub.Publisher == "" {
		add("%s: publisher is required", PublishFile)
	}
	if title, _ := e.Front["title"].(string); strings.TrimSpace(title) == "" {
		add("%s: title is required", templateFile)
	}
	id, hasID := e.Front["id"]
	switch {
	case pub.Publisher == "trebi":
		if s, _ := id.(string); !templateIDRE.MatchString(s) {
			add("%s: id %v must look like tpl_ and 10 hex digits for the publisher trebi", templateFile, id)
		}
	case hasID:
		add("%s: id is only for the publisher trebi", templateFile)
	}
	if _, ok := e.Front["from"]; ok {
		add("%s: the from key is not allowed", templateFile)
	}
	e.checkTags(add)
	e.checkConnectors(add, connectors)
	e.checkLayout(add)
	checkTree(e.Dir, maxTemplateSize, add)
	if len(errs) > 0 || schema == nil {
		return errs
	}
	// The schema runs last: it repeats the rules above in its own words.
	var doc any
	data, err := e.Manifest().JSON()
	if err == nil {
		err = json.Unmarshal(data, &doc)
	}
	if err == nil {
		err = schema.Validate(doc)
	}
	if err != nil {
		add("manifest: %v", err)
	}
	return errs
}

func (e *TemplateEntry) checkTags(add func(string, ...any)) {
	raw, ok := e.Front["tags"]
	if !ok || raw == nil {
		return
	}
	items, ok := raw.([]any)
	if !ok {
		add("%s: tags must be a list", templateFile)
		return
	}
	for _, it := range items {
		if s, _ := it.(string); !slices.Contains(TemplateTags, s) {
			add("%s: tag %v is not in the list: %s", templateFile, it, strings.Join(TemplateTags, ", "))
		}
	}
}

func (e *TemplateEntry) checkConnectors(add func(string, ...any), known map[string]bool) {
	refs, err := e.connectors()
	if err != nil {
		add("%v", err)
		return
	}
	seen := map[string]bool{}
	for _, r := range refs {
		if seen[r.name] {
			continue
		}
		seen[r.name] = true
		if r.name != emailName && !known[r.name] {
			add("connector %q is not in the connector catalog", r.name)
		}
	}
}

func (e *TemplateEntry) checkLayout(add func(string, ...any)) {
	for _, j := range e.Jobs {
		if !templateNameRE.MatchString(j.Name) || slices.Contains(reservedNames, j.Name) {
			add("jobs/%s: the job name must use lowercase letters, digits, and hyphens, and not be reserved", j.Name)
		}
		if e.reportFolder(j) == "" {
			add("jobs/%s/%s: report must name a folder in the job folder", j.Name, jobFile)
		}
	}
	files, err := e.walk()
	if err != nil {
		add("%v", err)
		return
	}
	for _, f := range files {
		if f.rel != PublishFile && !e.allows(f.rel) {
			add("%s is not part of a template", f.rel)
		}
	}
}

// TemplateManifest is manifest.json of a bundle, in the order of the schema.
// The bundle holds no trust: Trebi takes it from the signed index.
type TemplateManifest struct {
	Format        string              `json:"format"`
	Name          string              `json:"name"`
	Title         string              `json:"title"`
	Description   string              `json:"description"`
	Version       string              `json:"version"`
	Icon          string              `json:"icon,omitempty"`
	Tags          []string            `json:"tags"`
	Publisher     string              `json:"publisher,omitempty"`
	Inputs        []TemplateInput     `json:"inputs"`
	Jobs          []TemplateManJob    `json:"jobs"`
	Connectors    []TemplateConnector `json:"connectors"`
	Skills        []string            `json:"skills"`
	Tools         []string            `json:"tools,omitempty"`
	ReportLayouts []string            `json:"report_layouts"`
	MemorySeed    bool                `json:"memory_seed"`
}

// TemplateInput is one input of a template.
type TemplateInput struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

// TemplateManJob is one job in a manifest.
type TemplateManJob struct {
	Name              string            `json:"name"`
	Title             string            `json:"title"`
	Description       string            `json:"description"`
	SuggestedTriggers []TemplateTrigger `json:"suggested_triggers"`
}

// TemplateTrigger is a suggested schedule.
type TemplateTrigger struct {
	Cron     string `json:"cron,omitempty"`
	Every    string `json:"every,omitempty"`
	Timezone string `json:"timezone,omitempty"`
}

// TemplateConnector is a connector that a template names. The type is the
// name, and email stays in the list.
type TemplateConnector struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Send string `json:"send,omitempty"`
}

// JSON writes manifest.json: two-space indent, schema order, no HTML escape.
func (m TemplateManifest) JSON() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func strOf(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// Manifest computes the manifest of the entry from its files.
func (e *TemplateEntry) Manifest() TemplateManifest {
	m := TemplateManifest{
		Format: BundleFormat, Name: e.Name(), Title: strings.TrimSpace(strOf(e.Front, "title")),
		Description: strOf(e.Front, "description"), Version: e.Publish.Version, Icon: strOf(e.Front, "icon"),
		Tags: []string{}, Publisher: e.Publish.Publisher, Inputs: []TemplateInput{}, Jobs: []TemplateManJob{},
		Connectors: []TemplateConnector{}, Skills: []string{}, Tools: slices.Clone(e.Tools), ReportLayouts: []string{}, MemorySeed: e.MemorySeed,
	}
	if tags, ok := e.Front["tags"].([]any); ok {
		for _, t := range tags {
			if s, ok := t.(string); ok {
				m.Tags = append(m.Tags, s)
			}
		}
	}
	if inputs, ok := e.Front["inputs"].([]any); ok {
		for _, it := range inputs {
			in, _ := it.(map[string]any)
			required, _ := in["required"].(bool)
			m.Inputs = append(m.Inputs, TemplateInput{
				Key: strOf(in, "key"), Label: strOf(in, "label"), Type: cmp.Or(strOf(in, "type"), "string"), Required: required,
			})
		}
	}
	for _, j := range e.Jobs {
		mj := TemplateManJob{Name: j.Name, Title: cmp.Or(strOf(j.Front, "title"), j.Name), Description: strOf(j.Front, "description"), SuggestedTriggers: []TemplateTrigger{}}
		if trs, ok := j.Front["suggested_triggers"].([]any); ok {
			for _, it := range trs {
				tr, _ := it.(map[string]any)
				mj.SuggestedTriggers = append(mj.SuggestedTriggers, TemplateTrigger{Cron: strOf(tr, "cron"), Every: strOf(tr, "every"), Timezone: strOf(tr, "timezone")})
			}
		}
		m.Jobs = append(m.Jobs, mj)
		if e.hasReport(j) {
			m.ReportLayouts = append(m.ReportLayouts, j.Name)
		}
	}
	found := map[string]TemplateConnector{}
	refs, _ := e.connectors()
	for _, r := range refs {
		c, ok := found[r.name]
		if !ok {
			c = TemplateConnector{Name: r.name, Type: r.name}
		}
		if c.Send == "" {
			c.Send = r.send
		}
		found[r.name] = c
	}
	for _, name := range slices.Sorted(maps.Keys(found)) {
		m.Connectors = append(m.Connectors, found[name])
	}
	if des, err := os.ReadDir(filepath.Join(e.Dir, skillsDir)); err == nil {
		for _, d := range des {
			if !d.IsDir() || strings.HasPrefix(d.Name(), ".") {
				continue
			}
			if _, err := os.Stat(filepath.Join(e.Dir, skillsDir, d.Name(), "SKILL.md")); err == nil {
				m.Skills = append(m.Skills, d.Name())
			}
		}
	}
	return m
}

// Bundle writes the template bundle: a gzip tar with manifest.json first,
// then template/<path> in sorted order, time 0, owner 0, USTAR. A folder and
// a file with an execute bit have mode 0755, each other file 0644. The
// bundle keeps id in TEMPLATE.md for the publisher trebi only, and never
// keeps from.
func (e *TemplateEntry) Bundle() ([]byte, error) {
	head, err := e.Manifest().JSON()
	if err != nil {
		return nil, err
	}
	files, err := e.walk()
	if err != nil {
		return nil, err
	}
	exec := map[string]bool{}
	names := map[string]bool{}
	for _, f := range files {
		if !e.allows(f.rel) {
			continue
		}
		exec[f.rel], names[f.rel] = f.exec, true
		for dir := path.Dir(f.rel); dir != "."; dir = path.Dir(dir) {
			names[dir+"/"] = true
		}
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	put := func(name string, typ byte, mode int64, data []byte) error {
		hdr := &tar.Header{Typeflag: typ, Name: name, Mode: mode, Size: int64(len(data)), ModTime: time.Unix(0, 0), Format: tar.FormatUSTAR}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		_, err := tw.Write(data)
		return err
	}
	if err := put("manifest.json", tar.TypeReg, 0o644, head); err != nil {
		return nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if strings.HasSuffix(name, "/") {
			if err := put(bundleRoot+"/"+name, tar.TypeDir, 0o755, nil); err != nil {
				return nil, err
			}
			continue
		}
		data, err := os.ReadFile(filepath.Join(e.Dir, filepath.FromSlash(name)))
		if err != nil {
			return nil, err
		}
		if name == templateFile {
			if data, err = dropOwner(data, e.Publish.Publisher == "trebi"); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
		}
		mode := int64(0o644)
		if exec[name] {
			mode = 0o755
		}
		if err := put(bundleRoot+"/"+name, tar.TypeReg, mode, data); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	zw, err := gzip.NewWriterLevel(&out, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := zw.Write(buf.Bytes()); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// splitFrontmatter returns the frontmatter text and the body of a file.
func splitFrontmatter(data []byte) (fm, body []byte, has bool) {
	rest, ok := bytes.CutPrefix(data, []byte("---"))
	if !ok {
		return nil, data, false
	}
	first, rest, _ := bytes.Cut(rest, []byte("\n"))
	if len(bytes.TrimSpace(first)) > 0 {
		return nil, data, false
	}
	var block []byte
	for len(rest) > 0 {
		line, tail, _ := bytes.Cut(rest, []byte("\n"))
		if string(bytes.TrimRight(line, " \t\r")) == "---" {
			return block, tail, true
		}
		block = append(block, line...)
		block = append(block, '\n')
		rest = tail
	}
	return nil, data, false
}

// dropOwner removes the from key of TEMPLATE.md, and the id key unless
// keepID. It writes the frontmatter as Trebi does (two-space indent), and
// leaves the file as it is when it has neither key.
func dropOwner(data []byte, keepID bool) ([]byte, error) {
	fm, body, has := splitFrontmatter(data)
	if !has {
		return data, nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(fm, &doc); err != nil {
		return nil, err
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return data, nil
	}
	m := doc.Content[0]
	keys := []string{"from"}
	if !keepID {
		keys = append(keys, "id")
	}
	changed := false
	for _, k := range keys {
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value == k {
				m.Content = slices.Delete(m.Content, i, i+2)
				changed = true
				break
			}
		}
	}
	if !changed {
		return data, nil
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	out := append([]byte("---\n"), buf.Bytes()...)
	return append(append(out, "---\n"...), body...), nil
}

// sameTemplateContent compares two bundles by their tar bytes. A new Go
// version can change the gzip bytes of the same tar.
func sameTemplateContent(a, b []byte) (bool, error) {
	var tars [2][]byte
	for i, gz := range [][]byte{a, b} {
		zr, err := gzip.NewReader(bytes.NewReader(gz))
		if err != nil {
			return false, err
		}
		if tars[i], err = io.ReadAll(zr); err != nil {
			return false, err
		}
	}
	return bytes.Equal(tars[0], tars[1]), nil
}

// TemplateIndex is v1/templates/index.json.
type TemplateIndex struct {
	Format      string               `json:"format"`
	GeneratedAt string               `json:"generated_at"`
	Entries     []TemplateIndexEntry `json:"entries"`
}

// TemplateIndexEntry is one template in the index.
type TemplateIndexEntry struct {
	Name        string               `json:"name"`
	Title       string               `json:"title"`
	Description string               `json:"description"`
	Icon        string               `json:"icon"`
	Publisher   string               `json:"publisher"`
	Trust       string               `json:"trust"`
	Tags        []string             `json:"tags"`
	Featured    bool                 `json:"featured"`
	Connectors  []string             `json:"connectors"`
	Inputs      []TemplateIndexInput `json:"inputs"`
	Jobs        []TemplateIndexJob   `json:"jobs"`
	Latest      string               `json:"latest"`
	Versions    []IndexVersion       `json:"versions"`
}

// TemplateIndexInput is one input of a template in the index.
type TemplateIndexInput struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

// TemplateIndexJob is one job of a template in the index.
type TemplateIndexJob struct {
	Name              string            `json:"name"`
	Title             string            `json:"title"`
	SuggestedTriggers []TemplateTrigger `json:"suggested_triggers"`
}

// ReadTemplateIndex reads a template index. An empty input is no index. A
// file with another format is an error.
func ReadTemplateIndex(data []byte) (*TemplateIndex, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}
	var idx TemplateIndex
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, fmt.Errorf("previous template index: %w", err)
	}
	if idx.Format != TemplateIndexFormat {
		return nil, fmt.Errorf("previous template index: format must be %q", TemplateIndexFormat)
	}
	if idx.Entries == nil {
		return nil, errors.New("previous template index: no entries field")
	}
	return &idx, nil
}

// TemplateOutput is what BuildTemplates writes under the out folder.
type TemplateOutput struct {
	Index     []byte
	Snapshots map[string][]byte // "templates/snapshots/<name>/<version>.tar.gz"
}

// BuildTemplates adds the current version of each entry to the previous
// index. A version that the previous index has must have the same content,
// or it fails.
func (b *Builder) BuildTemplates(ctx context.Context, entries []*TemplateEntry, prev *TemplateIndex) (*TemplateOutput, error) {
	out := &TemplateOutput{Snapshots: map[string][]byte{}}
	byName := map[string]TemplateIndexEntry{}
	if prev != nil {
		for _, ie := range prev.Entries {
			byName[ie.Name] = ie
		}
	}
	for _, e := range entries {
		bundle, err := e.Bundle()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		m := e.Manifest()
		key := "templates/snapshots/" + m.Name + "/" + m.Version + ".tar.gz"
		ie := byName[m.Name]
		ie.Name, ie.Title, ie.Description, ie.Icon = m.Name, m.Title, m.Description, m.Icon
		ie.Publisher, ie.Trust, ie.Tags, ie.Featured = m.Publisher, e.Trust(), m.Tags, e.Publish.Featured
		ie.Connectors, ie.Inputs, ie.Jobs = []string{}, []TemplateIndexInput{}, []TemplateIndexJob{}
		for _, c := range m.Connectors {
			ie.Connectors = append(ie.Connectors, c.Name)
		}
		for _, in := range m.Inputs {
			ie.Inputs = append(ie.Inputs, TemplateIndexInput(in))
		}
		for _, j := range m.Jobs {
			ie.Jobs = append(ie.Jobs, TemplateIndexJob{Name: j.Name, Title: j.Title, SuggestedTriggers: j.SuggestedTriggers})
		}
		i := slices.IndexFunc(ie.Versions, func(v IndexVersion) bool { return v.Version == m.Version })
		if i >= 0 {
			old := ie.Versions[i]
			if old.Digest != Digest(bundle) {
				same, err := b.sameTemplate(ctx, old, bundle)
				if err != nil {
					return nil, fmt.Errorf("%s %s: %w", m.Name, m.Version, err)
				}
				if !same {
					return nil, fmt.Errorf("%s %s is published with other content; bump the version", m.Name, m.Version)
				}
				fmt.Fprintf(b.Log, "keep template %s %s (same content, other gzip bytes)\n", m.Name, m.Version)
			}
		} else {
			ie.Versions = append(ie.Versions, IndexVersion{
				Version: m.Version, Digest: Digest(bundle), URL: b.BaseURL + key, PublishedAt: b.Now.UTC().Format(time.RFC3339),
			})
			out.Snapshots[key] = bundle
			fmt.Fprintf(b.Log, "add template %s %s %s\n", m.Name, m.Version, Digest(bundle))
		}
		byName[m.Name] = ie
	}
	idx := TemplateIndex{Format: TemplateIndexFormat, GeneratedAt: b.Now.UTC().Format(time.RFC3339), Entries: []TemplateIndexEntry{}}
	for _, name := range slices.Sorted(maps.Keys(byName)) {
		ie := byName[name]
		slices.SortFunc(ie.Versions, func(x, y IndexVersion) int { return CompareSemver(x.Version, y.Version) })
		ie.Latest = latest(ie.Versions)
		idx.Entries = append(idx.Entries, ie)
	}
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return nil, err
	}
	out.Index = append(data, '\n')
	return out, nil
}

// sameTemplate compares the published bundle of a version with a new one.
func (b *Builder) sameTemplate(ctx context.Context, v IndexVersion, bundle []byte) (bool, error) {
	if b.Fetch == nil {
		return false, nil
	}
	pub, err := b.Fetch.Get(ctx, v.URL)
	if err != nil {
		return false, err
	}
	if Digest(pub) != v.Digest {
		return false, fmt.Errorf("the published bundle does not match its digest %s", v.Digest)
	}
	return sameTemplateContent(pub, bundle)
}

// Write writes the output under dir/v1/templates and signs the index with
// key.
func (o *TemplateOutput) Write(dir string, key ed25519.PrivateKey) error {
	root := filepath.Join(dir, "v1")
	files := map[string][]byte{"templates/index.json": o.Index, "templates/index.json.sig": []byte(Sign(key, o.Index))}
	maps.Copy(files, o.Snapshots)
	for k, v := range files {
		p := filepath.Join(root, filepath.FromSlash(k))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, v, 0o644); err != nil {
			return err
		}
	}
	return nil
}
