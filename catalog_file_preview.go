package sdk

import (
	"context"
	"net/http"
)

// PreviewWorkspaceFile streams the inline preview of a workspace file.
func (s *CatalogService) PreviewWorkspaceFile(ctx context.Context, fileID string) (*StreamResponse, error) {
	return s.previewWorkspaceFile(ctx, fileID)
}

// PreviewWorkspaceFile streams the inline preview of a file in this workspace.
// Use WithQueryParam("width", "800") to request an image thumbnail.
func (w *WorkspaceHandle) PreviewWorkspaceFile(ctx context.Context, fileID string, options ...QueryOption) (*StreamResponse, error) {
	return w.Catalog().previewWorkspaceFile(ctx, fileID, options...)
}

func (s *CatalogService) previewWorkspaceFile(ctx context.Context, fileID string, options ...QueryOption) (*StreamResponse, error) {
	workspaceID, err := pathID(s.workspaceID)
	if err != nil {
		return nil, err
	}
	id, err := pathID(fileID)
	if err != nil {
		return nil, err
	}
	path := withQuery("/workspaces/"+workspaceID+"/files/"+id+"/preview", options)
	return s.doDownload(ctx, http.MethodGet, path, nil)
}
