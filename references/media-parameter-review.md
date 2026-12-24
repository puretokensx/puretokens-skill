# Media Parameter Review

The dated sections below preserve review provenance, not multiple active
contracts. The November 17 source follow-up extends the November 7 baseline
included in 1.0.0 and the published dimension correction in 1.0.4. The 1.0.6
release record distinguishes publication from installed-client or production evidence. Older IDs,
defaults and publication wording apply only to their dated snapshots. See
the versioned acceptance records for publication evidence and the current
profiles for executable parameter rules.

## Public catalog and generation inputs – 2026-12-24

The anonymous base catalog contains 56 media IDs. Compared with December 19,
three IDs entered selection and four left. The only other changed row was
`grok-imagine-image-2.0`. Reviewed Web revision `0325fb765` against
`config/model-metadata-official.json`, the image and video adapter guides,
and the gateway's generation input checks. No paid request was made.

| Exact ID | Current Skill contract |
| --- | --- |
| `grok-imagine-image-2.0` | One output, default 1:1 and 1k. Edits use up to 14 ordered HTTPS originals in `image`. |
| `muse-image-2.0` | 1–4 outputs, WebP, PNG or JPEG. Edits use up to 10 ordered HTTPS originals in `images`. |
| `grok-imagine-video-1.5` | 1–15 seconds. Only frame operations may omit prompt text. Text or first frame supports 1080p. Last frames and up to 14 reference images cap resolution at 720p. |
| `muse-video-2.0` | Prompt required, 4–30 seconds at 720p. The last frame requires a first. Both count toward 20 images, plus five videos and five audio references. |

The reviewed supplement carries optional HTTPS reference arrays from the
same JSON generation route into the two declared frame operations. It
preserves each existing restriction. Local files, direct supplier polling,
and undeclared continuation fields are outside these profiles. Former
`grok-imagine-image`, `grok-imagine-image-quality`, `grok-imagine-video`,
`grok-imagine-video-1.5-preview` and the earlier `muse-video` are excluded
from new requests. They remain usable for same-task recovery.

## Public catalog and frame roles - 2026-12-19 (2.4.0)

The anonymous public catalog grew from 54 to 57 media IDs. The three additions
are `seedance-2.6`, `seedance-2.6-flash` and `kling-4.5-preview`. Existing
projected model rows were unchanged. The Web production revision `fc9cc1600`
documents the controls in `docs/architecture/media-request-contract.md`.
The Kling text operation declares an empty input map, which can be omitted
in the public projection. Its frame mode is selected by the gateway.

The Web gateway's `relay/channel/task/seedance/adaptor.go` compacts nonempty,
distinct frame URLs before assigning numbered slots. For these three IDs,
supplement first and paired frames only when both properties remain declared.
Reject a standalone end frame and identical start/end URLs to preserve roles.
Use the declared mixed-reference JSON operation only on the two Seedance IDs.
Coverage includes offline request preparation and simulated catalog fallback.
No account eligibility or billed generation has been verified.

## Source follow-up - 2026-11-17 (1.0.6)

The anonymous fixed console `/api/product/docs/model-catalog` snapshot now
contains 49 image/video models. Only `dola-seedream-5.5` and
`gemini-3.1-flash-image` are new relative to the November 8 capture; retained
schemas are unchanged after the existing reviewed projection. The first model
uses JSON `/v1/images/generations` for both generation and editing, with 1-10
HTTPS image references only. Gemini edits use JSON `/v1/images/edits`, with
1-14 HTTPS references or reviewed executor-encoded local raster files. Do not
enable local Seedream files, arbitrary caller data URLs or alternative upload
routes. Existing default dimensions remain model-specific; image/video defaults
remain `gpt-image-2.6` and `MiniMax-H3`.

