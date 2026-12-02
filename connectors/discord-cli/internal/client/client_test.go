package client

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAPIErrorCode(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		code       int
	}{
		{"code in the body", `{"message":"Unknown Channel","code":10003}`, 10003},
		{"no code", `{"message":"x"}`, 0},
		{"not JSON", `<html>Bad gateway</html>`, 0},
		{"empty", ``, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNotFound)
				w.Write([]byte(tc.body)) //nolint:errcheck // the test client reads it
			}))
			defer srv.Close()
			c := New("t")
			c.BaseURL = srv.URL
			err := c.DoJSON(t.Context(), "GET", "/x", nil, nil)
			var e *APIError
			if !errors.As(err, &e) || e.Status != http.StatusNotFound || e.Code != tc.code || e.Body != tc.body {
				t.Fatalf("got %+v (%v), want code %d", e, err, tc.code)
			}
		})
	}
}
