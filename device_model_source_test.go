package sdk

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"google.golang.org/protobuf/proto"
)

func TestModelAdmitDeviceChatgptSourceUsesWorkspaceRoute(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/newmoi/workspaces/workspace-1/model-sources/chatgpt-device/admission" {
			t.Errorf("request=%s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get(headerWorkspaceID) != "workspace-1" || r.Header.Get(headerAPIKey) != "key" {
			t.Errorf("headers=%v", r.Header)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"OK","data":{"workspace_id":"workspace-1","source":"chatgpt_device","policy_revision":"revision-1"}}`))
	}))
	t.Cleanup(server.Close)

	client, err := New(server.URL+"/newmoi", WithAPIKey("key"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	result, err := client.Models("workspace-1").AdmitDeviceChatgptSource(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	expected := &DeviceSourceAdmission{WorkspaceId: "workspace-1", Source: "chatgpt_device", PolicyRevision: "revision-1"}
	if !proto.Equal(result, expected) {
		t.Fatalf("admission=%v", result)
	}
}
