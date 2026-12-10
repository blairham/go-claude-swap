// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package swap

import (
	"time"

	"github.com/blairham/go-claude-swap/internal/history"
	"github.com/blairham/go-claude-swap/internal/paths"
)

// HistoryRecord is one completed switch: when, from and to which account,
// its trigger and source, the outgoing account's utilization when known,
// and why. It marshals to the switch-history.jsonl line shape.
type HistoryRecord = history.Record

// HistoryRef names an account in a HistoryRecord.
type HistoryRef = history.Ref

// HistoryQuery filters History.
type HistoryQuery struct {
	// Since keeps records at or after this instant; zero keeps all.
	Since time.Time
	// Limit keeps only the newest Limit records; 0 or less keeps all.
	Limit int
}

// History returns recorded switches in chronological order.
func History(q HistoryQuery) ([]HistoryRecord, error) {
	return history.Query(q.Since, q.Limit)
}

// HistoryPath is the switch-history.jsonl file under the backup root.
func HistoryPath() string {
	return paths.HistoryPath()
}
