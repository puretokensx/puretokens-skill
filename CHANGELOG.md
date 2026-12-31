<p align="center">
  <strong>English</strong> · <a href="./CHANGELOG.zh-CN.md">中文</a>
</p>

# Changelog

## 2.6.1 - 2026-12-31

- Install and update from GitHub first. On network, TLS handshake or server failure, use the official Console mirror. Verify the selected version, size and SHA-256 before running the bootstrap.

## 2.6.0 - 2026-12-24

- Synced the December 24 media catalog. Added Muse 2.0 images and video, Grok Imagine Video 1.5 and updated Grok Imagine Image 2.0. Validate ordered references, frame budgets and resolution choices before submission. Keep existing task identities when models leave selection.
- Clarified image recovery after temporary retrieval failures and oversized requests. An HTTP 413 alone cannot establish billing status.
- Fixed `session-compress` to preserve all JSON values and the source file. It only removes insignificant whitespace above 50 MiB. It writes no replacement if that is insufficient.

## 2.5.0 - 2026-12-24

- Added the offline `puretokens-api session-compress` helper. Host integrations can compact a full exported conversation only when its serialized snapshot exceeds 50 MiB, replacing repeated media/Base64, old tool output and sensitive fields with bounded references while retaining recent decisions and task identity. The original snapshot is preserved, and an output that remains oversized stops before any upstream request.

- Added original-image review with a read-only input path, bounded findings, partial recovery and optional isolated host review. Delivery and creative approval remain separate.
- Extended continuous image projects with lightweight references, pending records, explicit decision reversals and cross-session recovery without replaying full image history.
- Recorded image submissions save an ID before upload. Compatible gateways can recover a lost receipt without a second generation POST. An inconclusive lookup leaves the outcome unknown.
- Supported image, video and audio references prefer direct uploads. Large transfers have a separate upload budget, and interrupted conditional uploads can retry once.
- For supported local GPT 2.6 edits, only originals use direct upload. The PNG mask travels inline, with multipart fallback before submission. Image header, pixel limit and mask errors now have separate guidance.

## 2.4.1 (unreleased)

- Added local original-image review with a read-only input command, bounded findings, partial recovery and an optional isolated host reviewer. No additional generation requests or client settings are required.
- Extended project notes to track references, pending records and explicit reversals. Preserved same-task recovery, original files and separate delivery confirmation.

## 2.4.0 - 2026-12-19

- Added `seedance-2.6`, `seedance-2.6-flash` and `kling-4.5-preview` with model-specific duration, resolution, audio and reference checks. A lone end frame cannot silently become the start frame.
- Added shared image requests, local versioned prompt sections, dependency-aware stages and project checkpoints. New local review and handoff commands keep technical completion separate from creative acceptance.
- Added compact success receipts, optional local metrics and offline image validation. Original reference image bytes are preserved during transport. Updated the installed catalog and documented image expiry and recovery.

## 2.3.0 - 2026-12-13

- **Full `stepaudio-3-gen-preview` `POST /v1/audio/generate` Alignment**: Enabled structured `scripts` (`[{speaker?, text}]`, total text up to 1,000 Unicode characters) alongside global `instruction` (up to 500 Unicode characters, at least one required), optional `roles` (`[{name, description}]`, total up to 500 Unicode characters), `speed` (`0.5–2`), `volume` (`0.1–2`), `sample_rate` (`8000`/`16000`/`22050`/`24000`/`48000`), `text_normalization` (`standard`/`enhanced`), and `pronunciation_map` (JSON object up to 4,096 bytes) across the native executor, JSON schemas, and audio Skill documentation.
- **StepFun `stream_format` Fix**: Omitted `stream_format` on `stepaudio-3-gen-preview` upstream requests so `wav` and `mp3` responses never trigger StepFun's streaming-mode WAV HTTP 400 rejection, while preserving `stream_format=audio` for ElevenLabs models.

## 2.2.0 - 2026-12-12

- **404 / `model_not_found` Group Guidance**: Extended `models --groups` troubleshooting guidance across `puretokens-api` error guidance, `model-groups.md`, and `puretokens-audio` so `model_not_found` / HTTP `404` and `model_not_allowed` / HTTP `403` errors present two clear resolution paths: adding the required group in Pure Tokens Switch or binding a model-scoped supplementary API key locally.
- **Model-Scoped Supplementary API Keys (`auth set|status|clear --name --models`)**: Added local per-model profile storage (`~/.puretokens/connections/<host>.d/<profile>.json` on POSIX / `%LOCALAPPDATA%\puretokens\connections\<host>.d\<profile>.json` on Windows) supporting exact model IDs and longest `prefix*` matching (fail-closed on ties/corruption, zero multi-key network probing), with `auth_profile` + `connection_id` task-record locking so async `resume` / `wait` / `redeliver` and `image-batch` items always stay pinned to the original submission credential.

## 2.1.0 - 2026-12-12

### Features
- **Bounded Multi-Image Batch Generation (`puretokens-api image-batch`)**: Added an image-only batch subcommand (`runtime/executor/image_batch.go`, `runtime/executor/main.go`) supporting `2–4` independent `generate`/`edit` image items in a single invocation (video, audio, and other modules remain single/serial; requests >4 images split cleanly per batch after delivery).
  - **All-or-Nothing Offline Preflight**: Validates `--output-dir`, every item's model/parameters/attachments, and unique non-existing `record_path` values before issuing any HTTP request (`--dry-run` validates and returns `batch_status: "validated"` with 0 POSTs).
  - **Independent Task Records & Immediate Circuit Breaker**: Persists an independent atomic `taskRecord` per submitted item and halts remaining submissions (`not_submitted`, 0 POSTs) immediately on `401`, `402`, `403`, `429`, `5xx`, transport failure, or `unknown` submission outcome.
  - **Shared 90s Parallel Polling & Per-Item Resume**: Polls accepted pending items together in one bounded 90-second window, downloads/verifies completed artifacts immediately as they finish, and emits per-item `resume --host <id> --record <path> --output-dir <dir>` `next_command` hints without spawning concurrent executor processes or leaking prompts/credentials.
- **Schemas, Tests & Skill Guidance**: Added `schemas/image-batch-request.schema.json` and `schemas/image-batch-receipt.schema.json`, updated `schemas/support-summary.schema.json` (`image-batch` allowlist), added Go unit & contract fixture coverage (`runtime/executor/image_batch_test.go`, `runtime/executor/schema_examples_test.go`, `test/executor-schema.test.mjs`), and updated `puretokens-image` entrypoints (`SKILL.md`, `references/workflows.md`, `references/executor-usage.md`).

## 2.0.0 - 2026-12-12

### Breaking Changes
- **Merge `puretokens-connection` into `puretokens-update` (11 → 10 Skills, 12 → 11 managed inventories)**: Onboarding, connection setup/diagnosis guidance, and Skill install/update now live together in `puretokens-update`. Upgrading existing installations cleanly retires verified legacy `puretokens-connection/` directories via manifest inventory checks.
- **Centralize host execution & delivery references**: Consolidated duplicated `hosts/*`, `delivery/*`, `desktop-hosts.md`, `host-delivery.md`, `host-errors.md`, `unsupported-hosts.md`, and `claude-mapped-connection.md` documents into a single maintained copy under `skills/puretokens-update/references/`, cutting installed `skills/` footprint roughly in half (`~2.9 MB → ~1.4 MB`).
- **Streamlined `SKILL.md` entrypoints**: Inlined default model selections (`gpt-image-2.6`, `MiniMax-H3`, default audio models) into `SKILL.md` and removed legacy step-by-step `submit`/`wait`/`content` boilerplate from top-level instructions (legacy CLI flags remain compatible).

