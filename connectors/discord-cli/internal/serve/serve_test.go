package serve

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/trebi-ai/trebi-connectors/connectors/discord-cli/internal/client"
	"github.com/trebi-ai/trebi-connectors/connectors/discord-cli/internal/fakediscord"
	"github.com/trebi-ai/trebi-connectors/sdk"
	"github.com/trebi-ai/trebi-connectors/sdk/sdktest"
)

// fakeDiscord is a REST API and a gateway. Routes answer "METHOD /path";
// the gateway sends READY and then the dispatches.
type fakeDiscord struct {
	t        *testing.T
	rest     *httptest.Server
	gw       *httptest.Server
	routes   map[string]func(body []byte) (int, any)
	dispatch []map[string]any

	mu   sync.Mutex
	seen []string // "METHOD /path?query body"
}

func newFake(t *testing.T) *fakeDiscord {
	f := &fakeDiscord{t: t, routes: map[string]func([]byte) (int, any){
		"GET /users/@me": func([]byte) (int, any) { return 200, map[string]any{"id": "9", "username": "trebi-bot", "bot": true} },
	}}
	f.rest = httptest.NewServer(http.HandlerFunc(f.serveREST))
	f.gw = httptest.NewServer(http.HandlerFunc(f.serveGateway))
	t.Cleanup(f.rest.Close)
	t.Cleanup(f.gw.Close)
	return f
}

func (f *fakeDiscord) serveREST(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body) //nolint:errcheck // test server
	key := r.Method + " " + r.URL.Path
	f.mu.Lock()
	f.seen = append(f.seen, strings.TrimSpace(key+"?"+r.URL.RawQuery+" "+string(body)))
	route, ok := f.routes[key]
	f.mu.Unlock()
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	code, v := route(body)
	if code == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "2.5")
	}
	w.WriteHeader(code)
	if v != nil {
		json.NewEncoder(w).Encode(v) //nolint:errcheck // test server
	}
}

func (f *fakeDiscord) serveGateway(w http.ResponseWriter, r *http.Request) {
	up := websocket.Upgrader{}
	conn, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.WriteJSON(map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 60000}}) //nolint:errcheck // test server
	var identify map[string]any
	if conn.ReadJSON(&identify) != nil {
		return
	}
	conn.WriteJSON(map[string]any{"op": 0, "t": "READY", "s": 1, "d": map[string]any{ //nolint:errcheck // test server
		"v": 10, "session_id": "s1", "user": map[string]any{"id": "9", "username": "trebi-bot"},
	}})
	for i, d := range f.dispatch {
		conn.WriteJSON(map[string]any{"op": 0, "s": i + 2, "t": d["t"], "d": d["d"]}) //nolint:errcheck // test server
	}
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

func (f *fakeDiscord) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.seen...)
}

