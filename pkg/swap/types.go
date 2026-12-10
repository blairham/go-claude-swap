// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package swap

import (
	"github.com/blairham/go-claude-swap/internal/account"
	"github.com/blairham/go-claude-swap/internal/claudecfg"
	"github.com/blairham/go-claude-swap/internal/switcher"
	"github.com/blairham/go-claude-swap/internal/usage"
)

// Account is one managed account's roster row: email, organization, alias,
// whether it is held out of auto-rotation, and its kind.
type Account = account.Account

// Roster is the managed-account list (sequence.json): accounts by slot, the
// slot order, and which slot cswap last activated. Resolve turns a
// selector (slot number, alias or email) into a slot.
type Roster = account.Sequence

// Identity is the account Claude Code is logged in as, read from
// oauthAccount in ~/.claude.json.
type Identity = claudecfg.Identity

// Snapshot is one account's assembled usage view: its roster row, whether
// it is the live account, the usage status, decision-grade usage (nil when
// stale), the last good usage for display and its age.
type Snapshot = switcher.Snapshot

// UsageStatus classifies why usage is, or is not, available for an account.
type UsageStatus = switcher.UsageStatus

// UsageStatus values.
const (
	StatusOK                  = switcher.StatusOK
	StatusTokenExpired        = switcher.StatusTokenExpired
	StatusAPIKey              = switcher.StatusAPIKey
	StatusKeychainUnavailable = switcher.StatusKeychainUnavailable
	StatusReloginRequired     = switcher.StatusReloginRequired
	StatusNoCredentials       = switcher.StatusNoCredentials
	StatusUnavailable         = switcher.StatusUnavailable
)

// Usage is one account's normalized rate-limit usage: the 5-hour and 7-day
// windows, per-model weekly windows (Scoped, named by model), and spend.
type Usage = usage.Usage

// Window is one usage window: utilization percent, its reset time
// (RFC 3339) and, for a per-model window, the model's name.
type Window = usage.Window

// Spend is an account's extra-usage spend against its limit.
type Spend = usage.Spend

// Ref names an account by slot and email.
type Ref struct {
	Email string
	Slot  int
}
