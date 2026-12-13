package sdk

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	product "github.com/matrixorigin/moi-go-sdk/v5/product"
)

const (
	oauthUserCodeMarker        = "OAUTH-USER-CODE-SECRET"
	oauthVerificationURLMarker = "OAUTH-VERIFICATION-SECRET"
)

func assertInvalidResponseOmitsUnverifiedData(t *testing.T, failure *Error) {
	t.Helper()
	if len(failure.Details) != 0 || len(failure.Data) != 0 {
		t.Fatalf("malformed envelope retained unverified owner details/data: %#v", failure)
	}
	encoded, err := json.Marshal(failure)
	if err != nil {
		t.Fatal(err)
	}
	for _, sensitive := range []string{oauthUserCodeMarker, oauthVerificationURLMarker} {
		if strings.Contains(string(encoded), sensitive) {
			t.Fatalf("ErrResponseInvalid JSON contains unverified response marker %q: %s", sensitive, encoded)
		}
	}
}

func TestProductErrorsPreserveOwnerRepairData(t *testing.T) {
	const body = `{"code":"ErrValidation","message":"A value is required","details":{"reason":"invalid"},"data":{"diagnostics":[{"field":"name","reason":"required"}]}}`
	for _, status := range []int{200, 422} {
		err := parseProductHTTPResponse(status, []byte(body), nil, "request-1")
		var failure *Error
		if !errors.As(err, &failure) || failure.Code != "ErrValidation" || failure.Message != "A value is required" || failure.RequestID != "request-1" {
			t.Fatalf("error contract changed: %v", err)
		}
		if !reflect.DeepEqual(failure.Details, ErrorDetails{"reason": "invalid"}) {
			t.Fatalf("HTTP %d changed the owner's details: %#v", status, failure.Details)
		}
		var actual map[string]any
		if err := json.Unmarshal(failure.Data, &actual); err != nil {
			t.Fatalf("HTTP %d discarded the owner's repair data: %v", status, err)
		}
		expected := map[string]any{"diagnostics": []any{map[string]any{"field": "name", "reason": "required"}}}
		if !reflect.DeepEqual(expected, actual) {
			t.Fatalf("repair data changed: %#v", actual)
		}
	}
}

