package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
)

const goodTemplate = "---\ntitle: Helper\ndescription: Helps.\nicon: plus\ntags:\n  - work\nmemory: true\n---\n\nYou are {{agent_title}}.\n"

// writeTemplate writes the files of a template entry under root/templates.
func writeTemplate(t *testing.T, root, name string, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(root, TemplateDir, name)
	for p, c := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func helperFiles(extra map[string]string) map[string]string {
	files := map[string]string{
		PublishFile:     "version: 1.0.0\npublisher: acme\nfeatured: false\n",
		templateFile:    goodTemplate,
		"jobs/a/JOB.md": "---\ntitle: Job A\nsuggested_triggers:\n  - every: 24h\n---\n\nDo it.\n",
	}
	for k, v := range extra {
		if v == "-" {
			delete(files, k)
			continue
		}
		files[k] = v
	}
	return files
}

func loadSchemaT(t *testing.T) *jsonschema.Resolved {
	t.Helper()
	s, err := LoadSchema(templateSchema)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLoadTemplate(t *testing.T) {
	root := t.TempDir()
	dir := writeTemplate(t, root, "helper", helperFiles(map[string]string{memoryFile: "# Memory\n"}))
	e, err := LoadTemplate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if e.Name() != "helper" || e.Publish != (TemplatePublish{Version: "1.0.0", Publisher: "acme"}) ||
		e.Front["title"] != "Helper" || len(e.Jobs) != 1 || e.Jobs[0].Name != "a" || !e.MemorySeed {
		t.Fatalf("entry %+v", e)
	}
	// A publish file with an unknown key fails to load.
	dir = writeTemplate(t, root, "bad", helperFiles(map[string]string{PublishFile: "version: 1.0.0\npublisher: acme\nfoo: 1\n"}))
	if _, err := LoadTemplate(dir); err == nil {
		t.Fatal("an unknown publish key must fail")
	}
}

func TestTemplateValidateRules(t *testing.T) {
	schema := loadSchemaT(t)
	known := map[string]bool{"slack": true}
	long := strings.Repeat("x", maxTemplateSize+1)
	cases := []struct {
		name, folder string
		extra        map[string]string
		link         bool
		want         string // empty: valid
	}{
		{name: "good", folder: "helper"},
		{name: "reserved", folder: "catalog", want: "reserved"},
		{name: "folder name", folder: "Bad_Name", want: "folder name"},
		{name: "bad semver", folder: "helper", extra: map[string]string{PublishFile: "version: 1.0\npublisher: acme\n"}, want: "semver"},
		{name: "empty publisher", folder: "helper", extra: map[string]string{PublishFile: "version: 1.0.0\n"}, want: "publisher is required"},
		{name: "unknown tag", folder: "helper", extra: map[string]string{templateFile: strings.Replace(goodTemplate, "- work", "- fun", 1)}, want: "tag fun"},
		{name: "unknown connector", folder: "helper", extra: map[string]string{templateFile: strings.Replace(goodTemplate, "memory: true", "defaults:\n  kit:\n    connectors: [nope]", 1)}, want: `connector "nope"`},
		{name: "job connector unknown", folder: "helper", extra: map[string]string{"jobs/a/JOB.md": "---\ntitle: A\nconnectors:\n  - {name: nope, send: direct}\n---\n"}, want: `connector "nope"`},
		{name: "email allowed", folder: "helper", extra: map[string]string{templateFile: strings.Replace(goodTemplate, "memory: true", "defaults:\n  kit:\n    connectors: [email, {name: slack, send: direct}]", 1)}},
		{name: "memory allowed", folder: "helper", extra: map[string]string{memoryFile: "# Memory\n"}},
		{name: "named report allowed", folder: "helper", extra: map[string]string{
			"jobs/a/JOB.md": "---\ntitle: A\nreport: layout\n---\n", "jobs/a/layout/trebi.json": "{}", "jobs/a/layout/report.md.tmpl": "x"}},
		{name: "default report allowed", folder: "helper", extra: map[string]string{"jobs/a/report/trebi.json": "{}"}},
		{name: "other report refused", folder: "helper", extra: map[string]string{"jobs/a/layout/trebi.json": "{}"}, want: "jobs/a/layout/trebi.json is not part"},
		{name: "id with acme", folder: "helper", extra: map[string]string{templateFile: strings.Replace(goodTemplate, "title:", "id: tpl_0a1b2c3d4e\ntitle:", 1)}, want: "id is only for the publisher trebi"},
		{name: "no id with trebi", folder: "helper", extra: map[string]string{PublishFile: "version: 1.0.0\npublisher: trebi\n"}, want: "id"},
		{name: "id with trebi", folder: "helper", extra: map[string]string{PublishFile: "version: 1.0.0\npublisher: trebi\n", templateFile: strings.Replace(goodTemplate, "title:", "id: tpl_0a1b2c3d4e\ntitle:", 1)}},
		{name: "from key", folder: "helper", extra: map[string]string{templateFile: strings.Replace(goodTemplate, "memory: true", "from: {source: global, name: x}", 1)}, want: "from key"},
		{name: "symlink", folder: "helper", link: true, want: "symbolic links"},
		{name: "over size", folder: "helper", extra: map[string]string{"skills/big/data.txt": long}, want: "the limit is"},
		{name: "outside layout", folder: "helper", extra: map[string]string{"notes.txt": "x"}, want: "notes.txt is not part"},
		{name: "skill file at root", folder: "helper", extra: map[string]string{"skills/readme.md": "x"}, want: "skills/readme.md is not part"},
		{name: "no title", folder: "helper", extra: map[string]string{templateFile: "---\ndescription: x\n---\n"}, want: "title is required"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			dir := writeTemplate(t, root, c.folder, helperFiles(c.extra))
			if c.link {
				if err := os.Symlink("/etc/hosts", filepath.Join(dir, "link")); err != nil {
					t.Fatal(err)
				}
			}
			e, err := LoadTemplate(dir)
			if err != nil {
				t.Fatal(err)
			}
			errs := e.Validate(schema, known)
			if c.want == "" {
				if len(errs) > 0 {
					t.Fatalf("errors: %v", errs)
				}
				return
			}
			if len(errs) != 1 || !strings.Contains(errs[0].Error(), c.want) {
				t.Fatalf("want one error with %q, got %v", c.want, errs)
			}
		})
	}
}

// The check does not read the keys of a job, so a job with steps passes and
// its file goes into the bundle as it is.
func TestTemplateStepJobValidates(t *testing.T) {
	file := "---\ntitle: A\nsteps:\n  - {id: count, run: 'ls | wc -l', outputs: {files: {type: integer}}}\n" +
		"  - {id: tell, prompt: 'Tell {{agent_title}} the count.', inputs: {n: steps.count.files}}\non_fail: alert\n---\n"
	e, err := LoadTemplate(writeTemplate(t, t.TempDir(), "helper", helperFiles(map[string]string{"jobs/a/JOB.md": file})))
	if err != nil {
		t.Fatal(err)
	}
	if errs := e.Validate(loadSchemaT(t), nil); len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	data, err := e.Bundle()
	if err != nil || !bytes.Contains(gunzip(t, data), []byte(file)) {
		t.Fatalf("the bundle does not hold the job: %v", err)
	}
}

func TestCheckTreeFunction(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		limit int64
		link  bool
		want  string
	}{
		{name: "connector link", files: map[string]string{"a": "x"}, limit: maxEntrySize, link: true, want: "symbolic links"},
		{name: "template link", files: map[string]string{"a": "x"}, limit: maxTemplateSize, link: true, want: "symbolic links"},
		{name: "connector size", files: map[string]string{"a": "12345"}, limit: 4, want: "the limit is 4"},
		{name: "template size", files: map[string]string{"a": "123456"}, limit: 5, want: "the limit is 5"},
		{name: "small", files: map[string]string{"a": "1234"}, limit: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for p, c := range tc.files {
				if err := os.WriteFile(filepath.Join(dir, p), []byte(c), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tc.link {
				if err := os.Symlink("/etc/hosts", filepath.Join(dir, "l")); err != nil {
					t.Fatal(err)
				}
			}
			var got []string
			checkTree(dir, tc.limit, func(f string, a ...any) { got = append(got, fmt.Sprintf(f, a...)) })
			joined := strings.Join(got, "|")
			if (tc.want == "") != (len(got) == 0) || !strings.Contains(joined, tc.want) {
				t.Fatalf("got %q, want %q", joined, tc.want)
			}
		})
	}
}

func TestTemplateBundleDeterministic(t *testing.T) {
	root := t.TempDir()
	dir := writeTemplate(t, root, "helper", helperFiles(map[string]string{
		memoryFile: "# Memory\n", "skills/s/SKILL.md": "---\nname: s\n---\n", "skills/s/run.sh": "#!/bin/sh\n",
	}))
	if err := os.Chmod(filepath.Join(dir, "skills/s/run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".DS_Store"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := LoadTemplate(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := e.Bundle()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := e.Bundle()
	if !bytes.Equal(a, b) {
		t.Fatal("two builds differ")
	}
	tr := tar.NewReader(bytes.NewReader(gunzip(t, a)))
	var names []string
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, h.Name)
		if h.ModTime.Unix() != 0 || h.Uid != 0 || h.Gid != 0 {
			t.Errorf("%s: header %+v", h.Name, h)
		}
		want := int64(0o644)
		if h.Typeflag == tar.TypeDir || h.Name == "template/skills/s/run.sh" {
			want = 0o755
		}
		if h.Mode != want {
			t.Errorf("%s: mode %o, want %o", h.Name, h.Mode, want)
		}
		if strings.Contains(h.Name, PublishFile) || strings.Contains(h.Name, ".DS_Store") {
			t.Errorf("%s must not be in the bundle", h.Name)
		}
	}
	if names[0] != "manifest.json" || !slices.IsSorted(names[1:]) || !slices.Contains(names, "template/MEMORY.md") {
		t.Fatalf("entries: %v", names)
	}
}

// The bundle keeps id for the publisher trebi only.
func TestTemplateBundleOwnerKeys(t *testing.T) {
	withID := strings.Replace(goodTemplate, "title:", "id: tpl_0a1b2c3d4e\ntitle:", 1)
	for _, tc := range []struct {
		publisher string
		wantID    bool
	}{{"trebi", true}, {"acme", false}} {
		root := t.TempDir()
		dir := writeTemplate(t, root, "helper", helperFiles(map[string]string{
			PublishFile: "version: 1.0.0\npublisher: " + tc.publisher + "\n", templateFile: withID}))
		e, err := LoadTemplate(dir)
		if err != nil {
			t.Fatal(err)
		}
		data, err := e.Bundle()
		if err != nil {
			t.Fatal(err)
		}
		if got := bytes.Contains(gunzip(t, data), []byte("id: tpl_0a1b2c3d4e")); got != tc.wantID {
			t.Errorf("%s: id kept %v", tc.publisher, got)
		}
	}
}

func TestTemplateBundleMatchesSchema(t *testing.T) {
	schema := loadSchemaT(t)
	dirs := []string{filepath.Join(contractDir, "good")}
	official, err := filepath.Glob("../../templates/*")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range append(dirs, official...) {
		e, err := LoadTemplate(d)
		if err != nil {
			t.Fatal(err)
		}
		data, err := e.Manifest().JSON()
		if err != nil {
			t.Fatal(err)
		}
		var doc any
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate(doc); err != nil {
			t.Errorf("%s: %v", d, err)
		}
	}
}

func TestRepositoryTemplates(t *testing.T) {
	entries, err := loadTemplates("../..", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 5 {
		t.Fatalf("%d templates", len(entries))
	}
	known, err := connectorNames("../..")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := validateTemplates(entries, templateSchema, known, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	for _, e := range entries {
		if e.Publish.Publisher != "trebi" || e.Publish.Version != "1.0.0" || e.Publish.Featured != (e.Name() != "blank") {
			t.Errorf("%s: %+v", e.Name(), e.Publish)
		}
	}
}

func newTemplate(t *testing.T, root, name string, extra map[string]string) *TemplateEntry {
	t.Helper()
	e, err := LoadTemplate(writeTemplate(t, root, name, helperFiles(extra)))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func testBuilder(now time.Time, fetch Fetcher) *Builder {
	return &Builder{BaseURL: BaseURL, Fetch: fetch, Now: now, Log: io.Discard}
}

func TestBuildTemplatesImmutable(t *testing.T) {
	root := t.TempDir()
	e := newTemplate(t, root, "helper", nil)
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	o, err := testBuilder(now, nil).BuildTemplates(context.Background(), []*TemplateEntry{e}, nil)
	if err != nil {
		t.Fatal(err)
	}
	key := "templates/snapshots/helper/1.0.0.tar.gz"
	bundle := o.Snapshots[key]
	if bundle == nil {
		t.Fatalf("no snapshot in %v", o.Snapshots)
	}
	prev, err := ReadTemplateIndex(o.Index)
	if err != nil {
		t.Fatal(err)
	}
	url := prev.Entries[0].Versions[0].URL
	if url != BaseURL+key {
		t.Fatalf("url %s", url)
	}

	// The same content keeps the record and uploads nothing.
	o2, err := testBuilder(now.Add(time.Hour), mapFetch{url: bundle}).BuildTemplates(context.Background(), []*TemplateEntry{e}, prev)
	if err != nil {
		t.Fatal(err)
	}
	if len(o2.Snapshots) != 0 || !strings.Contains(string(o2.Index), "2026-12-13T12:00:00Z") {
		t.Fatalf("rebuild: %d snapshots\n%s", len(o2.Snapshots), o2.Index)
	}

	// The same tar in other gzip bytes is the same content.
	var raw bytes.Buffer
	zw := gzip.NewWriter(&raw)
	zw.Write(gunzip(t, bundle))
	zw.Close()
	prev2 := *prev
	prev2.Entries = slices.Clone(prev.Entries)
	prev2.Entries[0].Versions = []IndexVersion{{Version: "1.0.0", Digest: Digest(raw.Bytes()), URL: url, PublishedAt: "x"}}
	if _, err := testBuilder(now, mapFetch{url: raw.Bytes()}).BuildTemplates(context.Background(), []*TemplateEntry{e}, &prev2); err != nil {
		t.Fatalf("same content: %v", err)
	}

	// Other content with the same version fails.
	if err := os.WriteFile(filepath.Join(e.Dir, templateFile), []byte(goodTemplate+"More.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = testBuilder(now, mapFetch{url: bundle}).BuildTemplates(context.Background(), []*TemplateEntry{e}, prev)
	if err == nil || !strings.Contains(err.Error(), "bump the version") {
		t.Fatalf("changed content: %v", err)
	}
}

func TestTemplateIndexFields(t *testing.T) {
	root := t.TempDir()
	trebiFiles := map[string]string{
		PublishFile: "version: 1.0.0\npublisher: trebi\nfeatured: true\n",
		templateFile: "---\nid: tpl_0a1b2c3d4e\ntitle: Official\ntags: [home]\ninputs:\n  - {key: topic, label: Topic, type: text, required: true}\n" +
			"defaults:\n  kit:\n    connectors: [email, {name: slack, send: direct}]\n---\n",
		"jobs/a/JOB.md":     "-",
		"jobs/daily/JOB.md": "---\ntitle: Daily\nsuggested_triggers:\n  - {cron: \"0 9 * * 1\", timezone: UTC}\n---\n",
	}
	official := newTemplate(t, root, "official", trebiFiles)
	other := newTemplate(t, root, "other", nil)
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	o, err := testBuilder(now, nil).BuildTemplates(context.Background(), []*TemplateEntry{other, official}, nil)
	if err != nil {
		t.Fatal(err)
	}
	idx, err := ReadTemplateIndex(o.Index)
	if err != nil {
		t.Fatal(err)
	}
	if idx.Format != "trebi-template-index/1" || len(idx.Entries) != 2 || idx.Entries[0].Name != "official" {
		t.Fatalf("index %s", o.Index)
	}
	off, oth := idx.Entries[0], idx.Entries[1]
	if off.Trust != "official" || !off.Featured || off.Publisher != "trebi" || off.Latest != "1.0.0" ||
		!slices.Equal(off.Connectors, []string{"email", "slack"}) || !slices.Equal(off.Tags, []string{"home"}) ||
		len(off.Inputs) != 1 || off.Inputs[0] != (TemplateIndexInput{Key: "topic", Label: "Topic", Type: "text", Required: true}) ||
		len(off.Jobs) != 1 || off.Jobs[0].SuggestedTriggers[0] != (TemplateTrigger{Cron: "0 9 * * 1", Timezone: "UTC"}) {
		t.Fatalf("official %+v", off)
	}
	if oth.Trust != "reviewed" || oth.Featured || oth.Versions[0].PublishedAt != "2026-12-13T12:00:00Z" {
		t.Fatalf("other %+v", oth)
	}
	if strings.Contains(string(o.Index), "null") || strings.Contains(string(o.Index), "binaries") {
		t.Fatalf("null or binaries in %s", o.Index)
	}

	// latest skips a yanked version.
	prev := *idx
	prev.Entries = slices.Clone(idx.Entries)
	prev.Entries[1].Versions = []IndexVersion{
		{Version: "0.9.0", Digest: "d", URL: "u", PublishedAt: "x"},
		{Version: "1.0.0", Digest: Digest(o.Snapshots["templates/snapshots/other/1.0.0.tar.gz"]), URL: "u1", PublishedAt: "x"},
		{Version: "1.1.0", Digest: "d", URL: "u2", PublishedAt: "x", Yanked: true},
	}
	o2, err := testBuilder(now, nil).BuildTemplates(context.Background(), []*TemplateEntry{other}, &prev)
	if err != nil {
		t.Fatal(err)
	}
	idx2, _ := ReadTemplateIndex(o2.Index)
	if got := idx2.Entries[1].Latest; got != "1.0.0" {
		t.Fatalf("latest %s", got)
	}
}

func TestReadTemplateIndexFormat(t *testing.T) {
	if _, err := ReadTemplateIndex([]byte(`{"generated_at":"x","entries":[]}`)); err == nil {
		t.Fatal("an index with no format must fail")
	}
	if idx, err := ReadTemplateIndex(nil); err != nil || idx != nil {
		t.Fatalf("empty: %v %v", idx, err)
	}
}

func testKey(t *testing.T) (ed25519.PrivateKey, string, string) {
	t.Helper()
	seed := bytes.Repeat([]byte{9}, ed25519.SeedSize)
	key := ed25519.NewKeyFromSeed(seed)
	return key, base64.StdEncoding.EncodeToString(seed), base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
}

func TestTemplateIndexSigned(t *testing.T) {
	key, _, _ := testKey(t)
	e := newTemplate(t, t.TempDir(), "helper", nil)
	o, err := testBuilder(time.Now(), nil).BuildTemplates(context.Background(), []*TemplateEntry{e}, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := o.Write(dir, key); err != nil {
		t.Fatal(err)
	}
	idx, _ := os.ReadFile(filepath.Join(dir, "v1", "templates", "index.json"))
	sig, _ := os.ReadFile(filepath.Join(dir, "v1", "templates", "index.json.sig"))
	raw, err := base64.StdEncoding.DecodeString(string(sig))
	if err != nil || !ed25519.Verify(key.Public().(ed25519.PublicKey), idx, raw) {
		t.Fatalf("signature does not verify: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "v1", "templates", "snapshots", "helper", "1.0.0.tar.gz")); err != nil {
		t.Fatal(err)
	}
}

func setupRepo(t *testing.T, withTemplates bool) string {
	t.Helper()
	root := t.TempDir()
	writeEntry(t, root, "demo", goodManifest, goodSkill)
	if withTemplates {
		writeTemplate(t, root, "helper", helperFiles(nil))
	}
	data, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	tdata, err := os.ReadFile(templateSchema)
	if err != nil {
		t.Fatal(err)
	}
	for name, d := range map[string][]byte{"trebi-connector.schema.json": data, "trebi-template.schema.json": tdata} {
		if err := os.MkdirAll(filepath.Join(root, "schema"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "schema", name), d, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestTemplateBundleNoKey: template-bundle needs no signing key.
func TestTemplateBundleNoKey(t *testing.T) {
	t.Setenv("CATALOG_SIGNING_KEY", "")
	root := setupRepo(t, true)
	out := filepath.Join(t.TempDir(), "bundles")
	var stdout bytes.Buffer
	if err := run(context.Background(), []string{"template-bundle", "--root", root, "--out", out}, &stdout, io.Discard); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if _, err := os.Stat(filepath.Join(out, "helper-1.0.0.trebi-template")); err != nil {
		t.Fatal(err)
	}
}

func TestRunTemplateCommands(t *testing.T) {
	_, seed, pub := testKey(t)
	t.Setenv("CATALOG_SIGNING_KEY", seed)
	root := setupRepo(t, true)
	ctx := context.Background()
	var out bytes.Buffer
	if err := run(ctx, []string{"template-validate", "--root", root}, &out, io.Discard); err != nil || !strings.Contains(out.String(), "ok   template helper 1.0.0") {
		t.Fatalf("validate: %v\n%s", err, out.String())
	}
	out.Reset()
	if err := run(ctx, []string{"template-entries", "--root", root}, &out, io.Discard); err != nil || out.String() != "helper\t1.0.0\tacme\n" {
		t.Fatalf("entries: %v %q", err, out.String())
	}
	// A bad entry fails validation.
	writeTemplate(t, root, "broken", helperFiles(map[string]string{PublishFile: "version: x\npublisher: acme\n"}))
	out.Reset()
	if err := run(ctx, []string{"template-validate", "--root", root}, &out, io.Discard); err == nil || !strings.Contains(out.String(), "FAIL template broken") {
		t.Fatalf("broken: %v\n%s", err, out.String())
	}
	if err := os.RemoveAll(filepath.Join(root, TemplateDir, "broken")); err != nil {
		t.Fatal(err)
	}
	// template-build writes the signed index and the snapshot, and reads the previous one.
	dir := filepath.Join(t.TempDir(), "out")
	if err := run(ctx, []string{"template-build", "--root", root, "--out", dir, "--public-key", pub}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(dir, "v1", "templates", "index.json")
	if _, err := os.Stat(index); err != nil {
		t.Fatal(err)
	}
	dir2 := filepath.Join(t.TempDir(), "out")
	if err := run(ctx, []string{"template-build", "--root", root, "--out", dir2, "--public-key", pub, "--previous", index}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir2, "v1", "templates", "snapshots")); err == nil {
		t.Fatal("a published version must not be written again")
	}
	// A key that is not the catalog key fails.
	if err := run(ctx, []string{"template-build", "--root", root, "--out", dir2}, io.Discard, io.Discard); err == nil {
		t.Fatal("a throwaway key must not match the catalog key")
	}
}

var generatedAtRE = regexp.MustCompile(`"generated_at": "[^"]*"`)

// TestConnectorIndexUnchanged: templates do not change the connector index.
func TestConnectorIndexUnchanged(t *testing.T) {
	_, seed, pub := testKey(t)
	t.Setenv("CATALOG_SIGNING_KEY", seed)
	var indexes [2][]byte
	for i, withTemplates := range []bool{false, true} {
		root := setupRepo(t, withTemplates)
		dir := t.TempDir()
		if err := run(context.Background(), []string{"build", "--root", root, "--out", dir, "--public-key", pub}, io.Discard, io.Discard); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "v1", "index.json"))
		if err != nil {
			t.Fatal(err)
		}
		indexes[i] = generatedAtRE.ReplaceAll(data, nil)
		if _, err := os.Stat(filepath.Join(dir, "v1", "templates")); err == nil {
			t.Fatal("build must not write templates")
		}
	}
	if !bytes.Equal(indexes[0], indexes[1]) {
		t.Fatalf("index differs:\n%s\n%s", indexes[0], indexes[1])
	}
}
