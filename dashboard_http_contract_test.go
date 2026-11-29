package sdk

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func TestDashboardMatchesSharedHTTPContract(t *testing.T) {
	var cases []struct {
		Name, Operation, Method, Path, CSV string
		DashboardID                        string `json:"dashboard_id"`
		PublicToken                        string `json:"public_token"`
		ChartID                            string `json:"chart_id"`
		Anonymous                          bool   `json:"anonymous"`
		Input, Request, Response           json.RawMessage
		Query                              map[string]string
		Status                             int
	}
	data, err := os.ReadFile("testdata/dashboard_http_contract.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range cases {
		t.Run(scenario.Name, func(t *testing.T) {
			t.Parallel()
			decodeJSON := func(data []byte) any {
				t.Helper()
				var result any
				decoder := json.NewDecoder(bytes.NewReader(data))
				decoder.UseNumber()
				if err := decoder.Decode(&result); err != nil {
					t.Fatal(err)
				}
				return result
			}
			query := url.Values{}
			var options []QueryOption
			for key, value := range scenario.Query {
				query.Set(key, value)
				options = append(options, WithQueryParam(key, value))
			}
			received := make(chan any, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != scenario.Method || r.URL.Path != scenario.Path || !reflect.DeepEqual(r.URL.Query(), query) {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.RequestURI())
				}
				if scenario.Anonymous {
					for _, header := range []string{"X-API-Key", "Authorization", "Cookie", "X-Workspace-ID", "X-MOI-Role-ID"} {
						if got := r.Header.Get(header); got != "" {
							t.Errorf("anonymous request leaked %s=%q", header, got)
						}
					}
				} else if r.Header.Get("X-API-Key") != "synthetic-key" || r.Header.Get("X-Workspace-ID") != "workspace-1" {
					t.Errorf("unexpected scoped request: %s %s", r.Method, r.URL.RequestURI())
				}
				raw, err := io.ReadAll(r.Body)
				var body any
				if err != nil {
					t.Error(err)
				} else if len(raw) > 0 {
					decoder := json.NewDecoder(bytes.NewReader(raw))
					decoder.UseNumber()
					if err := decoder.Decode(&body); err != nil {
						t.Error(err)
					}
				}
				received <- body
				if scenario.CSV != "" {
					w.Header().Set("Content-Type", "text/csv; charset=utf-8")
					w.WriteHeader(scenario.Status)
					_, _ = io.WriteString(w, scenario.CSV)
				} else {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(scenario.Status)
					_, _ = w.Write(scenario.Response)
				}
			}))
			t.Cleanup(server.Close)
			client, err := New(
				server.URL+"/newmoi",
				WithAPIKey("synthetic-key"),
				WithToken("synthetic-bearer"),
				WithSessionCookie("moi_session=synthetic"),
				WithWorkspaceCurrentRoleID("workspace-1", "7"),
			)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = client.Close() })
			service := client.Dashboard("workspace-1")
			decode := func(request proto.Message) {
				t.Helper()
				if err := protojson.Unmarshal(scenario.Input, request); err != nil {
					t.Fatal(err)
				}
			}
			var result any
			var callErr error
			switch scenario.Operation {
			case "task-execution-overview":
				result, callErr = service.TaskExecutionOverview(t.Context())
			case "create", "update":
				request := &DataDashboardMutationRequest{}
				decode(request)
				if scenario.Operation == "create" {
					result, callErr = service.Create(t.Context(), request)
				} else {
					result, callErr = service.Update(t.Context(), scenario.DashboardID, request)
				}
			case "list":
				request := &DataDashboardListRequest{}
				decode(request)
				result, callErr = service.List(t.Context(), request)
			case "get":
				result, callErr = service.Get(t.Context(), scenario.DashboardID)
			case "delete":
				result, callErr = service.Delete(t.Context(), scenario.DashboardID)
			case "get-data-dashboard-publication":
				result, callErr = service.GetDataDashboardPublication(t.Context(), scenario.DashboardID)
			case "publish-data-dashboard":
				request := &DataDashboardPublishRequest{}
				decode(request)
				result, callErr = service.PublishDataDashboard(t.Context(), scenario.DashboardID, request)
			case "get-public-data-dashboard":
				result, callErr = service.GetPublicDataDashboard(t.Context(), scenario.PublicToken)
			case "get-public-data-dashboard-chart-result":
				result, callErr = service.GetPublicDataDashboardChartResult(t.Context(), scenario.PublicToken, scenario.ChartID, options...)
			case "create-chart", "update-chart":
				request := &DataDashboardChartMutationRequest{}
				decode(request)
				if scenario.Operation == "create-chart" {
					result, callErr = service.CreateChart(t.Context(), scenario.DashboardID, request)
				} else {
					result, callErr = service.UpdateChart(t.Context(), scenario.DashboardID, scenario.ChartID, request)
				}
			case "delete-chart":
				result, callErr = service.DeleteChart(t.Context(), scenario.DashboardID, scenario.ChartID)
			case "update-chart-order":
				request := &DataDashboardChartOrderRequest{}
				decode(request)
				result, callErr = service.UpdateChartOrder(t.Context(), scenario.DashboardID, request)
			case "preview-sql":
				var input struct {
					SQLText string  `json:"sql_text"`
					ChartID *string `json:"chart_id"`
				}
				if err := json.Unmarshal(scenario.Input, &input); err != nil {
					t.Fatal(err)
				}
				var options []DashboardPreviewOption
				if input.ChartID != nil {
					options = append(options, WithDashboardPreviewChartID(*input.ChartID))
				}
				result, callErr = service.PreviewSQL(t.Context(), scenario.DashboardID, input.SQLText, options...)
			case "generate-sql":
				var input struct{ Question, Title string }
				if err := json.Unmarshal(scenario.Input, &input); err != nil {
					t.Fatal(err)
				}
				result, callErr = service.GenerateSQL(t.Context(), scenario.DashboardID, input.Question, input.Title)
			case "refresh":
				result, callErr = service.Refresh(t.Context(), scenario.DashboardID)
			case "run-chart":
				result, callErr = service.RunChart(t.Context(), scenario.DashboardID, scenario.ChartID)
			case "chart-result":
				result, callErr = service.ChartResult(t.Context(), scenario.DashboardID, scenario.ChartID, options...)
			case "download-chart-result":
				result, callErr = service.DownloadChartResult(t.Context(), scenario.DashboardID, scenario.ChartID, options...)
			case "drill-through", "download-drill-through":
				request := &DataDashboardDrillThroughRequest{}
				decode(request)
				if scenario.Operation == "drill-through" {
					result, callErr = service.DrillThrough(t.Context(), scenario.DashboardID, scenario.ChartID, request)
				} else {
					result, callErr = service.DownloadDrillThrough(t.Context(), scenario.DashboardID, scenario.ChartID, request)
				}
			default:
				t.Fatalf("unsupported fixture operation: %s", scenario.Operation)
			}
			select {
			case body := <-received:
				if want := decodeJSON(scenario.Request); !reflect.DeepEqual(body, want) {
					t.Errorf("HTTP body=%v, want=%v", body, want)
				}
			default:
				t.Fatal("no HTTP request received")
			}
			var response struct {
				Code, Msg string
				Data      json.RawMessage
			}
			if err := json.Unmarshal(scenario.Response, &response); err != nil {
				t.Fatal(err)
			}
			if scenario.Status >= 400 {
				var failure *Error
				if !errors.As(callErr, &failure) || failure.Code != response.Code || failure.Message != response.Msg || failure.Status != scenario.Status {
					t.Fatalf("owner error changed: %v", callErr)
				}
				return
			}
			if callErr != nil {
				t.Fatal(callErr)
			}
			switch value := result.(type) {
			case *StreamResponse:
				t.Cleanup(func() { _ = value.Body.Close() })
				body, err := io.ReadAll(value.Body)
				if err != nil || string(body) != scenario.CSV {
					t.Fatalf("CSV=%q, want=%q, error=%v", body, scenario.CSV, err)
				}
			case proto.Message:
				want := value.ProtoReflect().New().Interface()
				if err := protojson.Unmarshal(response.Data, want); err != nil {
					t.Fatal(err)
				}
				if !proto.Equal(value, want) {
					t.Errorf("response=%v, want=%v", value, want)
				}
			default:
				encoded, err := json.Marshal(value)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(decodeJSON(encoded), decodeJSON(response.Data)) {
					t.Errorf("response=%s, want=%s", encoded, response.Data)
				}
			}
		})
	}
}

