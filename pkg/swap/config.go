// SPDX-FileCopyrightText: 2026 Blair Hamilton
// SPDX-License-Identifier: Apache-2.0

package swap

import (
	"github.com/blairham/go-claude-swap/internal/paths"
	"github.com/blairham/go-claude-swap/internal/settings"
)

// SettingSpec describes one registered setting: its dotted key, kind,
// bounds or choices, default and help text.
type SettingSpec = settings.Spec

// Setting is one setting's effective value.
type Setting struct {
	Value any
	Key   string
	IsSet bool
}

// ConfigRegistry lists every registered setting in display order.
func ConfigRegistry() []SettingSpec {
	return append([]SettingSpec(nil), settings.Registry...)
}

// ConfigList returns every registered setting's effective value, in
// registry order.
func ConfigList() []Setting {
	s := settings.Load()
	out := make([]Setting, 0, len(settings.Registry))
	for _, spec := range settings.Registry {
		out = append(out, Setting{Key: spec.Key, Value: s.Get(spec.Key), IsSet: s.IsSet(spec.Key)})
	}
	return out
}

// ConfigGet returns key's effective value. An unregistered key reads as an
// unset nil value.
func ConfigGet(key string) Setting {
	s := settings.Load()
	return Setting{Key: key, Value: s.Get(key), IsSet: s.IsSet(key)}
}

// ConfigSet parses raw strictly for key (bounds, kind, choices) and writes
// it to settings.json, returning the stored value.
func ConfigSet(key, raw string) (any, error) {
	value, err := settings.ParseStrict(key, raw)
	if err != nil {
		return nil, err
	}
	if err := settings.SetKey(key, value); err != nil {
		return nil, err
	}
	return value, nil
}

// ConfigUnset removes key from settings.json, reporting whether it was set
// and the default it now falls back to.
func ConfigUnset(key string) (removed bool, def any, err error) {
	removed, err = settings.UnsetKey(key)
	if err != nil || !removed {
		return removed, nil, err
	}
	return true, settings.Load().Get(key), nil
}

// ConfigPath is settings.json under the backup root.
func ConfigPath() string {
	return paths.SettingsPath()
}

// FormatSettingValue renders a setting value the way `cswap config` does.
func FormatSettingValue(v any) string {
	return settings.FormatValue(v)
}
