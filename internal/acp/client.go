package acp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	ErrCLINotFound   = errors.New("Antigravity CLI (agy) was not found in PATH")
	ErrAuthRequired  = errors.New("Antigravity requires sign-in. Run `agy login` in a terminal, then try again")
	ErrQuotaExceeded = errors.New("Antigravity quota reached. Wait for quota reset before sending again")
	ErrModelRejected = errors.New("Antigravity could not switch to that model")
	ErrProtocol      = errors.New("Antigravity connection interrupted")
)

const (
	defaultStartupTimeout = 20 * time.Second
	cancelGraceTimeout    = 2 * time.Second
	closeRPCTimeout       = 300 * time.Millisecond
	processExitGrace      = 500 * time.Millisecond
	maxLineBytes          = 4 << 20 // 4 MiB per JSON-RPC message
)

// Config configures an Antigravity ACP subprocess.
type Config struct {
	Command        string
	Args           []string
	CWD            string
	SettingsPath   string
	Env            []string
	ClientName     string
	ClientVersion  string
	StartupTimeout time.Duration
}

// ModelOption describes one model variant advertised by the ACP session.
type ModelOption struct {
	ID   string
	Name string
}

// SessionInfo summarizes the verified ACP session metadata.
type SessionInfo struct {
	SessionID       string
	TierID          string
	TierName        string
	ModeID          string
	ModelID         string
	ModelName       string
	AvailableModels []ModelOption
	AgentName       string
	AgentVersion    string
}

// Event is emitted during a prompt turn for streamed text, tool activity,
// or interactive permission requests.
type Event struct {
	Text       string
	Tool       *ToolEvent
	Permission *PermissionRequest
}

// ToolEvent describes a tool call reported by the ACP agent.
type ToolEvent struct {
	ID        string
	Title     string
	Name      string
	Kind      string
	Status    string
	Locations []string
	Output    string
	Diff      string
}