func TestParseProductHTTPResponseSuccessDecodeErrorOmitsOAuthData(t *testing.T) {
	const body = `{"code":"OK","msg":"OK","details":{"reason":"CONTROLLED_DECODE_REASON"},"data":{"attempt_id":"oauth-attempt","authorization_url":"https://login.example/device?verification_uri=OAUTH-VERIFICATION-SECRET","user_code":"OAUTH-USER-CODE-SECRET","poll_after":"later"}}`
	err := parseProductHTTPResponse(
		http.StatusOK,
		[]byte(body),
		requiredProductResult{value: &product.PluginOAuthAction{}},
		"request-oauth-decode",
	)
	var failure *Error
	if !errors.As(err, &failure) || failure.Code != CodeErrResponseInvalid || failure.Status != http.StatusOK || failure.RequestID != "request-oauth-decode" {
		t.Fatalf("error = %#v, want ErrResponseInvalid with response metadata", failure)
	}
	if failure.Unwrap() == nil {
		t.Fatalf("error lost the private decode cause: %#v", failure)
	}
	assertInvalidResponseOmitsUnverifiedData(t, failure)
	encoded, marshalErr := json.Marshal(failure)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	var publicError struct {
		Code      string          `json:"code"`
		Status    int             `json:"status"`
		RequestID string          `json:"request_id"`
		Details   ErrorDetails    `json:"details"`
		Data      json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(encoded, &publicError); err != nil {
		t.Fatal(err)
	}
	if publicError.Code != CodeErrResponseInvalid || publicError.Status != http.StatusOK || publicError.RequestID != "request-oauth-decode" || len(publicError.Details) != 0 || len(publicError.Data) != 0 {
		t.Fatalf("serialized error retained unverified owner diagnostics: %s", encoded)
	}
	for _, sensitive := range []string{oauthUserCodeMarker, oauthVerificationURLMarker} {
		if strings.Contains(string(encoded), sensitive) {
			t.Fatalf("Error JSON contains successful OAuth response marker %q: %s", sensitive, encoded)
		}
	}
}

type envelopeRequiredResponse struct{}

func (*envelopeRequiredResponse) requireProductEnvelope() {}

func TestParseProductResponseBusinessErrorUsesHeaderRequestID(t *testing.T) {
	err := parseProductResponse([]byte(`{"code":"ErrConflict","msg":"name already exists","details":{"request_id":"body-id"}}`), nil, "header-id")
	var productErr *Error
	if !errors.As(err, &productErr) {
		t.Fatalf("expected *Error, got %T: %v", err, err)
	}
	if productErr.RequestID != "header-id" {
		t.Fatalf("expected header request ID, got %q", productErr.RequestID)
	}
}

func TestParseProductResponseDoesNotUseBodyRequestIDAsTransportID(t *testing.T) {
	err := parseProductResponse([]byte(`{"code":"ErrConflict","msg":"name already exists","details":{"request_id":"body-id"}}`), nil, "")
	var productErr *Error
	if !errors.As(err, &productErr) {
		t.Fatalf("expected *Error, got %T: %v", err, err)
	}
	if productErr.RequestID != "" {
		t.Fatalf("expected no transport request ID, got %q", productErr.RequestID)
	}
}

func TestParseProductResponseInvalidRequiredEnvelopeUsesHeaderRequestID(t *testing.T) {
	err := parseProductResponse([]byte(`{"unexpected":"response"}`), &envelopeRequiredResponse{}, "header-id")
	var productErr *Error
	if !errors.As(err, &productErr) {
		t.Fatalf("expected *Error, got %T: %v", err, err)
	}
	if productErr.Code != "ErrResponseInvalid" {
		t.Fatalf("expected ErrResponseInvalid, got %q", productErr.Code)
	}
	if productErr.RequestID != "header-id" {
		t.Fatalf("expected header request ID, got %q", productErr.RequestID)
	}
}

func TestParseProductHTTPResponseRejectsInvalidBusinessEnvelope(t *testing.T) {
	scenarios := []struct {
		name string
		body string
	}{
		{name: "missing message", body: `{"code":"ErrConflict","details":{"reason":"conflict"}}`},
		{name: "empty msg", body: `{"code":"ErrConflict","msg":"","details":{"reason":"conflict"}}`},
		{name: "empty message", body: `{"code":"ErrConflict","message":"","details":{"reason":"conflict"}}`},
		{name: "numeric msg", body: `{"code":"ErrConflict","msg":42,"details":{"reason":"conflict"}}`},
		{name: "whitespace msg", body: `{"code":"ErrConflict","msg":" \t\n","details":{"reason":"conflict"}}`},
		{name: "whitespace message", body: `{"code":"ErrConflict","message":" \t\n","details":{"reason":"conflict"}}`},
		{name: "whitespace code", body: `{"code":" \t\n","msg":"conflict","details":{"reason":"conflict"}}`},
		{name: "padded code", body: `{"code":" ErrConflict ","msg":"conflict","details":{"reason":"conflict"}}`},
		{name: "invalid code", body: `{"code":true,"msg":"conflict","details":{"reason":"conflict"}}`},
		{name: "response invalid code", body: `{"code":"ErrResponseInvalid","msg":"conflict","details":{"reason":"conflict"}}`},
		{name: "transport unavailable code", body: `{"code":"ErrTransportUnavailable","msg":"conflict","details":{"reason":"conflict"}}`},
		{name: "timeout code", body: `{"code":"ErrTimeout","msg":"conflict","details":{"reason":"conflict"}}`},
		{name: "request cancelled code", body: `{"code":"ErrRequestCancelled","msg":"conflict","details":{"reason":"conflict"}}`},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			body := []byte(strings.TrimSuffix(scenario.body, "}") + `,"data":{"user_code":"` + oauthUserCodeMarker + `","verification_url":"` + oauthVerificationURLMarker + `"}}`)
			err := parseProductHTTPResponse(http.StatusOK, body, nil, "request-1")
			var failure *Error
			if !errors.As(err, &failure) {
				t.Fatalf("error = %T %v, want SDK Error", err, err)
			}
			if failure.Code != CodeErrResponseInvalid || failure.Status != http.StatusOK || failure.RequestID != "request-1" {
				t.Fatalf("error = %#v, want ErrResponseInvalid with HTTP 200 and request ID", failure)
			}
			if failure.Message == "" {
				t.Fatal("invalid response error has an empty public message")
			}
			assertInvalidResponseOmitsUnverifiedData(t, failure)
		})
	}
}

