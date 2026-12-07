#!/usr/bin/env python3
"""Board/backlog audit for this fork's owner workflow (maintainer script).

Answers three questions over GitHub Projects boards + repo issues:
  1. Orphans   — issues/PRs that are on no audited board.
  2. Drift     — board Status disagrees with issue state (lockstep rule:
                 closed <=> Done; open <=> Todo/In Progress).
  3. Standalone — boarded non-epic items with no parent issue
                 (informational; standalone bugs are allowed).

Uses the GitHub REST + GraphQL APIs directly. Token resolution order:
$GITHUB_TOKEN / $GITHUB_PERSONAL_ACCESS_TOKEN / GH_TOKEN, else
`gh auth token`. The token is never printed.

Exit code: 0 = no orphans and no drift; 1 = findings; 2 = usage/config error.

Examples:
  python scripts/board_audit.py --owner andiekobbietks --boards 3,4,5 \
      --repo andiekobbietks/deep-research-sdk \
      --repo andiekobbietks/productTsPresenterSdk \
      --repo andiekobbietks/deep-research-browser-source \
      --repo andiekobbietks/mailops
"""
from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
import urllib.error
import urllib.request

API = "https://api.github.com"


def get_token() -> str:
    for name in ("GITHUB_TOKEN", "GITHUB_PERSONAL_ACCESS_TOKEN", "GH_TOKEN"):
        if os.environ.get(name):
            return os.environ[name]
    try:
        r = subprocess.run(["gh", "auth", "token"], capture_output=True, text=True, timeout=60)
        tok = (r.stdout or "").strip()
        if r.returncode == 0 and tok:
            return tok
    except (OSError, subprocess.SubprocessError):
        pass
    return ""


def api_get(path: str, token: str) -> dict | list:
    req = urllib.request.Request(
        f"{API}{path}",
        headers={
            "Authorization": f"Bearer {token}",
            "Accept": "application/vnd.github+json",
            "X-GitHub-Api-Version": "2022-11-28",
            "User-Agent": "github-mcp-fork-board-audit",
        },
    )
    with urllib.request.urlopen(req, timeout=90) as resp:
        return json.loads(resp.read().decode("utf-8", errors="replace"))


def api_graphql(query: str, variables: dict, token: str) -> dict:
    body = json.dumps({"query": query, "variables": variables}).encode()
    req = urllib.request.Request(
        f"{API}/graphql",
        data=body,
        headers={
            "Authorization": f"Bearer {token}",
            "Content-Type": "application/json",
            "User-Agent": "github-mcp-fork-board-audit",
        },
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=90) as resp:
        out = json.loads(resp.read().decode("utf-8", errors="replace"))
    if out.get("errors"):
        raise RuntimeError(f"GraphQL errors: {out['errors'][:2]}")
    return out["data"]


BOARD_ITEMS_QUERY = """
query($owner: String!, $num: Int!, $cursor: String) {
  user(login: $owner) {
    projectV2(number: $num) {
      items(first: 100, after: $cursor) {
        pageInfo { hasNextPage endCursor }
        nodes {
          ... on ProjectV2Item {
            id
            content {
              ... on Issue { number repository { nameWithOwner } state }
              ... on PullRequest { number repository { nameWithOwner } state }
            }
            fieldValues(first: 20) {
              nodes {
                ... on ProjectV2ItemFieldSingleSelectValue {
                  name
                  field { ... on ProjectV2SingleSelectField { name } }
                }
              }
            }
          }
        }
      }
    }
  }
}
"""


def board_items(owner: str, number: int, token: str) -> dict[tuple[str, int], dict]:
    """Map (repo, number) -> {status, state, is_pr} for one board."""
    found: dict[tuple[str, int], dict] = {}
    cursor: str | None = None
    while True:
        data = api_graphql(BOARD_ITEMS_QUERY, {"owner": owner, "num": number, "cursor": cursor}, token)
        conn = data["user"]["projectV2"]["items"]
        for node in conn.get("nodes", []):
            content = node.get("content") or {}
            repo = (content.get("repository") or {}).get("nameWithOwner")
            num = content.get("number")
            if not repo or not isinstance(num, int):
                continue
            status = None
            for fv in (node.get("fieldValues") or {}).get("nodes", []):
                field = (fv.get("field") or {}).get("name")
                if field == "Status":
                    status = fv.get("name")
            # PullRequest objects also match Issue fragment fields in our query
            # selection order; distinguish later via REST pull_request key.
            found[(repo, num)] = {"status": status, "state": content.get("state")}
        page = conn.get("pageInfo") or {}
        if not page.get("hasNextPage"):
            return found
        cursor = page.get("endCursor")


def repo_items(repo: str, token: str) -> list[dict]:
    items: list[dict] = []
    page = 1
    while page <= 20:
        batch = api_get(f"/repos/{repo}/issues?state=all&per_page=100&page={page}", token)
        if not isinstance(batch, list) or not batch:
            break
        items.extend(batch)
        if len(batch) < 100:
            break
        page += 1
    return items


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--owner", default="andiekobbietks")
    ap.add_argument("--boards", default="3,4,5", help="comma-separated project numbers (user-owned)")
    ap.add_argument("--repo", action="append", required=True, help="owner/name, repeatable")
    args = ap.parse_args()

    token = get_token()
    if not token:
        print("error: no token (set GITHUB_TOKEN/GITHUB_PERSONAL_ACCESS_TOKEN or `gh auth login`)", file=sys.stderr)
        return 2

    boards: dict[int, dict[tuple[str, int], dict]] = {}
    boarded: dict[tuple[str, int], tuple[int, dict]] = {}
    for num in [int(x) for x in args.boards.split(",") if x.strip()]:
        boards[num] = board_items(args.owner, num, token)
        for key, val in boards[num].items():
            boarded[key] = (num, val)
        print(f"board#{num}: {len(boards[num])} items")

    findings = 0
    for repo in args.repo:
        issues = repo_items(repo, token)
        orphans: list[str] = []
        drift: list[str] = []
        standalone: list[str] = []
        for it in issues:
            num = it["number"]
            is_pr = "pull_request" in it
            parent = it.get("parent_issue_url")
            entry = boarded.get((repo, num))
            if entry is None:
                kind = "PR" if is_pr else "issue"
                orphans.append(f"#{num} [{kind}] {it['state']} {it['title'][:70]}")
                continue
            bnum, info = entry
            status = info.get("status")
            state = it["state"]
            if is_pr and it.get("merged_at"):
                state = "closed"  # merged PR = completed, lockstep expects Done
            if (status == "Done") != (state == "closed"):
                drift.append(f"#{num} board#{bnum} Status={status} issue={state} {it['title'][:60]}")
            if not is_pr and not parent and not it["title"].lower().startswith(("[epic]", "epic")):
                standalone.append(f"#{num}")
        print(f"\n== {repo}: issues+prs={len(issues)} orphans={len(orphans)} drift={len(drift)}")
        for line in orphans:
            print(f"  ORPHAN {line}")
        for line in drift:
            print(f"  DRIFT {line}")
        if standalone:
            print(f"  standalone (boarded, no parent): {', '.join(standalone)}")
        findings += len(orphans) + len(drift)

    print(f"\nAUDIT_DONE findings={findings}")
    return 1 if findings else 0


if __name__ == "__main__":
    raise SystemExit(main())