// PermissionOption is one choice offered by the agent in session/request_permission.
type PermissionOption struct {
	OptionID string `json:"optionId"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
}

// PermissionDecision is the user's answer to a PermissionRequest.
type PermissionDecision struct {
	Cancelled bool
	OptionID  string
}

// PermissionRequest asks the user to approve or deny a single ACP tool action.
type PermissionRequest struct {
	ToolCallID string
	Title      string
	Name       string
	Kind       string
	Command    string
	Locations  []string
	Diff       string
	Options    []PermissionOption

	once     sync.Once
	decision chan PermissionDecision
}

// NewPermissionRequest initializes req's decision channel and returns it.
func NewPermissionRequest(req *PermissionRequest) (*PermissionRequest, <-chan PermissionDecision) {
	ch := make(chan PermissionDecision, 1)
	req.decision = ch
	return req, ch
}

// Respond delivers the user's decision once. Safe to call multiple times.
func (r *PermissionRequest) Respond(d PermissionDecision) {
	if r == nil || r.decision == nil {
		return
	}
	r.once.Do(func() {
		r.decision <- d
	})
}

// TurnResult holds the final outcome of a session/prompt call.
type TurnResult struct {
	StopReason string
}

// Client owns a single agy acp subprocess and its verified ACP session.
type Client struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	infoMu    sync.RWMutex
	info      SessionInfo
	canClose  bool
	writeMu   sync.Mutex
	promptMu  sync.Mutex
	pendingMu sync.Mutex
	nextID    int64
	pending   map[int64]chan rpcResponse

	turnMu     sync.Mutex
	activeTurn *activePrompt

	closed    chan struct{}
	readDone  chan struct{}
	closeOnce sync.Once
}

type activePrompt struct {
	ctx        context.Context
	emit       func(Event)
	tools      map[string]*ToolEvent
	permMu     sync.Mutex
	activePerm *PermissionRequest
}

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	result json.RawMessage
	err    *rpcError
	broken bool
}

// Start validates local safeguards, spawns agy acp, initializes ACP, and
// verifies Google AI Pro tier and default review mode before returning.
func Start(ctx context.Context, cfg Config) (*Client, error) {
	if err := CheckSettings(cfg.SettingsPath); err != nil {
		return nil, err
	}
	bin, err := resolveCommand(cfg.Command)
	if err != nil {
		return nil, err
	}
	args := cfg.Args
	if len(args) == 0 {
		args = []string{"acp", "--sandbox"}
	}
	cwd := cfg.CWD
	if cwd == "" {
		cwd, err = os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("%w: could not resolve working directory", ErrBlockedPolicy)
		}
	}
	cwd, err = filepath.Abs(cwd)
	if err != nil {
		return nil, fmt.Errorf("%w: could not resolve working directory", ErrBlockedPolicy)
	}
	env := cfg.Env
	if env == nil {
		env = os.Environ()
	}
	clientName := cfg.ClientName
	if clientName == "" {
		clientName = "maki"
	}
	clientVersion := cfg.ClientVersion
	if clientVersion == "" {
		clientVersion = "dev"
	}
	timeout := cfg.StartupTimeout
	if timeout <= 0 {
		timeout = defaultStartupTimeout
	}
	startCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.Command(bin, args...)
	cmd.Dir = cwd
	cmd.Env = SanitizedEnv(env)
	cmd.Stderr = io.Discard
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, ErrProtocol
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, ErrProtocol
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			return nil, ErrCLINotFound
		}
		return nil, fmt.Errorf("%w: could not start Antigravity CLI", ErrProtocol)
	}

	c := &Client{
		cmd:      cmd,
		stdin:    stdin,
		pending:  make(map[int64]chan rpcResponse),
		closed:   make(chan struct{}),
		readDone: make(chan struct{}),
	}
	go c.readLoop(stdout)

	if err := c.handshake(startCtx, cwd, clientName, clientVersion); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

func resolveCommand(name string) (string, error) {
	if name == "" {
		name = "agy"
	}
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	if name == "agy" {
		if home, err := os.UserHomeDir(); err == nil {
			candidate := filepath.Join(home, ".local", "bin", "agy")
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate, nil
			}
		}
	}
	return "", ErrCLINotFound
}

func (c *Client) handshake(ctx context.Context, cwd, clientName, clientVersion string) error {
	var initRes struct {
		ProtocolVersion   int `json:"protocolVersion"`
		AgentCapabilities struct {
			SessionCapabilities struct {
				Close json.RawMessage `json:"close"`
			} `json:"sessionCapabilities"`
		} `json:"agentCapabilities"`
		AgentInfo struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"agentInfo"`
	}
	err := c.call(ctx, "initialize", map[string]any{
		"protocolVersion":    1,
		"clientCapabilities": map[string]any{},
		"clientInfo": map[string]string{
			"name":    clientName,
			"version": clientVersion,
		},
	}, &initRes)
	if err != nil {
		return err
	}
	if initRes.ProtocolVersion != 1 {
		return fmt.Errorf("%w: unsupported ACP protocol version", ErrProtocol)
	}
	c.canClose = len(initRes.AgentCapabilities.SessionCapabilities.Close) > 0 &&
		string(bytes.TrimSpace(initRes.AgentCapabilities.SessionCapabilities.Close)) != "null"

	var sessRes struct {
		SessionID string `json:"sessionId"`
		Models    struct {
			CurrentModelID  string `json:"currentModelId"`
			AvailableModels []struct {
				ModelID string `json:"modelId"`
				Name    string `json:"name"`
			} `json:"availableModels"`
		} `json:"models"`
		Modes struct {
			CurrentModeID  string `json:"currentModeId"`
			AvailableModes []struct {
				ID string `json:"id"`
			} `json:"availableModes"`
		} `json:"modes"`
		Meta struct {
			Antigravity struct {
				Tier *struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				} `json:"tier"`
			} `json:"antigravity"`
		} `json:"_meta"`
	}
	err = c.call(ctx, "session/new", map[string]any{
		"cwd":        cwd,
		"mcpServers": []any{},
	}, &sessRes)
	if err != nil {
		return err
	}
	if strings.TrimSpace(sessRes.SessionID) == "" {
		return fmt.Errorf("%w: missing ACP session identifier", ErrProtocol)
	}
	tier := sessRes.Meta.Antigravity.Tier
	if tier == nil || strings.TrimSpace(tier.ID) == "" {
		return fmt.Errorf("%w: Antigravity did not report an active plan tier; Google AI Pro cannot be verified", ErrBlockedPolicy)
	}
	if tier.ID != RequiredTierID {
		label := strings.TrimSpace(tier.Name)
		if label == "" {
			label = tier.ID
		}
		return fmt.Errorf("%w: Antigravity is not using the Google AI Pro plan (reported: %s)", ErrBlockedPolicy, label)
	}
	modeID := strings.TrimSpace(sessRes.Modes.CurrentModeID)
	if modeID != RequiredModeID {
		hasDefault := false
		for _, m := range sessRes.Modes.AvailableModes {
			if m.ID == RequiredModeID {
				hasDefault = true
				break
			}
		}
		if !hasDefault {
			return fmt.Errorf("%w: Antigravity does not advertise default review mode; cannot guarantee permission prompts", ErrBlockedPolicy)
		}
		if err := c.call(ctx, "session/set_mode", map[string]any{
			"sessionId": sessRes.SessionID,
			"modeId":    RequiredModeID,
		}, nil); err != nil {
			return fmt.Errorf("%w: could not switch Antigravity to default review mode", ErrBlockedPolicy)
		}
		modeID = RequiredModeID
	}

	tierName := strings.TrimSpace(tier.Name)
	if tierName == "" {
		tierName = "Google AI Pro"
	}
	availableModels := make([]ModelOption, 0, len(sessRes.Models.AvailableModels))
	seenModels := make(map[string]struct{}, len(sessRes.Models.AvailableModels))
	for _, raw := range sessRes.Models.AvailableModels {
		id := strings.TrimSpace(raw.ModelID)
		if id == "" {
			continue
		}
		if _, dup := seenModels[id]; dup {
			continue
		}
		seenModels[id] = struct{}{}
		name := strings.TrimSpace(raw.Name)
		if name == "" {
			name = id
		}
		availableModels = append(availableModels, ModelOption{ID: id, Name: name})
	}
	modelID := strings.TrimSpace(sessRes.Models.CurrentModelID)
	c.infoMu.Lock()
	c.info = SessionInfo{
		SessionID:       sessRes.SessionID,
		TierID:          tier.ID,
		TierName:        tierName,
		ModeID:          modeID,
		ModelID:         modelID,
		ModelName:       lookupModelName(availableModels, modelID),
		AvailableModels: availableModels,
		AgentName:       strings.TrimSpace(initRes.AgentInfo.Name),
		AgentVersion:    strings.TrimSpace(initRes.AgentInfo.Version),
	}
	c.infoMu.Unlock()
	return nil
}

