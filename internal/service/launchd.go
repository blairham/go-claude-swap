// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package service

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/blairham/go-claude-swap/internal/account"
)

func plistPath(label string) string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", label+".plist")
}

// RenderPlist produces cswap's own LaunchAgent definition for exe.
func RenderPlist(exe string, extraArgs []string) string {
	// --log-file makes the loop own (and rotate) the log; launchd's own
	// redirect below still catches anything printed before it is open.
	return RenderPlistSpec(Spec{
		Label:   Label,
		Args:    append([]string{exe, autoCmd, "--log-file", LogPath()}, extraArgs...),
		LogPath: LogPath(),
	})
}

// RenderPlistSpec produces the LaunchAgent definition for spec. RunAtLoad
// starts the loop at login (which follows every reboot); KeepAlive restarts
// it if it exits for any reason.
func RenderPlistSpec(spec Spec) string {
	args := spec.Args
	var sb strings.Builder
	sb.WriteString(xml.Header)
	sb.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + xmlEscape(spec.Label) + `</string>
	<key>ProgramArguments</key>
	<array>
`)
	for _, a := range args {
		sb.WriteString("\t\t<string>" + xmlEscape(a) + "</string>\n")
	}
	sb.WriteString(`	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>ThrottleInterval</key>
	<integer>30</integer>
	<key>ProcessType</key>
	<string>Background</string>
	<key>StandardOutPath</key>
	<string>` + xmlEscape(spec.logPath()) + `</string>
	<key>StandardErrorPath</key>
	<string>` + xmlEscape(spec.logPath()) + `</string>
</dict>
</plist>
`)
	return sb.String()
}

func xmlEscape(s string) string {
	var sb strings.Builder
	_ = xml.EscapeText(&sb, []byte(s))
	return sb.String()
}

func installLaunchd(spec Spec) (string, error) {
	path := plistPath(spec.Label)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	// Stop a previous generation first so launchd reloads the new plist.
	bestEffort("launchctl", "bootout", domainTarget()+"/"+spec.Label)

	if err := account.WriteFileAtomic(path, []byte(RenderPlistSpec(spec)), 0o644); err != nil {
		return "", err
	}
	// Modern interface first; fall back to the legacy one for older macOS.
	if _, err := run("launchctl", "bootstrap", domainTarget(), path); err != nil {
		if _, lerr := run("launchctl", "load", "-w", path); lerr != nil {
			return "", fmt.Errorf("launchctl could not load %s: %w", path, err)
		}
	}
	return fmt.Sprintf(
		"Installed LaunchAgent %s\n  plist: %s\n  log:   %s\nIt runs at login, restarts on crash, and survives reboots.",
		spec.Label,
		path,
		spec.logPath(),
	), nil
}

func uninstallLaunchd(spec Spec) (string, error) {
	path := plistPath(spec.Label)
	bestEffort("launchctl", "bootout", domainTarget()+"/"+spec.Label)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return "Uninstalled LaunchAgent " + spec.Label, nil
}

// statusLaunchd describes the agent's state; a failure to read it is
// itself a state ("not installed", "not loaded"), never an error.
func statusLaunchd(spec Spec) string {
	if _, err := os.Stat(plistPath(spec.Label)); err != nil {
		return "not installed"
	}
	out, err := run("launchctl", "print", domainTarget()+"/"+spec.Label)
	if err != nil {
		return "installed but not loaded (log: " + spec.logPath() + ")"
	}
	return launchdSummary(out)
}

func domainTarget() string {
	return "gui/" + strconv.Itoa(os.Getuid())
}
