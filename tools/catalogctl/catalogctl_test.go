package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trebi-ai/trebi-connectors/sdk/skills"
)

const schemaPath = "../../schema/trebi-connector.schema.json"

const goodManifest = `schema: trebi-connector/1
name: demo
title: Demo
description: A demo.
version: 1.0.0
setup:
  inputs:
    - {name: DEMO_KEY, label: API key, secret: true, required: true}
actions:
  cli: {commands: [demo-cli]}
`

func writeEntry(t *testing.T, root, name, manifest, skill string) string {
	t.Helper()
	dir := filepath.Join(root, "catalog", name)
	files := map[string]string{ManifestFile: manifest, "skill/SKILL.md": skill}
	for p, c := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// progManifest is an entry whose program the catalog builds from connectors/.
const progManifest = `schema: trebi-connector/1
name: prog
title: Prog
description: A program that the catalog builds.
version: 2.0.0
platforms: [linux/amd64, darwin/arm64]
install: {catalog: true, bin: prog-cli}
actions:
  cli: {commands: [prog-cli]}
`

// onlineManifest is an online MCP server with an OAuth login.
const onlineManifest = `schema: trebi-connector/1
name: online
title: Online
description: An online MCP server.
version: 1.0.0
setup:
  login: [{id: oauth, type: browser, label: Log in with Online, oauth: {registration: auto}}]
actions:
  mcp: {url: "https://mcp.example.com/mcp"}
`

func writeSource(t *testing.T, root, bin string) {
	t.Helper()
	p := filepath.Join(root, "connectors", bin, "scripts", "build.sh")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestPending(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "prog-cli")
	demo, _ := LoadEntry(writeEntry(t, root, "demo", goodManifest, goodSkill))
	prog, _ := LoadEntry(writeEntry(t, root, "prog", progManifest, goodSkill))
	got := Pending([]*Entry{demo, prog}, nil)
	if len(got) != 2 || got[0] != (Build{Name: "prog", Bin: "prog-cli", Version: "2.0.0", OS: "linux", Arch: "amd64"}) {
		t.Fatalf("pending %+v", got)
	}
	prev := &Index{Entries: []IndexEntry{{Name: "prog", Versions: []IndexVersion{{Version: "2.0.0"}}}}}
	if got := Pending([]*Entry{demo, prog}, prev); len(got) != 0 {
		t.Fatalf("published version is pending: %+v", got)
	}
}

const goodSkill = "---\nname: demo-cli\ndescription: Use demo-cli.\n---\nBody.\n"

func TestRepositoryCatalog(t *testing.T) {
	entries, err := loadEntries("../..", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("no entries")
	}
	shared, err := LoadSharedSchemas("../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := shared["mail.received"]; !ok {
		t.Fatal("no shared mail.received schema")
	}
	var out bytes.Buffer
	if err := validate(context.Background(), entries, schemaPath, shared, false, ReleaseChecker{}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
}

func TestValidate(t *testing.T) {
	schema, err := LoadSchema(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, folder, manifest, skill, want string
	}{
		{"good", "demo", goodManifest, goodSkill, ""},
		{"folder", "other", goodManifest, goodSkill, "folder name"},
		{"unknown key", "demo", goodManifest + "extra: 1\n", goodSkill, "schema"},
		{"no description", "demo", goodManifest, "---\nname: demo-cli\n---\n", "frontmatter needs description"},
		{"no frontmatter", "demo", goodManifest, "# Demo\n", "no frontmatter"},
		{"lines events", "demo", goodManifest + "events: {command: demo-cli listen}\n", goodSkill, ""},
		{"bad version", "demo", strings.Replace(goodManifest, "1.0.0", "1.0", 1), goodSkill, "semver"},
		{"missing schema file", "demo", goodManifest + "events:\n  protocol: trebi-connector/1\n  command: demo serve\n  types: [{type: message, schema: schemas/m.json}]\n", goodSkill, "not a file"},
		{"login method", "demo", goodManifest + "events: {protocol: trebi-connector/1, command: demo serve}\n", goodSkill, ""},
		{"key method", "demo", strings.Replace(goodManifest, "setup:\n", "setup:\n  login: [{id: key, type: key, input: DEMO_KEY, test: demo-cli whoami}]\n", 1), goodSkill, ""},
		{"adapter method on lines", "demo", strings.Replace(goodManifest, "setup:\n", "setup:\n  login: [{id: qr, type: phone}]\n", 1), goodSkill, "a method with no input needs events.protocol"},
		{"duplicate login id", "demo", strings.Replace(goodManifest, "setup:\n", "setup:\n  login: [{id: key, type: key, input: DEMO_KEY}, {id: key, type: key, input: DEMO_KEY}]\n", 1), goodSkill, "duplicate key"},
		{"input on a phone method", "demo", strings.Replace(goodManifest, "setup:\n", "setup:\n  login: [{id: qr, type: phone, input: DEMO_KEY}]\n", 1), goodSkill, "allowed only with type: key"},
		{"input is not an input", "demo", strings.Replace(goodManifest, "setup:\n", "setup:\n  login: [{id: key, type: key, input: OTHER}]\n", 1), goodSkill, "must name a secret input"},
		{"test with no input", "demo", strings.Replace(goodManifest, "setup:\n", "setup:\n  login: [{id: qr, type: phone, test: x}]\n", 1) + "events: {protocol: trebi-connector/1, command: demo serve}\n", goodSkill, "allowed only with input"},
		{"channel on lines", "demo", goodManifest + "events: {command: demo-cli listen}\nchannel: {features: [typing]}\n", goodSkill, "channel needs events.protocol"},
		{"catalog without source", "demo", goodManifest + "install: {catalog: true, bin: demo-cli}\n", goodSkill, "connectors/demo-cli/scripts/build.sh is missing"},
		{"install without bin", "demo", goodManifest + "install: {go: \"example.com/demo@v{version}\"}\n", goodSkill, "install.bin"},
		{"oauth method", "online", onlineManifest, goodSkill, ""},
		{"bad template", "demo", goodManifest + "install:\n  github_release: {repo: a/b, tag: \"v{ver}\", asset: x}\n  bin: demo\n", goodSkill, "unknown template {ver}"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeEntry(t, t.TempDir(), tc.folder, tc.manifest, tc.skill)
			e, err := LoadEntry(dir)
			if err != nil {
				t.Fatal(err)
			}
			errs := errors.Join(e.Validate(schema)...)
			switch {
			case tc.want == "" && errs != nil:
				t.Fatalf("want no error, got %v", errs)
			case tc.want != "" && (errs == nil || !strings.Contains(errs.Error(), tc.want)):
				t.Fatalf("want %q, got %v", tc.want, errs)
			}
		})
	}

	// The skill folder: SKILL.md plus references/<topic>.md.
	const guide = goodSkill + "See [a](references/a.md).\n"
	const topicA = "---\ndescription: Topic a.\n---\nBack to [the guide](../SKILL.md#top).\n"
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"topic", map[string]string{"SKILL.md": guide, "references/a.md": topicA}, ""},
		{"no topic description", map[string]string{"SKILL.md": guide, "references/a.md": "---\nname: a\n---\nA.\n"}, "references/a.md: frontmatter needs a one-line description"},
		{"block description", map[string]string{"SKILL.md": guide, "references/a.md": "---\ndescription: >\n  Topic a.\n---\nA.\n"}, "one-line description"},
		{"bad standalone", map[string]string{"SKILL.md": guide, "references/a.md": "---\ndescription: A.\nstandalone: yes please\n---\n"}, "standalone must be true or false"},
		{"reserved name", map[string]string{"SKILL.md": goodSkill + "[c](references/commands.md)\n", "references/commands.md": topicA}, `"commands" is a reserved name`},
		{"reserved ls", map[string]string{"SKILL.md": goodSkill + "[c](references/ls.md)\n", "references/ls.md": topicA}, `"ls" is a reserved name`},
		{"skill name topic", map[string]string{"SKILL.md": "---\nname: a\ndescription: Use a.\n---\n[c](references/a.md)\n", "references/a.md": topicA}, `"a" is the skill name`},
		{"bad topic name", map[string]string{"SKILL.md": goodSkill + "[c](references/Big_Topic.md)\n", "references/Big_Topic.md": topicA}, "the topic name must match"},
		{"nested topic", map[string]string{"SKILL.md": guide, "references/a.md": topicA, "references/a/b.md": topicA}, "skill/references/a/b.md: only SKILL.md and references/*.md are allowed"},
		{"extra file", map[string]string{"SKILL.md": goodSkill, "notes.txt": "x"}, "skill/notes.txt: only SKILL.md"},
		{"dot file", map[string]string{"SKILL.md": goodSkill, ".DS_Store": "x"}, ""},
		{"broken link", map[string]string{"SKILL.md": goodSkill + "\nSee [x](references/none.md).\n"}, "skill/SKILL.md:7: the link references/none.md points to no file"},
		{"link outside", map[string]string{"SKILL.md": goodSkill + "See [x](../trebi-connector.yaml).\n"}, "points outside the skill folder"},
		{"link in code", map[string]string{"SKILL.md": goodSkill + "`[x](none.md)`\n```\n[x](none.md)\n```\n[web](https://example.com) [top](#top)\n"}, ""},
		{"topic with no link", map[string]string{"SKILL.md": goodSkill, "references/a.md": topicA}, "skill/references/a.md has no link from SKILL.md"},
		{"too many topics", manyTopics(11), "11 topics; the limit is 10"},
		{"large guide", map[string]string{"SKILL.md": goodSkill + strings.Repeat("x", 9000)}, "skill/SKILL.md is 9056 bytes; the limit is 8192"},
		{"large topic", map[string]string{"SKILL.md": guide, "references/a.md": topicA + strings.Repeat("x", 10240)}, "skill/references/a.md is 10308 bytes; the limit is 10240"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeEntry(t, t.TempDir(), "demo", goodManifest, "")
			for p, c := range tc.files {
				write(t, filepath.Join(dir, "skill", p), c)
			}
			e, err := LoadEntry(dir)
			if err != nil {
				t.Fatal(err)
			}
			errs := errors.Join(e.Validate(schema)...)
			switch {
			case tc.want == "" && errs != nil:
				t.Fatalf("want no error, got %v", errs)
			case tc.want != "" && (errs == nil || !strings.Contains(errs.Error(), tc.want)):
				t.Fatalf("want %q, got %v", tc.want, errs)
			}
		})
	}
}

