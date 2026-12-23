// Package agenthub implements the official Go client for the unified
// Z-AgentHub LingoFuse JSON protocol.
package agenthub

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PassByYou888/LingoFuse/go/lingofuse"
)

const (
	// DefaultEndpoint is the default LingoFuse IPC endpoint of Z-AgentHub.
	DefaultEndpoint = "ipc:z_agenthub"
	// DefaultAppName is the LingoFuse application name exposed by Z-AgentHub.
	DefaultAppName = "ZAgentHub"
	// DefaultTimeout is the default per-call timeout.
	DefaultTimeout = 10 * time.Second
)

// Options configures a Z-AgentHub client.
type Options struct {
	Endpoint string
	AppName  string
	Timeout  time.Duration
	Token    string
}

// DefaultOptions returns the standard Z-AgentHub client options.
func DefaultOptions() Options {
	return Options{
		Endpoint: DefaultEndpoint,
		AppName:  DefaultAppName,
		Timeout:  DefaultTimeout,
		Token:    "",
	}
}

func normalizeOptions(opts Options) Options {
	opts.Endpoint = strings.TrimSpace(opts.Endpoint)
	if opts.Endpoint == "" {
		opts.Endpoint = DefaultEndpoint
	}
	opts.AppName = strings.TrimSpace(opts.AppName)
	if opts.AppName == "" {
		opts.AppName = DefaultAppName
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	opts.Token = strings.TrimSpace(opts.Token)
	return opts
}

// APIError is returned for protocol, transport and service errors.
type APIError struct {
	API     string
	Code    string
	Status  int
	Message string
	Payload map[string]any
}

func (e *APIError) Error() string {
	if e == nil {
		return "agenthub: nil error"
	}
	if e.Status != 0 {
		return fmt.Sprintf("agenthub: %s (API %s, status %d)", e.Message, e.API, e.Status)
	}
	if e.API != "" {
		return fmt.Sprintf("agenthub: %s (API %s)", e.Message, e.API)
	}
	return fmt.Sprintf("agenthub: %s", e.Message)
}

// Session is a Z-AgentHub conversation session.
type Session struct {
	ID        string           `json:"id"`
	Title     string           `json:"title,omitempty"`
	Agent     string           `json:"agent,omitempty"`
	CreatedAt string           `json:"created_at,omitempty"`
	UpdatedAt string           `json:"updated_at,omitempty"`
	Messages  []map[string]any `json:"messages,omitempty"`
}

// SessionList is the response of list_sessions.
type SessionList struct {
	Sessions []Session `json:"sessions"`
	Count    int       `json:"count"`
}

// Task is a Z-AgentHub task record.
type Task struct {
	ID     string         `json:"id"`
	Status string         `json:"status,omitempty"`
	Result map[string]any `json:"result,omitempty"`
	Error  string         `json:"error,omitempty"`
	Answer string         `json:"answer,omitempty"`
}

// ChatOptions controls a chat request.
type ChatOptions struct {
	SessionID string
	Agent     string
	// Wait defaults to true when nil, matching the Z-AgentHub protocol.
	Wait *bool
}

// ChatResult is the normalized result of a chat call.
type ChatResult struct {
	SessionID string
	TaskID    string
	Task      Task
	Answer    string
}

// Transport abstracts the LingoFuse IPC call path for testing.
type Transport interface {
	Call(apiName string, payload any, timeoutMs uint64) (map[string]any, error)
	Close() error
}

// Client is a Z-AgentHub protocol client over LingoFuse JSON Call.
type Client struct {
	opts Options

	mu        sync.Mutex
	transport Transport
}

// New creates a client. The LingoFuse connection is opened lazily by Connect
// or by the first API call.
func New(opts Options) *Client {
	return &Client{opts: normalizeOptions(opts)}
}

// NewDefault creates a client with DefaultOptions.
func NewDefault() *Client {
	return New(DefaultOptions())
}

// Options returns the normalized client options.
func (c *Client) Options() Options {
	return c.opts
}

// Connect opens the process-wide LingoFuse connection if not already open.
func (c *Client) Connect() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.transport != nil {
		return nil
	}
	tr, err := newLingoFuseTransport(c.opts)
	if err != nil {
		return err
	}
	c.transport = tr
	return nil
}

