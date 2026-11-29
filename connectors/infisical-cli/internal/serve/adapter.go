// Package serve is the trebi-connector/1 adapter of infisical-cli. It is a
// secret source: it resolves, lists, sets, updates, and deletes the secrets
// of the Infisical projects that the login of this machine reaches. The
// standalone commands use the same methods.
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

	"github.com/trebi-ai/trebi-connectors/connectors/infisical-cli/internal/infisical"
	"github.com/trebi-ai/trebi-connectors/sdk"
)

// Name is the adapter name in initialize.
const Name = "infisical-cli"

// DefaultEvery is the time between two checks of the login.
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
	errNoLoginInput = sdk.Invalid("This login has no input.")
	errNoLogout     = sdk.Unsupported("Trebi uses the login of this machine. Log out with the infisical program.")
)

// Adapter serves the secrets of one login.
type Adapter struct {
	inf     *infisical.Client
	version string
	every   time.Duration

	mu   sync.Mutex
	last *sdk.Status
	em   sdk.Emitter
}

// Option changes the adapter.
type Option func(*Adapter)

// WithEvery sets the time between two checks of the login (tests).
func WithEvery(d time.Duration) Option { return func(a *Adapter) { a.every = d } }

// New builds the adapter.
func New(c *infisical.Client, version string, opts ...Option) *Adapter {
	a := &Adapter{inf: c, version: version, every: DefaultEvery}
	for _, o := range opts {
		o(a)
	}
	return a
}

// Initialize names the adapter. The SDK lists the features from the methods.
func (a *Adapter) Initialize(context.Context, sdk.InitializeParams) (sdk.InitializeResult, error) {
	return sdk.InitializeResult{Adapter: sdk.AdapterInfo{Name: Name, Version: a.version}}, nil
}

func loggedOutStatus() sdk.Status {
	return sdk.Status{State: sdk.StateAuthRequired, Reason: sdk.ReasonLoggedOut, Message: "Log in with the infisical program on this machine."}
}

// check asks infisical for the state of the login.
func (a *Adapter) check(ctx context.Context) sdk.Status {
	ok, err := a.inf.LoggedIn(ctx)
	switch {
	case errors.Is(err, infisical.ErrMissing):
		return sdk.Status{State: sdk.StateError, Message: "infisical is not installed on this machine. Install it and log in."}
	case err != nil:
		return sdk.Status{State: sdk.StateError, Message: "Trebi cannot ask infisical: " + err.Error()}
	case ok:
		return sdk.Status{State: sdk.StateConnected}
	}
	return loggedOutStatus()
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

// AuthStatus reports the state of the login.
func (a *Adapter) AuthStatus(ctx context.Context) (sdk.AuthState, error) {
	st := a.check(ctx)
	_ = a.report(ctx, st)
	if st.State == sdk.StateError {
		return sdk.AuthState{}, errors.New(st.Message)
	}
	return sdk.AuthState{State: st.State, Reason: st.Reason}, nil
}

// Run checks the login at each interval and sends a status when it changes.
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
		Help:      "Trebi uses the login of the infisical program of this machine. Log it in first.",
		Available: a.inf.Installed(),
	}
	if !m.Available {
		m.Reason = "infisical is not installed on this machine."
	}
	return []sdk.LoginMethod{m}, nil
}

