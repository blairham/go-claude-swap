// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package swap

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/blairham/go-claude-swap/internal/oauth"
	"github.com/blairham/go-claude-swap/internal/switcher"
)

// LoginPrompt is what a LoginUI shows the user.
type LoginPrompt struct {
	// URL is Claude's authorize page for this login attempt. After
	// approving, the page shows a code to paste back.
	URL string
	// Selector is the account the login must match ("" for any): the user
	// should log in as that account.
	Selector string
}

// LoginUI drives the interactive half of Login. The cswap CLI implements it
// with terminal prompts; a TUI can implement it with its own views.
type LoginUI interface {
	// PromptCode shows p (typically: print or open p.URL) and returns the
	// authorization code the user pasted back. An error aborts the login.
	PromptCode(ctx context.Context, p LoginPrompt) (string, error)
}

// LoginOptions tune Login.
type LoginOptions struct {
	// Client is the HTTP client for the token exchange; nil means
	// http.DefaultClient.
	Client *http.Client
}

// LoginResult reports where a fresh login landed: its slot and email,
// whether a new roster row was created, and whether the account was live so
// the live credential was replaced too.
type LoginResult = switcher.LoginResult

// Errors Login returns when the token exchange fails.
var (
	// ErrLoginCodeMismatch means the pasted code is empty or belongs to another
	// login attempt. Start a new Login.
	ErrLoginCodeMismatch = errors.New(
		"the pasted code does not belong to this login attempt — run 'cswap login' again and paste the fresh code",
	)
	// ErrLoginTransient means a network problem or an expired code; retrying
	// may succeed.
	ErrLoginTransient = errors.New("the token exchange failed (network problem or expired code) — try again")
)

// LoginRejectedError is returned when the token endpoint rejects the code
// permanently.
type LoginRejectedError struct {
	// Kind is the endpoint's error classification.
	Kind string
}

// Error implements error.
func (e *LoginRejectedError) Error() string {
	return fmt.Sprintf("the token endpoint rejected the code (%s)", e.Kind)
}

// Login logs an account in through Claude's OAuth PKCE (paste-a-code) flow
// and stores the credential in its slot: a new account is added, an
// existing one is repaired. selector, when non-empty, asserts which account
// the login must be. The live Claude Code login is only touched when the
// account is the live one. A running engine is woken on success.
func Login(ctx context.Context, selector string, ui LoginUI, opts LoginOptions) (*LoginResult, error) {
	pkce, err := oauth.NewPKCE()
	if err != nil {
		return nil, err
	}
	pasted, err := ui.PromptCode(ctx, LoginPrompt{URL: pkce.AuthorizeRequestURL(), Selector: selector})
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	client := opts.Client
	if client == nil {
		client = http.DefaultClient
	}
	outcome := oauth.ExchangeCode(client, pasted, pkce, time.Now)
	switch outcome.Err {
	case oauth.ErrNone:
	case oauth.ErrStateMismatch:
		return nil, ErrLoginCodeMismatch
	case oauth.ErrTransient:
		return nil, ErrLoginTransient
	default:
		return nil, &LoginRejectedError{Kind: string(outcome.Err)}
	}
	raw, err := oauth.MarshalBlob(outcome.Blob)
	if err != nil {
		return nil, err
	}
	res, err := switcher.StoreLogin(selector, string(raw), outcome.Identity)
	if err != nil {
		return nil, err
	}
	// A new account, or a relogin that revives a credential-dead one, is a
	// candidate the running loop should see now.
	wake()
	return res, nil
}
