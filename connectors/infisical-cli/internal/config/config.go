// Package config picks between the two modes. The program lists the
// login.home feature: its login is the default infisical login of this
// machine. In Trebi mode (TREBI_STATE_DIR is set) it uses that login, reads
// no config file of infisical, and the input INFISICAL_DOMAIN gives the
// server. Standalone, --profile and --domain select another login or server.
package config

import (
	"fmt"

	"github.com/trebi-ai/trebi-connectors/sdk"
)

// Settings are the values that select the login and the server.
type Settings struct {
	Trebi   bool
	Profile string // an infisical login profile; empty is the default login
	Domain  string // the server; empty is Infisical Cloud (US)
}

// Trebi reports whether the program runs in Trebi mode.
func Trebi() bool {
	_, ok := sdk.FromEnv()
	return ok
}

// Resolve checks the flags against the mode. A flag that the user gave in
// Trebi mode fails, because Trebi sets the value.
func Resolve(profile, domain string, profileSet, domainSet bool) (Settings, error) {
	if Trebi() {
		switch {
		case profileSet:
			return Settings{}, fmt.Errorf("--profile: %w", sdk.ErrTrebiSets)
		case domainSet:
			return Settings{}, fmt.Errorf("--domain: %w", sdk.ErrTrebiSets)
		}
		return Settings{Trebi: true}, nil
	}
	return Settings{Profile: profile, Domain: domain}, nil
}

// RefuseWrite gives the error of a command that writes a value, in Trebi
// mode. Trebi writes a value through its own approved path.
func RefuseWrite() error {
	if Trebi() {
		return sdk.ErrSetInTrebi
	}
	return nil
}
