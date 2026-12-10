// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/cli"

	"github.com/blairham/go-claude-swap/pkg/swap"
)

// launchClaude hands the terminal to claude and returns only on failure
// (or, on Windows, with claude's exit code). A variable so tests never
// launch the real claude.
var launchClaude = execClaude

// RunCommand launches Claude Code as a stored account in this terminal.
type RunCommand struct {
	UI cli.Ui
}

// RunFlags for cswap run.
type RunFlags struct {
	NoShare        bool `long:"no-share"        description:"Don't share ~/.claude customizations into the session profile"`
	ShareHistory   bool `long:"share-history"   description:"Share ~/.claude conversation history (projects/, history.jsonl) with the session"`
	RequireSession bool `long:"require-session" description:"Refuse to launch on the default login"`
}

// Help text.
func (c *RunCommand) Help() string {
	return `Usage: cswap run [options] [<number|alias|email>] [-- <claude args>...]

Launch Claude Code as a stored account in this terminal only. The account
gets its own persistent profile under <backup dir>/sessions/, used as
CLAUDE_CONFIG_DIR, so the default login — and every other terminal and the
IDE extension — is left untouched. Profiles are shared with the Python
claude-swap's 'cswap run'.

With no account, the current directory's mapping decides (see 'cswap map');
an unmapped directory launches plain claude on the default login.

By default settings.json, keybindings.json, CLAUDE.md, skills/, commands/
and agents/ from ~/.claude are linked into the profile. Variables that
would override the account (ANTHROPIC_API_KEY and friends) are dropped for
the session. User-scope MCP servers (mcpServers in ~/.claude.json) are
mirrored into the profile; definitions the profile had of its own are saved
once to .cswap-mcp-displaced.json in the profile.

--share-history additionally links ~/.claude/projects (what 'claude
--resume' lists) and ~/.claude/history.jsonl, so every account sees one
conversation history. History the profile already accumulated is merged
into ~/.claude first (only while no Claude Code runs in the profile).
Not supported on Windows.

Examples:
  cswap run 2
  cswap run work -- --resume
  cswap run 2 --share-history
  cswap run                           # use this directory's mapping

Options:
      --no-share         Don't share ~/.claude customizations or MCP
                         servers into the profile (and remove previously
                         shared ones)
      --share-history    Share ~/.claude conversation history with the
                         profile
      --require-session  Refuse to launch when the account is already the
                         default login, instead of running plain claude on it
`
}

// Synopsis line.
func (c *RunCommand) Synopsis() string {
	return "Run Claude Code as an account in this terminal only"
}

// Run executes the command.
func (c *RunCommand) Run(args []string) int {
	head, tail := args, []string(nil)
	if i := slices.Index(args, "--"); i >= 0 {
		head, tail = args[:i], args[i+1:]
	}
	var opts RunFlags
	remaining, stop, code := parseFlags(c.UI, c.Help(), &opts, head)
	if stop {
		return code
	}
	if len(remaining) > 1 {
		c.UI.Error(
			"Error: unexpected arguments " + strings.Join(remaining[1:], " ") + " (pass claude's own arguments after --)",
		)
		return 1
	}

	selector := ""
	if len(remaining) == 1 {
		selector = remaining[0]
	}
	plan, err := swap.PrepareRun(selector, swap.RunOptions{
		NoShare:        opts.NoShare,
		ShareHistory:   opts.ShareHistory,
		RequireSession: opts.RequireSession,
		Args:           tail,
	})
	switch {
	case errors.Is(err, swap.ErrShareHistoryUnsupported):
		c.UI.Error(
			"Error: --share-history is not supported on Windows yet: sharing uses re-synced copies there, which would fork the history instead of sharing it.",
		)
		return 1
	case errors.Is(err, swap.ErrClaudeNotFound):
		c.UI.Error("Error: 'claude' was not found on PATH. Install Claude Code first.")
		return 1
	case err != nil:
		c.UI.Error("Error: " + err.Error())
		return 1
	}

	switch {
	case plan.MissingMappedEmail != "":
		c.UI.Warn(fmt.Sprintf("Mapped account %s no longer exists — launching the default account.", plan.MissingMappedEmail))
		return c.launch(plan)
	case plan.Unmapped:
		c.UI.Output(fmt.Sprintf("No account mapped for %s — launching the default account.", plan.Dir))
		return c.launch(plan)
	}
	for _, n := range plan.Notes {
		c.UI.Warn(n)
	}
	if !plan.Session {
		return c.launch(plan)
	}
	if len(plan.Scrubbed) > 0 {
		c.UI.Warn(
			fmt.Sprintf(
				"Ignoring %s for this session — it would override the selected account inside Claude Code.",
				strings.Join(plan.Scrubbed, ", "),
			),
		)
	}
	c.UI.Output(fmt.Sprintf("Launching Account-%d (%s) [session mode]", plan.Account.Slot, plan.Account.Email))
	return c.launch(plan)
}

// launch hands the terminal to the planned claude. The plan's Dir is the
// current directory, so there is nothing to chdir to.
func (c *RunCommand) launch(plan *swap.RunPlan) int {
	code, err := launchClaude(plan.Path, plan.Argv[1:], plan.Env)
	if err != nil {
		c.UI.Error("Error: launching claude: " + err.Error())
		return 1
	}
	return code
}