func lookupModelName(models []ModelOption, id string) string {
	for _, m := range models {
		if m.ID == id {
			return m.Name
		}
	}
	return id
}

// Info returns a snapshot of the verified ACP session metadata.
func (c *Client) Info() SessionInfo {
	c.infoMu.RLock()
	info := c.info
	info.AvailableModels = slices.Clone(c.info.AvailableModels)
	c.infoMu.RUnlock()
	return info
}

// SetModel switches the active model for the current ACP session without
// changing the review mode or starting a new session.
func (c *Client) SetModel(ctx context.Context, modelID string) error {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return errors.New("missing ACP model identifier")
	}

	c.promptMu.Lock()
	defer c.promptMu.Unlock()

	select {
	case <-c.closed:
		return ErrProtocol
	default:
	}

	c.infoMu.RLock()
	sessionID := c.info.SessionID
	c.infoMu.RUnlock()
	if sessionID == "" {
		return ErrProtocol
	}

	rpcErr, err := c.callRPC(ctx, "session/set_model", map[string]any{
		"sessionId": sessionID,
		"modelId":   modelID,
	}, nil)
	if err != nil {
		return err
	}
	if rpcErr != nil {
		return mapSetModelRPCError(rpcErr)
	}

	c.infoMu.Lock()
	c.info.ModelID = modelID
	c.info.ModelName = lookupModelName(c.info.AvailableModels, modelID)
	c.infoMu.Unlock()
	return nil
}

