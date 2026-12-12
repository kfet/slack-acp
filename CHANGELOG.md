# Changelog

All notable changes to this project will be documented in this file.

## [Unreleased]

## [0.22.0] - 2026-12-11

### Added
- ACP `session/set_title`: each agent session is titled after its Slack thread (`#channel: thread root`, truncated) when it opens and when a branch forks it. Skipped when the agent lacks `sessionCapabilities.title`; a failure is logged, never fails a turn. acp-kit v0.55.0.

## [0.21.2] - 2026-12-07

### Fixed
- Two new threads in one channel starting at once (e.g. catch-up after a disconnect) could fail one of them with "mkdir thread cwd: mkdirat threads/<channel>: file exists" — `os.Root.MkdirAll` races on a missing parent. The create now retries. This was the cause of the v0.21.0 / v0.21.1 release-build failures. acp-kit v0.54.2 has the same fix for its state dirs.

## [0.21.1] - 2026-12-07

### Fixed
- Test: `TestCatchUpOneTurnPerThread` failed once in CI (the v0.21.0 release build). Its fake agent now gives each session its own id, as a real agent does, and the test logs debug output so a recurrence shows the cause.

## [0.21.0] - 2026-12-07

### Changed
- acp-kit v0.50.0 → v0.54.1; `github.com/coder/acp-go-sdk` v0.13.5 → v0.20.0. `_meta` is now raw JSON (`acp.Meta`); the status-line parser gets it through a small adapter.
- Login (kit v0.52.4–v0.53.0): the relay now gives the command broker an out-of-band poster, so a login that finishes in the background (device code, a browser on the agent host) is announced in the thread ("Signed in to …"). Whether a message during a pending login is a paste is decided by the agent (`_meta.auth.classify`), not the relay.

### Added
- Login preflight: before a thread gets a new agent session, the relay asks the agent (ACP `auth/status`) whether anyone is signed in. If not, it replies with the login offer instead of creating a session and failing the prompt. Checked at session creation only, not per message, and never on an ambient turn that may stay silent. Agents without `auth/status` are unaffected.
- `!status` shows a "signed in" line when the agent supports `auth/status`.
- Agent notices — acp-kit's provider-retry / compaction notices and stable ACP session notices — are shown as a second italic line under the "Thinking…" placeholder. They never enter the answer. Before, the turn-liveness wrapper hid the sink's notice handler, so every notice was dropped (fixed in acp-kit v0.54.1).

### Not adopted
- kit v0.51.0–v0.52.0 `schedule` budget changes: this relay has no scheduler (`!schedule` is not wired).

## [0.20.2] - 2026-11-12

### Changed
- acp-kit v0.50.0; interject now logs a steer the agent refuses (before, the fallback to cancel-and-reprompt was silent).

## [0.20.1] - 2026-11-12

### Changed
- acp-kit v0.49.0 `interject`: verdicts are answer / inform / stop. On fir ≥ 1.53 answer-only is recorded out of the model's view and inform steers the running turn (optional fork note) without cancelling it; other agents keep the next-prompt digest and supersede on inform. The queue verdict is gone.

## [0.20.0] - 2026-11-11

### Added

- `interject: {enabled, min_conf}` (opt-in, default off; acp-kit v0.48.0): a message arriving while the thread's turn runs is answered at once by a fork of the session, posted with a `(quick reply · …)` tag. The fork decides the main turn's fate — continue, queue the message for its next prompt, steer it (the old supersede), or stop it. Side Q&A is handed to the next main prompt. Commands, attachments, unaddressed ambient replies, a fork failure or an agent without `session/fork` keep the old supersede behaviour.

### Fixed

- The ambient `last_ts` checkpoint never moves backwards, so a turn that finishes after a newer message was handled no longer makes backfill replay it.

## [0.19.0] - 2026-11-11

### Added

- MCP files tools on the relay-hosted `slack` server (acp-kit v0.45.0): `send_file` into the session's own thread — inline, or for large files a pre-signed `files.getUploadURLExternal` target the agent's client uploads to directly, finished with `files.completeUploadExternal`; and `list_attachments` / `fetch_attachment` through a one-shot relay download proxy (`files_listen`, `files_public_base_url`). New `max_send_file_bytes`. See `docs/files.md`.

## [0.18.0] - 2026-10-29

### Added

