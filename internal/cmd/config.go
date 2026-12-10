// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"fmt"

	"github.com/hashicorp/cli"

	"github.com/blairham/go-claude-swap/pkg/swap"
)

// ConfigCommand manages cswap settings.
type ConfigCommand struct {
	UI cli.Ui
}

// ConfigFlags for cswap config.
type ConfigFlags struct {
	JSON bool `long:"json" description:"Emit machine-readable JSON (list/get only)"`
}

// Help text.
func (c *ConfigCommand) Help() string {
	return `Usage: cswap config [list|get <key>|set <key> <value>|unset <key>|path]

Manage cswap settings (settings.json in the backup root). With no action,
lists every setting with its effective value.

Examples:
  cswap config
  cswap config set autoswitch.threshold 85
  cswap config unset autoswitch.model
  cswap config path
`
}

// Synopsis line.
func (c *ConfigCommand) Synopsis() string {
	return "Manage cswap settings"
}

// Run executes the command.
func (c *ConfigCommand) Run(args []string) int {
	var opts ConfigFlags
	remaining, stop, code := parseFlags(c.UI, c.Help(), &opts, args)
	if stop {
		return code
	}

	action := "list"
	if len(remaining) > 0 {
		action = remaining[0]
	}

	switch action {
	case "list":
		all := swap.ConfigList()
		if opts.JSON {
			rows := []map[string]any{}
			for _, st := range all {
				rows = append(rows, map[string]any{"key": st.Key, "value": st.Value, "isSet": st.IsSet})
			}
			return printJSON(c.UI, map[string]any{keyPath: swap.ConfigPath(), "settings": rows})
		}
		width := 0
		for _, st := range all {
			if len(st.Key) > width {
				width = len(st.Key)
			}
		}
		for _, st := range all {
			suffix := ""
			if !st.IsSet {
				suffix = "  (default)"
			}
			c.UI.Output(fmt.Sprintf("%-*s  %s%s", width, st.Key, swap.FormatSettingValue(st.Value), suffix))
		}
		return 0

	case "get":
		if len(remaining) != 2 {
			c.UI.Error("Usage: cswap config get <key>")
			return 1
		}
		st := swap.ConfigGet(remaining[1])
		if opts.JSON {
			return printJSON(c.UI, map[string]any{"key": st.Key, "value": st.Value, "isSet": st.IsSet})
		}
		c.UI.Output(swap.FormatSettingValue(st.Value))
		return 0

	case "set":
		if len(remaining) != 3 {
			c.UI.Error("Usage: cswap config set <key> <value>")
			return 1
		}
		key := remaining[1]
		value, err := swap.ConfigSet(key, remaining[2])
		if err != nil {
			c.UI.Error("Error: " + err.Error())
			return 1
		}
		c.UI.Output(fmt.Sprintf("%s = %s", key, swap.FormatSettingValue(value)))
		return 0

	case "unset":
		if len(remaining) != 2 {
			c.UI.Error("Usage: cswap config unset <key>")
			return 1
		}
		key := remaining[1]
		removed, def, err := swap.ConfigUnset(key)
		if err != nil {
			c.UI.Error("Error: " + err.Error())
			return 1
		}
		if !removed {
			c.UI.Error(fmt.Sprintf("%s is not set; nothing to do", key))
			return 0
		}
		c.UI.Output(fmt.Sprintf("%s unset (default: %s)", key, swap.FormatSettingValue(def)))
		return 0

	case keyPath:
		c.UI.Output(swap.ConfigPath())
		return 0

	default:
		c.UI.Error(c.Help())
		return 1
	}
}
