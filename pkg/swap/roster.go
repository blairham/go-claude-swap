// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package swap

import (
	"github.com/blairham/go-claude-swap/internal/account"
	"github.com/blairham/go-claude-swap/internal/claudecfg"
	"github.com/blairham/go-claude-swap/internal/switcher"
)

// LoadRoster reads the managed-account roster.
func LoadRoster() (*Roster, error) {
	return account.Load()
}

// AddOptions tune Add.
type AddOptions struct {
	Alias string
	Slot  int
}

// Add captures the current Claude Code login as a managed account. An
// account that is already managed has its stored credentials refreshed in
// place. A running engine is woken on success.
func Add(opts AddOptions) (Ref, error) {
	slot, email, err := switcher.Add(opts.Slot, opts.Alias)
	if err != nil {
		return Ref{}, err
	}
	wake()
	return Ref{Slot: slot, Email: email}, nil
}

// AddTokenOptions tune AddToken.
type AddTokenOptions struct {
	Email string
	Slot  int
}

// TokenResult reports a completed AddToken: the slot and email, whether the
// token was a managed API key, whether an existing account was updated in
// place, and the slot it was moved from (0 when not moved).
type TokenResult = switcher.TokenResult

// AddToken registers a long-lived OAuth setup-token (from `claude
// setup-token`) or a managed API key as an account, with no Claude Code
// login and no network call. A running engine is woken on success.
func AddToken(token string, opts AddTokenOptions) (*TokenResult, error) {
	res, err := switcher.AddToken(token, opts.Email, opts.Slot)
	if err != nil {
		return nil, err
	}
	wake()
	return res, nil
}

// Removed reports a completed removal: the account, how many directory
// mappings were pruned with it, and a warning when part of the cleanup
// failed after the account itself was removed.
type Removed = switcher.Removed

// Remove deletes a managed account's stored credentials, config backup,
// session profile, roster row and directory mappings. The account is not
// logged out anywhere. Confirming with the user is the caller's job.
func Remove(selector string) (*Removed, error) {
	return switcher.RemoveAccount(selector)
}

// SetDisabled holds an account out of auto-rotation (disabled true) or
// returns it (false). Disabled accounts stay valid explicit switch targets.
// Enabling wakes a running engine, since the account is a new candidate;
// disabling does not, as it is never a reason to switch sooner.
func SetDisabled(selector string, disabled bool) (Ref, error) {
	slot, email, err := switcher.SetDisabled(selector, disabled)
	if err != nil {
		return Ref{}, err
	}
	if !disabled {
		wake()
	}
	return Ref{Slot: slot, Email: email}, nil
}

// SetAlias sets an account's alias, or clears it when alias is "".
// Aliases are lowercase [a-z0-9_.-] and not purely numeric.
func SetAlias(selector, alias string) (Ref, error) {
	slot, email, err := switcher.SetAlias(selector, alias)
	if err != nil {
		return Ref{}, err
	}
	return Ref{Slot: slot, Email: email}, nil
}

// MoveResult reports a completed Move.
type MoveResult struct {
	OtherEmail string
	Swapped    bool
}

// Move relocates an account to slot, swapping with the account there.
func Move(selector string, slot int) (MoveResult, error) {
	swapped, other, err := switcher.Move(selector, slot)
	if err != nil {
		return MoveResult{}, err
	}
	return MoveResult{Swapped: swapped, OtherEmail: other}, nil
}

// StatusInfo describes the live Claude Code login.
type StatusInfo struct {
	Identity     *Identity
	Account      *Account
	Snapshot     *Snapshot
	Slot         int
	TotalManaged int
	Managed      bool
}

// Status reports the live login and, when it is managed, its usage. Usage
// collection follows opts (pass StoreOnly unless this process owns the
// usage budget). An unreadable ~/.claude.json reads as not logged in, as
// `cswap status` does.
func Status(opts UsageOptions) (*StatusInfo, error) {
	seq, err := account.Load()
	if err != nil {
		return nil, err
	}
	info := &StatusInfo{TotalManaged: len(seq.Accounts)}
	id, _ := claudecfg.ReadIdentity() //nolint:errcheck // an unreadable config reports as no active account, as cswap status always has
	if id == nil {
		return info, nil
	}
	info.Identity = id
	slot := seq.FindByIdentity(id.Email, id.OrganizationUUID)
	if slot == 0 {
		return info, nil
	}
	info.Managed, info.Slot, info.Account = true, slot, seq.Get(slot)
	for _, s := range opts.collector().Collect(seq) {
		if s.Slot == slot {
			info.Snapshot = &s
			break
		}
	}
	return info, nil
}
