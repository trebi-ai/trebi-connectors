package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/trebi-ai/trebi-connectors/connectors/whatsapp-cli/internal/store"
	"github.com/trebi-ai/trebi-connectors/connectors/whatsapp-cli/internal/wa"
	"github.com/trebi-ai/trebi-connectors/connectors/whatsapp-cli/internal/wa/fakewa"
	"github.com/trebi-ai/trebi-connectors/sdk"
	"github.com/trebi-ai/trebi-connectors/sdk/sdktest"
)

var (
	peer  = types.JID{User: "5511999999999", Server: types.DefaultUserServer}
	group = types.JID{User: "120363000000000001", Server: types.GroupServer}
)

func startAdapter(t *testing.T, f *fakewa.Client) (*sdktest.Conn, sdk.InitializeResult) {
	t.Helper()
	c, res, _ := startAdapterAt(t, f, "")
	return c, res
}

// startAdapterAt writes seed to the store, then initializes with cursor.
func startAdapterAt(t *testing.T, f *fakewa.Client, cursor string, seed ...store.UpsertMessageParams) (*sdktest.Conn, sdk.InitializeResult, *App) {
	t.Helper()
	a := newTestApp(t)
	a.wa = f
	for _, m := range seed {
		chat, _ := types.ParseJID(m.ChatJID)
		if err := a.db.UpsertChat(m.ChatJID, chatKind(chat), m.ChatName, m.Timestamp); err != nil {
			t.Fatal(err)
		}
		if err := a.db.UpsertMessage(m); err != nil {
			t.Fatal(err)
		}
	}
	c := sdktest.Start(NewAdapter(a), sdk.WithStateDir(t.TempDir()))
	t.Cleanup(func() { c.Close() })
	res, err := c.Initialize(sdk.InitializeParams{Instance: sdk.InstanceInfo{Key: "k", Name: "wa"}, Cursor: cursor})
	if err != nil {
		t.Fatal(err)
	}
	return c, res, a
}

func waitStatus(t *testing.T, c *sdktest.Conn, want string) sdk.Status {
	t.Helper()
	for {
		m, err := c.WaitNote(sdk.MethodStatus)
		if err != nil {
			t.Fatalf("wait status %s: %v", want, err)
		}
		var st sdk.Status
		if err := json.Unmarshal(m.Params, &st); err != nil {
			t.Fatal(err)
		}
		if st.State == want {
			return st
		}
	}
}

func waitEvent(t *testing.T, c *sdktest.Conn) sdk.Event {
	t.Helper()
	m, err := c.WaitNote(sdk.MethodEvent)
	if err != nil {
		t.Fatal(err)
	}
	var ev sdk.Event
	if err := json.Unmarshal(m.Params, &ev); err != nil {
		t.Fatal(err)
	}
	return ev
}

func live(id string, chat, sender types.JID, ts time.Time, msg *waE2E.Message) *events.Message {
	return &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{Chat: chat, Sender: sender, IsGroup: chat.Server == types.GroupServer},
			ID:            id, Timestamp: ts, PushName: "Sam",
		},
		Message: msg,
	}
}