func (c *Client) ensureTransport() (Transport, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.transport != nil {
		return c.transport, nil
	}
	tr, err := newLingoFuseTransport(c.opts)
	if err != nil {
		return nil, err
	}
	c.transport = tr
	return tr, nil
}

// Close releases the LingoFuse connection.
func (c *Client) Close() error {
	c.mu.Lock()
	tr := c.transport
	c.transport = nil
	c.mu.Unlock()
	if tr == nil {
		return nil
	}
	return tr.Close()
}

// CallRaw invokes any of the 22 Z-AgentHub APIs and returns the decoded JSON
// response. Business APIs return an envelope map; service_info returns the
// service object directly.
func (c *Client) CallRaw(apiName string, payload map[string]any) (map[string]any, error) {
	apiName = strings.TrimSpace(apiName)
	if apiName == "" {
		return nil, &APIError{Code: "INVALID_ARGUMENT", Message: "api name must not be empty"}
	}
	tr, err := c.ensureTransport()
	if err != nil {
		return nil, err
	}

	request := make(map[string]any, len(payload)+1)
	for key, value := range payload {
		request[key] = value
	}
	if c.opts.Token != "" {
		if _, exists := request["token"]; !exists {
			request["token"] = c.opts.Token
		}
	}

	timeoutMs := uint64(c.opts.Timeout / time.Millisecond)
	if timeoutMs == 0 {
		timeoutMs = uint64(DefaultTimeout / time.Millisecond)
	}
	return tr.Call(apiName, request, timeoutMs)
}

func (c *Client) requestData(apiName string, payload map[string]any) (map[string]any, error) {
	raw, err := c.CallRaw(apiName, payload)
	if err != nil {
		return nil, err
	}
	ok, hasOK := raw["ok"].(bool)
	if !hasOK {
		return nil, &APIError{
			API:     apiName,
			Code:    "INVALID_RESPONSE",
			Message: "response is missing the ok field",
			Payload: raw,
		}
	}
	if !ok {
		status := asInt(raw["status"])
		message := asString(raw["error"])
		if message == "" {
			message = fmt.Sprintf("API %s failed", apiName)
		}
		return nil, &APIError{
			API:     apiName,
			Code:    "API_ERROR",
			Status:  status,
			Message: message,
			Payload: raw,
		}
	}
	data, exists := raw["data"]
	if !exists || data == nil {
		return map[string]any{}, nil
	}
	if obj, ok := data.(map[string]any); ok {
		return obj, nil
	}
	return nil, &APIError{
		API:     apiName,
		Code:    "INVALID_RESPONSE",
		Message: "data field is not a JSON object",
		Payload: raw,
	}
}

// ServiceInfo calls service_info, which returns service information directly.
func (c *Client) ServiceInfo() (map[string]any, error) {
	raw, err := c.CallRaw("service_info", nil)
	if err != nil {
		return nil, err
	}
	if ok, hasOK := raw["ok"].(bool); hasOK && !ok {
		return nil, &APIError{
			API:     "service_info",
			Code:    "API_ERROR",
			Status:  asInt(raw["status"]),
			Message: defaultMessage(asString(raw["error"]), "service_info failed"),
			Payload: raw,
		}
	}
	return raw, nil
}

// Health calls health.
func (c *Client) Health() (map[string]any, error) {
	return c.requestData("health", nil)
}

// Manifest calls manifest.
func (c *Client) Manifest() (map[string]any, error) {
	return c.requestData("manifest", nil)
}

