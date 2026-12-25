# LingoFuse-goAgent — Z-AgentHub 的 Go 客户端

> **Z 系开源项目导航**：本项目属于 Z 系开源生态。项目入口 [github.com/PassByYou888/Z-AgentHub](https://github.com/PassByYou888/Z-AgentHub) · 能力与下载总览 [zpascal.net](https://zpascal.net/) · 桌面工作台 [Z-Studio](https://zpascal.net/zstudio.html) · 开源主页 [GitHub @PassByYou888](https://github.com/PassByYou888) · 问题反馈 [Issues](https://github.com/PassByYou888/LingoFuse-goAgent/issues)

> 中文版：[readme_zh.md](readme_zh.md) | English version: [readme.md](readme.md)

**LingoFuse-goAgent 是 [Z-AgentHub](https://github.com/PassByYou888/Z-AgentHub) 的官方 Go 客户端。** 它通过统一的 LingoFuse JSON 协议连接服务端，不包含自建 Python LLM/Agent 服务。

所有智能体能力——本地/远程模型、多模态输入、结构化输出、会话、任务编排、MCP 与鉴权——统一由 Z-AgentHub 提供；本模块只提供 Go 客户端与互通探针。

---

<!-- z-agenthub-language-fit-start -->

## Go：做值班控制面，不做另一个聊天标签页

平台和 SRE 团队信任 Go，是因为小二进制好发布、行为也好推理。这个特性同样适合做 Agent 的控制面：读取告警、提出变更，并在真正动手前停下来等人确认。

### 值班场景：脚本与 Agent 控制面

| 值班场景 | 手写脚本 | Go 客户端加 Hub |
| --- | --- | --- |
| 查看故障 Pod | 从笔记里拷命令 | 工具读取实时状态 |
| 关联事件 | 人工对时间戳 | 会话保留证据 |
| 重启服务 | 直接拿凭据执行 | 审批后执行受限调用 |

### 从告警到获准执行

```mermaid
flowchart TD
    Alert["告警触发"] --> GoTool["Go 工具提供者 / 网关"]
    GoTool -->|"LingoFuse IPC"| Hub["Z-AgentHub 分诊"]
    Hub --> Read["读取指标、日志、事件"]
    Read --> Plan["提出修复方案"]
    Plan --> Human{"值班人批准？"}
    Human -- "是" --> Act["执行受控 Go 动作"]
    Human -- "否" --> Note["记录决定"]
    Act --> Audit["写入会话审计轨迹"]
```

### 值班闭环真正累的点

- 错误处理、上下文取消和重试写对了很啰嗦，匆忙中的修复容易留下没关的 goroutine 或请求。
- 每接一个新工具，就要在现有客户端外再手写一层 HTTP 或 gRPC 适配。
- 给 Agent 很宽的凭据不可接受；看不见真实信号、只会聊天的 Agent 又没用。

### Go 客户端与工具网关能打开什么

- 把现有 Go 客户端和运维检查暴露成 LingoFuse 工具；单个二进制成为 Z-AgentHub 与内部系统之间的受控边界。
- 由 Z-AgentHub 规划故障排查、调用日志或状态工具，任何写操作前先暂停等人工批准。
- 会话可与 Web 控制台和桌面客户端共享，网页、值班终端看到同一份证据和计划。

推理和会话记录归 Z-AgentHub；并发、受限动作和现有客户端集成归 Go。本仓库提供客户端、探针和工具提供者范式。

---

## 架构

```mermaid
flowchart LR
    subgraph CLIENT["Go 侧（本仓库）"]
        APP["Go 应用"]
        SDK["agenthub.Client<br/>client.go"]
        PROBE["互通探针<br/>cmd/z_agenthub_probe"]
    end
    subgraph LF["LingoFuse"]
        EP["ipc:z_agenthub"]
        NAME["ZAgentHub"]
    end
    subgraph HUB["Z-AgentHub 服务端"]
        RT["HubRuntime"]
        CAP["模型网关 / 多模态 / 会话 / 编排 / MCP"]
    end
    APP --> SDK --> EP --> NAME --> RT
    PROBE --> EP
    RT --> CAP
```

| 层 | 职责 |
| --- | --- |
| Z-AgentHub | 智能体主循环、模型 Provider、会话、任务编排、MCP、鉴权与审计 |
| LingoFuse | 跨语言 IPC 传输、JSON Call 与统一错误信封 |
| 本模块 | Go 客户端与互通探针 |

---

## 统一协议

- 默认端点：`ipc:z_agenthub`
- 目标应用：`ZAgentHub`
- 传输：LingoFuse JSON Call
- 成功信封：`{"ok":true,"status":200,"data":{...}}`
- 失败信封：`{"ok":false,"status":<code>,"error":"...","data":{...}}`
- 鉴权：服务端启用鉴权时，请求 JSON 增加 `token` 字段
- 默认能力：22 个 JSON API，覆盖发现、会话、任务与编排

`service_info` 直接返回服务信息；其余业务接口返回统一信封。客户端先调用 `service_info`、`health`、`manifest`，再创建会话或提交任务。

### 客户端 API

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
    reply, err := client.Chat("总结当前任务", agenthub.ChatOptions{
        SessionID: session.ID,
    })
    if err != nil {
        panic(err)
    }
    fmt.Println(info["version"], reply.Answer)
    _ = client.DeleteSession(session.ID)
}
```

- `Connect()` / `Close()`：初始化与清理 LingoFuse IPC 连接
- `CallRaw(api, payload)`：通用原始调用，返回完整 JSON 对象
- `ServiceInfo()` / `Health()` / `Manifest()` / `Tools()`：能力发现
- `CreateSession(title, agent)`：创建会话
- `ListSessions(limit)` / `GetSession(id)` / `DeleteSession(id)`：会话管理
- `Chat(message, options)`：发送消息，返回 `taskId`、`task` 与 `answer`

全部 22 个 API 都可以通过 `CallRaw` 调用。

---

## 快速开始

### 1. 启动 Z-AgentHub LingoFuse 服务端

按 [Z-AgentHub 客户端接入文档](https://github.com/PassByYou888/Z-AgentHub/blob/main/docs/CLIENT_INTEGRATION.md) 启动服务端，默认监听 `ipc:z_agenthub`。

### 2. 环境要求

- Go 1.21 或更高版本
- `github.com/PassByYou888/LingoFuse/go` 模块（由 `go mod` 自动解析）
- `LingoFuse64.dll` / `liblingofuse.so` / `liblingofuse.dylib` 位于加载器搜索路径

### 3. 构建与测试

```powershell
go mod download
go build ./...
go test ./...
```

### 4. 运行互通探针

```powershell
go run ./cmd/z_agenthub_probe
```

也可以传参：

```powershell
go run ./cmd/z_agenthub_probe --endpoint ipc:z_agenthub --app ZAgentHub --timeout 10000 --chat "Hello"
```

使用 `--session <id>` 可加入已有会话，`--keep-session` 保留新建会话，`--delete-session` 在退出前删除目标会话。环境变量：`Z_AGENTHUB_ENDPOINT`、`Z_AGENTHUB_APP`、`Z_AGENTHUB_TOKEN`、`Z_AGENTHUB_SESSION`。

成功时最后一行标准输出为 JSON 对象（LingoFuse 原生库可能先打印一行 `Quiet = True` 状态信息），包含 `service`、`version`、`apis_count`、`health_ok`、`tools_count`、`session_ok`、`list_contains_session`、`roundtrip`、`session_deleted` 等字段。

---

## 仓库结构

| 路径 | 说明 |
| --- | --- |
| `client.go` | Z-AgentHub Go 客户端与 LingoFuse 传输层 |
| `client_test.go` | 协议与客户端单元测试 |
| `cmd/z_agenthub_probe/main.go` | 统一协议互通探针 |
| `go.mod` / `go.sum` | 模块依赖 |

---

## 跨语言互通

Pascal、C++、C#、TypeScript、Go 客户端共享同一个端点、应用名与 JSON 契约：

- [LingoFuse-pasAgent](https://github.com/PassByYou888/LingoFuse-pasAgent)（Pascal v1）
- [LingoFuse-pasAgent-v3](https://github.com/PassByYou888/LingoFuse-pasAgent-v3)（Pascal v3）
- [LingoFuse-cppAgent](https://github.com/PassByYou888/LingoFuse-cppAgent)（C++）
- [LingoFuse-csharpAgent](https://github.com/PassByYou888/LingoFuse-csharpAgent)（C#）
- [LingoFuse-tsAgent](https://github.com/PassByYou888/LingoFuse-tsAgent)（TypeScript）
- [LingoFuse-goAgent](https://github.com/PassByYou888/LingoFuse-goAgent)（Go，本仓库）

任一语言客户端创建的会话与任务都保存在同一个 Z-AgentHub 实例中，可被其他语言客户端读取或继续。

---

## 边界

- 本模块不包含模型推理、Agent 主循环、Provider 网关、会话存储、任务编排或 MCP 服务端实现，这些由 Z-AgentHub 负责。
- 服务端能力以 `manifest` 实时响应为准。
- `github.com/PassByYou888/LingoFuse/go` 是底层 LingoFuse 绑定，本模块在其上实现 Z-AgentHub 协议客户端。

## 许可证

MIT，见 [LICENSE](LICENSE)。
