// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package swap

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"github.com/blairham/go-claude-swap/internal/session"
	"github.com/blairham/go-claude-swap/internal/switcher"
)

// RunOptions tune PrepareRun.
type RunOptions struct {
	Dir            string
	ClaudePath     string
	Args           []string
	Environ        []string
	NoShare        bool
	ShareHistory   bool
	RequireSession bool
}

// RunPlan is everything needed to exec Claude Code for PrepareRun. The
// caller execs Argv with Env in Dir; nothing is held (no lock is taken
// across the exec).
type RunPlan struct {
	Account            Ref
	Path               string
	Dir                string
	ConfigDir          string
	MissingMappedEmail string
	Argv               []string
	Env                []string
	Notes              []string
	Scrubbed           []string
	Session            bool
	Unmapped           bool
}

// ErrShareHistoryUnsupported is returned for RunOptions.ShareHistory on
// Windows.
var ErrShareHistoryUnsupported = errors.New(
	"sharing history is not supported on Windows yet: sharing uses re-synced copies there, " +
		"which would fork the history instead of sharing it",
)

// ErrClaudeNotFound is returned when claude is not on PATH.
var ErrClaudeNotFound = errors.New("'claude' was not found on PATH; install Claude Code first")

// goos is runtime.GOOS; a variable so tests can exercise the Windows guard.
var goos = runtime.GOOS

// PrepareRun resolves the account for session mode and readies its
// persistent profile under <backup root>/sessions/ — reused when `claude
// auth status` vouches for it, otherwise seeded from the account's backup —
// without exec'ing anything. selector "" lets Dir's mapping decide; an
// unmapped directory runs plain claude on the default login, as does an
// account that already is the default login (unless RequireSession).
func PrepareRun(selector string, opts RunOptions) (*RunPlan, error) {
	if opts.ShareHistory && goos == "windows" {
		return nil, ErrShareHistoryUnsupported
	}
	claude := opts.ClaudePath
	if claude == "" {
		p, err := exec.LookPath("claude")
		if err != nil {
			return nil, ErrClaudeNotFound
		}
		claude = p
	}
	environ := opts.Environ
	if environ == nil {
		environ = os.Environ()
	}
	dir := opts.Dir
	if dir == "" {
		dir, _ = os.Getwd() //nolint:errcheck // without a directory no mapping matches, and the active account is used, as before
	}
	plan := &RunPlan{
		Path: claude,
		Argv: append([]string{claude}, opts.Args...),
		Env:  environ,
		Dir:  dir,
	}

	if selector == "" {
		var err error
		if selector, err = plan.mappedSelector(); err != nil {
			return nil, err
		}
		if selector == "" {
			return plan, nil
		}
	}

	sp, err := switcher.PrepareSession(selector, switcher.SessionOptions{
		Share:          !opts.NoShare,
		ShareHistory:   opts.ShareHistory,
		RequireSession: opts.RequireSession,
	})
	if err != nil {
		return nil, err
	}
	plan.Account = Ref{Slot: sp.Slot, Email: sp.Email}
	plan.Notes = sp.Notes
	if sp.Direct {
		return plan, nil
	}
	for _, v := range session.AuthOverrideEnv {
		if lookupEnv(environ, v) != "" {
			plan.Scrubbed = append(plan.Scrubbed, v)
		}
	}
	plan.Session = true
	plan.ConfigDir = sp.Dir
	plan.Env = append(session.ScrubbedEnv(environ), "CLAUDE_CONFIG_DIR="+sp.Dir)
	return plan, nil
}

// mappedSelector resolves the plan's directory mapping to a selector. ""
// with a nil error means the default login runs, and the plan says why.
func (p *RunPlan) mappedSelector() (string, error) {
	slot, email, err := switcher.SlotForDirectory(p.Dir)
	switch {
	case err != nil:
		return "", err
	case slot != 0:
		return strconv.Itoa(slot), nil
	case email != "":
		p.MissingMappedEmail = email
	default:
		p.Unmapped = true
	}
	return "", nil
}

// lookupEnv is os.Getenv over an explicit environment: the first entry wins.
func lookupEnv(env []string, name string) string {
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == name {
			return v
		}
	}
	return ""
}
