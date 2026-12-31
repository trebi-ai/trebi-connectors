// Package browser runs scripts in a Chromium browser of this machine through
// the Chrome DevTools Protocol.
package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
)

const (
	dialTimeout = 5 * time.Second
	// closeTimeout is shorter than the 5 s that Trebi waits after SIGTERM.
	closeTimeout = 3 * time.Second
)

// errLost is the error of a connection that ended in the middle of the work.
var errLost = errors.New("the browser closed the connection before the script ended")

// Browser is a connection to the DevTools address of a running browser. It is
// not safe for use by more than one goroutine.
type Browser struct {
	addr   string
	http   *http.Client
	ws     *websocket.Conn
	lastID int
	loads  []lifecycle
}

// message is a reply (with an ID) or an event (with a Method).
type message struct {
	ID     int             `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
	SessionID string `json:"sessionId"`
}

// lifecycle is one step in the load of a page.
type lifecycle struct {
	FrameID  string `json:"frameId"`
	LoaderID string `json:"loaderId"`
	Name     string `json:"name"`
}

// Dial connects to the browser at address, a loopback host and a port.
func Dial(ctx context.Context, address string) (*Browser, error) {
	addr, err := loopback(address)
	if err != nil {
		return nil, err
	}
	b := &Browser{addr: addr, http: &http.Client{
		// No proxy and no redirect: the client talks to this address only.
		Transport:     &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	body, err := b.get(ctx, "/json/version")
	if err != nil {
		return nil, fmt.Errorf("Trebi cannot reach the browser at %s. Open it, then run again.", address) //nolint:staticcheck // a person reads this text
	}
	var v struct {
		URL string `json:"webSocketDebuggerUrl"`
	}
	u := &url.URL{}
	if json.Unmarshal(body, &v) == nil {
		if parsed, err := url.Parse(v.URL); err == nil {
			u = parsed
		}
	}
	if u.Path == "" {
		return nil, fmt.Errorf("the program at %s is not a browser with an open debugging address", address)
	}
	b.ws, _, err = websocket.Dial(ctx, "ws://"+addr+u.Path, &websocket.DialOptions{HTTPClient: b.http})
	if err != nil {
		return nil, fmt.Errorf("the browser at %s refused the connection: %w", address, err)
	}
	b.ws.SetReadLimit(-1)
	return b, nil
}

// loopback gives the host and the port of address. It refuses an address of
// another machine.
func loopback(address string) (string, error) {
	s := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(address), "http://"), "/")
	host, port, err := net.SplitHostPort(s)
	if err != nil || port == "" {
		return "", fmt.Errorf("the browser address %q is not valid; use a host and a port, for example 127.0.0.1:9222", address)
	}
	if host == "localhost" {
		host = "127.0.0.1"
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return "", fmt.Errorf("the browser address %q is not on this machine; use an address such as 127.0.0.1:9222", address)
	}
	return net.JoinHostPort(host, port), nil
}

// Close ends the connection. The browser and its tabs stay open.
func (b *Browser) Close() { _ = b.ws.CloseNow() }

// get reads one path of the HTTP side of the address.
func (b *Browser) get(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+b.addr+path, nil)
	if err != nil {
		return nil, err
	}
	res, err := b.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close() //nolint:errcheck // read only
	return io.ReadAll(io.LimitReader(res.Body, 1<<20))
}

// send writes one command and returns its id.
func (b *Browser) send(ctx context.Context, session, method string, params any) (int, error) {
	b.lastID++
	data, err := json.Marshal(struct {
		ID        int    `json:"id"`
		Method    string `json:"method"`
		Params    any    `json:"params,omitempty"`
		SessionID string `json:"sessionId,omitempty"`
	}{b.lastID, method, params, session})
	if err != nil {
		return 0, err
	}
	if err := b.ws.Write(ctx, websocket.MessageText, data); err != nil {
		return 0, b.lost(ctx)
	}
	return b.lastID, nil
}

// next reads one message and handles it when it is an event.
func (b *Browser) next(ctx context.Context) (message, error) {
	var m message
	_, data, err := b.ws.Read(ctx)
	if err != nil {
		return m, b.lost(ctx)
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("the browser sent a message that is not JSON: %w", err)
	}
	switch m.Method {
	case "Page.lifecycleEvent":
		var l lifecycle
		if json.Unmarshal(m.Params, &l) == nil {
			b.loads = append(b.loads, l)
		}
	case "Page.javascriptDialogOpening":
		// An open dialog stops the page. Only "leave this page?" gets a yes.
		var d struct {
			Type string `json:"type"`
		}
		_ = json.Unmarshal(m.Params, &d)
		_, err = b.send(ctx, m.SessionID, "Page.handleJavaScriptDialog", map[string]any{"accept": d.Type == "beforeunload"})
	case "Target.detachedFromTarget":
		err = errors.New("the tab closed before the script ended")
	}
	return m, err
}

// call sends one command and waits for its reply. out can be nil.
func (b *Browser) call(ctx context.Context, session, method string, params, out any) error {
	id, err := b.send(ctx, session, method, params)
	if err != nil {
		return err
	}
	for {
		m, err := b.next(ctx)
		if err != nil {
			return err
		}
		if m.ID != id {
			continue
		}
		if m.Error != nil {
			return &callError{method: method, text: m.Error.Message}
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(m.Result, out)
	}
}

func (b *Browser) lost(ctx context.Context) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return errLost
}

// callError is a command that the browser refused.
type callError struct{ method, text string }

func (e *callError) Error() string {
	return fmt.Sprintf("the browser refused %s: %s", e.method, e.text)
}
