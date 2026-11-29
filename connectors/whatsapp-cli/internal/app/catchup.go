package app

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"

	"go.mau.fi/whatsmeow/types"

	"github.com/trebi-ai/trebi-connectors/connectors/whatsapp-cli/internal/store"
	"github.com/trebi-ai/trebi-connectors/sdk"
)

// catchUpLimit is the most events that one history sync batch sends.
const catchUpLimit = 500

// mark is the newest message that Trebi has. A history sync sends only the
// messages that are newer than the mark. The zero value is ready to use.
type mark struct {
	mu   sync.Mutex
	at   store.Cursor
	set  bool // false: nothing is known, so a history sync sends nothing
	held bool // a login started: only the end of the process moves the mark
}

// seed sets the mark to the cursor of the daemon.
func (m *mark) seed(at store.Cursor) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.at, m.set = at, true
}

// sent records a message that Trebi now has.
func (m *mark) sent(at store.Cursor) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case !m.set:
		m.at, m.set = at, true
	case !m.held && m.at.Less(at):
		m.at = at
	}
}

// hold stops the mark from moving. A new login brings a gap in the
// messages, and the live events of the new session must not hide it.
func (m *mark) hold() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.held = true
}

// get returns the mark. It returns false when no mark is known.
func (m *mark) get() (store.Cursor, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.at, m.set
}

// msgKey is a message of a history sync batch that the catch-up can send.
type msgKey struct {
	chat string
	at   store.Cursor
}

// emittable reports whether a stored message can become an event. It has
// the same filters as liveEvent.
func emittable(m store.Message) bool {
	if strings.HasSuffix(m.ChatJID, "@"+types.BroadcastServer) || strings.HasSuffix(m.ChatJID, "@"+types.NewsletterServer) {
		return false
	}
	return m.Text != "" || m.MediaType != ""
}

// emitMissed sends the stored messages of keys, oldest first. It keeps the
// newest catchUpLimit. It does not move the mark, because a later batch can
// hold older messages. It downloads no media.
func (d *Adapter) emitMissed(ctx context.Context, e sdk.Emitter, keys []msgKey) error {
	slices.SortFunc(keys, func(a, b msgKey) int {
		switch {
		case a.at.Less(b.at):
			return -1
		case b.at.Less(a.at):
			return 1
		}
		return 0
	})
	if n := len(keys) - catchUpLimit; n > 0 {
		slog.Warn("catch-up: too many missed messages, the oldest are not sent", "dropped", n, "limit", catchUpLimit)
		keys = keys[n:]
	}
	for _, k := range keys {
		m, err := d.app.db.PageMessage(k.chat, k.at.ID)
		if err != nil {
			slog.Warn("catch-up: read message", "id", k.at.ID, "err", err)
			continue
		}
		if !emittable(m) {
			continue
		}
		if err := e.Event(d.storedEvent(ctx, m)); err != nil {
			return err
		}
	}
	return nil
}
