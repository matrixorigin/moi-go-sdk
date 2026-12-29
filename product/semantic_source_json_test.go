package product

import (
	"encoding/json"
	"testing"
)

func decodeKeys(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal %s: %v", raw, err)
	}
	return m
}

// A disabled source must keep enabled/effective_enabled=false after the SDK
// decodes the API payload and re-encodes it (what `moi-cli -o` prints).
func TestSemanticModelSourceListKeepsDisabledFlags(t *testing.T) {
	api := []byte(`{"items":[{"row_id":"kb-source-1","display_name":"a.md","ingest_status":"failed","enabled":false,"effective_enabled":false,"expired":false,"force_enabled_after_expiry":false,"tags":["x"]},{"row_id":"kb-source-2","enabled":true,"effective_enabled":true}],"total":2}`)
	var out SemanticModelSourceListResult
	if err := json.Unmarshal(api, &out); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(&out)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 2 {
		t.Fatalf("items = %s", raw)
	}
	for _, key := range []string{"enabled", "effective_enabled", "expired", "force_enabled_after_expiry"} {
		v, ok := got.Items[0][key]
		if !ok || v != false {
			t.Fatalf("disabled source lost %q: %s", key, raw)
		}
	}
	if got.Items[0]["row_id"] != "kb-source-1" || got.Items[0]["ingest_status"] != "failed" {
		t.Fatalf("other fields changed: %s", raw)
	}
	if _, ok := got.Items[0]["source_type"]; ok {
		t.Fatalf("unrelated empty fields must stay omitted: %s", raw)
	}
	if got.Items[1]["enabled"] != true || got.Items[1]["effective_enabled"] != true {
		t.Fatalf("enabled source flags wrong: %s", raw)
	}
}

func TestSemanticModelSourceFileInfoKeepsDisabledFlags(t *testing.T) {
	raw, err := json.Marshal(&SemanticModelSourceFileInfo{Tags: []string{"t"}})
	if err != nil {
		t.Fatal(err)
	}
	m := decodeKeys(t, raw)
	for _, key := range []string{"enabled", "effective_enabled", "expired", "force_enabled_after_expiry"} {
		if v, ok := m[key]; !ok || v != false {
			t.Fatalf("file info lost %q: %s", key, raw)
		}
	}
	var nilInfo *SemanticModelSourceFileInfo
	if raw, _ := json.Marshal(nilInfo); string(raw) != "null" {
		t.Fatalf("nil = %s", raw)
	}
}
