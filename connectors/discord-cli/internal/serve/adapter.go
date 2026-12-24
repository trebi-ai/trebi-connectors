// Package serve is the trebi-connector/1 adapter of discord-cli. The
// gateway gives the events; the REST API serves the requests.
package serve

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/trebi-ai/trebi-connectors/connectors/discord-cli/internal/client"
	"github.com/trebi-ai/trebi-connectors/connectors/discord-cli/internal/config"
	"github.com/trebi-ai/trebi-connectors/sdk"
)

// Discord error codes and limits that the adapter reads.
const (
	codeUnknownChannel = 10003
	codeThreadExists   = 160004
	maxThreadName      = 100
)

// Discord channel types.
const (
	typeText         = 0
	typeDM           = 1
	typeGroupDM      = 3
	typeAnnouncement = 5
	typeNewsThread   = 10
	typePublicThread = 11
	typePrivThread   = 12
)

// Name is the adapter name in initialize.
const Name = "discord-cli"

// SeenEmoji is the reaction that marks a message as seen.
const SeenEmoji = "👀"

// dmFile keeps the DM rooms: a bot cannot list its DMs through REST.
const dmFile = "discord-dms.json"

// maxAttachment bounds one file that the adapter reads or downloads (the
// Discord limit without boost).
const maxAttachment = 25 << 20

// Events, Features, and Limits are what the adapter and its sandbox declare.
var (
	Events   = []sdk.EventDecl{{Type: "message"}, {Type: "reaction"}, {Type: sdk.EventReactionRemoved}}
	Features = []string{
		sdk.FeatureRoomsList, sdk.FeatureRoomsOpen, sdk.FeatureThreads, sdk.FeatureThreadsCreate,
		sdk.FeatureThreadsArchive, sdk.FeatureHistory, sdk.FeatureReplay, sdk.FeatureTyping, sdk.FeatureSeen,
		sdk.FeatureReactions, sdk.FeatureReactionsRemove, sdk.FeatureEdit, sdk.FeatureAttachmentsIn,
		sdk.FeatureAttachmentsOut, sdk.FeatureAttachmentsGet, sdk.FeatureReplies,
	}
	Limits = sdk.Limits{MaxText: 2000, Formats: []string{sdk.FormatMarkdown}}
)

// Adapter serves one bot token.
type Adapter struct {
	rest     *client.Client
	version  string
	stateDir string
	cacheDir string // attachments/get writes the files here
	dialURL  string // gateway URL override for tests
	fetch    *http.Client

	mu       sync.Mutex
	self     *client.User
	revoked  bool
	guilds   map[string]string // id → name
	channels map[string]client.Channel
	dms      []sdk.Room
	msgChan  map[string]string // message id → channel id, for edit, seen, and reactions in threads
	msgOrder []string
}

var (
	_ sdk.Runner           = (*Adapter)(nil)
	_ sdk.StatusReporter   = (*Adapter)(nil)
	_ sdk.Sender           = (*Adapter)(nil)
	_ sdk.RoomLister       = (*Adapter)(nil)
	_ sdk.RoomGetter       = (*Adapter)(nil)
	_ sdk.RoomOpener       = (*Adapter)(nil)
	_ sdk.ThreadLister     = (*Adapter)(nil)
	_ sdk.ThreadCreator    = (*Adapter)(nil)
	_ sdk.ThreadArchiver   = (*Adapter)(nil)
	_ sdk.Historian        = (*Adapter)(nil)
	_ sdk.Replayer         = (*Adapter)(nil)
	_ sdk.Typer            = (*Adapter)(nil)
	_ sdk.Seer             = (*Adapter)(nil)
	_ sdk.Reactor          = (*Adapter)(nil)
	_ sdk.Editor           = (*Adapter)(nil)
	_ sdk.AttachmentGetter = (*Adapter)(nil)
)

// Option changes the adapter.
type Option func(*Adapter)

// WithGatewayURL replaces the Discord gateway URL (the sandbox fake).
func WithGatewayURL(u string) Option { return func(a *Adapter) { a.dialURL = u } }