func manyTopics(n int) map[string]string {
	files := map[string]string{}
	guide := goodSkill
	for i := range n {
		name := fmt.Sprintf("t%d", i)
		files["references/"+name+".md"] = "---\ndescription: T.\n---\n"
		guide += "[" + name + "](references/" + name + ".md)\n"
	}
	files["SKILL.md"] = guide
	return files
}

func TestSnapshotIsDeterministic(t *testing.T) {
	dir := writeEntry(t, t.TempDir(), "demo", goodManifest, goodSkill)
	if err := os.WriteFile(filepath.Join(dir, ".DS_Store"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := LoadEntry(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := e.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(dir, ManifestFile), now, now); err != nil {
		t.Fatal(err)
	}
	b, err := e.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("two snapshots of the same files differ")
	}
	zr, err := gzip.NewReader(bytes.NewReader(a))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	var names []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.ModTime.Unix() != 0 || h.Uid != 0 || h.Gid != 0 || h.Uname != "" {
			t.Fatalf("header %s: %+v", h.Name, h)
		}
		names = append(names, h.Name)
	}
	if got := strings.Join(names, ","); got != "skill/,skill/SKILL.md,trebi-connector.yaml" {
		t.Fatalf("names: %s", got)
	}
}

type mapFetch map[string][]byte

