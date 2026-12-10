// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

// Package swap is the supported library surface of cswap's account-switching
// engine: everything the cswap CLI does — managing the roster, logging
// accounts in, switching, reading usage, transferring accounts, directory
// mappings, session mode, history, settings and the auto-switch loop — is
// available here so another Go program can do it natively, without running
// the cswap binary. The cswap CLI is a thin layer over this package.
//
// # On-disk compatibility
//
// This package reads and writes exactly the state the cswap CLI and the
// Python claude-swap do, so all three can coexist on one machine:
//
//   - The backup root is ~/.claude-swap-backup on macOS and Windows, and
//     $XDG_DATA_HOME/claude-swap (default ~/.local/share/claude-swap) on
//     Linux. It holds sequence.json (the roster), settings.json,
//     mappings.json, switch-history.jsonl, configs/, credentials/,
//     sessions/ (session-mode profiles), cache/usage.json (the shared usage
//     cache) and autoswitch_state.json.
//   - On macOS, stored credentials live in the login Keychain under the
//     generic-password service "claude-swap" (account
//     "account-<slot>-<email>"), and Claude Code's live login under
//     "Claude Code-credentials" (OAuth) or "Claude Code" (managed API key).
//     Setting CSWAP_DISABLE_KEYCHAIN=1 forces the file backend everywhere,
//     which is what tests must do.
//   - Every mutation takes cswap's flock on <backup root>/.lock, then Claude
//     Code's own proper-lockfile directory locks around its credential and
//     ~/.claude.json, always in that order, and rolls back completed steps
//     in reverse on failure. Only oauthAccount in ~/.claude.json is spliced
//     per account; every other key is machine state and survives a switch.
//
// # Usage request budget
//
// The usage endpoint allows roughly 28 requests per trailing hour per
// identity. Only one process on a machine should own that budget: the one
// running the auto-switch engine (see Auto). Every other reader passes
// UsageOptions.StoreOnly, which serves the shared cache and never makes a
// usage request; EngineRunning reports whether an engine already owns it.
//
// # Waking a running engine
//
// Roster changes that can give the auto-switch loop a new candidate (Add,
// AddToken, Login, enabling an account, an Import that wrote accounts) wake
// it, by default over the control socket. SetWaker replaces that, for
// example with Auto.Wake when the engine runs in the same process.
package swap
