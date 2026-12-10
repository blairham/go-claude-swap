// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package swap

import (
	"github.com/blairham/go-claude-swap/internal/service"
)

// ServiceSpec names a login service (launchd label on macOS, systemd user
// unit on Linux) and the argv it runs. A program that hosts Auto installs
// itself as the always-on owner of the usage budget with its own spec.
type ServiceSpec = service.Spec

// DefaultServiceSpec is cswap's own service: `exe auto` plus autoArgs,
// labeled com.blairham.cswap-auto / cswap-auto.service. exe may be "" when
// the spec only names the service, for UninstallService and ServiceStatus.
func DefaultServiceSpec(exe string, autoArgs []string) ServiceSpec {
	return service.DefaultSpec(exe, autoArgs)
}

// InstallDefaultService installs the running executable as cswap's own
// service, running `auto` with autoArgs, and starts it.
func InstallDefaultService(autoArgs []string) (string, error) {
	return service.Install(autoArgs)
}

// InstallService writes spec's service definition and starts it; it starts
// at login and restarts on crash. It refuses while the Homebrew-managed
// cswap service is set up, since two loops would compete for the usage
// budget and the control socket. The returned text describes the result.
func InstallService(spec ServiceSpec) (string, error) {
	return service.InstallSpec(spec)
}

// UninstallService stops spec's service and removes its definition. A
// Homebrew-managed service is never touched.
func UninstallService(spec ServiceSpec) (string, error) {
	return service.UninstallSpec(spec)
}

// ServiceStatus describes spec's service and any Homebrew-managed cswap
// service, since either can be what runs the loop.
func ServiceStatus(spec ServiceSpec) (string, error) {
	return service.StatusSpec(spec)
}
