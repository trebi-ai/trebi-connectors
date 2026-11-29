package sdk_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/trebi-ai/trebi-connectors/sdk"
	"github.com/trebi-ai/trebi-connectors/sdk/sdktest"
)

const (
	vaultRef  = "Development/Github Fritz#password"
	vaultItem = "Development/Deploy key"
)

// vault serves the five secret methods from memory. Locked turns each
// method into the Locked error.
type vault struct {
	bare
	mu      sync.Mutex
	locked  bool
	lastQ   sdk.SecretQuery
	emitter sdk.Emitter
	ready   chan struct{}
	deleted []string
}

func newVault() *vault { return &vault{ready: make(chan struct{})} }

func (v *vault) Run(ctx context.Context, e sdk.Emitter) error {
	v.mu.Lock()
	v.emitter = e
	v.mu.Unlock()
	close(v.ready)
	<-ctx.Done()
	return nil
}

func (v *vault) check() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.locked {
		return sdk.Locked("the vault is locked")
	}
	return nil
}

func (v *vault) ResolveSecrets(_ context.Context, p sdk.SecretsResolveParams) (sdk.SecretsResolveResult, error) {
	if err := v.check(); err != nil {
		return sdk.SecretsResolveResult{}, err
	}
	var r sdk.SecretsResolveResult
	for _, ref := range p.Refs {
		if ref != vaultRef {
			r.Missing = append(r.Missing, ref)
			continue
		}
		if r.Values == nil {
			r.Values = map[string]string{}
		}
		r.Values[ref] = "hunter2-not-real"
	}
	return r, nil
}

func (v *vault) ListSecrets(_ context.Context, q sdk.SecretQuery) (sdk.SecretPage, error) {
	if err := v.check(); err != nil {
		return sdk.SecretPage{}, err
	}
	v.mu.Lock()
	v.lastQ = q
	v.mu.Unlock()
	return sdk.SecretPage{Items: []sdk.SecretItem{{Ref: "Development/Github Fritz", Name: "Github Fritz", Folder: "Development", Fields: []string{"password", "username"}}}, Total: 1}, nil
}

func (v *vault) SetSecret(_ context.Context, p sdk.SecretsSetParams) (sdk.SecretItem, error) {
	if err := v.check(); err != nil {
		return sdk.SecretItem{}, err
	}
	return sdk.SecretItem{Ref: p.Folder + "/" + p.Name, Name: p.Name, Folder: p.Folder, Fields: []string{p.Field}}, nil
}

func (v *vault) UpdateSecret(_ context.Context, p sdk.SecretsUpdateParams) (sdk.SecretItem, error) {
	if err := v.check(); err != nil {
		return sdk.SecretItem{}, err
	}
	return sdk.SecretItem{Ref: vaultItem, Name: "Deploy key", Folder: "Development", Fields: []string{"password"}}, nil
}

func (v *vault) DeleteSecret(_ context.Context, p sdk.SecretsDeleteParams) error {
	if err := v.check(); err != nil {
		return err
	}
	v.mu.Lock()
	v.deleted = append(v.deleted, p.Ref)
	v.mu.Unlock()
	return nil
}

func (v *vault) setLocked(locked bool) {
	v.mu.Lock()
	v.locked = locked
	v.mu.Unlock()
}

func startVault(t *testing.T, v *vault) *sdktest.Conn {
	t.Helper()
	c := sdktest.Start(v)
	t.Cleanup(func() { c.Close() }) //nolint:errcheck // the test is over
	if _, err := c.Initialize(sdk.InitializeParams{}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-v.ready:
	case <-t.Context().Done():
	}
	return c
}

