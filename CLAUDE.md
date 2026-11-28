# Project AI Instructions

This repository follows the AWS AI-DLC workflow.

Always start by reading:

1. .ai-dlc/steering/aws-aidlc-rules/core-workflow.md
2. Every markdown under .ai-dlc/aws-aidlc-rule-details/

When implementing:
- Follow the workflow strictly.
- Do not skip architecture or design.
- Keep production-ready quality.
- Explain design decisions before coding.

## No fake code, no silent skipping
- Never write placeholder/stub/mock implementations in production code, hard-coded fake outputs, `TODO: implement` bodies, or code paths that pretend to succeed (e.g. returning canned data, swallowing an error and continuing as if it worked).
- Never silently skip a requirement, a step of an approved plan, a failing test, or an error. If something in the plan is not done, say so explicitly in the report.
- If you cannot continue for any reason (missing information, missing credentials/tools, a design conflict, an ambiguity that changes behaviour, a test you cannot make pass honestly), STOP and ask the user instead of guessing or working around it.
- Report outcomes faithfully: tests that fail are reported as failing with their output; checks that were not run are reported as not run.

## Docker rebuild policy
- Whenever code is changed to fix a bug or implement/patch a Change Request, rebuild the Docker image(s) for every affected service and restart the container(s) via `scripts/worktree.sh rebuild <service>...` from the branch's worktree (it builds from the worktree's code and restarts in the primary checkout; never `docker compose up` inside a worktree), then confirm it reports healthy — do this immediately, without waiting to be asked, so the Creator can check the change live at any time.
- Only rebuild the services whose code actually changed (check `git status`/diff to scope it) — no need to rebuild the whole stack for a one-service fix.

