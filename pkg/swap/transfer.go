// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package swap

import (
	"github.com/blairham/go-claude-swap/internal/switcher"
)

// ExportOptions tune Export.
type ExportOptions struct {
	Account string
	Version string
	Full    bool
}

// Export writes managed accounts to path ("-" for stdout) as a JSON
// envelope shared with claude-swap, returning how many it wrote. The file
// is NOT encrypted and contains live credentials.
func Export(path string, opts ExportOptions) (int, error) {
	return switcher.Export(path, opts.Version, opts.Full, opts.Account)
}

// ImportOptions tune Import.
type ImportOptions struct {
	// Force overwrites accounts that already exist.
	Force bool
}

// ImportResult summarizes an import: counts imported, overwritten and
// skipped, plus warnings.
type ImportResult = switcher.ImportResult

// Import reads an export file, validating every account before any write.
// Existing accounts are skipped unless Force, or unless their stored token
// is dead (auto-heal). A running engine is woken when any account was
// written.
func Import(path string, opts ImportOptions) (*ImportResult, error) {
	res, err := switcher.Import(path, opts.Force)
	if err != nil {
		return nil, err
	}
	if res.Imported+res.Overwritten > 0 {
		wake()
	}
	return res, nil
}

// UnclaimedEntry is one stashed credential: displaced by a switch and kept
// rather than discarded.
type UnclaimedEntry = switcher.UnclaimedEntry

// ListUnclaimed lists stashed credentials, manifest-backed entries first.
func ListUnclaimed() ([]UnclaimedEntry, error) {
	return switcher.ListUnclaimed()
}

// PurgeUnclaimed deletes the stash entry with id.
func PurgeUnclaimed(id string) error {
	return switcher.PurgeUnclaimed(id)
}
