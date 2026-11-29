// Package serve is the trebi-connector/1 adapter of bitwarden-cli. It is a
// secret source: it resolves, lists, sets, updates, and deletes the items of
// the Bitwarden vault that rbw has open on this machine. The standalone
// commands use the same methods.
package serve

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/trebi-ai/trebi-connectors/connectors/bitwarden-cli/internal/rbw"
	"github.com/trebi-ai/trebi-connectors/sdk"
)

// Name is the adapter name in initialize.
const Name = "bitwarden-cli"

// DefaultEvery is the time between two checks of the lock.
const DefaultEvery = 30 * time.Second

// MethodExisting is the id of the one login method.
const MethodExisting = "existing"

var (
	_ sdk.Authenticator  = (*Adapter)(nil)
	_ sdk.Runner         = (*Adapter)(nil)
	_ sdk.SecretResolver = (*Adapter)(nil)
	_ sdk.SecretLister   = (*Adapter)(nil)
	_ sdk.SecretSetter   = (*Adapter)(nil)
	_ sdk.SecretUpdater  = (*Adapter)(nil)
	_ sdk.SecretDeleter  = (*Adapter)(nil)
)

var (
	errStillLocked  = sdk.Permanent("The vault is still locked.")
	errNoLoginInput = sdk.Invalid("This login has no input.")
	errNoLogout     = sdk.Unsupported("Trebi uses the login of this machine. Lock the vault with rbw lock.")
)

// Adapter serves one vault.
type Adapter struct {
	rbw     *rbw.Client
	version string
	every   time.Duration

	mu   sync.Mutex
	last *sdk.Status
	em   sdk.Emitter
}

// Option changes the adapter.
type Option func(*Adapter)

// WithEvery sets the time between two checks of the lock (tests).
func WithEvery(d time.Duration) Option { return func(a *Adapter) { a.every = d } }

// New builds the adapter.
func New(c *rbw.Client, version string, opts ...Option) *Adapter {
	a := &Adapter{rbw: c, version: version, every: DefaultEvery}
	for _, o := range opts {
		o(a)
	}
	return a
}

// Initialize names the adapter. The SDK lists the features from the methods.
func (a *Adapter) Initialize(context.Context, sdk.InitializeParams) (sdk.InitializeResult, error) {
	return sdk.InitializeResult{Adapter: sdk.AdapterInfo{Name: Name, Version: a.version}}, nil
}

func lockedStatus() sdk.Status {
	return sdk.Status{State: sdk.StateAuthRequired, Reason: sdk.ReasonLocked, Message: "The Bitwarden vault is locked."}
}

// check asks rbw for the state of the vault.
func (a *Adapter) check(ctx context.Context) sdk.Status {
	ok, err := a.rbw.Unlocked(ctx)
	switch {
	case errors.Is(err, rbw.ErrMissing):
		return sdk.Status{State: sdk.StateError, Message: "rbw is not installed on this machine. Install rbw and log it in."}
	case err != nil:
		return sdk.Status{State: sdk.StateError, Message: "Trebi cannot ask rbw: " + err.Error()}
	case ok:
		return sdk.Status{State: sdk.StateConnected}
	}
	return lockedStatus()
}

// report keeps the status and sends it when it changed. The first status
// is the one that the SDK sends after initialized, so it is not sent here.
func (a *Adapter) report(ctx context.Context, st sdk.Status) error {
	a.mu.Lock()
	prev := a.last
	a.last = &st
	e := a.em
	a.mu.Unlock()
	if prev == nil || (prev.State == st.State && prev.Reason == st.Reason && prev.Message == st.Message) {
		return nil
	}
	if ce := sdk.EmitterFrom(ctx); ce != nil {
		e = ce
	}
	if e == nil {
		return nil
	}
	return e.Status(st)
}

// AuthStatus reports the state of the vault.
func (a *Adapter) AuthStatus(ctx context.Context) (sdk.AuthState, error) {
	st := a.check(ctx)
	_ = a.report(ctx, st)
	if st.State == sdk.StateError {
		return sdk.AuthState{}, errors.New(st.Message)
	}
	return sdk.AuthState{State: st.State, Reason: st.Reason}, nil
}

// Run checks the lock at each interval and sends a status when it changes.
func (a *Adapter) Run(ctx context.Context, e sdk.Emitter) error {
	a.mu.Lock()
	a.em = e
	a.mu.Unlock()
	t := time.NewTicker(a.every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			if err := a.report(ctx, a.check(ctx)); err != nil {
				return err
			}
		}
	}
}

// LoginMethods gives the one method: the login of this machine.
func (a *Adapter) LoginMethods(context.Context) ([]sdk.LoginMethod, error) {
	m := sdk.LoginMethod{
		ID: MethodExisting, Type: sdk.LoginExisting, Label: "Uses the login of this machine",
		Help:      "Trebi asks rbw, the Bitwarden program of this machine, to unlock the vault. Log rbw in first.",
		Available: a.rbw.Installed(),
	}
	if !m.Available {
		m.Reason = "rbw is not installed on this machine."
	}
	return []sdk.LoginMethod{m}, nil
}

