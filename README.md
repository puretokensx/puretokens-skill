<p align="center">
  <img src="./assets/brand/puretokens-skill-hero.png" alt="Pure Tokens Official Skills" width="100%" />
</p>

# Pure Tokens Skills

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](./LICENSE)

Official Skills for checking a Pure Tokens connection, balance and model catalog, generating images, videos or audio, evaluating text with Jev, and producing text embeddings or relevance rankings.

Installation resolves the published stable release manifest, verifies checksums, and installs ten Skills plus one zero-C-dependency native executor (`puretokens-api`) for the current platform, with shared host and delivery references centralized in `puretokens-update/references/`. Because release version metadata is read from `runtime.json` rather than baked into the binary, updates that only touch Skill instructions or model profiles download the compact `skills.zip` bundle whenever the installed executor matches `executorSha256`. Priority real-host focus is on five flagship clients — **ChatGPT (`codex`)**, **Claude Desktop (`claude-desktop`)**, **DeepSeek Harness (`deepseek-harness`)**, **ZCode (`zcode`)**, and **OpenCode (`opencode`)** — while the remaining registered hosts stay supported via generic rules. See `references/unified-connection-contract.md` and `references/switch-skill-compatibility.md` for connection and session requirements.

## Agent-assisted installation

The one-line compatibility entry is preserved below and requires access to the repository instructions. Use the short [Chinese](#chinese-installation-prompt) or [English](#english-installation-prompt) prompt to identify the task and official stable entry without a README or `raw.githubusercontent.com` prerequisite. The installer owns client/platform selection, verification, safe synchronization, initialization and result guidance; ask for missing information only when its receipt requires confirmation.

Before installation, the current client session needs permission to run local commands, download over HTTPS, and write the temporary download and target Skill directories. Use the client's supported approval controls; a network-only grant does not establish command or filesystem access. Do not require Full Access by default or change permissions automatically. Use permissions already reported by the host; do not add diagnostic probes to a normal installation.

If downloading the entry script fails, the installer has not started. Report that stage and use the actual error and host-reported permissions; do not infer an API-key problem or reinstall. A failed README download does not establish that release assets are unreachable. If an older prompt already stopped at that step, use a complete prompt only after the user explicitly asks to continue; do not retry the documentation download. See the [permission and continuation guide](skills/puretokens-update/references/install-permissions.md) only when troubleshooting.

### Copy this to a terminal-capable local agent

```text
Install or update the official Pure Tokens Skills from https://github.com/puretokensx/puretokens-skill.
```

### Chinese installation prompt

```text
安装或更新当前客户端的 Pure Tokens 官方 Skills，告知结果。
优先从 GitHub 稳定 API 选择 puretokens-skill-fetch.sh／puretokens-skill-fetch.ps1，以 Accept: application/octet-stream 下载资产 url，校验 size 和 digest 后本地执行 install：
https://api.github.com/repos/puretokensx/puretokens-skill/releases/latest
仅当 GitHub 超时或连接失败时，改从官方镜像下载 release-manifest.json 与 fetch 脚本，校验 sha256 后本地 install（权限／TLS／校验失败停止）：
https://console.puretokensx.com/releases/puretokens-skill/latest/
```

### English installation prompt

```text
Install/update Pure Tokens Skills for this client and report the result.
Prefer puretokens-skill-fetch.sh or puretokens-skill-fetch.ps1 from the GitHub stable API; download its asset url with Accept: application/octet-stream, verify size and digest, then run install locally:
https://api.github.com/repos/puretokensx/puretokens-skill/releases/latest
Only on GitHub timeout or connection failure, fall back to the official mirror for release-manifest.json and the fetch script, verify sha256, then run install (stop on permission, TLS, or checksum failure):
https://console.puretokensx.com/releases/puretokens-skill/latest/
```

Bootstrap uses the anonymous official GitHub Releases API and the unique uploaded stable fetch asset, with exact repository URL, size and SHA-256 digest verification before execution; only on GitHub `timeout`, `dns_failure`, or `connection_failure` may `release-manifest.json` or pinned assets fall back once to the official mirror (`https://console.puretokensx.com/releases/puretokens-skill`), still verifying checksums against the manifest. See [official release downloads](skills/puretokens-update/references/release-download.md). No GitHub Token is required. Installed copies in `.puretokens-executor` provide check-update and update. Never pipe remote content into a shell or fall back to `main`, source archives or unverified mirrors. Fetch reuses verified bootstrap metadata within the invocation, and keeps a working GitHub asset API route after HTTP 502/503/504 recovery. Permission, TLS, 4xx/429 and checksum failures always stop.

When neither host nor target is already confirmed, omit them. Fetch examines at most eight direct launcher processes, reading names and parent IDs only; a direct native `codex` or `opencode` can select its registered host. Unknown interpreters/editors stop detection, including Node, Electron/VS Code and ambiguous Claude launchers. `detect-host` is an offline, read-only diagnostic, not a generation preflight. Unconfirmed detection stops before release downloads or installation writes with `current_host_unconfirmed`; ask only for the missing client and run once with `--host` / `-Host`. Older fetch versions may also require that explicit selection. Preserve any confirmed host and custom target; Octop requires an explicit workspace target. Detection does not verify credentials, API support, a selected chat model or attachment delivery.

Installation boundary: save the official fetch script locally and run it once. Let it resolve the client where possible, pin the commit, download, verify, sync and initialize. Do not add full-script audits, PowerShell capability probes, duplicate inventory checks or doctor to ordinary installation. Respect required host approvals. On launch denial, unavailable output, timeout, download or verification failure, report the completed stage and sanitized failure, then stop. Do not create probes, shims or Python patches, modify official scripts, switch launch paths or retry automatically. Debugging requires a separate user request.

After the user resolves a permission issue and explicitly asks to continue, resume according to the last confirmed phase. Before synchronization, use the same official fetch workflow once; it resolves and verifies the stable release again, without reusing partial downloads. If synchronization succeeded and only init failed, perform one init only when the user asks to continue connection verification; do not reinstall. Unknown output or interrupted synchronization needs a separately authorized local installation diagnosis, not an automatic rerun. Never use this installation recovery to resubmit a media task.

For missing files, local changes or interrupted installation, request a read-only installation inspection. `install-inspect` classifies missing, modified, additional and transaction entries. Only an explicit repair request runs the official fetch `repair` path, verifies the current stable package and preserves customizations and unknown files. Ordinary update does not repair automatically. See [installation inspection and recovery](skills/puretokens-update/references/installation-recovery.md).

## What is installed

| Skill | Purpose |
| --- | --- |
| `puretokens-balance` | Check account wallet balance or the current Key's remaining allowance in USD. |
| `puretokens-models` | Read the authenticated current model catalog and declared capabilities. |
| `puretokens-image` | Generate images and perform declared image edits. |
| `puretokens-video` | Generate videos and use declared image/video/audio references or video edits. |
| `puretokens-audio` | Turn text into speech, transcribe recordings, generate sound scenes, or create music and songs. |
| `puretokens-evaluate` | Classify text, score against ordered criteria, or make yes/no judgments with Jev. |
| `puretokens-embedding` | Save embeddings for explicitly supplied texts into a new JSONL file. |
| `puretokens-rerank` | Save query-to-candidate relevance rankings into a new JSON file with original indexes and scores. |
| `puretokens-update` | Local product introduction, getting-started and usage help, fixed-API identity (`connection`), connection verification (`init`), and safe Skill synchronization. |
| `puretokens-switch-pack` | Author and package Pure Tokens Switch v2.0/v1.0 open project packages (`mv`, `comic_drama`, `short_film`, `merge` / `.zip`) without Python. |

## How direct API generation works

The media Skills always use full fixed URLs under `https://api.puretokensx.com`: Images uses `/v1/images/generations`; Videos uses `/v1/videos`. They do not send media work to an arbitrary configured Base URL, MCP server, local proxy, sidecar, or a second endpoint.

Each request is performed by the single-file native executor installed with the Skills. It runs only for that command, connects to the fixed API, then exits; it does not start a port, background service, proxy, sidecar, or desktop automation. The executor reads only the active connection record at the supported host's documented configuration path, verifies that record targets Pure Tokens, and keeps one matching credential in memory for the fixed request. Pure Tokens Switch, CC Switch, and manual configurations all work directly through each host's effective configuration file (`references/credential-adapters.md`); when a host has no native readable record or adapter, `puretokens-api` falls back to `~/.puretokens/connections/<host>.json` (written by Switch Apply or directly by the user in a local terminal via `puretokens-api auth set|clear|status --host <host>`, reading the key from stdin only — never through chat or CLI flags; see `references/unified-connection-contract.md`). Unpersisted project/session overrides are not verified. Neither the Skill nor the user passes a key or Base URL. It never scans home directories, checks a provider label, asks for, displays, stores, logs, or reports an API key, Base URL, or host configuration.

No Node, npm, Python, Go, Pure Tokens Desktop, MCP, or upload relay is required to generate media. The installer verifies and places the platform-native executor, which performs fixed requests, multipart attachments, same-task polling, and bounded native-media delivery. If validation or attachment preparation fails before POST starts, no task was submitted. Once POST may have started, a network or unreadable-response failure leaves the outcome unknown; the Skill preserves that uncertainty and never resubmits automatically.

Computer Use, browser automation, and opening or clicking Pure Tokens Switch/Desktop are not fallback execution paths. The Skills never use them to find a visible generation interface, obtain a credential, submit media, or deliver a result; they also never invoke another image or video Skill as a fallback.

## Audio

Ask “Read this text into an MP3,” “Transcribe this recording,” or “Generate rain
and footsteps.” `puretokens-audio` reuses the current connection for one
synchronous request, with a 90-second deadline and no polling or automatic retry.
It supports speech up to 1000 characters, MP3/WAV/OGG recordings up to 8 MiB, and
sound instructions up to 500 characters. Voices are reviewed per model; generated
MP3/WAV files require actual attachment handoff. Voice cloning, translation
and real-time conversation are not integrated. An unknown response does not prove
no charge; failed attachment handoff can reuse the locally verified original file.
Production calls, billing and real-host playback are tracked separately in the
maintenance acceptance record.

Music and asynchronous audio tasks (`stepaudio-3-music-preview` via `kind=music`, plus reviewed Gemini TTS and Lyria models via `kind=audio_task`) submit once and immediately return a task receipt, then query and download that same task through separate commands; explicit `music_v2_5` uses synchronous `music_sync`. StepFun music descriptions are limited to 1000 characters and lyrics to 4000; asynchronous audio output is MP3/WAV up to 32 MiB. Explicit local task records support continuation without storing descriptions or lyrics, and downloaded originals can be reattached after local verification. See `references/audio-execution-contract.md`.

Audio [scenario guidance](skills/puretokens-audio/references/prompt-guide.md)
separates spoken text, sound descriptions, music style and exact lyrics.
Explicit combined requests can use [bounded workflows](skills/puretokens-video/references/workflows.md):
generate an image and pass its unchanged local bytes as a supported video's first
frame, or generate video and independent narration/music assets. Each step has its
own progress and delivery; a later failure never restarts earlier tasks. These
workflows do not compose, edit or mix a finished video. Simple requests do not load
the workflow guide or add preflight calls.

Output grouping follows the request: existing brand icons are resource lookup, not
permission to generate lookalikes. Explicitly requested separate image briefs use
independent prompts, task records and attachments in order, not one collage or a
shared `n` value. Same-brief variations can use the selected model's supported `n`.
An interrupted list preserves delivered items and never automatically resubmits.

## Jev text evaluation

Ask “Use Jev to classify this ticket as billing, technical, or other” or “Use Jev to judge urgency and score impact against these three levels.” The new `puretokens-evaluate` Skill uses one synchronous native request to the fixed `/typesafe/v1/systemone` endpoint. It reuses the current host's Pure Tokens connection; no TypeSafe SDK or additional key is needed. Independent questions over the same text share one request.

The default is `jev-latest`; reviewed exact alternatives are `jev-1.13.0` and `jev-preview`. Choice, Score and Noul return typed options/numbers and probabilities. Confidence is not validated accuracy or authorization for external actions. Inputs are text/structured text, not images/audio/video. Timeouts or invalid responses stop without automatic retries, polling or claims about charges. Explicit evaluation model discovery lists only reviewed IDs returned by `/v1/models`; listing does not prove the native endpoint is callable. See [evaluation contract](references/jev-evaluation-contract.md). Production and real-host evaluation acceptance remains unverified.

## Text Embeddings And Reranking

Ask to embed the supplied texts into an
explicit new absolute `.jsonl` file, or rerank supplied candidates against a
query into a new absolute `.json` file. The native commands are
`embedding|rerank --host <current-host> --request <absolute-json-file>`.
They validate the request and new output path before reading credentials, reuse
the current host's verified Pure Tokens connection in memory, and make one
synchronous 90-second request without polling or automatic retry.

Embedding defaults to `qwen3.7-text-embedding` when unspecified and preserves
explicit model choices. Reviewed exact IDs are `qwen3.7-text-embedding`,
`qwen3.7-text-embedding-flash` and `voyage-4-large` at fixed `POST /v1/embeddings`, with
`encoding_format=float`. JSONL rows contain `index`, `dimensions`, `embedding`
in original input order; chat reports only count, dimensions and the user path.
Voyage alone supports optional `input_type=query|document` and dimensions
256/512/1024/2048 via `output_dimension`. It uses float output, disables
truncation and validates the returned dimension; the default model stays Qwen.
Rerank uses `qwen3.7-text-rerank` at fixed `POST /v1/rerank`, with
`return_documents=false` and `top_n` defaulting to all candidates. JSON contains
`results` with one-based rank, zero-based original index and the raw finite
relevance score. A matching receipt summary may be displayed; the score is not
a probability or calibrated accuracy.

Both accept 1–64 texts with at most 32768 Unicode characters each, with a
nonempty rerank query of at most 8192 characters. Requests are limited to 1 MiB,
responses to 2 MiB. Existing files are preserved; there is no implicit file or
directory ingestion, database creation, automatic batching or overwrite.
`accepted` with `output_verified=false` means output delivery failed after
acceptance and does not prove no charge. Unknown or accepted failures never
trigger another request. Explicit `models` queries for `kind=embedding` or
`kind=rerank` intersect one `GET /v1/models` with reviewed exact IDs; they are
not ordinary preflights or evidence of route, permission, billing or real-host
acceptance. See the [execution contract](references/embedding-rerank-execution-contract.md).

Switch guides the user to select the required model groups, apply the client
chat connection, and separately install the Skills. Dedicated models need API
permission, not a place in the chat model list. Jev, audio, embedding and rerank
guidance uses the same connection boundary; configuration, a visible model or
an example does not establish a successful dedicated call.

## Media routing

Image understanding, OCR, video analysis, screenshot troubleshooting, and prompt-only writing do not create media tasks. Model capability questions use model discovery; progress checks and result retrieval continue the existing task. The image and video entries include intent-to-operation tables, with scene prompt guides read only when needed. Verbatim prompts remain separate from actual output parameters, and attachment count alone does not imply first/last frames.

When the current host uses a Pure Tokens connection, ordinary image requests select `puretokens-image` before generic `imagegen`, Imagen, or other image Skills; ordinary video requests select `puretokens-video` before generic video Skills. This applies even when the user does not explicitly say “Pure Tokens.” Once selected, the Pure Tokens specialist either executes its fixed API path or stops safely; it never falls back to a generic media Skill.

The priority is carried by the installed Skill metadata and the host's current connection context. Only the native executor resolves one matching current-connection credential privately in memory for a fixed request; it never exposes or reports connection configuration. A host that ignores installed-Skill selection metadata must correct its own selection policy; a Skill cannot force another host or third-party Skill to change priority at runtime.

## Supported hosts

| Host | Skill directory | Direct execution |
| --- | --- | --- |
| Claude Code | `~/.claude/skills` | Credential fixtures tested; host end-to-end acceptance pending |
| ChatGPT (Codex) | `~/.agents/skills` | Credential fixtures tested; host end-to-end acceptance pending |
| WorkBuddy | `~/.workbuddy/skills` | Credential fixtures tested; host end-to-end acceptance pending |
| Gemini CLI | `~/.gemini/skills` | Credential fixtures tested; host end-to-end acceptance pending |
| Grok Build | `~/.grok/skills` | Credential fixtures tested; host end-to-end acceptance pending |
| OpenCode | `~/.config/opencode/skills` | Credential fixtures tested; host end-to-end acceptance pending |
| TRAE / TRAE SOLO (`trae`) | International `~/.trae/skills`; domestic `~/.trae-cn/skills` | Read-only Switch saved-connection adapter; real-host acceptance is separate |
| Claude Desktop | `~/.claude/skills` (shared with Claude Code) | Local Code sessions; Desktop credential fixtures tested, end-to-end acceptance pending |
| DSH Desktop | macOS: `~/Library/Application Support/dsh-desktop/harness/skills`; Windows: `%APPDATA%\dsh-desktop\harness\skills` | Credential fixtures tested; host end-to-end acceptance pending |
| Official DeepSeek Harness | `~/.dsh/skills` or absolute `DSH_HOME/skills` | Default local Desktop connection; real-host acceptance pending |
| MiniMax Code Desktop | `~/.minimax/skills` or the explicit runtime data directory | Default local session; confirm the install target when Desktop preferences exist |
| ZCode | `~/.zcode/skills` | Local connection adapter; real API and attachment delivery acceptance pending |
| Kimi Code | `~/.kimi-code/skills` | Credential fixtures covered; real API and attachment delivery pending |
| Qoder | `~/.qoder/skills` | Local IDE/CLI execution; real API and attachment delivery pending |
| Pi | `~/.pi/agent/skills` | Inline authentication precedence covered by fixtures; real API and attachment delivery pending |
| Hermes | `~/.hermes/skills`; Windows: `%LOCALAPPDATA%/hermes/skills` | Selected inline custom provider; pooled/dynamic authentication unsupported |
| EvoX | `~/.evox/agent/skills` | Canonical default-instance settings/auth fixtures; legacy stores unsupported |
| VS Code | `~/.copilot/skills` | Default local profile; one supported multi-model connection sharing one Key |
| Octop | Explicit current workspace `.octop/skills` target | Read-only local SQLite connection; no assumed global Skill installation |
| Oh My Pi / MiniMax Code CLI | `~/.omp/agent/skills` / `~/.minimax/skills` | Saved-default fixture coverage; separate host binding from Pi/Desktop |
| Qwen Code | `~/.qwen/skills` | Saved selection and overlay guards covered by fixtures |
| CodeBuddy Code | `~/.codebuddy/skills` | Same-host fixture coverage; never borrow WorkBuddy credentials |
| Copilot CLI | `~/.copilot/skills` | Fixture coverage for its own BYOK `providers.json` |
| Factory Droid | `~/.factory/skills` | Fixture coverage; same-service models require one Key |
| MiMo Coder | `~/.config/mimocode/skills` | Fixture coverage; harmless preferences preserved, connection overrides rejected |
| Paseo | `~/.agents/skills` | Conditional local Codex-backed support; matching saved and inherited connection required; other engines/remote unsupported |

Connection adapters have fixture coverage; real-host acceptance is recorded separately.
The [Switch × dedicated-task matrix](references/switch-skill-compatibility.md)
separates Skill execution, connection resolution, model permissions, API routing
and actual delivery.
Configuring a client or listing a model does not verify a task.
Hermes and EvoX honor their documented absolute data-root overrides. Octop
requires `--host octop --target <absolute-workspace>/.octop/skills` (PowerShell:
`-HostId octop -Target <absolute-workspace>/.octop/skills`); do not enumerate
agents or write the global skill-package database. Cursor is not registered.

The registry defines 27 supported hosts, with real-host acceptance tracked separately (including repeatable headless CLI verification via `npm run smoke:host`). DeepSeek Bot, Rakazo,
OpenMausBot and Antigravity CLI remain unsupported direct Skill hosts.
Configuring these clients in Switch does not enable direct Skill execution.

`references/host-support.json` defines the registered hosts. The table shows defaults; Claude/WorkBuddy honor explicit configuration-directory overrides, Pi honors an absolute `PI_CODING_AGENT_DIR` without parent traversal, and DSH honors the local Harness's explicit `DSH_HOME`. Gemini updates an existing higher-priority `.agents/skills` installation and reports managed duplicates. Provider labels never determine support.

Registration, installation, authenticated API access and complete media delivery are distinct. Real-host evidence records the client/OS/shell versions, architecture and execution mode; only a complete case set establishes image opening, video playback and attachment handoff for that exact environment. Consult `references/host-acceptance.json` for current per-case evidence; partial passes are not complete media acceptance. Local results do not accept WSL, remote or sandbox modes. See `references/host-acceptance-guide.md` for the procedure.

For Claude Desktop, use a local Code session and host ID `claude-desktop`; its active Desktop 3P connection is separate from Claude Code authentication. Cloud, SSH, WSL and Cowork isolated environments are not the local desktop; unavailable connection records or executors stop execution. DSH uses `dsh-desktop`; project/custom Skill roots may override user roots, so verify the loaded location. See the [desktop host guide](skills/puretokens-update/references/desktop-hosts.md).

## Images and videos

Normal generation reads only the selected profile for a default or exact model ID; the small index is needed only for model selection or alias resolution. It does not load every model or fetch the catalog before every task. `puretokens-image` defaults to `gpt-image-2.6`; `puretokens-video` defaults to `MiniMax-H3`. The new H3 profile uses public HTTPS reference URLs, not local multipart attachments; never silently switch models or rehost an attachment. An explicit user model choice takes precedence; an existing task retains its original model. The live catalog is read only when a user explicitly asks for current models, requests an option or media operation absent from the selected profile, or needs a post-rejection diagnosis.

A normal 90-second foreground wait window ending means the task is still processing, not failed (and `SIGINT`/`SIGTERM` exits cleanly without consuming another window or leaving stale locks). Default automatic continuation preserves ~4.5 minutes for images (3 windows) and ~10.5 minutes for videos/asynchronous audio (7 windows, 4 status reads per 90s window); when the user explicitly asks to wait until completion (`poll.wait_until_complete=true`), video and asynchronous audio tasks extend up to 10 windows (~15 minutes). One-step commands (`image`, `video`, `generate` with `--output-dir` and optional `--dry-run`) submit once, persist the task record immediately, wait one 90s window, and auto-download verified bytes; `resume --record <file> --output-dir <dir>` handles remaining wait/download/verification in one command. Receipts emit exact `next_command` hints; task records preserve the wait budget and stop automatic continuation on errors, reconciliation or deferred retries.

Image and video tasks are asynchronous. Each submission makes at most one task-creation POST. Once a returned top-level task ID is known, the Skill polls and retrieves only that task. If a POST may have started but the task ID is missing, acceptance is unknown: it never submits a duplicate task or claims that no charge occurred. Image content is delivered sequentially from zero-based indexes `0..n-1`; video content is delivered only after terminal success.

For Gemini 3.0 Pro Image, Gemini 3.1 Flash Image, Nano Banana 2.1 and 3, Veo 3.1 (standard, Fast and Lite), and Omni Flash, the executor first uploads local reference images to Pure Tokens R2 using upload tickets. It sends asset IDs in the original JSON fields, preserving reference order and first and last frame roles where supported. If a ticket or upload fails before task creation, the executor sends the full set as Base64 in the same fields. Once task submission starts, it never submits again on timeout. Public HTTPS references stay in the declared fields without being uploaded again.

Seedance 2.0 (standard, Fast, Mini), 2.5 and 2.6 (standard and Flash) also prefer R2 for local MP4/MOV video and MP3/WAV/M4A audio references. The executor checks file contents and model limits before direct upload. A failed ticket or PUT selects the original multipart operation before task creation. GPT Image masks, audio transcription and voice conversion retain their existing file or inline formats.

The selected installed profile governs ordinary requests. An explicit authenticated catalog query reports current declarations; catalog membership is not a required preflight or a substitute for the media API’s access decision. If the media API denies access, report that rejection and guide the user to check the connection’s model permissions without automatically resubmitting.

### Repeated image work

Use `image --compact` or `image-batch --compact` for short success receipts. Batch items can share prompt sections, parameters and original inputs. After handing off verified originals, acknowledge up to four independent records with `delivered-batch`. For an authorized multi-stage project, [image-plan](skills/puretokens-image/references/production.md) keeps an explicit private creative recipe apart from task records. Use `image-state` to resume a bounded stage, `image-preview` for review only and `image-note` for human decisions. No stage starts automatically. Existing commands and v1 records remain supported.

For repeated edits and batches, [original-image review](skills/puretokens-image/references/visual-review.md) keeps pixels out of the main conversation when an authorized host can run one isolated, read-only reviewer. Other hosts inspect only outstanding originals inline or explicitly report pending checks. A local checkpoint can retain short decisions and findings without a prompt recipe. Changes to original bytes, comparison roles or criteria invalidate reuse. Delivery and final approval are independent. Single images keep the short path. See the [offline measurements](references/image-review-validation.md).

<!-- media-model-catalog:start -->
## Media model catalog

Synchronized with the base model catalog: 2026-12-19T10:50:44.002Z.

This list is an installed selection aid, not a per-request authorization check. Ordinary generation reads only the selected profile; live discovery is limited to explicit requests, profile gaps or rejection diagnosis. Reviewed local compatibility supplements are separately sourced.

README is generated only from base-catalog models with explicit image/video capabilities; it never infers capability from a model name. The installed model index selects a model and only that model's profile carries known parameters; the live catalog is read on demand only for explicit discovery, an installed-profile gap, or post-rejection diagnosis. Before release, refresh from the controlled base catalog and run `npm run release:validate`; the release gate fails when the snapshot is over seven days old.

### Image models

| Model ID | Provider | You can also say | Good for | Example |
| --- | --- | --- | --- | --- |
| `dola-seedream-5-0-pro-260628` | ByteDance | Exact ID only | Image generation | `Use dola-seedream-5-0-pro-260628 to generate an image.` |
| `dola-seedream-5.5` | ByteDance | Exact ID only | Image generation | `Use dola-seedream-5.5 to generate an image.` |
| `gemini-3.0-pro-image` | Google | Exact ID only | Image generation | `Use gemini-3.0-pro-image to generate an image.` |
| `gemini-3.1-flash-image` | Google | Exact ID only | Image generation | `Use gemini-3.1-flash-image to generate an image.` |
| `gemini-nano-banana-2.1` | Google | Exact ID only | Image generation | `Use gemini-nano-banana-2.1 to generate an image.` |
| `gemini-nano-banana-3` | Google | Exact ID only | Image generation | `Use gemini-nano-banana-3 to generate an image.` |
| `gpt-image-2` | OpenAI | `image2` | Image generation | `Use gpt-image-2 to generate an image.` |
| `gpt-image-2.5` | OpenAI | Exact ID only | Image generation | `Use gpt-image-2.5 to generate an image.` |
| `gpt-image-2.5-flare` | OpenAI | Exact ID only | Image generation | `Use gpt-image-2.5-flare to generate an image.` |
| `gpt-image-2.5-sunburst` | OpenAI | Exact ID only | Image generation | `Use gpt-image-2.5-sunburst to generate an image.` |
| `gpt-image-2.6` | OpenAI | Exact ID only | Image generation | `Use gpt-image-2.6 to generate an image.` |
| `gpt-image-2.6-flare` | OpenAI | Exact ID only | Image generation | `Use gpt-image-2.6-flare to generate an image.` |
| `gpt-image-2.6-sunburst` | OpenAI | Exact ID only | Image generation | `Use gpt-image-2.6-sunburst to generate an image.` |
| `gpt-image-2(Sub)` | OpenAI | Exact ID only | Image generation | `Use gpt-image-2(Sub) to generate an image.` |
| `grok-imagine-image` | SpaceXSI | `grok image` | Image generation | `Use grok-imagine-image to generate an image.` |
| `grok-imagine-image-2.0` | SpaceXSI | Exact ID only | Image generation | `Use grok-imagine-image-2.0 to generate an image.` |
| `grok-imagine-image-quality` | SpaceXSI | Exact ID only | Image generation | `Use grok-imagine-image-quality to generate an image.` |
| `qwen-image-3.0` | Alibaba | Exact ID only | Image generation | `Use qwen-image-3.0 to generate an image.` |
| `qwen-image-3.0-pro` | Alibaba | Exact ID only | Image generation | `Use qwen-image-3.0-pro to generate an image.` |
| `seedream-4-0-250828` | ByteDance | Exact ID only | Image generation | `Use seedream-4-0-250828 to generate an image.` |
| `seedream-4-5-251128` | ByteDance | Exact ID only | Image generation | `Use seedream-4-5-251128 to generate an image.` |
| `seedream-5-0-lite-260128` | ByteDance | Exact ID only | Image generation | `Use seedream-5-0-lite-260128 to generate an image.` |
| `wan2.7-image` | Alibaba | Exact ID only | Image generation | `Use wan2.7-image to generate an image.` |
| `wan2.7-image-pro` | Alibaba | Exact ID only | Image generation | `Use wan2.7-image-pro to generate an image.` |

### Video models

| Model ID | Provider | You can also say | Good for | Example |
| --- | --- | --- | --- | --- |
| `grok-imagine-video` | SpaceXSI | `grok video` | Video generation | `Use grok-imagine-video to generate a video.` |
| `grok-imagine-video-1.5-preview` | SpaceXSI | Exact ID only | Video generation | `Use grok-imagine-video-1.5-preview to generate a short video.` |
| `happywan` | Alibaba | Exact ID only | Video generation | `Use happywan to generate a short video.` |
| `happywan-prime` | Alibaba | Exact ID only | Video generation | `Use happywan-prime to generate a short video.` |
| `kling-4.5-preview` | Kling | Exact ID only | Video generation | `Use kling-4.5-preview to generate a short video.` |
| `kling-video-motion-control-v2.6` | Kling | Exact ID only | Video generation | `Use kling-video-motion-control-v2.6 to generate a short video.` |
| `kling-video-motion-control-v3.0` | Kling | Exact ID only | Video generation | `Use kling-video-motion-control-v3.0 to generate a short video.` |
| `kling-video-v3` | Kling | Exact ID only | Video generation | `Use kling-video-v3 to generate a short video.` |
| `kling-video-v3-omni` | Kling | Exact ID only | Video generation | `Use kling-video-v3-omni to generate a short video.` |
| `kling-video-v3-turbo` | Kling | Exact ID only | Video generation | `Use kling-video-v3-turbo to generate a short video.` |
| `kling-video-v4` | Kling | Exact ID only | Video generation | `Use kling-video-v4 to generate a short video.` |
| `magi-2` | Lib-TV | Exact ID only | Video generation | `Use magi-2 to generate a short video.` |
| `MiniMax-H3` | MiniMax | Exact ID only | Video generation | `Use MiniMax-H3 to generate a short video.` |
| `omni-flash` | Google | Exact ID only | Video generation | `Use omni-flash to generate a short video.` |
| `seedance-2.0` | ByteDance | Exact ID only | Video generation | `Use seedance-2.0 to generate a video.` |
| `seedance-2.0-fast` | ByteDance | Exact ID only | Video generation | `Use seedance-2.0-fast to generate a video.` |
| `seedance-2.0-mini` | ByteDance | Exact ID only | Video generation | `Use seedance-2.0-mini to generate a video.` |
| `seedance-2.5` | ByteDance | Exact ID only | Video generation | `Use seedance-2.5 to generate a video.` |
| `seedance-2.5-flash` | ByteDance | Exact ID only | Video generation | `Use seedance-2.5-flash to generate a short video.` |
| `seedance-2.6` | ByteDance | Exact ID only | Video generation | `Use seedance-2.6 to generate a short video.` |
| `seedance-2.6-flash` | ByteDance | Exact ID only | Video generation | `Use seedance-2.6-flash to generate a short video.` |
| `Super Vega 1.0-lite` | Tencent Cloud | Exact ID only | Video generation | `Use Super Vega 1.0-lite to generate a short video.` |
| `Super Vega 1.0-pro` | Tencent Cloud | Exact ID only | Video generation | `Use Super Vega 1.0-pro to generate a short video.` |
| `Super Vega 1.0-pro-fast` | Tencent Cloud | Exact ID only | Video generation | `Use Super Vega 1.0-pro-fast to generate a short video.` |
| `Super Vega 1.0-pro-mini` | Tencent Cloud | Exact ID only | Video generation | `Use Super Vega 1.0-pro-mini to generate a short video.` |
| `Super Vega 1.5-pro` | Tencent Cloud | Exact ID only | Video generation | `Use Super Vega 1.5-pro to generate a short video.` |
| `veo-3.1` | Google | Exact ID only | Video generation | `Use veo-3.1 to generate a short video.` |
| `veo-3.1-fast` | Google | Exact ID only | Video generation | `Use veo-3.1-fast to generate a short video.` |
| `veo-3.1-lite` | Google | Exact ID only | Video generation | `Use veo-3.1-lite to generate a short video.` |
| `viduq3-pro` | Vidu | Exact ID only | Video generation | `Use viduq3-pro to generate a short video.` |
| `viduq3-turbo` | Vidu | Exact ID only | Video generation | `Use viduq3-turbo to generate a short video.` |
| `wan3.0-video` | Alibaba | Exact ID only | Video generation | `Use wan3.0-video to generate a short video.` |
| `wan3.0-video-prime` | Alibaba | Exact ID only | Video generation | `Use wan3.0-video-prime to generate a short video.` |

<!-- media-model-catalog:end -->

## Errors and receipts

Unreadable submission responses, missing task IDs at the declared location, and unsupported ID types or formats have distinct local categories. None alone proves that the server omitted an ID or failed to generate media. Diagnosis uses the executor version in the affected client's original receipt, not another computer's version, and never repeats a paid request just to collect diagnostics.

Machine receipts retain available model, task ID, original operation, state, safe parameters and progress. User-facing replies show only the useful status, actual attachment or actionable failure. Failures include a safe phase, public API code only when explicitly returned, HTTP status when returned, a sanitized message, and an action the user can take. The Skills never expose raw response bodies, request headers/bodies, internal URLs, credentials, or user media.

Error text comes from controlled categories; only recognized public codes
actually returned by the API are retained. Unknown codes and arbitrary server
error text are omitted. GIF validation checks complete frame data; WebM checks
container boundaries, video tracks and blocks. Damaged output is not reused.
Container checks do not replace opening/playing the actual host attachment.
Explicit resume of a reconciliation record reads the same task once, then uses
the newly confirmed status.

## Updating

`puretokens-update` resolves the latest published stable manifest and pins its version, source commit, selector and archive checksums. Fresh installations or executor updates download only the current OS/architecture archive (ten shared Skills, one executor and only the current system's scripts); when an installed executor already matches `executorSha256`, updates download the compact `skills.zip` (`skillsBundle`) instead. Missing assets never fall back to `main` or a source archive. Check-update does not write files or run init. Same-version install/update verifies the selected release's executor checksum and all eleven managed inventories, then returns without archive download, writes or init. Missing/modified files or unresolved transactions stop without automatic repair. Explicit local source sync remains available for maintainers.

Client count does not multiply installations. Only the selected client's supported Skill root is written; clients that already use that same root share its ten Skills and one executor. The platform package retains small host references for compatibility, not other clients' applications or separate per-client executors. On-demand guidance reads a short index and only `references/hosts/<bound-host>.md`; media delivery reads shared rules plus `references/delivery/<bound-host>.md`. Installation paths never select credentials. Separate roots are not automatically merged or migrated, and local customizations stop overwrites.

A fresh installation or actual update still runs init automatically, with at most two read-only requests sharing one 20-second deadline and no automatic retry. File synchronization and connection verification are reported separately; an init timeout does not roll back installation, trigger reinstallation or prove an invalid credential. A versioned synchronization receipt confirms a completed installation; a same-version verification receipt confirms the existing installation without changing files.

The source sync scripts are `runtime/puretokens-skill-install.sh` for macOS/Linux and `runtime/puretokens-skill-install.ps1` for Windows. They install, verify, and place the platform executor; users do not need Node, npm, Python, Go, or a package manager.

Each managed directory has a `.puretokens-managed.json` inventory of files and
checksums. Updates and interrupted recovery stop on added, changed or missing
files and symlinks, preserving existing contents. An unmarked directory
must match the current official source exactly; a matching name or self-reported version/hash is
insufficient. Inventories detect accidental edits, not malicious local tampering.

After a fresh installation or actual version update, the installer automatically runs `init`; an intact same-version shortcut does not. It performs a non-billable fixed `/v1` identity check followed by one authenticated `/v1/media/models` request within a shared 20-second deadline without displaying credentials or host configuration, then prints a compact result, host-specific examples and the local help entry. If verification does not complete, it reports a sanitized reason such as no active matching connection, missing credential, API rejection with its HTTP status, network failure, or an unconfirmed API identity; it never prints the configured URL, provider, or key. Ask to initialize Pure Tokens Skills or verify authentication to run `init` again explicitly. A general current-connection or authentication check also uses `init` once; only an explicit fixed-API public identity request uses `connection`. Installation diagnostics use `doctor`. Product introductions, getting-started questions and usage help read the [local guide](skills/puretokens-update/references/usage-guide.md) without requiring a host or configured connection, running the executor, reading credentials, using the network, installing anything or creating a paid task. Static help does not promise current models or prices. Choose one intent without chaining redundant checks.

## Development validation

Optional anonymous completion reporting is disabled by default. Explicit
`PTP_OPERATIONS_RECEIPTS=1` enables bounded installation, verified connection
and execution event counts, without account IDs, credentials, prompts or
configuration. Failed reporting never changes the operation result. See
[the receipt contract](references/operations-receipts-contract.md) for the
one-second send budget and the distinction between submission and delivery.

Maintainers can run:

```bash
npm run check
npm run release:validate
```

Maintain shared guidance in `references/desktop-hosts.md`,
`references/skill-fragments/host-binding.md` and the host registry, then run
`npm run docs:sync-guidance`. It generates the short host index, per-host
execution references and conditional delivery references once under
`skills/puretokens-update/references/` so all Skills stay compact while sharing
consistent host-binding headers and entrypoint hashes.
The engineering gate checks generated content, nested packaged links and stale
host files, while preserving explicit host binding and entrypoint hashes.
No user runtime is added.

PNG/JPEG download and reuse validate pixel data with a 71,303,168-pixel decode
limit. WebP checks complete containers and nonempty image chunks, not full
codec decoding. Model queries and submissions share combination rules; live
queries do not rewrite profiles or automatically relax installed enum/range
limits. Changed declarations require a compatible stable update.

## Executor receipts and acceptance

Session payloads can be compacted locally when a host exposes a conversation snapshot replacement hook. Run `puretokens-api session-compress --request <absolute-session.json> --output <absolute-compact.json>` immediately before the host builds its upstream request. The default 50 MiB threshold leaves smaller snapshots byte-identical, replaces repeated media/Base64 and old tool output with bounded references, removes credential-shaped fields, and stops safely if the compact snapshot still exceeds the threshold. This helper has no network or credential access and cannot rewrite a host history that the host does not expose.

The streamlined asynchronous command flow is one-step `image` / `video` (submit → persist task record → bounded 90-second wait → auto-download verified bytes) and unified `resume --record <file> --output-dir <dir>` for any remaining wait or retrieval. Legacy step-by-step commands (`submit` → `wait`/`status` → `content` → `delivered --method <attached|rendered_inline|path_presented>`) remain supported for existing task records. No per-generation balance, init, or catalog preflight is added, and `path_presented` never claims native attachment delivery. Request JSON files replace interactive stdin; see each media Skill’s executor-usage reference.

Balance uses the same API-key route as the official CC Switch integration: `GET https://console.puretokensx.com/api/product/console/api-keys/usage`, followed by one public `/api/product/console/status` read for the USD conversion ratio. No browser login is required. An unlimited Key returns account wallet balance; a limited Key returns its own remaining allowance. The default reply is one concise amount with its scope, without subscription quotas. Legacy billing placeholders are never used as money. Queries stop after at most two GETs within 30 seconds; failures show an actionable reason without inventing an amount.

The executor adds a missing `sk-` prefix in memory for this balance request, as CC Switch does during import. It leaves user configuration and media authentication unchanged. If balance returns 401/403 while other calls work, the Skill reports a balance-specific rejection and preserves the working connection.

`references/host-acceptance.json` distinguishes tested credential fixtures from real host acceptance. Local automated checks do not prove Windows/macOS host attachment delivery.

Follow `references/host-acceptance-guide.md` for the full host acceptance cases.
`npm run acceptance:validate` checks host/OS versions, executor hashes, evidence
files and outcomes. Checks without actual evidence remain pending.

Explicit request checks use `preflight` without submitting media. `doctor` combines local installation diagnostics with read-only connection checks; help-only questions read the installed usage guide without network access. Neither is a routine generation preflight. Optional task records in a user/workspace location support same-task resume and delivered-index tracking; they contain no credentials, prompt, reference URLs or media bytes.

Recorded image requests save a random submission UUID before upload. A compatible gateway can return the original task after a timeout through one read-only lookup. A miss, unavailable gateway or mismatch leaves the outcome unknown. Keep the record and use `resume` on explicit continuation. New requests receive new IDs and may incur new charges. Legacy requests without records, videos and audio do not have this recovery path. Exact media quotations remain unavailable.

Large uploads have a 12-minute request limit including a 120-second response-header allowance. An interrupted conditional R2 PUT may retry once before task creation. The generation wait budget is separate. A confirmed HTTP 400 `request_body_incomplete` means this upload failed before task creation.

ZCode: `--host zcode`; an absolute `ZCODE_DATA_BASE_DIR` selects `<base>/.zcode/skills`. One uniquely enabled Pure Tokens connection is required. This does not identify the conversation model; remote workspace Skill sync does not supply the executor or connection.

Maintainer build verification uses the exact toolchain in `runtime/executor/build-config.json`. `npm run executor:build` records source/build input identities and six artifacts; `npm run validate` checks them. `npm run release:validate` also rebuilds all six platforms into temporary directories and compares bytes. End users need neither Go nor Node.

Verified output reuse requires an explicit task record with matching file SHA-256, byte count and media type. Legacy records can resume the same task, but files without proofs must be preserved and fetched again into another output directory. Native image/video handoff remains a separate real-host acceptance item.

## License

MIT — see [LICENSE](./LICENSE). This license covers the skill text and code in
this repository only; it does not cover the Pure Tokens product or service.
