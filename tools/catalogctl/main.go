// Command catalogctl validates the catalog and builds its signed index.
//
//	catalogctl validate [flags] [name...]
//	catalogctl build --out DIR [--bin DIR] [flags]
//	catalogctl skills --bin DIR [name...]
//	catalogctl pending [--previous FILE|URL]
//	catalogctl entries
//	catalogctl template-validate [name...]
//	catalogctl template-bundle --out DIR [name...]
//	catalogctl template-build --out DIR [--previous FILE|URL]
//	catalogctl template-entries [name...]
//	catalogctl keygen
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// PublicKey is the catalog key that the daemon embeds.
const PublicKey = "Av6bL0fDX2i7hUF5ioVDsznuNX6OJE8hzMc82/wj7oM="

// BaseURL is the public root of the published catalog.
const BaseURL = "https://catalog.trebi.ai/v1/"

func main() {
	ctx := context.Background()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "catalogctl:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: catalogctl validate|build|skills|pending|entries|template-validate|template-bundle|template-build|template-entries|keygen")
	}
	cmd, args := args[0], args[1:]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "the repository root")
	schema := fs.String("schema", "", "the manifest JSON Schema (default: <root>/schema/trebi-connector.schema.json)")
	github := fs.String("github-url", "https://github.com", "the GitHub base URL for release assets")
	checkAssets := fs.Bool("check-assets", false, "validate: fail an entry whose github_release assets do not exist")
	tschema := fs.String("template-schema", "", "template commands: the bundle JSON Schema (default: <root>/schema/trebi-template.schema.json)")
	out := fs.String("out", "", "build, template-build, template-bundle: the output folder")
	previous := fs.String("previous", "", "build, pending, template-build: the published index.json, as a file or a URL (template-build: the template index)")
	bin := fs.String("bin", "", "build: the folder of the program archives, as <name>/<bin>_<os>_<arch>.tar.gz; skills: the folder of the built programs, as <bin>")
	baseURL := fs.String("base-url", BaseURL, "build: the public URL of the v1 folder")
	pub := fs.String("public-key", PublicKey, "build: the expected public key of CATALOG_SIGNING_KEY")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *schema == "" {
		*schema = filepath.Join(*root, "schema", "trebi-connector.schema.json")
	}
	if *tschema == "" {
		*tschema = filepath.Join(*root, "schema", "trebi-template.schema.json")
	}
	fetch := HTTP{Client: &http.Client{Timeout: 5 * time.Minute}}
	rc := ReleaseChecker{Fetch: fetch, GitHubURL: *github}
	switch cmd {
	case "validate":
		entries, err := loadEntries(*root, fs.Args())
		if err != nil {
			return err
		}
		shared, err := LoadSharedSchemas(*root)
		if err != nil {
			return err
		}
		return validate(ctx, entries, *schema, shared, *checkAssets, rc, stdout)
	case "build":
		if *out == "" {
			return errors.New("build: --out is required")
		}
		entries, err := loadEntries(*root, nil)
		if err != nil {
			return err
		}
		shared, err := LoadSharedSchemas(*root)
		if err != nil {
			return err
		}
		if err := validate(ctx, entries, *schema, shared, false, rc, stdout); err != nil {
			return err
		}
		key, err := ParseSigningKey(os.Getenv("CATALOG_SIGNING_KEY"), *pub)
		if err != nil {
			return err
		}
		prev, err := readPrevious(ctx, fetch, *previous)
		if err != nil {
			return err
		}
		b := &Builder{BaseURL: *baseURL, Previous: prev, Fetch: fetch, Bin: *bin, Now: time.Now(), Log: stdout}
		o, err := b.Build(ctx, entries)
		if err != nil {
			return err
		}
		return o.Write(*out, key)
	case "skills":
		// Only an entry with a program that the catalog builds has a
		// skills command. An actions-only entry is exempt.
		if *bin == "" {
			return errors.New("skills: --bin is required")
		}
		entries, err := loadEntries(*root, fs.Args())
		if err != nil {
			return err
		}
		bad, n := 0, 0
		for _, e := range entries {
			if e.Manifest.CatalogBin() == "" {
				continue
			}
			n++
			if checkSkills(ctx, e, *bin, stdout) > 0 {
				bad++
			}
		}
		if bad > 0 {
			return fmt.Errorf("skills: %d of %d programs failed", bad, n)
		}
		return nil
	case "pending":
		entries, err := loadEntries(*root, nil)
		if err != nil {
			return err
		}
		prev, err := readPrevious(ctx, fetch, *previous)
		if err != nil {
			return err
		}
		return json.NewEncoder(stdout).Encode(Pending(entries, prev))
	case "entries":
		// One line per entry: the name, the version, and the program that
		// the catalog builds ("" when it builds none).
		entries, err := loadEntries(*root, fs.Args())
		if err != nil {
			return err
		}
		for _, e := range entries {
			fmt.Fprintf(stdout, "%s\t%s\t%s\n", e.Manifest.Name, e.Manifest.Version, e.Manifest.CatalogBin())
		}
		return nil
	case "template-validate":
		entries, err := loadTemplates(*root, fs.Args())
		if err != nil {
			return err
		}
		known, err := connectorNames(*root)
		if err != nil {
			return err
		}
		return validateTemplates(entries, *tschema, known, stdout)
	case "template-bundle":
		if *out == "" {
			return errors.New("template-bundle: --out is required")
		}
		entries, err := loadTemplates(*root, fs.Args())
		if err != nil {
			return err
		}
		known, err := connectorNames(*root)
		if err != nil {
			return err
		}
		if err := validateTemplates(entries, *tschema, known, stdout); err != nil {
			return err
		}
		if err := os.MkdirAll(*out, 0o755); err != nil {
			return err
		}
		for _, e := range entries {
			data, err := e.Bundle()
			if err != nil {
				return fmt.Errorf("%s: %w", e.Name(), err)
			}
			file := filepath.Join(*out, e.Name()+"-"+e.Publish.Version+".trebi-template")
			if err := os.WriteFile(file, data, 0o644); err != nil {
				return err
			}
		}
		return nil
	case "template-build":
		if *out == "" {
			return errors.New("template-build: --out is required")
		}
		entries, err := loadTemplates(*root, nil)
		if err != nil {
			return err
		}
		known, err := connectorNames(*root)
		if err != nil {
			return err
		}
		if err := validateTemplates(entries, *tschema, known, stdout); err != nil {
			return err
		}
		key, err := ParseSigningKey(os.Getenv("CATALOG_SIGNING_KEY"), *pub)
		if err != nil {
			return err
		}
		data, err := readSource(ctx, fetch, *previous)
		if err != nil {
			return fmt.Errorf("previous template index: %w", err)
		}
		prev, err := ReadTemplateIndex(data)
		if err != nil {
			return err
		}
		b := &Builder{BaseURL: *baseURL, Fetch: fetch, Now: time.Now(), Log: stdout}
		o, err := b.BuildTemplates(ctx, entries, prev)
		if err != nil {
			return err
		}
		return o.Write(*out, key)
	case "template-entries":
		entries, err := loadTemplates(*root, fs.Args())
		if err != nil {
			return err
		}
		for _, e := range entries {
			fmt.Fprintf(stdout, "%s\t%s\t%s\n", e.Name(), e.Publish.Version, e.Publish.Publisher)
		}
		return nil
	case "keygen":
		pubKey, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "CATALOG_SIGNING_KEY=%s\npublic key: %s\n",
			base64.StdEncoding.EncodeToString(key.Seed()), base64.StdEncoding.EncodeToString(pubKey))
		return nil
	}
	return fmt.Errorf("unknown command %q", cmd)
}