func TestAdapterEvents(t *testing.T) {
	f := fakewa.New()
	c, res := startAdapter(t, f)
	if res.Account == nil || res.Account.ID != "5511000000000@s.whatsapp.net" || len(res.Features) != 12 {
		t.Fatalf("initialize: %+v", res)
	}
	waitStatus(t, c, sdk.StateConnected)
	var methods sdk.AuthMethodsResult
	if err := c.Call(sdk.MethodAuthMethods, sdk.Empty{}, &methods); err != nil || len(methods.Methods) != 1 || methods.Methods[0].Available {
		t.Fatalf("methods of a linked phone: %+v %v", methods, err)
	}

	ts := time.Date(2026, 9, 28, 8, 0, 0, 0, time.UTC)
	f.Emit(live("M1", peer, peer, ts, &waE2E.Message{Conversation: proto.String("Any news?")}))
	f.Emit(live("M2", peer, peer, ts.Add(time.Second), &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{
		Key: &waCommon.MessageKey{ID: proto.String("M1")}, Text: proto.String("👍"),
	}}))
	// An encrypted reaction that does not decrypt gives no event.
	f.Emit(live("M2b", peer, peer, ts.Add(time.Second), &waE2E.Message{EncReactionMessage: &waE2E.EncReactionMessage{
		TargetMessageKey: &waCommon.MessageKey{ID: proto.String("M1")},
	}}))
	f.Emit(live("M2c", peer, peer, ts.Add(time.Second), &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{
		Key: &waCommon.MessageKey{ID: proto.String("M1")}, Text: proto.String(""),
	}}))
	f.Emit(live("M3", group, peer, ts.Add(2*time.Second), &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
		Caption: proto.String("look"), Mimetype: proto.String("image/png"), DirectPath: proto.String("/d"),
		MediaKey: []byte("k"), FileLength: proto.Uint64(4),
	}}))
	f.Emit(live("M4", types.JID{User: "status", Server: types.BroadcastServer}, peer, ts, &waE2E.Message{Conversation: proto.String("story")}))
	f.Emit(live("M5", peer, peer, ts.Add(3*time.Second), &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text: proto.String("Still waiting"), ContextInfo: &waE2E.ContextInfo{StanzaID: proto.String("M1")},
	}}))
	f.Emit(live("M6", peer, peer, ts.Add(4*time.Second), &waE2E.Message{ButtonsResponseMessage: &waE2E.ButtonsResponseMessage{
		SelectedButtonID: proto.String("b1"), Response: &waE2E.ButtonsResponseMessage_SelectedDisplayText{SelectedDisplayText: "Yes"},
	}}))

	msg := waitEvent(t, c)
	if msg.ID != "M1" || msg.Type != "message" || msg.Text != "Any news?" || msg.Room.ID != peer.String() || msg.Room.Kind != "dm" ||
		msg.Sender.ID != peer.String() || msg.Sender.Self || msg.TS != "2026-09-28T08:00:00.000000Z" {
		t.Fatalf("message: %+v", msg)
	}
	if data := string(msg.Data); data != `{"push_name":"Sam"}` {
		t.Fatalf("message data: %s", data)
	}
	react := waitEvent(t, c)
	if react.Type != "reaction" || !strings.Contains(string(react.Data), `"message_id":"M1"`) ||
		!strings.Contains(string(react.Data), `"message_text":"Any news?"`) {
		t.Fatalf("reaction: %+v %s", react, react.Data)
	}
	if gone := waitEvent(t, c); gone.ID != "M2c" || gone.Type != sdk.EventReactionRemoved || !strings.Contains(string(gone.Data), `"message_id":"M1"`) {
		t.Fatalf("removed reaction: %+v %s", gone, gone.Data)
	}
	img := waitEvent(t, c)
	if img.Room.Kind != "group" || img.Text != "look" || len(img.Attachments) != 1 || img.Attachments[0].Path == "" || img.Attachments[0].Mime != "image/png" {
		t.Fatalf("image: %+v", img)
	}
	if reply := waitEvent(t, c); reply.ID != "M5" || reply.ReplyTo != "M1" || reply.Text != "Still waiting" {
		t.Fatalf("reply: %+v", reply)
	}
	if button := waitEvent(t, c); button.ID != "M6" || button.Text != "Yes" {
		t.Fatalf("button: %+v", button)
	}
	var rep sdk.ReplayResult
	if err := c.Call(sdk.MethodEventsReplay, sdk.ReplayParams{After: "M3", Limit: 10}, &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Events) != 2 || rep.Events[0].ID != "M5" || rep.Events[0].ReplyTo != "M1" || rep.Events[1].Text != "Yes" {
		t.Fatalf("stored reply: %+v", rep.Events)
	}

	f.Emit(&events.LoggedOut{})
	if st := waitStatus(t, c, sdk.StateAuthRequired); st.Reason != sdk.ReasonRevoked {
		t.Fatalf("logged out: %+v", st)
	}
}