func (f *fakeDiscord) adapter(t *testing.T) *Adapter {
	cl := client.New("token")
	cl.BaseURL = f.rest.URL
	a, err := New(cl, "1.2.3", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.dialURL = "ws" + strings.TrimPrefix(f.gw.URL, "http")
	return a
}

func start(t *testing.T, a sdk.Adapter) (*sdktest.Conn, sdk.InitializeResult) {
	t.Helper()
	c := sdktest.Start(a, sdk.WithStateDir(t.TempDir()))
	t.Cleanup(func() { c.Close() }) //nolint:errcheck // the test checks its own errors
	res, err := c.Initialize(sdk.InitializeParams{})
	if err != nil {
		t.Fatal(err)
	}
	return c, res
}

func guild() map[string]any {
	return map[string]any{"t": "GUILD_CREATE", "d": map[string]any{
		"id": "1", "name": "Acme",
		"channels": []any{map[string]any{"id": "100", "type": 0, "name": "support"}},
		"threads":  []any{map[string]any{"id": "200", "type": 11, "name": "Refund", "parent_id": "100"}},
	}}
}

func TestEvents(t *testing.T) {
	f := newFake(t)
	f.dispatch = []map[string]any{
		guild(),
		{"t": "MESSAGE_CREATE", "d": map[string]any{
			"id": "1290114512345678901", "channel_id": "200", "guild_id": "1", "type": 19, "content": "Any news?",
			"timestamp":         "2026-09-28T08:15:02.000000+00:00",
			"author":            map[string]any{"id": "318", "username": "sam"},
			"message_reference": map[string]any{"message_id": "1290114500000000009"},
			"attachments":       []any{map[string]any{"id": "a1", "filename": "a.png", "size": 3, "url": "https://cdn/a.png", "content_type": "image/png"}},
		}},
		{"t": "MESSAGE_REACTION_ADD", "d": map[string]any{
			"user_id": "318", "channel_id": "100", "message_id": "555", "guild_id": "1",
			"emoji": map[string]any{"name": "👍"}, "member": map[string]any{"user": map[string]any{"id": "318", "username": "sam"}},
		}},
		{"t": "MESSAGE_REACTION_REMOVE", "d": map[string]any{
			"user_id": "318", "channel_id": "100", "message_id": "555", "guild_id": "1", "emoji": map[string]any{"name": "👍"},
		}},
		{"t": "MESSAGE_REACTION_ADD", "d": map[string]any{
			"user_id": "318", "channel_id": "100", "message_id": "555", "guild_id": "1", "emoji": map[string]any{"name": "👍"},
		}},
	}
	f.routes["GET /channels/100/messages/555"] = func([]byte) (int, any) {
		return 200, map[string]any{"id": "555", "channel_id": "100", "content": "Ship it?"}
	}
	c, res := start(t, f.adapter(t))
	if res.Account == nil || res.Account.ID != "9" || len(res.Features) != 16 || res.Limits.MaxText != 2000 {
		t.Fatalf("initialize: %+v", res)
	}
	st, err := c.WaitNote(sdk.MethodStatus)
	if err != nil || !strings.Contains(string(st.Params), `"connected"`) {
		t.Fatalf("status %s %v", st.Params, err)
	}
	var msg, react, gone, again sdk.Event
	for _, ev := range []*sdk.Event{&msg, &react, &gone, &again} {
		n, err := c.WaitNote(sdk.MethodEvent)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(n.Params, ev); err != nil {
			t.Fatal(err)
		}
	}
	if msg.ID != "1290114512345678901" || msg.Room.ID != "100" || msg.Room.Name != "support" || msg.Room.Kind != sdk.RoomChannel ||
		msg.Thread == nil || msg.Thread.ID != "200" || msg.Thread.Title != "Refund" || msg.Sender.Name != "sam" ||
		msg.ReplyTo != "1290114500000000009" || msg.TS != "2026-09-28T08:15:02.000000Z" || len(msg.Attachments) != 1 {
		t.Fatalf("message event: %+v", msg)
	}
	if !strings.HasPrefix(react.ID, "555.318.👍.") || react.Type != "reaction" || string(react.Data) != `{"emoji":"👍","message_id":"555","message_text":"Ship it?"}` {
		t.Fatalf("reaction event: %+v %s", react, react.Data)
	}
	if gone.Type != sdk.EventReactionRemoved || string(gone.Data) != `{"emoji":"👍","message_id":"555"}` {
		t.Fatalf("removed reaction event: %+v %s", gone, gone.Data)
	}
	if again.Type != "reaction" || again.ID == react.ID || again.ID == gone.ID || react.ID == gone.ID {
		t.Fatalf("ids must differ: %q %q %q", react.ID, gone.ID, again.ID)
	}
}

func TestBotEmbedEvent(t *testing.T) {
	f := newFake(t)
	f.dispatch = []map[string]any{
		guild(),
		{"t": "MESSAGE_CREATE", "d": map[string]any{
			"id": "700", "channel_id": "100", "guild_id": "1", "content": "",
			"timestamp": "2026-10-01T09:30:00.000000+00:00",
			"author":    map[string]any{"id": "77", "username": "GitHub", "bot": true},
			"embeds": []any{map[string]any{
				"author": map[string]any{"name": "slingdata-io/sling-cli", "url": "https://github.com"},
				"title":  "Run failed: test", "description": "main (a1b2c3d)", "url": "https://github.com/run", "color": 15158332,
				"fields": []any{map[string]any{"name": "Workflow", "value": "test"}},
				"footer": map[string]any{"text": "GitHub Actions"},
				"image":  map[string]any{"url": "https://cdn/x.png"},
			}},
		}},
		{"t": "MESSAGE_CREATE", "d": map[string]any{
			"id": "701", "channel_id": "100", "guild_id": "1", "content": "See below",
			"timestamp": "2026-10-01T09:31:00.000000+00:00",
			"author":    map[string]any{"id": "318", "username": "sam"},
			"embeds":    []any{map[string]any{"title": "Failure"}},
		}},
		{"t": "MESSAGE_CREATE", "d": map[string]any{
			"id": "702", "channel_id": "100", "guild_id": "1", "content": "Plain",
			"timestamp": "2026-10-01T09:32:00.000000+00:00",
			"author":    map[string]any{"id": "318", "username": "sam"},
			"embeds":    []any{map[string]any{"color": 1}},
		}},
	}
	c, _ := start(t, f.adapter(t))
	if _, err := c.WaitNote(sdk.MethodStatus); err != nil {
		t.Fatal(err)
	}
	evs := make([]sdk.Event, 3)
	for i := range evs {
		n, err := c.WaitNote(sdk.MethodEvent)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(n.Params, &evs[i]); err != nil {
			t.Fatal(err)
		}
	}
	want := "slingdata-io/sling-cli\nRun failed: test\nmain (a1b2c3d)\nWorkflow: test\nGitHub Actions"
	if evs[0].Text != want || evs[0].Sender == nil || !evs[0].Sender.Bot {
		t.Fatalf("embed-only event: %q %+v", evs[0].Text, evs[0].Sender)
	}
	var data struct {
		Bot    *bool          `json:"bot"`
		Embeds []client.Embed `json:"embeds"`
	}
	if err := json.Unmarshal(evs[0].Data, &data); err != nil || data.Bot != nil || len(data.Embeds) != 1 || data.Embeds[0].Title != "Run failed: test" {
		t.Fatalf("embed-only data: %s %v", evs[0].Data, err)
	}
	if evs[1].Text != "See below\nFailure" || evs[1].Sender.Bot {
		t.Fatalf("content and embed: %q %+v", evs[1].Text, evs[1].Sender)
	}
	if evs[2].Text != "Plain" {
		t.Fatalf("empty embed: %q", evs[2].Text)
	}
}

func TestRequests(t *testing.T) {
	f := newFake(t)
	f.dispatch = []map[string]any{guild()}
	f.routes["POST /channels/200/messages"] = func([]byte) (int, any) { return 200, map[string]any{"id": "700", "channel_id": "200"} }
	f.routes["PUT /channels/200/messages/700/reactions/👀/@me"] = func([]byte) (int, any) { return 204, nil }
	f.routes["DELETE /channels/200/messages/700/reactions/👀/@me"] = func([]byte) (int, any) { return 204, nil }
	f.routes["POST /channels/100/typing"] = func([]byte) (int, any) { return 204, nil }
	f.routes["GET /channels/100/messages"] = func([]byte) (int, any) {
		return 200, []any{
			map[string]any{"id": "12", "channel_id": "100", "content": "new", "timestamp": "2026-09-28T08:00:02Z"},
			map[string]any{"id": "11", "channel_id": "100", "content": "old", "timestamp": "2026-09-28T08:00:01Z"},
		}
	}
	f.routes["POST /channels/100/threads"] = func([]byte) (int, any) {
		return 201, map[string]any{"id": "201", "type": 11, "name": "Ops", "parent_id": "100"}
	}
	f.routes["POST /channels/300/messages"] = func([]byte) (int, any) { return 429, map[string]any{"message": "slow"} }
	c, _ := start(t, f.adapter(t))
	if _, err := c.WaitNote(sdk.MethodStatus); err != nil {
		t.Fatal(err)
	}

	var sent sdk.SendResult
	if err := c.Call(sdk.MethodMessagesSend, sdk.SendParams{Room: "100", Thread: "200", Text: "Hi", Format: "markdown", ReplyTo: "650", Key: "k1"}, &sent); err != nil {
		t.Fatal(err)
	}
	if sent.MessageID != "700" || sent.Thread != "200" {
		t.Fatalf("send: %+v", sent)
	}
	if err := c.Call(sdk.MethodMessagesSeen, sdk.SeenParams{Room: "100", MessageID: "700"}, nil); err != nil {
		t.Fatalf("seen must go to the thread of the message: %v", err)
	}
	if err := c.Call(sdk.MethodReactionsRemove, sdk.ReactionParams{Room: "100", MessageID: "700", Emoji: "👀"}, nil); err != nil {
		t.Fatalf("remove must delete the own reaction: %v", err)
	}
	if err := c.Call(sdk.MethodTyping, sdk.TypingParams{Room: "100"}, nil); err != nil {
		t.Fatal(err)
	}
	var page sdk.EventPage
	if err := c.Call(sdk.MethodMessagesHistory, sdk.HistoryQuery{Room: "100", Limit: 2}, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Events) != 2 || page.Events[0].Text != "old" || page.Next != "11" {
		t.Fatalf("history: %+v", page)
	}
	var th sdk.ThreadResult
	if err := c.Call(sdk.MethodThreadsCreate, sdk.CreateThreadParams{Room: "100", Title: "Ops"}, &th); err != nil || th.Thread.ID != "201" {
		t.Fatalf("thread: %+v %v", th, err)
	}
	err := c.Call(sdk.MethodMessagesSend, sdk.SendParams{Room: "300", Text: "x", Format: "markdown", Key: "k2"}, nil)
	if e, ok := err.(*sdk.Error); !ok || e.Code != sdk.CodeRateLimited || e.RetryAfter != 2500*time.Millisecond {
		t.Fatalf("429: %#v", err)
	}
	var reply string
	for _, r := range f.requests() {
		if strings.HasPrefix(r, "POST /channels/200/messages") {
			reply = r
		}
	}
	if !strings.Contains(reply, `"message_reference":{"fail_if_not_exists":false,"message_id":"650"}`) {
		t.Fatalf("send body: %s", reply)
	}
}

func TestAttachmentOut(t *testing.T) {
	f := newFake(t)
	var got []byte
	f.routes["POST /channels/100/messages"] = func(body []byte) (int, any) {
		got = body
		return 200, map[string]any{"id": "701"}
	}
	path := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(path, []byte("file body"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, _ := start(t, f.adapter(t))
	if err := c.Call(sdk.MethodMessagesSend, sdk.SendParams{Room: "100", Text: "see file", Format: "markdown", Key: "k", Attachments: []sdk.Attachment{{Path: path}}}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `filename="note.txt"`) || !strings.Contains(string(got), "file body") || !strings.Contains(string(got), `"content":"see file"`) {
		t.Fatalf("multipart body: %s", got)
	}
}

func TestReplay(t *testing.T) {
	f := newFake(t)
	f.routes["GET /users/@me/guilds"] = func([]byte) (int, any) { return 200, []any{map[string]any{"id": "1", "name": "Acme"}} }
	f.routes["GET /guilds/1/channels"] = func([]byte) (int, any) {
		return 200, []any{
			map[string]any{"id": "100", "type": 0, "name": "support", "guild_id": "1", "last_message_id": "300"},
			map[string]any{"id": "101", "type": 0, "name": "quiet", "guild_id": "1", "last_message_id": "100"},
		}
	}
	f.routes["GET /guilds/1/threads/active"] = func([]byte) (int, any) { return 200, map[string]any{"threads": []any{}} }
	f.routes["GET /channels/100/messages"] = func([]byte) (int, any) {
		return 200, []any{
			map[string]any{"id": "300", "channel_id": "100", "content": "b", "timestamp": "2026-09-28T08:00:02Z"},
			map[string]any{"id": "200", "channel_id": "100", "content": "a", "timestamp": "2026-09-28T08:00:01Z"},
		}
	}
	a := f.adapter(t)
	evs, complete, err := a.Replay(t.Context(), "150", 10)
	if err != nil || !complete || len(evs) != 2 || evs[0].ID != "200" || evs[1].ID != "300" {
		t.Fatalf("replay: %+v %v %v", evs, complete, err)
	}
	for _, r := range f.requests() {
		if strings.HasPrefix(r, "GET /channels/101/messages") {
			t.Fatal("replay must skip a channel with no newer message")
		}
	}
	if _, complete, _ := a.Replay(t.Context(), "not-a-snowflake", 10); complete { //nolint:errcheck // only complete matters
		t.Fatal("a bad cursor is not complete")
	}
}

func TestRevokedToken(t *testing.T) {
	f := newFake(t)
	f.routes["GET /users/@me"] = func([]byte) (int, any) { return 401, map[string]any{"message": "401: Unauthorized"} }
	c, res := start(t, f.adapter(t))
	if res.Account != nil {
		t.Fatal("no account with a bad token")
	}
	st, err := c.WaitNote(sdk.MethodStatus)
	if err != nil || !strings.Contains(string(st.Params), `"auth_required","reason":"revoked"`) {
		t.Fatalf("status %s %v", st.Params, err)
	}
}

func TestMissingToken(t *testing.T) {
	a, err := New(client.New(""), "1.2.3", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, res := start(t, a)
	if len(res.Features) != len(Features) {
		t.Fatalf("initialize: %+v", res)
	}
	st, err := c.WaitNote(sdk.MethodStatus)
	if err != nil || !strings.Contains(string(st.Params), `"reason":"missing_input"`) || !strings.Contains(string(st.Params), "DISCORD_TOKEN") {
		t.Fatalf("status %s %v", st.Params, err)
	}
	if err := c.Call(sdk.MethodPing, nil, nil); err != nil {
		t.Fatal(err)
	}
}

// TestSandbox runs the adapter over the fake Discord of serve --sandbox.
func TestSandbox(t *testing.T) {
	fake := fakediscord.Start()
	t.Cleanup(fake.Close)
	cl := client.New("any")
	cl.BaseURL = fake.URL()
	state := t.TempDir()
	a, err := New(cl, "1.2.3", state, WithGatewayURL(fake.GatewayURL()))
	if err != nil {
		t.Fatal(err)
	}
	c := sdktest.Start(a, sdk.WithStateDir(state))
	t.Cleanup(func() { c.Close() }) //nolint:errcheck // the test checks its own errors
	res, err := c.Initialize(sdk.InitializeParams{})
	if err != nil || res.Account == nil || res.Account.ID != fakediscord.BotID {
		t.Fatalf("initialize %+v: %v", res, err)
	}
	if st, err := c.WaitNote(sdk.MethodStatus); err != nil || !strings.Contains(string(st.Params), `"connected"`) {
		t.Fatalf("status %s %v", st.Params, err)
	}
	var rooms sdk.RoomPage
	if err := c.Call(sdk.MethodRoomsList, sdk.RoomQuery{Limit: 10}, &rooms); err != nil || len(rooms.Rooms) != 2 || rooms.Rooms[0].Parent != "Sandbox" {
		t.Fatalf("rooms %+v: %v", rooms, err)
	}
	if rooms.Rooms[0].ParentID != fakediscord.GuildID {
		t.Fatalf("rooms/list parent_id %q", rooms.Rooms[0].ParentID)
	}
	var got sdk.RoomResult
	if err := c.Call(sdk.MethodRoomsGet, sdk.RoomParams{Room: fakediscord.GeneralID}, &got); err != nil || got.Room.ParentID != fakediscord.GuildID {
		t.Fatalf("rooms/get %+v: %v", got, err)
	}
	var dm sdk.RoomResult
	if err := c.Call(sdk.MethodRoomsOpen, sdk.RoomOpenParams{User: fakediscord.AnaID}, &dm); err != nil || dm.Room.ID != fakediscord.DMID || dm.Room.Name != "Ana" || dm.Room.ParentID != "" {
		t.Fatalf("rooms/open %+v: %v", dm, err)
	}

	var sent sdk.SendResult
	if err := c.Call(sdk.MethodMessagesSend, sdk.SendParams{Room: fakediscord.GeneralID, Text: "hello", Format: "markdown", Key: "k1"}, &sent); err != nil {
		t.Fatal(err)
	}
	var ev sdk.Event
	n, err := c.WaitNote(sdk.MethodEvent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(n.Params, &ev); err != nil {
		t.Fatal(err)
	}
	if ev.ID != sent.MessageID || ev.Sender == nil || !ev.Sender.Self || ev.Room.Name != "general" {
		t.Fatalf("self event %s", n.Params)
	}

	var th sdk.ThreadResult
	if err := c.Call(sdk.MethodThreadsCreate, sdk.CreateThreadParams{Room: fakediscord.GeneralID, FromMessage: sent.MessageID, Title: "Follow up"}, &th); err != nil || th.Thread.ID != sent.MessageID {
		t.Fatalf("threads/create %+v: %v", th, err)
	}
	var again sdk.ThreadResult
	if err := c.Call(sdk.MethodThreadsCreate, sdk.CreateThreadParams{Room: fakediscord.GeneralID, FromMessage: sent.MessageID, Title: "Again"}, &again); err != nil || again.Thread.ID != sent.MessageID || again.Thread.Title != "Follow up" {
		t.Fatalf("threads/create on a message with a thread %+v: %v", again, err)
	}
	var threads sdk.ThreadPage
	if err := c.Call(sdk.MethodThreadsList, sdk.ThreadQuery{Room: fakediscord.GeneralID, Limit: 10}, &threads); err != nil || len(threads.Threads) != 2 {
		t.Fatalf("threads %+v: %v", threads, err)
	}
	file := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(file, []byte("body"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, call := range []struct {
		method string
		params any
	}{
		{sdk.MethodMessagesEdit, sdk.EditParams{Room: fakediscord.GeneralID, MessageID: sent.MessageID, Text: "edited"}},
		{sdk.MethodMessagesSeen, sdk.SeenParams{Room: fakediscord.GeneralID, MessageID: sent.MessageID}},
		{sdk.MethodReactionsAdd, sdk.ReactionParams{Room: fakediscord.GeneralID, MessageID: sent.MessageID, Emoji: "👍"}},
		{sdk.MethodReactionsRemove, sdk.ReactionParams{Room: fakediscord.GeneralID, MessageID: sent.MessageID, Emoji: "👀"}},
		{sdk.MethodTyping, sdk.TypingParams{Room: fakediscord.GeneralID}},
		{sdk.MethodMessagesSend, sdk.SendParams{Room: fakediscord.GeneralID, Thread: th.Thread.ID, Text: "in thread", Format: "markdown", Key: "k2"}},
		{sdk.MethodMessagesSend, sdk.SendParams{Room: fakediscord.DMID, Text: "file", Format: "markdown", Key: "k3", Attachments: []sdk.Attachment{{Path: file}}}},
	} {
		if err := c.Call(call.method, call.params, nil); err != nil {
			t.Fatalf("%s: %v", call.method, err)
		}
	}
	var page sdk.EventPage
	if err := c.Call(sdk.MethodMessagesHistory, sdk.HistoryQuery{Room: fakediscord.GeneralID, Limit: 10}, &page); err != nil || len(page.Events) != 1 || page.Events[0].Text != "edited" {
		t.Fatalf("history %+v: %v", page, err)
	}
	if !strings.Contains(string(page.Events[0].Data), `{"emoji":"👍","count":1,"me":true}`) {
		t.Errorf("history data %s: want the reaction", page.Events[0].Data)
	}
	if strings.Contains(string(page.Events[0].Data), "👀") {
		t.Errorf("history data %s: want no removed reaction", page.Events[0].Data)
	}
	var replay sdk.ReplayResult
	if err := c.Call(sdk.MethodEventsReplay, sdk.ReplayParams{After: sent.MessageID}, &replay); err != nil || !replay.Complete || len(replay.Events) != 2 {
		t.Fatalf("replay %+v: %v", replay, err)
	}
	for _, tc := range []struct {
		method string
		params any
		code   string
	}{
		{sdk.MethodMessagesSend, sdk.SendParams{Room: "1", Text: "x", Key: "k4"}, sdk.CodeNotFound},
		{sdk.MethodTyping, sdk.TypingParams{Room: "1"}, sdk.CodeNotFound},
		{sdk.MethodRoomsGet, sdk.RoomParams{Room: "1"}, sdk.CodeNotFound},
		{sdk.MethodMessagesSend, map[string]any{"room": 5}, sdk.CodeInvalid},
	} {
		if err := c.Call(tc.method, tc.params, nil); sdk.CodeOf(err) != tc.code {
			t.Errorf("%s %v: got %v, want %s", tc.method, tc.params, err, tc.code)
		}
	}
}

// TestSandboxArchiveAndAttachment archives a thread and downloads a file
// on the fake Discord.
func TestSandboxArchiveAndAttachment(t *testing.T) {
	fake := fakediscord.Start()
	t.Cleanup(fake.Close)
	cl := client.New("any")
	cl.BaseURL = fake.URL()
	state, cache := t.TempDir(), t.TempDir()
	a, err := New(cl, "1.2.3", state, WithGatewayURL(fake.GatewayURL()), WithCacheDir(cache))
	if err != nil {
		t.Fatal(err)
	}
	c := sdktest.Start(a, sdk.WithStateDir(state))
	t.Cleanup(func() { c.Close() }) //nolint:errcheck // the test checks its own errors
	if _, err := c.Initialize(sdk.InitializeParams{}); err != nil {
		t.Fatal(err)
	}

	var th sdk.ThreadResult
	if err := c.Call(sdk.MethodThreadsCreate, sdk.CreateThreadParams{Room: fakediscord.GeneralID, Title: "Done"}, &th); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "report.txt")
	if err := os.WriteFile(file, []byte("report body"), 0o600); err != nil {
		t.Fatal(err)
	}
	var sent sdk.SendResult
	send := sdk.SendParams{Room: fakediscord.GeneralID, Thread: th.Thread.ID, Text: "file", Format: "markdown", Key: "k1", Attachments: []sdk.Attachment{{Path: file}}}
	if err := c.Call(sdk.MethodMessagesSend, send, &sent); err != nil {
		t.Fatal(err)
	}
	var page sdk.EventPage
	if err := c.Call(sdk.MethodMessagesHistory, sdk.HistoryQuery{Room: fakediscord.GeneralID, Thread: th.Thread.ID, Limit: 10}, &page); err != nil || len(page.Events) != 1 || len(page.Events[0].Attachments) != 1 {
		t.Fatalf("history %+v: %v", page, err)
	}
	q := sdk.AttachmentQuery{Room: fakediscord.GeneralID, Thread: th.Thread.ID, MessageID: sent.MessageID, AttachmentID: page.Events[0].Attachments[0].ID}
	for range 2 { // the second call finds the file in the cache
		var got sdk.AttachmentResult
		if err := c.Call(sdk.MethodAttachmentsGet, q, &got); err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(got.Attachment.Path)
		if err != nil || string(body) != "report body" || got.Attachment.Name != "report.txt" || got.Attachment.Size != 11 {
			t.Fatalf("attachments/get %+v: %q %v", got, body, err)
		}
		if rel, err := filepath.Rel(cache, got.Attachment.Path); err != nil || strings.HasPrefix(rel, "..") {
			t.Fatalf("path %s is not inside %s", got.Attachment.Path, cache)
		}
	}
	for _, bad := range []sdk.AttachmentQuery{
		{Room: q.Room, Thread: q.Thread, MessageID: q.MessageID, AttachmentID: "1"},
		{Room: q.Room, Thread: q.Thread, MessageID: "1455000000000000099", AttachmentID: q.AttachmentID},
		{Room: q.Room, MessageID: "../x", AttachmentID: q.AttachmentID},
	} {
		if err := c.Call(sdk.MethodAttachmentsGet, bad, nil); sdk.CodeOf(err) != sdk.CodeNotFound {
			t.Errorf("attachments/get %+v: got %v, want not_found", bad, err)
		}
	}

	if err := c.Call(sdk.MethodThreadsArchive, sdk.ArchiveThreadParams{Room: fakediscord.GeneralID, Thread: th.Thread.ID}, nil); err != nil {
		t.Fatal(err)
	}
	var ch client.Channel
	if err := cl.DoJSON(t.Context(), "GET", "/channels/"+th.Thread.ID, nil, &ch); err != nil || ch.ThreadMetadata == nil || !ch.ThreadMetadata.Archived {
		t.Fatalf("thread after archive %+v: %v", ch, err)
	}
	if err := c.Call(sdk.MethodThreadsArchive, sdk.ArchiveThreadParams{Room: fakediscord.GeneralID, Thread: "1455000000000000099"}, nil); sdk.CodeOf(err) != sdk.CodeNotFound {
		t.Fatalf("archive unknown thread: %v", err)
	}
}

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{
		"report.pdf": "report.pdf", "../../etc/passwd": "passwd", `..\x.txt`: "x.txt",
		"..": "file", "": "file", "/": "file", "a\x00b": "a_b",
	} {
		if got := safeName(in); got != want {
			t.Errorf("safeName(%q) = %q, want %q", in, got, want)
		}
	}
}

// beforeThreadCreate runs hook once before the first thread create
// request, to model a send that makes the thread first.
type beforeThreadCreate struct {
	hook func()
	once sync.Once
}

func (b *beforeThreadCreate) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/threads") {
		b.once.Do(b.hook)
	}
	return http.DefaultTransport.RoundTrip(r)
}

func sandbox(t *testing.T, rt http.RoundTripper) (*sdktest.Conn, *client.Client) {
	t.Helper()
	fake := fakediscord.Start()
	t.Cleanup(fake.Close)
	cl := client.New("any")
	cl.BaseURL = fake.URL()
	if rt != nil {
		cl.HTTPClient = &http.Client{Transport: rt}
	}
	state := t.TempDir()
	a, err := New(cl, "1.2.3", state, WithGatewayURL(fake.GatewayURL()))
	if err != nil {
		t.Fatal(err)
	}
	c := sdktest.Start(a, sdk.WithStateDir(state))
	t.Cleanup(func() { c.Close() }) //nolint:errcheck // the test checks its own errors
	if _, err := c.Initialize(sdk.InitializeParams{}); err != nil {
		t.Fatal(err)
	}
	return c, cl
}

func sendText(t *testing.T, c *sdktest.Conn, p sdk.SendParams) (sdk.SendResult, error) {
	t.Helper()
	p.Format, p.Key = "markdown", "k-"+p.Text
	var res sdk.SendResult
	err := c.Call(sdk.MethodMessagesSend, p, &res)
	return res, err
}

func threadCount(t *testing.T, c *sdktest.Conn) int {
	t.Helper()
	var threads sdk.ThreadPage
	if err := c.Call(sdk.MethodThreadsList, sdk.ThreadQuery{Room: fakediscord.GeneralID, Limit: 10}, &threads); err != nil {
		t.Fatal(err)
	}
	return len(threads.Threads)
}

func threadTexts(t *testing.T, c *sdktest.Conn, thread string) []string {
	t.Helper()
	var page sdk.EventPage
	if err := c.Call(sdk.MethodMessagesHistory, sdk.HistoryQuery{Room: fakediscord.GeneralID, Thread: thread, Limit: 10}, &page); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, ev := range page.Events {
		out = append(out, ev.Text)
	}
	return out
}

func TestSendStartsMissingThread(t *testing.T) {
	c, cl := sandbox(t, nil)
	starter, err := sendText(t, c, sdk.SendParams{Room: fakediscord.GeneralID, Text: "Plan the launch\nMore detail"})
	if err != nil {
		t.Fatal(err)
	}
	before := threadCount(t, c)
	sent, err := sendText(t, c, sdk.SendParams{Room: fakediscord.GeneralID, Thread: starter.MessageID, Text: "first"})
	if err != nil || sent.Thread != starter.MessageID {
		t.Fatalf("send %+v: %v", sent, err)
	}
	if n := threadCount(t, c); n != before+1 {
		t.Fatalf("threads: %d, want %d", n, before+1)
	}
	var ch client.Channel
	if err := cl.DoJSON(t.Context(), "GET", "/channels/"+starter.MessageID, nil, &ch); err != nil || ch.Name != "Plan the launch" {
		t.Fatalf("thread %+v: %v", ch, err)
	}
	if got := threadTexts(t, c, starter.MessageID); len(got) != 1 || got[0] != "first" {
		t.Fatalf("thread messages %q", got)
	}

	// The thread exists now: one post, no create.
	if _, err := sendText(t, c, sdk.SendParams{Room: fakediscord.GeneralID, Thread: starter.MessageID, Text: "second"}); err != nil {
		t.Fatal(err)
	}
	if n := threadCount(t, c); n != before+1 {
		t.Fatalf("threads: %d, want %d", n, before+1)
	}
	if got := threadTexts(t, c, starter.MessageID); len(got) != 2 {
		t.Fatalf("thread messages %q", got)
	}
}

func TestSendUnknownThread(t *testing.T) {
	c, _ := sandbox(t, nil)
	before := threadCount(t, c)
	_, err := sendText(t, c, sdk.SendParams{Room: fakediscord.GeneralID, Thread: "1455000000000000099", Text: "x"})
	if sdk.CodeOf(err) != sdk.CodeNotFound || !strings.Contains(err.Error(), "This thread does not exist in the room") {
		t.Fatalf("got %v", err)
	}
	if n := threadCount(t, c); n != before {
		t.Fatalf("threads: %d, want %d", n, before)
	}
}

func TestSendThreadEqualsRoom(t *testing.T) {
	c, _ := sandbox(t, nil)
	_, err := sendText(t, c, sdk.SendParams{Room: "1", Thread: "1", Text: "x"})
	if sdk.CodeOf(err) != sdk.CodeNotFound || !strings.Contains(err.Error(), "10003") {
		t.Fatalf("got %v, want the Discord 404", err)
	}
}

func TestSendThreadMadeByAnotherSend(t *testing.T) {
	var cl, other *client.Client
	var starter string
	rt := &beforeThreadCreate{hook: func() {
		err := other.DoJSON(t.Context(), "POST", "/channels/"+fakediscord.GeneralID+"/messages/"+starter+"/threads", map[string]any{"name": "Other"}, nil)
		if err != nil {
			t.Error(err)
		}
	}}
	var c *sdktest.Conn
	c, cl = sandbox(t, rt)
	other = client.New("any")
	other.BaseURL = cl.BaseURL
	res, err := sendText(t, c, sdk.SendParams{Room: fakediscord.GeneralID, Text: "Starter"})
	if err != nil {
		t.Fatal(err)
	}
	starter = res.MessageID
	if _, err := sendText(t, c, sdk.SendParams{Room: fakediscord.GeneralID, Thread: starter, Text: "reply"}); err != nil {
		t.Fatalf("a thread that exists already must not fail: %v", err)
	}
	if got := threadTexts(t, c, starter); len(got) != 1 || got[0] != "reply" {
		t.Fatalf("thread messages %q", got)
	}
	var ch client.Channel
	if err := cl.DoJSON(t.Context(), "GET", "/channels/"+starter, nil, &ch); err != nil || ch.Name != "Other" {
		t.Fatalf("the other send must make the thread: %+v: %v", ch, err)
	}
}

func TestSendAttachmentStartsMissingThread(t *testing.T) {
	c, _ := sandbox(t, nil)
	starter, err := sendText(t, c, sdk.SendParams{Room: fakediscord.GeneralID, Text: "Report"})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(file, []byte("body"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := threadCount(t, c)
	if _, err := sendText(t, c, sdk.SendParams{Room: fakediscord.GeneralID, Thread: starter.MessageID, Text: "file", Attachments: []sdk.Attachment{{Path: file}}}); err != nil {
		t.Fatal(err)
	}
	if n := threadCount(t, c); n != before+1 {
		t.Fatalf("threads: %d, want %d", n, before+1)
	}
	var page sdk.EventPage
	if err := c.Call(sdk.MethodMessagesHistory, sdk.HistoryQuery{Room: fakediscord.GeneralID, Thread: starter.MessageID, Limit: 10}, &page); err != nil || len(page.Events) != 1 || len(page.Events[0].Attachments) != 1 {
		t.Fatalf("history %+v: %v", page, err)
	}
}

// countCalls counts the requests to the fake Discord.
type countCalls struct{ n atomic.Int64 }

func (c *countCalls) RoundTrip(r *http.Request) (*http.Response, error) {
	c.n.Add(1)
	return http.DefaultTransport.RoundTrip(r)
}

// TestBadID refuses a value that is not a Discord id before any API call,
// as the dict that an agent once passed as the thread of a send.
func TestBadID(t *testing.T) {
	rt := &countCalls{}
	c, _ := sandbox(t, rt)
	dict := "{'thread': {'id': '1579518671171227659', 'title': 'Investigation'}}"
	for _, tc := range []struct {
		method, name string
		params       any
	}{
		{sdk.MethodMessagesSend, "thread", sdk.SendParams{Room: fakediscord.GeneralID, Thread: dict, Text: "x", Format: "markdown", Key: "k-bad"}},
		{sdk.MethodMessagesSend, "room", sdk.SendParams{Room: "general", Text: "x", Format: "markdown", Key: "k-bad-room"}},
		{sdk.MethodThreadsCreate, "message", sdk.CreateThreadParams{Room: fakediscord.GeneralID, FromMessage: "m-1"}},
		{sdk.MethodThreadsCreate, "room", sdk.CreateThreadParams{Room: "-5", Title: "x"}},
		{sdk.MethodThreadsArchive, "thread", sdk.ArchiveThreadParams{Room: fakediscord.GeneralID, Thread: "0"}},
	} {
		before := rt.n.Load()
		err := c.Call(tc.method, tc.params, nil)
		if sdk.CodeOf(err) != sdk.CodeInvalid || !strings.Contains(err.Error(), tc.name+" must be a Discord id") {
			t.Errorf("%s %+v: got %v", tc.method, tc.params, err)
		}
		if n := rt.n.Load() - before; n != 0 {
			t.Errorf("%s %+v: %d Discord calls, want 0", tc.method, tc.params, n)
		}
	}
}

func TestThreadName(t *testing.T) {
	long := strings.Repeat("word ", 30)
	for _, tc := range []struct{ in, want string }{
		{"Plan the launch\nmore", "Plan the launch"},
		{"  \n  ", "Thread"},
		{"", "Thread"},
		{long, strings.TrimSpace(strings.Repeat("word ", 19) + "word")},
		{strings.Repeat("x", 150), strings.Repeat("x", 100)},
		{strings.Repeat("é", 120), strings.Repeat("é", 100)},
	} {
		got := threadName(tc.in)
		if got != tc.want || len([]rune(got)) > 100 {
			t.Errorf("threadName(%.20q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