// BeginAuth unlocks the vault. The prompt of rbw opens on this machine.
func (a *Adapter) BeginAuth(ctx context.Context, _ string, steps sdk.StepSink) error {
	if err := steps.Step(sdk.Step{Kind: sdk.StepWait, Message: "Enter the master password in the window that opens on this machine."}); err != nil {
		return err
	}
	ok, err := a.rbw.Unlocked(ctx)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	if err := a.rbw.Unlock(ctx); err != nil {
		return err
	}
	if ok, err = a.rbw.Unlocked(ctx); err != nil || !ok {
		return errors.Join(err, errStillLocked)
	}
	return nil
}

// SubmitAuth refuses: the login has no input step.
func (a *Adapter) SubmitAuth(context.Context, string, map[string]sdk.Value) error {
	return errNoLoginInput
}

// Logout refuses: the vault belongs to this machine.
func (a *Adapter) Logout(context.Context) error { return errNoLogout }

// ready returns Locked when the vault is closed. A closed vault makes rbw
// ask for the master password, so no call may reach rbw before this check.
func (a *Adapter) ready(ctx context.Context) error {
	st := a.check(ctx)
	if err := a.report(ctx, st); err != nil {
		return err
	}
	switch st.State {
	case sdk.StateConnected:
		return nil
	case sdk.StateAuthRequired:
		return sdk.Locked(st.Message)
	}
	return sdk.Permanent(st.Message)
}

// fail turns an rbw error into a protocol error.
func (a *Adapter) fail(ctx context.Context, err error) error {
	var se *sdk.Error
	switch {
	case errors.As(err, &se):
		return err
	case ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded):
		return sdk.Transient(err.Error())
	case errors.Is(err, rbw.ErrMissing):
		return sdk.Permanent(err.Error())
	}
	if rerr := a.ready(ctx); rerr != nil {
		return rerr
	}
	return sdk.Permanent(err.Error())
}

func (a *Adapter) entries(ctx context.Context) ([]rbw.Entry, error) {
	if err := a.ready(ctx); err != nil {
		return nil, err
	}
	es, err := a.rbw.List(ctx)
	if err != nil {
		return nil, a.fail(ctx, err)
	}
	return es, nil
}

// ResolveSecrets reads the value of each ref. A ref with no item or no field
// goes into Missing.
func (a *Adapter) ResolveSecrets(ctx context.Context, p sdk.SecretsResolveParams) (sdk.SecretsResolveResult, error) {
	res := sdk.SecretsResolveResult{Values: map[string]string{}}
	if len(p.Refs) == 0 {
		return res, nil
	}
	es, err := a.entries(ctx)
	if err != nil {
		return res, err
	}
	ix := rbw.NewIndex(es)
	done := map[string]bool{}
	for _, ref := range p.Refs {
		if done[ref] {
			continue
		}
		done[ref] = true
		e, field, found := ix.Lookup(ref)
		if found == rbw.Ambiguous {
			slog.Warn("two items have the same ref", "ref", ref)
		}
		if found != rbw.Unique {
			res.Missing = append(res.Missing, ref)
			continue
		}
		v, err := a.rbw.Get(ctx, e.ID, field)
		if errors.Is(err, rbw.ErrNotFound) {
			res.Missing = append(res.Missing, ref)
			continue
		}
		if err != nil {
			return sdk.SecretsResolveResult{Values: map[string]string{}}, a.fail(ctx, err)
		}
		res.Values[ref] = v
	}
	return res, nil
}

// inFolder reports whether folder is prefix or lies below it.
func inFolder(prefix, folder string) bool {
	prefix = strings.TrimSuffix(prefix, "/")
	return prefix == "" || folder == prefix || strings.HasPrefix(folder, prefix+"/")
}

func inScope(folders []string, folder string) bool {
	return len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return inFolder(f, folder) })
}

func item(e rbw.Entry) sdk.SecretItem {
	return sdk.SecretItem{Ref: e.Ref(), Name: e.Name, Folder: e.Folder}
}