// loadEntries reads catalog/<name> for each name, or every entry.
func loadEntries(root string, names []string) ([]*Entry, error) {
	dir := filepath.Join(root, "catalog")
	if len(names) == 0 {
		des, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, d := range des {
			if d.IsDir() && !strings.HasPrefix(d.Name(), ".") && d.Name() != SharedDir {
				names = append(names, d.Name())
			}
		}
	}
	slices.Sort(names)
	var out []*Entry
	for _, n := range names {
		e, err := LoadEntry(filepath.Join(dir, n))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		out = append(out, e)
	}
	return out, nil
}

func validate(ctx context.Context, entries []*Entry, schemaPath string, shared SharedSchemas, checkAssets bool, rc ReleaseChecker, w io.Writer) error {
	schema, err := LoadSchema(schemaPath)
	if err != nil {
		return err
	}
	bad := 0
	for _, e := range entries {
		var errs []error
		for _, err := range append(e.Validate(schema), shared.Check(e)...) {
			errs = append(errs, err)
			fmt.Fprintf(w, "FAIL %s: %v\n", e.Name(), err)
		}
		if len(errs) > 0 {
			bad++
			continue
		}
		fmt.Fprintf(w, "ok   %s %s\n", e.Name(), e.Manifest.Version)
		if checkAssets {
			if err := rc.Check(ctx, e.Manifest); err != nil {
				fmt.Fprintf(w, "FAIL %s: release assets: %v\n", e.Name(), err)
				bad++
			}
		}
	}
	if bad > 0 {
		return fmt.Errorf("%d of %d entries failed", bad, len(entries))
	}
	return nil
}