func TestAdapterRequests(t *testing.T) {
	f := fakewa.New()
	c, _ := startAdapter(t, f)
	waitStatus(t, c, sdk.StateConnected)
	ts := time.Date(2026, 9, 28, 8, 0, 0, 0, time.UTC)
	for i, id := range []string{"H1", "H2", "H3"} {
		f.Emit(live(id, peer, peer, ts.Add(time.Duration(i)*time.Second), &waE2E.Message{Conversation: proto.String("m" + id)}))
		waitEvent(t, c)
	}

	var sent sdk.SendResult
	if err := c.Call(sdk.MethodMessagesSend, sdk.SendParams{Room: peer.String(), Text: "Hi", Format: "text", ReplyTo: "H2", Key: "k1"}, &sent); err != nil {
		t.Fatal(err)
	}
	quoted := f.Sent()[0].GetExtendedTextMessage().GetContextInfo()
	if sent.MessageID != "S1" || quoted.GetStanzaID() != "H2" || quoted.GetParticipant() != peer.String() {
		t.Fatalf("send: %+v %v", sent, quoted)
	}

	if err := c.Call(sdk.MethodTyping, sdk.TypingParams{Room: peer.String()}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(sdk.MethodMessagesSeen, sdk.SeenParams{Room: peer.String(), MessageID: "H3"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(sdk.MethodReactionsAdd, sdk.ReactionParams{Room: peer.String(), MessageID: "H3", Emoji: "👍"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(sdk.MethodReactionsRemove, sdk.ReactionParams{Room: peer.String(), MessageID: "H3", Emoji: "👍"}, nil); err != nil {
		t.Fatal(err)
	}
	if typing, reads, reactions := f.Typing(), f.Reads(), f.Reactions(); len(typing) != 1 || reads[0] != peer.String()+"|"+peer.String()+"|H3" || reactions[0] != peer.String()+"|"+peer.String()+"|H3|👍" || reactions[1] != peer.String()+"|"+peer.String()+"|H3|" {
		t.Fatalf("typing %v reads %v reactions %v", typing, reads, reactions)
	}

	var page sdk.EventPage
	if err := c.Call(sdk.MethodMessagesHistory, sdk.HistoryQuery{Room: peer.String(), Before: "S1", Limit: 2}, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Events) != 2 || page.Events[0].ID != "H2" || page.Events[1].ID != "H3" || page.Next != "H2" {
		t.Fatalf("history: %+v", page)
	}

	var rep sdk.ReplayResult
	if err := c.Call(sdk.MethodEventsReplay, sdk.ReplayParams{After: "H1", Limit: 10}, &rep); err != nil {
		t.Fatal(err)
	}
	if !rep.Complete || len(rep.Events) != 3 || rep.Events[0].ID != "H2" || rep.Events[2].ID != "S1" || !rep.Events[2].Sender.Self || rep.Events[2].ReplyTo != "H2" {
		t.Fatalf("replay: %+v", rep)
	}
	if err := c.Call(sdk.MethodEventsReplay, sdk.ReplayParams{After: "gone", Limit: 10}, &rep); err != nil || rep.Complete {
		t.Fatalf("replay gone: %+v %v", rep, err)
	}

	var rooms sdk.RoomPage
	if err := c.Call(sdk.MethodRoomsList, sdk.RoomQuery{Limit: 10}, &rooms); err != nil {
		t.Fatal(err)
	}
	if len(rooms.Rooms) != 1 || rooms.Rooms[0].ID != peer.String() || rooms.Rooms[0].Kind != "dm" {
		t.Fatalf("rooms: %+v", rooms)
	}
	var opened sdk.RoomResult
	if err := c.Call(sdk.MethodRoomsOpen, sdk.RoomOpenParams{User: "+55 11 988887777"}, &opened); err != nil {
		t.Fatal(err)
	}
	if opened.Room.ID != "5511988887777@s.whatsapp.net" {
		t.Fatalf("open: %+v", opened)
	}
	lid := types.JID{User: "140252375167040", Server: types.HiddenUserServer}
	f.AddLID(lid, peer)
	for user, want := range map[string]string{
		"140252375167040:25@lid": peer.String(),
		"140252375167099@lid":    "140252375167099@lid",
	} {
		if err := c.Call(sdk.MethodRoomsOpen, sdk.RoomOpenParams{User: user}, &opened); err != nil || opened.Room.ID != want {
			t.Fatalf("open %s: %+v %v", user, opened, err)
		}
	}
	if err := c.Call(sdk.MethodRoomsOpen, sdk.RoomOpenParams{User: group.String()}, &opened); sdk.CodeOf(err) != sdk.CodeInvalid {
		t.Fatalf("open group: %v", err)
	}

	err := c.Call(sdk.MethodMessagesSeen, sdk.SeenParams{Room: peer.String(), MessageID: "nope"}, nil)
	if sdk.CodeOf(err) != sdk.CodeNotFound {
		t.Fatalf("seen unknown: %v", err)
	}
}

func TestAdapterLogin(t *testing.T) {
	f := fakewa.New()
	f.SetAuthed(false)
	c, res := startAdapter(t, f)
	if res.Account != nil {
		t.Fatalf("account before login: %+v", res.Account)
	}
	waitStatus(t, c, sdk.StateAuthRequired)

	var methods sdk.AuthMethodsResult
	if err := c.Call(sdk.MethodAuthMethods, sdk.Empty{}, &methods); err != nil || len(methods.Methods) != 1 || !methods.Methods[0].Available || methods.Methods[0].Type != sdk.LoginPhone {
		t.Fatalf("methods: %+v %v", methods, err)
	}
	var begin sdk.AuthBeginResult
	if err := c.Call(sdk.MethodAuthBegin, sdk.AuthBeginParams{Method: LoginQR}, &begin); err != nil {
		t.Fatal(err)
	}
	if begin.Step.Kind != "qr" || begin.Step.Data != "qr-code-1" || begin.Step.ExpiresAt == "" {
		t.Fatalf("begin: %+v", begin)
	}
	done, err := c.WaitNote(sdk.MethodAuthDone)
	if err != nil || !strings.Contains(string(done.Params), `"ok":true`) {
		t.Fatalf("done: %s %v", done.Params, err)
	}
	waitStatus(t, c, sdk.StateConnected)

	if err := c.Call(sdk.MethodAuthLogout, sdk.Empty{}, nil); err != nil {
		t.Fatal(err)
	}
	if st := waitStatus(t, c, sdk.StateAuthRequired); st.Reason != sdk.ReasonLoggedOut {
		t.Fatalf("logout: %+v", st)
	}
}

func TestAdapterGroupMentions(t *testing.T) {
	f := fakewa.New()
	lid := types.JID{User: "19503530426554", Server: types.HiddenUserServer}
	pn := types.JID{User: "33612345678", Server: types.DefaultUserServer}
	f.AddLID(lid, pn)
	f.AddContact(pn, types.ContactInfo{Found: true, FullName: "Pierre-Yves Brunet"})
	c, _ := startAdapter(t, f)
	waitStatus(t, c, sdk.StateConnected)

	ts := time.Date(2026, 9, 28, 8, 0, 0, 0, time.UTC)
	f.Emit(live("G0", group, peer, ts, &waE2E.Message{Conversation: proto.String("Hello all")}))
	waitEvent(t, c)
	f.Emit(live("G1", group, peer, ts.Add(time.Second), &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text:        proto.String("@19503530426554 do we have it?"),
		ContextInfo: &waE2E.ContextInfo{MentionedJID: []string{lid.String()}},
	}}))

	const wantText = "@Pierre-Yves Brunet do we have it?"
	wantMentions := []wa.Mention{{ID: pn.String(), Name: "Pierre-Yves Brunet"}}
	check := func(what string, ev sdk.Event, pushName string) {
		t.Helper()
		var data messageData
		if err := json.Unmarshal(ev.Data, &data); err != nil {
			t.Fatalf("%s data: %s %v", what, ev.Data, err)
		}
		if ev.ID != "G1" || ev.Text != wantText || data.PushName != pushName || !reflect.DeepEqual(data.Mentions, wantMentions) {
			t.Fatalf("%s: %+v %s", what, ev, ev.Data)
		}
		if !strings.Contains(string(ev.Data), `"me":false`) {
			t.Fatalf("%s data has no me field: %s", what, ev.Data)
		}
	}
	check("live", waitEvent(t, c), "Sam")

	var rep sdk.ReplayResult
	if err := c.Call(sdk.MethodEventsReplay, sdk.ReplayParams{After: "G0", Limit: 10}, &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Events) != 1 {
		t.Fatalf("replay: %+v", rep.Events)
	}
	check("replay", rep.Events[0], "")
}

func histMsg(id string, chat, sender types.JID, fromMe bool, ts time.Time, msg *waE2E.Message) *waHistorySync.HistorySyncMsg {
	key := &waCommon.MessageKey{RemoteJID: proto.String(chat.String()), FromMe: proto.Bool(fromMe), ID: proto.String(id)}
	if !sender.IsEmpty() {
		key.Participant = proto.String(sender.String())
	}
	return &waHistorySync.HistorySyncMsg{Message: &waWeb.WebMessageInfo{
		Key: key, MessageTimestamp: proto.Uint64(uint64(ts.Unix())), Message: msg,
	}}
}

func history(conv map[types.JID][]*waHistorySync.HistorySyncMsg) *events.HistorySync {
	h := &waHistorySync.HistorySync{SyncType: waHistorySync.HistorySync_RECENT.Enum()}
	for chat, msgs := range conv {
		h.Conversations = append(h.Conversations, &waHistorySync.Conversation{ID: proto.String(chat.String()), Messages: msgs})
	}
	return &events.HistorySync{Data: h}
}

func text(s string) *waE2E.Message { return &waE2E.Message{Conversation: proto.String(s)} }

var (
	t0       = time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	emmaLID  = types.JID{User: "6172086137084", Server: types.HiddenUserServer}
	emmaPN   = types.JID{User: "5519971633816", Server: types.DefaultUserServer}
	seedM0   = store.UpsertMessageParams{ChatJID: peer.String(), MsgID: "M0", SenderJID: peer.String(), Timestamp: t0, Text: "old"}
	sentinel = func(f *fakewa.Client, ts time.Time) { f.Emit(live("SENTINEL", peer, peer, ts, text("sentinel"))) }
)

func waitIDs(t *testing.T, c *sdktest.Conn, want ...string) []sdk.Event {
	t.Helper()
	var out []sdk.Event
	for i, id := range want {
		ev := waitEvent(t, c)
		if ev.ID != id {
			t.Fatalf("event %d: got %s, want %s", i, ev.ID, id)
		}
		out = append(out, ev)
	}
	return out
}

func TestAdapterCatchUpAfterLogin(t *testing.T) {
	f := fakewa.New()
	f.SetAuthed(false)
	f.AddLID(emmaLID, emmaPN)
	f.AddContact(emmaLID, types.ContactInfo{Found: true, PushName: "Emma L."})
	status := types.JID{User: "status", Server: types.BroadcastServer}
	news := types.JID{User: "120363111", Server: types.NewsletterServer}
	f.SetConnectEvents(
		live("L1", peer, peer, t0.Add(3*time.Hour), text("live")),
		history(map[types.JID][]*waHistorySync.HistorySyncMsg{
			emmaLID: {
				histMsg("OLD", emmaLID, types.JID{}, false, t0.Add(-time.Hour), text("old")),
				histMsg("A1", emmaLID, types.JID{}, false, t0.Add(time.Hour), text("missed")),
				histMsg("A2", emmaLID, types.JID{}, true, t0.Add(2*time.Hour), text("my answer")),
				histMsg("REACT", emmaLID, types.JID{}, false, t0.Add(2*time.Hour), &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{
					Key: &waCommon.MessageKey{ID: proto.String("A1")}, Text: proto.String("👍"),
				}}),
				histMsg("EMPTY", emmaLID, types.JID{}, false, t0.Add(2*time.Hour), &waE2E.Message{}),
			},
			status: {histMsg("ST", status, emmaLID, false, t0.Add(time.Hour), text("story"))},
			news:   {histMsg("NW", news, types.JID{}, false, t0.Add(time.Hour), text("news"))},
		}),
	)
	c, _, _ := startAdapterAt(t, f, "M0", seedM0)
	waitStatus(t, c, sdk.StateAuthRequired)
	if err := c.Call(sdk.MethodAuthBegin, sdk.AuthBeginParams{Method: LoginQR}, nil); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, c, sdk.StateConnected)
	sentinel(f, t0.Add(4*time.Hour))

	evs := waitIDs(t, c, "L1", "A1", "A2", "SENTINEL")
	if a1 := evs[1]; a1.Sender.ID != emmaPN.String() || a1.Sender.Name != "Emma L." || a1.Room.ID != emmaLID.String() || a1.Text != "missed" {
		t.Fatalf("A1: %+v %+v %+v", a1, a1.Sender, a1.Room)
	}
	if a2 := evs[2]; !a2.Sender.Self {
		t.Fatalf("A2: %+v", a2.Sender)
	}
}

func TestAdapterCatchUpFirstLogin(t *testing.T) {
	for _, cursor := range []string{"", "gone"} {
		t.Run("cursor="+cursor, func(t *testing.T) {
			f := fakewa.New()
			f.SetAuthed(false)
			f.SetConnectEvents(history(map[types.JID][]*waHistorySync.HistorySyncMsg{
				peer: {histMsg("N1", peer, peer, false, t0.Add(time.Hour), text("new"))},
			}))
			c, _, _ := startAdapterAt(t, f, cursor)
			waitStatus(t, c, sdk.StateAuthRequired)
			if err := c.Call(sdk.MethodAuthBegin, sdk.AuthBeginParams{Method: LoginQR}, nil); err != nil {
				t.Fatal(err)
			}
			waitStatus(t, c, sdk.StateConnected)
			sentinel(f, t0.Add(2*time.Hour))
			waitIDs(t, c, "SENTINEL")
		})
	}
}

func TestAdapterCatchUpWhileConnected(t *testing.T) {
	f := fakewa.New()
	c, _, _ := startAdapterAt(t, f, "M0", seedM0)
	waitStatus(t, c, sdk.StateConnected)
	f.Emit(live("L1", peer, peer, t0.Add(2*time.Hour), text("live")))
	waitIDs(t, c, "L1")
	f.Emit(history(map[types.JID][]*waHistorySync.HistorySyncMsg{peer: {
		histMsg("B1", peer, peer, false, t0.Add(time.Hour), text("before the mark")),
		histMsg("B2", peer, peer, false, t0.Add(3*time.Hour), text("after the mark")),
	}}))
	sentinel(f, t0.Add(4*time.Hour))
	waitIDs(t, c, "B2", "SENTINEL")
}

func TestAdapterCatchUpOnDemand(t *testing.T) {
	f := fakewa.New()
	c, _, _ := startAdapterAt(t, f, "M0", seedM0)
	waitStatus(t, c, sdk.StateConnected)
	h := history(map[types.JID][]*waHistorySync.HistorySyncMsg{peer: {
		histMsg("B1", peer, peer, false, t0.Add(time.Hour), text("new")),
	}})
	h.Data.SyncType = waHistorySync.HistorySync_ON_DEMAND.Enum()
	f.Emit(h)
	sentinel(f, t0.Add(2*time.Hour))
	waitIDs(t, c, "SENTINEL")
}

func TestAdapterCatchUpLimit(t *testing.T) {
	f := fakewa.New()
	c, _, _ := startAdapterAt(t, f, "M0", seedM0)
	waitStatus(t, c, sdk.StateConnected)
	var msgs []*waHistorySync.HistorySyncMsg
	var want []string
	for i := 1; i <= catchUpLimit+1; i++ {
		id := fmt.Sprintf("B%04d", i)
		msgs = append(msgs, histMsg(id, peer, peer, false, t0.Add(time.Duration(i)*time.Second), text(id)))
		if i > 1 {
			want = append(want, id)
		}
	}
	f.Emit(history(map[types.JID][]*waHistorySync.HistorySyncMsg{peer: msgs}))
	sentinel(f, t0.Add(time.Hour))
	waitIDs(t, c, append(want, "SENTINEL")...)
}

func TestAdapterStoredSender(t *testing.T) {
	f := fakewa.New()
	lid2 := types.JID{User: "200000000000002", Server: types.HiddenUserServer}
	pn1 := types.JID{User: "5511900000001", Server: types.DefaultUserServer}
	f.AddLID(emmaLID, pn1)
	f.AddContact(pn1, types.ContactInfo{Found: true, FullName: "Ana Lima"})
	status := types.JID{User: "status", Server: types.BroadcastServer}
	row := func(id string, chat types.JID, sender string, fromMe bool, n int) store.UpsertMessageParams {
		return store.UpsertMessageParams{ChatJID: chat.String(), MsgID: id, SenderJID: sender, FromMe: fromMe, Timestamp: t0.Add(time.Duration(n) * time.Second), Text: "t" + id}
	}
	c, _, _ := startAdapterAt(t, f, "M0", seedM0,
		row("S1", emmaLID, emmaLID.String(), false, 1),
		row("S2", lid2, lid2.String(), false, 2),
		row("S3", peer, "5511777777777:3@s.whatsapp.net", false, 3),
		row("S4", peer, "", true, 4),
		row("S5", status, peer.String(), false, 5),
	)
	waitStatus(t, c, sdk.StateConnected)

	check := func(what string, byID map[string]sdk.Event) {
		t.Helper()
		if s := byID["S1"]; s.Sender.ID != pn1.String() || s.Sender.Name != "Ana Lima" || s.Room.ID != emmaLID.String() || s.Room.Name != "Ana Lima" {
			t.Fatalf("%s S1: %+v %+v", what, s.Sender, s.Room)
		}
		if s := byID["S2"]; s.Sender.ID != lid2.String() || s.Sender.Name != "" {
			t.Fatalf("%s S2: %+v", what, s.Sender)
		}
		if s := byID["S3"]; s.Sender.ID != "5511777777777@s.whatsapp.net" {
			t.Fatalf("%s S3: %+v", what, s.Sender)
		}
		if s := byID["S4"]; s.Sender.ID != "5511000000000@s.whatsapp.net" || !s.Sender.Self {
			t.Fatalf("%s S4: %+v", what, s.Sender)
		}
	}

	var rep sdk.ReplayResult
	if err := c.Call(sdk.MethodEventsReplay, sdk.ReplayParams{After: "M0", Limit: 10}, &rep); err != nil {
		t.Fatal(err)
	}
	byID := map[string]sdk.Event{}
	for _, ev := range rep.Events {
		byID[ev.ID] = ev
	}
	if _, ok := byID["S5"]; ok || len(byID) != 4 {
		t.Fatalf("replay events: %+v", rep.Events)
	}
	check("replay", byID)

	byID = map[string]sdk.Event{}
	for _, room := range []types.JID{emmaLID, lid2, peer} {
		var page sdk.EventPage
		if err := c.Call(sdk.MethodMessagesHistory, sdk.HistoryQuery{Room: room.String(), Limit: 10}, &page); err != nil {
			t.Fatal(err)
		}
		for _, ev := range page.Events {
			byID[ev.ID] = ev
		}
	}
	delete(byID, "M0")
	check("history", byID)
}

// TestAdapterRoomMembers proves the members of a room: the phone JIDs of
// the other people of a group, the peer of a direct chat, and the phone JID
// of a LID participant. A join updates the members of the next read.
func TestAdapterRoomMembers(t *testing.T) {
	f := fakewa.New()
	brunoLID := types.JID{User: "300000000000003", Server: types.HiddenUserServer}
	f.AddLID(brunoLID, fakewa.Bruno)
	f.AddGroup(&types.GroupInfo{JID: group, GroupName: types.GroupName{Name: "Family"},
		Participants: []types.GroupParticipant{{JID: fakewa.Me}, {JID: fakewa.Ana}, {JID: brunoLID}}})
	c, _, a := startAdapterAt(t, f, "")
	waitStatus(t, c, sdk.StateConnected)
	members := []string{fakewa.Ana.String(), fakewa.Bruno.String()}

	f.Emit(live("R1", group, fakewa.Ana, t0, text("hi all")))
	if ev := waitEvent(t, c); ev.Room == nil || !reflect.DeepEqual(ev.Room.Members, members) {
		t.Fatalf("group event room %+v, want members %v", ev.Room, members)
	}
	f.Emit(live("R2", peer, peer, t0.Add(time.Second), text("hello")))
	if ev := waitEvent(t, c); ev.Room == nil || !reflect.DeepEqual(ev.Room.Members, []string{peer.String()}) {
		t.Fatalf("direct event room %+v, want [%s]", ev.Room, peer)
	}
	getRoom := func(jid types.JID) sdk.Room {
		t.Helper()
		var res sdk.RoomResult
		if err := c.Call(sdk.MethodRoomsGet, sdk.RoomParams{Room: jid.String()}, &res); err != nil {
			t.Fatal(err)
		}
		return res.Room
	}
	if r := getRoom(group); !reflect.DeepEqual(r.Members, members) {
		t.Fatalf("rooms/get group %+v", r)
	}
	var rep sdk.ReplayResult
	if err := c.Call(sdk.MethodEventsReplay, sdk.ReplayParams{After: "R1", Limit: 10}, &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Events) != 1 || !reflect.DeepEqual(rep.Events[0].Room.Members, []string{peer.String()}) {
		t.Fatalf("replay %+v", rep.Events)
	}
	if got := a.roomMembers(t.Context(), emmaLID); !reflect.DeepEqual(got, []string{emmaLID.String()}) {
		t.Fatalf("direct chat with an unknown LID: %v", got)
	}

	carla := types.JID{User: "5511911110003", Server: types.DefaultUserServer}
	f.AddGroup(&types.GroupInfo{JID: group, GroupName: types.GroupName{Name: "Family"},
		Participants: []types.GroupParticipant{{JID: fakewa.Me}, {JID: fakewa.Ana}, {JID: brunoLID}, {JID: carla}}})
	f.Emit(&events.GroupInfo{JID: group, Join: []types.JID{carla}})
	want := []string{fakewa.Ana.String(), fakewa.Bruno.String(), carla.String()}
	deadline := time.Now().Add(5 * time.Second)
	for r := getRoom(group); !reflect.DeepEqual(r.Members, want); r = getRoom(group) {
		if time.Now().After(deadline) {
			t.Fatalf("members after a join %v, want %v", r.Members, want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
