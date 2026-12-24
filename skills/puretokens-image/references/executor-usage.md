# Native image executor commands

Resolve the executable from this Skill's absolute directory: sibling `.puretokens-executor/puretokens-api` on macOS/Linux; `.puretokens-executor/puretokens-api.exe` on Windows. Use the current host ID. All commands are one-shot; no user runtime is required.

```sh
"/absolute/skills/.puretokens-executor/puretokens-api" submit --host codex --request "/absolute/request.json"
```

```powershell
& "C:\absolute\skills\.puretokens-executor\puretokens-api.exe" submit --host codex --request "C:\absolute\request.json"
```

Create UTF-8 JSON using the host file tool; use escaped backslashes or forward slashes for Windows paths. Remove the request file after the command. Never put credentials in requests or prompts on the command line.

Generation (the default when no model was requested):

```json
{"kind":"image","operation":"generate","model":"gpt-image-2.6","prompt":"A mountain lake at sunrise","parameters":{"image_size":"1K"}}
```

For new generation and edit requests, the executor fills omitted dimension
fields from the selected model profile, validates the effective combination,
and includes it in the actual JSON or multipart body. The example uses
`image_size=1K` and `aspect_ratio=1:1`. Explicit user values are never replaced;
an explicit `size`, `width` or `height` prevents competing dimension defaults.
Models keep their own field names and defaults; no declaration means no guessed
value or additional catalog request. Counts, quality and other controls are not
defaulted by this rule. Copy effective safe parameters from the submission
receipt into continuation requests; existing tasks never receive new defaults.

Current local image edit:

```json
{"kind":"image","operation":"edit","media_operation":"image_edit","model":"gpt-image-2.6","prompt":"Change only the sky","attachments":[{"field":"image","path":"/absolute/current.png"}]}
```

`submit` returns the task ID immediately; it never polls or downloads. Do not repeat a submission with unknown output. `status` reads once and `wait` performs one bounded window. Carry the original operation as `original_operation`, model, confirmed count, safe parameters and the exact returned `retry_not_before` into a same-task request. The timestamp below is illustrative; copy the actual receipt value without recalculating it, or use `--record`:

Task IDs are opaque and must be preserved exactly, including dots in model-labelled IDs and colons in legacy output IDs. Never remove punctuation, derive a model from the ID, or construct a replacement ID. The executor accepts 1-256 ASCII characters: a letter, digit, `_` or `-` first, then those characters plus `.` and `:`. URLs, paths, whitespace and percent-encoded input are not task IDs; only the executor encodes the validated ID for the request path.

```json
{"kind":"image","original_operation":"generate","task_id":"RETURNED_ID","model":"gpt-image-2.6","requested_count":1,"parameters":{"image_size":"1K"},"retry_not_before":"2026-09-06T00:00:05Z"}
```

For a newly accepted pending image, `submit` sets `retry_not_before` to 5 seconds after receipt of the accepted response, unless the API supplied a valid positive `Retry-After`. This timestamp survives tool handoff and task records, so time already spent processing the receipt is not waited again. Do not add a separate sleep. `wait` checks when the timestamp is reached, then waits 3 seconds between reads. Expired or absent timestamps (including older task records) allow an immediate first read; continuation never invents another initial wait. API `Retry-After` remains authoritative. Each window allows at most 30 status reads and 90 seconds including network time, whichever ends first; stop when the next wait cannot fit. Optional `poll.max_status_reads` and `poll.deadline_seconds` may shorten these limits. Waiting stops immediately on completion, reconciliation, unknown state or an unrecoverable status error; it never submits another task. With `--record`, receipts include `next_command` (for `wait`, `content`, `download-link`) and `after_handoff_command` (for `delivered` after actual handoff); without `--record`, `next_request` supplies the exact same-task JSON.

After a completed same-task receipt, `content --host codex --request <file>` downloads one index:

```json
{"kind":"image","original_operation":"generate","task_id":"RETURNED_ID","model":"gpt-image-2.6","requested_count":1,"parameters":{"image_size":"1K"},"task_status":"completed","index":0,"output_dir":"/absolute/existing/output-directory"}
```

For multiple images, preserve the accepted count and retrieve indexes 0..n-1. Attach the returned `downloaded_paths` file before requesting another index. Downloading is not delivery. Reuse requires a matching SHA-256, byte count and media type in an explicit task record. Without that proof, preserve any existing file and select another output directory for this same task index.

## Choose the next command

Explicit GIF generation, only for a declared model/operation/size combination:

