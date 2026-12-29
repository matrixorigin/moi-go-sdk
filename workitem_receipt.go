package sdk

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/matrixorigin/moi-go-sdk/v5/product"
)

func (s *WorkflowService) invokeWorkitemWithReceipt(ctx context.Context, path string, body any) (*WorkitemAPIServiceInvokeEnvelope, error) {
	if s.workspaceID == "" {
		return nil, ErrWorkspaceRequired
	}
	if s.client.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.client.timeout)
		defer cancel()
	}
	stream, err := s.client.doStreamURL(ctx, http.MethodPost, s.client.productURL(path), s.workspaceID, body, product.WorkitemReceiptMediaType, true)
	if err != nil {
		return nil, err
	}
	defer stream.Body.Close()

	requestID := stream.Header.Get(headerRequestID)
	mediaType := stream.Header.Get("Content-Type")
	var out WorkitemAPIServiceInvokeEnvelope
	if stream.StatusCode == http.StatusOK && mediaType != product.WorkitemReceiptMediaType {
		// A synchronous server can return the original result on this request.
		payload, err := io.ReadAll(stream.Body)
		if err != nil {
			return &out, productResponseReadError(ctx, stream.StatusCode, requestID, err)
		}
		return &out, parseProductHTTPResponse(stream.StatusCode, payload, &out, requestID)
	}

	ids := stream.Header.Values(product.WorkitemReceiptHeader)
	if stream.StatusCode != http.StatusAccepted || mediaType != product.WorkitemReceiptMediaType ||
		len(ids) != 1 || ids[0] == "" || strings.ContainsFunc(ids[0], func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
	}) {
		return nil, &Error{
			Code: CodeErrResponseInvalid, Status: stream.StatusCode, RequestID: requestID,
			Message: "the WorkItem execution receipt response is invalid",
		}
	}

	err = readWorkitemTerminal(ctx, stream, &out)
	var failure *Error
	if errors.As(err, &failure) {
		if failure.Details == nil {
			failure.Details = make(ErrorDetails)
		}
		failure.Details["execution_id"] = ids[0]
	}
	return &out, err
}

func readWorkitemTerminal(ctx context.Context, stream *StreamResponse, out *WorkitemAPIServiceInvokeEnvelope) error {
	requestID := stream.Header.Get(headerRequestID)
	body, err := io.ReadAll(stream.Body)
	if err != nil {
		return productResponseReadError(ctx, stream.StatusCode, requestID, err)
	}
	var terminal struct {
		Status   int             `json:"status"`
		Response json.RawMessage `json:"response"`
	}
	if err := json.Unmarshal(body, &terminal); err != nil || (terminal.Status != http.StatusOK && (terminal.Status < 400 || terminal.Status > 599)) {
		return &Error{Code: CodeErrResponseInvalid, Message: "the execution terminal response is invalid", Status: stream.StatusCode, RequestID: requestID, cause: err}
	}
	if terminal.Status >= 400 {
		return parseHTTPError(terminal.Status, terminal.Response, requestID)
	}
	if err := parseProductHTTPResponse(terminal.Status, terminal.Response, requiredProductResult{value: out}, requestID); err != nil {
		return err
	}
	if out.GetResult().GetCaseId() == "" || out.GetResult().GetStatus() == "" {
		return &Error{Code: CodeErrResponseInvalid, Message: "the execution terminal result is incomplete", Status: terminal.Status, RequestID: requestID}
	}
	return nil
}
