// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package swap

import (
	"context"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/blairham/go-claude-swap/internal/autoswitch"
	"github.com/blairham/go-claude-swap/internal/notify"
	"github.com/blairham/go-claude-swap/internal/paths"
	"github.com/blairham/go-claude-swap/internal/settings"
	"github.com/blairham/go-claude-swap/pkg/swapapi"
)

// AutoConfig tunes the auto-switch engine: threshold, poll interval,
// cooldown, hysteresis, strategy ("best", "consume-first", "balance"),
// whether API-key accounts are candidates, the watched models, and dry
// run. Out-of-range values are clamped by NewAuto with a config-warning
// event each.
type AutoConfig = autoswitch.Config

// AutoConfigFromSettings is the engine configuration settings.json
// describes, defaults filled in.
func AutoConfigFromSettings() AutoConfig {
	return autoswitch.ConfigFromSettings()
}

// Event is one engine event: its kind ("poll", "switch", "no-switch",
// "sleep", "error", "config-warning", ...), time, and fields. Human renders
// it as a log line.
type Event = autoswitch.Event

// EventSink receives engine events. Emit is called from the engine's
// goroutine and must not block for long.
type EventSink = autoswitch.EventSink

// Outcome is a single tick's result; it doubles as `cswap auto --once`'s
// exit code.
type Outcome = autoswitch.Outcome

// Outcome values.
const (
	OutcomeSwitched = autoswitch.OutcomeSwitched
	OutcomeError    = autoswitch.OutcomeError
	OutcomeNoAction = autoswitch.OutcomeNoAction
	OutcomeBlocked  = autoswitch.OutcomeBlocked
)

// DefaultHeartbeat is how often NewQuietSink lets an unchanged poll through.
const DefaultHeartbeat = autoswitch.DefaultHeartbeat

// NewJSONSink writes every event to w as one JSON object per line.
func NewJSONSink(w io.Writer) EventSink { return autoswitch.NewJSONSink(w) }

// NewHumanSink writes every event to w as a human-readable line.
func NewHumanSink(w io.Writer) EventSink { return autoswitch.NewHumanSink(w) }

// NewQuietSink passes next only the events that say something new, plus an
// unchanged poll once per heartbeat (<= 0 means DefaultHeartbeat).
func NewQuietSink(next EventSink, heartbeat time.Duration) EventSink {
	return autoswitch.NewQuietSink(next, heartbeat)
}

// NewNotifySink passes every event to next and raises desktop notifications
// for the ones the autoswitch.notify setting selects. Put it outermost, so
// it also sees polls a quiet sink drops.
func NewNotifySink(next EventSink) EventSink {
	return autoswitch.NewNotifySink(next, settings.Load().String("autoswitch.notify"), notify.Desktop())
}

// Auto hosts the auto-switch engine: the loop that watches the live
// account's usage and switches near its limit, recording each switch in
// the history. While Run is looping it holds the engine presence lock and
// so owns the usage request budget; only one Auto should run per machine.
type Auto struct {
	engine *autoswitch.Engine
	bcast  *swapapi.Broadcast
	srv    *swapapi.Server
	mu     sync.Mutex
}

// AutoOptions tune NewAuto.
type AutoOptions struct {
	// Sink receives every event; nil discards them (Subscribe still sees
	// them).
	Sink EventSink
	// Client is the HTTP client for usage and token requests; nil means
	// http.DefaultClient.
	Client *http.Client
}

// NewAuto builds an engine over cfg. Subscribe adds live followers
// alongside opts.Sink.
func NewAuto(cfg AutoConfig, opts AutoOptions) *Auto {
	bcast := swapapi.NewBroadcast(opts.Sink)
	engine := autoswitch.NewEngine(cfg, bcast)
	engine.Client = opts.Client
	return &Auto{engine: engine, bcast: bcast}
}

// Config returns the engine's effective configuration, after clamping.
func (a *Auto) Config() AutoConfig {
	return a.engine.Config
}

// Serve starts the gRPC control API (status, event stream, wake) on the
// control socket in the backup root, which the TUI and `cswap service
// status` probe. It fails when another live loop already serves it. Close
// stops it.
func (a *Auto) Serve(version string) error {
	srv, err := swapapi.Serve(paths.SocketPath(), a.engine, a.bcast, version)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.srv = srv
	a.mu.Unlock()
	return nil
}

// Close stops the control API if Serve started it. It does not stop Run;
// cancel Run's context for that.
func (a *Auto) Close() {
	a.mu.Lock()
	srv := a.srv
	a.srv = nil
	a.mu.Unlock()
	if srv != nil {
		srv.Stop()
	}
}

// Run ticks until ctx is canceled, then returns nil. Ticks are spaced by
// the configured interval with jitter, and stretched to the earliest reset
// when every account is exhausted; Wake cuts a sleep short.
func (a *Auto) Run(ctx context.Context) error {
	return a.engine.Run(ctx)
}

// RunOnce performs a single tick.
func (a *Auto) RunOnce() Outcome {
	return a.engine.RunOnce()
}

// Wake makes a running loop tick now. Safe from any goroutine; concurrent
// requests coalesce. Pass it to SetWaker when the engine runs in-process.
func (a *Auto) Wake() {
	a.engine.Wake()
}

// LatestSnapshots returns the snapshots the most recent tick collected and
// when; (nil, zero) before the first tick. Reading them spends no usage
// requests. Treat the pointed-to accounts and usage as read-only.
func (a *Auto) LatestSnapshots() ([]Snapshot, time.Time) {
	return a.engine.LatestSnapshots()
}

// Subscribe follows the engine's events from now on. A subscriber that
// falls behind drops events rather than stall the engine. Call the
// returned function to unsubscribe; it closes the channel.
func (a *Auto) Subscribe() (<-chan Event, func()) {
	return a.bcast.Subscribe()
}

// ControlStatus is what a running loop reports over the control socket:
// version, dry run, threshold, interval, strategy and start time.
type ControlStatus = swapapi.GetStatusResponse

// ProbeControl asks the control socket whether a live loop serves it,
// returning its status when one answers within timeout.
func ProbeControl(timeout time.Duration) (*ControlStatus, bool) {
	return swapapi.Probe(timeout)
}

// ControlSocketPath is the control API's unix socket in the backup root.
func ControlSocketPath() string {
	return paths.SocketPath()
}
