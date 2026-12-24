package sdk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestContractFixtures decodes each fixture strictly into its Go type and
// checks that the Go type writes the same JSON back.
func TestContractFixtures(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("contract/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	types := fixtureTypes()
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".json")
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var m struct {
				JSONRPC string          `json:"jsonrpc"`
				Params  json.RawMessage `json:"params"`
				Result  json.RawMessage `json:"result"`
				Error   json.RawMessage `json:"error"`
			}
			if err := json.Unmarshal(data, &m); err != nil || m.JSONRPC != "2.0" {
				t.Fatalf("envelope: %v", err)
			}
			if code, ok := strings.CutPrefix(name, "error."); ok {
				code, _, _ = strings.Cut(code, ".") // error.<code>.<variant>
				var e Error
				if err := json.Unmarshal(m.Error, &e); err != nil {
					t.Fatal(err)
				}
				if e.Code != code {
					t.Fatalf("code %q, want %q", e.Code, code)
				}
				back, _ := json.Marshal(&e)
				if !sameJSON(t, m.Error, back) {
					t.Fatalf("round trip\n got %s\nwant %s", back, m.Error)
				}
				return
			}
			newT, ok := types[name]
			if !ok {
				t.Fatalf("fixture %s has no Go type in fixtureTypes", name)
			}
			body := m.Params
			if len(m.Result) > 0 {
				body = m.Result
			}
			v := newT()
			dec := json.NewDecoder(bytes.NewReader(body))
			dec.DisallowUnknownFields()
			if err := dec.Decode(v); err != nil {
				t.Fatalf("strict decode: %v", err)
			}
			back, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			if !sameJSON(t, body, back) {
				t.Fatalf("round trip\n got %s\nwant %s", back, body)
			}
		})
	}
}

// TestVendoredContract fails when a vendored fixture differs from the
// source of truth in a sibling trebi checkout.
func TestVendoredContract(t *testing.T) {
	t.Parallel()
	src := filepath.Join("..", "..", "trebi", "internal", "connectors", "protocol", "testdata", "contract")
	want, err := os.ReadDir(src)
	if err != nil {
		t.Skipf("no sibling trebi checkout: %v", err)
	}
	got, err := os.ReadDir("contract")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("contract/ has %d files, trebi has %d: copy the folder again", len(got), len(want))
	}
	for _, e := range want {
		a, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join("contract", e.Name()))
		if err != nil {
			t.Fatalf("%s is missing: copy it from trebi", e.Name())
		}
		if !bytes.Equal(a, b) {
			t.Fatalf("%s differs from trebi: copy it again", e.Name())
		}
	}
}

// TestRoomMembersRoundTrip proves that the room members of the contract
// decode and that the SDK writes the same bytes back.
func TestRoomMembersRoundTrip(t *testing.T) {
	t.Parallel()
	want := []string{"5511988888888@s.whatsapp.net", "5511999999999@s.whatsapp.net"}
	var get struct {
		Result json.RawMessage `json:"result"`
	}
	raw, err := os.ReadFile("contract/rooms.get.result.members.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &get); err != nil {
		t.Fatal(err)
	}
	var res RoomResult
	if err := json.Unmarshal(get.Result, &res); err != nil || !slices.Equal(res.Room.Members, want) {
		t.Fatalf("rooms/get members %v (err %v)", res.Room.Members, err)
	}
	if back, _ := json.Marshal(res); !bytes.Equal(back, get.Result) {
		t.Fatalf("rooms/get\n got %s\nwant %s", back, get.Result)
	}
	var note struct {
		Params json.RawMessage `json:"params"`
	}
	if raw, err = os.ReadFile("contract/event.message.members.json"); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &note); err != nil {
		t.Fatal(err)
	}
	var ev Event
	if err := json.Unmarshal(note.Params, &ev); err != nil || ev.Room == nil || !slices.Equal(ev.Room.Members, want) {
		t.Fatalf("event room %+v (err %v)", ev.Room, err)
	}
	if back, _ := json.Marshal(ev); !bytes.Equal(back, note.Params) {
		t.Fatalf("event\n got %s\nwant %s", back, note.Params)
	}
	if back, _ := json.Marshal(Room{ID: "r1"}); strings.Contains(string(back), "members") {
		t.Fatalf("an empty member list must not go on the wire: %s", back)
	}
}

func TestAsError(t *testing.T) {
	t.Parallel()
	cases := []struct {
		err  error
		want string
	}{
		{RateLimited("slow", time.Second), CodeRateLimited},
		{fmt.Errorf("wrap: %w", NotFound("x")), CodeNotFound},
		{&net.OpError{Op: "dial", Err: errors.New("refused")}, CodeTransient},
		{fmt.Errorf("call: %w", context.DeadlineExceeded), CodeTransient},
		{errors.New("boom"), CodePermanent},
	}
	for _, c := range cases {
		if got := asError(c.err).Code; got != c.want {
			t.Errorf("%v → %s, want %s", c.err, got, c.want)
		}
	}
	for rpc, want := range map[int]string{-32601: CodeUnsupported, -32602: CodeInvalid, -32000: CodePermanent} {
		var e Error
		if err := json.Unmarshal([]byte(fmt.Sprintf(`{"code":%d,"message":"x"}`, rpc)), &e); err != nil || e.Code != want {
			t.Errorf("%d → %s (%v), want %s", rpc, e.Code, err, want)
		}
	}
}