func TestParseHTTPErrorBusinessErrorMessageContract(t *testing.T) {
	scenarios := []struct {
		name        string
		body        string
		wantCode    string
		wantMessage string
	}{
		{name: "valid msg", body: `{"code":"ErrConflict","msg":"name already exists"}`, wantCode: "ErrConflict", wantMessage: "name already exists"},
		{name: "valid message", body: `{"code":"ErrConflict","message":"name already exists"}`, wantCode: "ErrConflict", wantMessage: "name already exists"},
		{name: "missing message", body: `{"code":"ErrConflict"}`, wantCode: CodeErrResponseInvalid},
		{name: "empty msg", body: `{"code":"ErrConflict","msg":""}`, wantCode: CodeErrResponseInvalid},
		{name: "empty message", body: `{"code":"ErrConflict","message":""}`, wantCode: CodeErrResponseInvalid},
		{name: "numeric msg", body: `{"code":"ErrConflict","msg":42}`, wantCode: CodeErrResponseInvalid},
		{name: "whitespace msg", body: `{"code":"ErrConflict","msg":" \t\n"}`, wantCode: CodeErrResponseInvalid},
		{name: "whitespace message", body: `{"code":"ErrConflict","message":" \t\n"}`, wantCode: CodeErrResponseInvalid},
		{name: "whitespace code", body: `{"code":" \t\n","msg":"name already exists"}`, wantCode: CodeErrResponseInvalid},
		{name: "transport unavailable code", body: `{"code":"ErrTransportUnavailable","msg":"name already exists"}`, wantCode: CodeErrResponseInvalid},
		{name: "timeout code", body: `{"code":"ErrTimeout","msg":"name already exists"}`, wantCode: CodeErrResponseInvalid},
		{name: "request cancelled code", body: `{"code":"ErrRequestCancelled","msg":"name already exists"}`, wantCode: CodeErrResponseInvalid},
	}
	for _, status := range []int{http.StatusOK, http.StatusUnprocessableEntity} {
		for _, scenario := range scenarios {
			t.Run(http.StatusText(status)+"/"+scenario.name, func(t *testing.T) {
				data := `{"repair":"retry"}`
				if scenario.wantCode == CodeErrResponseInvalid {
					data = `{"user_code":"` + oauthUserCodeMarker + `","verification_url":"` + oauthVerificationURLMarker + `"}`
				}
				body := []byte(strings.TrimSuffix(scenario.body, "}") + `,"details":{"reason":"conflict"},"data":` + data + `}`)
				err := parseHTTPError(status, body, "request-1")
				var failure *Error
				if !errors.As(err, &failure) {
					t.Fatalf("error = %T %v, want SDK Error", err, err)
				}
				if failure.Code != scenario.wantCode || failure.Status != status || failure.RequestID != "request-1" {
					t.Fatalf("error = %#v, want code %q with HTTP %d and request ID", failure, scenario.wantCode, status)
				}
				if failure.Message == "" {
					t.Fatal("error has an empty public message")
				}
				if scenario.wantCode == CodeErrResponseInvalid {
					assertInvalidResponseOmitsUnverifiedData(t, failure)
					return
				}
				if failure.Message != scenario.wantMessage {
					t.Fatalf("owner message changed: %#v", failure)
				}
				if !reflect.DeepEqual(failure.Details, ErrorDetails{"reason": "conflict"}) || string(failure.Data) != `{"repair":"retry"}` {
					t.Fatalf("valid owner error diagnostics changed: %#v", failure)
				}
			})
		}
	}
}

