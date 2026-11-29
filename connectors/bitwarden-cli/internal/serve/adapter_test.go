package serve

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/trebi-ai/trebi-connectors/connectors/bitwarden-cli/internal/fakes"
	"github.com/trebi-ai/trebi-connectors/connectors/bitwarden-cli/internal/rbw"
	"github.com/trebi-ai/trebi-connectors/sdk"
	"github.com/trebi-ai/trebi-connectors/sdk/sdktest"
)

// The fake rbw holds these values. They are not real secrets.
const (
	githubPass = "hunter2-not-real"
	newValue   = "new-value-not-real-9"
)

// TestMain lets the test binary act as the editor that rbw starts.
func TestMain(m *testing.M) {
	if handled, err := rbw.RunEditor(os.Args); handled {
		if err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func newAdapter(t *testing.T) (*Adapter, string) {
	t.Helper()
	vault := fakes.Install(t)
	return New(rbw.New("", false), "test", WithEvery(20*time.Millisecond)), vault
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
	res, err := a.ResolveSecrets(context.Background(), sdk.SecretsResolveParams{Refs: []string{
		"Development/Github Fritz", "Development/Github Fritz#username", "Development/Github Fritz#token",
		"Development/Github Fritz#notes", "Loose item", "Development/Infra/Db root#password",
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"Development/Github Fritz":           githubPass,
		"Development/Github Fritz#username":  "fritz",
		"Development/Github Fritz#token":     "tok-not-real-1",
		"Development/Github Fritz#notes":     "note one",
		"Loose item":                         "loose-pass-not-real",
		"Development/Infra/Db root#password": "db-pass-not-real",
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
	res, err := a.ResolveSecrets(context.Background(), sdk.SecretsResolveParams{Refs: []string{
		"Development/Nothing here", "Development/Github Fritz#nofield", "Development/Deploy key",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Missing) != 2 || res.Values["Development/Deploy key"] != "deploy-pass-not-real" {
		t.Fatalf("values %v missing %v", res.Values, res.Missing)
	}
	if len(res.Values) != 1 {
		t.Errorf("a missing ref has a value: %v", res.Values)
	}
}

func TestResolveSameNameInTwoFolders(t *testing.T) {
	a, _ := newAdapter(t)
	res, err := a.ResolveSecrets(context.Background(), sdk.SecretsResolveParams{Refs: []string{"Development/Github Fritz", "Personal/Github Fritz"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Values["Development/Github Fritz"] != githubPass || res.Values["Personal/Github Fritz"] != "other-pass-not-real" {
		t.Fatalf("values %v", res.Values)
	}
}

func TestListFiltersAndPages(t *testing.T) {
	a, _ := newAdapter(t)
	ctx := context.Background()
	all, err := a.ListSecrets(ctx, sdk.SecretQuery{})
	if err != nil || all.Total != 6 || len(all.Items) != 6 {
		t.Fatalf("all: %+v, %v", all, err)
	}
	// The scope keeps a folder and the folders below it.
	dev, _ := a.ListSecrets(ctx, sdk.SecretQuery{Folders: []string{"Development"}})
	if dev.Total != 3 {
		t.Errorf("Development: %v", refs(dev.Items))
	}
	both, _ := a.ListSecrets(ctx, sdk.SecretQuery{Folders: []string{"Development/Infra", "Personal"}})
	if both.Total != 3 {
		t.Errorf("scope of two: %v", refs(both.Items))
	}
	one, _ := a.ListSecrets(ctx, sdk.SecretQuery{Folders: []string{"Development"}, Folder: "Development/Infra"})
	if one.Total != 1 || one.Items[0].Ref != "Development/Infra/Db root" {
		t.Errorf("scope and folder: %v", refs(one.Items))
	}
	none, _ := a.ListSecrets(ctx, sdk.SecretQuery{Folders: []string{"Personal"}, Folder: "Development"})
	if none.Total != 0 {
		t.Errorf("a folder outside the scope: %v", refs(none.Items))
	}
	q, _ := a.ListSecrets(ctx, sdk.SecretQuery{Query: "GITHUB"})
	if q.Total != 2 {
		t.Errorf("query: %v", refs(q.Items))
	}

	var got []string
	cursor := ""
	for pages := 0; ; pages++ {
		p, err := a.ListSecrets(ctx, sdk.SecretQuery{Limit: 4, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		if p.Total != 6 {
			t.Errorf("total %d on page %d", p.Total, pages)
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
	if len(got) != 6 || got[0] != "Development/Deploy key" {
		t.Errorf("paged refs %v", got)
	}
	if _, err := a.ListSecrets(ctx, sdk.SecretQuery{Cursor: "***"}); sdk.CodeOf(err) != sdk.CodeInvalid {
		t.Errorf("bad cursor: %v", err)
	}
}

func TestListHasNoValue(t *testing.T) {
	a, _ := newAdapter(t)
	p, err := a.ListSecrets(context.Background(), sdk.SecretQuery{})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(p)
	for _, v := range []string{githubPass, "tok-not-real-1", "note one"} {
		if strings.Contains(string(b), v) {
			t.Errorf("the list holds a value: %s", v)
		}
	}
}

func TestLockedStatusAndUnlock(t *testing.T) {
	a, vault := newAdapter(t)
	fakes.Lock(t, vault)
	ctx := context.Background()

	st, err := a.AuthStatus(ctx)
	if err != nil || st.State != sdk.StateAuthRequired || st.Reason != sdk.ReasonLocked {
		t.Fatalf("status %+v, %v", st, err)
	}
	if _, err := a.ListSecrets(ctx, sdk.SecretQuery{}); sdk.CodeOf(err) != sdk.CodeAuthRequired {
		t.Errorf("list of a locked vault: %v", err)
	}
	if _, err := a.ResolveSecrets(ctx, sdk.SecretsResolveParams{Refs: []string{"Loose item"}}); sdk.CodeOf(err) != sdk.CodeAuthRequired {
		t.Errorf("resolve in a locked vault: %v", err)
	}
	// A locked rbw opens a prompt on any call, so no call may reach it.
	for _, line := range strings.Split(fakes.Calls(t, vault), "\n") {
		if strings.HasPrefix(line, "ARGV") && !strings.HasPrefix(line, "ARGV unlocked") {
			t.Errorf("a call reached rbw while it was locked: %s", line)
		}
	}

	c := sdktest.Start(a)
	defer c.Close() //nolint:errcheck // the test ends
	if _, err := c.Initialize(sdk.InitializeParams{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(sdk.MethodAuthBegin, sdk.AuthBeginParams{Method: MethodExisting}, nil); err != nil {
		t.Fatal(err)
	}
	d, err := c.WaitNote(sdk.MethodAuthDone)
	if err != nil {
		t.Fatal(err)
	}
	var done sdk.AuthDoneParams
	if err := json.Unmarshal(d.Params, &done); err != nil || !done.OK {
		t.Fatalf("auth/done %s, %v", d.Params, err)
	}
	if st, _ := a.AuthStatus(ctx); st.State != sdk.StateConnected {
		t.Errorf("status after the unlock: %+v", st)
	}
	if _, err := a.ListSecrets(ctx, sdk.SecretQuery{}); err != nil {
		t.Errorf("list after the unlock: %v", err)
	}
}

func TestUnlockFails(t *testing.T) {
	vault := fakes.Install(t)
	t.Setenv("FAKE_RBW_UNLOCK_FAIL", "1")
	a := New(rbw.New("", false), "test")
	fakes.Lock(t, vault)
	c := sdktest.Start(a)
	defer c.Close() //nolint:errcheck // the test ends
	if _, err := c.Initialize(sdk.InitializeParams{}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.LogIn(MethodExisting); err == nil {
		t.Fatal("login worked with a failed unlock")
	}
}

// statusLog keeps the statuses that Run sends.
type statusLog struct {
	mu sync.Mutex
	st []sdk.Status
}

func (s *statusLog) Event(sdk.Event) error { return nil }
func (s *statusLog) Status(x sdk.Status) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st = append(s.st, x)
	return nil
}
func (s *statusLog) SubscriptionsChanged() error { return nil }
func (s *statusLog) last() (sdk.Status, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.st) == 0 {
		return sdk.Status{}, 0
	}
	return s.st[len(s.st)-1], len(s.st)
}

func TestRunSendsLockChanges(t *testing.T) {
	a, vault := newAdapter(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := a.AuthStatus(ctx); err != nil { // the first status
		t.Fatal(err)
	}
	log := &statusLog{}
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx, log) }()
	time.Sleep(100 * time.Millisecond)
	if _, n := log.last(); n != 0 {
		t.Fatalf("Run sent %d statuses with no change", n)
	}
	fakes.Lock(t, vault)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if st, _ := log.last(); st.Reason == sdk.ReasonLocked {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st, _ := log.last(); st.State != sdk.StateAuthRequired || st.Reason != sdk.ReasonLocked {
		t.Fatalf("last status %+v", st)
	}
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Run: %v", err)
	}
}

func TestSetValueNotInArgv(t *testing.T) {
	a, vault := newAdapter(t)
	ctx := context.Background()
	it, err := a.SetSecret(ctx, sdk.SecretsSetParams{Folder: "Development", Name: "New thing", Value: newValue})
	if err != nil || it.Ref != "Development/New thing" {
		t.Fatalf("set: %+v, %v", it, err)
	}
	res, _ := a.ResolveSecrets(ctx, sdk.SecretsResolveParams{Refs: []string{"Development/New thing"}})
	if res.Values["Development/New thing"] != newValue {
		t.Fatalf("stored %q", res.Values["Development/New thing"])
	}
	if _, err := a.UpdateSecret(ctx, sdk.SecretsUpdateParams{Ref: "Development/New thing", Value: newValue + "-2"}); err != nil {
		t.Fatal(err)
	}
	res, _ = a.ResolveSecrets(ctx, sdk.SecretsResolveParams{Refs: []string{"Development/New thing"}})
	if res.Values["Development/New thing"] != newValue+"-2" {
		t.Fatalf("updated %q", res.Values["Development/New thing"])
	}
	if _, err := a.UpdateSecret(ctx, sdk.SecretsUpdateParams{Ref: "Development/Github Fritz#notes", Value: "fresh notes"}); err != nil {
		t.Fatal(err)
	}
	if pw := fakes.Password(t, vault, "0a1"); pw != githubPass {
		t.Errorf("a notes update changed the password: %q", pw)
	}
	res, _ = a.ResolveSecrets(ctx, sdk.SecretsResolveParams{Refs: []string{"Development/Github Fritz#notes"}})
	if res.Values["Development/Github Fritz#notes"] != "fresh notes" {
		t.Errorf("notes %q", res.Values["Development/Github Fritz#notes"])
	}
	if log := fakes.Calls(t, vault); strings.Contains(log, newValue) || strings.Contains(log, "fresh notes") {
		t.Error("the value is in argv or in the env of an rbw call")
	}
}

func TestSetRefusals(t *testing.T) {
	a, _ := newAdapter(t)
	ctx := context.Background()
	cases := map[string]sdk.SecretsSetParams{
		"exists":     {Folder: "Development", Name: "Github Fritz", Value: "x"},
		"empty":      {Name: "Empty", Value: ""},
		"slash":      {Name: "a/b", Value: "x"},
		"two lines":  {Name: "Lines", Value: "a\nb"},
		"username":   {Name: "User", Field: "username", Value: "x"},
		"notes only": {Name: "Notes", Field: "notes", Value: "x"},
	}
	for name, p := range cases {
		if _, err := a.SetSecret(ctx, p); sdk.CodeOf(err) != sdk.CodeInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := a.UpdateSecret(ctx, sdk.SecretsUpdateParams{Ref: "Nothing", Value: "x"}); sdk.CodeOf(err) != sdk.CodeNotFound {
		t.Errorf("update of a missing item: %v", err)
	}
	if _, err := a.UpdateSecret(ctx, sdk.SecretsUpdateParams{Ref: "Development/Github Fritz#token", Value: "x"}); sdk.CodeOf(err) != sdk.CodeInvalid {
		t.Errorf("update of a custom field: %v", err)
	}
}

func TestDeleteRemovesItem(t *testing.T) {
	a, _ := newAdapter(t)
	ctx := context.Background()
	if err := a.DeleteSecret(ctx, sdk.SecretsDeleteParams{Ref: "Personal/Wifi"}); err != nil {
		t.Fatal(err)
	}
	p, _ := a.ListSecrets(ctx, sdk.SecretQuery{})
	if p.Total != 5 {
		t.Errorf("total %d after the delete", p.Total)
	}
	if err := a.DeleteSecret(ctx, sdk.SecretsDeleteParams{Ref: "Personal/Wifi"}); sdk.CodeOf(err) != sdk.CodeNotFound {
		t.Errorf("second delete: %v", err)
	}
	// Two items with one name in one folder never match one ref.
	if err := a.DeleteSecret(ctx, sdk.SecretsDeleteParams{Ref: "Github Fritz"}); sdk.CodeOf(err) != sdk.CodeNotFound {
		t.Errorf("delete of a name with no folder: %v", err)
	}
}

func TestEditorLinkRemovedInStateFolder(t *testing.T) {
	fakes.Install(t)
	state := t.TempDir()
	t.Setenv(sdk.EnvStateDir, state)
	a := New(rbw.New("", true), "test")
	if _, err := a.SetSecret(context.Background(), sdk.SecretsSetParams{Folder: "Personal", Name: "State test", Value: newValue}); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(state); len(left) != 0 {
		t.Errorf("the state folder holds %d entries", len(left))
	}
}
