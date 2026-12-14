package sdk

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	product "github.com/matrixorigin/moi-go-sdk/v5/product"
	"google.golang.org/protobuf/types/known/structpb"
)

type RuntimeGatewayService struct {
	client    *Client
	workspace *string
}

// RuntimeGateway exposes source callbacks and the workspace Product gateway.
func (c *Client) RuntimeGateway() *RuntimeGatewayService { return &RuntimeGatewayService{client: c} }

// ForWorkspace selects ordinary Product identity for model resolution, chat,
// published MCP, and executor access checks in the specified workspace.
func (s *RuntimeGatewayService) ForWorkspace(workspaceID string) *RuntimeGatewayService {
	return &RuntimeGatewayService{client: s.client, workspace: &workspaceID}
}

// RuntimeModelChatRequest carries the extensible OpenAI chat-completions wire object.
type RuntimeModelChatRequest = structpb.Struct

type RuntimeEdgeTokenCheck = product.RuntimeEdgeTokenCheck
type RuntimeEdgeTokenRenewal = product.RuntimeEdgeTokenRenewal
type RuntimeModelResolveRequest = product.RuntimeModelResolveRequest
type RuntimeModelResolution = product.RuntimeModelResolution
type RuntimeRPCRequest = product.RuntimeRPCRequest
type RuntimeRPCResponse = product.RuntimeRPCResponse
type RuntimeExecutorAuthorizationRequest = product.RuntimeExecutorAuthorizationRequest
type ComputeBindingEvent = product.ComputeBindingEvent

func (s *RuntimeGatewayService) call(ctx context.Context, path string, body, result any) error {
	endpoint, err := s.client.nativeURL(path)
	if err != nil {
		return err
	}
	return s.client.doURL(ctx, http.MethodPost, endpoint, "", body, result)
}
func (s *RuntimeGatewayService) CheckEdgeToken(ctx context.Context, token string) (*RuntimeEdgeTokenCheck, error) {
	out := &RuntimeEdgeTokenCheck{}
	err := s.call(ctx, "/api/v1/astra/edge-tokens/check", &product.RuntimeEdgeTokenRequest{Token: token}, out)
	return out, err
}
func (s *RuntimeGatewayService) RenewEdgeToken(ctx context.Context, token string) (*RuntimeEdgeTokenRenewal, error) {
	out := &RuntimeEdgeTokenRenewal{}
	err := s.client.do(ctx, http.MethodPost, "/edge-tokens/renew", "", &product.RuntimeEdgeTokenRequest{Token: token}, out)
	return out, err
}
func (s *RuntimeGatewayService) ResolveModel(ctx context.Context, request *RuntimeModelResolveRequest) (*RuntimeModelResolution, error) {
	if s.workspace != nil {
		return s.resolveWorkspaceModel(ctx, *s.workspace, request)
	}
	out := &RuntimeModelResolution{}
	err := s.call(ctx, "/api/v1/models/resolve", request, out)
	return out, err
}
func (s *RuntimeGatewayService) InvokeModel(ctx context.Context, request *RuntimeModelChatRequest) (*StreamResponse, error) {
	if s.workspace != nil {
		return s.invokeWorkspaceModel(ctx, *s.workspace, request)
	}
	endpoint, err := s.client.nativeURL("/api/v1/models/openai/chat/completions")
	if err != nil {
		return nil, err
	}
	return s.client.doStreamURL(ctx, http.MethodPost, endpoint, "", request, acceptAny, false)
}
func (s *RuntimeGatewayService) MCP(ctx context.Context, request *RuntimeRPCRequest) (*RuntimeRPCResponse, error) {
	if s.workspace != nil {
		return s.publishedWorkspaceMCP(ctx, *s.workspace, request)
	}
	if request.GetMethod() == "notifications/cancelled" && request.GetId() == nil {
		endpoint, err := s.client.nativeURL("/api/v1/mcp/http")
		if err != nil {
			return nil, err
		}
		return nil, s.client.notifyRuntimeMCP(ctx, endpoint, "", request)
	}
	out := &RuntimeRPCResponse{}
	err := s.call(ctx, "/api/v1/mcp/http", request, out)
	return out, err
}
func (s *RuntimeGatewayService) AuthorizeExecutor(ctx context.Context, request *RuntimeExecutorAuthorizationRequest) error {
	if s.workspace != nil {
		return s.authorizeWorkspaceExecutor(ctx, *s.workspace, request)
	}
	return s.call(ctx, "/api/v1/runtime-executors/authorize", request, nil)
}

// authorizeWorkspaceExecutor checks ordinary Product access to the named
// working task and its bound executor. Provider dispatch remains private.
func (s *RuntimeGatewayService) authorizeWorkspaceExecutor(ctx context.Context, workspaceID string, request *RuntimeExecutorAuthorizationRequest) error {
	if workspaceID == "" {
		return ErrWorkspaceRequired
	}
	endpoint, err := s.client.nativeURL("/api/v1/runtime-executors/authorize")
	if err != nil {
		return err
	}
	headers := make(http.Header)
	headers.Set("X-MOI-Executor-Operation", "check-product-executor-access")
	return s.client.doURLWithHeaders(ctx, http.MethodPost, endpoint, workspaceID, request, nil, headers)
}