// ListSecrets lists the items, sorted by ref. It filters by the scope, the
// folder, and the query, counts the matches, and then cuts the page.
func (a *Adapter) ListSecrets(ctx context.Context, q sdk.SecretQuery) (sdk.SecretPage, error) {
	es, err := a.entries(ctx)
	if err != nil {
		return sdk.SecretPage{}, err
	}
	if q.Limit <= 0 {
		q.Limit = 25
	}
	q.Limit = min(q.Limit, 100)
	query := strings.ToLower(q.Query)
	var items []sdk.SecretItem
	for _, e := range es {
		if inScope(q.Folders, e.Folder) && inFolder(q.Folder, e.Folder) && strings.Contains(strings.ToLower(e.Name), query) {
			items = append(items, item(e))
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Ref < items[j].Ref })
	items = slices.CompactFunc(items, func(x, y sdk.SecretItem) bool { return x.Ref == y.Ref })
	start := 0
	if q.Cursor != "" {
		raw, err := base64.StdEncoding.DecodeString(q.Cursor)
		if err != nil {
			return sdk.SecretPage{}, sdk.Invalid("The page token is not valid.")
		}
		start = sort.Search(len(items), func(i int) bool { return items[i].Ref > string(raw) })
	}
	end := min(start+q.Limit, len(items))
	page := sdk.SecretPage{Items: items[start:end], Total: len(items)}
	if end < len(items) {
		page.Next = base64.StdEncoding.EncodeToString([]byte(items[end-1].Ref))
	}
	return page, nil
}

// writable names the fields that rbw can change.
func writable(field string) (string, error) {
	switch field {
	case "", "password":
		return "password", nil
	case "notes":
		return "notes", nil
	}
	return "", sdk.Invalid("rbw changes only the password and the notes of an item.")
}

func checkValue(field, value string) error {
	switch {
	case value == "":
		return sdk.Invalid("The value is empty.")
	case field == "password" && strings.ContainsAny(value, "\r\n"):
		return sdk.Invalid("A password has one line.")
	}
	return nil
}

func (a *Adapter) sync(ctx context.Context) {
	if err := a.rbw.Sync(ctx); err != nil {
		slog.Warn("rbw sync failed", "err", err)
	}
}

// SetSecret makes a new item with a password.
func (a *Adapter) SetSecret(ctx context.Context, p sdk.SecretsSetParams) (sdk.SecretItem, error) {
	field, err := writable(p.Field)
	if err != nil {
		return sdk.SecretItem{}, err
	}
	folder, name := strings.TrimSpace(p.Folder), strings.TrimSpace(p.Name)
	switch {
	case name == "" || strings.ContainsAny(name, "/#") || strings.Contains(folder, "#"):
		return sdk.SecretItem{}, sdk.Invalid("The name of an item has no / and no #.")
	case field != "password":
		return sdk.SecretItem{}, sdk.Invalid("A new item starts with a password.")
	}
	if err := checkValue(field, p.Value); err != nil {
		return sdk.SecretItem{}, err
	}
	es, err := a.entries(ctx)
	if err != nil {
		return sdk.SecretItem{}, err
	}
	e := rbw.Entry{Name: name, Folder: folder}
	if _, _, found := rbw.NewIndex(es).Lookup(e.Ref()); found != rbw.Missing {
		return sdk.SecretItem{}, sdk.Invalid("The item " + e.Ref() + " exists. Update it.")
	}
	if err := a.rbw.Add(ctx, folder, name, p.Value); err != nil {
		return sdk.SecretItem{}, a.fail(ctx, err)
	}
	a.sync(ctx)
	it := item(e)
	it.Fields = []string{"password"}
	return it, nil
}

// find gives the one item of a ref.
func (a *Adapter) find(ctx context.Context, ref string) (rbw.Entry, string, error) {
	es, err := a.entries(ctx)
	if err != nil {
		return rbw.Entry{}, "", err
	}
	e, field, found := rbw.NewIndex(es).Lookup(ref)
	switch found {
	case rbw.Missing:
		return rbw.Entry{}, "", sdk.NotFound("No item has the ref " + ref + ".")
	case rbw.Ambiguous:
		return rbw.Entry{}, "", sdk.Invalid("Two items have the ref " + ref + ".")
	}
	return e, field, nil
}

// UpdateSecret changes the password or the notes of an item.
func (a *Adapter) UpdateSecret(ctx context.Context, p sdk.SecretsUpdateParams) (sdk.SecretItem, error) {
	e, field, err := a.find(ctx, p.Ref)
	if err != nil {
		return sdk.SecretItem{}, err
	}
	if field, err = writable(field); err != nil {
		return sdk.SecretItem{}, err
	}
	if err := checkValue(field, p.Value); err != nil {
		return sdk.SecretItem{}, err
	}
	if err := a.rbw.Edit(ctx, e.ID, field, p.Value); err != nil {
		return sdk.SecretItem{}, a.fail(ctx, err)
	}
	a.sync(ctx)
	it := item(e)
	it.Fields = []string{field}
	return it, nil
}

// DeleteSecret removes an item.
func (a *Adapter) DeleteSecret(ctx context.Context, p sdk.SecretsDeleteParams) error {
	e, _, err := a.find(ctx, p.Ref)
	if err != nil {
		return err
	}
	if err := a.rbw.Remove(ctx, e.ID); err != nil {
		return a.fail(ctx, err)
	}
	a.sync(ctx)
	return nil
}
