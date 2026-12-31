package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

const loadTimeout = 60 * time.Second

var valueName = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,31}$`)

// Input is one script and the page that it runs on.
type Input struct {
	URL    string         `json:"url"`
	Script string         `json:"script"`
	Values map[string]any `json:"values"`
}

// site checks the input and gives the host of the page.
func (in Input) site() (string, error) {
	u, err := url.Parse(in.URL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("url must be a web address that starts with https:// or http://")
	}
	if strings.TrimSpace(in.Script) == "" {
		return "", errors.New("script is empty")
	}
	for name, v := range in.Values {
		if !valueName.MatchString(name) {
			return "", fmt.Errorf("the value name %q is not valid; use small letters, digits, and _", name)
		}
		switch v.(type) {
		case string, bool, json.Number:
		default:
			return "", fmt.Errorf("the value %s must be a text, a number, or a boolean", name)
		}
	}
	return u.Host, nil
}

// LoginError tells that the page needs a login of a person.
type LoginError struct {
	Site string
	// Message is the text that the script gave to loginNeeded.
	Message string
}

func (e *LoginError) Error() string {
	text := fmt.Sprintf("Log in to %s in your browser, then run again.", e.Site)
	if e.Message != "" {
		return e.Message + " " + text
	}
	return text
}

// UnknownEndError is a fault after the script started: the browser did not
// tell what the script did.
type UnknownEndError struct{ Err error }

func (e *UnknownEndError) Error() string { return e.Err.Error() }

func (e *UnknownEndError) Unwrap() error { return e.Err }

// wrapper runs the script (%s) as the body of an async function. The newline
// after it ends a last "//" comment. A login wins over each other end, so a
// catch in the script cannot hide it.
const wrapper = `async function (values) {
  return await (async function (script) {
    let login;
    const loginNeeded = (message) => {
      login ??= { login: message === undefined ? "" : String(message) };
      throw new Error("login needed");
    };
    let result;
    try {
      result = await script(loginNeeded);
    } catch (err) {
      if (!login) throw err;
    }
    if (login) return login;
    try {
      const json = result === undefined ? "null" : JSON.stringify(result);
      return json === undefined ? { bad: "it is a " + typeof result } : { json };
    } catch (err) {
      return { bad: String(err) };
    }
  })(async (loginNeeded) => {
%s
  });
}`

// Run opens the page of in in a new tab, runs the script, and closes the tab.
// A list gives {items, count}, another value that is not an object gives
// {value}, and no result gives {}.
func (b *Browser) Run(ctx context.Context, in Input) (map[string]any, error) {
	site, err := in.site()
	if err != nil {
		return nil, err
	}
	var target struct {
		ID string `json:"targetId"`
	}
	// A stop must not lose the id of the new tab.
	openCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
	defer cancel()
	if err := b.call(openCtx, "", "Target.createTarget", map[string]any{"url": "about:blank", "background": true}, &target); err != nil {
		return nil, err
	}
	defer b.closeTab(ctx, target.ID)

	var tab struct {
		Session string `json:"sessionId"`
	}
	if err := b.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": target.ID, "flatten": true}, &tab); err != nil {
		return nil, err
	}
	if err := b.open(ctx, tab.Session, site, in.URL); err != nil {
		return nil, err
	}
	return b.eval(ctx, tab.Session, site, in)
}

// closeTab closes one tab, also after a stop. It uses HTTP, because a stopped
// read ends the WebSocket.
func (b *Browser) closeTab(ctx context.Context, id string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
	defer cancel()
	_, _ = b.get(ctx, "/json/close/"+url.PathEscape(id))
}

// open loads the page and waits for its load event.
func (b *Browser) open(ctx context.Context, session, site, address string) error {
	loadCtx, cancel := context.WithTimeoutCause(ctx, loadTimeout, fmt.Errorf("%s did not load in %s", site, loadTimeout))
	defer cancel()
	if err := b.call(loadCtx, session, "Page.enable", nil, nil); err != nil {
		return err
	}
	if err := b.call(loadCtx, session, "Page.setLifecycleEventsEnabled", map[string]any{"enabled": true}, nil); err != nil {
		return err
	}
	var nav struct {
		FrameID   string `json:"frameId"`
		LoaderID  string `json:"loaderId"`
		ErrorText string `json:"errorText"`
	}
	if err := b.call(loadCtx, session, "Page.navigate", map[string]any{"url": address}, &nav); err != nil {
		return err
	}
	if nav.ErrorText != "" {
		return fmt.Errorf("%s did not load: %s", site, nav.ErrorText)
	}
	for !b.loaded(nav.FrameID, nav.LoaderID) {
		if _, err := b.next(loadCtx); err != nil {
			return err
		}
	}
	return nil
}

// loaded tells if the page of loader loaded, or a page that it went on to.
func (b *Browser) loaded(frame, loader string) bool {
	start := slices.IndexFunc(b.loads, func(l lifecycle) bool { return l.FrameID == frame && l.LoaderID == loader })
	return start >= 0 && slices.ContainsFunc(b.loads[start:], func(l lifecycle) bool { return l.FrameID == frame && l.Name == "load" })
}

// eval runs the script on the open page and shapes its result.
func (b *Browser) eval(ctx context.Context, session, site string, in Input) (map[string]any, error) {
	var global struct {
		Result struct {
			ObjectID string `json:"objectId"`
		} `json:"result"`
	}
	err := b.call(ctx, session, "Runtime.evaluate", map[string]any{"expression": "globalThis"}, &global)
	if err != nil {
		return nil, pageChanged(err)
	}
	values := in.Values
	if values == nil {
		values = map[string]any{}
	}
	// A script that throws a text gives that text as the value.
	var reply struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		Exception *exception `json:"exceptionDetails"`
	}
	// The values go in as an argument, never as a part of the code.
	err = b.call(ctx, session, "Runtime.callFunctionOn", map[string]any{
		"objectId":            global.Result.ObjectID,
		"functionDeclaration": fmt.Sprintf(wrapper, in.Script),
		"arguments":           []any{map[string]any{"value": values}},
		"awaitPromise":        true,
		"returnByValue":       true,
	}, &reply)
	switch {
	case err != nil:
		return nil, &UnknownEndError{pageChanged(err)}
	case reply.Exception != nil:
		return nil, fmt.Errorf("the script failed: %s", reply.Exception.text())
	}
	var end struct {
		JSON  string  `json:"json"`
		Login *string `json:"login"`
		Bad   string  `json:"bad"`
	}
	if err := json.Unmarshal(reply.Result.Value, &end); err != nil {
		return nil, &UnknownEndError{fmt.Errorf("the browser gave no result: %w", err)}
	}
	if end.Bad != "" {
		return nil, &UnknownEndError{fmt.Errorf("the result of the script is not JSON: %s", end.Bad)}
	}
	if end.Login != nil {
		return nil, &LoginError{Site: site, Message: strings.TrimSpace(*end.Login)}
	}
	return shape(end.JSON)
}

// shape gives the object that the program prints. Numbers keep their digits.
func shape(text string) (map[string]any, error) {
	var v any
	dec := json.NewDecoder(bytes.NewReader([]byte(text)))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, &UnknownEndError{fmt.Errorf("the result of the script is not JSON: %w", err)}
	}
	switch v := v.(type) {
	case nil:
		return map[string]any{}, nil
	case map[string]any:
		return v, nil
	case []any:
		return map[string]any{"items": v, "count": len(v)}, nil
	default:
		return map[string]any{"value": v}, nil
	}
}

// pageChanged gives a plain text for a script that the page stopped.
func pageChanged(err error) error {
	var refused *callError
	if errors.As(err, &refused) {
		return fmt.Errorf("the page changed before the script ended (%s)", refused.text)
	}
	return err
}

// exception is an error that the script did not catch.
type exception struct {
	Text      string `json:"text"`
	Exception struct {
		Description string `json:"description"`
		Value       any    `json:"value"`
	} `json:"exception"`
}

// text gives the message of the error with no stack.
func (e *exception) text() string {
	if d, _, _ := strings.Cut(e.Exception.Description, "\n    at "); d != "" {
		return d
	}
	if e.Exception.Value != nil {
		return fmt.Sprint(e.Exception.Value)
	}
	return e.Text
}