// WithCacheDir sets the folder for the files of attachments/get.
func WithCacheDir(dir string) Option { return func(a *Adapter) { a.cacheDir = dir } }

// New builds the adapter. stateDir keeps the DM rooms; empty keeps them in
// memory. The client gets NoRetry, so a 429 goes to the daemon. A client
// with no token makes Initialize report the missing input.
func New(rest *client.Client, version, stateDir string, opts ...Option) (*Adapter, error) {
	rest.NoRetry = true
	a := &Adapter{
		rest: rest, version: version, stateDir: stateDir,
		fetch:    &http.Client{Timeout: 20 * time.Second},
		guilds:   map[string]string{},
		channels: map[string]client.Channel{},
		msgChan:  map[string]string{},
	}
	for _, o := range opts {
		o(a)
	}
	if stateDir == "" {
		return a, nil
	}
	data, err := os.ReadFile(filepath.Join(stateDir, dmFile))
	if errors.Is(err, os.ErrNotExist) {
		return a, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read dm rooms: %w", err)
	}
	if err := json.Unmarshal(data, &a.dms); err != nil {
		return nil, fmt.Errorf("parse dm rooms: %w", err)
	}
	return a, nil
}

// Initialize checks the token. A rejected token is not an error: the
// status reports auth_required with reason revoked.
func (a *Adapter) Initialize(ctx context.Context, _ sdk.InitializeParams) (sdk.InitializeResult, error) {
	res := sdk.InitializeResult{
		Adapter:  sdk.AdapterInfo{Name: Name, Version: a.version},
		Events:   Events,
		Features: Features,
		Limits:   Limits,
	}
	if a.rest.Token == "" {
		return res, sdk.MissingInput{Name: config.EnvToken, Label: config.TokenLabel}
	}
	var me client.User
	err := a.rest.DoJSON(ctx, "GET", "/users/@me", nil, &me)
	var apiErr *client.APIError
	switch {
	case errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized:
		a.mu.Lock()
		a.revoked = true
		a.mu.Unlock()
		return res, nil
	case err != nil:
		return res, a.wrap(err)
	}
	a.mu.Lock()
	a.self = &me
	a.mu.Unlock()
	res.Account = account(me)
	return res, nil
}

// AuthStatus is connected, or auth_required when Discord rejects the token.
func (a *Adapter) AuthStatus(context.Context) (sdk.AuthState, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.revoked || a.self == nil {
		return sdk.AuthState{State: sdk.StateAuthRequired, Reason: sdk.ReasonRevoked}, nil
	}
	return sdk.AuthState{State: sdk.StateConnected, Account: account(*a.self)}, nil
}

// Send posts a message to the thread, or else to the room. A thread id
// that is the id of a room message has no channel yet: the adapter starts
// the thread on that message and posts again.
func (a *Adapter) Send(ctx context.Context, m sdk.SendParams) (sdk.SendResult, error) {
	if err := cmp.Or(checkID("room", m.Room), checkID("thread", m.Thread)); err != nil {
		return sdk.SendResult{}, err
	}
	target := cmp.Or(m.Thread, m.Room)
	body := map[string]any{"content": m.Text}
	if m.ReplyTo != "" {
		body["message_reference"] = map[string]any{"message_id": m.ReplyTo, "fail_if_not_exists": false}
	}
	var post func() (client.Message, error)
	if len(m.Attachments) == 0 {
		post = func() (msg client.Message, err error) {
			err = a.rest.DoJSON(ctx, "POST", "/channels/"+target+"/messages", body, &msg)
			return msg, err
		}
	} else {
		files := make([]client.FileUpload, 0, len(m.Attachments))
		for _, at := range m.Attachments {
			f, err := a.load(ctx, at)
			if err != nil {
				return sdk.SendResult{}, err
			}
			files = append(files, f)
		}
		payload, err := json.Marshal(body)
		if err != nil {
			return sdk.SendResult{}, err
		}
		post = func() (client.Message, error) {
			sent, err := a.rest.Upload(ctx, "/channels/"+target+"/messages", map[string]string{"payload_json": string(payload)}, files)
			if err != nil {
				return client.Message{}, err
			}
			return *sent, nil
		}
	}
	msg, err := post()
	var e *client.APIError
	if errors.As(err, &e) && e.Status == http.StatusNotFound && e.Code == codeUnknownChannel && m.Thread != "" && m.Room != "" && m.Thread != m.Room {
		if err = a.threadFromMessage(ctx, m.Room, m.Thread, m.Text); err != nil {
			return sdk.SendResult{}, err
		}
		msg, err = post()
	}
	if err != nil {
		return sdk.SendResult{}, a.wrap(err)
	}
	a.remember(msg.ID, target)
	return sdk.SendResult{MessageID: msg.ID, Thread: m.Thread}, nil
}