The exact `seedance-2.5-flash` is absent from this public snapshot. Its new
embedded profile is separately source-reviewed from the Web metadata, with its
own review date and source hash, not added to the live-catalog snapshot. It
accepts 4-30 integer seconds, 480p/720p and 21:9, 16:9, 4:3, 1:1, 3:4, 9:16;
declared defaults are 5 seconds, 720p and 9:16. Reject auto, 1080p/2k/4k and
generate_audio. Reuse the reviewed Seedance frame supplement only while both
frame fields are declared. Local references use only declared multipart roles;
mixed HTTPS references use JSON `/v1/videos`. Frame inputs and mixed references
remain mutually exclusive. Limits are 30 images, 10 videos, 10 audios and 50
total; these direct-API bounds do not override the narrower Switch Product API
limit. Source profile fallback must not invent live discovery or change
historical tasks. No paid generation or real-host acceptance was performed.

SVG output now matches the Web's bounded embedded-raster contract: only
`image` elements may contain PNG/JPEG base64 data in href/xlink:href. Verify
strict base64, matching decoded format and complete image decode before
acceptance. Bound each dimension to 16384, each raster to 16 million pixels
and the document's embedded rasters to 32 million pixels; retain the 8 MiB SVG
limit. Only raster href bypasses the ordinary 64 KiB attribute limit. Existing
XML/CSS, depth, token, attribute, reference-cycle and expansion limits remain;
scripts, external resources, nested SVG/HTML and damaged bytes remain rejected.
Only exact reviewed GPT 2.6 IDs with explicit output_format=svg qualify, and
download/recovery preserve original bytes. This source incompatibility is
separate from historical JPEG transfer stalls and is not evidence of their cause.

## Published dimension follow-up - 2026-11-10

Included in stable 1.0.4; publication evidence is recorded in
`acceptance/1.0.4-release.md`. This does not identify the cause of unrelated
HTTP 400 image-edit reports.

New image generation and editing now materialize omitted dimension defaults
from the selected profile before validation and submission. This closes the
gap where constraints used `image_size`/`aspect_ratio` defaults in memory but
the actual request omitted them. GPT 2.6 uses its declared `1K` and `1:1`;
other models retain their own declarations. Explicit values win, and explicit
`size`/pixel dimensions suppress competing defaults. Declared size-expression
precedence remains authoritative; otherwise only one of `image_size`,
`resolution`, `size` is defaulted, with a declared aspect ratio. Unsupported
fields and undeclared defaults are not invented. Invalid defaults or
combinations stop locally without catalog retries, resolution changes or POST.
Effective safe dimensions appear in new receipts/records; existing tasks,
counts, quality, model selection and other media kinds are unchanged.
This source fix and offline regression evidence do not establish the cause
of any individual production failure or real-host generation acceptance.

## Current review - 2026-11-07

The publication follow-up is recorded in `acceptance/web-model-review-20261106.md`.
The anonymous snapshot contains 149 models and 48 dedicated media declarations:
22 image and 26 video. Installed selection additionally retains the separately
reviewed source-only viduq4-preview profile. The retired kling-v3 and
kling-v3-turbo routes leave selection and reject new tasks, without blocking
historical task recovery. Missing catalog IDs are not aliases for new
models and do not invalidate old task recovery. The final November 7 capture
no longer lists muse-video, so it leaves new selection without a permanent
retirement claim. Following the user's November 7 selection, the image default
is now exact `gpt-image-2.6` and embedding defaults to
`qwen3.7-text-embedding`. Video remains `MiniMax-H3`; explicit choices and
existing task models are unchanged.

Submission and filtered discovery validate operation-specific fields, image
format/size combinations, standard versus sequential counts and combined input
and output limits. Seedream sequence counts must match explicit `n`/requested
count and `sequential_image_generation_options.max_images`; the executor still
caps all task output at eight. GIF is permitted only by each model's declared
operation/size rules and survives receipts/records. Download and proof recovery
must match an explicitly requested output format; mismatches stop without
conversion or resubmission. GIF bytes and extension stay unchanged. Historical
records lacking output_format are not constrained by today's model defaults.
Explicit SVG is supported only for the three exact GPT 2.6 IDs. Preserve the
original bytes after complete HTTP 200 delivery, an 8 MiB limit and bounded
static XML/CSS validation. Scripts, external resources and unsafe structures
are rejected, never stripped or converted. Host file handoff remains separate.
Wan mode-specific resolution rules apply to named 1K/2K/4K tiers, not explicit
pixel dimensions; declared Seedream dimension bounds remain enforced separately.

