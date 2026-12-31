// Package cmd holds the commands of browser-cli.
package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/urfave/cli/v2"

	"github.com/trebi-ai/trebi-connectors/connectors/browser-cli/internal/browser"
)

const defaultAddress = "127.0.0.1:9222"

// RunCommand returns the `run` command.
func RunCommand() *cli.Command {
	return &cli.Command{
		Name:      "run",
		Usage:     "Open a page in a new tab, run a script on it, and print the result as JSON",
		ArgsUsage: " ",
		Description: "Reads {\"url\", \"script\", \"values\"} as JSON from stdin.\n" +
			"BROWSER_ADDRESS is the debugging address of the browser. The default is " + defaultAddress + ".\n" +
			"The exit code 77 means that the page needs a login of a person.\n" +
			"The exit code 76 means that the script started and its end is not known.",
		Action: func(c *cli.Context) error {
			// Trebi stops the program with SIGTERM. The tab must still close.
			ctx, stop := signal.NotifyContext(c.Context, os.Interrupt, syscall.SIGTERM)
			defer stop()
			var in browser.Input
			dec := json.NewDecoder(c.App.Reader)
			dec.UseNumber()
			dec.DisallowUnknownFields()
			if err := dec.Decode(&in); err != nil {
				return fmt.Errorf("the input is not a JSON object with url, script, and values: %w", err)
			}
			address := os.Getenv("BROWSER_ADDRESS")
			if address == "" {
				address = defaultAddress
			}
			b, err := browser.Dial(ctx, address)
			if err != nil {
				return err
			}
			defer b.Close()
			out, err := b.Run(ctx, in)
			if err != nil {
				return err
			}
			enc := json.NewEncoder(c.App.Writer)
			enc.SetEscapeHTML(false)
			return enc.Encode(out)
		},
	}
}
