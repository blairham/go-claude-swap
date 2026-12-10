// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"fmt"

	"github.com/hashicorp/cli"

	"github.com/blairham/go-claude-swap/pkg/swap"
)

// MapCommand maps a directory to an account, or lists the mappings.
type MapCommand struct {
	UI cli.Ui
}

// MapFlags for cswap map.
type MapFlags struct {
	JSON bool `long:"json" description:"Emit JSON"`
}

// Help text.
func (c *MapCommand) Help() string {
	return `Usage: cswap map [options] [<number|alias|email> [<path>]]

Map a stored account to a directory so 'cswap run' with no account launches
it there (and in every directory below it, unless a deeper mapping exists).
PATH defaults to the current directory. With no arguments, lists all
mappings.

Mappings live in mappings.json in the backup directory, shared with the
Python claude-swap, and are keyed by the account's identity (email plus
organization), not its slot number, so they survive 'cswap move'.

Examples:
  cswap map 2 ~/work/client-app
  cswap map user@example.com          # map the current directory
  cswap map                           # list all mappings

Options:
      --json  Emit JSON
`
}

// Synopsis line.
func (c *MapCommand) Synopsis() string {
	return "Map a directory to an account for 'cswap run'"
}

// Run executes the command.
func (c *MapCommand) Run(args []string) int {
	var opts MapFlags
	remaining, stop, code := parseFlags(c.UI, c.Help(), &opts, args)
	if stop {
		return code
	}
	fail := func(err error) int {
		if opts.JSON {
			return jsonError(c.UI, "MappingError", err)
		}
		c.UI.Error("Error: " + err.Error())
		return 1
	}
	if len(remaining) > 2 {
		c.UI.Error(c.Help())
		return 1
	}

	if len(remaining) == 0 {
		return c.list(opts.JSON, fail)
	}

	target := ""
	if len(remaining) == 2 {
		target = remaining[1]
	}
	res, err := swap.Map(remaining[0], target)
	if err != nil {
		return fail(err)
	}
	if !res.DirExists && !opts.JSON {
		shown := target
		if shown == "" {
			shown = "."
		}
		c.UI.Warn(fmt.Sprintf("Warning: %s is not an existing directory (mapping it anyway)", shown))
	}
	if opts.JSON {
		doc := map[string]any{
			keyPath:   res.Path,
			"account": accountRefJSON(res.Account.Slot, res.Account.Email),
		}
		if prev := res.Previous; prev != nil {
			doc["previous"] = map[string]any{keyEmail: prev.Email, keyOrgUUID: prev.OrganizationUUID}
		}
		return printJSON(c.UI, doc)
	}
	line := fmt.Sprintf("Mapped %s → Account-%d (%s)", res.Path, res.Account.Slot, res.Account.Email)
	if prev := res.Previous; prev != nil && prev.Email != res.Account.Email {
		line += fmt.Sprintf(" (was %s)", prev.Email)
	}
	c.UI.Output(line)
	return 0
}

func (c *MapCommand) list(asJSON bool, fail func(error) int) int {
	all, err := swap.Mappings()
	if err != nil {
		return fail(err)
	}

	if asJSON {
		rows := make([]map[string]any, 0, len(all))
		for _, m := range all {
			row := map[string]any{
				keyPath:    m.Path,
				keyEmail:   m.Email,
				keyOrgUUID: m.OrganizationUUID,
				"added":    m.Added,
				keyNumber:  nil,
			}
			if m.Slot != 0 {
				row["number"] = m.Slot
			}
			rows = append(rows, row)
		}
		return printJSON(c.UI, map[string]any{"mappings": rows})
	}

	if len(all) == 0 {
		c.UI.Output("No directory mappings yet.")
		c.UI.Output("Map one with: cswap map <number|alias|email> [path]")
		return 0
	}
	c.UI.Output("Directory mappings:")
	for _, m := range all {
		if m.Slot != 0 {
			c.UI.Output(fmt.Sprintf("  %s → %d: %s %s", m.Path, m.Slot, m.Email, orgTag(m.OrganizationName)))
		} else {
			c.UI.Output(fmt.Sprintf("  %s → %s (account removed)", m.Path, m.Email))
		}
	}
	return 0
}

// UnmapCommand removes a directory mapping.
type UnmapCommand struct {
	UI cli.Ui
}

// Help text.
func (c *UnmapCommand) Help() string {
	return `Usage: cswap unmap [options] [<path>]

Remove a directory → account mapping. PATH defaults to the current
directory. Only an exact mapping is removed; a mapping on a parent
directory is left alone.

Options:
      --json  Emit JSON
`
}

// Synopsis line.
func (c *UnmapCommand) Synopsis() string {
	return "Remove a directory → account mapping"
}

// Run executes the command.
func (c *UnmapCommand) Run(args []string) int {
	var opts MapFlags
	remaining, stop, code := parseFlags(c.UI, c.Help(), &opts, args)
	if stop {
		return code
	}
	if len(remaining) > 1 {
		c.UI.Error(c.Help())
		return 1
	}
	target := "."
	if len(remaining) == 1 {
		target = remaining[0]
	}
	key, removed, err := swap.Unmap(target)
	if err != nil {
		if opts.JSON {
			return jsonError(c.UI, "MappingError", err)
		}
		c.UI.Error("Error: " + err.Error())
		return 1
	}
	if opts.JSON {
		return printJSON(c.UI, map[string]any{keyPath: key, "removed": removed})
	}
	if removed {
		c.UI.Output("Unmapped " + key)
	} else {
		c.UI.Output("No mapping for " + key)
	}
	return 0
}
