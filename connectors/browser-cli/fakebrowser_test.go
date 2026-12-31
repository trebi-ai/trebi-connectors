package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/coder/websocket"
)

// fakeBrowser is a DevTools server with two tabs of the user. It does not run
// JavaScript: script gives the reply of the page to each call.
type fakeBrowser struct {
	*httptest.Server
	// script gives the result of Runtime.callFunctionOn, or nil for no reply.
	script func(call scriptCall) any
	// loadError is the error of the page load.
	loadError string
	// evalError is the error of the last command before the script.
	evalError string
	// started closes when the script starts.
	started chan struct{}

	mu   sync.Mutex
	tabs []string
	urls []string
}

// Ends of a script that the page does not tell.
type (
	refused   string   // the browser refuses the call with this text
	tabClosed struct{} // the tab closes
	hangUp    struct{} // the browser closes the connection
)

// gives is a page whose script ends with v.
func gives(v any) func(scriptCall) any { return func(scriptCall) any { return v } }

// scriptCall is the function that the program sends to the page.
type scriptCall struct {
	Code string `json:"functionDeclaration"`
	Args []struct {
		Value map[string]any `json:"value"`
	} `json:"arguments"`
}

func newFakeBrowser(t *testing.T, script func(scriptCall) any) *fakeBrowser {
	t.Helper()
	f := &fakeBrowser{script: script, tabs: []string{"user-1", "user-2"}, started: make(chan struct{})}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /json/version", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"webSocketDebuggerUrl": "ws://localhost:1/devtools/browser/b1"})
	})
	mux.HandleFunc("GET /json/close/{id}", func(_ http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.tabs = slices.DeleteFunc(f.tabs, func(id string) bool { return id == r.PathValue("id") })
	})
	mux.HandleFunc("GET /devtools/browser/b1", f.serveSocket)
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

func (f *fakeBrowser) openTabs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.tabs)
}

func (f *fakeBrowser) serveSocket(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow() //nolint:errcheck // the test ends
	send := func(v any) {
		data, _ := json.Marshal(v)
		_ = c.Write(r.Context(), websocket.MessageText, data)
	}
	lifecycle := func(loader, name string) {
		send(map[string]any{"method": "Page.lifecycleEvent", "sessionId": "s1",
			"params": map[string]string{"frameId": "f1", "loaderId": loader, "name": name}})
	}
	for {
		_, data, err := c.Read(r.Context())
		if err != nil {
			return
		}
		var m struct {
			ID     int             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.Unmarshal(data, &m)
		var result any = struct{}{}
		var after func()
		switch m.Method {
		case "Target.createTarget":
			f.mu.Lock()
			f.tabs = append(f.tabs, "own")
			f.mu.Unlock()
			result = map[string]string{"targetId": "own"}
		case "Target.attachToTarget":
			result = map[string]string{"sessionId": "s1"}
		case "Page.setLifecycleEventsEnabled":
			// Chrome sends the events of the empty page again.
			lifecycle("blank", "init")
			lifecycle("blank", "load")
		case "Page.navigate":
			var p struct {
				URL string `json:"url"`
			}
			_ = json.Unmarshal(m.Params, &p)
			f.mu.Lock()
			f.urls = append(f.urls, p.URL)
			f.mu.Unlock()
			result = map[string]string{"frameId": "f1", "loaderId": "page", "errorText": f.loadError}
			lifecycle("page", "init")
			after = func() { lifecycle("page", "load") }
		case "Runtime.evaluate":
			result = map[string]any{"result": map[string]string{"objectId": "global"}}
			if f.evalError != "" {
				result = refused(f.evalError)
			}
		case "Runtime.callFunctionOn":
			var call scriptCall
			_ = json.Unmarshal(m.Params, &call)
			close(f.started)
			switch result = f.script(call); result.(type) {
			case nil:
				continue
			case tabClosed:
				send(map[string]any{"method": "Target.detachedFromTarget", "params": map[string]string{"sessionId": "s1"}})
				continue
			case hangUp:
				return
			}
		}
		if text, ok := result.(refused); ok {
			send(map[string]any{"id": m.ID, "error": map[string]string{"message": string(text)}, "sessionId": "s1"})
			continue
		}
		send(map[string]any{"id": m.ID, "result": result, "sessionId": "s1"})
		if after != nil {
			after()
		}
	}
}

// address gives the debugging address of the fake.
func (f *fakeBrowser) address() string { return strings.TrimPrefix(f.URL, "http://") }

// returns is a page whose script returns the JSON text.
func returns(text string) func(scriptCall) any {
	return gives(map[string]any{"result": map[string]any{"value": map[string]string{"json": text}}})
}

// asksLogin is a page whose script calls loginNeeded(message).
func asksLogin(message string) func(scriptCall) any {
	return gives(map[string]any{"result": map[string]any{"value": map[string]string{"login": message}}})
}

// throws is a page whose script fails.
func throws(description string) func(scriptCall) any {
	return gives(map[string]any{"result": struct{}{}, "exceptionDetails": map[string]any{
		"text": "Uncaught (in promise)", "exception": map[string]string{"description": description}}})
}

// throwsText is a page whose script throws a text and not an Error.
func throwsText(text string) func(scriptCall) any {
	value := map[string]string{"type": "string", "value": text}
	return gives(map[string]any{"result": value, "exceptionDetails": map[string]any{"text": "Uncaught (in promise)", "exception": value}})
}
