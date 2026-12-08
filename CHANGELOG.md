# Changelog

Fork changes only. Upstream release history lives at
https://github.com/github/github-mcp-server/releases.

Format follows the sibling repos: version heading, date, one line per change,
evidence for anything claimed as verified.

## v2.3.0-fork.1 - 2026-12-08

- Fix: `delete_project_item` is idempotent. A 404 now re-reads the project and
  the item; a confirmed absence returns `status: already_absent` with
  `deleted: false` and does not fail the tool call. A 404 with an unreadable
  project, or with the item still present, remains an error.
- Tests: three subtests added to `Test_ProjectsWrite_DeleteProjectItem`
  (already absent, unreadable project, item still present). 5/5 pass.
- Evidence: `go build ./...` clean; `go test ./pkg/github/ -run
  Test_ProjectsWrite_DeleteProjectItem -count=1` passes. The wider package run
  fails only on pre-existing CRLF snapshot diffs, reproduced on a clean
  worktree at `origin/main` `e7b39b3`.
- Docs: `AGENTS.md` records the idempotent delete semantics and the CRLF
  snapshot caveat.
- Board: epic #4, bug #2, draft PR #3, all In Progress on project #7.
