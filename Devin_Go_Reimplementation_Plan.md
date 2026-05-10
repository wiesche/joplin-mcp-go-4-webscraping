# Devin Handoff: Go Reimplementation Plan for `joplin-mcp-server-4-webscraping`

## 1) Project Intent

Reimplement `c:\Python\Projects\joplin_mcp_server_4_webscraping` in Go as a **fresh implementation** (not line-by-line translation) to improve MCP/protocol compatibility with clients while preserving current capabilities and adding sync-folder-based read access.

Primary objectives:
- Keep core MCP tool surface from the current Node project.
- Add a read path that can use a Joplin sync folder (without requiring a running Joplin instance), where feasible.
- Keep Web Clipper/API-based operations available for write flows and any unsupported sync-folder reads.
- Improve robustness and deterministic errors (especially configuration and runtime dependency errors).
- Enforce pure MCP STDIO transport: no inbound HTTP/TCP listeners opened by this server.

---

## 2) Reused Inputs and Reference Sources

### 2.1 Existing project to reimplement
- Source: `c:\Python\Projects\joplin_mcp_server_4_webscraping`
- Reuse old PRD from fork:
  - `c:\Python\Projects\joplin_mcp_server_4_webscraping\PRD.md`

### 2.2 Joplin sync format notes provided by stakeholder
- `c:\Python\Projects\joplin-mcp-server-go\Joplin_sync_folder_structure_chat.md`

### 2.3 Local Joplin source/docs for implementation accuracy
- Sync architecture: `c:\Python\Projects\joplin\joplin\readme\dev\spec\sync.md`
- FAQ sync-folder statement: `c:\Python\Projects\joplin\joplin\readme\faq.md`
- Web Clipper overview: `c:\Python\Projects\joplin\joplin\readme\apps\clipper.md`
- API auth flow: `c:\Python\Projects\joplin\joplin\readme\dev\spec\clipper_auth.md`
- REST API reference: `c:\Python\Projects\joplin\joplin\readme\api\references\rest_api.md`
- Serialization logic: `c:\Python\Projects\joplin\joplin\packages\lib\models\BaseItem.ts`
- Local file API driver notes: `c:\Python\Projects\joplin\joplin\packages\lib\file-api-driver-local.ts`

---

## 3) PRD (Product Requirements)

## 3.1 Users and context
- MCP clients and agents (Cursor/Windsurf/other clients) need stable, compatible tool behavior.
- Users may run with or without active Joplin desktop + clipper service.
- Users may want read access directly from a sync folder.

## 3.2 Functional scope

### A. Baseline MCP tools (parity with current project)
Maintain these tools (names stable unless forced by SDK constraints):
- `list_notebooks`
- `search_notes`
- `read_notebook`
- `read_note`
- `read_multinote`
- `create_note`
- `update_note`
- `delete_note`
- `create_folder`
- `update_folder`
- `delete_folder`
- `get_all_notes`
- `get_folder`
- `clip_from_url`

### B. Config system (new and mandatory)
Introduce config file with optional fields:
1. `joplin_app_path` (path to executable; optional)
2. `joplin_api_token` (optional)
3. `joplin_sync_folder_path` (optional)
4. `joplin_api_base_url` (optional; default localhost + detected/default clipper port)

### C. Tool parameter extensions requested
1) Notebook listing tool:
- `folder_sync_path` (optional)
- `make_default_path` (optional bool) — when true, persist `folder_sync_path` to config.

2) File reading tool (interpret as `read_note` and any direct note-read tools):
- `joplin_app_path` (optional)
- `make_default_app_path` (optional bool) — when true, persist this path to config.

3) Tools that may read from sync/cache source:
- `use_sync_folder` (optional bool) with behavior defined by stakeholder policy.

### D. Source preference policy
For read-capable tool calls, system should attempt in order:
1. Sync folder read (when possible and not overridden)
2. Joplin API read (running app + token)

If sync-folder read is not possible, return fallback behavior and/or structured error hints.

### E. Token configuration flows
Support both:
- Manual cleartext editing in config.
- CLI: `set-token <token>` to persist token.

Preferred behavior:
- CLI-set token stored encrypted (if local OS keyring/DPAPI available).
- Manual cleartext token still accepted for compatibility.

### F. Joplin process/port handling
Need a safe method to obtain a running Joplin PID and determine usable API endpoint by port query (`/ping` probe across candidate ports), and to launch Joplin when required and path is configured.

Must be non-crashing across OS/platform failure modes.

### G. Error response policy (strict)
For failed tool calls due to missing config/runtime prerequisites, return a helpful hint bundle including:
- What is missing (`app path`, `sync folder path`, `API token`, `running clipper service`)
- How to set it (tool params, config file, CLI flag)
- Where to generate token (Joplin Desktop > Web Clipper options)
- How to set sync folder in Joplin app