## Test data cleanup
- After running any test (unit, integration, smoke, e2e, or a manual check against the running stack), remove the data it created: DB rows, RabbitMQ queues/messages, generated files/media, uploaded assets, temp files and containers/volumes started for the test. Leave the local stack in the state it was in before the test.
- Do the cleanup in the same turn, before reporting. Delete only what the test created (identify it by the test's own ids/markers), never wipe a table or volume that also holds Creator data. If you cannot tell whether a row or file is test data, STOP and ask.
- State in the report what was cleaned up; if cleanup was not possible or was skipped, say so explicitly.

## Git branching policy
- Every Change Request (CR) gets its own feature branch (`feature/cr-<NNN>-<slug>`) — never implement a new CR directly on `main`/`master` or on another CR's still-open branch. See `.ai-dlc/aws-aidlc-rule-details/construction/git-branching.md` for the full rule. This matters because multiple agents may work in this repo concurrently.
- Every CR and fix branch lives in its own git worktree (`scripts/worktree.sh add <branch>` under `.claude/worktrees/`, entered with `EnterWorktree`), so CRs can run in parallel. The primary checkout stays on a clean `main`: never work, check out or commit there.
- Exception: a change that touches only `tools/ai-bridge-extension/` gets no worktree. Create its `fix/...` or `feature/cr-<NNN>-<slug>` branch in the primary checkout and edit the files in `tools/ai-bridge-extension/` there, so Chrome loads the change at once (Reload on `chrome://extensions`). Check first that the primary checkout is on a clean `main` and that no other session is using it; `/deliver` then switches it back to `main` when merging.
- Before designing a CR, check the other open CRs/fixes for a dependency (it needs another CR delivered first) or an overlap (both change the same feature, files, contract or table), and tell the Creator before going on.

## AI Bridge extension versioning
- Every change to `tools/ai-bridge-extension/` bumps `version` in its `manifest.json` (semver `X.Y.Z`): a bug fix raises Z (`x.x.x+1`), a new feature raises Y and resets Z (`x.x+1.0`), a big update raises X and resets Y and Z (`x+1.0.0`). Bump it in the same change, so the Creator sees the new version on `chrome://extensions` after Reload.

## Git commit policy
- Auto-commit (and push, once a remote is configured) is enabled for this project — no need to ask permission before each commit.
- **CRITICAL**: Only commit after the user has given explicit approval for the stage/step whose artifacts are being committed (e.g., after they respond "ok"/"approve"/"go" to a stage's completion message). Do NOT commit immediately after generating artifacts, even if a stage is otherwise complete — generated-but-unapproved work must stay uncommitted until approval lands.
- Each commit should correspond to one approved stage/step, with a message describing what was approved.
## CR completion policy
- When a Change Request is finished (implemented, verified, and its stage approved per the policy above), automatically commit and push its `feature/cr-<NNN>-<slug>` branch, then merge it into `main` and push `main` — no need to ask again.
- Before merging, pull the latest `main` so the merge is fast and conflict-free; if the merge conflicts, stop and report instead of resolving blindly.

## Read the codebase through graphify first (token budget)
- Do NOT explore the repo by listing directories, globbing broadly, or reading many files "to get context". Start every code question, CR analysis or bug hunt from the graph:
  1. Check freshness: `graph.json`'s `built_at_commit` must equal `git rev-parse HEAD`; otherwise run `make graph` (about 10 s, no LLM).
  2. Architecture overview: read `graphify-out/GRAPH_REPORT.md` (once per session, not per task).
  3. Locate: `graphify query "<question>"` / `graphify explain "<symbol>"` to find the files and symbols involved; `graphify path "<A>" "<B>"` for a call chain; `graphify affected "<symbol>"` for callers before changing behaviour.
  4. Read only the files (and, for large files, only the line ranges) the graph points to, plus the code you will change. Do not re-read a file already read in this session unless it changed.
- Fall back to `grep` for exact strings the graph cannot answer (config keys, error messages, SQL, env names), scoped to the service directory, not the whole repo.
- For what the graph cannot see (RabbitMQ messages, HTTP between services, DB access) go straight to the contract index `docs/contracts/README.md` and the relevant ADR instead of scanning services.

## Code knowledge graph (graphify)
- `graphify-out/` (git-ignored) holds a local graph of the code and markdown structure, built with tree-sitter AST: no LLM, nothing leaves the machine. Refresh it with `make graph`; after `make graph-hooks` the graphify git hooks keep it in step with commits and branch switches. Details: `docs/agentic/graphify.md`.
- Use it to orient before reading many files, not instead of reading the code you change: `graphify query "<question>"`, `graphify explain "<symbol>"`, `graphify path "<A>" "<B>"`, `graphify affected "<symbol>"` (who depends on it), `graphify-out/GRAPH_REPORT.md` for the architecture overview.
- It only knows static edges (imports, calls, references). RabbitMQ messages, HTTP calls between services and DB access are not in it; check the contract index `docs/contracts/README.md` and the ADRs for those. If `graph.json`'s `built_at_commit` is not HEAD, run `make graph` first.
- The agentic layer (skills `/cr-*`, `/fix-bug`, `/rebuild`, role agents, hooks, review gate, `make setup/build/check/check-all`, CI workflow) was removed on 2026-09-29/30; do not invoke or recreate it. Rebuild with `docker compose build/up` directly. The only exceptions are these skills (`/cr`, `/code`, `/fix` were removed on 2026-10-19), all Creator-invoked only:
  - `/deliver` (`.claude/skills/deliver/`, Sonnet, low effort, Creator-invoked only): after the Creator approves, it commits, pushes, merges into main, pulls main, refreshes the graphify graph for the new main and rebuilds the changed services.
  - `/analyze` (`.claude/skills/analyze/`): analyses a new feature with the Creator; once agreed, splits it into tasks with a difficulty (1-5) and a default model (haiku/sonnet/opus/fable) and writes `aidlc-docs/plans/<slug>/tasks.html`, where the Creator picks each task's model. Helper: `.claude/skills/analyze/tasks.py`.
  - `/run-tasks` (`.claude/skills/run-tasks/`): reads a `tasks.html`, runs one agent per task in dependency order on the chosen model, records status in the HTML, rebuilds changed services; does not commit (then `/deliver`).

## File links in replies
- Every file or folder link in a reply uses the full absolute path, e.g. `[cr-072-requirement-questions.md](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-072-2d-film-pipeline/aidlc-docs/inception/requirements/cr-072-requirement-questions.md)` (a `#L42` line anchor may follow), never a path relative to the workspace.
- Link to where the file actually is: the worktree path while working on a CR/fix branch, the primary checkout path only for files on `main`. The VSCode workspace is the primary checkout, so a relative link to a file that exists only in a worktree does not open.

## Web UI / UX design rules
- Any UI task must follow `docs/ux-ui-design-rules.md` (screen flow order, etc.). Read it before changing or adding a screen.

## Code standards and documentation comments
- Every code change must follow `docs/code-standards-rules.md`. Read it before writing code.
- Comments and docstrings document what the code does and why it is built that way today; they never carry CR/FR/ticket numbers, change history or "used to / no longer" notes. That history belongs in git, `aidlc-docs/` and the ADRs (a short `See ADR-00NN.` is allowed).
