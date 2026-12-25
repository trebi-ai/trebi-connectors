package cliv3_test

import (
	"reflect"
	"testing"

	cli "github.com/urfave/cli/v3"

	"github.com/trebi-ai/trebi-connectors/sdk/skills"
	"github.com/trebi-ai/trebi-connectors/sdk/skills/cliv3"
)

func TestTree(t *testing.T) {
	app := &cli.Command{
		Name: "demo", Usage: "Work with Demo", ArgsUsage: "[ITEM]",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "help", Aliases: []string{"h"}},
			&cli.BoolFlag{Name: "version", Aliases: []string{"v"}},
			&cli.StringFlag{Name: "token", Usage: "The API token"},
			&cli.StringFlag{Name: "debug-url", Hidden: true},
		},
		Commands: []*cli.Command{
			{Name: "help"},
			{Name: "completion"},
			{Name: "serve", Usage: "Run the adapter", Hidden: true},
			{Name: "items", Aliases: []string{"i"}, Usage: "Work with items", Commands: []*cli.Command{
				{Name: "help"},
				{Name: "add", Usage: "Add an item", ArgsUsage: "TITLE", Flags: []cli.Flag{
					&cli.StringFlag{Name: "list", Aliases: []string{"l"}, Usage: "The list", Required: true},
					&cli.BoolFlag{Name: "json", Usage: "Print JSON"},
				}},
			}},
		},
	}
	want := skills.Command{
		Name: "demo", Usage: "Work with Demo", ArgsUsage: "[ITEM]",
		Flags: []skills.Flag{{Name: "token", Aliases: []string{}, Usage: "The API token", TakesValue: true}},
		Commands: []skills.Command{
			{Name: "serve", Usage: "Run the adapter", Hidden: true},
			{Name: "items", Aliases: []string{"i"}, Usage: "Work with items", Commands: []skills.Command{
				{Name: "add", Usage: "Add an item", ArgsUsage: "TITLE", Flags: []skills.Flag{
					{Name: "list", Aliases: []string{"l"}, Usage: "The list", Required: true, TakesValue: true},
					{Name: "json", Aliases: []string{}, Usage: "Print JSON"},
				}},
			}},
		},
	}
	if got := cliv3.Tree(app); !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}