func TestSentStorePersistsAndBounds(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := newSentStore(dir, 3)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 7 {
		if err := s.put(fmt.Sprintf("k%d", i), SendResult{MessageID: fmt.Sprintf("m%d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	re, err := newSentStore(dir, 3)
	if err != nil {
		t.Fatal(err)
	}
	if r, ok := re.get("k6"); !ok || r.MessageID != "m6" {
		t.Fatalf("k6 after reload: %v %v", r, ok)
	}
	if _, ok := re.get("k3"); ok {
		t.Fatal("k3 is over the bound and must be gone")
	}
	data, err := os.ReadFile(filepath.Join(dir, sentFile))
	if err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(data, []byte("\n")); n >= 6 {
		t.Fatalf("file has %d lines; compaction must keep it under twice the bound", n)
	}
}

func TestTrebiModeErrors(t *testing.T) {
	t.Parallel()
	if err := fmt.Errorf("--token: %w", ErrTrebiSets); !errors.Is(err, ErrTrebiSets) {
		t.Fatal("a wrapped ErrTrebiSets must match")
	}
	if ErrTrebiSets.Error() != "Trebi sets this value" || ErrSetInTrebi.Error() != "Set this value in Trebi" {
		t.Fatalf("texts %q, %q", ErrTrebiSets, ErrSetInTrebi)
	}
}

func TestFeatureTable(t *testing.T) {
	t.Parallel()
	want := []string{
		FeatureRoomsList, FeatureRoomsOpen, FeatureThreads, FeatureThreadsCreate, FeatureThreadsArchive, FeatureHistory,
		FeatureReplay, FeatureTyping, FeatureSeen, FeatureReactions, FeatureReactionsRemove, FeatureEdit,
		FeatureAttachmentsIn, FeatureAttachmentsOut, FeatureAttachmentsGet, FeatureReplies, FeatureSubscriptions, FeatureWebhooks,
		FeatureSecretsResolve, FeatureSecretsList, FeatureSecretsSet, FeatureSecretsUpdate, FeatureSecretsDelete,
	}
	if got := Features(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("features %v", got)
	}
	methods := map[string]string{
		MethodMessagesEdit: FeatureEdit, MethodMessagesHistory: FeatureHistory, MethodEventsReplay: FeatureReplay,
		MethodRoomsList: FeatureRoomsList, MethodRoomsGet: FeatureRoomsList, MethodRoomsOpen: FeatureRoomsOpen,
		MethodThreadsList: FeatureThreads, MethodThreadsCreate: FeatureThreadsCreate, MethodTyping: FeatureTyping,
		MethodMessagesSeen: FeatureSeen, MethodReactionsAdd: FeatureReactions, MethodReactionsRemove: FeatureReactionsRemove,
		MethodThreadsArchive: FeatureThreadsArchive, MethodAttachmentsGet: FeatureAttachmentsGet,
		MethodSubscriptionsOptions: FeatureSubscriptions, MethodSubscriptionsSync: FeatureSubscriptions,
		MethodSubscriptionsSubmit: FeatureSubscriptions, MethodWebhookReceive: FeatureWebhooks,
		MethodSecretsResolve: FeatureSecretsResolve, MethodSecretsList: FeatureSecretsList, MethodSecretsSet: FeatureSecretsSet,
		MethodSecretsUpdate: FeatureSecretsUpdate, MethodSecretsDelete: FeatureSecretsDelete,
		MethodInitialize: "", MethodMessagesSend: "", MethodAuthStatus: "",
	}
	for m, f := range methods {
		if got := featureOf(m); got != f {
			t.Errorf("featureOf(%q) = %q, want %q", m, got, f)
		}
	}
}

func sameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal(a, &x); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatal(err)
	}
	xb, _ := json.Marshal(x)
	yb, _ := json.Marshal(y)
	return bytes.Equal(xb, yb)
}

// fixtureTypes maps each contract fixture to the Go type of its params or
// result. Every file in contract/ must be listed.
func fixtureTypes() map[string]func() any {
	return map[string]func() any{
		"initialize.request":            func() any { return &InitializeParams{} },
		"initialize.result":             func() any { return &InitializeResult{} },
		"initialize.result.login_home":  func() any { return &InitializeResult{} },
		"initialized":                   func() any { return &Empty{} },
		"ping.request":                  func() any { return &Empty{} },
		"ping.result":                   func() any { return &Empty{} },
		"shutdown.request":              func() any { return &Empty{} },
		"shutdown.result":               func() any { return &Empty{} },
		"empty.result":                  func() any { return &Empty{} },
		"event.message":                 func() any { return &Event{} },
		"event.message.thread":          func() any { return &Event{} },
		"event.message.bot":             func() any { return &Event{} },
		"event.message.members":         func() any { return &Event{} },
		"event.reaction":                func() any { return &Event{} },
		"event.reaction.removed":        func() any { return &Event{} },
		"status.connected":              func() any { return &Status{} },
		"status.auth_required":          func() any { return &Status{} },
		"status.links":                  func() any { return &Status{} },
		"auth.status.request":           func() any { return &Empty{} },
		"auth.status.result":            func() any { return &AuthStatusResult{} },
		"auth.status.result.accounts":   func() any { return &AuthStatusResult{} },
		"auth.methods.request":          func() any { return &Empty{} },
		"auth.methods.result":           func() any { return &AuthMethodsResult{} },
		"status.auth_required.account":  func() any { return &Status{} },
		"auth.submit.request.multiple":  func() any { return &AuthSubmitParams{} },
		"auth.step.input.choices":       func() any { return &AuthStepParams{} },
		"auth.step.input.key":           func() any { return &AuthStepParams{} },
		"auth.step.url.fields":          func() any { return &AuthStepParams{} },
		"auth.begin.request":            func() any { return &AuthBeginParams{} },
		"auth.begin.result":             func() any { return &AuthBeginResult{} },
		"auth.submit.request":           func() any { return &AuthSubmitParams{} },
		"auth.submit.result":            func() any { return &AuthSubmitResult{} },
		"auth.cancel.request":           func() any { return &AuthFlowParams{} },
		"auth.logout.request":           func() any { return &Empty{} },
		"auth.step.qr":                  func() any { return &AuthStepParams{} },
		"auth.step.device_code":         func() any { return &AuthStepParams{} },
		"auth.step.url":                 func() any { return &AuthStepParams{} },
		"auth.step.input":               func() any { return &AuthStepParams{} },
		"auth.step.wait":                func() any { return &AuthStepParams{} },
		"auth.done":                     func() any { return &AuthDoneParams{} },
		"auth.done.failed":              func() any { return &AuthDoneParams{} },
		"messages.send.request":         func() any { return &SendParams{} },
		"messages.send.result":          func() any { return &SendResult{} },
		"messages.edit.request":         func() any { return &EditParams{} },
		"messages.history.request":      func() any { return &HistoryQuery{} },
		"messages.history.result":       func() any { return &EventPage{} },
		"messages.seen.request":         func() any { return &SeenParams{} },
		"events.replay.request":         func() any { return &ReplayParams{} },
		"events.replay.result":          func() any { return &ReplayResult{} },
		"rooms.list.request":            func() any { return &RoomQuery{} },
		"rooms.list.result":             func() any { return &RoomPage{} },
		"rooms.get.request":             func() any { return &RoomParams{} },
		"rooms.get.result":              func() any { return &RoomResult{} },
		"rooms.get.result.parent":       func() any { return &RoomResult{} },
		"rooms.get.result.members":      func() any { return &RoomResult{} },
		"rooms.open.request":            func() any { return &RoomOpenParams{} },
		"rooms.open.result":             func() any { return &RoomResult{} },
		"threads.list.request":          func() any { return &ThreadQuery{} },
		"threads.list.result":           func() any { return &ThreadPage{} },
		"threads.create.request":        func() any { return &CreateThreadParams{} },
		"threads.create.result":         func() any { return &ThreadResult{} },
		"typing.request":                func() any { return &TypingParams{} },
		"reactions.add.request":         func() any { return &ReactionParams{} },
		"reactions.remove.request":      func() any { return &ReactionParams{} },
		"threads.archive.request":       func() any { return &ArchiveThreadParams{} },
		"attachments.get.request":       func() any { return &AttachmentQuery{} },
		"attachments.get.result":        func() any { return &AttachmentResult{} },
		"initialize.request.webhook":    func() any { return &InitializeParams{} },
		"subscriptions.changed":         func() any { return &Empty{} },
		"subscriptions.options.request": func() any { return &OptionQuery{} },
		"subscriptions.options.result":  func() any { return &OptionPage{} },
		"subscriptions.sync.request":    func() any { return &SyncParams{} },
		"subscriptions.sync.result":     func() any { return &SyncResult{} },
		"subscriptions.submit.request":  func() any { return &SubmitParams{} },
		"subscriptions.submit.result":   func() any { return &SubscriptionState{} },
		"secrets.resolve.request":       func() any { return &SecretsResolveParams{} },
		"secrets.resolve.result":        func() any { return &SecretsResolveResult{} },
		"secrets.list.request":          func() any { return &SecretQuery{} },
		"secrets.list.result":           func() any { return &SecretPage{} },
		"secrets.set.request":           func() any { return &SecretsSetParams{} },
		"secrets.set.result":            func() any { return &SecretItem{} },
		"secrets.update.request":        func() any { return &SecretsUpdateParams{} },
		"secrets.update.result":         func() any { return &SecretItem{} },
		"secrets.delete.request":        func() any { return &SecretsDeleteParams{} },
		"secrets.delete.result":         func() any { return &Empty{} },
		"status.auth_required.locked":   func() any { return &Status{} },
		"webhook.receive.request":       func() any { return &WebhookRequest{} },
		"webhook.receive.handshake":     func() any { return &WebhookRequest{} },
	}
}
