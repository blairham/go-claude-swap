// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package swap

import (
	"github.com/blairham/go-claude-swap/internal/switcher"
)

// Result reports a completed (or no-op) switch: whether it switched, the
// from/to accounts, a Reason ("switched", "already-active",
// "only-one-account", "no-valid-target") and warnings.
type Result = switcher.Result

// Origin says why a switch is happening; it is recorded in the switch
// history beside the from/to pair. Trigger is "manual", "rotate" or an
// auto-switch trigger; Source is the surface ("cli", "tui", "auto", or the
// caller's own name); ActiveUtilizationPct nil is filled from the usage
// cache when it can be.
type Origin = switcher.Origin

// SwitchOptions tune Switch.
type SwitchOptions struct {
	Origin Origin
	Force  bool
}

// Switch activates the account matching selector (slot number, alias or
// email). The target's token is refreshed first when stale, the outgoing
// account's credential is preserved, only oauthAccount is spliced into
// ~/.claude.json, and a completed switch is appended to the switch
// history.
func Switch(selector string, opts SwitchOptions) (*Result, error) {
	origin := opts.Origin
	if origin == (Origin{}) {
		origin = Origin{Trigger: "manual", Source: "cli"}
	}
	return switcher.SwitchToFrom(selector, opts.Force, origin)
}

// RotateOptions tune Rotate.
type RotateOptions struct {
	// Origin is recorded in the switch history. A zero Origin records a
	// rotation from the CLI, as `cswap switch` with no account does.
	Origin Origin
}

// Rotate advances to the next switchable account in slot order, skipping
// disabled accounts, accounts without stored credentials, and accounts
// whose token is permanently dead (each skip is reported as a warning).
func Rotate(opts RotateOptions) (*Result, error) {
	origin := opts.Origin
	if origin == (Origin{}) {
		origin = Origin{Trigger: "rotate", Source: "cli"}
	}
	return switcher.RotateFrom(origin)
}
