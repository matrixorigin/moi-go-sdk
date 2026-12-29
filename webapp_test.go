package sdk

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestWebappRouteMappings(t *testing.T) {
	var routes []RouteMapping
	for _, route := range RouteMappings() {
		if strings.HasPrefix(route.SDKMethod, "Client.Webapp().") {
			routes = append(routes, route)
		}
	}
	want := []RouteMapping{{
		Language: "go", SDKMethod: "Client.Webapp().Current",
		Method: http.MethodGet, Path: "/newmoi/workspaces/:id/publications/current", Kind: "read",
	}}
	if !slices.Equal(routes, want) {
		t.Fatalf("Webapp routes = %+v, want %+v", routes, want)
	}
}

func TestWebappCurrentRejectsInvalidLocator(t *testing.T) {
	client, err := New("https://example.invalid", WithUnauthenticated(), WithRequestModifier(func(*http.Request) {
		t.Fatal("invalid locator reached request preparation")
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	const link = "Abcdefghijklmnopqrst_-"
	for _, ws := range []string{"", "..", "ws/workspace", strings.Repeat("w", 65), "ws\n"} {
		if _, err := client.Webapp().Current(t.Context(), ws, link); !errors.Is(err, ErrWorkspaceRequired) {
			t.Errorf("workspace %q: %v", ws, err)
		}
	}
	for _, bad := range []string{"", link[:21], link + "a", strings.Repeat("!", 22), link + "\n"} {
		if _, err := client.Webapp().Current(t.Context(), "workspace-1", bad); !errors.Is(err, ErrIDRequired) {
			t.Errorf("link %q: %v", bad, err)
		}
	}
}

func TestWebappCurrentDoesNotFollowRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			t.Error("publication redirect was followed")
			return
		}
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	defer server.Close()
	client, err := New(server.URL+"/newmoi", WithUnauthenticated())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	_, err = client.Webapp().Current(t.Context(), "workspace-1", "Abcdefghijklmnopqrst_-")
	var failure *Error
	if !errors.As(err, &failure) || failure.Status != http.StatusFound || failure.Code != CodeErrResponseInvalid {
		t.Fatalf("unexpected redirect result: %v", err)
	}
}
