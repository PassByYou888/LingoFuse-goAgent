# LingoFuse-goAgent — Go Client for Z-AgentHub

> **Z-series open-source navigation**: this project is part of the Z-series open-source ecosystem. Project entry [github.com/PassByYou888/Z-AgentHub](https://github.com/PassByYou888/Z-AgentHub) · Capability and download overview [zpascal.net](https://zpascal.net/) · Desktop workbench [Z-Studio](https://zpascal.net/zstudio.html) · GitHub [@PassByYou888](https://github.com/PassByYou888) · Feedback [Issues](https://github.com/PassByYou888/LingoFuse-goAgent/issues)

> Chinese version: [readme_zh.md](readme_zh.md) | English version: [readme.md](readme.md)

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

## Licensing and legal risk self-assessment checklist

> This checklist is an engineering self-assessment. It is not legal advice and does not warrant clean title; read the root `LICENSE`, `THIRD_PARTY_NOTICES.md` and `LICENSES/` before use or distribution.

- **Root license**: MIT (see the root `LICENSE`); third-party components (if any) retain their own licenses.
- **Source redistribution**: keep the root `LICENSE`, copyright notices, source-file headers and third-party license notices; when modifying third-party files, keep the original notices and state the changes.
- **Binary and model distribution**: ship this repository's license and third-party notices with the package; if Release assets contain third-party libraries or models, attach their full license texts and attribution as required upstream.
- **Commercial / closed-source distribution**: you may use the original parts after retaining the copyright and license notices; if GPL/LGPL/proprietary third-party files are included, check their obligations item by item and replace them or obtain a license first.
- **Patents and standards**: where codecs, algorithms, models or industry standards are involved, the repository license grants no patent license; perform your own FTO / patent assessment before commercial distribution.
- **No warranty**: the software is provided "as is", without warranties of merchantability, fitness for a particular purpose or non-infringement; use at your own risk.
- **Conclusion**: if you cannot accept any residual risk above, replace the relevant components, obtain a license, or stop using or distributing the project.
