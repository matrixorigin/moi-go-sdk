package sdk

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestWebappForkConversationUsesPublicRoute(t *testing.T) {
	var received map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.EscapedPath() != "/newmoi/public/webapp/conversations/conversation%2F1/forks" {
			t.Errorf("request=%s %s", r.Method, r.URL.EscapedPath())
		}
		if r.URL.Query().Get("webapp") != "agent-1" || r.URL.Query().Get("t") != "link token/+" || r.URL.Query().Get("s") != "session token/+" {
			t.Errorf("query=%v", r.URL.Query())
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"data":{"conversation_id":"conversation/2","title":"Forked answer","updated_at":"2026-11-10T01:02:03Z"}}`))
	}))
	t.Cleanup(server.Close)

	client, err := New(server.URL+"/newmoi", WithAPIKey("unused-product-key"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	result, err := client.Webapp().ForkConversation(
		t.Context(),
		"conversation/1",
		map[string]any{"request_id": "request-1", "source_message_id": "message-1", "title": "Forked answer"},
		WithQueryParam("webapp", "agent-1"),
		WithQueryParam("t", "link token/+"),
		WithQueryParam("s", "session token/+"),
	)
	if err != nil {
		t.Fatal(err)
	}
	expectedRequest := map[string]any{"request_id": "request-1", "source_message_id": "message-1", "title": "Forked answer"}
	if !reflect.DeepEqual(received, expectedRequest) {
		t.Fatalf("body=%v", received)
	}
	value, ok := result.AsMap()
	if !ok || value["conversation_id"] != "conversation/2" || value["title"] != "Forked answer" {
		t.Fatalf("result=%v", result)
	}
}
