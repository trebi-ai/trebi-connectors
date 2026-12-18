package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trebi-ai/trebi-connectors/sdk/skills"
	"gopkg.in/yaml.v3"
)

// testDoc is the --json tree of a small program.
var testDoc = SkillsDoc{
	Bin:     "demo-cli",
	Name:    "demo-cli",
	Version: "1.0.0",
	Topics:  []SkillsTopic{{Name: "a", Description: "Topic a.", Size: 30}},
	Commands: SkillsNode{Name: "demo-cli", Usage: "Demo.", Flags: []SkillsFlag{
		{Name: "workspace", Aliases: []string{"w"}, Usage: "The workspace.", TakesValue: true},
		{Name: "json", Aliases: []string{"j"}, Usage: "Print JSON."},
	}, Commands: []SkillsNode{
		{Path: "item", Name: "item", Aliases: []string{"i"}, Usage: "Work items.", Commands: []SkillsNode{
			{Path: "item list", Name: "list", Aliases: []string{"ls"}, Usage: "List items.", Marks: []string{"core"}, Flags: []SkillsFlag{
				{Name: "limit", Usage: "The maximum.", TakesValue: true},
			}},
			{Path: "item get", Name: "get", Usage: "Get an item.", ArgsUsage: "<key>", Marks: []string{"core"}},
		}},
		{Path: "op", Name: "op", Usage: "Operations.", Commands: []SkillsNode{
			{Path: "op search", Name: "search", Usage: "Search."},
		}},
		{Path: "auth", Name: "auth", Usage: "Log in.", Marks: []string{"standalone"}, Commands: []SkillsNode{
			{Path: "auth login", Name: "login", Usage: "Log in.", Marks: []string{"standalone"}},
		}},
		{Path: "label", Name: "label", Usage: "Labels.", Commands: []SkillsNode{
			{Path: "label list", Name: "list", Usage: "List labels."},
		}},
		{Path: "serve", Name: "serve", Marks: []string{"hidden"}, Flags: []SkillsFlag{{Name: "sandbox"}}},
	}},
}