// threadFromMessage starts a thread on a room message, named from its
// first line or else from text. A thread that exists already is success.
func (a *Adapter) threadFromMessage(ctx context.Context, room, message, text string) error {
	notFound := sdk.NotFound("This thread does not exist in the room")
	var starter client.Message
	if err := a.rest.DoJSON(ctx, "GET", "/channels/"+room+"/messages/"+message, nil, &starter); err != nil {
		if isStatus(err, http.StatusNotFound) {
			return notFound
		}
		return a.wrap(err)
	}
	name := threadName(cmp.Or(starter.Content, text))
	err := a.rest.DoJSON(ctx, "POST", "/channels/"+room+"/messages/"+message+"/threads", map[string]any{"name": name}, nil)
	var e *client.APIError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &e) && e.Status == http.StatusBadRequest && e.Code == codeThreadExists:
		return nil
	case isStatus(err, http.StatusNotFound):
		return notFound
	}
	return a.wrap(err)
}

func isStatus(err error, status int) bool {
	var e *client.APIError
	return errors.As(err, &e) && e.Status == status
}

// threadName takes the first line of s, cut at 100 runes on a word
// boundary. The fallback is "Thread".
func threadName(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	line = strings.TrimSpace(line)
	if r := []rune(line); len(r) > maxThreadName {
		cut := string(r[:maxThreadName])
		if !unicode.IsSpace(r[maxThreadName]) {
			if i := strings.LastIndexFunc(cut, unicode.IsSpace); i > 0 {
				cut = cut[:i]
			}
		}
		line = strings.TrimSpace(cut)
	}
	return cmp.Or(line, "Thread")
}

// load reads an outbound attachment from its path or its URL.
func (a *Adapter) load(ctx context.Context, at sdk.Attachment) (client.FileUpload, error) {
	name := at.Name
	switch {
	case at.Path != "":
		data, err := os.ReadFile(at.Path)
		if err != nil {
			return client.FileUpload{}, sdk.Invalid("attachment: " + err.Error())
		}
		return client.FileUpload{Filename: cmp.Or(name, filepath.Base(at.Path)), Data: data}, nil
	case at.URL != "":
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, at.URL, nil)
		if err != nil {
			return client.FileUpload{}, sdk.Invalid("attachment: " + err.Error())
		}
		resp, err := a.fetch.Do(req)
		if err != nil {
			return client.FileUpload{}, err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return client.FileUpload{}, sdk.Permanent(fmt.Sprintf("attachment: GET %s: %s", at.URL, resp.Status))
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxAttachment+1))
		if err != nil {
			return client.FileUpload{}, err
		}
		if len(data) > maxAttachment {
			return client.FileUpload{}, sdk.Invalid("attachment is larger than 25 MiB")
		}
		if name == "" {
			u, _ := url.Parse(at.URL) //nolint:errcheck // the request parsed it already
			name = cmp.Or(filepath.Base(u.Path), "file")
		}
		return client.FileUpload{Filename: name, Data: data}, nil
	}
	return client.FileUpload{}, sdk.Invalid("attachment needs a path or a url")
}

// Edit changes the text of a message the bot sent.
func (a *Adapter) Edit(ctx context.Context, p sdk.EditParams) error {
	path := "/channels/" + a.channelOf(p.MessageID, p.Room) + "/messages/" + p.MessageID
	return a.wrap(a.rest.DoJSON(ctx, "PATCH", path, map[string]any{"content": p.Text}, nil))
}

