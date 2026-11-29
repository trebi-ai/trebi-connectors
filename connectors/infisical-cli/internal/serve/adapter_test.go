package serve

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trebi-ai/trebi-connectors/connectors/infisical-cli/internal/fakes"
	"github.com/trebi-ai/trebi-connectors/connectors/infisical-cli/internal/infisical"
	"github.com/trebi-ai/trebi-connectors/sdk"
	"github.com/trebi-ai/trebi-connectors/sdk/sdktest"
)

// The fake infisical holds these values. They are not real secrets.
const newValue = "new-value-not-real-9"

func newAdapter(t *testing.T) (*Adapter, string) {
	t.Helper()
	store := fakes.Install(t)
	return New(infisical.New("", "", false), "test", WithEvery(20*time.Millisecond)), store
}

func refs(items []sdk.SecretItem) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Ref)
	}
	return out
}

func TestResolveRef(t *testing.T) {
	a, _ := newAdapter(t)
	want := map[string]string{
		"ocral/dev/_/MAC_PASSWORD": "mac-pass-not-real",
		"ocral/dev/app/DB_URL":     "db-url-not-real",
		"ocral/dev/app/db/DB_PASS": "db-pass-not-real",
		"ocral/prod/_/API_KEY":     "prod-key-not-real",
		"Other/dev/_/TOKEN":        "token-not-real",
		"p2/dev/_/TOKEN":           "token-not-real",
	}
	var in []string
	for ref := range want {
		in = append(in, ref)
	}
	res, err := a.ResolveSecrets(context.Background(), sdk.SecretsResolveParams{Refs: in})
	if err != nil {
		t.Fatal(err)
	}
	for ref, v := range want {
		if res.Values[ref] != v {
			t.Errorf("%s = %q, want %q", ref, res.Values[ref], v)
		}
	}
	if len(res.Missing) != 0 {
		t.Errorf("missing %v", res.Missing)
	}
}

func TestResolveMissing(t *testing.T) {
	a, _ := newAdapter(t)
	in := []string{
		"ocral/dev/_/NOPE", "ocral/dev/nofolder/X", "ocral/nope/_/API_KEY", "nope/dev/_/API_KEY",
		"short/ref", "ocral/dev/_/", "ocral/dev/_/API_KEY",
	}
	res, err := a.ResolveSecrets(context.Background(), sdk.SecretsResolveParams{Refs: in})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Missing) != 6 || len(res.Values) != 1 || res.Values["ocral/dev/_/API_KEY"] != "api-key-not-real" {
		t.Fatalf("values %v missing %v", res.Values, res.Missing)
	}
}

func TestInfisicalOneExportPerFolder(t *testing.T) {
	a, store := newAdapter(t)
	res, err := a.ResolveSecrets(context.Background(), sdk.SecretsResolveParams{Refs: []string{
		"ocral/dev/_/MAC_PASSWORD", "ocral/dev/app/DB_URL", "ocral/dev/_/API_KEY", "ocral/dev/app/DB_URL", "ocral/prod/_/API_KEY",
	}})
	if err != nil || len(res.Values) != 4 {
		t.Fatalf("resolve: %v, %v", res, err)
	}
	if n := fakes.Count(t, store, "export"); n != 3 {
		t.Errorf("%d export calls for 3 folders", n)
	}
	if n := fakes.Count(t, store, "sm projects list"); n != 1 {
		t.Errorf("%d project list calls", n)
	}
}

func TestResolveByProjectID(t *testing.T) {
	a, store := newAdapter(t)
	id := "0b1c2d3e-0000-4000-8000-000000000000"
	if _, err := a.ResolveSecrets(context.Background(), sdk.SecretsResolveParams{Refs: []string{id + "/dev/_/X"}}); err != nil {
		t.Fatal(err)
	}
	if fakes.Count(t, store, "sm projects") != 0 {
		t.Error("an id needs no project lookup")
	}
}

