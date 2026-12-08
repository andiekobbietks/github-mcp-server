# The Convergence: How MCP Tools Learned to Whisper

*A short history of shrinking tool surface — Cloudflare, Anthropic, GitHub,
OpenCode — and where this fork sits in it. Dates and commit references are
measured from public history (September–December 2026 sources as noted);
motives are labelled as recorded vs inferred.*

## Act I — The noisy room (2025)

MCP made it trivial to hand a model tools. Every server arrived with a
catalogue: dozens, then hundreds of operations, each described in full,
injected into context before the user said a word. The model drowned in
options it rarely used — and paid for every unused schema on every turn.

The first people to say this out loud, in public, were at Cloudflare.

## Act II — Cloudflare names it (September 2025)

In September 2025 Kenton Varda and Sunil Pai published
“Code Mode: the better way to use MCP”. Their observation, measured in
production: LLMs are *better at writing code that calls tools than at
calling tools directly*. So invert the flow — convert the tool catalogue
into a typed TypeScript API, give the model two meta-tools (`search` and
`execute`), and let code do the discovering, filtering, paginating and
chaining inside a sandbox. Only the small filtered result returns to
context. In February 2026 Cloudflare extended the same pattern to its
whole API surface: “give agents an entire API in 1000 tokens”.

## Act III — Anthropic measures it (4 November 2025)

Two months later Anthropic published “Code execution with MCP: Building
more efficient agents” — the same diagnosis with research rigour: tool
definitions and raw results exhaust context; representing servers as
typed code files (`getDocument.ts`, `updateRecord.ts`) and letting the
agent write programs against them cuts token traffic dramatically.
Same pressure, same answer, independently formalised.

## Act IV — GitHub consolidates (January 2026)

GitHub's MCP server took a different road to the same destination.
Projects support landed in September–October 2025 (JoannaaKL's
ListProjects, Projects V2 tools, fields/items, add/update/delete). Then,
on **26 January 2026**, Matt Holloway made the design choice explicit:
*default to consolidated actions/projects toolsets* — many operations
behind one tool plus a `method` parameter — and on 4 February 2026 the
old non-consolidated toolsets were removed. Sam Morrow extended the
pattern in March 2026 (`create_project`, `create_iteration_field`
methods) and re-founded tool registration on typed schemas in October
2026 (`feat(inventory): add typed MCP tool registration foundation`).

No code execution, no sandbox — just fewer, fatter tools. The model
chooses among a handful of operations instead of a hundred verbs.

## Act V — OpenCode removes the room (July 2026)

In the OpenCode harness, Aiden Cline (`rekram1-node`, Anomaly) attacked
the third cost: not tokens alone, but **cache busts**. Every dynamic
tool addition churned the prompt schema and invalidated caches; agents
also wasted turns discovering obvious namespaces.

- **3–4 Jul 2026** (#35232, #35361): grouped + deferred tool registration;
  deferred tools exposed through a synthetic `execute` tool.
- **12 Jul 2026** (#36560): `deferred` becomes `codemode`, **default on**
  for MCP tools, with a design spec (`specs/v2/codemode.md`) tracked
  under issue #36196 — “reduce tool-context cache busts”.
- **5 Dec 2026** (#68600): experimental stateful Code Mode REPL —
  scripts that suspend, resume, and hand off between agents.

This is Cloudflare's shape arriving by a different road: search on
demand, execute code, keep schemas out of context until needed.

## Act VI — This fork (December 2026)

This repository is GitHub's server (Act IV architecture) with four
board-building methods added upstream never exposed, measured missing
from `pkg/github/projects.go`:

- `link_project_to_repository` / `unlink_project_from_repository`
- `create_single_select_field` / `update_single_select_field`

It runs inside OpenCode's Code Mode (Act V): the agent searches this
catalogue on demand and executes batched calls — the server's own
`update_project_items` already batches 50 updates per call, which is
the same “let code do the looping” economy Cloudflare described,
one layer down.

## Chronology (measured)

| Date | Who | What |
|---|---|---|
| Sep 2025 | Cloudflare (Varda & Pai) | “Code Mode: the better way to use MCP” — tools become a typed code API |
| 22 Sep–Oct 2025 | GitHub (JoannaaKL) | Projects V2 tools begin (#1113, #1114, #1145, #1152) |
| 4 Nov 2025 | Anthropic | “Code execution with MCP” — measured context savings |
| 26 Jan 2026 | GitHub (Holloway) | Consolidated toolsets become the default; holdback flag added |
| 4 Feb 2026 | GitHub | Non-consolidated toolsets removed |
| Feb 2026 | Cloudflare | Code Mode MCP for its whole API (“entire API in 1000 tokens”) |
| 17 Mar 2026 | GitHub (Morrow) | `create_project` + `create_iteration_field` methods |
| 3–4 Jul 2026 | OpenCode (Cline) | Grouped/deferred registration; deferred tools via `execute` (#35232, #35361) |
| 12 Jul 2026 | OpenCode (Cline) | `codemode` default-on; spec handoff (#36560, issue #36196) |
| Oct 2026 | GitHub (Morrow) | Typed MCP tool registration foundation (#3371) |
| 5 Dec 2026 | OpenCode (Cline) | Stateful Code Mode REPL (#68600) |
| Dec 2026 | This fork | +4 board-building methods; consumed via Code Mode search/execute |

## What convergence does and does not claim

**Measured:** the dates, titles, commits, and mechanisms above.
**Inferred (labelled as such):** that these teams copied each other.
No Cloudflare citation appears in the OpenCode PR bodies or GitHub
consolidation commits searched for this piece; each recorded rationale
is local — token economics, cache busts, schema churn, choice overload.
The honest story is convergent evolution under one constraint: context
is finite, tool surface grows without bound, so every mature harness
eventually hides the catalogue — by consolidation (GitHub), by code
(Cloudflare/Anthropic/OpenCode), or by search-on-demand (all of the
above, now).

The practical moral for tool builders: design for the *chooser*, not
the catalogue. Batch the loops into the server, defer the schemas
until asked, and let code carry the repetitive parts — the model
should spend its tokens deciding, not dialling.