GPT 2.6 base edits exclude GIF, while flare/sunburst allow GIF edits at 1K only.
Vidu keeps `generate_audio`/`seed` and gains mode restrictions for voice/watermark
fields. The four exact Super Vega Pro profiles support explicit
`return_last_frame=true`: video index 0 and tail-frame image index 1, with the
original requested_count still 1. Verify the original task's artifact manifest
before the fixed last_frame content route; never follow returned URLs. Both
artifacts have independent proof and handoff records. Missing tail output stops
same-task recovery without changing the request or resubmitting.
Wan uses `audio` as a boolean, duration `-1` or 2-30 and declared HTTPS reference
operations. The 2026-11-08 source update adds reviewed `native_generation` for
the two exact Wan 3.0 IDs at `/v1/videos`: bounded `input.prompt/media` and
nested settings, including public HTTPS `file/link` with explicit
`prompt_extend=true`. No flat/native mixing, local upload, resource creation
or client idempotency guarantee. The dedicated validator enforces roles,
counts, prompt consistency and settings before networking; records never
store the native inputs. See the installed Wan native usage guide.

Generic JSON operations can use multipart only when every local role explicitly
declares that transport. The reviewed `preferDirectImageUpload` policy applies
to local PNG/JPEG/WebP references only. The executor validates all originals
before requesting tickets at `/v1/media/uploads`. Each file is limited to 14 MiB
and the complete equivalent inline JSON body to 20 MiB.

| Models | Supported local roles for direct upload |
| --- | --- |
| `gemini-3.0-pro-image`, `gemini-3.1-flash-image`, `gemini-nano-banana-2.1`, `gemini-nano-banana-3` | Ordered `images` array for image edits |
| `veo-3.1`, `veo-3.1-lite` | `first_frame_image` alone or paired with `last_frame_image` |
| `veo-3.1-fast` | Same frame roles or an ordered `reference_images` array |
| `omni-flash` | `first_frame_image` or an ordered `reference_images` array |

The selected profile still governs operation, resolution and count limits.
After successful R2 PUTs, opaque asset IDs occupy the same JSON fields.
A failed ticket or PUT stops further uploads and selects in-memory
`local_file_data_url` encoding for all local images before the single task POST.
A lost task receipt never triggers a second POST. Caller-supplied data URLs,
third-party rehosting and silent text-only fallback remain disallowed.
On reviewed GPT Image 2.6 edits, local originals can use R2 while the executor
keeps one local PNG mask inline (14 MiB mask and 20 MiB JSON limits). Only
originals receive tickets. When this mixed transport is unavailable, all-local
edits use the original multipart request before the only generation POST.
HTTPS originals with a local mask retain the existing masked edit contract.
Audio transcription remains multipart and voice conversion uses inline audio.
Neither standalone audio endpoint resolves reference asset IDs.

Seedance local `reference_video` and `reference_audio` operations use direct
upload only when the selected model also declares the corresponding HTTPS array
in JSON `video_generation` on the same endpoint. The executor identifies
MP4/MOV and MP3/WAV/M4A from file bytes and checks the declared MIME types,
byte and count limits. It sends ordered IDs in `reference_videos` or
`reference_audios`, including a one-element array for a single file. Native
MP4/MOV files up to 50 MiB retain their original bytes on both paths.
Larger clips retain the existing size reduction and limit checks. An unavailable
ticket or failed PUT uses the original multipart operation for the full set
before the only task POST. A failed response to that POST never selects another
transport. The gateway issues temporary objects under the existing one-day
`api-direct/` lifecycle rule, including uploads abandoned before task creation.

Multipart PNG/JPEG/WebP parts declare their native `Content-Type` from the same
byte snapshot used for the attachment digest, never from the filename or a
caller-provided MIME value. Preserve every reference's field, order and original
bytes (including masks); do not convert or rehost files. Unrecognized bytes keep
the generic binary type and are not relabeled as images. The 1.0.4/1.0.5 serializer
used a generic binary type for these parts, which is rejected by the current
image-edit protocol decoder. Local serialization and decoder regression tests
are not a paid production image-edit acceptance result.
The MIME correction alone does not establish end-to-end acceptance. The
gateway decoder emits `{__fileRef, mimeType}`, which older staging code rejects.
The companion local gateway fix (patch 333 in PureTokenPlus_web) accepts only
optional PNG/JPEG/WebP MIME metadata alongside a request-resolved file ref; it
retains unknown-field, unknown-reference and native-byte validation. Its
regression exercises the real decoder, two-file local storage staging,
replacement and driver serialization; JSON references remain unchanged.
Neither fix is a production acceptance result. The Skill and gateway need
separate releases; installing a Skill does not update the gateway. Preserve
the declared multipart route, reference order and bytes, without a workaround.

