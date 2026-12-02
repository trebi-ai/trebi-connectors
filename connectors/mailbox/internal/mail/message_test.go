package mail_test

import (
	"strings"
	"testing"

	"github.com/trebi-ai/trebi-connectors/connectors/mailbox/internal/mail"
)

func TestCheckDeclared(t *testing.T) {
	tests := []struct {
		name        string
		actual      []string
		to, cc, bcc []string
		miss        string
	}{
		{name: "all declared", actual: []string{"a@x.io", "b@x.io", "c@x.io"}, to: []string{"a@x.io"}, cc: []string{"b@x.io"}, bcc: []string{"c@x.io"}},
		{name: "different case and name", actual: []string{"A@X.io"}, to: []string{"Ann <a@x.IO>"}},
		{name: "missing cc", actual: []string{"a@x.io", "b@x.io"}, to: []string{"a@x.io"}, miss: "b@x.io"},
		{name: "empty to", actual: []string{"a@x.io"}, miss: "a@x.io"},
		{name: "lists all missing", actual: []string{"a@x.io", "b@x.io", "B@x.io", "c@x.io"}, to: []string{"a@x.io"}, miss: "b@x.io, c@x.io"},
		{name: "no actual", to: []string{"a@x.io"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := mail.CheckDeclared(tt.actual, tt.to, tt.cc, tt.bcc)
			if tt.miss == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			want := "the message goes to " + tt.miss + ", which the input does not name; add them to to, cc, or bcc"
			if err == nil || !strings.EqualFold(err.Error(), want) {
				t.Fatalf("got %v, want %s", err, want)
			}
		})
	}
}
