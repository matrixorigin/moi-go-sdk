package sdk

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"sync"

	"golang.org/x/net/websocket"
)

// SandboxTerminal owns the authenticated terminal connection and its framing.
// One receiver and one sender may run concurrently.
type SandboxTerminal struct {
	connection      *websocket.Conn
	readMu, writeMu sync.Mutex
}

func (s *SandboxService) ConnectTerminal(ctx context.Context, id, token string, cols, rows uint32) (*SandboxTerminal, error) {
	path, err := pathID(id)
	if err != nil {
		return nil, err
	}
	endpoint, err := url.Parse(s.client.productURL("/agent-sandboxes/" + path + "/terminal/ws"))
	if err != nil {
		return nil, err
	}
	origin := endpoint.Scheme + "://" + endpoint.Host
	if endpoint.Scheme == "https" {
		endpoint.Scheme = "wss"
	} else {
		endpoint.Scheme = "ws"
	}
	endpoint.RawQuery = url.Values{"workspace_id": {s.workspaceID}, "token": {token}, "cols": {strconv.FormatUint(uint64(cols), 10)}, "rows": {strconv.FormatUint(uint64(rows), 10)}}.Encode()
	config, err := websocket.NewConfig(endpoint.String(), origin)
	if err != nil {
		return nil, err
	}
	connection, err := config.DialContext(ctx)
	if err != nil {
		return nil, err
	}
	return &SandboxTerminal{connection: connection}, nil
}
func (s *SandboxTerminal) Close() error { return s.connection.Close() }
func (s *SandboxTerminal) WriteInput(ctx context.Context, data []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return webSocketOperation(ctx, s.connection.SetWriteDeadline, func() error { return websocket.Message.Send(s.connection, data) })
}

// SandboxTerminalFrame distinguishes text controls from binary PTY output.
type SandboxTerminalFrame webSocketFrame

// ReceiveFrame preserves the wire type even when PTY output looks like JSON.
func (s *SandboxTerminal) ReceiveFrame(ctx context.Context) (*SandboxTerminalFrame, error) {
	s.readMu.Lock()
	defer s.readMu.Unlock()
	var frame SandboxTerminalFrame
	if err := webSocketOperation(ctx, s.connection.SetReadDeadline, func() error {
		return webSocketFrameCodec.Receive(s.connection, (*webSocketFrame)(&frame))
	}); err != nil {
		return nil, err
	}
	return &frame, nil
}

// Receive returns the original payload. Use ReceiveFrame for control messages.
func (s *SandboxTerminal) Receive(ctx context.Context) ([]byte, error) {
	frame, err := s.ReceiveFrame(ctx)
	if err != nil {
		return nil, err
	}
	return frame.Data, nil
}

type terminalControl struct {
	Type  string `json:"type"`
	Token string `json:"token,omitempty"`
	Cols  uint32 `json:"cols,omitempty"`
	Rows  uint32 `json:"rows,omitempty"`
}

// Renew sends a freshly issued terminal ticket on the existing connection.
// Wait for a text "renewed" frame via ReceiveFrame to confirm acceptance.
func (s *SandboxTerminal) Renew(ctx context.Context, token string) error {
	return s.sendControl(ctx, terminalControl{Type: "renew", Token: token})
}

func (s *SandboxTerminal) Resize(ctx context.Context, cols, rows uint32) error {
	return s.sendControl(ctx, terminalControl{Type: "resize", Cols: cols, Rows: rows})
}

func (s *SandboxTerminal) sendControl(ctx context.Context, frame terminalControl) error {
	raw, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return webSocketOperation(ctx, s.connection.SetWriteDeadline, func() error { return websocket.Message.Send(s.connection, string(raw)) })
}
