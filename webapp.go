package sdk

import (
	"context"
	"net/http"
	"regexp"
)

// WebappService reads the public page of an Agent publication.
// Member login and visitor sessions are managed by the browser.
type WebappService struct{ client *Client }

var (
	publicationWorkspace = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")
	publicationLink      = regexp.MustCompile("^[A-Za-z0-9_-]{22}$")
)

// Current fetches the public page using the workspace and link ID from a publication URL.
// It never sends product credentials or keeps a visitor cookie.
func (s *WebappService) Current(ctx context.Context, workspaceID, linkID string) (*ProductData, error) {
	if !publicationWorkspace.MatchString(workspaceID) {
		return nil, ErrWorkspaceRequired
	}
	if !publicationLink.MatchString(linkID) {
		return nil, ErrIDRequired
	}
	response, err := s.client.doPublicRequest(ctx, publicRequest{
		method:            http.MethodGet,
		path:              "/workspaces/" + workspaceID + "/publications/current",
		accept:            contentTypeJSON,
		workspaceID:       workspaceID,
		publicationLinkID: linkID,
	})
	if err != nil {
		return nil, err
	}
	out := &ProductData{}
	if err := parseProductHTTPResponse(response.status, response.body, requiredProductResult{out}, response.requestID); err != nil {
		return nil, err
	}
	return out, nil
}