// History reads the messages before q.Before, oldest first.
func (a *Adapter) History(ctx context.Context, q sdk.HistoryQuery) (sdk.EventPage, error) {
	limit := min(max(q.Limit, 1), 100)
	if q.Limit == 0 {
		limit = 50
	}
	v := url.Values{"limit": {strconv.Itoa(limit)}}
	if q.Before != "" {
		v.Set("before", q.Before)
	}
	var msgs []client.Message
	if err := a.rest.DoJSON(ctx, "GET", "/channels/"+cmp.Or(q.Thread, q.Room)+"/messages?"+v.Encode(), nil, &msgs); err != nil {
		return sdk.EventPage{}, a.wrap(err)
	}
	slices.Reverse(msgs)
	page := sdk.EventPage{Events: make([]sdk.Event, 0, len(msgs))}
	for _, m := range msgs {
		page.Events = append(page.Events, a.messageEvent(ctx, m, nil))
	}
	if len(msgs) == limit {
		page.Next = msgs[0].ID
	}
	return page, nil
}

// Replay reads the messages after the cursor from every channel, active
// thread, and known DM with newer activity. Reactions do not replay.
func (a *Adapter) Replay(ctx context.Context, after string, limit int) ([]sdk.Event, bool, error) {
	cursor, ok := snowflake(after)
	if !ok {
		return nil, false, nil
	}
	if limit <= 0 {
		limit = 500
	}
	chans, err := a.activeSince(ctx, cursor)
	if err != nil {
		return nil, false, err
	}
	var msgs []client.Message
	for _, ch := range chans {
		from := strconv.FormatUint(cursor, 10)
		for len(msgs) < limit*2 {
			var page []client.Message
			if err := a.rest.DoJSON(ctx, "GET", "/channels/"+ch+"/messages?limit=100&after="+from, nil, &page); err != nil {
				return nil, false, a.wrap(err)
			}
			msgs = append(msgs, page...)
			if len(page) < 100 {
				break
			}
			from = slices.MaxFunc(page, bySnowflake).ID
		}
	}
	slices.SortFunc(msgs, bySnowflake)
	if len(msgs) > limit {
		msgs = msgs[:limit]
	}
	out := make([]sdk.Event, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, a.messageEvent(ctx, m, nil))
	}
	return out, true, nil
}

// activeSince lists the channel ids with a last message after cursor.
func (a *Adapter) activeSince(ctx context.Context, cursor uint64) ([]string, error) {
	var out []string
	newer := func(ch client.Channel) bool {
		id, ok := snowflake(ch.LastMessageID)
		return ok && id > cursor
	}
	guilds, err := a.guildList(ctx)
	if err != nil {
		return nil, err
	}
	for _, g := range guilds {
		chans, err := a.guildChannels(ctx, g.ID)
		if err != nil {
			return nil, err
		}
		for _, ch := range chans {
			if (ch.Type == typeText || ch.Type == typeAnnouncement) && newer(ch) {
				out = append(out, ch.ID)
			}
		}
		var active client.ActiveThreadsResponse
		if err := a.rest.DoJSON(ctx, "GET", "/guilds/"+g.ID+"/threads/active", nil, &active); err != nil {
			return nil, a.wrap(err)
		}
		for _, th := range active.Threads {
			a.cache(th)
			if newer(th) {
				out = append(out, th.ID)
			}
		}
	}
	a.mu.Lock()
	dms := slices.Clone(a.dms)
	a.mu.Unlock()
	for _, dm := range dms {
		var ch client.Channel // not from the cache: its last_message_id is old
		if err := a.rest.DoJSON(ctx, "GET", "/channels/"+dm.ID, nil, &ch); err != nil {
			continue
		}
		a.cache(ch)
		if newer(ch) {
			out = append(out, ch.ID)
		}
	}
	return out, nil
}