// BeginAuth waits for the login of this machine. It never starts a login:
// the user logs in with the infisical program. It ends when the login
// exists, or when the user cancels.
func (a *Adapter) BeginAuth(ctx context.Context, _ string, steps sdk.StepSink) error {
	msg := "Trebi checks the login of the infisical program of this machine."
	for {
		if err := steps.Step(sdk.Step{Kind: sdk.StepWait, Message: msg}); err != nil {
			return err
		}
		st := a.check(ctx)
		switch st.State {
		case sdk.StateConnected:
			return nil
		case sdk.StateError:
			return sdk.Permanent(st.Message)
		}
		msg = "Log in with the infisical program on this machine. Trebi waits for it."
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// SubmitAuth refuses: the login has no input step.
func (a *Adapter) SubmitAuth(context.Context, string, map[string]sdk.Value) error {
	return errNoLoginInput
}

// Logout refuses: the login belongs to this machine.
func (a *Adapter) Logout(context.Context) error { return errNoLogout }

// fail turns an infisical error into a protocol error. An error that says
// that the login ended changes the status.
func (a *Adapter) fail(ctx context.Context, err error) error {
	var se *sdk.Error
	var ee *infisical.ExitError
	switch {
	case errors.As(err, &se):
		return err
	case ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded):
		return sdk.Transient(err.Error())
	case errors.As(err, &ee) && ee.NeedsLogin():
		st := loggedOutStatus()
		_ = a.report(ctx, st)
		return sdk.AuthRequired(st.Message)
	case errors.Is(err, infisical.ErrNoProject), errors.Is(err, infisical.ErrNoFolder):
		return sdk.NotFound(err.Error())
	}
	return sdk.Permanent(err.Error())
}

// resolveBatch is the refs of one folder.
type resolveBatch struct {
	folder infisical.Folder
	refs   map[string]string // ref -> secret name
}

// ResolveSecrets reads the value of each ref. It groups the refs by folder
// and makes one call for each folder. A ref with no secret goes into Missing.
func (a *Adapter) ResolveSecrets(ctx context.Context, p sdk.SecretsResolveParams) (sdk.SecretsResolveResult, error) {
	res := sdk.SecretsResolveResult{Values: map[string]string{}}
	var order []string
	batches := map[string]*resolveBatch{}
	for _, ref := range p.Refs {
		f, name, ok := infisical.ParseRef(ref)
		if !ok {
			res.Missing = append(res.Missing, ref)
			continue
		}
		key := f.String()
		b := batches[key]
		if b == nil {
			b = &resolveBatch{folder: f, refs: map[string]string{}}
			batches[key] = b
			order = append(order, key)
		}
		b.refs[ref] = name
	}
	for _, key := range order {
		b := batches[key]
		if err := a.resolveFolder(ctx, b, &res); err != nil {
			return sdk.SecretsResolveResult{Values: map[string]string{}}, err
		}
	}
	return res, nil
}

func (a *Adapter) resolveFolder(ctx context.Context, b *resolveBatch, res *sdk.SecretsResolveResult) error {
	missing := func() {
		for _, ref := range sortedKeys(b.refs) {
			res.Missing = append(res.Missing, ref)
		}
	}
	proj, err := a.inf.Lookup(ctx, b.folder.Project)
	if errors.Is(err, infisical.ErrNoProject) {
		missing()
		return nil
	}
	if err != nil {
		return a.fail(ctx, err)
	}
	secrets, err := a.inf.Export(ctx, b.folder, proj.ID)
	if errors.Is(err, infisical.ErrNoFolder) {
		missing()
		return nil
	}
	if err != nil {
		return a.fail(ctx, err)
	}
	values := make(map[string]string, len(secrets))
	for _, s := range secrets {
		values[s.Name] = s.Value
	}
	for _, ref := range sortedKeys(b.refs) {
		if v, ok := values[b.refs[ref]]; ok {
			res.Values[ref] = v
		} else {
			res.Missing = append(res.Missing, ref)
		}
	}
	return nil
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// target is one environment of one project to list.
type target struct {
	project infisical.Project
	env     string
}

// scopes parses the scope and the folder of a query. A query with neither
// has one scope that holds everything.
func scopes(q sdk.SecretQuery) (scope []infisical.Scope, folder infisical.Scope, err error) {
	for _, s := range q.Folders {
		sc, perr := infisical.ParseScope(s)
		if perr != nil {
			return nil, folder, sdk.Invalid(perr.Error())
		}
		scope = append(scope, sc)
	}
	if folder, err = infisical.ParseScope(q.Folder); err != nil {
		return nil, folder, sdk.Invalid(err.Error())
	}
	return scope, folder, nil
}

// targets lists the environments that can hold a folder of the query.
func targets(projects []infisical.Project, scope []infisical.Scope, folder infisical.Scope) []target {
	var out []target
	for _, p := range projects {
		envs := slices.Clone(p.Envs)
		for _, sc := range append(slices.Clone(scope), folder) {
			if sc.Env != "" && !slices.Contains(envs, sc.Env) && sc.Project != "" && p.Has(sc.Project) {
				envs = append(envs, sc.Env)
			}
		}
		for _, env := range envs {
			ok := (len(scope) == 0 || slices.ContainsFunc(scope, func(sc infisical.Scope) bool { return sc.MatchesEnv(p, env) })) && folder.MatchesEnv(p, env)
			if ok {
				out = append(out, target{p, env})
			}
		}
	}
	return out
}

// inScope reports whether the path of a target is in the scope and the folder.
func inScope(scope []infisical.Scope, folder infisical.Scope, p infisical.Project, env, path string) bool {
	fits := func(sc infisical.Scope) bool { return sc.MatchesEnv(p, env) && sc.ContainsPath(path) }
	return (len(scope) == 0 || slices.ContainsFunc(scope, fits)) && fits(folder)
}

// ListSecrets lists the secrets, sorted by ref. It filters by the scope, the
// folder, and the query, counts the matches, and then cuts the page. It
// never keeps a value.
func (a *Adapter) ListSecrets(ctx context.Context, q sdk.SecretQuery) (sdk.SecretPage, error) {
	scope, folder, err := scopes(q)
	if err != nil {
		return sdk.SecretPage{}, err
	}
	projects, err := a.inf.Projects(ctx)
	if err != nil {
		return sdk.SecretPage{}, a.fail(ctx, err)
	}
	if q.Limit <= 0 {
		q.Limit = 25
	}
	q.Limit = min(q.Limit, 100)
	query := strings.ToLower(q.Query)
	var items []sdk.SecretItem
	var lastErr error
	tried, failed := 0, 0
	for _, t := range targets(projects, scope, folder) {
		tried++
		secrets, err := a.inf.ListAll(ctx, infisical.Folder{Project: t.project.Display(), Env: t.env, Path: "/"}, t.project.ID)
		if err != nil {
			if serr := a.fail(ctx, err); sdk.CodeOf(serr) != sdk.CodePermanent && sdk.CodeOf(serr) != sdk.CodeNotFound {
				return sdk.SecretPage{}, serr
			}
			slog.Warn("infisical list failed for one environment", "project", t.project.Display(), "env", t.env, "err", err)
			failed++
			lastErr = err
			continue
		}
		for _, s := range secrets {
			path := s.Path
			if !strings.HasPrefix(path, "/") {
				path = "/" + path
			}
			if !inScope(scope, folder, t.project, t.env, path) || !strings.Contains(strings.ToLower(s.Name), query) {
				continue
			}
			f := infisical.Folder{Project: t.project.Display(), Env: t.env, Path: path}
			items = append(items, sdk.SecretItem{Ref: f.Ref(s.Name), Name: s.Name, Folder: f.String()})
		}
	}
	if tried > 0 && failed == tried {
		return sdk.SecretPage{}, a.fail(ctx, lastErr)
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

func checkName(name string) error {
	if name == "" || strings.ContainsAny(name, "/= \t\r\n") {
		return sdk.Invalid("The name of a secret has no /, no =, and no space.")
	}
	return nil
}

func checkValue(value string) error {
	if value == "" {
		return sdk.Invalid("The value is empty.")
	}
	return nil
}

// folderOf finds the project of a folder. The folder holds the name of the
// project as the user wrote it.
func (a *Adapter) folderOf(ctx context.Context, f infisical.Folder) (infisical.Project, error) {
	p, err := a.inf.Lookup(ctx, f.Project)
	if err != nil {
		return p, a.fail(ctx, err)
	}
	return p, nil
}

// exists reports whether the folder has a secret with this name.
func (a *Adapter) exists(ctx context.Context, f infisical.Folder, p infisical.Project, name string) (bool, error) {
	secrets, err := a.inf.Export(ctx, f, p.ID)
	if err != nil {
		return false, a.fail(ctx, err)
	}
	return slices.ContainsFunc(secrets, func(s infisical.Secret) bool { return s.Name == name }), nil
}

// SetSecret makes a new secret. Folder is project/env/path.
func (a *Adapter) SetSecret(ctx context.Context, p sdk.SecretsSetParams) (sdk.SecretItem, error) {
	name := strings.TrimSpace(p.Name)
	if p.Field != "" {
		return sdk.SecretItem{}, sdk.Invalid("A secret in Infisical has one value and no fields.")
	}
	if err := errors.Join(checkName(name), checkValue(p.Value)); err != nil {
		return sdk.SecretItem{}, sdk.Invalid(err.Error())
	}
	f, ok := infisical.ParseFolder(p.Folder)
	if !ok {
		return sdk.SecretItem{}, sdk.Invalid("Give the folder as project/env/path. Write _ for the root.")
	}
	proj, err := a.folderOf(ctx, f)
	if err != nil {
		return sdk.SecretItem{}, err
	}
	if has, err := a.exists(ctx, f, proj, name); err != nil {
		return sdk.SecretItem{}, err
	} else if has {
		return sdk.SecretItem{}, sdk.Invalid("The secret " + f.Ref(name) + " exists. Update it.")
	}
	if err := a.inf.Set(ctx, f, proj.ID, name, p.Value); err != nil {
		return sdk.SecretItem{}, a.fail(ctx, err)
	}
	return sdk.SecretItem{Ref: f.Ref(name), Name: name, Folder: f.String()}, nil
}

// find gives the folder, the project, and the name of an existing secret.
func (a *Adapter) find(ctx context.Context, ref string) (infisical.Folder, infisical.Project, string, error) {
	f, name, ok := infisical.ParseRef(ref)
	if !ok {
		return f, infisical.Project{}, "", sdk.NotFound("No secret has the ref " + ref + ".")
	}
	proj, err := a.folderOf(ctx, f)
	if err != nil {
		return f, proj, "", err
	}
	has, err := a.exists(ctx, f, proj, name)
	if err != nil {
		return f, proj, "", err
	}
	if !has {
		return f, proj, "", sdk.NotFound("No secret has the ref " + ref + ".")
	}
	return f, proj, name, nil
}

// UpdateSecret changes the value of a secret.
func (a *Adapter) UpdateSecret(ctx context.Context, p sdk.SecretsUpdateParams) (sdk.SecretItem, error) {
	if err := checkValue(p.Value); err != nil {
		return sdk.SecretItem{}, err
	}
	f, proj, name, err := a.find(ctx, p.Ref)
	if err != nil {
		return sdk.SecretItem{}, err
	}
	if err := a.inf.Set(ctx, f, proj.ID, name, p.Value); err != nil {
		return sdk.SecretItem{}, a.fail(ctx, err)
	}
	return sdk.SecretItem{Ref: p.Ref, Name: name, Folder: f.String()}, nil
}

// DeleteSecret removes a secret.
func (a *Adapter) DeleteSecret(ctx context.Context, p sdk.SecretsDeleteParams) error {
	f, proj, name, err := a.find(ctx, p.Ref)
	if err != nil {
		return err
	}
	if err := a.inf.Delete(ctx, f, proj.ID, name); err != nil {
		return a.fail(ctx, err)
	}
	return nil
}
