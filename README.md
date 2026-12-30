# Noted

**The self-hosted Notes, Calendar, Tasks, Projects & Goals backend built for AI Agents — single Go binary, one SQLite file, native MCP, Proposal + Undo safety, with a native iOS & Apple Watch app.**

[Live Portal](https://noted.superleo.app) · [中文文档](README_zh.md) · [MCP Structured Output](docs/mcp-structured-output.md) · [Alarms Spec](docs/alarms.md)

```text
Antigravity / Claude Code / Codex / Cursor / Grok / OpenClaw
                 │  Streamable HTTP MCP  (/mcp)  or  stdio (`noted mcp`)
                 ▼
┌───────────────────────────────────────────────────────────────────┐
│  noted  (1 static Go binary · 1 SQLite WAL file · gRPC + HTTP)    │
│  • Notes · Calendar (RRULE) · Multi-session Tasks · Projects      │
│  • Goals & Objectives · Compass · People · Holiday-aware Alarms   │
│  • Deterministic Rules Engine (0 tokens) · Proposals + Full Undo  │
│  • Optional BYOK AI (OpenAI / Grok / Gemini / Ollama) · CortexDB  │
└───────────────────────────────────────────────────────────────────┘
                 │  gRPC (TLS / h2c)
                 ▼
     Native iPhone · iPad · Apple Watch · Home & Lock Screen Widgets
```

---

## Why Noted?

Most note and calendar apps either lock your data in proprietary clouds with slow APIs, or force you into another monthly AI subscription. Noted is built around four principles:

1. **Use the AI you already pay for (Zero AI markup)** — Connect **Antigravity (`agy`)**, **Claude Code**, **Codex**, **Cursor**, **Grok**, or any Streamable HTTP / stdio MCP client directly to your notes, calendar, tasks, and alarms. In-app AI is optional and supports pure **BYOK (`byok_only = true`)** so self-hosters and hosted operators never pay server-side LLM bills.
2. **Deterministic rules first, safe AI writes second** — Overdue detection, calendar conflict checks, free-slot scheduling, goal pace alerts, and weekly reviews run via pure deterministic rules (0 tokens, zero hallucinations). AI changes are staged as **Proposals** waiting for your confirmation, and every write is **undoable**.
3. **One binary, one SQLite file** — Pure Go (`CGO_ENABLED=0`), zero external databases, runs comfortably in ~40 MB RAM on a $5 VPS, NAS, or Mac mini.
4. **Built for real life, zero lock-in** — Work/Personal spaces (with per-space AI read permissions), multi-session task progress, statutory holiday & shifted-workday alarms (CN 2025–2027 built in), atomic batch MCP tools, optional [CortexDB](https://github.com/liliang-cn/cortexdb) knowledge-graph sync, and one-click full export (`notes/*.md`, `calendar.ics`, `noted.json`).

---

## 30-Second Quick Start

### Option 1: Homebrew (macOS & Linux)

```sh
brew install liliang-cn/tap/noted
noted user add alice                           # prints your first Bearer token once
NOTED_MCP_LISTEN=127.0.0.1:43638 noted serve   # or: brew services start noted
```

### Option 2: Docker Compose

```sh
git clone https://github.com/superleo-ai/noted && cd noted
docker compose up -d --build
docker compose run --rm noted user add alice   # prints your first Bearer token once
```

Data lives in the `noted-data` volume (`/data`). Default gRPC port is `43872`.

### Option 3: Build from Source (Pure Go, no CGO)

```sh
make build                                     # produces bin/noted
./bin/noted user add alice
NOTED_MCP_LISTEN=127.0.0.1:43638 ./bin/noted serve
```

No config file is required to start. Open `http://127.0.0.1:43638/` for the bilingual web portal and token manager, or connect your MCP client to `http://127.0.0.1:43638/mcp`.

---

## Connect Your AI Agents (MCP)

Noted speaks both **Streamable HTTP MCP** (`/mcp`, Bearer token or OAuth) and **local stdio MCP** (`noted mcp`).

### Antigravity CLI (`agy`)

```sh
agy mcp add --header "Authorization: Bearer <TOKEN>" noted https://noted.superleo.app/mcp
```

### Claude Code (OAuth or Bearer Token)

```sh
# OAuth (run, then type /mcp inside Claude Code and select noted)
claude mcp add --scope user --transport http noted https://noted.superleo.app/mcp

# Or with a scoped Bearer token
claude mcp add --scope user --transport http noted https://noted.superleo.app/mcp \
  --header "Authorization: Bearer <TOKEN>"
```

### Codex (`~/.codex/config.toml`)

```toml
[mcp_servers.noted]
url = "https://noted.superleo.app/mcp"
bearer_token_env_var = "NOTED_TOKEN"
```

### Cursor / Grok / OpenClaw / Any Streamable HTTP MCP Client

- **Endpoint**: `https://<your-host>/mcp`
- **Header**: `Authorization: Bearer <TOKEN>`

### Local stdio Bridge

```sh
noted mcp -addr 127.0.0.1:43872 -token <TOKEN>
```

---

## Core Capabilities

| Area | Details |
| --- | --- |
| **Notes** | Markdown, tags, pin/archive, full-text search (CJK-aware), `@` project/task/person links |
| **Calendar & Tasks** | Events (timezones, all-day, RRULE subset, reminders), tasks with priority, deadlines, and multi-session progress logs |
| **Projects** | Group tasks, events, notes, and goals under a finish line with countdowns and real completion ratios |
| **Goals, Objectives & Compass** | Recurring habits, cumulative counters (e.g. lessons 19/40), multi-dimensional objectives with outcome metrics (e.g. weight), weekly words-vs-deeds review |
| **Holiday-Aware Alarms** | True alarms & notifications with `workdayOnly` / skip-holiday policies respecting statutory holiday calendars and shifted workdays |
| **Work / Personal Spaces** | Every item belongs to `work` or `life`; filter views or revoke AI access per space |
| **Atomic Batch RPCs & MCP** | Create/delete batches of tasks, events, and notes in one SQLite transaction |
| **Proposals & Full Undo** | Deterministic suggestions and AI edits stage proposals before writing; every accepted change is undoable |
| **Per-Request Localization** | Send `x-noted-lang` gRPC metadata (`en`, `zh`, `de`, `fr`, `it`, `es`, `ja`, `ko`) for localized server output |
| **CortexDB Sync (Optional)** | One-way sync of selected users' notes, people, and entities into a [CortexDB](https://github.com/liliang-cn/cortexdb) knowledge graph (`off`, `ai`, or `external` agent extraction) |
| **Portable Export** | `noted export <user> -o archive.zip` or gRPC stream: `noted.json`, `notes/*.md`, `calendar.ics` |

---

## Configuration

Copy [`noted.example.toml`](noted.example.toml) to `noted.toml` (auto-loaded from the working directory, or pass `-config` / `NOTED_CONFIG`). Environment variables override file values:

| Variable | Description |
| --- | --- |
| `NOTED_LISTEN` | gRPC listen address (default `127.0.0.1:43872`) |
| `NOTED_MCP_LISTEN` | Enable Streamable HTTP MCP (`/mcp`), `/healthz`, and the web portal (e.g. `127.0.0.1:43638`) |
| `NOTED_PUBLIC_URL` | External origin for OAuth metadata & pairing QR codes (e.g. `https://noted.example.com`) |
| `NOTED_DATA_DIR` | Data directory containing `noted.db` (default `./data`) |
| `NOTED_TIME_ZONE` | Default timezone for briefings and date calculations (default `UTC`) |
| `NOTED_LANGUAGE` | Fallback server language when `x-noted-lang` is absent (`zh` or `en`, default `zh`) |
| `NOTED_AUTH_DISABLED` | Single-user local mode without tokens (`false` by default) |
| `NOTED_AUTH_SIGNUP` | Allow email + password sign-up on gRPC and web portal (`false` by default) |
| `NOTED_WEBHOOK_URL` | POST fired reminders as JSON (retried 3×) |
| `NOTED_AI_ENABLED` | Enable optional in-app AI engine (`false` by default) |
| `NOTED_AI_BYOK_ONLY` | **Recommended for hosted servers**: require Pro users' own OpenAI-compatible API key (OpenAI, Grok/xAI, Gemini, DeepSeek, Ollama) with no server-wide `[ai.llm]` required |
| `NOTED_AI_LLM_BASE_URL` / `_API_KEY` / `_MODEL` | Optional server-wide OpenAI-compatible LLM (only needed when `byok_only = false`) |
| `NOTED_AI_EMBEDDING_BASE_URL` / `_API_KEY` / `_MODEL` | Optional embedding model for semantic note search |
| `NOTED_AI_DAILY_LIMIT` | Daily server-LLM cap per user (`60` default, `0` unlimited; BYOK calls are never capped) |
| `NOTED_CORTEXDB_REMOTE` / `_SYNC_USERS` / `_EXTRACT` | Optional one-way sync into CortexDB (`CORTEXDB_GRPC_TOKEN` from env) |

---

## Users, Tokens & Healthchecks

```sh
noted user add alice                   # create user and print initial Bearer token
noted user pro alice on                # grant Noted Pro on a self-hosted server
noted token new alice -label agy       # issue a scoped token
noted user list
noted export alice -o alice.zip        # full offline zip export
noted health -addr 127.0.0.1:43872     # gRPC healthcheck (add -tls when TLS is enabled)
```

For running-database backups, use SQLite's online backup API (the database runs in WAL mode):

```sh
sqlite3 data/noted.db ".backup 'noted-backup.db'"
```

---

## Open Source & Native iOS / Watch App

- **Server & Protocol (`cmd/`, `internal/`, `api/`)**: Open-source under **Apache-2.0**. Self-host freely forever with unlimited notes, calendar, tasks, alarms, and MCP connections.
- **Native iOS & Apple Watch App (`ios/`)**: Free core app connects to your self-hosted server or hosted instance with full MCP support. **Noted Pro** is a **one-time purchase ($19.99, no subscription)** unlocking unlimited BYOK in-app AI, Home & Lock Screen widgets, custom themes, and configurable Today modules.

---

## Development

```sh
make test     # go vet ./... && go test -race ./...
make build    # CGO_ENABLED=0 go build -trimpath -o bin/noted ./cmd/noted
make proto    # buf lint && buf generate
```

## License

Licensed under the [Apache License 2.0](LICENSE).
