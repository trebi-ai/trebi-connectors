package skills

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

const (
	guideMD = "---\nname: demo-cli\ndescription: Use demo-cli.\n---\n\n# demo-cli\n\nPlan with [planning](references/planning.md).\n\n" +
		standaloneStart + "\n\nLog in with `demo-cli auth login`.\n\n" + standaloneEnd + "\n\nEnd.\n"
	planningMD = "---\ndescription: Plan the work.\n---\n\n# Planning\n\nBack to [the guide](../SKILL.md). See [setup](setup.md#token).\n"
	setupMD    = "---\ndescription: \"Set up the login.\"\nstandalone: true\n---\n\n# Setup\n"
)

func testFiles() fstest.MapFS {
	return fstest.MapFS{
		"SKILL.md":               {Data: []byte(guideMD)},
		"references/planning.md": {Data: []byte(planningMD)},
		"references/setup.md":    {Data: []byte(setupMD)},
	}
}

func testRoot() Command {
	return Command{
		Name: "demo-cli",
		Flags: []Flag{
			{Name: "timeout", TakesValue: true, Usage: "Time limit"},
			{Name: "token", TakesValue: true, Usage: "API token"},
		},
		Commands: []Command{
			{Name: "work-item", Aliases: []string{"wi"}, Usage: "Manage work items", Commands: []Command{
				{Name: "list", Usage: "List work items"},
				{Name: "create", Aliases: []string{"new"}, Usage: "Create a work item", ArgsUsage: "<title>", Flags: []Flag{
					{Name: "project", Aliases: []string{"p"}, Required: true, TakesValue: true, Usage: "The project"},
					{Name: "draft", Usage: "Keep it as a draft"},
				}},
				{Name: "comment", Usage: "Manage comments", Commands: []Command{
					{Name: "create", Usage: "Add a comment"},
				}},
			}},
			{Name: "listen", Usage: "Print events", Flags: []Flag{{Name: "since", TakesValue: true, Usage: "Start time"}}},
			{Name: "serve", Usage: "Speak the protocol"},
			{Name: "debug", Usage: "Debug things", Hidden: true},
		},
	}
}

func testSkill() *Skill {
	return &Skill{
		Bin:     "demo-cli",
		Version: "1.2.3",
		Files:   testFiles(),
		Root:    testRoot(),
		Marks: Marks{
			"serve":     {Hidden},
			"listen":    {Standalone},
			"--token":   {Standalone},
			"work-item": {Core},
		},
	}
}

func run(t *testing.T, s *Skill, args ...string) string {
	t.Helper()
	var b bytes.Buffer
	if err := s.Run(&b, args); err != nil {
		t.Fatalf("Run(%q): %v", args, err)
	}
	return b.String()
}

func runErr(t *testing.T, s *Skill, args ...string) string {
	t.Helper()
	err := s.Run(&bytes.Buffer{}, args)
	if err == nil {
		t.Fatalf("Run(%q): no error", args)
	}
	return err.Error()
}

func contains(t *testing.T, out string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("output has no %q:\n%s", w, out)
		}
	}
}

func lacks(t *testing.T, out string, bad ...string) {
	t.Helper()
	for _, w := range bad {
		if strings.Contains(out, w) {
			t.Errorf("output has %q:\n%s", w, out)
		}
	}
}