- `session_scope`: `thread` (default) or `thread_user` — one agent session per (thread, sender); replies @-mention the user they answer and a message supersedes only its sender's turn.
- `cwd_mode`: `local` (default) or `agent` — the agent gets the placeholder cwd `/slack-acp/agent-chooses-cwd` and picks the real one; sessions resume from a recorded id; login commands are no longer owner-only (ACP `authenticate` carries no origin, so any allowed user can change the agent's login); the relay's `slack` MCP server is not offered in this mode.
- Every session call (new/resume/load/fork/prompt) carries the triggering message as `dev.acp-kit.origin/v1` `_meta` (acp-kit v0.38.0).

### Removed

- The ambient-mode `[name]` prefix on prompt text: the sender travels only in the origin `_meta`, so an agent that ignores it no longer knows who is speaking in a shared thread.

## [0.17.1] - 2026-10-29

### Changed

- Docs: README sections on `owner_user_ids` and catch-up; `docs/config.example.json` shows `catchup_max_age_seconds`; the bundled deploy skill covers the v0.15–v0.17 rollout (`files:read`/`files:write` + reinstall, owner gate, catch-up, post-deploy checks).

## [0.17.0] - 2026-10-28

### Added

- Catch-up: on every Socket Mode connect (startup and each reconnect) the relay reads `conversations.history` / `conversations.replies` forward from a per-conversation checkpoint (`<state_dir>/catchup.json`) and answers what it missed — mentions, DMs, ambient thread replies — exactly once, through the same gates as live events, one collapsed turn per thread, at most 4 at once. Live events arriving during a run are held and deduplicated against the checkpoints. First run, and any channel the bot joins later, start at "now", so nothing old replays. Messages older than `catchup_max_age_seconds` (default 24h, 0 = off) get a one-line notice instead of an answer. 429s are waited out per `Retry-After`; each run logs its API calls, 429s and wait. Relay commands typed during the outage are not run late. See `docs/catch-up.md`.
- Journal: `catch_up` field, reasons `catch_up_seen`, `catch_up_command` and `catch_up_too_old`.
- `slack-acp verify --outage-stop-cmd … --outage-start-cmd …`: checks `catch_up_mention_answered` and `catch_up_command_skipped`.

## [0.16.0] - 2026-10-28

### Added
- Attachments in and out. Files shared with a message are downloaded with the bot token into `<thread cwd>/inbox/<ts>/` (per-file cap `max_attachment_bytes`, default 20 MiB; at most 10 per message) and passed to the agent as ACP `resource_link` blocks. Files the agent leaves in `<thread cwd>/outbox/` are uploaded into the thread at turn end (files.uploadV2) and moved to `outbox/.sent/` (on success, abstain and error turns; a superseded turn leaves them to its successor). The bot token is only ever sent to HTTPS file URLs on `slack.com` / `slack-gov.com` and the download client never follows redirects. Ingest journal records carry a `files` count. Needs the new `files:read` and `files:write` bot scopes — reinstall the app.
- `slack-acp verify` check `dm_file_share`: uploads a file into the DM as the human and asserts the `file_share` message is admitted, journalled with its files, and answered. Needs `files:read` + `files:write` on the user token.

### Changed
- acp-kit v0.37.1.

## [0.15.0] - 2026-10-28

### Added

- `owner_user_ids` config: operator commands (`!fir`, `!run`, `!skills`, `!update`, `!login` and the rest of the login family, `!logout`) run only for owners; others get a short "owner-only" refusal and the message never reaches the agent. Fails closed — with no owners configured nobody may run them, so set it to keep using `!login`. While an owner's login waits for its redirect URL, a non-owner's message in that thread goes to the agent instead of completing it.
- Journal reason `owner_only` for a refused operator command, and a `slack-acp verify` check (`owner_gate_refused`) that DMs `!update --check` as the test user and expects the refusal.

## [0.14.0] - 2026-10-06

### Changed

- Branches fork the origin session at the turn that contains the branch message instead of at its leaf. Each turn's agent leaf id (acp-kit v0.33.0 `PromptTurn`, fir ≥ 1.28.0 `_meta.leafId`) is recorded in the thread's `turns.json`, keyed by the Slack ts of the turn's prompt and reply; a message between turns maps to the earlier turn. Unknown turns, or a failed fork at that leaf, still fork at the leaf.

## [0.13.0] - 2026-10-06

### Added

- Branching: continue a conversation in a new thread. `!branch <text>`, a :fork_and_knife: reaction on a message, or the agent's new `branch` MCP tool (up to 10 tasks of `{seed, title, from_msg}`) posts a new top-level message in the same channel linking back to the branch point, and links the new thread from the origin thread. The new thread's session forks the origin's agent session (ACP `session/fork`, acp-kit v0.32.0) into the new thread's cwd; if the agent cannot fork, the relay logs it and starts a fresh session.
- `history` MCP tool: read this thread, or with `origin=true` the thread it was branched out of, up to the branch point.
- `slack-acp verify` check `branch_reaction`.

### Changed

- The Slack app manifest adds the `reactions:read` bot scope, the `reaction_added` event and the `reactions:write` user scope (for `verify`). **Reinstall the app** for :fork_and_knife: branching. `slack-acp init` now reminds you.
- The system prompt lists the relay commands and the `history` / `branch` tools.
- `slack_read_thread` returns the newest `limit` messages of a thread instead of its first page.
- The ingest journal records relay commands with reason `command` instead of `prompt`.

## [0.12.0] - 2026-10-02

### Added

- `scripts/converge.sh`: the fleet deploy path. Reads the private fleet registry (`$FLEET_BOTS_DIR`, entries with `"relay": "slack-acp"`), deep-merges `distro.json` <- the bot file, and converges the host to `dist.lock`: checksum-verified release download with an atomic temp+rename binary swap (no ETXTBSY, no stop-before-copy), `config.json`, and a systemd user unit or launchd plist rendered byte-for-byte as `install-service` writes it; then restarts and waits for Socket Mode to connect. `--tot` resolves the newest release that satisfies every bot's `require` into `dist.lock`.
- `scripts/check-no-leak.sh` runs in `make all`: fails if any identifier from the fleet registry (names, hosts, Slack user/bot/app/team/channel ids, ...) is tracked. Skipped where there is no registry.

### Changed

- Socket Mode connect and disconnect are logged at info level (`slack: connected (Socket Mode)`), not only under `SLACK_ACP_DEBUG`.
- Docs, tests and the bundled deploy/release/update skills use synthetic names and ids only.

### Removed

- `make deploy` (scp of a local build). Fleet hosts are converged from published releases; one-off hosts use `install.sh` or `slack-acp update`.

## [0.11.1] - 2026-10-01

### Changed

- Bump `acp-kit` to v0.30.0 (v0.29.0: `!upgrade` alias, `!restart`; v0.30.0: no panics in production code, updater survives Homebrew deleting the agent dir, convo nil-outcome crash fixed).

## [0.11.0] - 2026-09-30

### Added

- `!model` resolves fuzzy queries (acp-kit v0.28.0 `command.ResolveModel`): `!model anth/opus55` switches to `anthropic/claude-opus-5-5` and the reply echoes the full id; an ambiguous query lists the candidates instead of guessing. `!m` is an alias for `!model` (`!me`/`!msg` are not). Relay commands are debug-logged with their outcome line, so the query and resolved id are recorded.

## [0.10.1] - 2026-09-28

### Fixed

- The status footer and `!status` name the model of the thread's own session. A thread with no `!model` choice showed the agent's process-wide current model — the model of whichever thread's session was opened last. Uses acp-kit v0.27.0 (`convo.ModelReporter`, `AgentProc.CurrentModel`); falls back to the old value only when the session's model is unknown.

## [0.10.0] - 2026-09-24

### Added

- **Relay chat commands.** `!help`, `!status`, `!model [filter|id]`, `!new`,
  `!stop`, `!login` and the passthrough agent commands (`!reload` → `/reload`,
  …) are now answered by the relay itself through acp-kit v0.24.0's shared
  `convo` core — the same code poe-acp and zulip-acp run. They used to reach
  the agent as an ordinary prompt, so a broken model could not be switched
  away from; now they work whatever state the model is in. `!model <id>` is
  sticky per thread and applied at the start of the next turn; `!new` starts
  a genuinely fresh session (it does not resume the one it discarded).

## [0.9.0] - 2026-09-19

### Added

- **Agent Slack access via a relay-hosted MCP server** (`internal/slackmcp`).
  The spawned ACP agent can now read other threads and channels, list the
  bot's channels, and — opt-in — post as the bot, *without ever seeing a
  Slack token*. Every call is made by the relay with its own client, checked
  against `allowed_channel_ids`, rate-capped, and logged with the calling
  session key. New config key `agent_slack_access` (`off` | `read` |
  `read_write`, default `read`) plus `agent_posts_per_minute` (default 10).
  Transport is `acp-kit/mcphost`, the same machinery behind poe-acp's `poe`
  server; the relay re-execs itself as the stdio redirector via a new
  `mcp-serve` subcommand. See
  [`docs/agent-slack-access.md`](docs/agent-slack-access.md).
- **`slack_search` MCP tool** — a *bounded local fanout*, not Slack search.
  The relay pulls one `conversations.history` page from each channel the
  session may read (exactly `allowed_channel_ids`, never wider), inside a
  day window (default 7, max 30), and matches the substring itself; it calls
  no `search.*` method and adds no scope. Optional `include_threads` also
  scans thread replies. Every channel scanned and thread fetched spends one
  token from the shared 60/min read budget, and every bound hit — match
  limit, budget exhaustion, channel cap, thread cap — comes back as
  `truncated` plus a `note`, never a silently short answer.
- `BACKLOG.md`, recording the user-token (`xoxp-`) real-search variant and
  the allowlist-on-results requirement that blocks it.
- **`channels:read` and `groups:read` bot scopes** in the app manifest, needed
  by `slack_list_channels`. **Existing installs must reinstall the app** for
  the new scopes to take effect.

## [0.8.2] - 2026-09-18

### Changed

- acp-kit v0.19.1: the `schedule` loopback tool now tells the agent when to
  reach for it. A turn ends when the agent stops writing, and nothing wakes it
  again by itself, so an intention stated in prose never runs. The tool
  description now instructs the agent to schedule the wake-up in the same turn
  it forms the intention — returning to a task, checking a subagent or a job it
  started — and to say what to verify in the prompt text.

## [0.8.1] - 2026-09-15

### Changed

- **The fleet sweep moved out of poe-acp; the skills follow it.** Closing
  a deploy is now `~/sync/shared/fleet/fleet.sh status`, which runs from
  any host and belongs to no single relay repo — instead of a path into a
  sibling clone that had to exist beside this one. The "bump
  `poe-acp/dist.lock .relays[slack-acp]` after releasing" step is gone: the
  sweep takes this relay's wanted version from its latest git tag, so
  cutting the tag IS the declaration.

## [0.8.0] - 2026-09-15

### Added

- **The bundled deploy, release and update skills now end at the
  converged fleet, not at one host.** Each gains a "Finish on the
  FLEET" step pointing at `poe-acp/scripts/converge.sh status`, the
  read-only sweep that reports every relay instance's running version,
  so a deploy is not considered done because a single box was updated.
  Both traps that produced false "all clear" readings are written down:
  a zsh glob over `~/.local/bin/*-acp` aborts when nothing matches, so
  empty output reads as "not installed" rather than an error; and a repo
  can have two live clones, so `git fetch origin` and an ahead/behind
  check must precede any release. This instance is registered as a
  TRACKED entry in poe-acp's `bots/`, meaning its drift is reported by
  that sweep while its deploys stay here. After releasing, bump
  `poe-acp/dist.lock` `.relays["slack-acp"]`.

### Fixed

- `slack_list_channels` and `slack_search` no longer reach **direct
  messages** when no `allowed_channel_ids` is configured. The bot holds a
  1:1 DM with everyone who has ever messaged it, so "wherever the bot
  already is" let one person's prompt surface another person's private
  conversation with the bot. `D…` ids are now refused unless an operator
  names one explicitly.
- The startup model probe now runs **after** the MCP listener is open.
  `ProbeModels` creates a real ACP session, and every `session/new`
  carries the MCP server config — so the agent spawned `slack-acp
  mcp-serve` against a socket that did not exist yet, and an agent that
  waits for its MCP servers (`fir --mode acp --wait-mcp`) blocked on one
  that was a statement away from existing.
- A channel listing longer than one `users.conversations` page is now
  reported as `truncated` instead of silently shortening both
  `slack_list_channels` and the `slack_search` fanout.
- A thread whose replies cannot be read (archived, deleted, permissions)
  no longer aborts the whole `slack_search` and discards every match
  already found; it is skipped and reported like any other bound.
- `slack_post` refuses a body that strips to nothing (text that was
  entirely `@channel` / `@here` pings) *before* charging the rate cap,
  rather than spending a post on a call Slack would reject as `no_text`.

## [0.7.0] - 2026-09-09

### Changed

- **A turn is now bounded by PROGRESS, not wall-clock.** The per-turn
  bound was a fixed 10-minute `context.WithTimeout` that nothing reset,
  so it punished exactly the turns working hardest: the sibling relay
  killed a turn at 10m00s while its agent was mid-tool-call, and the
  tool went on running for another minute afterwards. The bound is now
  acp-kit's `client.TurnLiveness`: a **no-progress window** reset by
  agent output and by every `tool_call` / `tool_call_update`, so a
  legitimately long-running tool is never cut, while a genuinely wedged
  agent still is.

- A cut turn now says which cut it was — "no output and no tool activity
  from the agent for 2m0s — it looks wedged", a named ceiling, or
  "superseded by your next message" — instead of a bare `_error: …_`.
  Whatever the agent had already streamed is preserved.

- **Cancelling a turn now actually reaches the agent.** Via acp-kit
  v0.16.2: abandoning the `session/prompt` request only stopped the
  relay waiting, so on every timeout path the agent ran on. A
  `session/cancel` is now sent whenever the prompt context is cancelled,
  not only on a superseding message.

### Added

- `no_progress_timeout_seconds` (default 120): the no-progress window.
- `prompt_timeout_seconds` (default off): an OPT-IN absolute ceiling on
  one turn, enforced regardless of progress. Unset means no ceiling —
  while the agent makes progress the turn runs as long as it needs.
  Setting it logs a one-line startup note naming both bounds in effect.
  Neither key existed before; the old 10-minute cap was not configurable.

## [0.6.2] - 2026-09-07

### Security

- **`install.sh` no longer accepts a `VERSION` that walks out of the repo.**
  Bumped [distkit](https://github.com/kfet/distkit) to v0.1.10 and regenerated
  `install.sh`. The release tag was pasted into two URL paths with no
  validation, so `VERSION=../../other/repo/releases/download/v1` fetched and
  installed **another project's binary** — and because `checksums.txt` came
  from that same traversed location, it verified against itself and printed
  `checksum ok`. `VERSION` is now checked against a release-tag charset before
  anything is downloaded, and rejected with a clear message. The tag must
  also start with an alphanumeric, so a bare `..` — no slash, but still "up
  one" to any URL normaliser — cannot turn the API's `/releases/tags/<tag>`
  into the releases *list* endpoint and resolve a release nobody asked for.
  Relatedly, the anonymous `latest` redirect now captures everything after
  `/releases/tag/` instead of the last path segment, so a slashed tag stays
  whole and is rejected rather than being silently truncated to a *different*
  real tag.

### Fixed

- **`slack-acp update` no longer spends GitHub API quota when anonymous.**
  v0.6.1 fixed only the shell half; the Go update path still hit the REST API,
  so on a NAT'd fleet (60 requests/hour *per IP*) it failed with a 403 that
  reads like a permissions error on a public repo. A pinned tag now needs no
  lookup, `latest` comes from the `releases/latest` redirect, and assets are
  named under `/releases/download/<tag>/`. Checksums are still verified and
  the private-repo token path is unchanged.
- **`slack-acp update` no longer overwrites a hand-built or hand-deployed
  binary.** `make deploy` stamps `<version>-dev+<sha>[.dirty]`, which slipped
  past distkit's dev-build guard because the `-dev` was mid-string — so
  `update` would rename a release binary over a working-tree build, exactly
  what the guard exists to prevent. Fixed upstream in distkit v0.1.9 (build
  metadata is stripped before the check). The rollback path off a deployed
  build is now explicit rather than accidental: `slack-acp update -version
  vX.Y.Z` names one release and gets past the guard, and the refusal message
  says so. Prerelease tags (`-rc1`, `-beta.2`) are real releases and still
  update.

## [0.6.1] - 2026-09-07

### Fixed

- **`curl -fsSL … /install.sh | sh` no longer fails on a shared IP address.**
  Bumped [distkit](https://github.com/kfet/distkit) to v0.1.4 and regenerated
  `install.sh`. Resolving `latest` went through the GitHub REST API even with
  no token, and the unauthenticated limit is 60 requests/hour *per IP*, so a
  NAT'd fleet, a CI runner or a shared office link exhausts it between hosts
  and every later install aborts with curl's bare `error: 22`. Anonymous
  installs now resolve `latest` through the `releases/latest` redirect, which
  costs no API quota; the API remains the fallback when the redirect yields no
  tag, and the token path for private repos is unchanged. Also picked up: a
  spent rate limit is no longer misreported as a permissions failure, HTTP
  failures explain themselves instead of exiting with `error: 22`, and
  `installsh.Write` chmods `+x` when overwriting a non-executable file.

## [0.6.0] - 2026-09-07

### Added

- **`slack-acp update` — self-update, backed by
  [distkit](https://github.com/kfet/distkit).** Downloads the latest (or a
  pinned) release from GitHub, verifies its sha256 against `checksums.txt`,
  and swaps the running binary with an ETXTBSY-safe atomic rename. A Homebrew
  install is upgraded through `brew upgrade kfet/ai/slack-acp` instead of
  being overwritten (a keg swap would be reverted by the next `brew upgrade`),
  and an install this process does not own — a package-manager prefix, or a
  directory owned by another user — is refused up front with the command to
  use instead. Flags: `-check` (report only; exit 3 when an update exists, so
  a timer can act on it), `-version <tag>`, `-repo <owner/name>`,
  `-restart-cmd <sh>`. Without `-restart-cmd` it prints the recycle hint
  (`systemctl --user restart slack-acp`) — a swapped binary is inert until the
  service re-execs. The hint is platform-aware and comes from
  `internal/installsvc`, which owns the unit it has to match: on macOS it is
  `launchctl kickstart -k gui/$UID/dev.<user>.slack-acp`. It is a restart, not
  a reload, on both — the unit has no `ExecReload` and the process has no
  SIGHUP handler.

### Changed

- **`install.sh` is now generated from the canonical distkit template**
  (`install.sh.json` + `make install.sh`), replacing the hand-written script.
  Everything the old one did is preserved; it additionally supports
  `GITHUB_TOKEN` (private repos and API rate limits), the `PREFIX` alias for
  `BIN_DIR`, `REPO`/`GITHUB_API`/`GITHUB_HOST` overrides, `wget` with headers,
  the `armv8l` 32-bit ARM spelling, and installs via a sibling temp file +
  `mv -f` inside `BIN_DIR` so replacing a running copy is atomic and never
  crosses a filesystem. `make check-installsh` (dev-only, part of `make all`
  and CI) fails the build when the checked-in copy drifts from the template.

## [0.5.0] - 2026-09-04

### Changed

- **The status line is now an italic footer under the answer, not a header
  above it, and it names the model.** Previously the
  `dev.acp-kit.status-line/v1` line (`> _mood • plan_`) was prepended to the
  first user-visible chunk. Mood and plan are agent-supplied and normally
  arrive *mid-turn*, so a line rendered at the first chunk showed whatever was
  known before the agent had started thinking — usually nothing. Rendered at
  the end of the turn it carries the latest snapshot:

      …the agent's reply ends here…

      _🏛️ opus-4.5 • steady • 2/5_

  The model identity is new: the provider emoji and a short display name
  derived from the effective model id (`anthropic/claude-opus-4-5-20251001` →
  `opus-4.5`) render as one space-joined segment. The live "Thinking…"
  indicator keeps its blockquote form and now shows the model too.

  The footer is emitted exactly once, as the last thing in the message body,
  and only on turns that produced user-visible content. Error turns are not
  signed. On this surface that placement is load-bearing: the relay streams by
  *editing* one Slack message, re-posting the whole accumulated buffer on every
  `chat.update`, so the footer rides in `PostStreamer.Close`'s suffix — text
  outside that buffer is erased by the next edit, and text appended mid-turn
  would be stranded above later chunks.

- `acp-kit` bumped v0.4.0 → v0.10.0 for `statusline.Status.Model` and
  `statusline.ShortModelName`. The intervening releases were additive; the one
  behavioural change is `statusline.Segments` folding the provider emoji and
  model name into a single segment.

- The sink's `SetProviderEmoji(emoji)` widened to `SetModelInfo(emoji, model)`
  rather than gaining a second one-way setter, so the two halves of the model
  identity can never be set out of step. `maybePrependHeader` is gone, split
  into an honest `noteFirstChunk` (the load-bearing spinner hand-off it also
  performed) and `maybeAppendFooter`.

## [0.4.3] - 2026-08-31

### Changed

- Release: the Homebrew tap is now pushed over ssh with a write deploy key
  unique to slack-acp, instead of the shared `HOMEBREW_TAP_TOKEN` PAT. Deploy keys
  are repo-scoped and never expire; fine-grained PATs are account-wide and
  cap at a year, so they break silently mid-release. The tap push is now
  skipped, not failed, when `HOMEBREW_TAP_SSH_KEY` is unset.

## [0.4.2] - 2026-08-07

### Added

- **`slack-acp verify` — a self-verification harness.** One command, no
  interactive input, that drives real messages through real Slack and reports
  PASS/FAIL/SKIP for each inbound path: DM, `app_mention` in a public channel,
  `app_mention` in a private channel, an un-mentioned ambient reply in a known
  thread, an ambient reply in an unknown thread (must be dropped), a
  bot-authored echo (must be dropped), an @-mention introduced by *editing* a
  message (must be dropped), and the self-drive hatch. Human-authored checks
  post with a Slack **user token** (`xoxp-`), because a message authored by a
  person is the only thing that can exercise the `app_mention` guard, which
  refuses every message the relay itself could have produced (see *Changed*
  below for how that guard is now split). No test-only ingest affordance was
  added; without a user token the affected checks report SKIP
  rather than a quiet pass. Each check asserts on **both** the ingest journal
  and the actual Slack thread, and deletes its own messages afterwards. Setup
  and rationale: [docs/self-verification.md](docs/self-verification.md).
- **Ingest-decision journal.** Every inbound Slack event now emits a stable
  JSONL record (`SLACK-ACP-INGEST {…}`) at normal log level saying what the
  relay decided and why — `deliver`/`run`/`drop` plus a reason from a fixed
  vocabulary. `journalctl --user -u slack-acp | grep SLACK-ACP-INGEST` answers
  "why didn't the bot reply?" without enabling debug mode and re-provoking the
  problem. Message text is deliberately not recorded, so the journal cannot
  spill conversation content into journald.
- `slack-acp verify` gained an `edited_mention_dropped` check: an @-mention
  introduced by *editing* a message must be refused. That guard had been
  asserted only against our own belief about what Slack delivers; it is now
  pinned against real Slack.
- The Slack app manifest declares the `chat:write` **user** scope required by
  `slack-acp verify`. Operators must reinstall the app for it to take effect.

### Changed

- **The ingest author guard is now precise instead of blunt.** Slack stamps the
  posting app's `bot_id` onto *every* API message — including a
  `chat.postMessage` sent with a user (`xoxp-`) token on behalf of a real
  person — so `bot_id` means "sent through an app", not "sent by a robot".
  Treating the two as identical is what made the `app_mention` path impossible
  to exercise automatically. The guard now separates two clauses: **self
  authorship** (no author, our own bot user, or an edit) is refused
  unconditionally with no override, which is what makes a reply → trigger →
  reply loop structurally impossible; and the `bot_id` **proxy**, which may be
  narrowed for explicitly named user ids via the new `human_author_user_ids`
  config field. Empty (the default) is byte-for-byte the previous behaviour;
  a non-empty list logs a loud startup warning. Listing the relay's own bot
  user id cannot open the self-loop — the unconditional clause is evaluated
  first. Reclassification additionally requires that **our own app** posted the
  message (`app_id`, read from the raw Socket Mode envelope since slack-go does
  not surface it; our own app id is learned at startup via `bots.info`, and if
  that lookup fails the reclassification is inert) and is bounded by a token
  bucket, `human_author_per_minute`, default 30 (one token per *message*, not
  per delivered envelope — Slack sends a tagged message twice). Drops are journalled as
  `bot_authored`, `api_authored`, `foreign_app` or `human_author_rate_cap` so
  they are distinguishable at a glance.
- The self-drive hatch's token bucket moved to `internal/ratelimit` and is now
  shared with the human-author cap, so the second backstop cannot drift into a
  subtly weaker copy of the first.

### Security

- **`SLACK_USER_TOKEN` is now scrubbed from the spawned agent's environment.**
  `slack-acp verify` needs a Slack user token and the deployment carries it in
  the same env file the supervisor exports, so it reached the relay's
  environment and was inherited by the agent. Combined with
  `human_author_user_ids` that was a live loop vector as well as a leak: a
  message posted with that token, through this app, on behalf of a named human
  is deliberately reclassified as human-authored, so an agent holding it could
  post as that human and summon itself. Also fixed alongside: empty token
  values are no longer declared as secrets to scrub — tokens usually arrive via
  the environment, so the config fields are routinely empty, and an empty
  string is a substring of every value in the environment.
- A self-authorship refusal now also runs in the handler, *before* the
  `allowed_user_ids` check, as defence in depth: the relay must never act on
  its own message regardless of which ingest path delivered it.

### Fixed

- **Channel @-mentions are no longer dropped.** `slackproto` strips the
  `<@BOT>` tag out of `Text` on the `app_mention` path, so the handler's
  attempt to re-derive "was this a mention?" from `Text` was always false. A
  genuine channel @-mention was therefore classified as an ambient reply and
  dropped whenever the thread was not already known — the bot was unreachable
  in channels (DMs were unaffected). The mention is now carried across the
  boundary as an explicit `Event.IsMention` flag.
- **An @-mention is never answered with silence under ambient mode.** Abstain
  eligibility was gated on `ambient && silent_sentinel != ""` alone, which made
  *every* turn abstainable — including direct @-mentions and DMs, contradicting
  the documented "ambient-only" rule. Combined with the stripped mention above,
  the agent had no evidence it was being addressed and could answer a direct
  summon with the silent sentinel, posting nothing at all. Addressed turns (DM,
  @-mention, self-drive) now bypass abstain entirely.

## [0.4.1] - 2026-08-02

### Security

- **`SLACK_USER_TOKEN` is now scrubbed from the spawned agent's environment.**
  `slack-acp verify` needs a Slack user token and the deployment carries it in
  the same env file the supervisor exports, so it reached the relay's
  environment and was inherited by the agent. Combined with
  `human_author_user_ids` that was a live loop vector as well as a leak: a
  message posted with that token, through this app, on behalf of a named human
  is deliberately reclassified as human-authored, so an agent holding it could
  post as that human and summon itself. Also fixed alongside: empty token
  values are no longer declared as secrets to scrub — tokens usually arrive via
  the environment, so the config fields are routinely empty, and an empty
  string is a substring of every value in the environment.
- A self-authorship refusal now also runs in the handler, *before* the
  `allowed_user_ids` check, as defence in depth: the relay must never act on
  its own message regardless of which ingest path delivered it.

### Fixed

- **`make publish` can no longer half-land a release**: the push is now atomic
  (`git push --atomic origin main $(RELEASE_TAG)`) so the branch and tag land
  together or not at all, and a preflight runs first — `git fetch origin`, then
  a loud abort if `origin/main` has moved ahead of local `main`, if the tag
  already exists on origin, or if origin already carries a higher version tag.
  Previously a concurrent release could push the tag while `main` was rejected
  non-fast-forward, orphaning the tag on an unreachable commit. The preflight
  never auto-rebases: a release commit rebased onto a newer release carries a
  stale version number, so it aborts and tells you to re-cut instead.

## [0.4.0] - 2026-08-02

### Changed

- The credential scrub is now delegated to acp-kit (v0.4.0). The local
  `ScrubbedEnv` implementation is gone; `Config.AgentClientConfig` instead
  declares the Slack credentials on the agent's `client.Config` via
  `SecretEnvNames` (the `SLACK_BOT_TOKEN` / `SLACK_APP_TOKEN` names) and
  `Secrets` (the live token values), and `client.Start` applies the scrub
  internally — including materialising and filtering `os.Environ()` when `Env`
  is nil, closing the nil-Env footgun at the root. `AgentClientConfig` remains
  in `internal/config` (not `cmd/slack-acp/main.go`, which `.covignore`
  excludes) so the assembly stays under the 100% gate; its tests now pin that
  the config *declares* the right secrets rather than that the `Env` slice was
  pre-filtered. No behaviour change — the agent gets exactly the same
  environment, minus the two Slack tokens and nothing else.

## [0.3.0] - 2026-07-30

### Added

- Self-drive escape hatch (`self_drive_sentinel`, `self_drive_per_minute`),
  **off by default and intended for testing only**. Lets an operator drive the
  round trip using the same bot token the relay posts with: a bot-authored
  channel message whose text *begins* with the configured sentinel is accepted
  with the sentinel stripped. Prefix-anchored (not substring) because the
  realistic loop is the agent echoing its trigger back mid-reply. Guarded by an
  outbound scrub of every posted message, a bounded ring of self-posted `ts`
  values, a 4/min token bucket, and the unchanged channel allowlist — the hatch
  bypasses the *user* gate only. Every acceptance is logged loudly.

### Changed

- Quieter Slack surface, mirroring poe-acp. `Plan` session updates are now
  suppressed entirely (fir emits them frequently on multi-step tasks; rendering
  the `*Plan:*` block inline stacked noise into the answer). Agent thought
  chunks can be suppressed via the new `hide_thinking` config key (default
  `false`, thoughts still shown as italic one-liners). Tool calls remain
  suppressed as before.

### Security

- **`SLACK_USER_TOKEN` is now scrubbed from the spawned agent's environment.**
  `slack-acp verify` needs a Slack user token and the deployment carries it in
  the same env file the supervisor exports, so it reached the relay's
  environment and was inherited by the agent. Combined with
  `human_author_user_ids` that was a live loop vector as well as a leak: a
  message posted with that token, through this app, on behalf of a named human
  is deliberately reclassified as human-authored, so an agent holding it could
  post as that human and summon itself. Also fixed alongside: empty token
  values are no longer declared as secrets to scrub — tokens usually arrive via
  the environment, so the config fields are routinely empty, and an empty
  string is a substring of every value in the environment.
- A self-authorship refusal now also runs in the handler, *before* the
  `allowed_user_ids` check, as defence in depth: the relay must never act on
  its own message regardless of which ingest path delivered it.

### Fixed

- Slack app manifest now subscribes to `message.groups` and requests the
  `groups:history` bot scope. It had only ever covered public channels
  (`message.channels` / `channels:history`), so an app installed from this file
  received nothing un-mentioned in a **private** channel and ambient mode was
  silently inert there while working normally in public ones. The live deployed
  app had `groups:history` granted by hand — the file was stale, and nothing
  compiled it, so the drift went unnoticed. `internal/slackproto` now has tests
  pinning the manifest's events and scopes against what the relay actually
  needs. Operators must **reinstall** the app for the new subscription and
  scope to take effect.

- `self_drive_sentinel` containing `<`, `>` or `&` is now rejected at config
  load. Slack HTML-escapes those characters in inbound message text, so a
  sentinel like `<<DRIVE-TEST>>` arrived as `&lt;&lt;DRIVE-TEST&gt;&gt;`, the
  prefix match never fired, and the hatch silently did nothing — no error at
  any layer, which is the worst failure mode. The error explains the escaping
  and suggests a plain token. `silent_sentinel` is unaffected: it is compared
  against agent *output*, never matched against escaped inbound text, and keeps
  its `<<SILENT>>` default.

- A bot-authored message that *contains* the self-drive sentinel without
  starting with it is now logged at operator-visible level rather than debug
  (`SELF-DRIVE IGNORED … the sentinel must be a PREFIX`). The message is still
  dropped; the log line exists so a mis-set token is diagnosable in seconds
  instead of presenting as silence.

- `app_mention` no longer accepts bot-authored events. The `MessageEvent` path
  filtered on `BotID`/`SubType`/bot user id, but `AppMentionEvent` had no guard
  at all, so a bot posting text containing `<@botID>` could self-trigger — and
  since the relay's own replies come from that same bot, that is an unbounded
  reply → trigger → reply loop. Deployments with an `allowed_user_ids`
  allowlist were masked from this; deployments without one were exposed. The
  guard is now absolute on that path, with no exception for the self-drive
  sentinel.

- Startup model probe no longer races agent readiness. The probe opened a fresh
  ACP session immediately after agent start under a fixed 30s deadline, so an
  agent that blocks on external readiness (e.g. `fir --mode acp --wait-mcp`
  waiting for a large MCP set) lost the race — roughly 3 startups in 7 logged
  `context deadline exceeded`, `peer disconnected before response`, or
  `context canceled`, and silently dropped the provider emoji for the whole
  run. The probe now retries with exponential backoff inside a configurable
  budget (`model_probe_budget_seconds`, default 300), treating a slow agent as
  slow rather than broken. It also runs in the background, so connecting to
  Slack is no longer gated behind it; exhausting the budget remains non-fatal.

- Ambient abstain no longer breaks when the agent thinks out loud. The
  sentinel comparison ran over every rendered chunk, so a single thought
  chunk diverged the buffer from `silent_sentinel` and forced a post — an
  abstaining agent could never actually stay silent with a thinking model.
  Thought chunks are now always suppressed on the abstain path, so only
  message chunks decide the sentinel.

### Security

- The spawned ACP agent no longer inherits the Slack credentials. Its
  environment is filtered through `config.ScrubbedEnv`, which drops the
  variables `slack-acp init` writes (`SLACK_BOT_TOKEN`, `SLACK_APP_TOKEN`) and
  any variable — whatever its name — whose value matches a live token. In
  ambient threads the agent is driven by text from people who are not the
  operator; a readable bot token would let it post as the bot and read history
  outside any gate applied later. The relay owns the Slack side of the wire, so
  the agent never needs the token itself.

### Notes

- `cmd/slack-acp/main.go` is excluded from coverage via `.covignore`, so the
  `Env: config.ScrubbedEnv(os.Environ(), cfg.BotToken, cfg.AppToken)` call-site
  wiring is not protected by the 100% gate. Deleting that line would silently
  restore full-environment inheritance — handing the agent the Slack tokens —
  and no test would fail. Deferred deliberately: the file is bare assembly and
  the exclusion is the documented convention. Revisit by moving the wiring into
  `internal/` when not mid-release.

- The outbound sentinel scrub lives in `PostStreamer`, which covers every
  message the relay streams today. Any future Slack write added outside
  `PostStreamer` (e.g. a direct `chat.postMessage` for an error notice) would
  bypass it. Nothing does today, and the failure would be invisible until a
  loop occurs.

## [0.2.0] - 2026-07-16

### Added

- Ambient threads: when `ambient` is enabled, un-tagged replies in a thread the
  bot was summoned into (`@`-mention or DM) are forwarded to the agent, which
  decides per message whether to reply or emit the silent sentinel
  (`silent_sentinel`, default `<<SILENT>>`) to abstain. New config knobs:
  `ambient`, `backfill`, `backfill_max_messages`, `silent_sentinel`. Requires the
  `channels:history` scope + `message.channels` event (manifest updated). Thread
  membership is disk-backed (`router.Known`) and survives restarts; a per-thread
  `last_ts` checkpoint dedups at-least-once delivery and drives optional backfill
  of missed messages via `conversations.replies`.

### Security

- **`SLACK_USER_TOKEN` is now scrubbed from the spawned agent's environment.**
  `slack-acp verify` needs a Slack user token and the deployment carries it in
  the same env file the supervisor exports, so it reached the relay's
  environment and was inherited by the agent. Combined with
  `human_author_user_ids` that was a live loop vector as well as a leak: a
  message posted with that token, through this app, on behalf of a named human
  is deliberately reclassified as human-authored, so an agent holding it could
  post as that human and summon itself. Also fixed alongside: empty token
  values are no longer declared as secrets to scrub — tokens usually arrive via
  the environment, so the config fields are routinely empty, and an empty
  string is a substring of every value in the environment.
- A self-authorship refusal now also runs in the handler, *before* the
  `allowed_user_ids` check, as defence in depth: the relay must never act on
  its own message regardless of which ingest path delivered it.

### Fixed

- `slackproto`: don't forward `message.channels` replies that already `@`-mention
  the bot — Slack also delivers them as `app_mention`, so forwarding both
  double-processed the same message (the second delivery cancelled and restarted
  the first in-flight prompt).
- Abstain is now gated to ambient mode and skips the eager placeholder, so it can
  never suppress or leak a "thinking…" message on the addressed/DM path (which is
  now provably unaffected by ambient/backfill/abstain logic).
- Backfill no longer panics on a nil sink and no longer fires one agent turn per
  missed line; it injects a single bounded catch-up prompt through a discarding
  sink.

## [0.1.2] - 2026-06-08

### Changed

- Homebrew tap renamed `kfet/homebrew-fir` -> `kfet/homebrew-ai` (shared tap for
  fir, poe-acp, slack-acp). Install path is now `brew install kfet/ai/slack-acp`.
  The old tap name redirects on GitHub; re-tap with
  `brew untap kfet/fir && brew tap kfet/ai` recommended. GoReleaser brews target,
  docs, skills and the formula template were updated accordingly.

## [0.1.1] - 2026-05-27

### Security

- **`SLACK_USER_TOKEN` is now scrubbed from the spawned agent's environment.**
  `slack-acp verify` needs a Slack user token and the deployment carries it in
  the same env file the supervisor exports, so it reached the relay's
  environment and was inherited by the agent. Combined with
  `human_author_user_ids` that was a live loop vector as well as a leak: a
  message posted with that token, through this app, on behalf of a named human
  is deliberately reclassified as human-authored, so an agent holding it could
  post as that human and summon itself. Also fixed alongside: empty token
  values are no longer declared as secrets to scrub — tokens usually arrive via
  the environment, so the config fields are routinely empty, and an empty
  string is a substring of every value in the environment.
- A self-authorship refusal now also runs in the handler, *before* the
  `allowed_user_ids` check, as defence in depth: the relay must never act on
  its own message regardless of which ingest path delivered it.

### Fixed
- `slackproto.PostStreamer`: spinner-vs-Append race where a slow
  in-flight `chat.update` from the placeholder spinner could land
  after the sink's first real chunk and clobber the answer with a
  stale "Thinking.." frame. All outbound Slack writes (`Start`,
  `UpdatePlaceholder`, `flush`) now serialize through `sendMu`, and
  `UpdatePlaceholder` re-checks `placeholderDone` after acquiring it
  so a late-loser bails without touching the wire.
- `handler.oneLine`: byte-truncation at 200 could split a multibyte
  UTF-8 rune, producing invalid UTF-8 in Slack mrkdwn for emoji-heavy
  thought chunks. Now caps by rune count.

### Changed
- `internal/statusline` is now a thin Slack-mrkdwn wrapper over the
  new shared `github.com/kfet/acp-kit/statusline` package (v0.1.4). The wire
  contract (ExtensionID, MaxFieldRunes, Status, ParseMeta,
  ProviderEmoji / ProviderEmojiForModel, Segments, CapRunes) lives
  upstream so poe-acp, slack-acp and the fir agent stay byte-identical
  on the wire. Only the Slack-mrkdwn renderers (`Header`, `Thinking`,
  `Spinner`) remain local. The ACP extension id was renamed
  `dev.poe-acp.status-line/v1` → `dev.acp-kit.status-line/v1` —
  agents must emit the new key.

### Added
- Provider emoji in the status header / spinner — resolved from the
  agent's `SessionModelState.currentModelId` ("provider/model") via
  the shared `statusline.ProviderEmojiForModel` mapping (kept in sync
  with poe-acp). Adds a small `Models()` method to the router's
  `Agent` interface; satisfied by `*client.AgentProc` upstream. With
  this, the placeholder shows e.g. `> _🏛️ • Thinking._` even when
  the agent has not (yet) emitted a `dev.acp-kit.status-line/v1`
  mood/plan payload.
- Animated "Thinking…" spinner — between the initial placeholder post
  and the first real chunk, a 1.5s-tick goroutine rotates the dots
  (`.` → `..` → `...`) and re-renders the mood/plan status header as
  agent `_meta` updates land, so the placeholder actively reflects
  fir's current state (mood + plan progress). Self-disarms the moment
  real content begins; throttle-aware (skips ticks within Slack's ~1s
  chat.update rate-limit window).
- `statusline.Spinner(s, dots)` for the per-frame render;
  `statusline.Thinking(s)` keeps a stable static form.
- `PostStreamer.UpdatePlaceholder` (placeholder-only chat.update,
  throttle-aware, self-disarms on `FirstChunk`/`Close`) and
  `PostStreamer.FirstChunk` (closes placeholder window + resets the
  throttle so the imminent real chunk flushes immediately).
- Immediate `> _Thinking…_` placeholder posted as soon as a Slack
  message arrives, before the agent produces any output — analogous
  to poe-acp's heartbeat spinner. Slack has no native typing
  indicator, so this is the user's only signal that the relay
  received the message. The placeholder is overwritten cleanly by the
  first real chunk.
- Status header line (`> _mood • plan_`) prepended once to the
  assistant's reply, sourced from the `dev.acp-kit.status-line/v1`
  session/update `_meta` extension. Mood and plan are capped at 12
  runes each. No provider-emoji segment (slack-acp has no per-turn
  model selection); otherwise the wire format is shared with poe-acp
  so one fir agent lights up both relays.
- `internal/statusline` package: `ParseMeta`, `Header`, `Thinking`,
  `Status`. Slack-mrkdwn flavoured (blockquote + italic).
- `slackproto.PostStreamer.Start(ctx, body)` — idempotent immediate
  placeholder post. Leaves `lastSent` at zero so the first real
  `Append` flushes promptly as a `chat.update` rather than waiting on
  the throttle.

### Changed
- Tool calls and tool-call status updates are no longer surfaced in
  Slack. They burn the `chat.update` rate-limit budget and push the
  answer offscreen on mobile; thinking blocks and the final answer
  are what users actually read. Operators wanting full tool detail
  can tail the agent's stdout / fir transcript directly.

- `install.sh` — POSIX-sh installer for non-Homebrew boxes (Linux,
  containers, CI). Detects OS/arch, downloads the matching binary
  from the GitHub release, verifies its sha256 against
  `checksums.txt`, and installs to `/usr/local/bin` (or
  `$HOME/.local/bin`). Honours `VERSION`, `BIN_DIR`, `OS`, `ARCH`
  env overrides. Usage documented in README.

## [0.1.0] - 2026-05-25

### Removed
- `--policy` CLI flag and `policy` config key. Permission decisions
  now go through `acp-kit/client`'s default policy (auto-approve);
  gate access at `allowed_user_ids` / `allowed_channel_ids` instead.
  Configs that still set `"policy"` will fail to load
  (`DisallowUnknownFields`); drop the line.
- `internal/acpclient`, `internal/debuglog`, `internal/policy`
  packages deleted. The same primitives now come from
  [`github.com/kfet/acp-kit`](https://github.com/kfet/acp-kit)
  (`client`, `log`) so wire-level fixes can land once for both
  `slack-acp` and `poe-acp`.

### Changed
- `internal/skills` is now a thin per-repo bundle wrapper over
  `acp-kit/skills`; the per-content-hash extraction, frontmatter
  parsing, and catalog formatting all live upstream.

### Security

- **`SLACK_USER_TOKEN` is now scrubbed from the spawned agent's environment.**
  `slack-acp verify` needs a Slack user token and the deployment carries it in
  the same env file the supervisor exports, so it reached the relay's
  environment and was inherited by the agent. Combined with
  `human_author_user_ids` that was a live loop vector as well as a leak: a
  message posted with that token, through this app, on behalf of a named human
  is deliberately reclassified as human-authored, so an agent holding it could
  post as that human and summon itself. Also fixed alongside: empty token
  values are no longer declared as secrets to scrub — tokens usually arrive via
  the environment, so the config fields are routinely empty, and an empty
  string is a substring of every value in the environment.
- A self-authorship refusal now also runs in the handler, *before* the
  `allowed_user_ids` check, as defence in depth: the relay must never act on
  its own message regardless of which ingest path delivered it.

### Fixed
- `TestWaitIdleCancel` race: the helper goroutine's `ctx.Done` branch
  could run before the waiter parked in `Cond.Wait`. Added a
  `waitIdleWaits` counter so the test waits for the parked state
  before cancelling; the broadcast that wakes the waiter is now
  deterministically exercised.

### Security

- **`SLACK_USER_TOKEN` is now scrubbed from the spawned agent's environment.**
  `slack-acp verify` needs a Slack user token and the deployment carries it in
  the same env file the supervisor exports, so it reached the relay's
  environment and was inherited by the agent. Combined with
  `human_author_user_ids` that was a live loop vector as well as a leak: a
  message posted with that token, through this app, on behalf of a named human
  is deliberately reclassified as human-authored, so an agent holding it could
  post as that human and summon itself. Also fixed alongside: empty token
  values are no longer declared as secrets to scrub — tokens usually arrive via
  the environment, so the config fields are routinely empty, and an empty
  string is a substring of every value in the environment.
- A self-authorship refusal now also runs in the handler, *before* the
  `allowed_user_ids` check, as defence in depth: the relay must never act on
  its own message regardless of which ingest path delivered it.

### Fixed
- `session_idle_timeout_seconds` config now drives router idle GC
  instead of being parsed and ignored. Negative values are rejected at
  load time.
- `PostStreamer` dead `doneSuffix` field removed; was declared but
  neither set nor read since the package was introduced.
- `slack-acp --print-paths` help text now mentions `policy:` (which
  the command actually prints).
- All wall-clock `time.Sleep` calls removed from the codebase (per
  `AGENTS.md` "No time.Sleep in tests"). Replaced with:
  `handler.WaitIdle` (new public method, sync.Cond on the inflight
  map) for handler tests; `fakeSlack.updated` + `fakeAgent.cancelSig`
  signal channels for protocol-level tests; `PostStreamer.now`
  clock injection for the throttle test; an injectable tick channel
  in `router.runLoop` for the GC test (uses unbuffered chan +
  double-send for pure channel-sync); `select{}` in the fake-agent
  idle loop. `watchdog` split into `watchdogWithTick(dur)` so the
  flush-watchdog test runs at 1ms instead of 1s.
- `slack-acp install-service --goos <other>` now auto-switches to
  dry-run output and prints a "preview only — ssh to the target host
  and run there" banner. Previously it wrote the rendered unit to
  the local Mac's `~/.config/systemd/user/...`, which never matches
  the remote box's user/home/binary layout.
- `internal/skills` test isolation: `TestLoadBuiltin_FSErrorPaths`
  now also swaps `bundleHashFn` alongside `bundleSrc` so fixture
  `SKILL.md` files extract under the fixture FS's content hash
  rather than the production binary's, preventing test runs from
  leaking fixtures into `$TMPDIR/slack-acp-<production-hash>/`. Same
  fix should be applied to poe-acp.
- Stale doc reference in `internal/skills/skills.go` package comment
  (`docs/skill-injection-plan.md` doesn't exist in slack-acp).
- Streaming sink no longer emits a bare `*Plan:*` trailer when the
  agent sends an empty/cleared `plan` session update. Empty plans
  are now dropped instead of appended to the Slack message.

### Added
- `slack-acp install-service` writes a tailored systemd-user unit
  (Linux) or launchd LaunchAgent plist (macOS) pointing at the
  binary, `config.json`, and `env` file produced by `slack-acp init`.
  `--dry-run` previews; `--force` overwrites; `--goos linux|darwin`
  renders the other platform's unit (handy for cross-host setup
  from a dev machine). Refuses to clobber an existing unit by
  default. Prints the `systemctl` / `launchctl` lines needed to
  enable + start the service rather than running them itself
  (smaller blast radius for `--force`). New `internal/installsvc`
  package; logic is pure and fully tested under the 100% gate.
- `slack-acp init` first-run wizard. Prompts (or accepts via
  `--bot-token` / `--app-token` flags) for the two Slack tokens,
  verifies them with `auth.test` (skippable via `--skip-verify`),
  and writes `$XDG_CONFIG_HOME/slack-acp/config.json` + a sibling
  `env` file (both mode `0600`) shaped for systemd / launchd. New
  `internal/initcmd` package plus `config.DefaultConfigPath` /
  `DefaultEnvPath` helpers. `--force` opt-in for overwriting an
  existing config.
- **Skills bundled into the binary.** `internal/skills/` ports
  poe-acp's `go:embed`-driven skill catalog: SKILL.md files under
  `internal/skills/bundle/<name>/` declaring `builtin: true` in
  frontmatter are extracted to `$TMPDIR/slack-acp-<hash>/skills/` on
  startup and surfaced to spawned ACP agents as a fir-style
  `<available_skills>` block appended to the system prompt. Operators
  driving `fir --mode acp` through slack-acp now get the `deploy` and
  `update` skills automatically. Host-supplied skills under
  `<dirname(--config)>/skills/` override built-ins by name.
  `sysprompt.Resolve` extended with a third `catalog` argument.
- `docs/config.example.json` — full key reference; README points at it.
- `slack-acp --print-paths` resolves and prints the config file, state
  dir, agent command, and policy without starting the bot. Handy for
  verifying what a unit file or env will actually pick up.
- Friendly startup diagnostics for Slack tokens: missing tokens print
  a multi-line error pointing operators at the right api.slack.com
  page; a swapped pair (`xapp-` in `bot_token` and vice versa) is
  detected before any network round-trip. `auth.test` rejections at
  Socket-Mode connect are wrapped with a hint to re-check the bot
  token. Logic lives in `config.ValidateTokens` (tested).
- Release pipeline: `.goreleaser.yaml` cross-builds 5 targets and
  publishes a GitHub release on every `v*` tag push via
  `.github/workflows/release.yml`, and regenerates
  `Formula/slack-acp.rb` on the shared `kfet/homebrew-fir` tap so
  `brew install kfet/fir/slack-acp` works. Reference Formula at
  `homebrew/slack-acp.rb.template`.
- `skills/release/SKILL.md` (now `internal/skills/bundle/release/SKILL.md`)
  rewritten to drive the new pipeline and poll `gh run list` post-publish.
  Deploy and update skills document the brew install / upgrade path.
- README install section leads with `brew install kfet/fir/slack-acp`.
- `docs/setup-easing-plan.md` tracks the broader setup-easing roadmap.
- GitHub Actions CI workflow (`.github/workflows/ci.yml`) running
  `make all` (vet, race tests, 100% coverage gate, 5 cross-builds,
  native build, license check) on push to `main` and on PRs.
- README badges: CI, pkg.go.dev, Go report card, license.
- Durable system-prompt injection telling the agent that replies go to
  Slack and must use Slack mrkdwn (single-asterisk bold, `<url|label>`
  links, no Markdown headings/tables/bullets, etc.). Delivered via
  `session/new._meta["session.systemPrompt"]` when the agent advertises
  the cap, or prepended once to the first user prompt of each session
  on the fallback path. Mirrors sibling project `poe-acp`. New
  `internal/sysprompt` package owns the prompt text; new
  `system_prompt` (extra operator text) and `disable_system_prompt`
  config keys.

### Changed
- **Skills relocated** to `internal/skills/bundle/<name>/SKILL.md`
  (from the previous mixed history under `.fir/skills/` and top-level
  `skills/`), matching poe-acp's layout. `.fir/skills` (gitignored)
  is now a symlink into the bundle so fir running inside this repo
  still discovers them as project-local. Path references inside
  `e2e`/`deploy`/`update` SKILL bodies updated accordingly.
- README "Status" line clarified: `v0.1.x`, primary agent is
  `fir --mode acp`; other ACP agents are less shaken out.

### Added
- `docs/slack-app-manifest.json`: Slack app manifest template covering
  Socket Mode, bot scopes, event subscriptions, and the Messages tab
  toggle so DMs have a compose box on first install. README points at it
  as the recommended setup path.
- `SLACK_API_BASE` environment variable in `internal/slackproto`
  redirects slack-go's Web API base URL. No-op when unset; used by
  the e2e harness to point the bot at a local mock Slack server.
- `e2e` skill harness: stdlib-only Python mocks for both wire
  surfaces — `skills/e2e/scripts/ws.py` (RFC 6455 server) and
  `skills/e2e/scripts/fakeslack.py` (Web API + Socket Mode).
  Tests are described as inline shell recipes in `skills/e2e/SKILL.md`,
  driven via tmux windows so each step is non-blocking. Eleven
  cases covering DM round-trip, app_mention, threaded follow-up,
  cancellation, state-dir persistence, policy, bot-loop guards,
  edit/subtype filtering, mention stripping, multi-thread isolation,
  and in-thread mention replies.

### Changed
- Coverage gate now uses the standalone
  [`covgate`](https://github.com/kfet/covgate) tool (MIT,
  github.com/kfet/covgate) registered via `go.mod`'s `tool`
  directive and invoked as `go tool covgate`. Replaces the
  in-tree `cmd/covcheck` + `internal/covcheck` (deleted) — same
  semantics, now reusable across projects.
- `make` with no arguments now defaults to `make all` (full build
  including the 100% coverage gate). `make build` remains for a
  quick native-only build.

### Added
- `make all` now enforces 100% statement coverage via a `make
  coverage` step that runs the suite, strips lines matching any
  regex in `.covignore` from the profile, and fails the build if
  the resulting total is not 100%. Mirrors sibling project
  `poe-acp`'s `.covignore` pattern.

  `.covignore` uses **only file-level patterns** — never line
  numbers, never per-function regexes — because both are brittle
  against any edit nearby. Two sanctioned exclusion shapes:

    1. `cmd/<binary>/main.go` (entry-point wiring; would need a
       subprocess smoke harness to exercise meaningfully).
    2. A per-package `unreachable.go` file that isolates
       structurally-unreachable defensive code, paired with a
       doc comment justifying the unreachability claim.

  When the unreachable code is an error branch the production
  caller can't trigger, the helper in `unreachable.go` panics
  rather than returning the error — that way the caller has no
  impossible `if err != nil` branch left over to cover.

  See `AGENTS.md` "Coverage" section for the full convention.
- Comprehensive test coverage across `internal/*`, mirroring the
  approach used in sibling project `poe-acp`. The router gained a
  thin `Agent` interface so a `fakeAgent` can drive every code path;
  acpclient grew a `connect()` helper extracted from `Start` so the
  ACP wire layer can be exercised over `io.Pipe` and a re-execed
  test-binary fake agent for `Start`/`Close` paths. All
  `internal/*` packages reach **100.0%** statement coverage.
- Cold-start session resumption via the unstable ACP `session/list` +
  `session/resume` RPCs. When the agent advertises
  `sessionCapabilities.{list,resume}` (e.g. `fir --mode acp`), the
  router reattaches to the prior session for a thread's stable cwd
  instead of starting fresh; falls back to `session/new` on any
  failure or when caps are missing. Mirrors the approach in sibling
  project `poe-acp`. A standard `session/load` fallback (for agents
  that advertise only `loadSession`) is tracked in the roadmap.
- Defense-in-depth on per-thread cwd construction: ConvKey components
  are validated (no empty / `.` / `..` / leading dot / path separator
  / null byte) and the directory is created via `*os.Root.MkdirAll`
  rooted at `StateDir`, so a malformed Slack id can't escape the
  state directory.
- `router.Router.Close()` releases the `os.Root` handle on shutdown;
  `cmd/slack-acp` defers it. Now documented as not safe to call
  concurrently with `GetOrCreate` / `Cancel` (shutdown-only).

### Security

- **`SLACK_USER_TOKEN` is now scrubbed from the spawned agent's environment.**
  `slack-acp verify` needs a Slack user token and the deployment carries it in
  the same env file the supervisor exports, so it reached the relay's
  environment and was inherited by the agent. Combined with
  `human_author_user_ids` that was a live loop vector as well as a leak: a
  message posted with that token, through this app, on behalf of a named human
  is deliberately reclassified as human-authored, so an agent holding it could
  post as that human and summon itself. Also fixed alongside: empty token
  values are no longer declared as secrets to scrub — tokens usually arrive via
  the environment, so the config fields are routinely empty, and an empty
  string is a substring of every value in the environment.
- A self-authorship refusal now also runs in the handler, *before* the
  `allowed_user_ids` check, as defence in depth: the relay must never act on
  its own message regardless of which ingest path delivered it.

### Fixed
- handler: `clearInflight` previously compared cancel funcs via
  `fmt.Sprintf("%p", c)`, which is unsafe — Go closures from the same
  source line share a code pointer. A stale clear could therefore
  evict the live entry of a follow-up prompt. Replaced with identity
  comparison on a per-call `*inflightEntry` pointer.
- `cmd/slack-acp` now validates required tokens before logging any
  state-directory progress, so an operator with missing
  `bot_token` / `app_token` fails fast instead of seeing a benign
  "state dir created" message before the real error.
- `acpclient` `closeGrace` (the SIGINT→SIGKILL escalation window) is
  now an `atomic.Int64` so the test override is race-free against
  the production read in `Close`. Previously a `t.Parallel()`
  inside the package would have raced.

### Changed
- Per-thread cwd is now a stable path under `StateDir`
  (`<StateDir>/threads/<channel_id>/<thread_ts>`) instead of a
  random tempdir. Idle GC drops the in-memory ACP session but
  leaves the directory on disk, so agent state (e.g. `.fir/`)
  persists across restarts and enables future session resumption.
  Mirrors the approach used in sibling project `poe-acp`.
- Config field `cwd_root` renamed to `state_dir`; CLI flag
  `--cwd-root` renamed to `--state-dir`. Default is now
  `$XDG_STATE_HOME/slack-acp` (falling back to
  `~/.local/state/slack-acp`, then `$TMPDIR/slack-acp`) instead of
  `$TMPDIR/slack-acp`.
- The agent child process now runs with its cwd set to `StateDir`
  rather than `$TMPDIR`.
- `slackproto.Client.consume` now takes the events channel as a
  parameter so a closed channel can be tested directly. Pure
  refactor; the production wiring in `Run` still passes
  `c.sm.Events` unchanged.
- `acpclient` extracted `setupCmdPipes` into
  `internal/acpclient/unreachable.go`. The helper panics on
  `cmd.{Stdin,Stdout}Pipe` errors that are structurally
  unreachable in production, so `Start` no longer carries an
  impossible `if err != nil` branch.

## [0.1.0] - 2026-05-06

### Added
- Initial v0: Socket Mode Slack client, ACP agent process wrapper,
  per-thread session routing, throttled streaming message updates,
  in-flight prompt cancellation on follow-up, per-session cwd.
- Permission policies: `allow-all`, `read-only`, `deny-all`.
- User and channel allowlists.
- JSON config (DisallowUnknownFields) + env overrides for tokens.