// ListRooms lists the text channels of every guild and the known DMs. The
// cursor is an offset.
func (a *Adapter) ListRooms(ctx context.Context, q sdk.RoomQuery) (sdk.RoomPage, error) {
	var rooms []sdk.Room
	if q.Kind == "" || q.Kind == sdk.RoomChannel {
		guilds, err := a.guildList(ctx)
		if err != nil {
			return sdk.RoomPage{}, err
		}
		for _, g := range guilds {
			chans, err := a.guildChannels(ctx, g.ID)
			if err != nil {
				return sdk.RoomPage{}, err
			}
			for _, ch := range chans {
				if ch.Type == typeText || ch.Type == typeAnnouncement {
					rooms = append(rooms, a.roomOf(ch))
				}
			}
		}
	}
	if q.Kind == "" || q.Kind == sdk.RoomDM {
		a.mu.Lock()
		rooms = append(rooms, a.dms...)
		a.mu.Unlock()
	}
	query := strings.ToLower(q.Query)
	rooms = slices.DeleteFunc(rooms, func(r sdk.Room) bool {
		return query != "" && !strings.Contains(strings.ToLower(r.Name), query)
	})
	off, _ := strconv.Atoi(q.Cursor) //nolint:errcheck // a bad cursor starts at the top
	off = min(max(off, 0), len(rooms))
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	end := min(off+limit, len(rooms))
	page := sdk.RoomPage{Rooms: rooms[off:end]}
	if end < len(rooms) {
		page.Next = strconv.Itoa(end)
	}
	return page, nil
}

// GetRoom reads one channel.
func (a *Adapter) GetRoom(ctx context.Context, id string) (sdk.Room, error) {
	ch, err := a.channel(ctx, id)
	if err != nil {
		return sdk.Room{}, err
	}
	return a.roomOf(ch), nil
}

// OpenRoom opens the DM channel with a user id.
func (a *Adapter) OpenRoom(ctx context.Context, user string) (sdk.Room, error) {
	var ch client.Channel
	if err := a.rest.DoJSON(ctx, "POST", "/users/@me/channels", map[string]any{"recipient_id": user}, &ch); err != nil {
		return sdk.Room{}, a.wrap(err)
	}
	a.cache(ch)
	room := a.roomOf(ch)
	return room, a.keepDM(room)
}

// ListThreads lists the active threads of a channel, then its archived
// public threads. The cursor "a:<time>" pages the archived threads.
func (a *Adapter) ListThreads(ctx context.Context, q sdk.ThreadQuery) (sdk.ThreadPage, error) {
	ch, err := a.channel(ctx, q.Room)
	if err != nil {
		return sdk.ThreadPage{}, err
	}
	page := sdk.ThreadPage{Threads: []sdk.Thread{}}
	if ch.GuildID == "" {
		return page, nil
	}
	limit := min(max(q.Limit, 1), 100)
	before, paging := strings.CutPrefix(q.Cursor, "a:")
	if !paging {
		var active client.ActiveThreadsResponse
		if err := a.rest.DoJSON(ctx, "GET", "/guilds/"+ch.GuildID+"/threads/active", nil, &active); err != nil {
			return page, a.wrap(err)
		}
		for _, th := range active.Threads {
			a.cache(th)
			if th.ParentID == q.Room {
				page.Threads = append(page.Threads, threadOf(th))
			}
		}
	}
	v := url.Values{"limit": {strconv.Itoa(limit)}}
	if before != "" {
		v.Set("before", before)
	}
	var archived client.ArchivedThreadsResponse
	if err := a.rest.DoJSON(ctx, "GET", "/channels/"+q.Room+"/threads/archived/public?"+v.Encode(), nil, &archived); err != nil {
		return page, a.wrap(err)
	}
	for _, th := range archived.Threads {
		page.Threads = append(page.Threads, threadOf(th))
	}
	if archived.HasMore && len(archived.Threads) > 0 {
		if md := archived.Threads[len(archived.Threads)-1].ThreadMetadata; md != nil {
			page.Next = "a:" + md.ArchiveTimestamp.UTC().Format(time.RFC3339Nano)
		}
	}
	return page, nil
}