On unspecified errors, include a multi-cause hint format:
- `Can be any of the following: ...`

### H. Ephemeral cache for sync-folder reads
Use in-memory ephemeral hash map:
- Key: `note_id`
- Value: JSON-like object (`text`, metadata fields)

On each sync-folder-backed query:
- scan for changed/new files by modified date
- refresh affected cache entries before responding

No persistent cache requirement.

### I. Transport and network boundary (hard constraint)
- The MCP server must run as a pure STDIO server.
- It must not bind or listen on any local port (no local auth UI or embedded web server).
- Network activity is outbound-only for dependency calls (for example, Joplin Web Clipper API and target URLs for clipping).
- Missing token/config recovery must use MCP error hints and CLI/config updates, not a browser-based auth flow.

---

## 3.3 Non-functional requirements
- Protocol compatibility first: deterministic schemas and stable tool contracts.
- Graceful degradation when dependencies unavailable.
- Low-latency reads with bounded memory behavior.
- No app crash from process detection/start failures.
- Structured logs for troubleshooting.
- Zero inbound sockets: never open local listening ports.

---

## 4) Joplin API + Sync-Folder Notes Required for Implementation

## 4.1 Joplin Data API essentials
From `rest_api.md` and related docs:
- Default clipper range commonly `41184..41194` with `/ping` probe.
- Auth token is query parameter for API calls.
- `/ping` returns `JoplinClipperServer` when service is available.
- `POST /notes` supports `body_html` and can convert imported HTML.
- Pagination format includes `items` and `has_more`.
- Common item type IDs include note=1, folder=2, resource=4, tag=5.
- Joplin API note timestamps are Unix ms.

## 4.2 Token acquisition methods
From `clipper_auth.md`:
- Manual copy from Joplin Web Clipper settings.
- Programmatic flow via `POST /auth` + `GET /auth/check` polling.

Recommendation for v1 Go reimplementation:
- Keep manual token + `set-token` CLI as baseline.
- Programmatic auth flow optional backlog item.

## 4.3 Sync folder format notes
From FAQ + `BaseItem.ts` + stakeholder note:
- Sync target files are not user-friendly docs; effectively DB-like serialized items.
- Flat UUID-based item files (`<id>.md`) and `.resource/` directory for binaries.
- `info.json` carries sync target properties.
- Notebook hierarchy is modeled by `type_: 2` and `parent_id`, not filesystem nesting.
- Serialization layout (conceptual):
  1. title (if present)
  2. blank line
  3. body (notes)
  4. blank line
  5. `key: value` metadata rows including `type_`
- In serialized sync files, times are textual ISO-like values; API uses Unix ms.

## 4.4 Important sync caveat
From `file-api-driver-local.ts`:
- File-system sync has coarse timestamp resolution and relies heavily on timestamp scans.
- Delta reliability is weaker than server-backed sync APIs.

Implication:
- A full/partial file scan by mtime on each relevant query is expected behavior (matches stakeholder requirement).

---

## 5) Useful Behaviors to Reuse from Old Node Project

Derived from old implementation (`index.js`, `lib/joplin-api-client.js`, `lib/tools/clip-url.js`, README, old PRD):
- Existing MCP tool naming and broad intent.
- Existing clip flow: fetch URL HTML + infer title + `POST /notes` with conversion path.
- Existing API client patterns: pagination helper, auth error detection, HTTP wrappers.
- Reuse strong user guidance for missing token, but do not reintroduce the local auth web server/lazy-auth UI.

Do not directly port line-by-line. Re-express these in Go architecture with stricter typing and better error contracts.

---

## 6) Proposed Go Architecture

## 6.1 Package layout (proposal)
- `cmd/server/main.go` (MCP stdio server)
- `cmd/server/set_token.go` (CLI subcommand support)
- `internal/config`
  - load/save config
  - token encryption abstraction
- `internal/mcp`
  - tool registration
  - parameter schema/types
  - response/error mapping
- `internal/joplinapi`
  - ping/port discovery
  - token auth
  - CRUD wrappers
  - clip operation
- `internal/syncfolder`
  - scanner/indexer
  - item parser (`<id>.md` serialization)
  - in-memory cache
- `internal/runtime`
  - process/PID lookup
  - optional Joplin launcher
- `internal/errors`
  - structured hint builder

## 6.2 Data source router
Introduce a source resolver per tool call:
- Inputs: tool params + config + runtime availability
- Output: source mode and execution plan

Modes:
- `sync_first_then_api` (default reads)
- `api_only`
- `sync_only`

---

## 7) Exact Behavior Contracts (Important)