func TestListFiltersAndPages(t *testing.T) {
	a, _ := newAdapter(t)
	ctx := context.Background()
	all, err := a.ListSecrets(ctx, sdk.SecretQuery{})
	if err != nil || all.Total != 6 || len(all.Items) != 6 {
		t.Fatalf("all: %+v, %v", all, err)
	}
	first := all.Items[0]
	if first.Ref != "ocral/dev/_/API_KEY" || first.Name != "API_KEY" || first.Folder != "ocral/dev/_" {
		t.Errorf("first item %+v", first)
	}
	for _, c := range []struct {
		name string
		q    sdk.SecretQuery
		want int
	}{
		{"project scope", sdk.SecretQuery{Folders: []string{"ocral"}}, 5},
		{"env scope", sdk.SecretQuery{Folders: []string{"ocral/dev"}}, 4},
		{"path scope holds the paths below", sdk.SecretQuery{Folders: []string{"ocral/dev/app"}}, 2},
		{"root scope holds the root only", sdk.SecretQuery{Folders: []string{"ocral/dev/_"}}, 2},
		{"two scopes", sdk.SecretQuery{Folders: []string{"ocral/prod", "other"}}, 2},
		{"scope by name", sdk.SecretQuery{Folders: []string{"Other"}}, 1},
		{"scope and folder", sdk.SecretQuery{Folders: []string{"ocral"}, Folder: "ocral/dev/app/db"}, 1},
		{"folder outside the scope", sdk.SecretQuery{Folders: []string{"other"}, Folder: "ocral"}, 0},
		{"query", sdk.SecretQuery{Query: "api"}, 2},
	} {
		p, err := a.ListSecrets(ctx, c.q)
		if err != nil || p.Total != c.want {
			t.Errorf("%s: total %d, want %d (%v, %v)", c.name, p.Total, c.want, refs(p.Items), err)
		}
	}

	var got []string
	cursor := ""
	for pages := 0; ; pages++ {
		p, err := a.ListSecrets(ctx, sdk.SecretQuery{Limit: 4, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, refs(p.Items)...)
		if p.Next == "" {
			if pages != 1 {
				t.Errorf("%d pages, want 2", pages+1)
			}
			break
		}
		cursor = p.Next
	}
	if len(got) != 6 {
		t.Errorf("paged refs %v", got)
	}
	if _, err := a.ListSecrets(ctx, sdk.SecretQuery{Cursor: "***"}); sdk.CodeOf(err) != sdk.CodeInvalid {
		t.Errorf("bad cursor: %v", err)
	}
	if _, err := a.ListSecrets(ctx, sdk.SecretQuery{Folder: "ocral//x"}); sdk.CodeOf(err) != sdk.CodeInvalid {
		t.Errorf("bad folder: %v", err)
	}
}

func TestListHasNoValue(t *testing.T) {
	a, _ := newAdapter(t)
	p, err := a.ListSecrets(context.Background(), sdk.SecretQuery{})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(p)
	if strings.Contains(string(b), "not-real") {
		t.Errorf("the list holds a value: %s", b)
	}
}

func TestLoggedOutStatus(t *testing.T) {
	a, store := newAdapter(t)
	fakes.LogOut(t, store)
	ctx := context.Background()
	st, err := a.AuthStatus(ctx)
	if err != nil || st.State != sdk.StateAuthRequired || st.Reason != sdk.ReasonLoggedOut {
		t.Fatalf("status %+v, %v", st, err)
	}
	if _, err := a.ListSecrets(ctx, sdk.SecretQuery{}); sdk.CodeOf(err) != sdk.CodeAuthRequired {
		t.Errorf("list when logged out: %v", err)
	}
	if _, err := a.ResolveSecrets(ctx, sdk.SecretsResolveParams{Refs: []string{"ocral/dev/_/API_KEY"}}); sdk.CodeOf(err) != sdk.CodeAuthRequired {
		t.Errorf("resolve when logged out: %v", err)
	}
	os.Remove(filepath.Join(store, "loggedout")) //nolint:errcheck // the test
	if st, _ = a.AuthStatus(ctx); st.State != sdk.StateConnected {
		t.Errorf("status after the login: %+v", st)
	}
}

func TestLoginWaitsForMachineLogin(t *testing.T) {
	a, store := newAdapter(t)
	fakes.LogOut(t, store)
	c := sdktest.Start(a)
	defer c.Close() //nolint:errcheck // the test ends
	if _, err := c.Initialize(sdk.InitializeParams{}); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		os.Remove(filepath.Join(store, "loggedout")) //nolint:errcheck // the test
	}()
	if _, err := c.LogIn(MethodExisting); err != nil {
		t.Fatal(err)
	}
}