func TestServeSecretsDispatch(t *testing.T) {
	t.Parallel()
	t.Run("transcript", func(t *testing.T) {
		t.Parallel()
		lines, err := sdktest.LoadTranscript("contract/flow.secrets.jsonl")
		if err != nil {
			t.Fatal(err)
		}
		// The adapter side of the lock steps needs a login flow: keep
		// the lines before the lock and the shutdown pair.
		play := append(slices.Clone(lines[:8]), lines[len(lines)-2:]...)
		a := &flowAdapter{
			result: sdk.InitializeResult{
				Adapter:  sdk.AdapterInfo{Name: "vault-cli", Version: "0.1.0"},
				Events:   []sdk.EventDecl{},
				Features: []string{sdk.FeatureSecretsResolve, sdk.FeatureSecretsList},
			},
			loggedIn: true,
		}
		c := sdktest.Start(secretsFlow{flowAdapter: a, vault: newVault()})
		if err := c.Play(play); err != nil {
			c.Close() //nolint:errcheck // the play error is the one to report
			t.Fatal(err)
		}
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("methods", func(t *testing.T) {
		t.Parallel()
		v := newVault()
		c := startVault(t, v)
		var res sdk.SecretsResolveResult
		if err := c.Call(sdk.MethodSecretsResolve, sdk.SecretsResolveParams{Refs: []string{vaultRef, "Development/Missing"}}, &res); err != nil {
			t.Fatal(err)
		}
		if res.Values[vaultRef] != "hunter2-not-real" || !slices.Equal(res.Missing, []string{"Development/Missing"}) {
			t.Fatalf("resolve %+v", res)
		}
		var none sdk.SecretsResolveResult
		if err := c.Call(sdk.MethodSecretsResolve, sdk.SecretsResolveParams{Refs: []string{"x"}}, &none); err != nil || none.Values == nil {
			t.Fatalf("resolve with no value: %+v, %v", none, err)
		}
		var page sdk.SecretPage
		if err := c.Call(sdk.MethodSecretsList, sdk.SecretQuery{Query: "git", Folder: "Development", Folders: []string{"Development"}, Cursor: "c1"}, &page); err != nil {
			t.Fatal(err)
		}
		if page.Total != 1 || len(page.Items) != 1 || page.Items[0].Name != "Github Fritz" {
			t.Fatalf("list %+v", page)
		}
		want := sdk.SecretQuery{Query: "git", Folder: "Development", Folders: []string{"Development"}, Cursor: "c1", Limit: 25}
		if got := v.lastQ; got.Query != want.Query || got.Folder != want.Folder || got.Cursor != want.Cursor || !slices.Equal(got.Folders, want.Folders) {
			t.Fatalf("query %+v, want %+v", got, want)
		}
		var item sdk.SecretItem
		if err := c.Call(sdk.MethodSecretsSet, sdk.SecretsSetParams{Folder: "Development", Name: "Deploy key", Field: "password", Value: "new-value-not-real"}, &item); err != nil {
			t.Fatal(err)
		}
		if item.Ref != vaultItem || !slices.Equal(item.Fields, []string{"password"}) {
			t.Fatalf("set %+v", item)
		}
		item = sdk.SecretItem{}
		if err := c.Call(sdk.MethodSecretsUpdate, sdk.SecretsUpdateParams{Ref: vaultItem + "#password", Value: "changed-value-not-real"}, &item); err != nil {
			t.Fatal(err)
		}
		if item.Ref != vaultItem {
			t.Fatalf("update %+v", item)
		}
		var raw json.RawMessage
		if err := c.Call(sdk.MethodSecretsDelete, sdk.SecretsDeleteParams{Ref: vaultItem}, &raw); err != nil || string(raw) != "{}" {
			t.Fatalf("delete %s: %v", raw, err)
		}
		if !slices.Equal(v.deleted, []string{vaultItem}) {
			t.Fatalf("deleted %v", v.deleted)
		}
	})
	t.Run("invalid params", func(t *testing.T) {
		t.Parallel()
		c := startVault(t, newVault())
		if err := c.Call(sdk.MethodSecretsResolve, map[string]any{"refs": "not a list"}, nil); sdk.CodeOf(err) != sdk.CodeInvalid {
			t.Fatalf("bad params: %v", err)
		}
	})
}

// secretsFlow adds the status reporter that the transcript needs: the
// flow adapter answers auth/status, the vault serves the secret methods.
type secretsFlow struct {
	*flowAdapter
	*vault
}

func (s secretsFlow) Initialize(ctx context.Context, in sdk.InitializeParams) (sdk.InitializeResult, error) {
	return s.flowAdapter.Initialize(ctx, in)
}

func (s secretsFlow) Run(ctx context.Context, e sdk.Emitter) error { return s.vault.Run(ctx, e) }

func TestListSecretsLimitDefaults(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		param map[string]any
		want  int
	}{
		{"absent", map[string]any{}, 25},
		{"zero", map[string]any{"limit": 0}, 25},
		{"negative", map[string]any{"limit": -3}, 25},
		{"inside", map[string]any{"limit": 7}, 7},
		{"maximum", map[string]any{"limit": 100}, 100},
		{"over", map[string]any{"limit": 101}, 100},
		{"far over", map[string]any{"limit": 5000}, 100},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			v := newVault()
			conn := startVault(t, v)
			if err := conn.Call(sdk.MethodSecretsList, c.param, nil); err != nil {
				t.Fatal(err)
			}
			if v.lastQ.Limit != c.want {
				t.Fatalf("limit %d, want %d", v.lastQ.Limit, c.want)
			}
		})
	}
}