Exact gpt-image-2.6, gpt-image-2.6-flare and gpt-image-2.6-sunburst also support
JSON `masked_image_edit`: 1-10 declared HTTPS originals plus one local PNG mask.
Only the executor encodes the validated immutable mask in memory, under the
same 14 MiB/20 MiB bounds. Caller data URLs, duplicate roles, local originals
mixed into this operation and unreviewed models stop. All-local multipart
image/mask editing is unchanged. The same reviewed projection is applied after
a single profile-gap catalog GET, not only during installation/discovery.

Six exact `kling-video-*` IDs now have dedicated installed profiles. Flat
parameters use `/v1/videos`; motion control permits an empty prompt with the
required character image/action video and orientation. Omni feature/base modes
validate audio/multi_shot and material counts. A separate `native_video` operation
accepts bounded contents/settings/options for these six exact IDs at /v1/videos.
It rejects flat/native mixtures, unknown fields, invalid roles, counts, URLs and
IDs before networking. Existing element/voice IDs are allowed only in reviewed
roles; resource creation, voice cloning and idempotency claims remain excluded.
Exact-model request guards also enforce reference-only V4 adaptive ratio,
distinct bounded existing voice IDs, mode-specific prompt lengths and material
counts even if an installed/live schema is missing. Source-controlled ratios
are rejected when they would be silently ignored; declared reference-mode
ratios remain available. A combined role still requires a declared transport.

Gemini TTS and Lyria now use a separate asynchronous audio task protocol with
one submission, original-task recovery and verified WAV/MP3 bytes. Synchronous
audio and StepFun music retain their own routes. See the audio execution
contract; fixture success is not real Key, billing or host playback acceptance.
Realtime voice, voice cloning and subject/resource creation are deliberately
outside the requested Skill scope. Audio translations remain unavailable: the
generic gateway route exists, but no currently public exact model has a verified
native translation contract. Do not substitute ASR plus a chat model.

## Historical review - 2026-10-24

The anonymous production catalog now lists 129 models, with 38 explicit media
declarations (15 image, 23 video). Kling V3/Turbo and the five reviewed Super
Vega IDs now declare dedicated video schemas. They already have reviewed
profiles: this refresh does not add another adapter or relax their bounds.
Six Qwen/Wan provider display values now say Alibaba. No prior media ID was
removed in this refresh.

Installed selections remain 15 image and 24 video profiles. All parameter
schemas and source-review metadata stay unchanged; `viduq4-preview` remains
reviewed source-only and absent from the public listing. Defaults remain exact
`gpt-image-2.5-flare` and `MiniMax-H3`. All 18 reviewed audio, three Jev and
three embedding/rerank IDs remain visible, without new protocol claims.
Public visibility is not current Key permission, route health or host delivery.

Switch's current source directory has 23 clients; Skills still registers 19.
DeepSeek Bot is separate from both Harness hosts and remains unsupported.
Claude Desktop's default-first model array and Grok Build's exact display
names do not change credential selection; committed writer fixtures cover
the new shapes and rejection of invalid active selections. See
`acceptance/client-model-sync-20261024.json` for source identities and tests.

## Historical review - 2026-10-21

Production follow-up at 02:27:05 UTC: the anonymous catalog now lists 124 models,
including 31 explicitly declared media models (15 image, 16 video). Remove
`minimax_h3` and `seedance2.0` from new installed selections. The exact reviewed
`MiniMax-H3` is now publicly listed and becomes the video default; it is not an
alias for the retired ID, and existing tasks keep their original identity.
Its references remain JSON public HTTPS URLs only, not local multipart files.
Retained image/video schemas are unchanged after the existing reviewed
supplements and restrictions. Nine reviewed ElevenLabs IDs are now listed;
all 18 reviewed audio, three Jev and three embedding/rerank IDs are visible.