### Features & Enhancements
- **8K Image Verification Ceilings**: Raised `puretokens-api` `maxImageBytes` (`25 MiB → 50 MiB`) and `maxDecodedImagePixels` (`32 MiPixels → 68 MiPixels`) to validate and download `8192×8192` 8K square images (`runtime/executor/main.go`, `runtime/executor/media_validation.go`, `runtime/executor/reviewed-media-policy.json`).
- **Executor Request Cleanup & Host Fallback**: Added `--delete-request` to `puretokens-api` to clean up temporary JSON request files on completion, and wrote `defaultHost` into `runtime.json` for exclusive single-host roots (`puretokens-skill-install.{sh,ps1}`).
- **Bounded Official Mirror Fallback in Fetch**: Allowed `puretokens-skill-fetch.{sh,ps1}` to fall back once to `https://console.puretokensx.com/releases/puretokens-skill/latest/release-manifest.json` on GitHub `timeout`, `dns_failure`, or `connection_failure` (strictly stopping on permission, TLS, 4xx, or checksum failure), and updated both README install prompts.
- **Unified Sync Diagnostics & Gateway R2 Errors**: Wired `mergeSyncFailureAction` across synchronous `audio`, `evaluation`, and `retrieval` routes, added `models --groups` hints on `403` / `model_not_allowed`, `auth status` / `auth set` hints on `401`, and explicit handling for `invalid_reference_media` and `media_upload_ticket_error` (`runtime/executor/error_guidance.go`, `runtime/executor/public_errors.go`).
- **Live Catalog Sync (54 Models)**: Synced `https://console.puretokensx.com/api/product/docs/model-catalog`, adding `gemini-nano-banana-3` (8K + `local_file_data_url`), `happywan`, `happywan-prime` (with unreviewed `native_generation` safely restricted while keeping all flat video operations), and `seedance-2.5-flash`.
- **Zero-Starting-Point Switch Pack & Multilingual UX**: Added guided creative co-creation in `puretokens-switch-pack` when users ask for a `.zip` drama/MV package without an existing script, added user-language reply alignment in `puretokens-balance`, `puretokens-update`, and `puretokens-switch-pack`, and surfaced multilingual TTS model hints in `puretokens-audio`.

## 1.0.13 - 2026-12-05

- Add native API-key direct R2 presigned upload support in `puretokens-api` (`runtime/executor/direct_upload.go`, `runtime/executor/main.go`): after local image/video compression, the executor requests a presigned PUT ticket from `POST /v1/media/uploads`, streams the exact compressed bytes directly to Cloudflare R2 (`PUT` with `upload_headers` and exact `Content-Length`, strictly omitting `Authorization: Bearer`), and submits an `application/json` generation/edit request with the opaque owner-bound `ptp_ref_v1_...` `asset_id` (preserving single-string vs array field shapes across image/video routes and never persisting `upload_url` or `asset_id` in task records or receipts).
- Preserve full backward compatibility: if `POST /v1/media/uploads` is unavailable (e.g., pre-upgrade gateways or R2 disabled), returns an unsupported MIME type, or the direct R2 `PUT` fails, `puretokens-api` seamlessly falls back to the existing `multipart/form-data` upload path.

## 1.0.12 - 2026-12-04

- Surface the serial-submission rule directly in the top-level entrypoints of `puretokens-image`, `puretokens-video`, and `puretokens-audio` (`SKILL.md`) so host agents submit independent media items sequentially instead of firing concurrent executor bursts in a single turn.
- Preserve byte-identical Go executor binaries (`executorSha256` unchanged from `1.0.11`) so existing `1.0.11` installations update via the compact `skills.zip` bundle only.

## 1.0.11 - 2026-12-04

- Expand reference video compression in `puretokens-api` (`runtime/executor/upload_transport.go`, `runtime/executor/main.go`) into a cross-platform 3-tier pipeline for videos > 8 MiB: (1) `ffmpeg` when installed (all containers), (2) zero-install OS-native hardware transcoders on macOS (`/usr/bin/avconvert`) and Windows 10/11 (`powershell.exe` + WinRT `Windows.Media.Transcoding.MediaTranscoder`) for `.mp4`/`.mov`/`.m4v`, and (3) synchronous pre-flight fail-fast when an uncompressed video still exceeds the 50 MiB direct-upload safety ceiling (`not_submitted`, zero network wait, actionable guidance to compress, install `ffmpeg`, or pass a public HTTPS URL).
- Add HTTP `402` wallet/recharge fallback guidance (`https://console.puretokensx.com/wallet`) in `runtime/executor/error_guidance.go`, and add safe onboarding guidance (`https://console.puretokensx.com`, Pure Tokens Switch, or local-terminal `puretokens-api auth set --host <host>`) for missing-key / missing-record / unsupported-adapter local diagnostics while preserving all non-destructive guardrails.

## 1.0.10 - 2026-12-04

- Add zero-dependency in-memory reference image optimization in `puretokens-api` (`runtime/executor/upload_transport.go`): opaque non-mask PNGs > 1 MiB and oversized (> 2048px) JPEGs are proportionally downscaled to ≤ 2048px and re-encoded as JPEG (q=88) in memory before upload (cutting 2K/4K reference uploads and R2 staging storage by ~5–10x without modifying files on disk; masks, transparent PNGs, and images ≤ 1 MiB remain byte-for-byte unchanged).
- Add opportunistic reference video compression for videos > 8 MiB when `ffmpeg` is already available on the host (transcoding to a compact temporary ≤ 1080p H.264/AAC MP4 and cleaning up immediately after upload; falls back silently to original bytes when `ffmpeg` is absent), and raise large-upload `ResponseHeaderTimeout` from 90s to 120s.

## 1.0.9 - 2026-12-03

- Fix large media upload timeouts in `puretokens-api` (`runtime/executor/upload_transport.go`): force HTTP/1.1 with 64 KiB write/read buffers for `multipart/*` and ≥ 256 KiB `POST` uploads (avoiding HTTP/2 single-stream flow-control stalls on cross-border/proxied uplinks) and separate upload time from the 90-second post-upload `ResponseHeaderTimeout` (5-minute overall upload ceiling; small requests remain at 90 seconds).
- Add interactive TTY prompt and completion guidance on `stderr` for `puretokens-api auth set --host <id>` while keeping `stdout` pure JSON for piped/scripted invocations.
- Retire the custom `.swpkg` extension as well as raw folder / bare `switch.manifest.json` import flows in `puretokens-switch-pack`, standardizing the entire import/export/merge workflow on standard `<project>.zip` archives (`switch.manifest.json` + `assets/` packaged via native `zip -r` or PowerShell `Compress-Archive`, zero Python).

## 1.0.8 - 2026-12-03

- Allow installing and updating Skills for any third-party Skill-capable client via a custom lowercase `--host <id>` (`[a-z0-9][a-z0-9-]{0,63}`) paired with an explicit absolute `--target <dir>` in `puretokens-skill-fetch.{sh,ps1}` and `puretokens-skill-install.{sh,ps1}` (without guessing global directories). Combined with `puretokens-api auth set --host <id>`, any custom client can now use all 11 Pure Tokens Skills without waiting for a dedicated host adapter.
- Preserve byte-identical Go executor binaries (`executorSha256` unchanged from `1.0.7`) so existing `1.0.7` installations update via the compact `skills.zip` bundle only.

## 1.0.7 - 2026-11-29

- Add the official `puretokens-switch-pack` Skill and zero-Python Node validator (`schemas/switch-manifest-v1.schema.json`, `scripts/validate-switch-pack.mjs`) for Pure Tokens Switch v2.0/v1.0 open project packages (`mv`, `comic_drama`, `short_film`, `merge` / `.swpkg` round-trip), aligned with Switch's Rust `standard_manifest.rs` and `drama_mv_ass.rs` (`schema_version` `2.0`/`1.0`, 300-node/600-edge DAG limits, `project.creation_mode`, `default_models.{image_group,video_group}`, `episodes[].export_settings`, per-shot `mood`/`gen_duration_sec`/`video_mode`/`video_model`/`video_group`, `end_keyframe_id`, `transition_out`, `lip_sync`, `impact_words`) and encoding the four production quality rules (pure single-shot, physical motion/muscle state, acyclic DAG `ref_asset_ids`, non-overlapping single-screen `impact_words`).