func (s *RuntimeGatewayService) ApplyComputeBindingEvent(ctx context.Context, request *ComputeBindingEvent) (*ProductData, error) {
	out := &ProductData{}
	err := s.call(ctx, "/api/v1/internal/compute-bindings/events", request, out)
	return out, err
}

// resolveWorkspaceModel resolves a model visible through the Product workspace
// model catalog. The returned URL uses the normal workspace chat API.
func (s *RuntimeGatewayService) resolveWorkspaceModel(ctx context.Context, workspaceID string, request *RuntimeModelResolveRequest) (*RuntimeModelResolution, error) {
	if request.GetModel() == "" {
		return nil, &Error{Code: "ErrParamInvalid", Message: "A workspace model name is required", Status: http.StatusBadRequest}
	}
	switch request.GetGateway() {
	case "", "control-plane", "control-plane-model-gateway":
	default:
		return nil, &Error{Code: "ErrParamInvalid", Message: "Select the MOI workspace model gateway", Status: http.StatusBadRequest}
	}
	workspace, err := pathID(workspaceID)
	if err != nil {
		return nil, err
	}
	catalog, err := s.client.Models(workspaceID).List(ctx, WithQueryParam("type", "chat"))
	if err != nil {
		return nil, err
	}
	for _, model := range catalog.GetModels() {
		if model.GetModel() == request.GetModel() {
			return &RuntimeModelResolution{Model: model.GetModel(), Status: "ready", Protocol: "openai_chat_completions",
				Invoke: &product.RuntimeModelInvokeLocation{Url: s.client.productURL("/workspaces/" + workspace + "/llm/chat/completions")}}, nil
		}
	}
	return nil, &Error{Code: "ErrNotFound", Message: "Requested model is absent from the workspace model catalog", Status: http.StatusNotFound}
}

// invokeWorkspaceModel sends the OpenAI request to the ordinary workspace
// chat endpoint and preserves the selected JSON or streaming response.
func (s *RuntimeGatewayService) invokeWorkspaceModel(ctx context.Context, workspaceID string, request *RuntimeModelChatRequest) (*StreamResponse, error) {
	workspace, err := pathID(workspaceID)
	if err != nil {
		return nil, err
	}
	return s.client.doStreamWithAccept(ctx, http.MethodPost, "/workspaces/"+workspace+"/llm/chat/completions", workspaceID, request, acceptAny)
}

// publishedWorkspaceMCP invokes a workspace-published tool through the normal
// Product identity and each published tool's authorization boundary.
func (s *RuntimeGatewayService) publishedWorkspaceMCP(ctx context.Context, workspaceID string, request *RuntimeRPCRequest) (*RuntimeRPCResponse, error) {
	workspace, err := pathID(workspaceID)
	if err != nil {
		return nil, err
	}
	path := "/workspaces/" + workspace + "/published-mcp"
	if request.GetId() == nil && strings.HasPrefix(request.GetMethod(), "notifications/") {
		return nil, s.client.notifyRuntimeMCP(ctx, s.client.productURL(path), workspaceID, request)
	}
	out := &RuntimeRPCResponse{}
	err = s.client.do(ctx, http.MethodPost, path, workspaceID, request, out)
	return out, err
}

// WorkspaceMCP exposes the Agent's tools under the caller's Product identity.
// An explicit legacy runtime authorization is verified for its bound Agent.
func (s *AgentService) WorkspaceMCP(ctx context.Context, agentID string, request *RuntimeRPCRequest) (*RuntimeRPCResponse, error) {
	workspace, err := pathID(s.workspaceID)
	if err != nil {
		return nil, err
	}
	agent, err := pathID(agentID)
	if err != nil {
		return nil, err
	}
	if request.GetMethod() == "notifications/cancelled" && request.GetId() == nil {
		endpoint := s.client.productURL("/workspaces/" + workspace + "/agents/" + agent + "/mcp/http")
		return nil, s.client.notifyRuntimeMCP(ctx, endpoint, s.workspaceID, request)
	}
	out := &RuntimeRPCResponse{}
	err = s.do(ctx, http.MethodPost, "/workspaces/"+workspace+"/agents/"+agent+"/mcp/http", request, out)
	return out, err
}

// Notification acceptance is not a tool response or execution-settlement proof.
func (c *Client) notifyRuntimeMCP(ctx context.Context, endpoint, workspaceID string, request *RuntimeRPCRequest) error {
	response, err := c.doStreamURL(ctx, http.MethodPost, endpoint, workspaceID, request, contentTypeJSON, false)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1))
	if err != nil {
		return fmt.Errorf("read MCP notification acknowledgement: %w", err)
	}
	if response.StatusCode != http.StatusAccepted || len(body) != 0 {
		return &Error{Code: CodeErrResponseInvalid, Message: "MCP notification requires an empty HTTP 202 acknowledgement", RequestID: response.Header.Get(headerRequestID)}
	}
	return nil
}