The live catalog now declares dedicated video schemas for `MiniMax-H3`,
`viduq3-pro` and `viduq3-turbo`; seven other reviewed video IDs still have only
generic `openai` endpoints, and `viduq4-preview` is not listed. Keep the public
schemas unchanged in the catalog, but preserve the separately reviewed embedded
boundaries and provenance in installed profiles. A live metadata addition must
not silently replace the reviewed reference limits, required frame combinations
or Vidu controls. Source-only profiles remain separate from live availability;
visibility is not dedicated-route, model-group permission or delivery acceptance.
Anonymous `/v1/media/models` returns 401, as expected for an authenticated route;
no real credentials or paid requests were used. Web metadata source hash still
matches the reviewed profiles. Evidence is recorded in the production follow-up
of `acceptance/client-model-sync-20261021.json`.

The earlier 01:59 UTC capture (125 total, 28 explicitly declared media) is
superseded by this metadata rollout; its digest remains in the evidence record.

### Pre-deployment comparison

Public production comparison remains 114 total / 30 media (15 image, 15 video),
with unchanged IDs and schemas. Defaults remain gpt-image-2.5-flare and minimax_h3.
The 0.19.6 source candidate adds 11 separately marked reviewed video profiles:
Kling V3/Turbo, Vidu Q3 Pro/Turbo/Q4 Preview, exact MiniMax-H3 and five exact
Super Vega names. These are NOT additions to the captured public catalog.
`runtime/executor/reviewed-video-profiles.json` records their Web source hash;
profile generation preserves sourceReview and index supportScope metadata.

The executor embeds the same source profiles, so missing/stale installed files
cannot expand these exact models. Parameter combinations enforce visual/audio
requirements, frame/reference exclusion, count totals, duration and resolution.
Filtered discovery requires BOTH live declarations and the reviewed boundary;
it never invents live models/operations. Existing task recovery is unchanged.
Source requests use JSON public HTTPS references only; no local attachment
transport is inferred. Optional Vega tail-frame delivery is excluded until a
native attachment contract exists. The source profiles do not grant permission
or prove deployment, HEVC playback or billing acceptance.

Model IDs preserve bounded internal ASCII spaces end-to-end; padding, repeated
spaces, controls, path separators and shell syntax remain rejected. No aliases
connect MiniMax-H3 and minimax_h3.

ElevenLabs adds nine reviewed synchronous audio IDs with explicit model-specific
fields. See audio-execution-contract.md; music_v2_5 remains separate from async
StepFun music. Client display ChatGPT retains internal host codex. TRAE is source
and fixture support only, pending publication and real-host acceptance. Evidence:
acceptance/client-model-sync-20261021.json.

## Historical review - 2026-10-18

Anonymous production catalog capture at 2026-10-18 12:14:13 UTC: 114 models,
including 15 image and 15 video models. Compared with the earlier 02:05 UTC
capture, add `wan3.0-video` and `wan3.0-video-prime`, remove
`grok-imagine-image-2.0` from installed selection, and refresh the two Grok
generation ratio enums. All other retained media schemas are unchanged.
Existing tasks retain their exact model IDs. Defaults remain
`gpt-image-2.5-flare` and `minimax_h3`. Evidence:
`acceptance/client-model-sync-20261018.json`.

- Web source `b3c481d7` closes `video_edit` for exact
  `grok-imagine-video-1.5` and `grok-imagine-video-1.5-preview`. The standard
  Grok edit inherits the source timeline and geometry, caps output at 720p and
  accepts a source no longer than 8.7 seconds. Its provider body omits
  `duration`/`seconds`, `aspect_ratio`/`aspectRatio` and `resolution`.
  Source: `PureTokenPlus_web/docs/architecture/video-provider-adapters.md`
  and the official xAI video-editing contract.
- `runtime/executor/reviewed-media-policy.json` is the shared, embedded,
  exact-model restriction source for installed profiles, catalog projection,
  filtered discovery and pre-submission validation. These restrictions only
  narrow capabilities and override stale live declarations. They do not
  override authentication, add a preflight, or affect existing-task recovery.