func (m mapFetch) Get(_ context.Context, url string) ([]byte, error) {
	if b, ok := m[url]; ok {
		return b, nil
	}
	return nil, errors.New("404 " + url)
}

func TestBuild(t *testing.T) {
	root := t.TempDir()
	demo, err := LoadEntry(writeEntry(t, root, "demo", goodManifest, goodSkill))
	if err != nil {
		t.Fatal(err)
	}
	prog, err := LoadEntry(writeEntry(t, root, "prog", progManifest, goodSkill))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 28, 12, 0, 0, 0, time.UTC)
	b := &Builder{BaseURL: BaseURL, Bin: t.TempDir(), Now: now, Log: io.Discard}
	if _, err := b.Build(context.Background(), []*Entry{demo, prog}); err == nil || !strings.Contains(err.Error(), "build connectors/prog-cli first") {
		t.Fatalf("no archives: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(b.Bin, "prog"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"linux/amd64", "darwin/arm64"} {
		if err := os.WriteFile(filepath.Join(b.Bin, "prog", BinaryFile("prog-cli", p)), []byte("archive "+p), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	o, err := b.Build(context.Background(), []*Entry{demo, prog})
	if err != nil {
		t.Fatal(err)
	}
	var idx Index
	if err := json.Unmarshal(o.Index, &idx); err != nil {
		t.Fatal(err)
	}
	snap := o.Snapshots["snapshots/demo/1.0.0.tar.gz"]
	if len(idx.Entries) != 2 || len(o.Snapshots) != 2 || snap == nil || len(o.Binaries) != 2 {
		t.Fatalf("index %s", o.Index)
	}
	pv := idx.Entries[1].Versions[0]
	if len(pv.Binaries) != 2 || pv.Binaries[0].Platform != "linux/amd64" ||
		pv.Binaries[0].URL != "https://catalog.trebi.ai/v1/bin/prog/2.0.0/prog-cli_linux_amd64.tar.gz" ||
		pv.Binaries[0].Digest != Digest([]byte("archive linux/amd64")) {
		t.Fatalf("binaries %+v", pv.Binaries)
	}
	if idx.Entries[0].Versions[0].Binaries != nil {
		t.Fatal("an entry with no install.catalog has no binaries")
	}
	ie := idx.Entries[0]
	if ie.Name != "demo" || ie.Latest != "1.0.0" || ie.Publisher != "community" || ie.Capabilities[0] != "actions" ||
		ie.Versions[0].URL != "https://catalog.trebi.ai/v1/snapshots/demo/1.0.0.tar.gz" ||
		ie.Versions[0].Digest != Digest(snap) || ie.Versions[0].PublishedAt != "2026-09-28T12:00:00Z" {
		t.Fatalf("entry %+v", ie)
	}

	if ie.Runs != RunsLocal || ie.Login != "" {
		t.Fatalf("local entry runs %q login %q", ie.Runs, ie.Login)
	}

	// The same version again keeps its record and uploads nothing. An entry
	// with no folder leaves the index, and the other entry keeps its versions.
	published := Index{Entries: slices.Clone(idx.Entries)}
	published.Entries[0].Versions = append([]IndexVersion{{Version: "0.9.0"}}, ie.Versions...)
	b2 := &Builder{BaseURL: BaseURL, Previous: &published, Now: now.Add(time.Hour), Log: io.Discard}
	o2, err := b2.Build(context.Background(), []*Entry{demo})
	if err != nil {
		t.Fatal(err)
	}
	if len(o2.Snapshots) != 0 || !strings.Contains(string(o2.Index), "2026-09-28T12:00:00Z") {
		t.Fatalf("rebuild: %d snapshots\n%s", len(o2.Snapshots), o2.Index)
	}
	idx2, err := ReadIndex(o2.Index)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx2.Entries) != 1 || idx2.Entries[0].Name != "demo" || !idx2.Has("demo", "0.9.0") || !idx2.Has("demo", "1.0.0") {
		t.Fatalf("index with no prog folder: %s", o2.Index)
	}

	// Other gzip bytes of the same tar are the same content.
	var regz bytes.Buffer
	zw := gzip.NewWriter(&regz)
	tarBytes, err := demo.Tar()
	if err != nil {
		t.Fatal(err)
	}
	zw.Write(tarBytes)
	zw.Close()
	prev := idx
	prev.Entries = []IndexEntry{ie}
	prev.Entries[0].Versions = []IndexVersion{{Version: "1.0.0", Digest: Digest(regz.Bytes()), URL: ie.Versions[0].URL, PublishedAt: "x"}}
	b3 := &Builder{BaseURL: BaseURL, Previous: &prev, Fetch: mapFetch{ie.Versions[0].URL: regz.Bytes()}, Now: now, Log: io.Discard}
	if _, err := b3.Build(context.Background(), []*Entry{demo}); err != nil {
		t.Fatalf("same content: %v", err)
	}

	// Changed content with the same version fails.
	if err := os.WriteFile(filepath.Join(demo.Dir, "skill", "SKILL.md"), []byte(goodSkill+"More.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b4 := &Builder{BaseURL: BaseURL, Previous: &idx, Fetch: mapFetch{ie.Versions[0].URL: snap}, Now: now, Log: io.Discard}
	if _, err := b4.Build(context.Background(), []*Entry{demo}); err == nil || !strings.Contains(err.Error(), "bump the version") {
		t.Fatalf("changed content: %v", err)
	}
}

// TestBuildOnline: an online server runs online, names its login, and has
// no program archive.
func TestBuildOnline(t *testing.T) {
	e, err := LoadEntry(writeEntry(t, t.TempDir(), "online", onlineManifest, goodSkill))
	if err != nil {
		t.Fatal(err)
	}
	b := &Builder{BaseURL: BaseURL, Bin: t.TempDir(), Now: time.Now(), Log: io.Discard}
	o, err := b.Build(context.Background(), []*Entry{e})
	if err != nil {
		t.Fatal(err)
	}
	var idx Index
	if err := json.Unmarshal(o.Index, &idx); err != nil {
		t.Fatal(err)
	}
	ie := idx.Entries[0]
	if ie.Runs != RunsOnline || ie.Login != "Log in with Online" || ie.Versions[0].Binaries != nil || len(o.Binaries) != 0 {
		t.Fatalf("online entry %+v", ie)
	}
}

func TestLatest(t *testing.T) {
	vs := []IndexVersion{{Version: "1.0.0"}, {Version: "1.2.0-rc.1"}, {Version: "1.1.0", Yanked: true}, {Version: "1.0.0+2"}}
	if got := latest(sorted(vs)); got != "1.0.0+2" {
		t.Fatalf("latest %s", got)
	}
	if got := latest([]IndexVersion{{Version: "0.1.0-rc.1"}}); got != "0.1.0-rc.1" {
		t.Fatalf("only pre-release: %s", got)
	}
	if CompareSemver("1.10.0", "1.9.0") != 1 || CompareSemver("1.0.0-rc.2", "1.0.0-rc.10") != -1 || CompareSemver("1.0.0-rc.1", "1.0.0") != -1 {
		t.Fatal("compare")
	}
}

func sorted(vs []IndexVersion) []IndexVersion {
	out := append([]IndexVersion(nil), vs...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if CompareSemver(out[j].Version, out[i].Version) < 0 {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func TestSigning(t *testing.T) {
	seed := bytes.Repeat([]byte{7}, ed25519.SeedSize)
	pub := base64.StdEncoding.EncodeToString(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))
	key, err := ParseSigningKey(base64.StdEncoding.EncodeToString(seed), pub)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseSigningKey(base64.StdEncoding.EncodeToString(seed), PublicKey); err == nil {
		t.Fatal("a throwaway key must not match the catalog key")
	}
	if _, err := ParseSigningKey("", ""); err == nil {
		t.Fatal("an empty key must fail")
	}
	dir := t.TempDir()
	o := &Output{Index: []byte(`{"entries":[]}` + "\n"), Snapshots: map[string][]byte{"snapshots/a/1.0.0.tar.gz": []byte("x")}}
	if err := o.Write(dir, key); err != nil {
		t.Fatal(err)
	}
	idx, _ := os.ReadFile(filepath.Join(dir, "v1", "index.json"))
	sig, _ := os.ReadFile(filepath.Join(dir, "v1", "index.json.sig"))
	raw, err := base64.StdEncoding.DecodeString(string(sig))
	if err != nil || !ed25519.Verify(key.Public().(ed25519.PublicKey), idx, raw) {
		t.Fatalf("signature does not verify: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "v1", "snapshots", "a", "1.0.0.tar.gz")); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseChecker(t *testing.T) {
	assets := map[string][]byte{}
	var sums strings.Builder
	for _, p := range DefaultPlatforms {
		name := "demo-cli_1.0.0_" + strings.Replace(p, "/", "_", 1) + ".tar.gz"
		assets[name] = []byte("bin " + p)
		sum := sha256.Sum256(assets[name])
		sums.WriteString(hex.EncodeToString(sum[:]) + "  " + name + "\n")
	}
	assets["SHA256SUMS"] = []byte(sums.String())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/acme/demo/releases/download/demo-cli/v1.0.0/")
		b, ok := assets[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	defer srv.Close()
	var m Manifest
	m.Version = "1.0.0"
	m.Install = &Install{GitHubRelease: &GitHubRelease{Repo: "acme/demo", Tag: "demo-cli/v{version}", Asset: "demo-cli_{version}_{os}_{arch}.tar.gz", Checksums: "SHA256SUMS"}, Bin: "demo-cli"}
	rc := ReleaseChecker{Fetch: HTTP{Client: srv.Client()}, GitHubURL: srv.URL}
	if err := rc.Check(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	assets["demo-cli_1.0.0_linux_arm64.tar.gz"] = []byte("tampered")
	if err := rc.Check(context.Background(), m); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("tampered: %v", err)
	}
	delete(assets, "demo-cli_1.0.0_linux_arm64.tar.gz")
	if err := rc.Check(context.Background(), m); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("missing: %v", err)
	}
}

func TestEntriesNames(t *testing.T) {
	root := t.TempDir()
	writeEntry(t, root, "a", strings.Replace(goodManifest, "name: demo", "name: a", 1), goodSkill)
	writeEntry(t, root, "b", strings.Replace(goodManifest, "name: demo", "name: b", 1), goodSkill)
	var out bytes.Buffer
	if err := run(context.Background(), []string{"entries", "--root", root, "a"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(out.String()); len(got) == 0 || got[0] != "a" || strings.Contains(out.String(), "b\t") {
		t.Fatalf("entries a: %q", out.String())
	}
	if err := run(context.Background(), []string{"entries", "--root", root, "nope"}, &out, io.Discard); err == nil {
		t.Fatal("unknown name must fail")
	}
}

func TestEntrySkillName(t *testing.T) {
	schema, err := LoadSchema(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	manifest := goodManifest + "install: {bin: demo-cli}\n"
	skill := "---\nname: other-cli\ndescription: Use demo-cli.\n---\nBody.\n"
	dir := writeEntry(t, t.TempDir(), "demo", manifest, skill)
	e, err := LoadEntry(dir)
	if err != nil {
		t.Fatal(err)
	}
	errs := errors.Join(e.Validate(schema)...)
	want := `frontmatter name "other-cli" must equal install.bin "demo-cli"`
	if errs == nil || !strings.Contains(errs.Error(), want) {
		t.Fatalf("want %q, got %v", want, errs)
	}
}

func TestReservedTopicsMatchSDK(t *testing.T) {
	if !slices.Equal(reservedTopics, skills.Reserved) {
		t.Fatalf("reservedTopics = %v; sdk/skills.Reserved = %v", reservedTopics, skills.Reserved)
	}
}

func TestSkillCopy(t *testing.T) {
	schema, err := LoadSchema(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	const guide = "---\nname: prog-cli\ndescription: Use prog-cli.\n---\nBody.\n[a](references/a.md)\n"
	const topic = "---\ndescription: A.\n---\nA.\n"
	skill := map[string]string{"SKILL.md": guide, "references/a.md": topic}
	for _, tc := range []struct {
		name string
		copy map[string]string // the folder copy
		want string
	}{
		{"no internal/skill/files", nil, "skill: connectors/prog-cli/internal/skill/files is missing; run go generate ./internal/skill"},
		{"same folder", skill, ""},
		{"other topic", map[string]string{"SKILL.md": guide, "references/a.md": topic + "More.\n"}, "skill: connectors/prog-cli/internal/skill/files differs from skill/ (references/a.md); run go generate ./internal/skill in connectors/prog-cli"},
		{"missing topic", map[string]string{"SKILL.md": guide}, "differs from skill/ (references/a.md)"},
		{"extra file", map[string]string{"SKILL.md": guide, "references/a.md": topic, "references/b.md": topic}, "differs from skill/ (references/b.md)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeSource(t, root, "prog-cli")
			src := filepath.Join(root, "connectors", "prog-cli")
			for p, c := range tc.copy {
				write(t, filepath.Join(src, SkillCopyDir, p), c)
			}
			dir := writeEntry(t, root, "prog", progManifest, guide)
			write(t, filepath.Join(dir, "skill", "references", "a.md"), topic)
			e, err := LoadEntry(dir)
			if err != nil {
				t.Fatal(err)
			}
			errs := errors.Join(e.Validate(schema)...)
			switch {
			case tc.want == "" && errs != nil:
				t.Fatalf("want no error, got %v", errs)
			case tc.want != "" && (errs == nil || !strings.Contains(errs.Error(), tc.want)):
				t.Fatalf("want %q, got %v", tc.want, errs)
			}
		})
	}
}
