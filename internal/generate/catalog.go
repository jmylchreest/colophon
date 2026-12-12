package generate

import (
	"maps"
	"slices"
)

// ProviderInfo describes a built-in preset without resolving credentials or site overrides.
type ProviderInfo struct {
	Name, Model, Voice string
	KeyEnv             []string
}

// ImagePresets returns image provider defaults in name order.
func ImagePresets() []ProviderInfo {
	out := make([]ProviderInfo, 0, len(profiles))
	for _, name := range slices.Sorted(maps.Keys(profiles)) {
		p := profiles[name]
		out = append(out, ProviderInfo{Name: name, Model: p.defaultModel, KeyEnv: slices.Clone(p.keyEnv)})
	}
	return out
}

// SpeechPresets returns speech provider defaults in name order.
func SpeechPresets() []ProviderInfo {
	out := make([]ProviderInfo, 0, len(speechProfiles))
	for _, name := range SpeechProviders() {
		p := speechProfiles[name]
		out = append(out, ProviderInfo{Name: name, Model: p.defaultModel, Voice: p.defaultVoice, KeyEnv: slices.Clone(p.keyEnv)})
	}
	return out
}
