package agenthub

import (
	"errors"
	"testing"
	"time"
)

type fakeTransport struct {
	handler func(api string, payload map[string]any) (map[string]any, error)
	calls   []string
	closed  bool
}

func (f *fakeTransport) Call(apiName string, payload any, timeoutMs uint64) (map[string]any, error) {
	f.calls = append(f.calls, apiName)
	request, _ := payload.(map[string]any)
	if f.handler == nil {
		return map[string]any{}, nil
	}
	return f.handler(apiName, request)
}

func (f *fakeTransport) Close() error {
	f.closed = true
	return nil
}

func newFakeClient(handler func(api string, payload map[string]any) (map[string]any, error)) (*Client, *fakeTransport) {
	opts := DefaultOptions()
	opts.Token = "secret-token"
	client := New(opts)
	fake := &fakeTransport{handler: handler}
	client.transport = fake
	return client, fake
}

func TestDefaultOptions(t *testing.T) {
	opts := DefaultOptions()
	if opts.Endpoint != "ipc:z_agenthub" {
		t.Fatalf("endpoint = %q", opts.Endpoint)
	}
	if opts.AppName != "ZAgentHub" {
		t.Fatalf("app = %q", opts.AppName)
	}
	if opts.Timeout != 10*time.Second {
		t.Fatalf("timeout = %v", opts.Timeout)
	}
	if opts.Token != "" {
		t.Fatalf("token = %q", opts.Token)
	}
}

func TestCustomOptionsNormalized(t *testing.T) {
	client := New(Options{
		Endpoint: " ipc:custom_hub ",
		AppName:  " CustomHub ",
		Timeout:  1234 * time.Millisecond,
		Token:    " token-value ",
	})
	opts := client.Options()
	if opts.Endpoint != "ipc:custom_hub" || opts.AppName != "CustomHub" {
		t.Fatalf("unexpected endpoint/app: %+v", opts)
	}
	if opts.Timeout != 1234*time.Millisecond || opts.Token != "token-value" {
		t.Fatalf("unexpected timeout/token: %+v", opts)
	}
}

func TestServiceInfoDirect(t *testing.T) {
	client, _ := newFakeClient(func(api string, payload map[string]any) (map[string]any, error) {
		if api != "service_info" {
			t.Fatalf("unexpected API %q", api)
		}
		return map[string]any{"name": "Z-AgentHub", "version": "1.0.0"}, nil
	})
	info, err := client.ServiceInfo()
	if err != nil {
		t.Fatalf("ServiceInfo error: %v", err)
	}
	if info["name"] != "Z-AgentHub" || info["version"] != "1.0.0" {
		t.Fatalf("unexpected info: %#v", info)
	}
}

func TestEnvelopeAndTokenInjection(t *testing.T) {
	var seen map[string]any
	client, _ := newFakeClient(func(api string, payload map[string]any) (map[string]any, error) {
		seen = payload
		return map[string]any{"ok": true, "status": 200, "data": map[string]any{"ok": true}}, nil
	})
	health, err := client.Health()
	if err != nil {
		t.Fatalf("Health error: %v", err)
	}
	if health["ok"] != true {
		t.Fatalf("health = %#v", health)
	}
	if seen["token"] != "secret-token" {
		t.Fatalf("token not injected: %#v", seen)
	}
}

func TestCallerTokenWins(t *testing.T) {
	var seen map[string]any
	client, _ := newFakeClient(func(api string, payload map[string]any) (map[string]any, error) {
		seen = payload
		return map[string]any{"ok": true, "status": 200, "data": map[string]any{}}, nil
	})
	if _, err := client.CallRaw("metrics", map[string]any{"token": "caller-token"}); err != nil {
		t.Fatalf("CallRaw error: %v", err)
	}
	if seen["token"] != "caller-token" {
		t.Fatalf("caller token should win: %#v", seen)
	}
}