// Build is one program archive that the catalog must build.
type Build struct {
	Name    string `json:"name"`
	Bin     string `json:"bin"`
	Version string `json:"version"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
}

// Pending lists the archives of each install.catalog entry whose version
// is not in prev.
func Pending(entries []*Entry, prev *Index) []Build {
	out := []Build{}
	for _, e := range entries {
		m := e.Manifest
		if m.CatalogBin() == "" || prev.Has(m.Name, m.Version) {
			continue
		}
		for _, p := range m.Targets() {
			goos, goarch, _ := strings.Cut(p, "/")
			out = append(out, Build{Name: m.Name, Bin: m.CatalogBin(), Version: m.Version, OS: goos, Arch: goarch})
		}
	}
	return out
}

// readSource reads a file or a URL. An empty src gives no bytes.
func readSource(ctx context.Context, f Fetcher, src string) ([]byte, error) {
	switch {
	case src == "":
		return nil, nil
	case strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://"):
		return f.Get(ctx, src)
	}
	return os.ReadFile(src)
}

func readPrevious(ctx context.Context, f Fetcher, src string) (*Index, error) {
	data, err := readSource(ctx, f, src)
	if err != nil {
		return nil, fmt.Errorf("previous index: %w", err)
	}
	return ReadIndex(data)
}

// loadTemplates reads templates/<name> for each name, or every entry. A
// missing templates folder gives no entries.
func loadTemplates(root string, names []string) ([]*TemplateEntry, error) {
	dir := filepath.Join(root, TemplateDir)
	if len(names) == 0 {
		des, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		for _, d := range des {
			if d.IsDir() && !strings.HasPrefix(d.Name(), ".") {
				names = append(names, d.Name())
			}
		}
	}
	slices.Sort(names)
	var out []*TemplateEntry
	for _, n := range names {
		e, err := LoadTemplate(filepath.Join(dir, n))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		out = append(out, e)
	}
	return out, nil
}

// connectorNames lists the entries of the connector catalog.
func connectorNames(root string) (map[string]bool, error) {
	des, err := os.ReadDir(filepath.Join(root, "catalog"))
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, d := range des {
		if d.IsDir() && !strings.HasPrefix(d.Name(), ".") && d.Name() != SharedDir {
			out[d.Name()] = true
		}
	}
	return out, nil
}

func validateTemplates(entries []*TemplateEntry, schemaPath string, known map[string]bool, w io.Writer) error {
	schema, err := LoadSchema(schemaPath)
	if err != nil {
		return err
	}
	bad := 0
	for _, e := range entries {
		errs := e.Validate(schema, known)
		for _, err := range errs {
			fmt.Fprintf(w, "FAIL template %s: %v\n", e.Name(), err)
		}
		if len(errs) > 0 {
			bad++
			continue
		}
		fmt.Fprintf(w, "ok   template %s %s\n", e.Name(), e.Publish.Version)
	}
	if bad > 0 {
		return fmt.Errorf("%d of %d templates failed", bad, len(entries))
	}
	return nil
}
