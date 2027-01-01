# MCP Server

The Plik CLI includes a built-in [Model Context Protocol (MCP)](https://modelcontextprotocol.io/) server, allowing AI coding assistants to upload files to Plik directly.

## Quick Start

### 1. Configure Plik CLI

Make sure your `~/.plikrc` has a valid server URL:

```toml
URL = "https://plik.example.com"
```

If the server supports/requires [authentication](/features/authentication) (`feature_authentication: enabled or forced`), make sure to authenticate:
```bash
plik --login
```

### 2. Add to Your Editor

Add the following MCP server configuration to your editor:

| Editor | Config file |
|--------|------------|
| Cursor | `.cursor/mcp.json` |
| VS Code | `.vscode/mcp.json` |
| Claude Desktop | `claude_desktop_config.json` |
| Antigravity | `.gemini/antigravity/mcp_config.json` |

```json
{
  "servers": {
    "plik": {
      "command": "plik",
      "args": ["--mcp"]
    }
  }
}
```

To use a separate configuration file, set the `PLIKRC` environment variable:

```json
{
  "servers": {
    "plik": {
      "command": "plik",
      "args": ["--mcp"],
      "env": {
        "PLIKRC": "/path/to/mcp-plikrc"
      }
    }
  }
}
```

## Available Tools

| Tool | Description |
|------|-------------|
| `upload_text` | Upload inline text content (code snippets, logs, etc.) as a named file |
| `upload_file` | Upload a single file by absolute path |
| `upload_files` | Upload multiple files by paths in a single upload |
| `server_info` | Get server version, configuration, and capabilities |
| `list_profiles` | List available profiles from `~/.plikrc` with their server URLs |

### Common Parameters

All upload tools accept these optional parameters:

| Parameter | Type | Description |
|-----------|------|-------------|
| `ttl` | int | Time to live in seconds (0 = server default) |
| `one_shot` | bool | Delete file after first download |
| `removable` | bool | Allow anyone to delete the file |
| `extend_ttl` | bool | Extend expiration by TTL on each access |
| `short_link` | bool | Get short links to the upload and its files, easier to type but also [easier to guess](/guide/security#short-links) |
| `comments` | string | Markdown comment to attach to the upload |
| `password` | string | Protect the upload with a password |
| `login` | string | Login to use with the password (default: `plik`) |
| `token` | string | API token (overrides ~/.plikrc token) |
| `profile` | string | Profile name from `~/.plikrc` (supports composition: `"work,oneshot"`) |

> [!NOTE]
> Some parameters may not be available depending on server configuration. Use `server_info` to check which features are enabled.

### Using Profiles

If you have [profiles](/features/cli-client#profiles) defined in `~/.plikrc`, the MCP server can target different servers per upload:

```jsonc
// Upload to the "work" server
{"tool": "upload_file", "input": {"path": "/tmp/report.pdf", "profile": "work"}}

// Compose profiles: work server + files deleted after the first download
{"tool": "upload_file", "input": {"path": "/tmp/report.pdf", "profile": "work,oneshot"}}
```

[Streaming](/features/streaming) isn't available, and `Stream = true` is ignored: the upload would wait for a download, before the assistant can give the link.

The MCP server doesn't create archives: it ignores `Archive = true`, and sends the files as they are.

The MCP server can't encrypt files. When `Secure = true` applies, uploads are refused: use a profile with `Secure = false`, or the `plik` command.

The server and the default upload settings come from `~/.plikrc`, not from the command line: `--mcp` can only be used with `--profile`, `--quiet` and `--yes`.

Use `list_profiles` to discover available profiles and their URLs. Omitting `profile` uses the default server (from startup config or `DefaultProfile`).

### Tool Response

Upload tools return the full upload metadata (as defined by the Plik API) enriched with computed URLs for the upload page and each file's direct download link.

## Prompts

| Prompt | Description |
|--------|-------------|
| `upload_guide` | Instructions on how to use the Plik upload tools |

## Configuration

The MCP server reuses your existing `~/.plikrc` configuration. No additional setup is needed beyond the editor integration.

Configuration is loaded from (in order):
1. `PLIKRC` environment variable
2. `~/.plikrc`
3. `/etc/plik/plikrc`

## Example

Here is an example of an AI assistant uploading multiple files in a single operation using the `upload_files` tool:

![MCP Upload Example](/mcp-upload-example.png)

## Troubleshooting

**Server won't start:** Ensure `plik` is in your `PATH` and `~/.plikrc` exists with a valid `URL`.

**Authentication errors:** Run `plik --login` to get a fresh token, or verify your token is valid.

**Debug mode:** Set `Debug = true` in `~/.plikrc` to see request/response details on stderr.