func TestAPIErrorExposesStatus(t *testing.T) {
	client, _ := newFakeClient(func(api string, payload map[string]any) (map[string]any, error) {
		return map[string]any{"ok": false, "status": float64(400), "error": "bad request", "data": map[string]any{}}, nil
	})
	_, err := client.GetSession("missing")
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error type = %T", err)
	}
	if apiErr.Status != 400 || apiErr.Code != "API_ERROR" || apiErr.Message != "bad request" {
		t.Fatalf("unexpected error: %+v", apiErr)
	}
}

func TestSessionLifecycle(t *testing.T) {
	client, _ := newFakeClient(func(api string, payload map[string]any) (map[string]any, error) {
		switch api {
		case "create_session":
			return map[string]any{
				"ok": true, "status": 200,
				"data": map[string]any{"session": map[string]any{
					"id": "sess_123", "title": payload["title"], "agent": payload["agent"],
				}},
			}, nil
		case "get_session":
			return map[string]any{
				"ok": true, "status": 200,
				"data": map[string]any{"session": map[string]any{"id": payload["session_id"], "title": "go-demo"}},
			}, nil
		case "list_sessions":
			return map[string]any{
				"ok": true, "status": 200,
				"data": map[string]any{
					"count":    1,
					"sessions": []any{map[string]any{"id": "sess_123", "title": "go-demo"}},
				},
			}, nil
		case "delete_session":
			return map[string]any{"ok": true, "status": 200, "data": map[string]any{"deleted": true}}, nil
		default:
			return nil, errors.New("unexpected API " + api)
		}
	})

	created, err := client.CreateSession("go-demo", "")
	if err != nil {
		t.Fatalf("CreateSession error: %v", err)
	}
	if created.ID != "sess_123" || created.Agent != "default" {
		t.Fatalf("created = %+v", created)
	}
	loaded, err := client.GetSession(created.ID)
	if err != nil || loaded.ID != "sess_123" {
		t.Fatalf("GetSession = %+v, err=%v", loaded, err)
	}
	list, err := client.ListSessions(50)
	if err != nil || list.Count != 1 || len(list.Sessions) != 1 {
		t.Fatalf("ListSessions = %+v, err=%v", list, err)
	}
	if err := client.DeleteSession(created.ID); err != nil {
		t.Fatalf("DeleteSession error: %v", err)
	}
}

func TestChatExtractsNestedAnswer(t *testing.T) {
	var seen map[string]any
	client, _ := newFakeClient(func(api string, payload map[string]any) (map[string]any, error) {
		seen = payload
		return map[string]any{
			"ok": true, "status": 200,
			"data": map[string]any{
				"session_id": "sess_123",
				"task_id":    "task_456",
				"task": map[string]any{
					"id": "task_456", "status": "succeeded",
					"result": map[string]any{"answer": "hello from hub"},
				},
			},
		}, nil
	})
	result, err := client.Chat("hi", ChatOptions{SessionID: "sess_123"})
	if err != nil {
		t.Fatalf("Chat error: %v", err)
	}
	if result.TaskID != "task_456" || result.Answer != "hello from hub" || result.SessionID != "sess_123" {
		t.Fatalf("result = %+v", result)
	}
	if seen["wait"] != true || seen["session_id"] != "sess_123" {
		t.Fatalf("payload = %#v", seen)
	}
}

func TestCallRawReturnsFullEnvelope(t *testing.T) {
	client, _ := newFakeClient(func(api string, payload map[string]any) (map[string]any, error) {
		return map[string]any{"ok": true, "status": 200, "data": map[string]any{"pong": true}}, nil
	})
	raw, err := client.CallRaw("health", nil)
	if err != nil {
		t.Fatalf("CallRaw error: %v", err)
	}
	if raw["ok"] != true || asInt(raw["status"]) != 200 {
		t.Fatalf("raw = %#v", raw)
	}
}
