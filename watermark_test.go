package sdk

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWatermarkTransport(t *testing.T) {
	token := "1797426258164165547-12." + strings.Repeat("a", 43)
	var seen string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Get(watermarkHeader)
		w.Header().Set(watermarkHeader, token)
	}))
	defer server.Close()
	c := &Client{endpoint: server.URL}
	send := func(scope string) {
		req, _ := http.NewRequest("GET", server.URL, nil)
		req.Header.Set("X-Workspace-ID", scope)
		resp, err := c.doWithWatermark(server.Client(), req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	send("a")
	c.watermarks.merge("a", strings.Replace(token, "-12", "-9", 1))
	send("a")
	if seen != token {
		t.Fatal(seen)
	}
	send("b")
	if seen != "" {
		t.Fatal(seen)
	}
}

func TestWatermarkRedirectLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) }))
	defer server.Close()
	c := &Client{endpoint: server.URL}
	client := server.Client()
	req, _ := http.NewRequest(http.MethodGet, server.URL, nil)
	if _, err := c.doWithWatermark(client, req); err == nil || !strings.Contains(err.Error(), "stopped after 10 redirects") {
		t.Fatalf("unexpected redirect result: %v", err)
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.doWithWatermark(client, req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatal(resp.Status)
	}
}