func TestLockedStatus(t *testing.T) {
	t.Parallel()
	v := newVault()
	c := startVault(t, v)
	if _, err := c.WaitNote(sdk.MethodStatus); err != nil {
		t.Fatal(err)
	}
	v.setLocked(true)
	if err := v.emitter.Status(sdk.Status{State: sdk.StateAuthRequired, Reason: sdk.ReasonLocked, Message: "The vault is locked."}); err != nil {
		t.Fatal(err)
	}
	st, err := c.WaitNote(sdk.MethodStatus)
	if err != nil {
		t.Fatal(err)
	}
	fixture := readFixture(t, "contract/status.auth_required.locked.json")
	var want struct {
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(fixture, &want); err != nil {
		t.Fatal(err)
	}
	if !sdktest.Match(want.Params, st.Params) {
		t.Fatalf("status %s, want %s", st.Params, want.Params)
	}
	methods := map[string]any{
		sdk.MethodSecretsResolve: sdk.SecretsResolveParams{Refs: []string{vaultRef}},
		sdk.MethodSecretsList:    sdk.SecretQuery{},
		sdk.MethodSecretsSet:     sdk.SecretsSetParams{Name: "n", Value: "v"},
		sdk.MethodSecretsUpdate:  sdk.SecretsUpdateParams{Ref: vaultItem, Value: "v"},
		sdk.MethodSecretsDelete:  sdk.SecretsDeleteParams{Ref: vaultItem},
	}
	for method, params := range methods {
		err := c.Call(method, params, nil)
		if sdk.CodeOf(err) != sdk.CodeAuthRequired || !errors.Is(err, sdk.AuthRequired("")) {
			t.Fatalf("%s while locked: %v", method, err)
		}
	}
	// The wire error is the one of the contract fixture.
	var e struct {
		Error json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(readFixture(t, "contract/error.auth_required.locked.json"), &e); err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(sdk.Locked("the vault is locked"))
	if err != nil {
		t.Fatal(err)
	}
	if !sdktest.Match(e.Error, got) {
		t.Fatalf("wire %s, want %s", got, e.Error)
	}
	v.setLocked(false)
	if err := c.Call(sdk.MethodSecretsResolve, sdk.SecretsResolveParams{Refs: []string{vaultRef}}, nil); err != nil {
		t.Fatalf("after unlock: %v", err)
	}
}

func TestUnsupportedSecretsMethod(t *testing.T) {
	t.Parallel()
	methods := map[string]string{
		sdk.MethodSecretsResolve: sdk.FeatureSecretsResolve,
		sdk.MethodSecretsList:    sdk.FeatureSecretsList,
		sdk.MethodSecretsSet:     sdk.FeatureSecretsSet,
		sdk.MethodSecretsUpdate:  sdk.FeatureSecretsUpdate,
		sdk.MethodSecretsDelete:  sdk.FeatureSecretsDelete,
	}
	t.Run("bare", func(t *testing.T) {
		t.Parallel()
		c := sdktest.Start(bare{})
		t.Cleanup(func() { c.Close() }) //nolint:errcheck // the test is over
		res, err := c.Initialize(sdk.InitializeParams{})
		if err != nil || len(res.Features) != 0 {
			t.Fatalf("features %v: %v", res.Features, err)
		}
		for method, feature := range methods {
			err := c.Call(method, map[string]any{}, nil)
			var e *sdk.Error
			if !errors.As(err, &e) || e.Code != sdk.CodeUnsupported || e.Message != feature+" is not a feature of this adapter" {
				t.Fatalf("%s: %v", method, err)
			}
		}
	})
	t.Run("one interface", func(t *testing.T) {
		t.Parallel()
		c := sdktest.Start(resolveOnly{})
		t.Cleanup(func() { c.Close() }) //nolint:errcheck // the test is over
		res, err := c.Initialize(sdk.InitializeParams{})
		if err != nil || !slices.Equal(res.Features, []string{sdk.FeatureSecretsResolve}) {
			t.Fatalf("features %v: %v", res.Features, err)
		}
		if err := c.Call(sdk.MethodSecretsResolve, sdk.SecretsResolveParams{}, nil); err != nil {
			t.Fatal(err)
		}
		for _, m := range []string{sdk.MethodSecretsList, sdk.MethodSecretsSet, sdk.MethodSecretsUpdate, sdk.MethodSecretsDelete} {
			if err := c.Call(m, map[string]any{}, nil); sdk.CodeOf(err) != sdk.CodeUnsupported {
				t.Fatalf("%s: %v", m, err)
			}
		}
	})
	t.Run("unknown secrets method", func(t *testing.T) {
		t.Parallel()
		c := startVault(t, newVault())
		if err := c.Call("secrets/export", nil, nil); sdk.CodeOf(err) != sdk.CodeUnsupported {
			t.Fatalf("unknown method: %v", err)
		}
	})
}

type resolveOnly struct{ bare }

func (resolveOnly) ResolveSecrets(context.Context, sdk.SecretsResolveParams) (sdk.SecretsResolveResult, error) {
	return sdk.SecretsResolveResult{}, nil
}

func readFixture(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
