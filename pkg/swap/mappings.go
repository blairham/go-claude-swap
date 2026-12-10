// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package swap

import (
	"os"
	"sort"

	"github.com/blairham/go-claude-swap/internal/account"
	"github.com/blairham/go-claude-swap/internal/mappings"
	"github.com/blairham/go-claude-swap/internal/switcher"
)

// MappingEntry is a mapping's target identity (email plus organization,
// not a slot, so mappings survive Move) and when it was added.
type MappingEntry = mappings.Entry

// Mapping is one directory → account mapping.
type Mapping struct {
	MappingEntry
	Path             string
	OrganizationName string
	Slot             int
}

// Mappings lists every directory mapping, sorted by path.
func Mappings() ([]Mapping, error) {
	seq, err := account.Load()
	if err != nil {
		return nil, err
	}
	all, err := mappings.Open().All()
	if err != nil {
		return nil, err
	}
	out := make([]Mapping, 0, len(all))
	for k, e := range all {
		m := Mapping{Path: k, MappingEntry: e}
		if slot := seq.FindByIdentity(e.Email, e.OrganizationUUID); slot != 0 {
			m.Slot = slot
			m.OrganizationName = seq.Get(slot).OrganizationName
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// MapResult reports a completed Map.
type MapResult struct {
	Previous  *MappingEntry
	Path      string
	Account   Ref
	DirExists bool
}

// Map maps dir ("" means the current directory) to the account matching
// selector, for session mode with no account.
func Map(selector, dir string) (*MapResult, error) {
	if dir == "" {
		dir = "."
	}
	seq, err := account.Load()
	if err != nil {
		return nil, err
	}
	slot, err := seq.Resolve(selector)
	if err != nil {
		return nil, err
	}
	a := seq.Get(slot)
	fi, serr := os.Stat(dir)
	exists := serr == nil && fi.IsDir()
	key, prev, err := mappings.Open().Set(dir, a.Email, a.OrganizationUUID)
	if err != nil {
		return nil, err
	}
	return &MapResult{Path: key, Account: Ref{Slot: slot, Email: a.Email}, Previous: prev, DirExists: exists}, nil
}

// Unmap removes the mapping exactly on dir ("" means the current
// directory), returning the normalized path and whether a mapping was
// there. A mapping on a parent directory is left alone.
func Unmap(dir string) (path string, removed bool, err error) {
	if dir == "" {
		dir = "."
	}
	return mappings.Open().Remove(dir)
}

// SlotForDirectory resolves dir to the account mapped to it or its nearest
// mapped ancestor. It returns (0, "", nil) when no mapping covers dir and
// (0, email, nil) when one does but its account is no longer managed.
func SlotForDirectory(dir string) (slot int, email string, err error) {
	return switcher.SlotForDirectory(dir)
}
