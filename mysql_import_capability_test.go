package sdk

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMysqlImportCapabilityPreservesProofAndFailsClosedWhenAbsent(t *testing.T) {
	for _, payload := range []struct {
		data      string
		available bool
	}{
		{`{"mysql_cdc_available":true,"capability_profile_hash":"proof","doris_cdc_available":false,"database_import_modes":[{"run_mode":"periodic","sync_strategy":"incremental","available":true,"configurable_watermark_order":true,"lookback_watermark_types":["datetime"]},{"run_mode":"realtime","available":false,"reason_codes":["CDC_UNAVAILABLE"]}]}`, true},
		{`{"capability_profile_hash":"proof","doris_cdc_available":true}`, false},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/connectors/structured/v1/source/capabilities" {
				t.Errorf("route = %s %s", r.Method, r.URL.Path)
			}
			if r.Header.Get("X-Workspace-ID") != "workspace" {
				t.Errorf("workspace lost")
			}
			_, _ = fmt.Fprintf(w, `{"code":"OK","data":%s}`, payload.data)
		}))
		client, err := New(server.URL, WithAPIKey("key"))
		if err != nil {
			server.Close()
			t.Fatal(err)
		}
		result, err := client.Connectors("workspace").StructuredSourceCapability(t.Context(), "connector", "mysql", "source", "items", "")
		server.Close()
		if err != nil {
			t.Fatal(err)
		}
		if payload.available {
			modes := result.DatabaseImportModes
			if len(modes) != 2 || !modes[0].GetConfigurableWatermarkOrder() || len(modes[0].LookbackWatermarkTypes) != 1 || modes[0].LookbackWatermarkTypes[0] != "datetime" || modes[1].Available == nil || *modes[1].Available {
				t.Fatalf("connector import modes = %v", modes)
			}
		}
		if result.MysqlCDCAvailable != payload.available || result.CapabilityProfileHash != "proof" {
			t.Fatalf("capability = %#v", result)
		}
	}
}