## 7.1 Config precedence
1. Tool call explicit params
2. Config defaults
3. Built-in defaults (e.g. localhost URL)

## 7.2 `list_notebooks`
- Optional `folder_sync_path` + `make_default_path`.
- If `folder_sync_path` is provided and valid, use it for this call.
- If `make_default_path=true`, persist to config.

## 7.3 Read tools (`read_note`, `read_notebook`, `read_multinote`, possibly `search_notes`)
- Accept optional `joplin_app_path`, `make_default_app_path`, and `use_sync_folder` where applicable.
- If explicit app path provided and `make_default_app_path=true`, persist path.
- Apply source preference policy with requested overrides.

## 7.4 Ambiguous stakeholder rule to preserve
Stakeholder text for `use_sync_folder` is internally contradictory (name suggests sync-folder mode, sentence says enforce running app mode).

Implementation recommendation for Devin:
- Preserve backward-safe behavior with explicit mode handling and add this as an acceptance-test decision item before final release.
- Until clarified, implement a deterministic interpretation and document it in README/tool descriptions.

## 7.5 Error message template
Each config/runtime failure returns:
- short reason
- `Can be any of the following:`
- bullet hints for:
  - set via tool params
  - set via config file
  - set via CLI (`set-token`, default path setters)
  - where to get Web Clipper token
  - how to set sync folder in Joplin

---

## 8) Delivery Plan for Devin (Remote Container)

## Phase 1: Baseline scaffolding
- Initialize Go module and MCP server skeleton.
- Implement config model + file IO + precedence rules.
- Add structured error/hint formatter.

## Phase 2: API integration
- Build Joplin API client (`/ping`, port scan, token auth, notes/folders/search).
- Add process/PID query and safe launcher wrapper.
- Implement `set-token` CLI with encryption-first storage strategy.

## Phase 3: Sync-folder reader
- Implement parser for serialized item files.
- Implement scanner/index with mtime-based refresh per query.
- Build ephemeral cache keyed by note ID.

## Phase 4: Tool layer and routing
- Register full MCP tool set.
- Apply source-routing logic: sync first, API fallback.
- Add optional params requested by stakeholder.

## Phase 5: Web clipping + hardening
- Implement `clip_from_url` flow with HTML fetch and note creation.
- Finalize error-hint matrix and compatibility checks.
- Add docs and sample config.

## Phase 6: Compatibility and validation
- Contract tests for tool schemas and response shapes.
- Integration tests (mock API + synthetic sync folder fixtures).
- Smoke test against real Joplin desktop in container/host integration mode.

---

## 9) Acceptance Criteria

1. All baseline MCP tools available and callable.
2. Read calls work from sync folder when configured, otherwise fallback to API.
3. Missing prerequisites return actionable hint bundle (not bare errors).
4. `set-token` CLI writes token to config (encrypted path preferred).
5. `list_notebooks` supports `folder_sync_path` + `make_default_path`.
6. Read tool(s) support `joplin_app_path` + `make_default_app_path`.
7. PID lookup + app launch failure never crash server process.
8. Per-query sync-folder mtime scan updates in-memory note cache.
9. API fallback path works with discovered/explicit clipper URL and token.
10. Server never opens an inbound listening port; transport remains pure STDIO.

---

## 10) Open Decisions to Resolve Early

1. Final semantics of `use_sync_folder` flag (conflicting requirement wording).
2. Exact list of tools that accept source-selection overrides.
3. Minimum supported OS matrix for process/PID strategy.
4. Token encryption mechanism in containerized vs host runtime.
5. Whether to include programmatic clipper auth flow (`/auth`, `/auth/check`) in v1.

---

## 11) Suggested Initial Config Schema (example)

```json
{
  "joplin_app_path": "",
  "joplin_api_token": "",
  "joplin_api_token_encrypted": "",
  "joplin_sync_folder_path": "",
  "joplin_api_base_url": "http://127.0.0.1:41184"
}
```

Notes:
- `joplin_api_token` and `joplin_api_token_encrypted` may coexist; runtime prefers decrypted encrypted value when present.
- Keep schema versioning field if future migration is expected.

---

## 12) Minimal CLI Requirements

- `server` (default): start MCP stdio server
- `set-token <token>`: persist token (encrypt if possible)
- Optional future:
  - `set-sync-path <path>`
  - `set-app-path <path>`
  - `doctor` (verify config + app/API reachability)

---

## 13) Summary

This implementation should be treated as a **Go-native redesign with compatibility parity**, not code translation. The highest-value additions are:
- dual-source reads (sync folder first, API fallback),
- strict configurable runtime behavior,
- robust operator-facing error hints,
- and improved MCP-client interoperability.
