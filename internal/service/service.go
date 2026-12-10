// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

// Package service installs the auto-switch loop as a login service that
// runs continuously and restarts on crash and reboot: a launchd
// LaunchAgent on macOS, a systemd user unit on Linux.
//
// A user-level service (not a root daemon) is deliberate: on macOS the
// Keychain is only unlockable inside the user's login session, and on both
// platforms the service must see the user's $HOME.
package service

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/blairham/go-claude-swap/internal/paths"
)

// Label identifies the service to launchd/systemd.
const Label = "com.blairham.cswap-auto"

// LogPath is where the service's stdout/stderr goes.
func LogPath() string { return filepath.Join(paths.BackupRoot(), "cswap-auto.log") }

// goos selects the service backend. A variable rather than runtime.GOOS
// so tests can exercise both backends on either CI runner.
var goos = runtime.GOOS

// run executes an external service-manager command (launchctl, systemctl)
// and returns its combined output. Swapped out in tests so they never touch
// the real launchd or systemd.
var run = func(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

// Supported reports whether service management works on this platform.
func Supported() bool {
	return goos == "darwin" || goos == "linux"
}

// executable resolves the running binary's absolute path; the service must
// point at a stable location, not a relative invocation.
func executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// bestEffort runs a command whose failure means the state wanted already
// holds: bootout fails when nothing is loaded, disable when the unit is not
// enabled, and daemon-reload after the unit file is gone only delays systemd
// noticing.
func bestEffort(name string, args ...string) {
	_, _ = run(name, args...) //nolint:errcheck // see the doc comment
}

// autoCmd is the cswap subcommand the login service runs.
const autoCmd = "auto"

// Spec describes one login service: what to name it and what to run. The
// default (DefaultSpec) is cswap's own `cswap auto` loop; another binary
// that hosts the same engine installs itself by passing its own Spec.
type Spec struct {
	Label       string
	Unit        string
	Description string
	LogPath     string
	Args        []string
}

// DefaultSpec is cswap's own service for exe: `exe auto` with extraArgs
// appended (on launchd, after --log-file so the loop owns the log).
func DefaultSpec(exe string, extraArgs []string) Spec {
	args := []string{exe, autoCmd}
	if goos == "darwin" {
		// --log-file makes the loop own (and rotate) the log; launchd's own
		// redirect still catches anything printed before it is open.
		args = append(args, "--log-file", LogPath())
	}
	return Spec{
		Label:       Label,
		Unit:        unitName,
		Description: "cswap auto-switch loop (Claude Code account rotation)",
		Args:        append(args, extraArgs...),
		LogPath:     LogPath(),
	}
}

func (s Spec) logPath() string {
	if s.LogPath != "" {
		return s.LogPath
	}
	return LogPath()
}

func (s Spec) validate() error {
	if len(s.Args) == 0 || s.Args[0] == "" {
		return fmt.Errorf("service spec has no program to run")
	}
	if goos == "darwin" && s.Label == "" {
		return fmt.Errorf("service spec has no launchd label")
	}
	if goos == "linux" && s.Unit == "" {
		return fmt.Errorf("service spec has no systemd unit name")
	}
	return nil
}

// Install writes cswap's own service definition and starts it. extraArgs
// are appended to `cswap auto` (e.g. --json).
func Install(extraArgs []string) (string, error) {
	if !Supported() {
		return "", fmt.Errorf("service install is not supported on %s", goos)
	}
	if err := refuseBrew(Spec{Label: Label, Unit: unitName}); err != nil {
		return "", err
	}
	exe, err := executable()
	if err != nil {
		return "", fmt.Errorf("cannot resolve the cswap binary path: %w", err)
	}
	return install(DefaultSpec(exe, extraArgs))
}

// InstallSpec writes the service definition for spec and starts it.
func InstallSpec(spec Spec) (string, error) {
	if !Supported() {
		return "", fmt.Errorf("service install is not supported on %s", goos)
	}
	if err := refuseBrew(spec); err != nil {
		return "", err
	}
	return install(spec)
}

// install validates spec and hands it to the backend; the brew refusal has
// already run.
func install(spec Spec) (string, error) {
	if err := spec.validate(); err != nil {
		return "", err
	}
	if err := paths.EnsureDirs(); err != nil {
		return "", err
	}
	if goos == "darwin" {
		return installLaunchd(spec)
	}
	return installSystemd(spec)
}

// refuseBrew refuses to stack a second loop on a Homebrew-managed one: it
// would compete for the usage request budget and the control socket.
func refuseBrew(spec Spec) error {
	if b := detectBrew(); b.Present() {
		return fmt.Errorf("the Homebrew-managed service %s is already set up (%s); "+
			"it runs the same `cswap auto` loop, so installing %s too would run two. "+
			"Manage it with `brew services`, or run `brew services stop cswap` first if you want cswap's own service instead",
			b.Name, b.Where, ownName(spec))
	}
	return nil
}

// Uninstall stops cswap's own service and removes its definition.
func Uninstall() (string, error) {
	return UninstallSpec(Spec{Label: Label, Unit: unitName})
}

// UninstallSpec stops the service spec names and removes its definition.
// It only ever touches that service; a Homebrew-managed one belongs to
// `brew services`, so it is pointed at rather than removed.
func UninstallSpec(spec Spec) (string, error) {
	if !Supported() {
		return "", fmt.Errorf("service uninstall is not supported on %s", goos)
	}
	b := detectBrew()
	if !ownInstalled(spec) && b.Present() {
		return "", fmt.Errorf("%s is not installed; the running loop is the Homebrew-managed service %s (%s). "+
			"Stop it with `brew services stop cswap`", ownName(spec), b.Name, b.Where)
	}
	var msg string
	var err error
	if goos == "darwin" {
		msg, err = uninstallLaunchd(spec)
	} else {
		msg, err = uninstallSystemd(spec)
	}
	if err == nil && b.Present() {
		msg += "\nThe Homebrew-managed service " + b.Name + " is still set up; stop it with `brew services stop cswap`."
	}
	return msg, err
}

// ownName names spec's service for the current backend.
func ownName(spec Spec) string {
	if goos == "darwin" {
		return "LaunchAgent " + spec.Label
	}
	return "systemd user unit " + spec.Unit
}

// ownInstalled reports whether spec's service definition exists.
func ownInstalled(spec Spec) bool {
	p := unitPath(spec.Unit)
	if goos == "darwin" {
		p = plistPath(spec.Label)
	}
	_, err := os.Stat(p)
	return err == nil
}

// Status returns a human-readable status of cswap's own service and a
// Homebrew-managed one, since either can be what runs the loop.
func Status() (string, error) {
	return StatusSpec(Spec{Label: Label, Unit: unitName})
}

// StatusSpec is Status for the service spec names.
func StatusSpec(spec Spec) (string, error) {
	if !Supported() {
		return "", fmt.Errorf("service status is not supported on %s", goos)
	}
	own := statusSystemd
	if goos == "darwin" {
		own = statusLaunchd
	}
	out := ownName(spec) + ": " + own(spec)
	if b := detectBrew(); b.Present() {
		out += "\nHomebrew service " + b.Name + ": " + b.State + "\n  " + b.Where +
			"\n  managed by `brew services` (stop with `brew services stop cswap`)"
	} else {
		out += "\nHomebrew service: not installed"
	}
	return out, nil
}