// CreateThread starts a public thread, on a message when one is given. When
// the message has a thread already, it returns that thread.
func (a *Adapter) CreateThread(ctx context.Context, p sdk.CreateThreadParams) (sdk.Thread, error) {
	if err := cmp.Or(checkID("room", p.Room), checkID("message", p.FromMessage)); err != nil {
		return sdk.Thread{}, err
	}
	body := map[string]any{"name": cmp.Or(p.Title, "Thread")}
	path := "/channels/" + p.Room + "/threads"
	if p.FromMessage != "" {
		path = "/channels/" + p.Room + "/messages/" + p.FromMessage + "/threads"
	} else {
		body["type"] = typePublicThread
	}
	var th client.Channel
	err := a.rest.DoJSON(ctx, "POST", path, body, &th)
	var e *client.APIError
	if p.FromMessage != "" && errors.As(err, &e) && e.Status == http.StatusBadRequest && e.Code == codeThreadExists {
		// The thread of a message has the id of the message.
		err = a.rest.DoJSON(ctx, "GET", "/channels/"+p.FromMessage, nil, &th)
	}
	if err != nil {
		return sdk.Thread{}, a.wrap(err)
	}
	a.cache(th)
	return threadOf(th), nil
}

// ArchiveThread archives a thread. A message in the thread opens it again.
func (a *Adapter) ArchiveThread(ctx context.Context, _, thread string) error {
	if thread == "" {
		return sdk.Invalid("thread is required")
	}
	if err := checkID("thread", thread); err != nil {
		return err
	}
	var th client.Channel
	if err := a.rest.DoJSON(ctx, "PATCH", "/channels/"+thread, map[string]any{"archived": true}, &th); err != nil {
		return a.wrap(err)
	}
	a.cache(th)
	return nil
}

// GetAttachment downloads one file of a message to
// <cache>/attachments/<message>/<attachment>/<name>. It reads the message
// first, because the CDN link of an old event expires.
func (a *Adapter) GetAttachment(ctx context.Context, q sdk.AttachmentQuery) (sdk.Attachment, error) {
	if _, err := strconv.ParseUint(q.MessageID, 10, 64); err != nil {
		return sdk.Attachment{}, sdk.NotFound("no message " + q.MessageID)
	}
	if a.cacheDir == "" {
		return sdk.Attachment{}, sdk.Permanent("the adapter has no cache folder")
	}
	var m client.Message
	path := "/channels/" + cmp.Or(q.Thread, a.channelOf(q.MessageID, q.Room)) + "/messages/" + q.MessageID
	if err := a.rest.DoJSON(ctx, "GET", path, nil, &m); err != nil {
		return sdk.Attachment{}, a.wrap(err)
	}
	i := slices.IndexFunc(m.Attachments, func(at client.Attachment) bool { return at.ID == q.AttachmentID })
	if i < 0 {
		return sdk.Attachment{}, sdk.NotFound("message " + q.MessageID + " has no file " + q.AttachmentID)
	}
	at := m.Attachments[i]
	if at.Size > maxAttachment {
		return sdk.Attachment{}, sdk.Permanent("the file is larger than 25 MiB")
	}
	out := sdk.Attachment{ID: at.ID, Name: at.Filename, Mime: at.ContentType, Size: int64(at.Size)}
	out.Path = filepath.Join(a.cacheDir, "attachments", q.MessageID, safeName(at.ID), safeName(at.Filename))
	if fi, err := os.Stat(out.Path); err == nil && fi.Size() == out.Size {
		return out, nil
	}
	n, err := a.download(ctx, at.URL, out.Path)
	if err != nil {
		return sdk.Attachment{}, err
	}
	out.Size = n
	return out, nil
}

// download writes the body of link to path through a temp file.
func (a *Adapter) download(ctx context.Context, link, path string) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return 0, sdk.Permanent("attachment: " + err.Error())
	}
	resp, err := a.fetch.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode >= 500:
		return 0, sdk.Transient("attachment: " + resp.Status)
	case resp.StatusCode >= 300:
		return 0, sdk.Permanent("attachment: " + resp.Status)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return 0, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".part-*")
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone after the rename
	n, err := io.Copy(tmp, io.LimitReader(resp.Body, maxAttachment+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, err
	}
	if n > maxAttachment {
		return 0, sdk.Permanent("the file is larger than 25 MiB")
	}
	return n, os.Rename(tmp.Name(), path)
}

