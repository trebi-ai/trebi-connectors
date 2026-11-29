package infisical

import (
	"strings"
	"testing"
)

func TestParseRef(t *testing.T) {
	cases := []struct {
		ref, folder, name string
		ok                bool
	}{
		{"ocral/dev/_/MAC_PASSWORD", "ocral/dev/_", "MAC_PASSWORD", true},
		{"ocral/dev/app/db/PASS", "ocral/dev/app/db", "PASS", true},
		{"ocral/dev/NAME", "", "", false},
		{"ocral/dev/_/", "", "", false},
		{"/dev/_/X", "", "", false},
		{"", "", "", false},
	}
	for _, c := range cases {
		f, name, ok := ParseRef(c.ref)
		if ok != c.ok || name != c.name || (ok && f.String() != c.folder) {
			t.Errorf("%q: %v %q %v", c.ref, f, name, ok)
		}
	}
	f, _, _ := ParseRef("p/e/a/b/N")
	if f.Path != "/a/b" || f.Ref("N") != "p/e/a/b/N" {
		t.Errorf("folder %+v", f)
	}
	if f, _, _ := ParseRef("p/e/_/N"); f.Path != "/" {
		t.Errorf("root path %q", f.Path)
	}
}

func TestParseFolder(t *testing.T) {
	if f, ok := ParseFolder("p/e/_"); !ok || f.Path != "/" || f.Env != "e" {
		t.Errorf("%+v %v", f, ok)
	}
	if _, ok := ParseFolder("p/e"); ok {
		t.Error("a folder with no path")
	}
}

func TestScope(t *testing.T) {
	p := Project{ID: "id1", Name: "My App", Slug: "app"}
	cases := []struct {
		scope, env, path string
		env_ok, path_ok  bool
	}{
		{"", "dev", "/", true, true},
		{"app", "dev", "/x", true, true},
		{"My App/dev", "dev", "/x", true, true},
		{"id1/prod", "dev", "/", false, true},
		{"app/dev/_", "dev", "/", true, true},
		{"app/dev/_", "dev", "/x", true, false},
		{"app/dev/x", "dev", "/x/y", true, true},
		{"app/dev/x", "dev", "/xy", true, false},
		{"other", "dev", "/", false, true},
	}
	for _, c := range cases {
		sc, err := ParseScope(c.scope)
		if err != nil {
			t.Fatal(err)
		}
		if got := sc.MatchesEnv(p, c.env); got != c.env_ok {
			t.Errorf("%q env %s: %v", c.scope, c.env, got)
		}
		if got := sc.ContainsPath(c.path); got != c.path_ok {
			t.Errorf("%q path %s: %v", c.scope, c.path, got)
		}
	}
	if _, err := ParseScope("a//b"); err == nil {
		t.Error("an empty part worked")
	}
}

func TestParseSecretsShapes(t *testing.T) {
	for name, in := range map[string]string{
		"export":  `[{"key":"A","value":"1"},{"key":"B","value":"2"}]`,
		"secrets": `[{"secretKey":"A","secretValue":"1","secretPath":"/"},{"secretKey":"B","secretValue":"2"}]`,
		"map":     `{"A":"1","B":"2"}`,
	} {
		got, err := parseSecrets([]byte(in), "/")
		if err != nil || len(got) != 2 || got[0].Name != "A" || got[1].Value != "2" || got[1].Path != "/" {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	if got, err := parseSecrets([]byte("  "), "/"); err != nil || got != nil {
		t.Errorf("empty: %v, %v", got, err)
	}
	if _, err := parseSecrets([]byte("not json"), "/"); err == nil {
		t.Error("bad JSON worked")
	}
}

func TestSecretStringHasNoValue(t *testing.T) {
	s := Secret{Name: "A", Value: "value-not-real"}
	if strings.Contains(s.String(), "value-not-real") {
		t.Error("String shows the value")
	}
}

func TestParseProjects(t *testing.T) {
	ps, err := parseProjects([]byte(`[{"id":"1","name":"A","slug":"a","environments":[{"slug":"dev"},{"name":"prod"}]},{"name":"no id"}]`))
	if err != nil || len(ps) != 1 || len(ps[0].Envs) != 2 || ps[0].Envs[1] != "prod" {
		t.Errorf("%+v, %v", ps, err)
	}
	ps, err = parseProjects([]byte(`{"project":{"id":"2","name":"B","environments":["dev"]}}`))
	if err != nil || len(ps) != 1 || ps[0].Display() != "B" || ps[0].Envs[0] != "dev" {
		t.Errorf("%+v, %v", ps, err)
	}
}