func TestParseHTTPErrorPreservesLegacyErrorCodeEnvelope(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusForbidden} {
		for _, messageField := range []string{"msg", "message"} {
			t.Run(http.StatusText(status)+"/"+messageField, func(t *testing.T) {
				body := []byte(`{"error_code":"ErrRuntimeArtifactUploadDenied","` + messageField + `":"artifact upload denied","details":{"reason":"legacy"},"data":{"repair":"retry"}}`)
				err := parseHTTPError(status, body, "header-id")
				var failure *Error
				if !errors.As(err, &failure) {
					t.Fatalf("expected *Error, got %T: %v", err, err)
				}
				if failure.Code != "ErrRuntimeArtifactUploadDenied" || failure.Message != "artifact upload denied" || failure.Status != status || failure.RequestID != "header-id" {
					t.Fatalf("error = %#v", failure)
				}
				if !reflect.DeepEqual(failure.Details, ErrorDetails{"reason": "legacy"}) || string(failure.Data) != `{"repair":"retry"}` {
					t.Fatalf("legacy diagnostics changed: %#v", failure)
				}
			})
		}
	}
}

func TestParseHTTPErrorRejectsInvalidLegacyErrorCodeEnvelope(t *testing.T) {
	scenarios := []struct {
		name string
		body string
	}{
		{name: "missing code", body: `{"msg":"artifact upload denied"}`},
		{name: "empty code", body: `{"error_code":"","msg":"artifact upload denied"}`},
		{name: "whitespace code", body: `{"error_code":" \t\n","msg":"artifact upload denied"}`},
		{name: "numeric code", body: `{"error_code":42,"msg":"artifact upload denied"}`},
		{name: "missing message", body: `{"error_code":"ErrRuntimeArtifactUploadDenied"}`},
		{name: "null message", body: `{"error_code":"ErrRuntimeArtifactUploadDenied","msg":null}`},
		{name: "empty msg", body: `{"error_code":"ErrRuntimeArtifactUploadDenied","msg":""}`},
		{name: "empty message", body: `{"error_code":"ErrRuntimeArtifactUploadDenied","message":""}`},
		{name: "whitespace msg", body: `{"error_code":"ErrRuntimeArtifactUploadDenied","msg":" \t\n"}`},
		{name: "whitespace message", body: `{"error_code":"ErrRuntimeArtifactUploadDenied","message":" \t\n"}`},
		{name: "transport unavailable code", body: `{"error_code":"ErrTransportUnavailable","msg":"artifact upload denied"}`},
		{name: "timeout code", body: `{"error_code":"ErrTimeout","msg":"artifact upload denied"}`},
		{name: "request cancelled code", body: `{"error_code":"ErrRequestCancelled","msg":"artifact upload denied"}`},
	}
	for _, status := range []int{http.StatusOK, http.StatusForbidden} {
		for _, scenario := range scenarios {
			t.Run(http.StatusText(status)+"/"+scenario.name, func(t *testing.T) {
				body := []byte(strings.TrimSuffix(scenario.body, "}") + `,"details":{"reason":"legacy"},"data":{"user_code":"` + oauthUserCodeMarker + `","verification_url":"` + oauthVerificationURLMarker + `"}}`)
				err := parseHTTPError(status, body, "header-id")
				var failure *Error
				if !errors.As(err, &failure) || failure.Code != CodeErrResponseInvalid || failure.Status != status || failure.RequestID != "header-id" {
					t.Fatalf("error = %#v, want ErrResponseInvalid with response metadata", failure)
				}
				if failure.Message == "" {
					t.Fatal("invalid legacy response has an empty public message")
				}
				assertInvalidResponseOmitsUnverifiedData(t, failure)
			})
		}
	}
}