// safeName keeps a name from the platform inside its folder.
func safeName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '_'
		}
		return r
	}, name)
	if name == "." || name == ".." || name == "/" {
		return "file"
	}
	return name
}

// Typing shows the typing indicator for about ten seconds.
func (a *Adapter) Typing(ctx context.Context, room, thread string) error {
	return a.wrap(a.rest.DoNoBody(ctx, "POST", "/channels/"+cmp.Or(thread, room)+"/typing"))
}

// Seen adds the SeenEmoji reaction: a bot has no read receipts.
func (a *Adapter) Seen(ctx context.Context, room, messageID string) error {
	return a.React(ctx, room, messageID, SeenEmoji)
}

// React adds a reaction. A custom emoji is "name:id".
func (a *Adapter) React(ctx context.Context, room, messageID, emoji string) error {
	return a.wrap(a.rest.DoNoBody(ctx, "PUT", a.ownReaction(room, messageID, emoji)))
}

// Unreact removes the reaction of the bot.
func (a *Adapter) Unreact(ctx context.Context, room, messageID, emoji string) error {
	return a.wrap(a.rest.DoNoBody(ctx, "DELETE", a.ownReaction(room, messageID, emoji)))
}

func (a *Adapter) ownReaction(room, messageID, emoji string) string {
	e := emoji
	if !strings.Contains(e, ":") {
		e = url.PathEscape(e)
	}
	return "/channels/" + a.channelOf(messageID, room) + "/messages/" + messageID + "/reactions/" + e + "/@me"
}

func (a *Adapter) guildList(ctx context.Context) ([]client.Guild, error) {
	var guilds []client.Guild
	if err := a.rest.DoJSON(ctx, "GET", "/users/@me/guilds", nil, &guilds); err != nil {
		return nil, a.wrap(err)
	}
	a.mu.Lock()
	for _, g := range guilds {
		a.guilds[g.ID] = g.Name
	}
	a.mu.Unlock()
	return guilds, nil
}

func (a *Adapter) guildChannels(ctx context.Context, guild string) ([]client.Channel, error) {
	var chans []client.Channel
	if err := a.rest.DoJSON(ctx, "GET", "/guilds/"+guild+"/channels", nil, &chans); err != nil {
		return nil, a.wrap(err)
	}
	for _, ch := range chans {
		a.cache(ch)
	}
	return chans, nil
}

// channel reads a channel from the cache, or else from REST.
func (a *Adapter) channel(ctx context.Context, id string) (client.Channel, error) {
	a.mu.Lock()
	ch, ok := a.channels[id]
	a.mu.Unlock()
	if ok {
		return ch, nil
	}
	if err := a.rest.DoJSON(ctx, "GET", "/channels/"+id, nil, &ch); err != nil {
		return ch, a.wrap(err)
	}
	a.cache(ch)
	return ch, nil
}

func (a *Adapter) cache(ch client.Channel) {
	if ch.ID == "" {
		return
	}
	a.mu.Lock()
	a.channels[ch.ID] = ch
	a.mu.Unlock()
}

// roomOf maps a channel that is not a thread to a room.
func (a *Adapter) roomOf(ch client.Channel) sdk.Room {
	r := sdk.Room{ID: ch.ID, Name: ch.Name, Kind: sdk.RoomChannel, LastActivityAt: activity(ch.LastMessageID)}
	switch ch.Type {
	case typeDM:
		r.Kind = sdk.RoomDM
		if len(ch.Recipients) > 0 {
			r.Name = displayName(ch.Recipients[0])
		}
	case typeGroupDM:
		r.Kind = sdk.RoomGroup
		if r.Name == "" {
			names := make([]string, 0, len(ch.Recipients))
			for _, u := range ch.Recipients {
				names = append(names, displayName(u))
			}
			r.Name = strings.Join(names, ", ")
		}
	default:
		a.mu.Lock()
		r.Parent = a.guilds[ch.GuildID]
		a.mu.Unlock()
		r.ParentID = ch.GuildID
	}
	return r
}