```json
{"kind":"image","operation":"generate","model":"gpt-image-2.6-flare","prompt":"A gentle looping water ripple","parameters":{"image_size":"1K","output_format":"gif"}}
```

Public originals plus one local PNG mask, only for the reviewed GPT 2.6 family:

```json
{"kind":"image","operation":"edit","media_operation":"masked_image_edit","model":"gpt-image-2.6-flare","prompt":"Change only the masked region","parameters":{"image_urls":["https://example.com/user-original.png"],"image_size":"1K","output_format":"png"},"attachments":[{"field":"mask","path":"/absolute/user-mask.png"}]}
```

Use the user's actual public URL and local mask. The executor validates and
encodes original PNG bytes in memory; never put a data URL in the request,
rehost or fetch originals. For all-local edits use `image_edit` with local
`image` and `mask` files. On reviewed GPT 2.6 models the executor can upload
only the originals directly and encode one local PNG mask inline. It falls
back to multipart before submission if direct upload is unavailable. GIF is unavailable for base 2.6 edits; flare/sunburst
GIF output is limited to 1K. Preserve original GIF bytes and attach the GIF when
preview is unavailable; attachment success does not prove animation playback.

| Latest result | Next action |
| --- | --- |
| Accepted and pending | Return the receipt, then use `wait` (`resume` with a record); preserve the returned wait timestamp. |
| Completed | Use `content` for the confirmed index and an existing absolute output directory. |
| Downloaded | Hand the file to the user; with a record, acknowledge using `delivered` only after actual handoff. |
| Normal window ended | `ok=true`, still processing. Each window is at most 90 seconds so it fits common 120-second host command limits. Preserve `wait_windows_completed`; `next_step=wait` permits another foreground window while delivery is authorized. At two image windows, pause and ask. |
| Deferred retry or actual status failure | Preserve the ID and retry timestamp; offer explicit later continuation. Do not POST again. |
| Reconciliation required | Stop automatic waiting; an explicit recorded `resume` reads status once. |
| Output conflict or missing proof | Preserve files and fetch the same index into another output directory. |
| Explicit output format mismatch | Preserve the task and old files. Stop; only an explicit user request may retrieve that same index into a new directory. No conversion, model switch or POST. |
| Submission unknown with no ID | Stop. On explicit continuation use the same record and host to look up its submission ID. Never repeat the POST. |

## Continuation record

Content retrieval waits at most 90 seconds for response headers, stops a blocked body read after 30 seconds without bytes, and retains a 10-minute total transfer ceiling. Byte progress resets only the read-idle budget, not the overall ceiling. Completed public image outputs are retained by the gateway for 24 hours (completed status, receipts and records may carry optional RFC3339 `expires_at`, omitted cleanly on legacy gateways). Stop automatic content/resume attempts after failure. Only `next_step=download_link` permits the bounded image fallback below; `await_user` stops. If `content` or `download-link` returns `HTTP 410` (`artifact_gone`), the image has expired past the 24-hour retention period (or an earlier unarchived artifact is gone): do not call `download-link`, do not retry `content`, and never automatically resubmit; tell the user clearly and start a new generation only if they request one. Reuse verified local files instead of downloading again. Never claim bytes are moving merely because a command is running.

For `download_link`, execute once for the original completed image and index:

```text
<executor> download-link --host codex --record <absolute-task-json> --index 0
```

Without a record, use `download-link --host codex --request <same-task-json>` with the original task_status=completed, requested_count and index. It makes one fixed authenticated GET with a 20-second budget, not a content fetch or inference request. Present only the validated `download_link.url` when `next_step=present_link`, with its expiry and a do-not-forward warning. Within the 24-hour image retention window, the temporary link itself lasts 10 minutes and grants only that original artifact; the browser still needs working connectivity. Do not fetch/open it, persist it in records/support/telemetry, call delivered, or claim attachment delivery. Stop after presenting it; failed issuance (including `HTTP 410` / `artifact_gone`) stops, and expiry refresh requires explicit user request. Preserve the original content receipt and diagnostics.

Use `--record <absolute-task-json>` in an explicit workspace/user location for videos, multiple outputs or cross-session recovery. A short single-image flow may use `--request` alone. Choose before submitting. Both modes submit exactly once; do not create a second task to switch modes. Choose the output location with `content --output-dir <existing-absolute-directory>`; it can also be retained from an explicit submission output_dir. The record contains task ID, kind, model, original operation, requested count, validated safe parameters, progress and per-index download proofs (`sha256`, `bytes`, `media_type`); no prompt, credentials, reference URL or media bytes. Do not edit it by hand.

