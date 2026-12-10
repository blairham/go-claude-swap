// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/blairham/go-claude-swap/internal/account"
)

const unitName = "cswap-auto.service"

func unitPath(unit string) string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "systemd", "user", unit)
}

// RenderUnit produces cswap's own systemd user unit for exe.
func RenderUnit(exe string, extraArgs []string) string {
	return RenderUnitSpec(Spec{
		Unit:        unitName,
		Description: "cswap auto-switch loop (Claude Code account rotation)",
		Args:        append([]string{exe, autoCmd}, extraArgs...),
	})
}

// RenderUnitSpec produces the systemd user unit for spec. Restart=always
// covers crashes; enabling it for default.target starts it at login.
func RenderUnitSpec(spec Spec) string {
	cmd := strings.Join(spec.Args, " ")
	return `[Unit]
Description=` + spec.Description + `
After=network-online.target

[Service]
ExecStart=` + cmd + `
Restart=always
RestartSec=30

[Install]
WantedBy=default.target
`
}

func installSystemd(spec Spec) (string, error) {
	path := unitPath(spec.Unit)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := account.WriteFileAtomic(path, []byte(RenderUnitSpec(spec)), 0o644); err != nil {
		return "", err
	}
	for _, args := range [][]string{
		{"daemon-reload"},
		{"enable", "--now", spec.Unit},
	} {
		if out, err := run("systemctl", append([]string{"--user"}, args...)...); err != nil {
			return "", fmt.Errorf("systemctl --user %s: %s: %w", strings.Join(args, " "), strings.TrimSpace(string(out)), err)
		}
	}
	msg := fmt.Sprintf(
		"Installed systemd user unit %s\n  unit: %s\nIt starts at login and restarts on crash.",
		spec.Unit,
		path,
	)
	msg += "\nTo also run before you log in (headless machines): loginctl enable-linger $USER"
	return msg, nil
}

func uninstallSystemd(spec Spec) (string, error) {
	bestEffort("systemctl", "--user", "disable", "--now", spec.Unit)
	if err := os.Remove(unitPath(spec.Unit)); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	bestEffort("systemctl", "--user", "daemon-reload")
	return "Uninstalled systemd user unit " + spec.Unit, nil
}

// statusSystemd describes the unit's state; like statusLaunchd it never
// fails, since "unknown" is an answer.
func statusSystemd(spec Spec) string {
	if _, err := os.Stat(unitPath(spec.Unit)); err != nil {
		return "not installed"
	}
	// is-active exits non-zero for every state but "active" and prints the
	// state either way, so its error says nothing the output does not.
	out, _ := run("systemctl", "--user", "is-active", spec.Unit) //nolint:errcheck // see above
	state := strings.TrimSpace(string(out))
	if state == "" {
		state = "unknown"
	}
	return state + " (journalctl --user -u " + spec.Unit + " for logs)"
}