- Reject conflicting user parameters locally before any catalog read or POST;
  explain the limitation rather than discarding requested controls. Source
  byte inspection stays in the gateway; Skills do not download or rehost input.
- The post-deployment public schema now declares Grok generation ratios
  `21:9` and `5:2` for `grok-imagine-video` and `grok-imagine-video-1.5`.
  Synchronize these exact enums into the candidate profiles. This resolves
  the earlier metadata rollout dependency; it does not enable video editing
  for 1.5 or allow ratio controls on standard Grok edits.
- Both Wan profiles declare duration 2–30 seconds, `480p`/`720p`/`1080p`,
  the returned ratios including `adaptive`, and fixed `/v1/videos` operations.
  JSON `video_generation` permits mixed public HTTPS image/video/audio
  references, at most 10/5/5. Separate declared multipart operations carry
  the current first-frame, image, video or audio attachment bytes. Last-frame
  input, automatic duration `-1`, supplier `media[]` and `prompt_extend`
  controls are not part of these installed public operations. Supplier routing
  and prompt expansion stay in the gateway.
- Reviewed audio, Jev, embedding and rerank IDs remain publicly listed; no
  dedicated request-contract expansion was found in this comparison. General
  chat-model changes need no static media profile or chat-model alias here.
  Web/Switch still list the same 22 client identities. The published Skills
  release is still 0.19.4; these updates belong to source candidate 0.19.5.

This review records source and synthetic compatibility only. It includes no
authenticated model-permission check, paid call or real-host attachment proof.

## Historical review - 2026-10-14

The anonymous production catalog returned 111 models, including 16 image and
13 video models. The refreshed selection contains 29 media profiles; source
hash and comparison details are in `acceptance/client-model-sync-20261014.json`.

- Add exact `gemini-nano-banana-2.1` and `muse-video` selection profiles with
  their declared dedicated APIs and attachment operations. Remove
  `wan3.0-video` and `wan3.0-video-prime` from installed selection only; existing
  task records retain their original model IDs.
- All five GPT Image variants now declare only `image_size=1K`. Remove the
  previous 2K/4K values and their ratio mappings rather than silently converting
  a user's size request.
- H3 retains `adaptive` and its existing frame/reference operations. Remove
  undeclared resolution, seed and watermark fields, and retain the newly
  declared JSON generation/reference operation.
- Synchronize Nano Banana and Seedance parameters and operations from this
  capture. Explicit live definitions continue to take precedence over the
  separately reviewed first/last-frame supplement.
- Keep user-approved defaults `gpt-image-2.5-flare` and `minimax_h3`.

This is public contract synchronization. It adds no evidence of authenticated
model permission, paid generation, real-client acceptance or native delivery.

## Historical review - 2026-10-04

2026-10-04复核：公开目录112项，29个媒体profile（15图片、14视频）。仅移出未再列出的 `seedream-5.0-pro`，不据此推断永久下线；其余schema经现有审核补充后未变。默认图片 `gpt-image-2.5-flare`、视频 `minimax_h3` 保持；H3首尾帧使用 `image_to_video` 与声明的first/last字段。当前所有图片profile仅声明n=1；多结果执行机制用仓库合成profile测试，不作为线上批量能力声明。脱敏证据见 `acceptance/client-model-sync-20261004.json`。

## Historical review - 2026-10-03

The public catalog snapshot captured at 02:02 UTC on 2026-10-03 declares 30 media models. See `acceptance/client-model-sync-20261003.json` for source hash and exact additions/removals; the September findings below are historical and superseded where they conflict.