```text
<executor> submit --host codex --request <request-file> --record <absolute-task-json>
<executor> resume --host codex --record <absolute-task-json>
<executor> content --host codex --record <absolute-task-json> --index 0 --output-dir <existing-absolute-output-directory>
<executor> redeliver --host codex --record <absolute-task-json> --index 0
<executor> delivered --record <absolute-task-json> --index 0 --method <actual-tier>
```

`status`, `wait` and `resume` accept an existing `--record` instead of `--request`; never combine both. `resume` uses only the recorded task: reconciliation requires one status read; a completed record without reconciliation verifies local delivery files; otherwise it performs a bounded wait. Call `delivered` only after the host actually hands off that downloaded file. Records and output files are explicit user artifacts, retained or cleaned according to the user's chosen location. New records save a random `submission_id` before uploading. After an ambiguous timeout, interruption, HTTP 408/5xx or a missing receipt ID, the executor may check the compatible gateway once using the same API key. A matching receipt restores the original task ID before polling. A failed lookup or HTTP 404 leaves acceptance and billing unknown. On explicit continuation use `resume --record` for one further lookup. Legacy records without a submission ID cannot recover this way.

Across computers or operating systems, keep the original record unchanged and
use the current explicitly selected host's own connection. Never copy credentials.
If old paths are unavailable, choose an existing absolute directory on this
computer with `content --output-dir`; retrieve only undelivered indexes of the
same task. A fully delivered record returns `done` without downloading again. When the user explicitly asks to receive that file again, use `redeliver --host <host> --record <record> --index <index>`; ordinary `content` does not re-deliver a historically delivered index.
Missing legacy download proofs do not authorize overwriting old files or
inventing proof: preserve them and retrieve the same index into another directory.

## Explicit validation

`preflight --host codex --request <file>` checks the requested model parameters and attachment representation without a POST. Use it only for an explicit check; normal generation validates during submit. It is not a price quote or a guarantee of permission, balance or media delivery. A profile gap may require one catalog GET.

Existing local type/range/enum restrictions are not automatically relaxed by a live catalog read. To inspect a changed declaration, explicitly query `models` for that exact ID. Catalog queries do not refresh installed files; install a compatible stable release only when the user requests an update, then validate against its profile. If no compatible release exists, report the pending adaptation. Never edit managed profiles or resubmit an existing task to bypass validation.

PNG/JPEG delivery validates the complete pixel stream after checking a 71,303,168-pixel decode limit and the 50 MiB file limit. WebP validates complete, nonempty container payloads, not full codec decoding. Invalid or over-budget content stops this download; keep the task ID and never regenerate automatically.

Machine receipts preserve available context with `original_operation` separate from the invoked command. `retry_not_before` is an RFC3339 lower bound for the next same-task read, from the initial image delay or the API; preserve it across continuation. `retry_after_seconds` is emitted only for an actual API header, never for the executor's local initial delay. Existing `puretokens-task-v1` records remain readable. If they lack download proofs, resume the same task but fetch its content into another output directory before handoff. Never edit a digest to bypass verification. An omitted continuation count is unknown, not one; image content requires the confirmed original count. Report `submission_outcome: unknown` as uncertainty; never automatically resubmit. Show API codes only if actually returned, and retain only sanitized error detail. Keep user-facing updates to task ID/status, actual artifact delivery or the needed corrective action.

A record requiring reconciliation is an exception to bounded waiting: an explicit `resume` reads its status once, keeping the same task ID and honoring Retry-After. Continue from the new receipt; never clear the flag by hand or resubmit.

Always retain `reconciliation_required` and the exact `retry_not_before` when present. Without a record, carry these fields from the latest receipt into each same-task request. A request file is temporary; the receipt or optional task record supplies continuation metadata after that file is removed.

## Foreground continuation and delivery

`next_step` never expands the currently authorized indexes. If the user requests
only one index, deliver and acknowledge that index, then stop even when other
indexes remain. Wrong-format historical files do not block explicit recovery of
another index and are not exposed as verified requested output.

Machine `next_step` is one of `wait`, `content`, `deliver`, `download_link`, `present_link`, `correct_request`, `await_user`, `done`. It never independently authorizes a paid request or bypasses user cancellation or host policy. `correct_request` applies only to a fresh `validation` + `not_submitted` + `media_request_invalid` receipt with controlled `validation` and no task ID/reconciliation: correct one agent-authored assembly mistake while preserving the original authorized model, content, attachments and output scope. Ask if the user's choice would change, ambiguity remains, or correction fails again. Existing records, unknown submissions, permission/attachment/transport failures never qualify for request correction.

