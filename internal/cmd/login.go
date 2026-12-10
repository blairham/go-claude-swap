// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"

	"github.com/hashicorp/cli"

	"github.com/blairham/go-claude-swap/pkg/swap"
)

// LoginCommand re-authenticates an account (or adds a new one) via the
// OAuth flow, without touching the live Claude Code session unless the
// account being re-logged-in is the active one.
type LoginCommand struct {
	UI cli.Ui
}

// LoginFlags for cswap login.
type LoginFlags struct {
	NoBrowser bool `long:"no-browser" description:"Print the login URL instead of opening a browser"`
}

// Help text.
func (c *LoginCommand) Help() string {
	return `Usage: cswap login [options] [<number|alias|email>]

Log an account in through Claude's OAuth flow and store the credentials in
its slot. Use it to repair an account whose stored token has died, or to add
a new account without logging the current one out.

A browser opens on Claude's login page; after approving, paste the code it
shows back into the terminal. With an argument, the login must match that
account. If the account is the currently active one, the live credential is
replaced too; otherwise the live Claude Code session is left untouched.

Options:
      --no-browser  Print the login URL instead of opening a browser
`
}

// Synopsis line.
func (c *LoginCommand) Synopsis() string {
	return "Re-authenticate or add an account via the OAuth flow"
}

// Run executes the command.
func (c *LoginCommand) Run(args []string) int {
	var opts LoginFlags
	remaining, stop, code := parseFlags(c.UI, c.Help(), &opts, args)
	if stop {
		return code
	}
	selector := ""
	if len(remaining) > 1 {
		c.UI.Error("Usage: cswap login [<number|alias|email>]")
		return 1
	}
	if len(remaining) == 1 {
		selector = remaining[0]
	}

	res, err := swap.Login(
		context.Background(),
		selector,
		&cliLoginUI{ui: c.UI, noBrowser: opts.NoBrowser},
		swap.LoginOptions{},
	)
	if err != nil {
		c.UI.Error("Error: " + err.Error())
		return 1
	}

	if res.Created {
		c.UI.Output(fmt.Sprintf("Added Account-%d (%s)", res.Slot, res.Email))
	} else {
		c.UI.Output(fmt.Sprintf("Re-authenticated Account-%d (%s)", res.Slot, res.Email))
	}
	if res.Activated {
		c.UI.Output("It is the active account, so the live credential was updated too.")
		c.UI.Output("Restart Claude Code to apply immediately — a running instance picks it up within ~30s.")
	} else {
		c.UI.Output(fmt.Sprintf("Run 'cswap switch %d' to make it the active account.", res.Slot))
	}
	return 0
}

// cliLoginUI shows the authorize URL in the terminal (opening a browser
// unless told not to) and reads the pasted code from it.
type cliLoginUI struct {
	ui        cli.Ui
	noBrowser bool
}

// PromptCode implements swap.LoginUI.
func (l *cliLoginUI) PromptCode(_ context.Context, p swap.LoginPrompt) (string, error) {
	l.ui.Output("Log in on Claude's login page, then paste the code it shows you here.")
	if p.Selector != "" {
		l.ui.Output(fmt.Sprintf("Make sure to log in as the account for %q.", p.Selector))
	}
	l.ui.Output("")
	l.ui.Output("  " + p.URL)
	l.ui.Output("")
	if !l.noBrowser {
		openBrowser(p.URL)
	}
	return l.ui.Ask("Authorization code:")
}

// openBrowser is best-effort: the URL is already printed for manual use.
func openBrowser(url string) {
	switch runtime.GOOS {
	case "darwin":
		_ = exec.Command("open", url).Start()
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
}