- Add streamlined one-step commands (`image`, `video`, `generate` with `--output-dir` and `--dry-run`) that submit once, atomically persist the task record, wait one bounded 90-second foreground window, and auto-download verified bytes; upgrade `resume --output-dir` to finish waiting, downloading, or local proof verification in one call, and add `models --groups`. Legacy step-by-step commands remain compatible.
- Replace the C-transpiled SQLite dependency with a hardened pure-Go read-only SQLite 3 + WAL reader (`ReadAt` paging, key-filtered overflow skipping for large `state.vscdb` rows, rollback-journal/UTF-16 rejection, and post-read stability verification), cutting executor binaries by ~32% (~12 MB to ~8 MB) and platform archives to ~3.8–4.3 MB.
- Decouple the release version from Go linker flags (reading dynamically from sibling `runtime.json`/`manifest.json`) so pure Skill/catalog releases preserve `executorSha256` and `update` downloads only the compact ~794 KB `skills.zip` bundle.
- Converge foreground `wait` windows to 90 seconds with clean `SIGINT`/`SIGTERM` trapping while preserving total default wait budgets (3 windows / ~4.5 min for images; 7 windows / ~10.5 min at 4 reads/window for video and async audio; up to 10 windows with explicit `wait_until_complete=true`), require explicit `--method <attached|rendered_inline|path_presented>` on CLI `delivered`, and emit executable `next_command` hints.
- Add per-host unified connection fallback (`references/unified-connection-contract.md`: `~/.puretokens/connections/<host>.json` / `%LOCALAPPDATA%\puretokens\connections\<host>.json`) after checking the host's own live configuration (so manual edits, CC Switch, and Switch standard Apply always take precedence and never get shadowed), plus local terminal-only `puretokens-api auth set|clear|status --host <host>` (stdin-only, `0600`). In 1.0.7, the executor reads this file and users can manage it locally via `puretokens-api auth`; Pure Tokens Switch still writes each host's native config (and Claude Desktop's `puretokens-skills-connection.json`), with automatic Switch writer support planned for a subsequent Switch release. Focus real-host verification on five flagship hosts (`codex`, `claude-desktop`, `deepseek-harness`, `zcode`, `opencode`) and add `npm run smoke:host`.

## 1.0.6 - 2026-11-17

- Accept bounded PNG/JPEG data images inside explicitly requested GPT 2.6 SVG output, preserving original bytes through download and local recovery. Keep MIME/full-decode, pixel, XML/CSS and external-resource safety checks; this does not diagnose unrelated raster download stalls.
- Refresh the public image catalog with exact `dola-seedream-5.5` and `gemini-3.1-flash-image` profiles, preserving their distinct edit routes and URL/local-reference limits. Defaults remain `gpt-image-2.6` and `MiniMax-H3`.
- Add a separately labeled reviewed `seedance-2.5-flash` profile: 4-30 integer seconds, 480p/720p, explicit ratios and declared frame/reference transports. This profile does not enable the model for an account or imply public catalog availability.

- Add an image-only, same-task temporary download-link fallback after eligible content-transfer failures. The executor requests one 10-minute API-origin link without fetching media, changing the task record or claiming attachment delivery. Requires the matching gateway endpoint; no regeneration, automatic retries, new runtime or audio/video expansion.

- Correct local PNG/JPEG/WebP image-edit multipart Content-Type from verified file bytes while preserving original references, masks and ordering.
- Stop rejecting unchanged TRAE connections for display or generation preference edits. Preserve account-scoped receipt, endpoint, authentication, credential and transaction checks. Allow reviewed Oh My Pi model/tool preferences, filters retaining the saved default and unrelated dotenv assignments; reject path/profile/credential overrides and malformed files without importing values or changing host configuration.
- Align Windows Claude Desktop third-party credential lookup with Switch's Local AppData directory, including redirected roots. Do not read stale Roaming copies or fall back when Local AppData is missing. Other desktop hosts retain their existing paths.
- Simplify Claude Desktop mapped credentials: v2 removes profile fingerprints and fixed profile IDs, matching only the existing local connection token before using its dedicated Key. Formatting, custom profile IDs and unrelated preferences no longer block an unchanged connection, including during concurrent reads. Preserve strict legacy v1 checks, private-file protection and task connection identity. Switch maintains this record automatically through Apply; no user-managed fingerprint, server change or additional runtime. Release the compatible reader before the matching writer.

## 1.0.5 - 2026-11-15

- Add privacy-safe download progress to media retrieval receipts: received bytes, expected length when known, first-byte and last-progress timing, normal read completion, and local file verification. No URLs, credentials, media contents or local paths are included in this diagnostic block.
- Clarify repeated retrieval failures: preserve the original task and escalate existing sanitized evidence instead of repeatedly requesting continuation. Generation, download timeouts and automatic retry behavior remain unchanged; local file verification does not claim client attachment delivery.

## 1.0.4 - 2026-11-10

- Send the selected image model's declared default dimensions in new generation and editing requests instead of using them only during validation. GPT 2.6 supplies `1K` and `1:1` when omitted; explicit dimensions and each model's size rules remain authoritative.
- Preserve effective safe dimensions in new receipts and task records without changing existing-task recovery, model selection, quality, output count or retry behavior. No additional user runtime or preflight request is required.

## 1.0.3 - 2026-11-08

- Correct installed host guidance for capabilities shipped in 1.0.0, including the six additional CLI hosts, Oh My Pi, MiniMax Code CLI and conditional Claude Desktop mapped connections. Synchronize every self-contained Skill without changing connection checks or claiming real-host acceptance.
- Carry forward the post-1.0.2 lightweight installation/media instructions and verified same-invocation download metadata/route reuse. Preserve checksums, failure boundaries and same-task recovery.
- Add reviewed Voyage float embedding controls and Wan native public file/link inputs, and refresh installed media selection without changing defaults or historical task recovery.

## 1.0.2 - 2026-11-08

- Recover official release downloads from HTTP 502/503/504 through one anonymous GitHub asset API request for the same verified version. Preserve checksums, existing files and bounded failure handling; do not require a token or new runtime.
- Use verified official API assets for initial bootstrap instructions and anonymous publication checks. Keep permission, TLS, timeout, rate-limit and integrity failures terminal.

## 1.0.1 - 2026-11-08

- Restrict model catalog receipts to reviewed public schema fields, preserve current model parameters, and reject unreviewed metadata during catalog/profile publication. Keep actual API validation and existing-task recovery unchanged.
- Minimize public acceptance records and add privacy regression checks.

## 1.0.0 - 2026-11-08

- Establish the 1.0 release without changing the fixed API, credential isolation or existing-task recovery contracts. Correct Windows test fixture ownership/ACLs and consume attachment request bodies so platform verification does not leak file handles.
- Include the MIT license in every platform archive and verify its exact source bytes and versioned provenance.

- Shorten install and special-media entry guidance; reuse one host-specific activation example after same-version verification without downloading, writing or repeating init. Split release metadata/archive timeouts, report safe download stages and bound stalled curl transfers. Add sanitized new-request media validation with a one-time intent-preserving assembly correction, preserve existing/unknown task boundaries, and choose new retrieval filenames only inside an already authorized directory. Keep native delivery and independent video/tail-frame indexes; no new user runtime or automatic paid retry.

- Split installed all-client manuals into a short index and per-host execution/delivery references, with one common native delivery protocol per Skill. Preserve host-neutral shared roots, one platform executor and explicit current-host credentials. Add generated-file/link/stale-host checks and shared-root no-op/upgrade/customization regressions; do not install other clients, migrate separate roots or add a runtime dependency.

- Add Qwen Code, CodeBuddy Code, Copilot CLI, Factory Droid and MiMo Coder installation/credential adapters, plus conditional local Codex-backed Paseo support. Keep same-host Key isolation, reject ambiguous/overridden connections, preserve harmless preferences and reuse existing dedicated API commands. Sync host contracts and synthetic macOS/Windows writer fixtures. Antigravity CLI remains unsupported.

- Set the image default to exact `gpt-image-2.6` and the embedding default to `qwen3.7-text-embedding`. Preserve explicit choices, existing task identities and the `MiniMax-H3` video default; keep request model IDs explicit.
- Preserve explicit image output formats across retrieval and recovery, including original GIF bytes and attachments. Reject mismatched static output without resubmitting; allow explicitly requested same-index recovery into a new directory without overwriting old files.
- Add reviewed GPT 2.6 JSON editing with HTTPS originals and one local PNG mask, including the missing-installed-profile path.
- Add explicit GPT 2.6 static SVG file delivery with bounded security validation, reviewed Super Vega Pro video/tail-frame artifacts with independent recovery, and strictly validated native Kling contents/settings/options for six exact IDs. Reuse existing resource IDs without resource creation, voice cloning or realtime voice. Audio translation remains unexposed until an exact-model protocol is confirmed.

- Refresh current image/video model profiles and parameter limits; add reviewed Kling flat operations and remove retired Kling IDs from new-task selection without changing historical recovery.
- Preserve typed local image/frame references through bounded in-memory JSON encoding. Add dedicated asynchronous Gemini TTS/Lyria tasks with same-task recovery, validated WAV/MP3 delivery and no automatic resubmission.

- Add Claude Desktop mapped Skills authentication from the same client's Switch-applied connection record. Bind it to the active profile and media task connection identity; preserve direct profiles and stop on changed credentials without resubmission. No borrowed host Keys, credential exchange, new proxy or additional consent dialog.

- Bound same-task media retrieval to a 90-second response-header wait and a 30-second body-read idle interval while retaining the 10-minute total transfer ceiling. Preserve timeout errors during media-prefix reads, separate response waiting from body timing, and explicitly stop automatic retries after download failures. No new submissions, credentials or transports are introduced.

- Align MiniMax installer directory trimming with credential resolution and preserve pending CLI legacy migration without creating a new default root. Extend per-host dedicated-call fixtures to embeddings/rerank and verify local audio/evaluation/retrieval results.
- Align Oh My Pi named profiles, validated configuration roots and explicit ordered YAML overlays across installation, doctor and credential resolution. Add profile isolation, no-fallback and dedicated-route fixtures; reject unconfirmed project dotenv selection.
- Add Oh My Pi and MiniMax Code CLI saved-default adapters, independent installation entries and strict unsupported-scope handling.
- Accept the strict legacy flat DSH credential-reference store without migration or environment fallback.
- Synchronize Wan 3.0 video aspect ratios with the production catalog; keep the current image and video defaults.
- Legacy Claude mapped profiles without the new companion and Antigravity process-only credentials stop locally with a specific explanation, never an installation-failure claim or another-host fallback.

## 0.19.8 - 2026-10-24

- Synchronize the production media catalog with the dedicated Kling V3/Turbo and Super Vega declarations, preserving reviewed parameter limits and current defaults.
- Update installation and connection guidance for the current Switch clients, including Claude Desktop and Grok Build, and distinguish DeepSeek Bot from supported Harness hosts.
- Keep separately requested images as independent deliverables, with a prompt, task record and attachment for each brief; preserve completed items after interruption instead of substituting a collage or repeating delivered work.
- Separate existing icon/image lookup from paid generation, and preserve requests for one composed image.

## 0.19.6 - 2026-10-21

- Add TRAE installation and read-only Switch connection support, stopping safely when the client edition or saved connection is ambiguous.
- Align ChatGPT display names with the existing Codex host and configuration paths.
- Refresh model selection from the production catalog, use exact `MiniMax-H3` as the video default and remove `minimax_h3` and `seedance2.0` from new selections without changing existing tasks.
- Add 11 reviewed Kling, Vidu, MiniMax-H3 and Super Vega video profiles, preserving exact model IDs and validating reference combinations and parameters before submission.
- Add dedicated audio adapters for nine ElevenLabs models covering speech, transcription, sound, synchronous music and voice change, while keeping StepFun asynchronous music unchanged.

## 0.19.5 - 2026-10-18

- Add text embedding and reranking Skills that save vectors as JSONL and relevance rankings as JSON.
- Install all ten Skills together and include the new capabilities in the installation completion summary.
- Add both Wan 3.0 video models and Grok generation ratios `21:9` and `5:2`, keeping the current image and video defaults.
- Remove `grok-imagine-image-2.0` from new model selection while preserving recovery and delivery of existing tasks.
- Correct Grok video editing options so unsupported models and parameters stop before submission.
- Update client compatibility and Switch setup guidance for dedicated models.

## 0.19.4 - 2026-10-15

- Keep installation prompts short while the installer handles client/platform selection, checks, initialization and result guidance.
- Detect supported native client launchers without reading configuration; preserve confirmed clients and stop for one selection when the host is ambiguous.
- Report sanitized download/write failures and keep completed installation separate from connection verification.
- Restore interrupted Windows installations correctly with both Windows PowerShell 5.1 and PowerShell 7 transaction-plan parsing.
- Isolate installer tests from inherited OpenCode directories and cover legacy JSON-array behavior offline.

## 0.19.3 - 2026-10-15

- Extend bounded host detection to native Grok Build and Qoder CLI launchers. Preserve confirmed clients; ambiguous launchers require one explicit selection.
- Report sanitized local download/write/sync failures with their phase, installation state and next step; distinguish verified transaction recovery from unknown file state.
- Keep committed installation successful when init cannot launch, times out or cannot capture output. Accept verification only with successful identity and credential evidence.
- Keep installation prompts short and synchronize update instructions, contracts and offline Shell/PowerShell regression coverage.

## 0.19.2 - 2026-10-15

- Reduce the copyable installation prompts to three lines containing only the task, official stable entry and install operation. Keep client/platform selection, verification, initialization and failure guidance in the installer and installed instructions.
- Request Octop's missing workspace target before release downloads or installation writes, preserving explicit client and directory choices.

## 0.19.1 - 2026-10-15

- Shorten both installation prompts and download the official stable fetch directly, without first fetching README.
- Let fetch attempt current-client detection through at most eight direct launcher names and parent IDs. Explicit native Codex/OpenCode launchers are recognized; unknown interpreters/editors stop for client confirmation before release downloads or installation writes.
- Preserve explicit host/custom-target selection, platform checksum verification, safe updates and the separate connection-verification result.
- Use a new distribution version without overwriting 0.19.0.

## 0.19.0 - 2026-10-14

- Restore stable installation and update downloads from `puretokensx/puretokens-skill`, including upgrades from the previous repository, with verified packages for macOS, Windows and Linux.
- Add local installation inspection and explicitly requested repair while preserving customizations and unknown files.
- Offer compatible image/video models after eligible failures, with current-connection evidence and confirmation before any new paid task.
- Show exact-model group guidance using live Switch names while preserving existing group selections.
- Preserve terminal failure reasons across sessions and support explicit delivery of an existing task's result again, reusing verified local files when available.
- Answer product introductions and getting-started questions from local help, and distinguish connection verification from public API identity checks.
- Provide client-specific loading steps, concise usage examples and clearer delivery guidance for images, video, speech and music.
- Refresh 29 image/video profiles against the current public catalog, including updated GPT Image limits, H3 parameters and same-task delivery of up to eight images for models that support it.

## 0.18.9 (migration draft) - 2026-10-12

- Prepare official install and update URLs for `puretokensx/puretokens-skill`, retaining pinned-version downloads and checksum verification.

## 0.18.8 - 2026-10-04

- Explain command, HTTPS and directory permissions before the initial download in the complete installation prompts. Preserve the one-line installation entry and do not require Full Access by default.
- Distinguish Windows socket access denial from unavailable HTTPS security context, ordinary TLS errors and HTTP rejection. Report sanitized failure stages and next steps without exposing exception details or retrying automatically.
- Resume installation only after explicit continuation and current authorization. If synchronization succeeded but connection verification failed, continue init alone without reinstalling; uncertain synchronization still requires diagnosis.
- Keep installer guidance, update Skill scenarios and regression coverage aligned, including preservation of existing files and init-only continuation.

## 0.18.7 - 2026-10-04

- Refresh 29 image/video model profiles and GPT Image parameters. Set the default image model to `gpt-image-2.5-flare` and video model to `minimax_h3`; explicit model selections remain unchanged.
- Add official DeepSeek Harness Desktop and MiniMax Code Desktop installation and connection adapters, with documented local-session and custom-directory support.
- Fix VS Code connection resolution for Switch configurations containing multiple models that share one supported connection and Key. Conflicting connections stop with a clear error.
- Correct H3 first/last-frame requests to use `image_to_video` with both frame inputs.
- Add `puretokens-audio` command handling for speech, recording transcription, sound generation and asynchronous music, plus `puretokens-evaluate` for Jev Choice/Score/Noul text evaluation.
- Improve image/video intent selection, parameter guidance and composite workflows. Preserve original prompts, lyrics and attachment bytes.
- Improve task-response diagnostics, same-task recovery and local artifact reattachment. Unknown submissions are not automatically retried.
- Improve bilingual installation guidance and synchronize eight Skills with one native platform executor. No additional user runtime is required.
- Add optional anonymous operational completion reports, disabled by default, without account, configuration or content data.
- Extend automated coverage for client connections, model permissions, attachment handling, task recovery and dedicated APIs.

## 0.18.6 - 2026-09-19

- Accept public task IDs containing dotted model labels and legacy output suffixes without rewriting their identity. Apply the same bounded rules to submission, status/wait/content, task records and support schemas; continue rejecting paths, URLs, encoded input and control characters.
- Replace generic lifecycle test IDs with gateway-shaped image/video IDs and add shared boundary fixtures plus native receipt/schema round trips. The regression reproduced the old false "no usable task ID" failure before the fix.
- Synchronize the paired Web task-identity contract and rebuild all six native executors. No gateway routing or credential changes; unknown submissions are never automatically retried. Existing discarded IDs cannot be recovered by this fix.
- The maintainer approved stable publication of 0.18.6 after the offline regression and build checks, with real-host media acceptance still pending. Record a new version-bound exception without changing the 150 pending host/OS checks; do not reuse the 0.18.5 exception.

## 0.18.5 - 2026-09-18

- Refresh GPT Image profiles from the public catalog: `gpt-image-2`, `gpt-image-2.5` and `gpt-image-2(Sub)`; retire Flare/Sunburst entries. Enforce 1K, ten declared ratios, one output, up to ten references, declared quality and output format, and size/ratio constraints.
- Preserve exact parenthesized model IDs safely across discovery, profiles, submission, receipts and task records. Keep the gateway-owned asynchronous task contract unchanged.
- Register Hermes, EvoX, VS Code and Octop with bounded file/SQLite credential adapters, installer roots and isolated fixtures. Octop requires an explicit local workspace Skill target; its SQLite reader is compiled into the executor.
- Fail closed on Hermes credential pools/overrides, inconsistent EvoX selection, multiple VS Code matching connections and unsupported Octop storage or ambiguous selection. Fixtures do not establish real-host acceptance.
- Align Web/Switch/Skill ownership and support boundaries. The maintainer approved a one-time direct stable publication exception for 0.18.5; the 150 pending host/OS checks remain pending and are not real-host acceptance.

## 0.18.4 - 2026-09-17

- Preserve completed Shell installations when cleanup is denied; release the owned lock when possible, report cleanup separately, and continue init without repeating denied deletion.
- Validate PNG/JPEG pixel payloads with bounded decoding and reject empty/truncated WebP containers; retain same-task failure and download-proof checks.
- Share model parameter and cross-field constraints between catalog filtering and submission, including required reference inputs and mutually exclusive frame modes.
- Align OpenCode installer and doctor directory selection with explicit/XDG roots and report known shared Skill copies without deleting them.
- Unify connection/init/doctor intent guidance, generate shared host instructions from maintained sources, and test offline multi-image/edit/video command trajectories.
- Retain 0.18.3 real-host evidence as history without carrying its passes into 0.18.4. The maintainer approved a one-time stable publication exception for 0.18.4 with 118 real-host summary checks still pending; engineering, reproducible-build and archive checks remain required. Later releases retain the normal acceptance gate.

## 0.18.3 - 2026-09-16

- Align Image 2.5 Flare and Sunburst with the current catalog: allow `3:1` and `1:3` for generation and editing, and reject the removed `4:5` and `5:4` ratios without converting them.
- Refresh the 23-model catalog while preserving Image 2 and all video parameters, including the reviewed Seedance first/last-frame operations.
- Add an allowlisted support block to executor receipts with current-invocation diagnostics and validated gateway request correlation; no extra requests, config reads, exports or task-record persistence.
- Shorten image/video entrypoints, keep recovery details on demand, and add practical examples and symptom-based troubleshooting without changing host binding, one-submit behavior or native attachment delivery.
- Document paired gateway ownership for synchronous image suppliers and backward-compatible request-ID headers; a Skill update alone does not deploy gateway changes.

## 0.18.2 - 2026-09-12

- Fix OpenCode rejecting a valid saved service when no default chat model is configured. Resolve exactly one enabled matching service only when the default is absent; explicit selections never fall back.
- Support bounded JSONC configuration merging, declared XDG/project/managed layers and OpenCode's native API-key store. Reject ambiguous connections, unsupported hooks, dynamic authentication and invalid overrides without changing user configuration.
- Separate saved service verification from current chat identity. Rebuild all platform executors; retain 0.18.1 acceptance as history instead of carrying its passes into the new candidate.

## 0.18.1 - 2026-09-12

- Default installation now resolves a verified stable release manifest and downloads only the current OS/architecture archive. Missing releases never fall back to main or a full source archive; explicit local source sync remains available.
- Same-version install/update verifies the selected executor and every managed inventory, then skips archive download, writes and init. Changed/missing files stop without automatic repair.
- Give installation init one 20-second total deadline across both read-only checks. Preserve successful file installation when connection verification fails.
- Package only the current system's scripts; validate all six archives and uploaded draft assets before explicit stable publication. Pending real-host acceptance blocks stable promotion, not local development checks.

- Complete Pi registration, media entry guidance and installation lifecycle coverage. Resolve endpoint-verified inline authentication in its effective order; reject unsupported references and unrepresented higher-priority authentication without falling back.
- Preserve completed delivery on task resume. Accept copied Windows/POSIX task metadata while requiring local absolute paths and matching byte proofs for attachment handoff; rebind downloads only through an explicit output directory.
- Select Windows executors by OS architecture, including 32-bit PowerShell on 64-bit Windows. Align Pi root validation across installers and executor; add Unicode/space-path and invalid-root regressions.
- Enforce immutable distribution versions in the maintainer release gate and disable cached Go test results in the engineering gate. Real-host installation, API and full media delivery remain separate evidence levels, not inferred from fixtures.

## 0.18.0 — 2026-09-07

- Refresh the official media catalog to 23 models, adding grok-imagine, grok-imagine-1 and grok-video-1.5; retain separately sourced, previously approved Nano Banana ratios and Seedance frame operations.

- Remove obsolete Node installation/uninstall commands, legacy migration ZIPs, retired Skill/runtime cleanup and embedded historical installation snapshots. Keep one native installation route and current managed-update integrity checks.

- Remove Codex legacy plugin inspection and migration from all installations; synchronize Skills, run the selected host init and report its result.

- Fix shared-directory installs invoking Codex plugin migration for other hosts. Installation receipts identify the selected host and retain init outcomes; Qoder guidance uses the native host-specific installer instead of legacy payload copying.

- Consolidate host-specific troubleshooting into on-demand guidance, reconcile stale maintainer state, derive adapter contract checks from the host matrix, and reject unknown hosts before path resolution. Share strict configuration JSON parsing across adapters.

- Add Kimi Code and Qoder local host installation, fixed-API credential adapters, diagnostics and isolated coverage; real-host API and attachment acceptance remains pending.

- Query newly accepted images after a default 5 seconds while retaining the 120-second window; compute download digests during transfer. Completed records can verify local files for attachment redelivery, while reconciliation still queries the original task separately.

- Shorten media entry instructions with on-demand failure guidance and direct exact-model profiles. Treat normal wait-window exhaustion as successful pending with one bounded foreground continuation, preserve the budget in records, and return machine next-step hints. Classify invalid/oversized media accurately.

- Support Image 2.5 flare/sunburst reference edits with up to six images, and add 4:5 / 5:4 aspect ratios to all three Nano Banana profiles while keeping lite limited to 1K.

- Add approved Image 2.5 flare/sunburst profiles and safe quality persistence; add Seedance first/last-frame inputs with mutually exclusive reference modes. Preserve the existing gpt-image-2 profile. New metadata follows the approved Web source; live availability remains API-controlled.

- Launch Windows installer executor calls without extra console windows, capture UTF-8 output and retain exit-code checks without shell or elevation.

- Preserve completed Windows installs when host cleanup is denied, verify installed inventories before success, and avoid blaming working WorkBuddy connections for adapter mismatches.

- Limit website guidance to responsive conversations: wallet recharge after explicit quota/balance errors, usage records for user-requested spending details, and wallet information for allowance-scope questions; guidance-only questions issue no API requests.

- Quota and balance failures now direct users to the official Wallet & Recharge page; quota guidance also retains the API-key allowance distinction.

- Add curated error-specific next actions across all Skills and executor receipts, preserving same-task recovery, uncertain submissions and balance/public-identity exceptions; avoid diagnosing missing models as key-group errors.

- Align continuation, download-integrity and pinned-selector contracts with runtime behavior; clarify recorded/unrecorded flows, legacy file conflicts and host routing; enforce complete failure receipts.

- Harden attachment streaming against changed/truncated input; verify recorded download digests before reuse and delivery.
- Validate model parameters before persisting task records and restrict safe string projections.
- Always use the pinned installer for host directory selection, including new hosts beside old installers.
- Bind executors to source/build inputs and require reproducible six-platform release verification; add native artifact smoke tests.
- Add Linux host acceptance slots and distinguish summary counts from detailed evidence.

- Add ZCode local host installation, update, unique enabled connection adapter and diagnostics; real-host acceptance remains pending.

- Add Claude Desktop and DSH Desktop to all six Skills, native installation/update selection and diagnostics. Claude Desktop uses its selected 3P gateway profile; DSH uses its selected Harness provider and versioned credential reference, with no cross-host or environment-key fallback.
- Add bounded YAML parsing to the compiled executor, desktop credential regressions and macOS/Windows installation-path fixtures. No new user runtime is required.
- Document local execution boundaries, shared/overriding Skill directories and pending real-host API/attachment acceptance for both clients. Include the previously unreleased 0.17.1 fixes below.

## 0.17.1 — 2026-09-06

- Schedule the first pending-image status read 20 seconds after the accepted response, then query every 3 seconds, bounded by 40 reads and a 120-second wait window. Reuse the existing retry_not_before field so tool handoff/continuation waits only the remaining time; older records need no migration. API Retry-After takes precedence and local delays are not reported as API headers. Video polling and single-submission behavior are unchanged.
- Normalize the balance bearer with the existing CC Switch `sk-` prefix rule before its first request. Bare keys accepted by media no longer fail the console usage route's prefix check; configured credentials, suffixes and other API authentication stay unchanged.
- Redact both original and normalized credentials from balance errors. Distinguish usage rejection from public conversion-metadata failure, and stop treating a balance-only 401/403 as proof that a working media connection or Key is invalid.
- Add regressions for bare and prefixed keys, no retry, unchanged media authentication, and escaped credential echoes. Rebuild all six platform executors and migration archives.
- Protect updates with full managed-file inventories and exact historical migration inventories. Same-name directories, added/modified files and symlinks no longer qualify for blind replacement; interrupted recovery retains changed directories and backups.
- Reject header-only/truncated GIF and WebM output before saving or reuse, with bounded GIF frame decoding and WebM container/track/block checks.
- Replace arbitrary server error text with controlled public categories; retain only recognized codes actually returned by the API. Explicit resume of a reconciliation record performs one same-task status read.
- Fix the managed provenance helper, add regression/fuzz cases and Windows ownership fixtures, and validate real-host acceptance evidence separately from isolated tests.

## 0.17.0 — 2026-09-05

- Fix balance queries to use the existing CC Switch API-key usage route and public USD conversion metadata. Report actual wallet balance or Key allowance concisely, exclude subscription quotas, and reject legacy unlimited placeholders or missing units without inventing money. No browser login or media preflight is added.
- Preserve original task counts, parameters, operations and IDs through continuation failures; retain Retry-After across commands without adding automatic submission retries.
- Add explicit task records, same-task resume and host-confirmed delivery acknowledgement. Records exclude prompts, reference media and credentials.
- Add optional doctor, parameter preflight and declared-capability model filtering; ordinary generation still uses only its selected installed profile, refreshing a missing declaration at most once.
- Give media downloads a separate bounded transfer window and actionable local failure guidance. Redact credentials after JSON decoding and reject normalized local-only reference URLs.
- Add lightweight update checks, pinned-source retrieval and checksum-verified platform package selection when matching assets are published; handle Gemini discovery precedence and Windows PowerShell UTF-8.
- Align installed examples, public contracts and response schemas; retain the legacy migration bridge and keep real-host acceptance distinct from fixture tests.

## 0.16.0 — 2026-09-05

- Parse standard TOML and explicit Codex profile, directory and credential sources.
- Return submitted task IDs immediately; separate submit/status/wait/content, preserve identity on failures, cancel requests at deadlines and reject redirects.
- Validate selected model profiles, counts, JSON URL references and multipart operations before billing; preserve string fields correctly.
- Validate binary media and container boundaries, remove failed partial files, protect concurrent output files, support output filesystems without hard links, and distinguish downloads from host attachment delivery.
- Delegate the legacy CLI to platform installers; add update locking, rollback and interrupted-transaction recovery without requiring a plugin CLI for clean Codex installs.
- Authenticate init independently from public identity and use existing bearer billing endpoints with explicit unspecified-unit/scope semantics.
- Add behavioral regressions, separate host acceptance evidence from credential fixtures, and simplify media Skills with cross-platform command examples.

## 0.15.2 — 2026-09-05

- Made `init` failures actionable without exposing connection data. The executor and both platform installers now distinguish active-connection resolution failures, missing credentials, ambiguous WorkBuddy credentials, network failures, rejected identity checks with a returned HTTP status, unreadable responses, and identity mismatches. Installation still succeeds independently of a non-billable `init` check.

## 0.15.1 — 2026-09-05

- Corrected credential resolution to read the active, documented connection record that Pure Tokens Switch writes for Claude Code, Codex, WorkBuddy, Gemini CLI, Grok Build, and OpenCode. Codex now reads the active provider token in `config.toml` rather than `auth.json`; provider labels are not used. Each adapter verifies the Pure Tokens endpoint before retaining one credential only in memory for the fixed request. Trae remains manual-only because Switch deliberately does not write or inspect a managed credential record there.

## 0.15.0 — 2026-09-04

- Added a checksum-verified, one-shot native API executor shipped with the Skills. Users do not need Node, npm, Python, Go, MCP, a proxy, sidecar, or a background service for media, balance, connection, or model requests.
- Images and Videos now invoke the managed executor for fixed Pure Tokens API requests, including declared multipart attachments, bounded same-task polling, and native media-byte delivery. Each billable submission is issued at most once and is never automatically replaced after an uncertain result.
- Rebuilt the platform installers and migration archives to synchronize the executor alongside the six Skills. Verified credential adapters now cover Claude Code, Codex, WorkBuddy, Gemini CLI, Grok Build, and OpenCode; Trae remains manual-only because Switch does not write a managed credential record for it.
- Added bounded multipart streaming, per-media attachment limits, response-size checks, reconciliation handling, continuation tests, non-media rejection tests, and checksum validation for all published platform binaries.
- Added an explicit `init` command. Installation and updates run it automatically to perform one safe fixed-API identity check and print the versioned usage guide with image, video, model, balance, reference-media, and update examples.

## 0.14.3 — 2026-09-04

- Corrected the direct-execution contract: Image, Video, Models, Connection, and Balance must resolve the current matching connection credential privately in memory and issue the fixed API request through the host terminal or native HTTPS capability. They may not first reject a request because a separate “authenticated media interface” is not exposed.
- Made image editing explicit for the default `gpt-image-2` profile: a current user attachment is sent directly as multipart to `POST /v1/images/edits` with the declared `image` field, rather than producing a fictional-interface validation message.
- Restored the exact legacy update archive expected by published 0.13.x updaters, so an old install can reach this release. It contains only a non-functional compatibility marker for that updater's static check; current installs do not use or require a Node media runtime.

## 0.14.2 — 2026-09-04

- Made the fixed host-native API path exclusive for Images, Videos, Models, Connection, and Balance. These Skills now explicitly forbid Computer Use, browser or desktop UI automation, opening Pure Tokens Switch/Desktop, and using another image or video Skill as a fallback.
- Added validation contracts and scenario coverage for a missing native API executor: stop before any request with a local validation failure instead of searching for a visual generation interface or requesting Computer Use permission.
- Made `puretokens-image` and `puretokens-video` the declared first-choice specialists for generic image and video requests on a current Pure Tokens connection, ahead of generic `imagegen`, Imagen, or video Skills. The contract explicitly documents the host-side metadata boundary: a Skill cannot override a host that ignores installed-Skill priority.

## 0.14.1 — 2026-09-04

- Reduced normal media-request context: Image and Video now read a compact model index and only the selected model profile. Full behavior scenarios are loaded only for matching exceptional paths.
- Replaced the monolithic installed model-selection files with generated per-model profiles, while retaining one controlled base catalog and release freshness checks.
- Rebuilt the one-time legacy migration archive from the current source-only installer and Skills. It no longer carries a Node runtime, direct API executor, or retired model-selection files.

## 0.14.0 — 2026-09-04

- Replaced the custom direct-API Node runtime with the host's native authenticated HTTPS/API capability for every supported host. Images, Videos, Models, Connection, and Balance now use the fixed `https://api.puretokensx.com` API URLs without MCP, a proxy, sidecar, or local execution helper.
- Defined the connection contract for third-party CC Switch and manual host configuration: a current matching credential may be used only in memory for the fixed request; the Skill never checks a provider label or exposes connection configuration.
- Updated installation and update flows to install no API runtime and to remove only the verifiably retired official Node runtime when present. Updated user documentation, contracts, scenarios, and validation to match this path.

## 0.13.26 — 2026-09-04

- Removed the custom temporary install-payload ZIPs and their download chain. Installation and updates now obtain a fresh official `main` checkout, then run the source-only native sync script from that checkout. The script no longer downloads anything itself. One unlinked legacy archive remains solely to migrate the already-published 0.13.25 updater, whose update path is otherwise hard-coded to that exact file.

## 0.13.25 — 2026-09-04

- Fixed direct Images and Videos submissions that could stall before any API call in Codex and other managed hosts. Every managed runtime POST now uses only a bounded canonical Base64 request-body argument; standard-input request bodies are rejected immediately instead of waiting for an EOF that a host may never send.
- Added a 90-second total runtime deadline and a sanitized structured JSON runtime-failure envelope with an execution phase. Skills now distinguish a local pre-submit failure from a submission whose acceptance is genuinely unknown, without repeating a billable request.
- Clarified host-policy blocks before the runtime starts: they are local `validation` failures with no API request, task ID, HTTP response, or billing claim. Image and video Skills now direct users to retry only in a session where external-network execution can be approved.

## 0.13.24 — 2026-09-03

- Fixed a legacy Codex-plugin migration hole: the installer now removes the exact listed `puretokens-media` plugin selector, lists plugins again to verify its absence, and stops without a synchronized-version receipt if that cannot be proven. After verified removal, it explicitly requires a full Codex restart because already-open conversations retain loaded legacy Skill instructions.

## 0.13.23 — 2026-09-03

- Simplified the Agent install prompt to the repository URL and moved all bootstrap detail into one official install bundle. Its native installer now accepts a host ID, derives the documented Skill directory, validates the unpacked bundle, and synchronizes without a second package download.

## 0.13.22 — 2026-09-03

- Replaced the two-download Agent bootstrap with a one-download compact-payload flow. The unpacked latest native installer now accepts that validated source explicitly, so it synchronizes without first fetching a runtime installer and then fetching the payload again.

## 0.13.21 — 2026-09-03

- Made the copyable Agent installation prompt explicitly bootstrap the latest platform installer from this repository's `main/runtime` on updates, instead of letting an already-installed older updater run. This closes the old-updater self-update loop.

## 0.13.20 — 2026-09-03

- Made native Skill updates fit short host command windows more reliably. The compact payload now gets one 20-second attempt through GitHub's official API raw-content endpoint and, only if that fails, one further 20-second attempt from GitHub raw content. Each update also bootstraps the latest platform installer before execution, so an older installed installer cannot retain an obsolete network path. No third-party mirror, repeated source retry, or target synchronization occurs before static payload validation succeeds.

## 0.13.19 — 2026-09-03

- Strengthened direct credential binding. A runtime now uses a configured key only when its documented host configuration explicitly identifies the fixed Pure Tokens endpoint; it never sends a key from a local, client-managed, or unrelated connection to the Pure Tokens API. The configured URL only establishes credential provenance—every balance, connection, models, Images, and Videos request still uses the fixed public API URL.

## 0.13.17 — 2026-09-03

- Optimized `puretokens-update` for hosts with short command windows. Native installers now download a compact, static-validated official install payload that excludes documentation and brand assets, instead of the full repository archive; each payload download has a 45-second hard limit. A host timeout or interruption is now explicitly an unconfirmed result, never a claimed upgrade or guessed version.

## 0.13.16 — 2026-09-03

- Added a Codex-only legacy-plugin migration to `puretokens-update`. When synchronizing Codex's `~/.agents/skills`, it uses only the official Codex plugin interface to detect and remove the exact installed `puretokens-media` plugin after Skill synchronization. If the plugin cannot be inspected or removed, including workspace-managed cases, it reports the required Plugins or administrator action instead of claiming success.

## 0.13.15 — 2026-09-03

- A successful `puretokens-update` now reports the exact synchronized official Skill version after listing its installation, upgrade, and retired-Skill cleanup results.

## 0.13.14 — 2026-09-03

- Changed `puretokens-update` and both native installers to remove verified retired managed Skill directories after all current Skills have synchronized successfully. It also removes hidden retired backups left by earlier installers, so hosts cannot keep discovering obsolete `puretokens_media` instructions. Any unmanaged current, retired, or backup directory remains a preflight conflict and is never removed.

## 0.13.13 — 2026-09-03

- Replaced the user-facing Node-based Skill updater with official native platform installers: Shell on macOS/Linux and PowerShell on Windows. Installation and upgrades now download and statically validate the official `main` payload before synchronization, without requiring users to install Node, npm, Git, a package manager, or dependencies.

## 0.13.11 — 2026-09-03

- Made a current local visual-reference image use the selected model's declared multipart `image_edit` operation directly, while preserving the user's reference-image intent in the prompt. It never uploads, rehosts, invents a URL, or turns an unavailable attachment into text-only generation.
- Enforced declared image size-expression constraints: required pairs such as `width` plus `height` must be complete, and competing size expressions submit only the highest-precedence user-supplied form.
- Made video operation selection explicit for first-frame requests (`image_to_video` and its declared field, including Wan `first_frame_image`) and for declared `generate_audio` intent. An attached image with no stated first-frame/reference role now asks before billing.

## 0.13.10 — 2026-09-03

- Synchronized the installed media profiles with the current Pure Tokens base catalog. `gpt-image-2`, `seedream-5.0-pro`, `nano-banana-2`, `nano-banana-2-lite`, and `nano-banana-pro` now expose their declared native `image_edit` operations.
- Made `gpt-image-2` the default for an unspecified current local image-edit request as well as normal image generation. The Skill still sends attachments only through the declared operation and never switches models automatically.

## 0.13.9 — 2026-09-02

- Made an untransportable current local reference image fail closed. If the selected model does not declare a compatible native multipart reference transport, the Skill stops before any paid request and requires either the user's public HTTPS URL or a new explicit text-only request that ignores the attachment. It never inspects, summarizes, recreates, uploads, searches for, or silently converts that image into a text prompt.
- Made confirmed native-media delivery a hard turn boundary. After delivering the requested result, the Skill returns one completion receipt and stops; it does not inspect the output, search history or the workspace, invoke unrelated Skills, or start another media task without a new explicit user request.

## 0.13.8 — 2026-09-01

- Closed the WorkBuddy standard-input bypass in the direct runtime: every WorkBuddy POST now rejects `--json-stdin` and `--multipart-stdin` at argument validation, so only bounded Base64 request-body arguments are accepted.
- Made native video attachments route-locked. A declared image/video/audio operation must use its declared multipart path and field; it cannot degrade into a text-only JSON video request. For Seedance 2.0 Mini reference-image video, the required route is `reference_image_video` with 1–9 `reference_images` multipart files. If the host session cannot provide the current attachment bytes, the Skill stops before billing.

## 0.13.7 — 2026-09-01

- Fixed WorkBuddy media submissions that stalled before any API call: its Bash route now passes each bounded JSON request body or multipart descriptor as a canonical Base64 argument, not through standard input. The runtime decodes it only in memory and continues using the same fixed authenticated API path.

## 0.13.6 — 2026-09-01

- Made an unknown media submission a hard response boundary: after a started POST has unusable host output and no verified task ID, the Skill returns one receipt and ends the response without additional tools, status reads, polling, or prolonged follow-up work. A later continuation without an ID now requires explicit confirmation of a new paid request.

## 0.13.5 — 2026-09-01

- Simplified the client-download Agent prompt to one copyable sentence pointing to the official Pure Tokens Skill repository.
- Hardened the installation contract: the freshly cloned official `main` checkout is read-only. If validation fails or the checkout becomes dirty, installation stops; it must never run generators, docs sync, formatters, repair commands, Git writes, or any other source-mutating command to make the checkout pass.
- Prevented duplicate paid media submissions after a started POST has an empty, truncated, malformed, or otherwise unusable runtime result. The Skill now treats that outcome as unknown, retains only a verified returned task ID, and never creates a replacement task automatically.
- Fixed WorkBuddy credential resolution for its per-model Pure Tokens `/v1/...` resource URLs. The runtime still accepts only the fixed API origin with no query or fragment, requires one unambiguous credential, and sends requests only to fixed allowed API paths.

## 0.13.4 — 2026-09-01

- Added a deterministic model-access-group recovery path. When an exact requested image or video model is not returned by the current authenticated catalog after the permitted diagnosis, the Skill directs the user to select a group containing that model in Pure Tokens client configuration, ensure the managed key covers the selected groups, verify and apply it, then start a new host conversation and explicitly retry.
- The Skill does not guess a group name or claim model-to-group membership unless an authenticated API response explicitly provides that mapping.

## 0.13.3 — 2026-09-01

- Extended the managed fixed-endpoint credential runtime to every supported host with an approved, auditable local connection contract: Claude Code, Codex, WorkBuddy, Gemini CLI, Grok Build, and OpenCode. Each resolver accepts only an exact Pure Tokens configuration match, keeps one unambiguous credential only in memory for an allowed fixed API request, and never displays, persists, or requests it.
- Updated all API-facing Skills, installed contracts, host matrix, and validation to use those six managed runtimes consistently for API identity, catalog, balance, Images, Videos, same-task status, and native-media delivery.
- Marked Trae explicitly as the single manual-credential-setup exception. Its product contract has no approved local credential resolver, so the Skill stops safely instead of scanning or inferring Trae user state.

## 0.13.2 — 2026-09-01

- Added the verified WorkBuddy managed direct-runtime binding. It narrowly resolves only a matching `https://api.puretokensx.com/v1` model credential from WorkBuddy's model configuration in memory, uses it only for the fixed allowed API paths, and never displays, persists, or requests it.
- Made the host matrix explicit: all seven hosts remain installable, while only Grok Build and WorkBuddy are verified for authenticated direct media execution. Other hosts now stop safely instead of implying that generic HTTP requests inherit their chat-model credentials.
- Added bounded declared multipart attachment submission for the verified runtime and hardened native media delivery: fixed request-path allowlists, regular-file-only attachments, attachment count and size limits, content-type checks, bounded output, no overwrite, and cleanup of partial failed downloads.
- Removed contradictory wording that said a Skill could not read configuration while its managed runtime performed the narrow in-memory credential binding. The Skill still never displays, compares, or reports host configuration.

## 0.13.1 — 2026-09-01

- Added the managed Grok Build direct API runtime. It narrowly resolves the configured Pure Tokens model credential only in memory, sends it only to fixed allowed Pure Tokens API paths, and never prints, stores, or requests the credential.
- `sync`, `install`, and `upgrade` now install or atomically upgrade the managed `.puretokens-runtime` beside the specialist Skills, refusing an unmanaged runtime conflict before changing Skill directories.
- Replaced the incorrect assumption that every host automatically injects a configured model credential into generic HTTP requests. Grok Build Skills now use the managed direct runtime rather than generic Fetch/WebFetch for API identity, media catalog, balance, Images, Videos, task status, and media content reads.

## 0.13.0 — 2026-09-01

- Standardized the six installable Skill names and directories to Agent Skills kebab-case: `puretokens-balance`, `puretokens-connection`, `puretokens-models`, `puretokens-image`, `puretokens-video`, and `puretokens-update`.
- `sync` now moves verified retired managed Skill directories into a recoverable hidden backup before installing the current directories; it still refuses to alter an unmanaged conflict.
- Declared and validated the current seven supported hosts only: Claude Code, Codex, WorkBuddy, Gemini CLI, Grok Build, OpenCode, and Trae. Each uses a manual source install in its documented global Skill directory.
- Removed retired delivery mechanisms and combined-media-Skill descriptions from the active product surface.
- Made the direct execution contract explicit for every supported host: existing runtime authentication, fixed full-URL HTTPS requests, JSON task responses, same-task status reads, and native media-byte delivery. Images and videos have no alternate execution path.

## 0.12.3 — 2026-08-31

- Aligned image and video task handling with the public media contract: `reconciliation_required: true` takes precedence over lifecycle state, stops ordinary polling, retains the same task ID, and never triggers a replacement task or inferred refund.
- Status-read HTTP `429` honors a valid in-budget `Retry-After` and continues only the same task; non-429 server, transport, and timeout reads remain bounded stop conditions.
- Split profile-gated image editing by transport: public URL edits require an exact declared JSON `image_edit` operation, while native attachments require the exact declared multipart operation. A reference field alone never authorizes an edit or silent downgrade.

## 0.12.2 — 2026-08-31

- Standardized safe image and video failure receipts with phase, returned HTTP status when available, sanitized user-facing message, actionable next step, and rate-limit wait time when supplied.
- Explicitly prohibit raw error bodies, upstream identifiers, internal URLs, stacks, request data, credentials, and user media from failure output.

## 0.12.1 — 2026-08-31

- Improved image request interpretation: distinguish text-to-image, visual-reference, and edit requests; ask when an input image role is ambiguous; and preserve the user's stated intent when preparing a concise generation brief.
- Clarified that `n` is for variants of one brief only. Distinct requested assets are not silently packed into `n`, dropped, or split into multiple paid submissions.

## 0.12.0 — 2026-08-30

- Normal text-to-image and text-to-video submissions use installed versioned model selection and submit directly without a media-catalog preflight request.
- The live media catalog is read only on demand for explicit discovery, an installed-profile gap, or one post-rejection diagnosis. A failed catalog read cannot block valid core generation or trigger automatic resubmission.
- Hardened asynchronous task handling: normalize only declared top-level task IDs, stop on unknown states, preserve an uncertain submission outcome, and never automatically resubmit.
