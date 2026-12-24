# LingoFuse-goAgent — Go Client for Z-AgentHub

> **Z 系开源项目导航**：本项目属于 Z 系开源生态。项目入口 [github.com/PassByYou888/Z-AgentHub](https://github.com/PassByYou888/Z-AgentHub) · 能力与下载总览 [zpascal.net](https://zpascal.net/) · 桌面工作台 [Z-Studio](https://zpascal.net/zstudio.html) · 开源主页 [GitHub @PassByYou888](https://github.com/PassByYou888) · 问题反馈 [Issues](https://github.com/PassByYou888/LingoFuse-goAgent/issues)

English | [简体中文](README_zh.md)

**Official Go client for [Z-AgentHub](https://github.com/PassByYou888/Z-AgentHub).** It connects to the unified LingoFuse JSON protocol and does not contain a self-hosted Python LLM or agent service.

All agent capabilities — local or remote models, multimodal input, structured output, sessions, task orchestration, MCP and authentication — are provided by Z-AgentHub. This module supplies the Go client and an interoperability probe.

---

<!-- z-agenthub-language-fit-start -->

## Go: an on-call control plane, not another chat tab

Platform and SRE teams trust Go because a small binary is easy to ship and easy to reason about. The same property makes it a natural control plane for Agents that must inspect alerts, propose changes and wait for a human before acting.

### On-call moment: script vs. Agent control plane

| On-call moment | Hand-written script | Go client + Hub |
| --- | --- | --- |
| Read a failing pod | Copy command from notes | Tool fetches live status |
| Correlate events | Manual timestamps | Session keeps evidence |
| Restart a service | Direct credentials | Approval then bounded call |

### Alert to approved action

```mermaid
flowchart TD
    Alert["Alert fires"] --> GoTool["Go tool provider / gateway"]
    GoTool -->|"LingoFuse IPC"| Hub["Z-AgentHub triage"]
    Hub --> Read["Read metrics, logs, events"]
    Read --> Plan["Proposed remediation"]
    Plan --> Human{"On-call approves?"}
    Human -- "yes" --> Act["Run bounded Go action"]
    Human -- "no" --> Note["Record decision"]
    Act --> Audit["Audit trail in session"]
```

### Where the on-call loop hurts

- Handling errors, context cancellation and retries correctly is verbose, and a rushed fix can leave a goroutine or request behind.
- Every new tool integration adds another hand-written HTTP or gRPC adapter around an existing client.
- An Agent with broad credentials is unacceptable; an Agent that cannot see real signals is useless.

### What a Go client and tool gateway unlock

- Expose existing Go clients and operational checks as LingoFuse tools; the single binary becomes the controlled edge between Z-AgentHub and your systems.
- Let Z-AgentHub plan an incident investigation, call a tool for logs or status, then pause for approval before any mutating step.
- Keep sessions shared with web consoles and desktop clients, so a page and an on-call terminal see the same evidence and plan.

Z-AgentHub owns the reasoning and the session transcript; Go owns concurrency, bounded actions and integration with your existing clients. This repository provides the client, probe and tool-provider pattern.

---

## Architecture

```mermaid
flowchart LR
    subgraph CLIENT["Go side (this repository)"]
        APP["Go application"]
        SDK["agenthub.Client<br/>client.go"]
        PROBE["Interoperability probe<br/>cmd/z_agenthub_probe"]
    end
    subgraph LF["LingoFuse"]
        EP["ipc:z_agenthub"]
        NAME["ZAgentHub"]
    end
    subgraph HUB["Z-AgentHub server"]
        RT["HubRuntime"]
        CAP["Model gateway / multimodal / sessions / orchestration / MCP"]
    end
    APP --> SDK --> EP --> NAME --> RT
    PROBE --> EP
    RT --> CAP
```

| Layer | Responsibility |
| --- | --- |
| Z-AgentHub | Agent loop, models, sessions, tasks, MCP, auth |
| LingoFuse | IPC transport, JSON Call and error envelope |
| This module | Go client and interoperability probe |

---

## Unified protocol

- Default endpoint: `ipc:z_agenthub`
- Target application: `ZAgentHub`
- Transport: LingoFuse JSON Call
- Success envelope: `{"ok":true,"status":200,"data":{...}}`
- Error envelope: `{"ok":false,"status":<code>,"error":"...","data":{...}}`
- Authentication: add a `token` field when the server enables auth
- Capabilities: 22 JSON APIs for discovery, sessions, tasks and orchestration

`service_info` returns service information directly; every other business API uses the envelope. The client calls `service_info`, `health` and `manifest` first, then creates a session or submits tasks.

### Client API

```go
package main

import (
    "fmt"
    "time"

    agenthub "github.com/PassByYou888/LingoFuse-goAgent"
)

func main() {
    client := agenthub.New(agenthub.Options{
        Endpoint: "ipc:z_agenthub",
        AppName:  "ZAgentHub",
        Timeout:  10 * time.Second,
        Token:    "",
    })
    defer client.Close()

    if err := client.Connect(); err != nil {
        panic(err)
    }
    info, err := client.ServiceInfo()
    if err != nil {
        panic(err)
    }
    session, err := client.CreateSession("go-demo", "default")
    if err != nil {
        panic(err)
    }
    reply, err := client.Chat("Summarize the current task", agenthub.ChatOptions{
        SessionID: session.ID,
    })
    if err != nil {
        panic(err)
    }
    fmt.Println(info["version"], reply.Answer)
    _ = client.DeleteSession(session.ID)
}
```

Methods:

- `Connect()` / `Close()`: manage the LingoFuse IPC connection
- `CallRaw(api, payload)`: generic raw call returning the full JSON object
- `ServiceInfo()` / `Health()` / `Manifest()` / `Tools()`: discovery
- `CreateSession(title, agent)`: create a session
- `ListSessions(limit)` / `GetSession(id)` / `DeleteSession(id)`: sessions
- `Chat(message, options)`: send a message, return task id, task and answer

Any of the 22 APIs can be called through `CallRaw`.

---

## Quick start

### 1. Start the Z-AgentHub LingoFuse server

Follow the [Z-AgentHub client integration guide](https://github.com/PassByYou888/Z-AgentHub/blob/main/docs/CLIENT_INTEGRATION.md) and start the server on `ipc:z_agenthub`.

### 2. Requirements

- Go 1.21 or later
- `github.com/PassByYou888/LingoFuse/go` module (resolved by `go mod`)
- `LingoFuse64.dll` / `liblingofuse.so` / `liblingofuse.dylib` on the loader search path

### 3. Build and test

```powershell
go mod download
go build ./...
go test ./...
```

### 4. Run the interoperability probe

```powershell
go run ./cmd/z_agenthub_probe
```

Or pass arguments:

```powershell
go run ./cmd/z_agenthub_probe --endpoint ipc:z_agenthub --app ZAgentHub --timeout 10000 --chat "Hello"
```

Use `--session <id>` to join an existing session, `--keep-session` to keep a created session, and `--delete-session` to delete the target session before exit. Environment variables: `Z_AGENTHUB_ENDPOINT`, `Z_AGENTHUB_APP`, `Z_AGENTHUB_TOKEN`, `Z_AGENTHUB_SESSION`.

Successful output puts one JSON object on the final stdout line (the LingoFuse native library may print a `Quiet = True` status line before it). The object contains `service`, `version`, `apis_count`, `health_ok`, `tools_count`, `session_ok`, `list_contains_session`, `roundtrip` and `session_deleted`.

---

## Repository layout

| Path | Description |
| --- | --- |
| `client.go` | Z-AgentHub Go client and LingoFuse transport |
| `client_test.go` | Protocol and client unit tests |
| `cmd/z_agenthub_probe/main.go` | Unified-protocol probe |
| `go.mod` / `go.sum` | Module dependencies |

---

## Cross-language interoperability

The Pascal, C++, C#, TypeScript and Go clients share the same endpoint, application name and JSON contract:

- [LingoFuse-pasAgent](https://github.com/PassByYou888/LingoFuse-pasAgent) (Pascal v1)
- [LingoFuse-pasAgent-v3](https://github.com/PassByYou888/LingoFuse-pasAgent-v3) (Pascal v3)
- [LingoFuse-cppAgent](https://github.com/PassByYou888/LingoFuse-cppAgent) (C++)
- [LingoFuse-csharpAgent](https://github.com/PassByYou888/LingoFuse-csharpAgent) (C#)
- [LingoFuse-tsAgent](https://github.com/PassByYou888/LingoFuse-tsAgent) (TypeScript)
- [LingoFuse-goAgent](https://github.com/PassByYou888/LingoFuse-goAgent) (Go, this repository)

Sessions and tasks created by one language client are stored in the same Z-AgentHub instance and can be inspected or continued by any other client.

---

## Boundaries

- This module does not contain model inference, the agent loop, provider gateway, session storage, task orchestration or an MCP server. Those belong to Z-AgentHub.
- Server capabilities are defined by the live `manifest` response.
- `github.com/PassByYou888/LingoFuse/go` is the low-level LingoFuse binding; this module adds the Z-AgentHub protocol client on top of it.

## License

MIT. See [LICENSE](LICENSE).

## 授权与法律风险自评清单

> 本清单为工程自评，不构成法律意见，也不构成权利无瑕疵担保；使用或分发前请阅读根 `LICENSE`、`THIRD_PARTY_NOTICES.md` 与 `LICENSES/`。

- **根许可**：MIT（见根目录 `LICENSE`）；第三方组件（如有）保留其原许可。
- **源码再分发**：保留根 `LICENSE`、版权声明、源文件头归属与第三方许可提示；修改第三方文件须保留原声明并注明修改。
- **二进制与模型分发**：随包附带本仓库的许可与第三方声明；若 Release 附件包含第三方库/模型，按上游要求附带其许可全文与归属。
- **商业/闭源分发**：可保留版权与许可声明后使用原创部分；如包含 GPL/LGPL/专有第三方文件，须先逐项核对其义务并替换或取得授权。
- **专利与标准**：如涉及编解码、算法、模型或行业标准，仓库许可不授予专利许可，商业分发前自行做 FTO/专利评估。
- **无担保**：软件按“现状”提供，不附带适销性、特定用途适用性或不侵权担保，使用风险自担。
- **结论**：如不能接受上述任一残余风险，请先替换相关组件、取得授权或停止使用/分发。