// Tools calls tools.
func (c *Client) Tools() (map[string]any, error) {
	return c.requestData("tools", nil)
}

// CreateSession creates a session. An empty agent defaults to "default".
func (c *Client) CreateSession(title, agent string) (Session, error) {
	agent = strings.TrimSpace(agent)
	if agent == "" {
		agent = "default"
	}
	data, err := c.requestData("create_session", map[string]any{
		"title": title,
		"agent": agent,
	})
	if err != nil {
		return Session{}, err
	}
	raw, _ := data["session"].(map[string]any)
	if raw == nil {
		return Session{}, &APIError{API: "create_session", Code: "INVALID_RESPONSE", Message: "response contains no session"}
	}
	session, err := decodeMap[Session](raw)
	if err != nil {
		return Session{}, err
	}
	if strings.TrimSpace(session.ID) == "" {
		return Session{}, &APIError{API: "create_session", Code: "INVALID_RESPONSE", Message: "session id is empty"}
	}
	return session, nil
}

// ListSessions lists sessions. A limit <= 0 omits the limit field.
func (c *Client) ListSessions(limit int) (SessionList, error) {
	payload := map[string]any{}
	if limit > 0 {
		payload["limit"] = limit
	}
	data, err := c.requestData("list_sessions", payload)
	if err != nil {
		return SessionList{}, err
	}
	list, err := decodeMap[SessionList](data)
	if err != nil {
		return SessionList{}, err
	}
	if list.Sessions == nil {
		list.Sessions = []Session{}
	}
	if list.Count == 0 {
		list.Count = len(list.Sessions)
	}
	return list, nil
}

// GetSession reads one session by id.
func (c *Client) GetSession(sessionID string) (Session, error) {
	data, err := c.requestData("get_session", map[string]any{"session_id": sessionID})
	if err != nil {
		return Session{}, err
	}
	raw, _ := data["session"].(map[string]any)
	if raw == nil {
		return Session{}, &APIError{API: "get_session", Code: "INVALID_RESPONSE", Message: "response contains no session"}
	}
	session, err := decodeMap[Session](raw)
	if err != nil {
		return Session{}, err
	}
	if strings.TrimSpace(session.ID) == "" {
		return Session{}, &APIError{API: "get_session", Code: "INVALID_RESPONSE", Message: "session id is empty"}
	}
	return session, nil
}

// DeleteSession deletes a session by id.
func (c *Client) DeleteSession(sessionID string) error {
	_, err := c.requestData("delete_session", map[string]any{"session_id": sessionID})
	return err
}

// Chat sends a chat message and returns the normalized task result.
func (c *Client) Chat(message string, opts ChatOptions) (ChatResult, error) {
	wait := true
	if opts.Wait != nil {
		wait = *opts.Wait
	}
	payload := map[string]any{
		"message": message,
		"wait":    wait,
	}
	if strings.TrimSpace(opts.SessionID) != "" {
		payload["session_id"] = opts.SessionID
	}
	if strings.TrimSpace(opts.Agent) != "" {
		payload["agent"] = opts.Agent
	}

	data, err := c.requestData("chat", payload)
	if err != nil {
		return ChatResult{}, err
	}

	var task Task
	if rawTask, ok := data["task"].(map[string]any); ok {
		task, err = decodeMap[Task](rawTask)
		if err != nil {
			return ChatResult{}, err
		}
	}
	taskID := asString(data["task_id"])
	if taskID == "" {
		taskID = task.ID
	}
	if taskID == "" {
		return ChatResult{}, &APIError{API: "chat", Code: "INVALID_RESPONSE", Message: "chat returned no task id"}
	}
	if task.ID == "" {
		task.ID = taskID
	}

	return ChatResult{
		SessionID: asString(data["session_id"]),
		TaskID:    taskID,
		Task:      task,
		Answer:    ExtractAnswer(task),
	}, nil
}

