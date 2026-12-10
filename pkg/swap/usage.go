// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package swap

import (
	"net/http"
	"time"

	"github.com/blairham/go-claude-swap/internal/account"
	"github.com/blairham/go-claude-swap/internal/autoswitch"
	"github.com/blairham/go-claude-swap/internal/settings"
	"github.com/blairham/go-claude-swap/internal/switcher"
)

// UsageOptions tune how usage is collected.
type UsageOptions struct {
	Client    *http.Client
	Models    []string
	StoreOnly bool
}

func (o UsageOptions) collector() *switcher.Collector {
	models := o.Models
	if models == nil {
		models = settings.Load().ResolvedModels()
	}
	return &switcher.Collector{Client: o.Client, StoreOnly: o.StoreOnly, Models: models}
}

// List returns the roster and one usage snapshot per managed account, in
// slot order. Without StoreOnly it fetches usage within the request budget
// (cached rows are served while fresh) and refreshes expired tokens of
// inactive accounts; the live account's token is never refreshed, since
// Claude Code owns it.
func List(opts UsageOptions) (*Roster, []Snapshot, error) {
	seq, err := account.Load()
	if err != nil {
		return nil, nil, err
	}
	return seq, opts.collector().Collect(seq), nil
}

// EngineRunning reports whether an auto-switch loop on this machine holds
// the engine presence lock, and so owns the usage request budget. A probe,
// not a lock: callers use it to choose StoreOnly.
func EngineRunning() bool {
	return autoswitch.EngineRunning()
}

// TokenStatusLines renders source-labeled OAuth token diagnostics for one
// snapshot: the live login's token, or a stored account's session profile
// and stored backup.
func TokenStatusLines(s Snapshot, now time.Time) []string {
	return switcher.TokenStatusLines(s, now)
}
