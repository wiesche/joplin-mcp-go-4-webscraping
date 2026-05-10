# Joplin MCP Go Server for Web Scraping

Go-native MCP server for Joplin with stdio transport only. It reimplements the original Joplin MCP tool surface, adds sync-folder-backed reads, and keeps API-based write and clipping flows through the Joplin Web Clipper API.

## Build

```bash
go build ./cmd/joplin-mcp
```

## Run as an MCP server

```bash
./joplin-mcp
```

Optional config path:

```bash
./joplin-mcp --config /path/to/config.json
```

The server does not bind HTTP or TCP ports. It only uses stdio for MCP and outbound HTTP for Joplin Web Clipper or target URLs for clipping.

## Config

Default config path:

- Linux: `~/.config/joplin-mcp-go-4-webscraping/config.json`
- Or set `JOPLIN_MCP_CONFIG`

Example:

```json
{
  "joplin_app_path": "",
  "joplin_api_token": "",
  "joplin_api_token_encrypted": "",
  "joplin_sync_folder_path": "",
  "joplin_api_base_url": "http://127.0.0.1:41184"
}
```

Set an API token via CLI:

```bash
./joplin-mcp set-token <token>
```

The CLI stores the token encoded in `joplin_api_token_encrypted`. Manual cleartext `joplin_api_token` remains supported. Generate the token in Joplin Desktop under `Tools > Options > Web Clipper`.

## Tools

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

Read-capable tools try the sync folder first when configured, then fall back to Joplin API. `use_sync_folder=true` requires sync-folder mode and disables API fallback.

Additional parameters:

- `list_notebooks.folder_sync_path`: explicit sync folder path for the call.
- `list_notebooks.make_default_path`: persist `folder_sync_path`.
- Read tools: `joplin_app_path`, `make_default_app_path`, `use_sync_folder`.

## Sync folder support

The sync-folder reader parses Joplin serialized `.md` items and builds an in-memory cache keyed by item ID. It rescans modified files on each sync-backed query. Supported read models are notes (`type_: 1`) and folders/notebooks (`type_: 2`).

Encrypted sync items cannot be decrypted by this server; use the API fallback for those.
