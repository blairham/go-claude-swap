// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package swap

import (
	"sync"
	"time"

	"github.com/blairham/go-claude-swap/pkg/swapapi"
)

var (
	wakeMu sync.Mutex
	waker  = func() { WakeRunningEngine() }
)

// SetWaker replaces how roster changes wake the auto-switch engine and
// returns a function restoring the previous one. The default,
// WakeRunningEngine, pings the control socket; a process that runs the
// engine itself can pass its Auto.Wake, and tests pass a stub. nil disables
// waking.
func SetWaker(fn func()) (restore func()) {
	wakeMu.Lock()
	defer wakeMu.Unlock()
	prev := waker
	waker = fn
	return func() {
		wakeMu.Lock()
		defer wakeMu.Unlock()
		waker = prev
	}
}

// wake tells a running engine the roster changed, so an account that just
// became usable is considered now rather than after the loop's current
// sleep — which can be an hour when every account is exhausted.
func wake() {
	wakeMu.Lock()
	fn := waker
	wakeMu.Unlock()
	if fn != nil {
		fn()
	}
}

// WakeRunningEngine asks an auto-switch loop serving the control socket to
// tick now. It is silent, and returns false, when no loop answers within a
// second.
func WakeRunningEngine() bool {
	return swapapi.Wake(time.Second)
}