// Prompt sends one user message to the active ACP session and streams updates
// through emit until the turn completes, fails, or ctx is cancelled.
func (c *Client) Prompt(ctx context.Context, text string, emit func(Event)) (TurnResult, error) {
	c.promptMu.Lock()
	defer c.promptMu.Unlock()

	select {
	case <-c.closed:
		return TurnResult{}, ErrProtocol
	default:
	}

	ap := &activePrompt{
		ctx:   ctx,
		emit:  emit,
		tools: make(map[string]*ToolEvent),
	}
	c.turnMu.Lock()
	c.activeTurn = ap
	c.turnMu.Unlock()
	defer func() {
		ap.cancelPermission()
		c.turnMu.Lock()
		if c.activeTurn == ap {
			c.activeTurn = nil
		}
		c.turnMu.Unlock()
	}()

	id, ch, err := c.sendRequest("session/prompt", map[string]any{
		"sessionId": c.info.SessionID,
		"prompt": []map[string]string{
			{"type": "text", "text": text},
		},
	})
	if err != nil {
		return TurnResult{}, err
	}
	defer c.dropPending(id)

	select {
	case resp := <-ch:
		return decodePromptResponse(resp)
	case <-ctx.Done():
		ap.cancelPermission()
		_ = c.sendNotification("session/cancel", map[string]any{
			"sessionId": c.info.SessionID,
		})
		timer := time.NewTimer(cancelGraceTimeout)
		defer timer.Stop()
		select {
		case resp := <-ch:
			if resp.broken {
				return TurnResult{}, ErrProtocol
			}
			return TurnResult{StopReason: "cancelled"}, ctx.Err()
		case <-timer.C:
			// The agent did not acknowledge cancellation in time; close it so
			// late updates cannot bleed into a future turn.
			_ = c.Close()
			return TurnResult{StopReason: "cancelled"}, ctx.Err()
		case <-c.closed:
			return TurnResult{StopReason: "cancelled"}, ctx.Err()
		}
	case <-c.closed:
		return TurnResult{}, ErrProtocol
	}
}

func decodePromptResponse(resp rpcResponse) (TurnResult, error) {
	if resp.broken {
		return TurnResult{}, ErrProtocol
	}
	if resp.err != nil {
		return TurnResult{}, mapRPCError(resp.err)
	}
	var out struct {
		StopReason string `json:"stopReason"`
	}
	if len(resp.result) > 0 {
		if err := json.Unmarshal(resp.result, &out); err != nil {
			return TurnResult{}, ErrProtocol
		}
	}
	return TurnResult{StopReason: out.StopReason}, nil
}

// Close stops the ACP session and terminates the subprocess cleanly.
func (c *Client) Close() error {
	c.closeOnce.Do(func() {
		if c.canClose && c.info.SessionID != "" {
			closeCtx, cancel := context.WithTimeout(context.Background(), closeRPCTimeout)
			_ = c.call(closeCtx, "session/close", map[string]any{
				"sessionId": c.info.SessionID,
			}, nil)
			cancel()
		}
		c.turnMu.Lock()
		ap := c.activeTurn
		c.turnMu.Unlock()
		if ap != nil {
			ap.cancelPermission()
		}
		close(c.closed)
		_ = c.stdin.Close()

		waitDone := make(chan struct{})
		go func() {
			_ = c.cmd.Wait()
			close(waitDone)
		}()
		select {
		case <-waitDone:
		case <-time.After(processExitGrace):
			if c.cmd.Process != nil {
				_ = c.cmd.Process.Kill()
			}
			<-waitDone
		}
		<-c.readDone
	})
	return nil
}

func (c *Client) call(ctx context.Context, method string, params any, out any) error {
	rpcErr, err := c.callRPC(ctx, method, params, out)
	if err != nil {
		return err
	}
	if rpcErr != nil {
		return mapRPCError(rpcErr)
	}
	return nil
}

