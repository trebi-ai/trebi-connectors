package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/trebi-ai/trebi-connectors/connectors/browser-cli/cmd"
)

const input = `{"url": "https://shop.example.com/orders?page=1", "script": "return 1"}`

// runCLI runs the program with BROWSER_ADDRESS set to address.
func runCLI(t *testing.T, ctx context.Context, address, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	t.Setenv("BROWSER_ADDRESS", address)
	var out, errOut bytes.Buffer
	app := newApp()
	app.Reader, app.Writer, app.ErrWriter = strings.NewReader(stdin), &out, &errOut
	code = run(ctx, app, append([]string{"browser-cli"}, args...), &errOut)
	return code, out.String(), errOut.String()
}

func TestRunResults(t *testing.T) {
	for _, tc := range []struct{ name, result, want string }{
		{"object", `{"a":{"b":[1]},"n":12345678901234567890}`, `{"a":{"b":[1]},"n":12345678901234567890}`},
		{"list", `[{"id":"1"},{"id":"<2>"}]`, `{"count":2,"items":[{"id":"1"},{"id":"<2>"}]}`},
		{"empty list", `[]`, `{"count":0,"items":[]}`},
		{"text", `"on"`, `{"value":"on"}`},
		{"boolean", `false`, `{"value":false}`},
		{"no result", `null`, `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeBrowser(t, returns(tc.result))
			code, out, errOut := runCLI(t, t.Context(), f.address(), input, "run")
			if code != 0 || strings.TrimSpace(out) != tc.want {
				t.Fatalf("exit %d, stdout %q, stderr %q; want %s", code, out, errOut, tc.want)
			}
			if want := []string{"https://shop.example.com/orders?page=1"}; !slices.Equal(f.urls, want) {
				t.Errorf("opened %v, want %v", f.urls, want)
			}
		})
	}
}

func TestRunLoginNeeded(t *testing.T) {
	for message, want := range map[string]string{
		"":                       "Log in to shop.example.com in your browser, then run again.\n",
		"The shop wants a code.": "The shop wants a code. Log in to shop.example.com in your browser, then run again.\n",
	} {
		f := newFakeBrowser(t, asksLogin(message))
		code, out, errOut := runCLI(t, t.Context(), f.address(), input, "run")
		if code != 77 || out != "" || errOut != want {
			t.Errorf("message %q: exit %d, stdout %q, stderr %q; want 77 and %q", message, code, out, errOut, want)
		}
	}
}

func TestRunClosesItsTab(t *testing.T) {
	never := gives(nil)
	for _, tc := range []struct {
		name      string
		script    func(scriptCall) any
		loadError string
		evalError string
		stop      func(cancel context.CancelFunc)
		code      int
		stderr    string
	}{
		{name: "result", script: returns(`1`)},
		{name: "login", script: asksLogin(""), code: 77, stderr: "Log in to"},
		{name: "script error", script: throws("TypeError: x is null\n    at <anonymous>:3:1"), code: 1, stderr: "error: the script failed: TypeError: x is null\n"},
		{name: "thrown text", script: throwsText("plain"), code: 1, stderr: "error: the script failed: plain\n"},
		{name: "page error", loadError: "net::ERR_NAME_NOT_RESOLVED", code: 1, stderr: "shop.example.com did not load: net::ERR_NAME_NOT_RESOLVED"},
		{name: "page changed before the script", evalError: "Cannot find context", code: 1, stderr: "the page changed"},
		{name: "page changed", script: gives(refused("Inspected target navigated or closed")), code: 76, stderr: "the page changed before the script ended"},
		{name: "tab closed", script: gives(tabClosed{}), code: 76, stderr: "the tab closed before the script ended"},
		{name: "connection lost", script: gives(hangUp{}), code: 76, stderr: "the browser closed the connection"},
		{name: "result not JSON", script: gives(map[string]any{"result": map[string]any{"value": map[string]string{"bad": "it is a function"}}}), code: 76, stderr: "the result of the script is not JSON: it is a function"},
		{name: "no result value", script: gives(struct{}{}), code: 76, stderr: "the browser gave no result"},
		{name: "timeout", script: never, stop: func(cancel context.CancelFunc) { cancel() }, code: 76},
		{name: "signal", script: never, stop: func(context.CancelFunc) { _ = syscall.Kill(os.Getpid(), syscall.SIGTERM) }, code: 76},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeBrowser(t, tc.script)
			f.loadError, f.evalError = tc.loadError, tc.evalError
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			if tc.stop != nil {
				go func() {
					<-f.started
					tc.stop(cancel)
				}()
			}
			code, out, errOut := runCLI(t, ctx, f.address(), input, "run")
			if code != tc.code || !strings.Contains(errOut, tc.stderr) {
				t.Errorf("exit %d, stdout %q, stderr %q; want %d and %q", code, out, errOut, tc.code, tc.stderr)
			}
			if got := f.openTabs(); !slices.Equal(got, []string{"user-1", "user-2"}) {
				t.Errorf("open tabs %v, want only the tabs of the user", got)
			}
		})
	}
}

func TestRunValues(t *testing.T) {
	want := map[string]any{"text": "\"'`${alert(1)}\\\n</script>", "count": 3.0, "open": true}
	stdin, err := json.Marshal(map[string]any{"url": "https://shop.example.com", "script": "return values.text", "values": want})
	if err != nil {
		t.Fatal(err)
	}
	var call scriptCall
	f := newFakeBrowser(t, func(c scriptCall) any { call = c; return returns(`1`)(c) })
	if code, _, errOut := runCLI(t, t.Context(), f.address(), string(stdin), "run"); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if len(call.Args) != 1 || !reflect.DeepEqual(call.Args[0].Value, want) {
		t.Errorf("arguments %v, want %v", call.Args, want)
	}
	if !strings.Contains(call.Code, "return values.text") || strings.Contains(call.Code, "alert(1)") {
		t.Errorf("the code must hold the script and no value:\n%s", call.Code)
	}
}

func TestRunBadInput(t *testing.T) {
	for stdin, want := range map[string]string{
		`[]`: "the input is not a JSON object",
		`{"url": "file:///etc/passwd", "script": "return 1"}`:                      "url must be a web address",
		`{"url": "https://a.example", "script": " "}`:                              "script is empty",
		`{"url": "https://a.example", "script": "return 1", "values": {"A-b": 1}}`: `the value name "A-b" is not valid`,
		`{"url": "https://a.example", "script": "return 1", "values": {"a": []}}`:  "the value a must be a text, a number, or a boolean",
	} {
		f := newFakeBrowser(t, returns(`1`))
		if code, _, errOut := runCLI(t, t.Context(), f.address(), stdin, "run"); code != 1 || !strings.Contains(errOut, want) {
			t.Errorf("%s: exit %d, stderr %q; want %q", stdin, code, errOut, want)
		}
	}
}

func TestDialLoopbackOnly(t *testing.T) {
	for address, want := range map[string]string{
		"192.0.2.10:9222":    "is not on this machine",
		"0.0.0.0:9222":       "is not on this machine",
		"shop.example:9222":  "is not on this machine",
		"127.0.0.1":          "is not valid",
		"https://[::1]:9222": "is not",
	} {
		if code, _, errOut := runCLI(t, t.Context(), address, input, "run"); code != 1 || !strings.Contains(errOut, want) {
			t.Errorf("%s: exit %d, stderr %q; want %q", address, code, errOut, want)
		}
	}
	f := newFakeBrowser(t, returns(`1`))
	_, port, _ := net.SplitHostPort(f.address())
	for _, address := range []string{"localhost:" + port, "http://127.0.0.1:" + port + "/"} {
		f.started = make(chan struct{})
		if code, _, errOut := runCLI(t, t.Context(), address, input, "run"); code != 0 {
			t.Errorf("%s: exit %d, stderr %q", address, code, errOut)
		}
	}
}

func TestDialBrowserClosed(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := l.Addr().String()
	_ = l.Close()
	code, _, errOut := runCLI(t, t.Context(), address, input, "run")
	if want := "Trebi cannot reach the browser at " + address + ". Open it, then run again."; code != 1 || !strings.Contains(errOut, want) {
		t.Fatalf("exit %d, stderr %q; want 1 and %q", code, errOut, want)
	}
}

func TestSkills(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	setupDir, exportDir := t.TempDir(), t.TempDir()
	for _, args := range [][]string{
		{"skills"},
		{"skills", "--json"},
		{"skills", "browser-cli"},
		{"skills", "commands", "run"},
		{"skills", "--setup", setupDir},
		{"skills", "--export", exportDir},
	} {
		if code, _, errOut := runCLI(t, t.Context(), "not an address", "", args...); code != 0 {
			t.Fatalf("%v: exit %d, stderr %q", args, code, errOut)
		}
	}
	want, err := cmd.NewSkill(newApp()).Pointer()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(setupDir, "browser-cli", "SKILL.md")); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("skills --setup = %q, %v; want %q", got, err, want)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "browser-cli", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}