func TestValidate(t *testing.T) {
	topic := func(desc string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("---\ndescription: " + desc + "\n---\n\nText.\n")}
	}
	for _, tc := range []struct {
		name  string
		edit  func(fstest.MapFS)
		marks Marks
		want  string
	}{
		{"good", nil, nil, ""},
		{"no SKILL.md", func(f fstest.MapFS) { delete(f, "SKILL.md") }, nil, "the skill has no SKILL.md"},
		{"other file", func(f fstest.MapFS) { f["notes.txt"] = topic("x") }, nil, "notes.txt: the skill folder holds only SKILL.md and references/*.md"},
		{"other folder", func(f fstest.MapFS) { f["references/deep/x.md"] = topic("x") }, nil, "references/deep: the skill folder holds only"},
		{"not md", func(f fstest.MapFS) { f["references/x.txt"] = topic("x") }, nil, "references/x.txt: the skill folder holds only"},
		{"bad name", func(f fstest.MapFS) { f["references/Big.md"] = topic("x") }, nil, "references/Big.md: the topic name must match"},
		{"reserved name", func(f fstest.MapFS) { f["references/commands.md"] = topic("x") }, nil, `references/commands.md: "commands" is a reserved name`},
		{"too many topics", func(f fstest.MapFS) {
			for i := range MaxTopics {
				f["references/t"+string(rune('a'+i))+".md"] = topic("x")
			}
		}, nil, "the skill has 12 topics; the limit is 10"},
		{"no description", func(f fstest.MapFS) {
			f["references/x.md"] = &fstest.MapFile{Data: []byte("---\nname: x\n---\n\nText.\n")}
		}, nil, "references/x.md: the frontmatter needs a one-line description"},
		{"no frontmatter", func(f fstest.MapFS) { f["references/x.md"] = &fstest.MapFile{Data: []byte("Text.\n")} }, nil, "references/x.md: the frontmatter needs a one-line description"},
		{"folded description", func(f fstest.MapFS) {
			f["references/x.md"] = &fstest.MapFile{Data: []byte("---\ndescription: >\n  two\n  lines\n---\n")}
		}, nil, "references/x.md: the frontmatter needs a one-line description"},
		{"bad standalone", func(f fstest.MapFS) {
			f["references/x.md"] = &fstest.MapFile{Data: []byte("---\ndescription: x\nstandalone: yes\n---\n")}
		}, nil, `references/x.md: standalone must be true or false, not "yes"`},
		{"broken link", func(f fstest.MapFS) {
			f["references/x.md"] = &fstest.MapFile{Data: []byte("---\ndescription: x\n---\n\nSee [y](y.md).\n")}
		}, nil, `references/x.md: the link "y.md" names a file that does not exist`},
		{"link out of the folder", func(f fstest.MapFS) {
			f["SKILL.md"] = &fstest.MapFile{Data: []byte("See [z](../z.md).\n")}
		}, nil, `SKILL.md: the link "../z.md" names a file that does not exist`},
		{"unknown mark path", nil, Marks{"work-item nope": {Core}}, `marks: "work-item nope" names no command or flag`},
		{"unknown mark flag", nil, Marks{"listen --nope": {Core}}, `marks: "listen --nope" names no command or flag`},
		{"unknown mark", nil, Marks{"listen": {"odd"}}, `marks: "listen" has the unknown mark "odd"`},
		{"bad standalone block", func(f fstest.MapFS) {
			f["references/x.md"] = &fstest.MapFile{Data: []byte("---\ndescription: x\n---\n\n" + standaloneStart + "\nText.\n")}
		}, nil, "references/x.md line 5: " + standaloneStart + " has no end"},
		{"open frontmatter", func(f fstest.MapFS) {
			f["references/x.md"] = &fstest.MapFile{Data: []byte("---\ndescription: x\n")}
		}, nil, "references/x.md: the frontmatter is not closed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testSkill()
			files := testFiles()
			if tc.edit != nil {
				tc.edit(files)
			}
			s.Files = files
			if tc.marks != nil {
				s.Marks = tc.marks
			}
			err := s.Validate()
			switch {
			case tc.want == "" && err != nil:
				t.Fatal(err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestTopics(t *testing.T) {
	got, err := testSkill().Topics()
	if err != nil {
		t.Fatal(err)
	}
	want := []Topic{
		{Name: "planning", Description: "Plan the work.", Size: len(planningMD)},
		{Name: "setup", Description: "Set up the login.", Size: len(setupMD)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestRewriteLinks(t *testing.T) {
	for _, tc := range []struct {
		name, file, md, want string
	}{
		{"guide to topic", "SKILL.md", "See [planning](references/planning.md).", "See planning (run `x skills planning`)."},
		{"guide to guide", "SKILL.md", "See [the guide](SKILL.md).", "See the guide (run `x skills demo`)."},
		{"topic to guide", "references/a.md", "Back to [the guide](../SKILL.md).", "Back to the guide (run `x skills demo`)."},
		{"topic to topic", "references/a.md", "See [b](b.md) and [c](./c.md).", "See b (run `x skills b`) and c (run `x skills c`)."},
		{"fragment", "SKILL.md", "See [it](references/b.md#part-two).", "See it (run `x skills b`)."},
		{"absolute URL", "SKILL.md", "See [docs](https://example.com/references/b.md).", "See [docs](https://example.com/references/b.md)."},
		{"code block", "SKILL.md", "```md\n[b](references/b.md)\n```\n[b](references/b.md)", "```md\n[b](references/b.md)\n```\nb (run `x skills b`)"},
		{"code span", "SKILL.md", "Write `[b](references/b.md)` or [b](references/b.md).", "Write `[b](references/b.md)` or b (run `x skills b`)."},
		{"code in the text", "SKILL.md", "See [`b` tasks](references/b.md).", "See `b` tasks (run `x skills b`)."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := rewriteLinks(tc.md, tc.file, "x", "demo"); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRenderGuide(t *testing.T) {
	const src = "---\nname: x\ndescription: y\n---\n\n\n# Title\n\nA\n\n" + standaloneStart + "\n\nB\n\n" + standaloneEnd + "\n\nC\n\n"
	for _, tc := range []struct {
		name string
		src  string
		omit bool
		want string
	}{
		{"standalone", src, false, "# Title\n\nA\n\nB\n\nC\n"},
		{"omit", src, true, "# Title\n\nA\n\nC\n"},
		{"no frontmatter", "A\n" + standaloneStart + "\nB\n" + standaloneEnd + "\nC", false, "A\nB\nC\n"},
		{"block at the end", "A\n\n" + standaloneStart + "\n\nB\n\n" + standaloneEnd + "\n", true, "A\n"},
		{"two blocks", "A\n\n" + standaloneStart + "\n\nB\n\n" + standaloneEnd + "\n\n" + standaloneStart + "\n\nC\n\n" + standaloneEnd + "\n\nD\n", true, "A\n\nD\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := renderGuide("SKILL.md", []byte(tc.src), tc.omit)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRenderGuideErrors(t *testing.T) {
	for _, tc := range []struct {
		name, src, want string
	}{
		{"end with no start", "A\n" + standaloneEnd + "\n", "SKILL.md line 2: " + standaloneEnd + " has no start"},
		{"nested start", standaloneStart + "\nA\n" + standaloneStart + "\n" + standaloneEnd + "\n", "SKILL.md line 3: " + standaloneStart + " is inside a standalone block"},
		{"start with no end", "A\n\n" + standaloneStart + "\nB\n", "SKILL.md line 3: " + standaloneStart + " has no end"},
		{"unknown marker", "A\n<!-- standalone:x -->\n", `SKILL.md line 2: unknown marker "<!-- standalone:x -->"`},
		{"open frontmatter", "---\nname: x\n", "SKILL.md: the frontmatter is not closed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, omit := range []bool{false, true} {
				_, err := renderGuide("SKILL.md", []byte(tc.src), omit)
				if err == nil || err.Error() != tc.want {
					t.Fatalf("omit=%v: got %v, want %q", omit, err, tc.want)
				}
			}
		})
	}
}

func golden(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeGolden(t *testing.T, path, got string) {
	t.Helper()
	if os.Getenv("UPDATE_GOLDEN") == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRenderIndex(t *testing.T) {
	got := run(t, testSkill())
	const path = "testdata/index.golden"
	writeGolden(t, path, got)
	if want := golden(t, path); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRunIndex(t *testing.T) {
	out := run(t, testSkill())
	contains(t, out,
		"# demo-cli skills\n",
		"Print one with `demo-cli skills demo-cli`. Print a sub-file with `demo-cli skills demo-cli/<FILE>`.",
		"## demo-cli",
		"Use demo-cli.",
		"references/planning.md",
		"references/setup.md",
		"skills commands",
	)
	lacks(t, out, "Plan with planning", "description: Use demo-cli.", "<!--")

	if got := run(t, testSkill(), "--raw"); got != guideMD {
		t.Fatalf("--raw: got %q", got)
	}
}

func TestRunSkillByName(t *testing.T) {
	out := run(t, testSkill(), "demo-cli")
	want := "# demo-cli\n\nPlan with planning (run `demo-cli skills planning`).\n\nLog in with `demo-cli auth login`.\n\nEnd.\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if got := run(t, testSkill(), "demo-cli", "--raw"); got != guideMD {
		t.Fatalf("--raw: got %q", got)
	}
}

func TestRunSubFile(t *testing.T) {
	out := run(t, testSkill(), "demo-cli/references/planning.md")
	want := "# Planning\n\nBack to the guide (run `demo-cli skills demo-cli`). See setup (run `demo-cli skills setup`).\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if short := run(t, testSkill(), "planning"); short != out {
		t.Fatalf("short form gave %q, want %q", short, out)
	}
	if got := run(t, testSkill(), "demo-cli/references/planning.md", "--raw"); got != planningMD {
		t.Fatalf("--raw: got %q", got)
	}
}

func TestRunTopic(t *testing.T) {
	out := run(t, testSkill(), "planning")
	want := "# Planning\n\nBack to the guide (run `demo-cli skills demo-cli`). See setup (run `demo-cli skills setup`).\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if got := run(t, testSkill(), "planning", "--raw"); got != planningMD {
		t.Fatalf("--raw: got %q", got)
	}
}

func TestRunUnknownRef(t *testing.T) {
	msg := runErr(t, testSkill(), "nope")
	contains(t, msg, `unknown ref "nope"`, "demo-cli", "demo-cli/references/planning.md", "demo-cli/references/setup.md", "planning", "setup")
	msg = runErr(t, testSkill(), "demo-cli/nope.md")
	contains(t, msg, `unknown ref "demo-cli/nope.md"`, "demo-cli/references/planning.md", "setup")
}

func TestRunOldExport(t *testing.T) {
	contains(t, runErr(t, testSkill(), "export", "x"), "use --export <dir>")
	contains(t, runErr(t, testSkill(), "export"), "use --export <dir>")
}

func TestRunCommands(t *testing.T) {
	out := run(t, testSkill(), "commands")
	contains(t, out,
		"# demo-cli\n",
		"- `work-item` (wi): Manage work items (list, create, comment)\n",
		"- `listen`: Print events\n",
		"## Global flags\n\n- `--timeout VALUE`: Time limit\n- `--token VALUE`: API token\n",
	)
	lacks(t, out, "serve", "debug")

	out = run(t, testSkill(), "commands", "work-item")
	contains(t, out, "# demo-cli work-item\n", "Aliases: `wi`", "- `comment`: Manage comments (create)\n", "- `list`: List work items\n")

	t.Run("summary", func(t *testing.T) {
		s := testSkill()
		g := Command{Name: "many"}
		for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"} {
			g.Commands = append(g.Commands, Command{Name: n})
		}
		s.Root.Commands = append(s.Root.Commands, g)
		contains(t, run(t, s, "commands"), "- `many` (a, b, c, d, e, f, g, h, …)\n")
	})
}

func TestRunCommandsLeaf(t *testing.T) {
	out := run(t, testSkill(), "commands", "work-item", "create")
	contains(t, out,
		"# demo-cli work-item create\n\nCreate a work item\n",
		"demo-cli work-item create [flags] <title>",
		"Aliases: `new`",
		"## Flags\n\n- `--project, -p VALUE` (required): The project\n- `--draft`: Keep it as a draft\n",
		"## Inherited flags\n\n- `--timeout VALUE`: Time limit\n- `--token VALUE`: API token\n",
	)
	if alias := run(t, testSkill(), "commands", "wi", "new"); alias != out {
		t.Fatalf("the alias gives another output:\n%s", alias)
	}
	if one := run(t, testSkill(), "commands", "work-item create"); one != out {
		t.Fatalf("one path argument gives another output:\n%s", one)
	}
}

func TestRunCommandsUnknown(t *testing.T) {
	msg := runErr(t, testSkill(), "commands", "work-item", "nope")
	contains(t, msg, `unknown command "nope" in `+"`demo-cli work-item`", "list, create, comment")
	msg = runErr(t, testSkill(), "commands", "serve")
	contains(t, msg, `unknown command "serve" in `+"`demo-cli`")
}

func TestOmitStandalone(t *testing.T) {
	s := testSkill()
	contains(t, run(t, s), "references/setup.md", "references/planning.md")
	contains(t, run(t, s, "demo-cli"), "auth login")
	contains(t, run(t, s, "commands"), "`listen`", "--token")
	contains(t, run(t, s, "setup"), "# Setup")

	s.OmitStandalone = true
	index := run(t, s)
	lacks(t, index, "`setup`", "references/setup.md")
	contains(t, index, "references/planning.md")
	contains(t, run(t, s, "demo-cli"), "End.")
	lacks(t, run(t, s, "demo-cli"), "auth login")
	root := run(t, s, "commands")
	lacks(t, root, "listen", "--token")
	contains(t, root, "--timeout")
	lacks(t, run(t, s, "commands", "work-item", "create"), "--token")
	contains(t, runErr(t, s, "setup"), "Trebi sets this up")
	contains(t, runErr(t, s, "commands", "listen"), `unknown command "listen"`)
	contains(t, runErr(t, s, "nope"), "planning")
	lacks(t, runErr(t, s, "nope"), "setup")
}

func TestMarksInherit(t *testing.T) {
	doc, err := testSkill().Doc()
	if err != nil {
		t.Fatal(err)
	}
	wi := doc.Commands.Commands[0]
	for _, n := range []Node{wi, wi.Commands[0], wi.Commands[1], wi.Commands[2], wi.Commands[2].Commands[0]} {
		if !reflect.DeepEqual(n.Marks, []Mark{Core}) {
			t.Errorf("%q: marks %v, want [core]", n.Path, n.Marks)
		}
	}
	if f := wi.Commands[1].Flags[0]; !reflect.DeepEqual(f.Marks, []Mark{Core}) {
		t.Errorf("flag %q: marks %v, want [core]", f.Name, f.Marks)
	}
	if got := wi.Commands[2].Commands[0].Path; got != "work-item comment create" {
		t.Errorf("path %q", got)
	}
}

func TestMarksUnknownPath(t *testing.T) {
	s := testSkill()
	s.Marks["work-item delete"] = []Mark{Core}
	if err := s.Validate(); err == nil || !strings.Contains(err.Error(), `"work-item delete" names no command or flag`) {
		t.Fatalf("got %v", err)
	}
}

func TestDocJSON(t *testing.T) {
	s := testSkill()
	s.OmitStandalone = true
	var doc map[string]any
	if err := json.Unmarshal([]byte(run(t, s, "--json")), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["bin"] != "demo-cli" || doc["name"] != "demo-cli" || doc["version"] != "1.2.3" {
		t.Fatalf("bin, name, or version: %v", doc)
	}
	topics := doc["topics"].([]any)
	if len(topics) != 1 || topics[0].(map[string]any)["name"] != "planning" {
		t.Fatalf("topics: %v", topics)
	}
	root := doc["commands"].(map[string]any)
	if root["name"] != "demo-cli" || root["path"] != "" {
		t.Fatalf("root: %v", root)
	}
	marks := map[string]any{}
	for _, c := range root["commands"].([]any) {
		c := c.(map[string]any)
		marks[c["name"].(string)] = c["marks"]
	}
	want := map[string]any{
		"work-item": []any{"core"},
		"listen":    []any{"standalone"},
		"serve":     []any{"hidden"},
		"debug":     []any{"hidden"},
	}
	if !reflect.DeepEqual(marks, want) {
		t.Fatalf("marks: got %v, want %v", marks, want)
	}
	create := root["commands"].([]any)[0].(map[string]any)["commands"].([]any)[1].(map[string]any)
	if create["args_usage"] != "<title>" {
		t.Fatalf("args_usage: %v", create)
	}
	project := create["flags"].([]any)[0].(map[string]any)
	if project["required"] != true || project["takes_value"] != true {
		t.Fatalf("flag: %v", project)
	}
	token := root["flags"].([]any)[1].(map[string]any)
	if !reflect.DeepEqual(token["marks"], []any{"standalone"}) {
		t.Fatalf("token: %v", token)
	}
}

func TestExport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	sibling := filepath.Join(dir, "other")
	for _, p := range []string{"demo-cli/references/old.md", "demo-cli/references/keep.txt", "demo-cli/other.md", "other/keep.md"} {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(p), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run(t, testSkill(), "--export", dir)
	for name, f := range testFiles() {
		p := filepath.Join(dir, "demo-cli", filepath.FromSlash(name))
		got, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, f.Data) {
			t.Errorf("%s differs", name)
		}
		if st, _ := os.Stat(p); st.Mode().Perm() != 0o644 {
			t.Errorf("%s: mode %v", name, st.Mode().Perm())
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "demo-cli", "references", "old.md")); !os.IsNotExist(err) {
		t.Errorf("references/old.md is still there: %v", err)
	}
	for _, name := range []string{"demo-cli/references/keep.txt", "demo-cli/other.md", "other/keep.md"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); err != nil {
			t.Errorf("%s is gone: %v", name, err)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(sibling, "keep.md")); string(got) != "other/keep.md" {
		t.Errorf("sibling changed: %q", got)
	}
}

func TestSetupGolden(t *testing.T) {
	dir := t.TempDir()
	if err := testSkill().Setup(dir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "demo-cli", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	const path = "testdata/setup/SKILL.md"
	writeGolden(t, path, string(got))
	if want := golden(t, path); string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if st, _ := os.Stat(filepath.Join(dir, "demo-cli", "SKILL.md")); st.Mode().Perm() != 0o644 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
	lacks(t, string(got), "1.2.3", "Version:", "v0.")

	s := testSkill()
	const folded = "---\nname: demo-cli\ndescription: >\n  Folded line one\n  folded line two.\n---\n\n# demo-cli\n"
	s.Files = fstest.MapFS{"SKILL.md": {Data: []byte(folded)}}
	ptr, err := s.Pointer()
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(ptr), "description: >\n  Folded line one\n  folded line two.\n")
	contains(t, run(t, s), "Folded line one folded line two.")
}

func TestSetupStable(t *testing.T) {
	a := testSkill()
	b := testSkill()
	b.Version = "9.9.9"
	pa, err := a.Pointer()
	if err != nil {
		t.Fatal(err)
	}
	pb, err := b.Pointer()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pa, pb) {
		t.Fatalf("pointers differ:\n%s\n%s", pa, pb)
	}
	da, db := t.TempDir(), t.TempDir()
	if err := a.Setup(da); err != nil {
		t.Fatal(err)
	}
	if err := b.Setup(db); err != nil {
		t.Fatal(err)
	}
	fa, err := os.ReadFile(filepath.Join(da, "demo-cli", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	fb, err := os.ReadFile(filepath.Join(db, "demo-cli", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fa, fb) {
		t.Fatalf("setup files differ:\n%s\n%s", fa, fb)
	}
}

func TestSetupOmitStandalone(t *testing.T) {
	s := testSkill()
	s.OmitStandalone = true
	p, err := s.Pointer()
	if err != nil {
		t.Fatal(err)
	}
	contains(t, string(p), "demo-cli skills demo-cli/references/planning.md")
	lacks(t, string(p), "references/setup.md", "Set up the login.")
}

func TestSetupRemovesReferences(t *testing.T) {
	dir := t.TempDir()
	refs := filepath.Join(dir, "demo-cli", "references")
	if err := os.MkdirAll(refs, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"old.md", "keep.txt"} {
		if err := os.WriteFile(filepath.Join(refs, name), []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := testSkill().Setup(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(refs, "old.md")); !os.IsNotExist(err) {
		t.Errorf("old.md is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(refs, "keep.txt")); err != nil {
		t.Errorf("keep.txt is gone: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "demo-cli", "SKILL.md")); err != nil {
		t.Errorf("SKILL.md is missing: %v", err)
	}
}

func TestSetupNoState(t *testing.T) {
	home, tmp, dir := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", tmp)
	if err := testSkill().Setup(dir); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{home, tmp} {
		entries, err := os.ReadDir(folder)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Errorf("%s has %v", folder, entries)
		}
	}
	top, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(top) != 1 || top[0].Name() != "demo-cli" {
		t.Fatalf("%s has %v", dir, top)
	}
	files, err := os.ReadDir(filepath.Join(dir, "demo-cli"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name() != "SKILL.md" {
		t.Fatalf("%s/demo-cli has %v", dir, files)
	}
}

func TestTopicWithSkillName(t *testing.T) {
	s := testSkill()
	f := testFiles()
	f["references/demo-cli.md"] = &fstest.MapFile{Data: []byte("---\ndescription: Same.\n---\n\nText.\n")}
	s.Files = f
	err := s.Validate()
	if err == nil || !strings.Contains(err.Error(), `"demo-cli" is the skill name`) {
		t.Fatalf("got %v", err)
	}
}

func TestReservedTopics(t *testing.T) {
	for _, name := range []string{"commands", "export", "ls", "scan", "undo"} {
		t.Run(name, func(t *testing.T) {
			s := testSkill()
			f := testFiles()
			f["references/"+name+".md"] = &fstest.MapFile{Data: []byte("---\ndescription: Reserved.\n---\n\nText.\n")}
			s.Files = f
			err := s.Validate()
			if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%q is a reserved name", name)) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestPointerSharedLines(t *testing.T) {
	ptr, err := testSkill().Pointer()
	if err != nil {
		t.Fatal(err)
	}
	shared := strings.ReplaceAll(SharedLines, "<cli>", "demo-cli")
	shared = strings.ReplaceAll(shared, "<name>", "demo-cli")
	head, bullets, ok := strings.Cut(shared, "- Run ")
	if !ok {
		t.Fatal("SharedLines has no bullets")
	}
	if !strings.Contains(string(ptr), strings.TrimSuffix(head, "\n\n")) {
		t.Errorf("pointer lacks the fixed paragraphs:\n%s", ptr)
	}
	if !strings.Contains(string(ptr), "- Run "+bullets) {
		t.Errorf("pointer lacks the bullets:\n%s", ptr)
	}
}

func TestRequested(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{[]string{"x", "skills"}, true},
		{[]string{"x"}, false},
		{[]string{"x", "-w", "a", "skills"}, false},
	} {
		if got := Requested(tc.args); got != tc.want {
			t.Errorf("Requested(%q) = %v", tc.args, got)
		}
	}
}

func TestRunFlagErrors(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"commands", "--json"}, "--json does not work with commands"},
		{[]string{"export"}, "use --export <dir>"},
		{[]string{"export", "d"}, "use --export <dir>"},
		{[]string{"--raw", "export", "d"}, "use --export <dir>"},
		{[]string{"--raw", "--json"}, "use --raw or --json, not both"},
		{[]string{"--json", "planning"}, "--json takes no topic"},
		{[]string{"planning", "more"}, "too many arguments"},
		{[]string{"--odd"}, "unknown flag --odd"},
		{[]string{"--setup"}, "--setup needs one folder"},
		{[]string{"--export"}, "--export needs one folder"},
		{[]string{"--raw", "--setup", "d"}, "--raw does not work with --setup"},
		{[]string{"--json", "--export", "d"}, "--json does not work with --export"},
		{[]string{"--setup", "d", "extra"}, "--setup takes no other word"},
		{[]string{"--setup", "d", "--export", "e"}, "use --setup or --export, not both"},
	} {
		contains(t, runErr(t, testSkill(), tc.args...), tc.want)
	}
	contains(t, run(t, testSkill(), "--help"), "Usage: demo-cli skills")
	contains(t, run(t, testSkill(), "--help"), "--setup")
}