func (c *Client) callRPC(ctx context.Context, method string, params any, out any) (*rpcError, error) {
	id, ch, err := c.sendRequest(method, params)
	if err != nil {
		return nil, err
	}
	defer c.dropPending(id)

	select {
	case resp := <-ch:
		if resp.broken {
			return nil, ErrProtocol
		}
		if resp.err != nil {
			return resp.err, nil
		}
		if out != nil && len(resp.result) > 0 {
			if err := json.Unmarshal(resp.result, out); err != nil {
				return nil, ErrProtocol
			}
		}
		return nil, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.closed:
		return nil, ErrProtocol
	}
}

func (c *Client) sendRequest(method string, params any) (int64, chan rpcResponse, error) {
	c.pendingMu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan rpcResponse, 1)
	c.pending[id] = ch
	c.pendingMu.Unlock()

	err := c.writeJSON(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		c.dropPending(id)
		return 0, nil, ErrProtocol
	}
	return id, ch, nil
}

func (c *Client) sendNotification(method string, params any) error {
	return c.writeJSON(map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	})
}

func (c *Client) writeJSON(payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	select {
	case <-c.closed:
		return ErrProtocol
	default:
	}
	_, err = c.stdin.Write(data)
	return err
}

func (c *Client) dropPending(id int64) {
	c.pendingMu.Lock()
	delete(c.pending, id)
	c.pendingMu.Unlock()
}

func (c *Client) failAllPending() {
	c.pendingMu.Lock()
	for id, ch := range c.pending {
		select {
		case ch <- rpcResponse{broken: true}:
		default:
		}
		delete(c.pending, id)
	}
	c.pendingMu.Unlock()
}

func (c *Client) readLoop(stdout io.Reader) {
	defer close(c.readDone)
	defer c.failAllPending()

	reader := bufio.NewReaderSize(stdout, 64<<10)
	for {
		line, err := readBoundedLine(reader, maxLineBytes)
		if err != nil {
			return
		}
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var env rpcEnvelope
		if err := json.Unmarshal(line, &env); err != nil {
			return
		}
		if env.Method == "" {
			c.dispatchResponse(env)
			continue
		}
		if len(env.ID) > 0 && string(bytes.TrimSpace(env.ID)) != "null" {
			// Incoming request from agent (e.g. session/request_permission).
			// Handle in a goroutine so the reader stays responsive to updates
			// and prompt responses.
			go c.handleAgentRequest(env)
			continue
		}
		c.handleNotification(env)
	}
}

func readBoundedLine(r *bufio.Reader, limit int) ([]byte, error) {
	var buf []byte
	for {
		part, isPrefix, err := r.ReadLine()
		if err != nil {
			if len(buf) > 0 && errors.Is(err, io.EOF) {
				return buf, nil
			}
			return nil, err
		}
		if len(buf)+len(part) > limit {
			return nil, ErrProtocol
		}
		buf = append(buf, part...)
		if !isPrefix {
			return buf, nil
		}
	}
}

func (c *Client) dispatchResponse(env rpcEnvelope) {
	var id int64
	if err := json.Unmarshal(env.ID, &id); err != nil {
		return
	}
	c.pendingMu.Lock()
	ch, ok := c.pending[id]
	if ok {
		delete(c.pending, id)
	}
	c.pendingMu.Unlock()
	if ok {
		ch <- rpcResponse{result: env.Result, err: env.Error}
	}
}

func (c *Client) handleNotification(env rpcEnvelope) {
	if env.Method != "session/update" {
		return
	}
	c.turnMu.Lock()
	ap := c.activeTurn
	c.turnMu.Unlock()
	if ap == nil || ap.emit == nil {
		return
	}
	var params struct {
		SessionID string          `json:"sessionId"`
		Update    json.RawMessage `json:"update"`
	}
	if err := json.Unmarshal(env.Params, &params); err != nil {
		return
	}
	if c.info.SessionID != "" && params.SessionID != "" && params.SessionID != c.info.SessionID {
		return
	}
	var head struct {
		SessionUpdate string `json:"sessionUpdate"`
	}
	if err := json.Unmarshal(params.Update, &head); err != nil {
		return
	}
	switch head.SessionUpdate {
	case "agent_message_chunk":
		var chunk struct {
			Content struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		}
		if err := json.Unmarshal(params.Update, &chunk); err == nil && chunk.Content.Type == "text" && chunk.Content.Text != "" {
			ap.emit(Event{Text: chunk.Content.Text})
		}
	case "tool_call", "tool_call_update":
		if ev := ap.mergeToolUpdate(params.Update); ev != nil {
			ap.emit(Event{Tool: ev})
		}
	}
}