// ExtractAnswer returns the answer from result.answer or the top-level task answer.
func ExtractAnswer(task Task) string {
	if task.Result != nil {
		if answer, ok := task.Result["answer"].(string); ok {
			return answer
		}
	}
	if task.Answer != "" {
		return task.Answer
	}
	return ""
}

func decodeMap[T any](value any) (T, error) {
	var out T
	buf, err := json.Marshal(value)
	if err != nil {
		return out, &APIError{Code: "INVALID_RESPONSE", Message: err.Error()}
	}
	if err := json.Unmarshal(buf, &out); err != nil {
		return out, &APIError{Code: "INVALID_RESPONSE", Message: err.Error()}
	}
	return out, nil
}

func asString(value any) string {
	if s, ok := value.(string); ok {
		return s
	}
	return ""
}

func asInt(value any) int {
	switch n := value.(type) {
	case float64:
		return int(n)
	case float32:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	case json.Number:
		i, err := n.Int64()
		if err == nil {
			return int(i)
		}
	}
	return 0
}

func defaultMessage(message, fallback string) string {
	if message != "" {
		return message
	}
	return fallback
}

// lfTransport is the production LingoFuse IPC transport.
type lfTransport struct {
	target  *lingofuse.AppTarget
	timeout time.Duration
}

func newLingoFuseTransport(opts Options) (*lfTransport, error) {
	if err := lingofuse.SetOption("Quiet", "True"); err != nil {
		return nil, err
	}
	if err := lingofuse.SetOption("ConsoleOutput", "False"); err != nil {
		return nil, err
	}
	if err := lingofuse.SetOption("Wait_Connection_ReadyOk", "True"); err != nil {
		return nil, err
	}
	if err := lingofuse.SetOption("Overlap_Connection", "True"); err != nil {
		return nil, err
	}
	timeoutMs := opts.Timeout / time.Millisecond
	if timeoutMs > 0 {
		if err := lingofuse.SetOption("Wait_Connection_Timeout", strconv.FormatInt(int64(timeoutMs), 10)); err != nil {
			return nil, err
		}
	}
	client, err := lingofuse.Connect(opts.AppName, opts.Endpoint, lingofuse.WithTimeout(opts.Timeout))
	if err != nil {
		return nil, err
	}
	return &lfTransport{
		target:  client.App(opts.AppName),
		timeout: opts.Timeout,
	}, nil
}

func (t *lfTransport) Call(apiName string, payload any, timeoutMs uint64) (map[string]any, error) {
	handle, err := t.target.Call(apiName, payload, timeoutMs)
	if err != nil {
		return nil, &APIError{API: apiName, Code: "CALL_FAILED", Message: err.Error()}
	}
	if handle == nil {
		return nil, &APIError{API: apiName, Code: "CALL_TIMEOUT", Message: "API call returned no handle"}
	}
	defer handle.Close()

	size, err := handle.Size()
	if err != nil {
		return nil, &APIError{API: apiName, Code: "CALL_FAILED", Message: err.Error()}
	}
	if size == 0 {
		return nil, &APIError{API: apiName, Code: "CALL_TIMEOUT", Message: "API timed out or target unreachable"}
	}

	var raw map[string]any
	if err := lingofuse.ReadJSON(handle, &raw); err != nil {
		return nil, &APIError{API: apiName, Code: "INVALID_RESPONSE", Message: err.Error()}
	}
	if raw == nil {
		return nil, &APIError{API: apiName, Code: "INVALID_RESPONSE", Message: "API returned an empty JSON value"}
	}
	return raw, nil
}

func (t *lfTransport) Close() error {
	var first error
	if err := lingofuse.ClearNetworkEvent(); err != nil && first == nil {
		first = err
	}
	if err := lingofuse.ExitMainThread(); err != nil && first == nil {
		first = err
	}
	if err := lingofuse.Shutdown(); err != nil && first == nil {
		first = err
	}
	return first
}
