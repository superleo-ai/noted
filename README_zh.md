# Noted

**专为 AI Agent 打造的开源自托管笔记、日程与待办底座 —— 单个 Go 二进制、一个 SQLite 文件、原生 Streamable HTTP / stdio MCP、Proposal 审批与一键撤销，搭配原生 iPhone 与 Apple Watch 客户端。**

[线上门户](https://noted.superleo.app) · [English README](README.md) · [MCP 结构化输出](docs/mcp-structured-output.md) · [闹钟规则说明](docs/alarms.md)

---

## 为什么做 Noted？

1. **直接用你已有的 AI，零额外 AI 订阅费**：原生支持 Streamable HTTP 与 stdio MCP，可直接接入 **Antigravity (`agy`)**、**Claude Code**、**Codex**、**Cursor**、**Grok**、**OpenClaw**。App 内 AI 支持纯 **BYOK 模式（`byok_only = true`）**，由用户自带 OpenAI / Grok (xAI) / Gemini / DeepSeek / Ollama Key，服务端零模型账单。
2. **确定性规则优先，AI 改动安全可撤销**：逾期提醒、日程冲突、目标节奏、空档排期、每周复盘全由确定性规则计算（零 Token、零幻觉）；AI 写入先生成 **Proposal** 待你确认，每次变更都可**一键撤销**。
3. **单二进制 + 单文件 SQLite**：纯 Go 编译（`CGO_ENABLED=0`），无需外部数据库，40 MB 内存即可跑在任意 VPS、NAS 或 Mac mini 上。
4. **面向真实生活且零锁定**：工作/个人双空间（支持按空间隔离 AI 读取）、多时段待办进度、中国法定节假日与调休工作日闹钟（内置 2025–2027）、原子批量 MCP 写入、可选 [CortexDB](https://github.com/liliang-cn/cortexdb) 知识图谱同步，随时全量导出 `notes/*.md`、`calendar.ics` 与 `noted.json`。

---

## 30 秒自托管启动

### Homebrew（macOS & Linux）

```sh
brew install liliang-cn/tap/noted
noted user add alice                           # 打印首个令牌，只显示一次
NOTED_MCP_LISTEN=127.0.0.1:43638 noted serve   # 或后台常驻：brew services start noted
```

### Docker Compose

```sh
git clone https://github.com/superleo-ai/noted && cd noted
docker compose up -d --build
docker compose run --rm noted user add alice   # 打印首个令牌，只显示一次
```

数据保存在命名卷 `noted-data`（容器内 `/data`），默认 gRPC 端口 `43872`。

### 单二进制（纯 Go，零 CGO）

```sh
make build
./bin/noted user add alice
NOTED_MCP_LISTEN=127.0.0.1:43638 ./bin/noted serve
```

不需要配置文件即可启动。打开 `http://127.0.0.1:43638/` 可访问中英双语门户与令牌管理页，MCP 地址为 `http://127.0.0.1:43638/mcp`。

---

## 接入你的 AI 助手（MCP）

### Antigravity CLI (`agy`)

```sh
agy mcp add --header "Authorization: Bearer <令牌>" noted https://noted.superleo.app/mcp
```

### Claude Code

```sh
# OAuth 登录（运行后在 Claude Code 输入 /mcp 选 noted）
claude mcp add --scope user --transport http noted https://noted.superleo.app/mcp

# 或使用 Bearer 令牌
claude mcp add --scope user --transport http noted https://noted.superleo.app/mcp \
  --header "Authorization: Bearer <令牌>"
```

### Codex (`~/.codex/config.toml`)

```toml
[mcp_servers.noted]
url = "https://noted.superleo.app/mcp"
bearer_token_env_var = "NOTED_TOKEN"
```

### Cursor / Grok / 任意 Streamable HTTP MCP 客户端

- **URL**：`https://<你的域名>/mcp`
- **Header**：`Authorization: Bearer <令牌>`

### 本地 stdio 桥接

```sh
noted mcp -addr 127.0.0.1:43872 -token <令牌>
```

---

## 核心能力

- **笔记**：Markdown、标签、置顶、归档、中文全文检索、`@` 引用项目/待办/人物。
- **日程与待办**：支持时区、全天、RRULE 周期规则与提醒；待办支持分多次记录专注时长与完成百分比。
- **项目**：聚合待办、日程、笔记和目标，显示真实进度与倒计时。
- **目标、大计划与 Compass**：周期打卡、累计计数器（如课时 19/40）、多维度目标 + 结果指标（如体重）及每周言行一致度复盘。
- **节假日与调休闹钟**：支持 `workdayOnly` / 跳过法定节假日，内置 2025–2027 中国国务院放假与调休补班安排。
- **原子批量 RPC 与 MCP**：单事务批量创建/删除待办、日程与笔记。
- **按请求多语言**：客户端通过 gRPC `x-noted-lang` 元数据切换服务端输出语言（支持中/英/德/法/意/西/日/韩）。
- **CortexDB 同步（可选）**：单向将指定用户的笔记、人物与实体同步到 CortexDB 知识图谱，支持 `external` 模式由外部 Agent 抽取实体。
- **完整导出**：`noted export alice -o alice.zip` 导出 `noted.json`、`notes/*.md`、`calendar.ics`。

---

## 配置项

复制 [`noted.example.toml`](noted.example.toml) 为 `noted.toml`（环境变量优先于配置文件）：

| 环境变量 | 说明 |
| --- | --- |
| `NOTED_LISTEN` | gRPC 监听地址，默认 `127.0.0.1:43872` |
| `NOTED_MCP_LISTEN` | 开启 Streamable HTTP MCP（`/mcp`）、`/healthz` 与网页门户 |
| `NOTED_PUBLIC_URL` | 对外访问来源（用于 OAuth 元数据与配对二维码） |
| `NOTED_DATA_DIR` | 数据目录（含 `noted.db`），默认 `./data` |
| `NOTED_TIME_ZONE` | 简报与日期计算默认时区 |
| `NOTED_LANGUAGE` | 未传 `x-noted-lang` 时的默认语言（`zh` 或 `en`） |
| `NOTED_AUTH_DISABLED` | 本地单用户免令牌模式 |
| `NOTED_AUTH_SIGNUP` | 是否开放邮箱密码注册 |
| `NOTED_WEBHOOK_URL` | 提醒触发时的 JSON Webhook（失败重试 3 次） |
| `NOTED_AI_ENABLED` | 开启可选 App 内 AI 引擎 |
| `NOTED_AI_BYOK_ONLY` | **推荐托管开启**：仅允许 Pro 用户自带 API Key（OpenAI / Grok / Gemini / DeepSeek / Ollama），无需配置服务器 `[ai.llm]` |
| `NOTED_AI_LLM_BASE_URL` / `_API_KEY` / `_MODEL` | 可选服务器公共模型（仅 `byok_only = false` 时需要） |
| `NOTED_AI_EMBEDDING_BASE_URL` / `_API_KEY` / `_MODEL` | 可选语义搜索向量模型 |
| `NOTED_CORTEXDB_REMOTE` / `_SYNC_USERS` / `_EXTRACT` | 可选 CortexDB 知识图谱同步（令牌从 `CORTEXDB_GRPC_TOKEN` 读取） |

---

## 开源与 iOS 客户端

- **服务端与协议**：采用 **Apache-2.0** 开源，永久免费自托管，所有 MCP 能力无限制开放。
- **iOS / Apple Watch 客户端**：核心同步与 MCP 免费使用；**Noted Pro 为一次性买断（$19.99，无月费）**，解锁 App 内 BYOK 无限 AI、桌面与锁屏小组件、自定义主题及概览模块编排。自托管用户也可通过 `noted user pro <name> on` 直接在服务端授予 Pro。

## 许可证

[Apache License 2.0](LICENSE)