func (c *Client) handleAgentRequest(env rpcEnvelope) {
	if env.Method != "session/request_permission" {
		_ = c.writeJSON(map[string]any{
			"jsonrpc": "2.0",
			"id":      env.ID,
			"error": map[string]any{
				"code":    -32601,
				"message": "Method not supported",
			},
		})
		return
	}
	var params struct {
		SessionID string             `json:"sessionId"`
		ToolCall  toolCallPayload    `json:"toolCall"`
		Options   []PermissionOption `json:"options"`
	}
	if err := json.Unmarshal(env.Params, &params); err != nil {
		c.respondPermission(env.ID, PermissionDecision{Cancelled: true})
		return
	}
	c.turnMu.Lock()
	ap := c.activeTurn
	c.turnMu.Unlock()
	if ap == nil || ap.emit == nil || ap.ctx.Err() != nil {
		c.respondPermission(env.ID, PermissionDecision{Cancelled: true})
		return
	}
	if c.info.SessionID != "" && params.SessionID != "" && params.SessionID != c.info.SessionID {
		c.respondPermission(env.ID, PermissionDecision{Cancelled: true})
		return
	}

	req := &PermissionRequest{
		ToolCallID: params.ToolCall.ToolCallID,
		Title:      strings.TrimSpace(params.ToolCall.Title),
		Name:       strings.TrimSpace(params.ToolCall.Name),
		Kind:       strings.TrimSpace(params.ToolCall.Kind),
		Command:    extractCommand(params.ToolCall.RawInput),
		Locations:  extractLocations(params.ToolCall.Locations),
		Diff:       extractDiff(params.ToolCall.Content),
		Options:    params.Options,
		decision:   make(chan PermissionDecision, 1),
	}
	ap.setPermission(req)
	defer ap.clearPermission(req)

	ap.emit(Event{Permission: req})

	var decision PermissionDecision
	select {
	case decision = <-req.decision:
	case <-ap.ctx.Done():
		decision = PermissionDecision{Cancelled: true}
	case <-c.closed:
		return
	}
	c.respondPermission(env.ID, decision)
}

func (c *Client) respondPermission(id json.RawMessage, d PermissionDecision) {
	outcome := map[string]any{"outcome": "cancelled"}
	if !d.Cancelled && d.OptionID != "" {
		outcome = map[string]any{
			"outcome":  "selected",
			"optionId": d.OptionID,
		}
	}
	_ = c.writeJSON(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result": map[string]any{
			"outcome": outcome,
		},
	})
}

func (ap *activePrompt) setPermission(req *PermissionRequest) {
	ap.permMu.Lock()
	ap.activePerm = req
	ap.permMu.Unlock()
}

func (ap *activePrompt) clearPermission(req *PermissionRequest) {
	ap.permMu.Lock()
	if ap.activePerm == req {
		ap.activePerm = nil
	}
	ap.permMu.Unlock()
}

func (ap *activePrompt) cancelPermission() {
	ap.permMu.Lock()
	req := ap.activePerm
	ap.permMu.Unlock()
	if req != nil {
		req.Respond(PermissionDecision{Cancelled: true})
	}
}

type toolCallPayload struct {
	ToolCallID string          `json:"toolCallId"`
	Title      string          `json:"title"`
	Name       string          `json:"name"`
	Kind       string          `json:"kind"`
	Status     string          `json:"status"`
	Locations  []toolLocation  `json:"locations"`
	Content    []toolContent   `json:"content"`
	RawInput   json.RawMessage `json:"rawInput"`
	RawOutput  json.RawMessage `json:"rawOutput"`
}

