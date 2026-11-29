// Package config picks between the two modes. In Trebi mode
// (TREBI_STATE_DIR is set) the program uses the default rbw login of this
// machine. This is the one exception to the rule that Trebi mode reads only
// the env and the state folder: rbw keeps its own login on the machine.
// Standalone, --profile selects another rbw profile.
package config

import (
	"fmt"

	"github.com/trebi-ai/trebi-connectors/sdk"
)

// Settings are the values that select the vault.
type Settings struct {
	Trebi   bool
	Profile string // an rbw profile; empty is the default login
}

// Trebi reports whether the program runs in Trebi mode.
func Trebi() bool {
	_, ok := sdk.FromEnv()
	return ok
}

// Resolve checks the flags against the mode. profileSet is true when the
// user gave --profile.
func Resolve(profile string, profileSet bool) (Settings, error) {
	if Trebi() {
		if profileSet {
			return Settings{}, fmt.Errorf("--profile: %w", sdk.ErrTrebiSets)
		}
		return Settings{Trebi: true}, nil
	}
	return Settings{Profile: profile}, nil
}

// RefuseWrite gives the error of a command that writes a value, in Trebi
// mode. Trebi writes a value through its own approved path.
func RefuseWrite() error {
	if Trebi() {
		return sdk.ErrSetInTrebi
	}
	return nil
}