A normal bounded wait ending returns `ok=true`, the actual pending status and `wait_outcome=window_ended`. Carry `wait_windows_completed` (0..2, saturated) into every same-task request; records preserve it automatically. At count 1, the active authorized delivery may continue one more foreground window without asking again. At count 2, pause and offer explicit continuation. An explicit later resume allows one bounded window but does not reset that counter. No background timers or queues.

`wait_outcome=retry_deferred` means an existing retry timestamp cannot fit the current window: preserve it and offer later continuation. It does not identify whether the timestamp came from the API or the executor's initial delay. A 429 inside a window may recover only when its positive Retry-After fits the remaining budget. A returned failure receipt (including exhausted 429), 5xx/network timeout, unknown status or reconciliation stops host automatic continuation. Older receipts/records may omit these fields; retain the same task and never submit to upgrade its state.

A failed attachment handoff does not call content again: for a completed record with `reconciliation_required` not true, run `resume --host <host> --record <file>` to verify and expose its existing file. This completed-record path is local-only and does not resolve credentials or read the API. Then hand off the returned verified file. If no valid file is exposed, preserve existing files and retrieve the same index into a different directory. Across commands, use the recorded digest proof; without a record, reattach only the unchanged file from this active conversation's download receipt. If that identity is uncertain, preserve it and fetch the same index into another directory. Never mark delivered before the actual host handoff.

If submit output is unknown, only local cleanup of this command's temporary request file is allowed before stopping. Cleanup must never issue another API command, repeat POST or discard the task record.

## Support evidence

Normal JSON receipts include an allowlisted `support` block for this invocation.
It adds no request, config read, export, upload or persistent record. Only share
that block when the user requests troubleshooting information for private
support; do not publish the full receipt. See [failure-guide.md](failure-guide.md).
Its `request_id`, when present, correlates the latest HTTP response, not the
whole task. It is neither a task ID nor an idempotency key and cannot recover
an unknown submission. Older executors may omit this block; do not rerun a
paid request to obtain it.

## Explicit re-delivery and historical failures

`redeliver` requires an existing absolute record and explicit user intent to receive
one previously delivered index again. It verifies the recorded local file first,
without credentials or network. If missing, it may retrieve that same task/index;
changed or conflicting files are preserved, so select another existing directory
with `--output-dir`. Never resubmit or edit record proofs to recover a file.
`pending_redelivery_index` preserves this request across interruption; `resume`
continues it without inventing another one. Historical delivered indexes remain
unchanged. A `redelivery_index` receipt still needs actual new host handoff before
`delivered --record <record> --index <index>` clears the pending marker.

Terminal failure records retain only allowlisted classification in `last_failure`.
A recovered `failure_source=task_record` describes that historical failure, not a
fresh API request. Legacy records with no evidence remain cause-unknown; do not
assume they lack a permission, quota or content restriction to recommend a model
switch. A transient failed status GET must not replace terminal cause evidence.

## Bounded image batch (2-4 images)

For 2 to 4 independent image requests (generation or edit), use `image-batch` in one executor invocation instead of spawning multiple concurrent executor processes:

```text
"/absolute/skills/.puretokens-executor/puretokens-api" image-batch --host codex --request "/absolute/batch.json" --delete-request --output-dir "/absolute/output-dir"
```

Request JSON envelope (`items` length strictly `2..4`, `kind` omitted or `"image"`):

```text
{"items":[{"label":"jp","operation":"generate","model":"gpt-image-2.6","prompt":"..."},{"label":"kr","operation":"generate","model":"gpt-image-2.6","prompt":"..."}]}
```

Execution guarantees:
- **All-or-nothing offline preflight (0 POSTs)**: validates `--output-dir`, all item parameters, models, attachments, and distinct/new `record_path` values before any network call (`--dry-run` stops here and returns `batch_status: "validated"`).
- **Independent records & immediate circuit breaker**: submits items sequentially into separate task records (`autoRecordPath` under `--output-dir` if `record_path` is omitted) and halts remaining submissions immediately (`not_submitted`, 0 POSTs) on `401`, `402`, `403`, `429`, `5xx`, network/transport failures, or `unknown` submission outcomes.
- **Shared 90s parallel polling & individual resume**: polls all accepted pending tasks together in one bounded 90-second window and downloads/verifies completed artifacts as they arrive; any item still `pending` returns its own `record_path` and `resume` `next_command`. Hand off downloaded files and acknowledge actual handoffs with one `delivered-batch` or individual `delivered --method <tier>` calls. See [production](production.md) for shared fields, plan stages, compact output and optional metrics.
