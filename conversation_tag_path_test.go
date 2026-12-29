package sdk

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

// Empty tag source or name used to produce ".../tags//" paths, which the
// product mux redirects or rejects with a non-product error body. The Python
// SDK already rejects them locally through _path_id.
func TestConversationTagMutationsRejectEmptyPathSegments(t *testing.T) {
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		return nil, fmt.Errorf("invalid tag reached the HTTP transport")
	})
	client, err := New("https://moi.example.test/newmoi", WithAPIKey("synthetic-key"), WithHTTPClient(&http.Client{Transport: transport}))
	if err != nil {
		t.Fatal(err)
	}
	conversations := client.Conversations("workspace-1")
	ctx := context.Background()
	for _, tc := range []struct{ source, name string }{{"", ""}, {"user", ""}, {"", "tag"}} {
		for label, call := range map[string]func() error{
			"DeleteTag":        func() error { return conversations.DeleteTag(ctx, tc.source, tc.name) },
			"RemoveSessionTag": func() error { return conversations.RemoveSessionTag(ctx, 7, tc.source, tc.name) },
			"RemoveMessageTag": func() error { return conversations.RemoveMessageTag(ctx, 9, tc.source, tc.name) },
		} {
			if err := call(); !IsCode(err, ErrIDRequired.Code) {
				t.Fatalf("%s(%q, %q) error = %v, want %s", label, tc.source, tc.name, err, ErrIDRequired.Code)
			}
		}
	}
}
