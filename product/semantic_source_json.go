package product

import "encoding/json"

// Hand-written JSON encoders for knowledge-source governance flags.
//
// protoc-gen-go tags every proto3 scalar with `omitempty`, so encoding/json
// drops `enabled:false` / `effective_enabled:false`. The API always sends
// these flags, but after the SDK decodes them a disabled source re-encodes
// (e.g. `moi-cli -o semantic-model list-sources-page`) with the keys missing,
// which callers cannot tell apart from "unknown" and which reads as enabled.
// These methods keep the governance flags explicit while leaving every other
// field on its generated tag.

type semanticModelSourceJSON SemanticModelSource

// MarshalJSON always emits the governance flags of a knowledge source.
func (x *SemanticModelSource) MarshalJSON() ([]byte, error) {
	if x == nil {
		return []byte("null"), nil
	}
	return json.Marshal(struct {
		*semanticModelSourceJSON
		Enabled                 bool `json:"enabled"`
		Expired                 bool `json:"expired"`
		EffectiveEnabled        bool `json:"effective_enabled"`
		ForceEnabledAfterExpiry bool `json:"force_enabled_after_expiry"`
	}{
		semanticModelSourceJSON: (*semanticModelSourceJSON)(x),
		Enabled:                 x.Enabled,
		Expired:                 x.Expired,
		EffectiveEnabled:        x.EffectiveEnabled,
		ForceEnabledAfterExpiry: x.ForceEnabledAfterExpiry,
	})
}

type semanticModelSourceFileInfoJSON SemanticModelSourceFileInfo

// MarshalJSON always emits the governance flags of a knowledge source file.
func (x *SemanticModelSourceFileInfo) MarshalJSON() ([]byte, error) {
	if x == nil {
		return []byte("null"), nil
	}
	return json.Marshal(struct {
		*semanticModelSourceFileInfoJSON
		Enabled                 bool `json:"enabled"`
		Expired                 bool `json:"expired"`
		EffectiveEnabled        bool `json:"effective_enabled"`
		ForceEnabledAfterExpiry bool `json:"force_enabled_after_expiry"`
	}{
		semanticModelSourceFileInfoJSON: (*semanticModelSourceFileInfoJSON)(x),
		Enabled:                         x.Enabled,
		Expired:                         x.Expired,
		EffectiveEnabled:                x.EffectiveEnabled,
		ForceEnabledAfterExpiry:         x.ForceEnabledAfterExpiry,
	})
}