// keepDM stores a DM room, so rooms/list and replay know it.
func (a *Adapter) keepDM(r sdk.Room) error {
	if r.Kind != sdk.RoomDM {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	i := slices.IndexFunc(a.dms, func(d sdk.Room) bool { return d.ID == r.ID })
	if i >= 0 && a.dms[i].Name == r.Name {
		return nil
	}
	r.LastActivityAt = ""
	if i >= 0 {
		a.dms[i] = r
	} else {
		a.dms = append(a.dms, r)
	}
	if a.stateDir == "" {
		return nil
	}
	data, err := json.Marshal(a.dms)
	if err != nil {
		return err
	}
	if err := sdk.WriteFileAtomic(filepath.Join(a.stateDir, dmFile), data, 0o600); err != nil {
		return fmt.Errorf("write dm rooms: %w", err)
	}
	return nil
}

// maxRemembered bounds the message → channel map.
const maxRemembered = 10000

func (a *Adapter) remember(msgID, channelID string) {
	if msgID == "" || channelID == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.msgChan[msgID]; !ok {
		a.msgOrder = append(a.msgOrder, msgID)
	}
	a.msgChan[msgID] = channelID
	if len(a.msgOrder) > maxRemembered {
		delete(a.msgChan, a.msgOrder[0])
		a.msgOrder = a.msgOrder[1:]
	}
}

// channelOf is the channel of a known message (a thread), or else room.
func (a *Adapter) channelOf(msgID, room string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return cmp.Or(a.msgChan[msgID], room)
}

// wrap maps a Discord API error to a protocol error.
func (a *Adapter) wrap(err error) error {
	var e *client.APIError
	if !errors.As(err, &e) {
		return err
	}
	switch {
	case e.Status == http.StatusUnauthorized:
		a.mu.Lock()
		a.revoked = true
		a.mu.Unlock()
		return sdk.AuthRequired("Discord rejects the bot token")
	case e.Status == http.StatusTooManyRequests:
		return sdk.RateLimited("Discord rate limit", e.RetryAfter)
	case e.Status == http.StatusNotFound:
		return sdk.NotFound(e.Error())
	case e.Status == http.StatusBadRequest:
		return sdk.Invalid(e.Error())
	case e.Status >= 500:
		return sdk.Transient(e.Error())
	}
	return sdk.Permanent(e.Error())
}

func threadOf(ch client.Channel) sdk.Thread {
	return sdk.Thread{ID: ch.ID, Title: ch.Name, LastActivityAt: activity(ch.LastMessageID)}
}

func account(u client.User) *sdk.Account {
	return &sdk.Account{ID: u.ID, Name: displayName(u)}
}

func displayName(u client.User) string {
	return cmp.Or(u.GlobalName, u.Username)
}

// snowflake parses a Discord id. An event id "<message>.<user>.<emoji>"
// parses as its message id.
func snowflake(id string) (uint64, bool) {
	id, _, _ = strings.Cut(id, ".")
	n, err := strconv.ParseUint(id, 10, 64)
	return n, err == nil && n > 0
}

// checkID refuses a value that is not a Discord id before it goes into an
// API path. An empty value passes.
func checkID(name, id string) error {
	if id == "" {
		return nil
	}
	if n, err := strconv.ParseUint(id, 10, 64); err == nil && n > 0 {
		return nil
	}
	if r := []rune(id); len(r) > 60 {
		id = string(r[:60]) + "…"
	}
	return sdk.Invalid(fmt.Sprintf("%s must be a Discord id (digits only), got %q", name, id))
}

func bySnowflake(x, y client.Message) int {
	a, _ := snowflake(x.ID)
	b, _ := snowflake(y.ID)
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// activity is the time of a snowflake id, in the event time format.
func activity(id string) string {
	n, ok := snowflake(id)
	if !ok {
		return ""
	}
	return sdk.FormatTime(time.UnixMilli(int64(n>>22) + 1420070400000))
}

func isThread(t int) bool {
	return t == typeNewsThread || t == typePublicThread || t == typePrivThread
}
