# AGENTS.md: github-mcp-server fork (andiekobbietks)

Fork of `github/github-mcp-server` (MIT). Purpose: agent-operated GitHub
Projects boards without per-call `gh` spawns and rate-limit bursts.

## Fork additions (the only delta)

Confined to `pkg/github/projects.go`, `pkg/github/projects_types.go`,
tests, and snapshots:

- `projects_write` method `link_project_to_repository`
  (`repository_owner`, `repository_name`): links ProjectV2 ↔ repository.
- `projects_write` method `create_single_select_field`
  (`field_name`, `single_select_options[{name,color?,description?}]`):
  creates SINGLE_SELECT fields (Phase/SemVer-style columns).
- `projects_write` methods `unlink_project_from_repository` and
  `update_single_select_field` (`field_node_id`, same options shape):
  mirror/maintenance counterparts of the two above.
- `projects_list` method `list_project_linked_repositories`:
  read side of link/unlink (which repos a board is linked to).
- `projects_write` method `delete_project_item` is idempotent: a 404 is only
  an error after the project is re-read (must be readable) and the item is
  re-read (must be absent). Already absent returns
  `{"status":"already_absent","deleted":false,"verified":true,...}` with
  `IsError` false.

Do not widen scope without an ADR-style note in the commit/PR description:
upstream coverage is broad (issues, PRs, actions, sub-issues, batch item
updates up to 50/call) and duplication rots.

## Invariants

- **Batch, don't loop.** Prefer `update_project_items` over per-item calls.
  Pace bursty writes; on GraphQL secondary rate-limit errors, back off
  (40s+) instead of retrying hot.
- **Never print or commit tokens.** Auth arrives via env
  (`GITHUB_PERSONAL_ACCESS_TOKEN`) or a `gh auth token` launcher. Presence
  checks report lengths only.
- **Snapshots are part of the change.** Schema edits require
  `UPDATE_TOOLSNAPS=true go test ./pkg/github/ -run Test_ProjectsWrite`,
  then a clean re-run without the env var.
- **Upstream sync:** `git fetch upstream && git rebase upstream/main`.
  If upstream merges equivalent methods, delete the fork additions and
  rebase clean. The fork should shrink over time, not grow a parallel world.
- **Tests:** `go test ./pkg/github/ -count=1` before pushing fork changes;
  `go build ./...` must stay green. Snapshot failures caused by CRLF in
  base64 icon strings on Windows checkouts are environmental; confirm by
  running the same test on a clean worktree before touching snapshots.

- **Board audits:** `go run ./cmd/board-audit` (orphans + lockstep drift across
  boards/repos; exit 1 on findings). Run it after bulk board edits. Go only:
  no Python in this repo's tooling.

## Context map

- What/why this fork: `README.md`
- Upstream docs/behaviour: https://github.com/github/github-mcp-server
- Board operating rules this server supports: sibling repos' `AGENTS.md`
  ticketing sections (status lockstep; In Progress = open draft PR evidence).