func TestSetValueNotInArgv(t *testing.T) {
	a, store := newAdapter(t)
	ctx := context.Background()
	it, err := a.SetSecret(ctx, sdk.SecretsSetParams{Folder: "ocral/dev/app", Name: "NEW_ONE", Value: newValue})
	if err != nil || it.Ref != "ocral/dev/app/NEW_ONE" {
		t.Fatalf("set: %+v, %v", it, err)
	}
	if _, err := a.UpdateSecret(ctx, sdk.SecretsUpdateParams{Ref: "ocral/dev/_/API_KEY", Value: newValue + "-2"}); err != nil {
		t.Fatal(err)
	}
	res, _ := a.ResolveSecrets(ctx, sdk.SecretsResolveParams{Refs: []string{"ocral/dev/app/NEW_ONE", "ocral/dev/_/API_KEY"}})
	if res.Values["ocral/dev/app/NEW_ONE"] != newValue || res.Values["ocral/dev/_/API_KEY"] != newValue+"-2" {
		t.Fatalf("stored %v", res.Values)
	}
	if strings.Contains(fakes.Calls(t, store), newValue) {
		t.Error("the value is in argv or in the env of an infisical call")
	}
}

func TestInfisicalTempFileRemoved(t *testing.T) {
	store := fakes.Install(t)
	state := t.TempDir()
	t.Setenv(sdk.EnvStateDir, state)
	a := New(infisical.New("", "", true), "test")
	if _, err := a.SetSecret(context.Background(), sdk.SecretsSetParams{Folder: "ocral/dev/_", Name: "FILE_TEST", Value: newValue}); err != nil {
		t.Fatal(err)
	}
	files := fakes.SetFiles(t, store)
	if len(files) != 2 || files[0] != "-rw-------" || !strings.HasPrefix(files[1], state) {
		t.Fatalf("the value file: %v", files)
	}
	if _, err := os.Stat(files[1]); !os.IsNotExist(err) {
		t.Errorf("the value file is still there: %v", err)
	}
	if left, _ := os.ReadDir(state); len(left) != 0 {
		t.Errorf("the state folder holds %d entries", len(left))
	}
}

func TestSetRefusals(t *testing.T) {
	a, _ := newAdapter(t)
	ctx := context.Background()
	cases := map[string]sdk.SecretsSetParams{
		"exists":     {Folder: "ocral/dev/_", Name: "API_KEY", Value: "x"},
		"empty":      {Folder: "ocral/dev/_", Name: "E", Value: ""},
		"slash":      {Folder: "ocral/dev/_", Name: "a/b", Value: "x"},
		"equals":     {Folder: "ocral/dev/_", Name: "a=b", Value: "x"},
		"field":      {Folder: "ocral/dev/_", Name: "F", Field: "password", Value: "x"},
		"no env":     {Folder: "ocral", Name: "F", Value: "x"},
		"no project": {Folder: "nope/dev/_", Name: "F", Value: "x"},
	}
	for name, p := range cases {
		err := func() error { _, err := a.SetSecret(ctx, p); return err }()
		if c := sdk.CodeOf(err); c != sdk.CodeInvalid && !(name == "no project" && c == sdk.CodeNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := a.UpdateSecret(ctx, sdk.SecretsUpdateParams{Ref: "ocral/dev/_/NOPE", Value: "x"}); sdk.CodeOf(err) != sdk.CodeNotFound {
		t.Errorf("update of a missing secret: %v", err)
	}
}

func TestDeleteRemovesSecret(t *testing.T) {
	a, _ := newAdapter(t)
	ctx := context.Background()
	if err := a.DeleteSecret(ctx, sdk.SecretsDeleteParams{Ref: "ocral/dev/app/DB_URL"}); err != nil {
		t.Fatal(err)
	}
	p, _ := a.ListSecrets(ctx, sdk.SecretQuery{})
	if p.Total != 5 {
		t.Errorf("total %d after the delete", p.Total)
	}
	if err := a.DeleteSecret(ctx, sdk.SecretsDeleteParams{Ref: "ocral/dev/app/DB_URL"}); sdk.CodeOf(err) != sdk.CodeNotFound {
		t.Errorf("second delete: %v", err)
	}
}
