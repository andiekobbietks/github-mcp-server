# github-mcp-server — andiekobbietks fork

Fork of [github/github-mcp-server](https://github.com/github/github-mcp-server)
(MIT, see `LICENSE`). This fork exists for one job: **building and running
GitHub Projects boards from an agent without shelling out to `gh` hundreds
of times** (which trips GitHub secondary rate limits).

## What this fork adds

Five methods in the existing projects tools — nothing else changed:

| Method | What it does | Upstream status |
|---|---|---|
| `link_project_to_repository` | Links a user/org ProjectV2 to a repository so the board shows on the repo's Projects tab **and** the owner's profile tab. Params: `repository_owner`, `repository_name` (+ `owner`, `owner_type`, `project_number`). | Missing upstream (verified in `pkg/github/projects.go` method list) |
| `unlink_project_from_repository` | Mirror of the above: unlinks board ↔ repository. Same params. | Missing upstream |
| `create_single_select_field` | Creates a single-select project field (e.g. `Phase`, `SemVer`) with options. Params: `field_name`, `single_select_options` (`[{name, color?, description?}]`, color defaults `BLUE`). | Missing upstream (only iteration-field creation exists) |
| `update_single_select_field` | Replaces a single-select field's options (provided values overwrite — fetch current options first for partial updates). Params: `field_node_id`, `single_select_options`. | Missing upstream |
| `list_project_linked_repositories` (`projects_list`) | Read side of link/unlink: which repositories a board is linked to. Params: `owner`, `owner_type`, `project_number` (+ pagination). | Missing upstream |

Notably **not** added: sub-issue linking — upstream already covers it
(consolidated sub-issue tool + granular `add_sub_issue`). Board workflows
(Item closed / Auto-close) have no API for anyone; they stay UI toggles.

Everything else — toolsets, auth, batch `update_project_items` (50/call),
scopes — is upstream behaviour, unchanged.

## Build and run (local, Windows-friendly)

```powershell
go build -o github-mcp-server.exe ./cmd/github-mcp-server
# auth: gh CLI token via your launcher, or env var — never commit tokens
$env:GITHUB_PERSONAL_ACCESS_TOKEN = gh auth token
.\github-mcp-server.exe stdio --toolsets projects,issues,pull_requests,actions
```

Register the binary (or Docker image `ghcr.io/github/github-mcp-server`)
in your MCP client with the `projects` toolset enabled. Token scopes
needed: `project` (write), `issues`, `pull_requests` as used.

## Further reading

- [`docs/CODE-MODE-CONVERGENCE.md`](docs/CODE-MODE-CONVERGENCE.md) — how
  Cloudflare, Anthropic, GitHub, and OpenCode converged on shrinking tool
  surface (measured chronology, Sep 2025 – Dec 2026), and where this fork sits.

## Maintainer tool: board audit (Go)

`cmd/board-audit` audits the owner's boards against repo issues:
orphans (issues/PRs on no audited board), lockstep drift (board Status vs
issue state), and standalone items. Exit 1 when findings exist.
Token: `GITHUB_TOKEN`/`GITHUB_PERSONAL_ACCESS_TOKEN` env, else `gh auth token`.

```powershell
go run ./cmd/board-audit --owner andiekobbietks --boards 3,4,5 `
  --repo andiekobbietks/deep-research-sdk --repo andiekobbietks/productTsPresenterSdk `
  --repo andiekobbietks/deep-research-browser-source --repo andiekobbietks/mailops
```

## Syncing with upstream

```powershell
git remote add upstream https://github.com/github/github-mcp-server.git
git fetch upstream
git rebase upstream/main   # resolve; fork delta is only pkg/github/projects*.go
```

Local additions are confined to `pkg/github/projects.go` and
`pkg/github/projects_types.go` (plus their tests/snapshots). If upstream
merges equivalent methods, drop the fork additions and rebase clean.

## Agent rules for this fork

See `AGENTS.md`. Short form: batch over loop, pace calls, never print
tokens, count distinct causes not runs when something fails repeatedly.
