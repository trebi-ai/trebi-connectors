package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

const (
	contractDir    = "testdata/contract"
	templateSchema = "../../schema/trebi-template.schema.json"
)

func gunzip(t *testing.T, data []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestTemplateContract checks the two bundle writers against the vendored
// fixtures of trebi.
func TestTemplateContract(t *testing.T) {
	// The manifest name is the folder name, and the fixture is for weekly-planner.
	dir := filepath.Join(t.TempDir(), "weekly-planner")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join(contractDir, "good"))); err != nil {
		t.Fatal(err)
	}
	e, err := LoadTemplate(dir)
	if err != nil {
		t.Fatal(err)
	}
	wantManifest, err := os.ReadFile(filepath.Join(contractDir, "good.manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	gotManifest, err := e.Manifest().JSON()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotManifest, wantManifest) {
		t.Fatalf("manifest differs\n%s\nwant\n%s", gotManifest, wantManifest)
	}
	m := e.Manifest()
	if !m.MemorySeed || len(m.Connectors) != 2 || m.Connectors[0] != (TemplateConnector{Name: "email", Type: "email"}) {
		t.Fatalf("manifest %+v", m)
	}
	want, err := os.ReadFile(filepath.Join(contractDir, "good.trebi-template"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.Bundle()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gunzip(t, got), gunzip(t, want)) {
		t.Fatal("the tar bytes differ from good.trebi-template")
	}
}