type toolLocation struct {
	Path string `json:"path"`
	Line *int   `json:"line"`
}

type toolContent struct {
	Type    string `json:"type"`
	Content *struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Path    string  `json:"path"`
	OldText *string `json:"oldText"`
	NewText string  `json:"newText"`
}

func (ap *activePrompt) mergeToolUpdate(raw json.RawMessage) *ToolEvent {
	var p toolCallPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil
	}
	if p.ToolCallID == "" {
		return nil
	}
	cur, ok := ap.tools[p.ToolCallID]
	if !ok {
		cur = &ToolEvent{ID: p.ToolCallID, Status: "pending"}
		ap.tools[p.ToolCallID] = cur
	}
	if p.Title != "" {
		cur.Title = p.Title
	}
	if p.Name != "" {
		cur.Name = p.Name
	}
	if p.Kind != "" {
		cur.Kind = p.Kind
	}
	if p.Status != "" {
		cur.Status = p.Status
	}
	if len(p.Locations) > 0 {
		cur.Locations = extractLocations(p.Locations)
	}
	if text := extractContentText(p.Content); text != "" {
		cur.Output = text
	}
	if diff := extractDiff(p.Content); diff != "" {
		cur.Diff = diff
	}
	copyEv := *cur
	if len(cur.Locations) > 0 {
		copyEv.Locations = append([]string(nil), cur.Locations...)
	}
	return &copyEv
}

func extractLocations(locs []toolLocation) []string {
	if len(locs) == 0 {
		return nil
	}
	out := make([]string, 0, len(locs))
	for _, loc := range locs {
		if loc.Path == "" {
			continue
		}
		if loc.Line != nil && *loc.Line > 0 {
			out = append(out, fmt.Sprintf("%s:%d", loc.Path, *loc.Line))
		} else {
			out = append(out, loc.Path)
		}
	}
	return out
}

func extractContentText(items []toolContent) string {
	var parts []string
	for _, item := range items {
		if item.Type == "content" && item.Content != nil && item.Content.Type == "text" && item.Content.Text != "" {
			parts = append(parts, item.Content.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func extractDiff(items []toolContent) string {
	var parts []string
	for _, item := range items {
		if item.Type != "diff" {
			continue
		}
		var b strings.Builder
		if item.Path != "" {
			b.WriteString(item.Path)
			b.WriteByte('\n')
		}
		if item.OldText != nil && *item.OldText != "" {
			for line := range strings.SplitSeq(*item.OldText, "\n") {
				b.WriteString("- ")
				b.WriteString(line)
				b.WriteByte('\n')
			}
		}
		if item.NewText != "" {
			for line := range strings.SplitSeq(item.NewText, "\n") {
				b.WriteString("+ ")
				b.WriteString(line)
				b.WriteByte('\n')
			}
		}
		if s := strings.TrimRight(b.String(), "\n"); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n")
}

func extractCommand(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return ""
	}
	for _, key := range []string{"command", "cmd", "commandLine"} {
		if s, ok := obj[key].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func mapRPCError(e *rpcError) error {
	if e == nil {
		return ErrProtocol
	}
	if e.Code == -32000 {
		return ErrAuthRequired
	}
	lower := strings.ToLower(e.Message)
	if strings.Contains(lower, "auth") && (strings.Contains(lower, "required") || strings.Contains(lower, "login") || strings.Contains(lower, "sign in")) {
		return ErrAuthRequired
	}
	if strings.Contains(lower, "quota") || strings.Contains(lower, "rate limit") || strings.Contains(lower, "resource_exhausted") || strings.Contains(lower, "429") {
		return ErrQuotaExceeded
	}
	return ErrProtocol
}

func mapSetModelRPCError(e *rpcError) error {
	if e == nil {
		return ErrProtocol
	}
	if e.Code == -32002 {
		return ErrProtocol
	}
	switch mapped := mapRPCError(e); mapped {
	case ErrAuthRequired, ErrQuotaExceeded:
		return mapped
	default:
		return ErrModelRejected
	}
}
