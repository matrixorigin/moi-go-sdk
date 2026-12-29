package sdk

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

const watermarkHeader = "X-MOI-Watermark"

type watermark struct {
	physical, logical uint64
	token             string
}
type watermarkStore struct {
	mu     sync.Mutex
	values map[string]watermark
}

func (s *watermarkStore) load(scope string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.values[scope].token
}
func (s *watermarkStore) merge(scope, token string) {
	ts, sig, ok := strings.Cut(token, ".")
	if !ok || len(sig) != 43 {
		return
	}
	p, l, ok := strings.Cut(ts, "-")
	physical, e := strconv.ParseUint(p, 10, 63)
	logical, f := strconv.ParseUint(l, 10, 32)
	if !ok || e != nil || f != nil || physical == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.values[scope]
	if physical < old.physical || physical == old.physical && logical < old.logical {
		return
	}
	if s.values == nil {
		s.values = make(map[string]watermark)
	}
	s.values[scope] = watermark{physical, logical, token}
}

func (c *Client) doWithWatermark(client *http.Client, req *http.Request) (*http.Response, error) {
	origin, err := url.Parse(c.endpoint)
	scope := req.Header.Get("X-Workspace-ID")
	req.Header.Del(watermarkHeader)
	if err != nil || origin.Scheme != req.URL.Scheme || origin.Host != req.URL.Host {
		return client.Do(req)
	}
	if token := c.watermarks.load(scope); token != "" {
		req.Header.Set(watermarkHeader, token)
	}
	// Do not forward product metadata to redirect targets. Preserve the caller's redirect policy.
	copyClient := *client
	copyClient.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if next.URL.Host != origin.Host || next.URL.Scheme != origin.Scheme {
			next.Header.Del(watermarkHeader)
		}
		if client.CheckRedirect != nil {
			return client.CheckRedirect(next, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	resp, err := copyClient.Do(req)
	if resp != nil && resp.Request != nil && resp.Request.URL.Host == origin.Host && resp.Request.URL.Scheme == origin.Scheme {
		c.watermarks.merge(scope, resp.Header.Get(watermarkHeader))
	}
	return resp, err
}