func TestParseHTTPErrorRejectsInvalidNestedError(t *testing.T) {
	for _, scenario := range []struct {
		name string
		body string
	}{
		{name: "empty code", body: `{"error":{"code":"","message":"denied"}}`},
		{name: "whitespace code", body: `{"error":{"code":" \t\n","message":"denied"}}`},
		{name: "empty message", body: `{"error":{"code":"actor_not_linked","message":""}}`},
		{name: "whitespace message", body: `{"error":{"code":"actor_not_linked","message":" \t\n"}}`},
		{name: "transport unavailable code", body: `{"error":{"code":"ErrTransportUnavailable","message":"denied"}}`},
		{name: "timeout code", body: `{"error":{"code":"ErrTimeout","message":"denied"}}`},
		{name: "request cancelled code", body: `{"error":{"code":"ErrRequestCancelled","message":"denied"}}`},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			err := parseHTTPError(http.StatusForbidden, []byte(scenario.body), "header-id")
			var failure *Error
			if !errors.As(err, &failure) || failure.Code != CodeErrResponseInvalid || failure.Status != http.StatusForbidden || failure.RequestID != "header-id" {
				t.Fatalf("error = %#v, want ErrResponseInvalid with response metadata", failure)
			}
			if failure.Message == "" {
				t.Fatal("invalid nested response has an empty public message")
			}
		})
	}
}

func TestInvalidErrorResponsePreservesDecodeCause(t *testing.T) {
	for _, scenario := range []struct {
		name  string
		parse func() error
	}{
		{name: "HTTP error", parse: func() error {
			return parseHTTPError(http.StatusBadGateway, []byte(`{"code":`), "header-id")
		}},
		{name: "required Product envelope", parse: func() error {
			return parseProductHTTPResponse(http.StatusOK, []byte(`{"code":`), &envelopeRequiredResponse{}, "header-id")
		}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			err := scenario.parse()
			var failure *Error
			var syntaxError *json.SyntaxError
			if !errors.As(err, &failure) || failure.Code != CodeErrResponseInvalid || failure.RequestID != "header-id" {
				t.Fatalf("error = %#v, want ErrResponseInvalid with response metadata", failure)
			}
			if !errors.As(err, &syntaxError) {
				t.Fatalf("error = %v, want JSON decode cause", err)
			}
		})
	}
}

func TestClientHTTPErrorCannotImpersonateClientTerminalCode(t *testing.T) {
	for _, code := range []string{CodeErrResponseInvalid, CodeErrTransportUnavailable, CodeErrTimeout, CodeErrRequestCancelled, " ErrConflict "} {
		t.Run(code, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Request-ID", "header-id")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"code":"` + code + `","msg":"service response","details":{"reason":"owner","verification_url":"` + oauthVerificationURLMarker + `"},"data":{"user_code":"` + oauthUserCodeMarker + `"}}`))
			}))
			t.Cleanup(server.Close)
			client, err := New(server.URL, WithAPIKey("test-key"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = client.Close() })
			_, err = client.Workspaces().List(t.Context())
			var failure *Error
			if !errors.As(err, &failure) || failure.Code != CodeErrResponseInvalid || failure.Status != http.StatusServiceUnavailable || failure.RequestID != "header-id" {
				t.Fatalf("error = %#v, want ErrResponseInvalid with HTTP response metadata", failure)
			}
			assertInvalidResponseOmitsUnverifiedData(t, failure)
		})
	}
}