func TestPublicDashboardAnonymousAndValidationBoundaries(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, header := range []string{"X-API-Key", "Authorization", "Cookie", "X-Workspace-ID", "X-MOI-Role-ID"} {
			if got := r.Header.Get(header); got != "" {
				t.Errorf("anonymous request sent %s=%q", header, got)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/newmoi/public/data-dashboards/leaked-token" {
			_, _ = io.WriteString(w, `{"code":"OK","msg":"ok","data":{"name":"board","published_at":"2026-11-16T04:00:00Z","charts":[{"ID":"c1","Name":"Chart","ChartType":"line","SQLText":"SELECT secret"}]}}`)
			return
		}
		_, _ = io.WriteString(w, `{"code":"OK","msg":"ok","data":{"name":"board","published_at":"2026-11-16T04:00:00Z","charts":[]}}`)
	}))
	t.Cleanup(server.Close)

	unauthClient, err := New(server.URL+"/newmoi", WithUnauthenticated())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unauthClient.Close() })

	board, err := unauthClient.Dashboard("").GetPublicDataDashboard(t.Context(), "clean-token")
	if err != nil || board.GetName() != "board" {
		t.Fatalf("unauthenticated public read failed: board=%+v err=%v", board, err)
	}
	if _, err := unauthClient.Dashboard("").GetPublicDataDashboard(t.Context(), "leaked-token"); err == nil {
		t.Fatal("expected unknown SQLText field on PublicDataDashboardChart to fail strict decode")
	}
	if _, err := unauthClient.Dashboard("").GetDataDashboardPublication(t.Context(), "d-1"); !IsCode(err, ErrWorkspaceRequired.Code) {
		t.Fatalf("expected ErrWorkspaceRequired, got %v", err)
	}
	if _, err := unauthClient.Dashboard("ws-1").PublishDataDashboard(t.Context(), "d-1", nil); !IsCode(err, "ErrRequestRequired") {
		t.Fatalf("expected ErrRequestRequired, got %v", err)
	}
	if _, err := unauthClient.Dashboard("").GetPublicDataDashboard(t.Context(), ""); !IsCode(err, ErrIDRequired.Code) {
		t.Fatalf("expected ErrIDRequired for empty token, got %v", err)
	}

	closedServer := httptest.NewServer(http.NotFoundHandler())
	closedURL := closedServer.URL
	closedServer.Close()
	offlineClient, err := New(closedURL+"/newmoi", WithUnauthenticated())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = offlineClient.Close() })
	if _, err := offlineClient.Dashboard("").GetPublicDataDashboard(t.Context(), "tok-1"); !IsCode(err, "ErrTransportUnavailable") {
		t.Fatalf("expected ErrTransportUnavailable when service is unreachable, got %v", err)
	}
}