- GPT Image adds exact `gpt-image-2.5-flare` and `gpt-image-2.5-sunburst`. All five current variants declare 1K/2K/4K, ten ratios, quality/output formats and at most ten references. Public tasks remain asynchronous.
- New image profiles: qwen-image-3.0, qwen-image-3.0-pro, wan2.7-image, wan2.7-image-pro. Their edit operations declare JSON `images` HTTPS URLs, not local file upload. Do not upload/rehost user attachments to manufacture this transport.
- User-approved defaults are `gpt-image-2.5-flare` for images and `minimax_h3` for videos; both exact IDs and their full input schemas were rechecked against the public catalog at 02:40 UTC on 2026-10-03. Removed IDs are removed only from installed selection, not rewritten in existing task records. minimax_h3 is an exact distinct ID, never an implicit alias of minimax-h3.
- New video profiles: seedance2.0, omni, veo_fast, veo_lite, veo_quan, minimax_h3. Seedance2.0 and current seedance-2.5 require explicit duration; operation inputs are JSON HTTPS URLs. omni video_edit also declares JSON URL transport. Veo profiles omit native attachment operations, so do not claim that local attachments work.
- Seedance-2.5 no longer declares frame fields; it no longer receives the reviewed first/last-frame supplement. Seedance-2.0/Fast/Mini still declare both fields and retain that separately sourced supplement.
- Executor recognizes `https_url` and `public_https_url` as the same bounded public-only reference transport, checks declared input counts including scalar URLs, and enforces Minimax last-frame/first-frame and reference exclusivity. Added video_urls to reference validation so private URLs cannot pass as ordinary parameters.
- Reviewed Step audio and Jev IDs are publicly listed now, but dedicated API permissions and native output remain unverified. Realtime/Qwen audio, embeddings and rerank are not enabled by a generic OpenAI catalog label; Web audio contract dated 2026-10-01 explicitly withdraws Qwen workspace support.

No real-host, paid task, account entitlement or attachment acceptance is claimed.

## Historical review — 2026-09-18

Reviewed 2026-09-18. Public source: the production console's
`/api/product/docs/model-catalog`. This is selection metadata, not authenticated
model access or paid generation proof.

- GPT Image: exact IDs are `gpt-image-2`, `gpt-image-2.5` and
  `gpt-image-2(Sub)`. Retire Flare/Sunburst selection profiles without adding
  replacement aliases or rewriting existing task identities.
- All three declare only `image_size=1K`, `n=1`, at most ten URL references
  or multipart image-edit files, `quality=auto|low|medium|high`,
  `output_format=png|jpeg|webp`, and `response_format=url`.
  Ratios are `1:1`, `2:3`, `3:2`, `3:4`, `4:3`, `4:5`, `5:4`, `9:16`,
  `16:9`, `21:9`; do not retain the retired variants' `3:1`/`1:3`.
  Pricing rows are not authority to enable 2K/4K.
- Enforce `aspect_ratio_by_image_size` in both query filters and submission,
  using declared defaults for omitted fields. Model IDs permit one bounded
  parenthesized suffix while still rejecting path separators and traversal.
  Submission, query projection, safe receipts and continuation retain the
  exact ID. Supplier routing stays inside the gateway; public task lifecycle
  remains asynchronous.
- The catalog still contains 12 image and 11 video models. All other public
  parameter and operation declarations match the previous snapshot. Backend
  adapter additions alone do not expand the installed public API contract.
- Nano Banana 2, Lite and Pro: the live aspect-ratio enums no longer declare
  `4:5` or `5:4`. Synchronize those enums exactly; do not silently convert ratios.
- Seedance 2.0, Fast, Mini and 2.5: the live schema still declares
  `first_frame_image` and `last_frame_image`, but omits their operation entries.
  Retain the previously supported frame operations using an explicit reviewed
  supplement first reviewed on 2026-09-12, not a merge of arbitrary stale
  metadata.
- Local Web source evidence:
  `upstream-new-api-src/relay/channel/task/seedance/adaptor.go`,
  `normalizeRequestForModel`, reads both frame fields and rejects mixed
  frame/general references. `adaptor_test.go`,
  `TestNormalizeRequestMapsFirstLastFramesToDocumentedPayload`, verifies that
  mapping and rejection. These were read in `PureTokenPlus_web`; that repository
  and production settings were not modified.

`scripts/reviewed-media-supplements.mjs` records local compatibility additions
separately from the public capture. It only fills absent operation/constraint
entries for the four exact models while both frame fields remain declared.
Explicit live definitions take precedence. Missing fields do not receive a
supplement. All other parameters come directly from the public schema.

No new real-host, authenticated catalog, paid task, or media delivery acceptance
is claimed by this refresh. Existing frame regression tests remain in place.