func TestExamples(t *testing.T) {
	guide := []GuideFile{{Rel: "SKILL.md", Data: []byte("Text demo-cli item list.\n" +
		"```bash\n" +
		"$ demo-cli item list --limit 5\n" +
		"demo-cli item get \\\n" +
		"  ENG-1 -w acme\n" +
		"demo-cli -j item list | jq '.[] | .name'  # one name per line\n" +
		"demo-cli item get \"A B\" 2>&1 >out.txt\n" +
		"echo '{}' | demo-op search && gh pr list\n" +
		"KEY=x demo-cli item get <key>  # comment\n" +
		"gh issue view 1\n" +
		"```\n")}}
	got := Examples(guide, "demo-cli")
	want := []Example{
		{"SKILL.md", 3, []string{"item", "list", "--limit", "5"}},
		{"SKILL.md", 4, []string{"item", "get", "ENG-1", "-w", "acme"}},
		{"SKILL.md", 6, []string{"-j", "item", "list"}},
		{"SKILL.md", 7, []string{"item", "get", "A B"}},
		{"SKILL.md", 8, []string{"op", "search"}},
		{"SKILL.md", 9, []string{"item", "get", "<key>"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("examples\n got %q\nwant %q", got, want)
	}
}

func TestResolve(t *testing.T) {
	for _, tc := range []struct {
		args       string
		path, want string
	}{
		{"item list --limit 5", "item list", ""},
		{"i ls", "item list", ""},
		{"-w acme item list", "item list", ""},
		{"--workspace=acme item get ENG-1", "item get", ""},
		{"item list -j", "item list", ""},
		{"item <cmd>", "item", ""},
		{"item list --help", "item list", ""},
		{"item nope", "", "unknown command nope under demo-cli item"},
		{"item list --nope 1", "", "unknown flag --nope for demo-cli item list"},
		{"item list --limit=5 --nope=1", "", "unknown flag --nope for demo-cli item list"},
	} {
		n, path, err := testDoc.resolve(strings.Fields(tc.args))
		switch {
		case tc.want != "" && (err == nil || err.Error() != tc.want):
			t.Errorf("%s: want %q, got %v", tc.args, tc.want, err)
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", tc.args, err)
		case tc.want == "" && strings.Join(path, " ") != tc.path:
			t.Errorf("%s: path %q, want %q", tc.args, strings.Join(path, " "), tc.path)
		case tc.want == "" && n.Path != tc.path:
			t.Errorf("%s: node %q, want %q", tc.args, n.Path, tc.path)
		}
	}
	if errs := CheckAccuracy(testDoc, []Example{{"references/a.md", 4, []string{"item", "nope"}}}); len(errs) != 1 ||
		!strings.HasPrefix(errs[0].Error(), "references/a.md:4: demo-cli item nope: unknown command") {
		t.Fatalf("accuracy %v", errs)
	}
}

func TestCheckReference(t *testing.T) {
	if errs := CheckReference(testDoc); len(errs) != 0 {
		t.Fatalf("hidden serve has no usage: %v", errs)
	}
	var d SkillsDoc
	b, _ := json.Marshal(testDoc)
	json.Unmarshal(b, &d)
	d.Commands.Commands[0].Commands[0].Usage = ""
	d.Commands.Flags[0].Usage = ""
	errs := errors.Join(CheckReference(d)...)
	if errs == nil || !strings.Contains(errs.Error(), "demo-cli item list has no usage") || !strings.Contains(errs.Error(), "demo-cli --workspace has no usage") {
		t.Fatalf("reference %v", errs)
	}
}

const surfaceManifest = goodManifest + `  operations:
    - {name: search, label: Search, description: Find., command: [demo-op, search], readonly: true}
events:
  protocol: trebi-connector/1
  command: demo-cli serve
  types: [{type: item.created}]
channel: {features: [typing, rooms.list]}
`

const surfaceGuide = "---\nname: demo-cli\ndescription: Demo.\n---\n" +
	"Set `DEMO_KEY`. Events: `item.created`. Channel: `typing`, `rooms.list`.\n" +
	"```bash\ndemo-cli item list\ndemo-cli item get ENG-1\ndemo-op search\n```\n"

func TestCheckSurface(t *testing.T) {
	var m Manifest
	if err := yaml.Unmarshal([]byte(surfaceManifest), &m); err != nil {
		t.Fatal(err)
	}
	if got := m.ChannelFeatures(); !reflect.DeepEqual(got, []string{"typing", "rooms.list"}) {
		t.Fatalf("features %v", got)
	}
	check := func(guide string) error {
		g := []GuideFile{{Rel: "SKILL.md", Data: []byte(guide)}}
		return errors.Join(CheckSurface(m, g, testDoc, Examples(g, "demo-cli"))...)
	}
	if err := check(surfaceGuide); err != nil {
		t.Fatalf("full guide: %v", err)
	}
	if err := check(strings.Replace(surfaceGuide, "demo-op search", "demo-op get|list", 1)); err == nil || !strings.Contains(err.Error(), "operation search") {
		t.Fatalf("no search: %v", err)
	}
	if err := check(strings.Replace(surfaceGuide, "demo-op search", "demo-op search|get", 1)); err != nil {
		t.Fatalf("list form: %v", err)
	}
	for _, tc := range []struct{ from, to, want string }{
		{"`item.created`", "item.created", "event type item.created"},
		{"`DEMO_KEY`", "DEMO_KEY", "required input DEMO_KEY"},
		{"`rooms.list`", "rooms.list", "channel feature rooms.list"},
		{"demo-cli item get ENG-1\n", "", "no example runs the core command demo-cli item get"},
	} {
		err := check(strings.Replace(surfaceGuide, tc.from, tc.to, 1))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("want %q, got %v", tc.want, err)
		}
	}
}

func TestBreadth(t *testing.T) {
	ex := []Example{{Args: []string{"item", "list"}}, {Args: []string{"i", "get", "X"}}, {Args: []string{"op", "search"}}, {Args: []string{"nope"}}}
	guide := []GuideFile{{Rel: "SKILL.md", Data: []byte("abc")}}
	r := Breadth(testDoc, ex, guide)
	if r.Groups != 4 || r.Covered != 2 || r.Sizes["SKILL.md"] != 3 {
		t.Fatalf("breadth %+v", r)
	}
}

const (
	fakeGuide = "---\nname: demo-cli\ndescription: Demo.\n---\n[a](references/a.md)\n"
	fakeTopic = "---\ndescription: Topic a.\n---\nA.\n"
)

// fakePointer builds the pointer of a test SDK skill, with fault applied.
func fakePointer(t *testing.T, fault string) []byte {
	t.Helper()
	s := &skills.Skill{
		Bin:     "demo-cli",
		Version: "1.0.0",
		Files: fstest.MapFS{
			"SKILL.md":        {Data: []byte(fakeGuide)},
			"references/a.md": {Data: []byte(fakeTopic)},
		},
		Root: skills.Command{Name: "demo-cli", Usage: "Demo."},
	}
	ptr, err := s.Pointer()
	if err != nil {
		t.Fatal(err)
	}
	text := string(ptr)
	switch fault {
	case "setup-description":
		text = strings.Replace(text, "description: Demo.", "description: Other.", 1)
	case "setup-table":
		text = strings.Replace(text, "`demo-cli skills commands`", "`demo-cli skills-table-fail`", 1)
	case "setup-version":
		text += "\nVersion 1.0.0.\n"
	}
	return []byte(text)
}

// fakeProgram writes a shell script that answers each skills form from the
// files in its folder. fault changes one answer.
func fakeProgram(t *testing.T, fault string) (prog, skillDir string) {
	t.Helper()
	dir := t.TempDir()
	skillDir = filepath.Join(dir, "skill")
	write(t, filepath.Join(skillDir, "SKILL.md"), fakeGuide)
	write(t, filepath.Join(skillDir, "references", "a.md"), fakeTopic)
	write(t, filepath.Join(dir, "pointer.md"), string(fakePointer(t, fault)))
	doc, _ := json.Marshal(testDoc)
	write(t, filepath.Join(dir, "doc.json"), string(doc))
	export := `mkdir -p "$3/demo-cli/references" && cp "$D/skill/SKILL.md" "$3/demo-cli/SKILL.md" && cp "$D/skill/references/a.md" "$3/demo-cli/references/a.md"`
	setup := `mkdir -p "$3/demo-cli" && cp "$D/pointer.md" "$3/demo-cli/SKILL.md"`
	nope := `echo "unknown topic $2; topics: a" >&2; exit 2`
	index := `echo "Guide. Run demo-cli skills commands for the commands."`
	sub := `cat "$D/skill/references/a.md"`
	tableFail := `echo "table command failed" >&2; exit 1`
	switch fault {
	case "home":
		index += `; touch "$HOME/.democonfig"`
	case "home-export":
		export += `; touch "$HOME/.democonfig-ex"`
	case "home-setup":
		setup += `; touch "$HOME/.democonfig-setup"`
	case "export":
		export += ` && echo x >> "$3/demo-cli/SKILL.md"`
	case "export-layout":
		export = `mkdir -p "$3/references" && cp "$D/skill/SKILL.md" "$3/SKILL.md" && cp "$D/skill/references/a.md" "$3/references/a.md"`
	case "nope":
		nope = "exit 0"
	case "subfile":
		sub = `printf 'other\n'`
	}
	script := `#!/bin/sh
D="` + dir + `"
if [ "$1" != skills ]; then echo "unknown command $1" >&2; exit 1; fi
case "$2" in
"") ` + index + ` ;;
--json) cat "$D/doc.json" ;;
--setup) ` + setup + ` ;;
--export) ` + export + ` ;;
commands) echo "# demo-cli $*" ;;
demo-cli) cat "$D/skill/SKILL.md" ;;
a) cat "$D/skill/references/a.md" ;;
demo-cli/references/a.md) ` + sub + ` ;;
skills-table-fail) ` + tableFail + ` ;;
*) ` + nope + ` ;;
esac
`
	if fault == "none" {
		script = "#!/bin/sh\necho \"No help topic for '$1'\" >&2\nexit 3\n"
	}
	prog = filepath.Join(dir, "bin", "demo-cli")
	write(t, prog, script)
	if err := os.Chmod(prog, 0o755); err != nil {
		t.Fatal(err)
	}
	return prog, skillDir
}

func TestRunContract(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct{ fault, want string }{
		{"", ""},
		{"home", "skills wrote to HOME (.democonfig)"},
		{"home-export", "skills wrote to HOME (.democonfig-ex)"},
		{"home-setup", "skills wrote to HOME (.democonfig-setup)"},
		{"export", "skills --export: SKILL.md differs from the skill folder"},
		{"nope", "skills no-such-topic: exit 0"},
		{"subfile", "skills demo-cli/references/a.md: output differs from skills a"},
	} {
		t.Run("fault "+tc.fault, func(t *testing.T) {
			prog, skillDir := fakeProgram(t, tc.fault)
			doc, errs := RunContract(ctx, prog, skillDir, t.TempDir())
			err := errors.Join(errs...)
			switch {
			case tc.want == "" && err != nil:
				t.Fatalf("want no error, got %v", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Fatalf("want %q, got %v", tc.want, err)
			}
			if doc.Bin != "demo-cli" {
				t.Fatalf("doc %+v", doc)
			}
		})
	}
	t.Run("no skills command", func(t *testing.T) {
		prog, skillDir := fakeProgram(t, "none")
		_, errs := RunContract(ctx, prog, skillDir, t.TempDir())
		if len(errs) != 1 || errs[0].Error() != "no skills command" {
			t.Fatalf("want one error, got %v", errs)
		}
	})
}

func TestRunContractSetup(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct{ fault, want string }{
		{"setup-description", "description lines differ from SKILL.md"},
		{"setup-table", "skills --setup table demo-cli skills-table-fail"},
		{"setup-version", `pointer holds the version "1.0.0"`},
	} {
		t.Run(tc.fault, func(t *testing.T) {
			prog, skillDir := fakeProgram(t, tc.fault)
			_, errs := RunContract(ctx, prog, skillDir, t.TempDir())
			err := errors.Join(errs...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}

func TestRunContractExportLayout(t *testing.T) {
	prog, skillDir := fakeProgram(t, "export-layout")
	_, errs := RunContract(context.Background(), prog, skillDir, t.TempDir())
	err := errors.Join(errs...)
	if err == nil || !strings.Contains(err.Error(), "skills --export:") || !strings.Contains(err.Error(), "must hold only demo-cli/") {
		t.Fatalf("want export layout error, got %v", err)
	}
}

func TestRunContractSubFile(t *testing.T) {
	prog, skillDir := fakeProgram(t, "")
	_, errs := RunContract(context.Background(), prog, skillDir, t.TempDir())
	if err := errors.Join(errs...); err != nil {
		t.Fatalf("a matching sub-file must pass: %v", err)
	}
	prog, skillDir = fakeProgram(t, "subfile")
	_, errs = RunContract(context.Background(), prog, skillDir, t.TempDir())
	err := errors.Join(errs...)
	if err == nil || !strings.Contains(err.Error(), "skills demo-cli/references/a.md: output differs from skills a") {
		t.Fatalf("want sub-file error, got %v", err)
	}
}

func TestRunSkillsCommand(t *testing.T) {
	root := t.TempDir()
	writeEntry(t, root, "demo", goodManifest, goodSkill)
	writeSource(t, root, "demo-cli")
	prog, skillDir := fakeProgram(t, "")
	m := strings.NewReplacer("name: demo", "name: prog", "version: 1.0.0", "version: 1.0.0\ninstall: {catalog: true, bin: demo-cli}").Replace(surfaceManifest)
	dir := writeEntry(t, root, "prog", m, surfaceGuide+"[a](references/a.md)\n")
	topic, _ := os.ReadFile(filepath.Join(skillDir, "references", "a.md"))
	write(t, filepath.Join(dir, "skill", "references", "a.md"), string(topic))
	guide, _ := os.ReadFile(filepath.Join(dir, "skill", "SKILL.md"))
	write(t, filepath.Join(skillDir, "SKILL.md"), string(guide)) // the export of the program

	var out bytes.Buffer
	if err := run(context.Background(), []string{"skills", "--root", root, "--bin", filepath.Dir(prog)}, &out, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if strings.Contains(out.String(), "demo:") || strings.Contains(out.String(), " demo ") {
		t.Fatalf("an actions-only entry is checked:\n%s", out.String())
	}
	for _, want := range []string{"ok   prog skills contract", "ok   prog skills accuracy", "ok   prog skills reference", "ok   prog skills surface", "info prog: skills breadth: 2 of 4"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("want %q in\n%s", want, out.String())
		}
	}

	// A wrong example fails the command.
	write(t, filepath.Join(dir, "skill", "SKILL.md"), string(guide)+"```\ndemo-cli item nope\n```\n")
	write(t, filepath.Join(skillDir, "SKILL.md"), string(guide)+"```\ndemo-cli item nope\n```\n")
	out.Reset()
	err := run(context.Background(), []string{"skills", "--root", root, "--bin", filepath.Dir(prog), "prog"}, &out, &out)
	if err == nil || !strings.Contains(out.String(), "FAIL prog: skills accuracy: SKILL.md:") {
		t.Fatalf("wrong example: %v\n%s", err, out.String())
	}
}
