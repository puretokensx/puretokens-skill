# Official release downloads

This is installation-only guidance, not an alternate inference transport.
The existing local command, HTTPS and directory permissions still apply.
No GitHub Token, new runtime, mirror or background service is required.

## First installation or old bootstrap

1. Make one anonymous GET to the fixed official metadata endpoint:
   https://api.github.com/repos/puretokensx/puretokens-skill/releases/latest
2. Require a stable tag of the form vMAJOR.MINOR.PATCH, draft=false and
   prerelease=false. Select exactly one uploaded asset named
   puretokens-skill-fetch.sh or puretokens-skill-fetch.ps1 for this OS.
3. Require its numeric asset ID, positive size (at most 32 MiB), and
   sha256 digest. Its url must be exactly the fixed repository API prefix
   https://api.github.com/repos/puretokensx/puretokens-skill/releases/assets/
   followed by that ID. Its browser_download_url must name the same
   repository, pinned tag and exact filename. Never execute metadata text.
4. Download that API asset URL once with Accept: application/octet-stream,
   allowing bounded HTTPS redirects only. Save to a unique temporary local
   file, verify both size and SHA-256 digest, then execute install with the
   already confirmed host/target where available. Never pipe a response to
   a shell. Keep the already verified metadata file until fetch exits, then
   clean both bootstrap files after completion.
5. A denied request, bad metadata, download failure or checksum mismatch
   stops before execution. Report the stage and safe error; do not read
   credentials, change permissions, install a runtime or try another source.

The API metadata and asset request each have a bounded 45-second timeout.
They are anonymous and never use gh authentication or local GitHub tokens.
The initial bootstrap cannot repair its own download before it runs.
Older hardcoded website prompts are not rewritten by this repository.

New fetch accepts that same invocation's metadata as an absolute regular
file through --release-metadata (Shell) or -ReleaseMetadata (PowerShell).
Use this only with the new fetch distributed with this guidance; published
v1.0.2 and older fetch do not accept it. Do not try an unsupported option and
retry on error. With no supplied metadata, the existing command still works.
Fetch validates the 2 MiB bound, stable unique self asset, fixed official
URLs, its own size and SHA-256, then pins all downloads to that snapshot.
It performs no new metadata lookup or browser-route probe. This saves work,
not trust: the caller must still obtain metadata from the official HTTPS
API and verify the bootstrap before execution. Do not use a historical cache
or treat self-verification as authenticating arbitrary local metadata.
The caller owns cleanup of the supplied file; fetch removes only its own
private snapshot. Changed release or asset evidence stops before sync.

## Managed fetch downloads

Without supplied bootstrap metadata, the normal browser-download path is
tried first. Only a complete HTTP 502, 503 or 504 permits a bounded alternate
lookup and asset GET. Once that asset passes size and digest verification,
the rest of this invocation uses the official asset API directly.

- Read official metadata at most once per invocation. For the initial
  latest manifest resolve latest; after a manifest is available resolve
  its exact tag, never a newer latest release. Cache only in the private
  temporary directory, removed when fetch exits.
- Validate the stable tag and unique uploaded asset, fixed repository URLs,
  size and digest as above. Fetch one asset with application/octet-stream,
  then retain all existing manifest, source commit, selector, archive and
  executor checks. A fallback manifest must match the API-selected tag.
- Reuse the successful route only in this process and only for that pinned
  release. Every later asset still requires unique metadata, size and digest
  checks. A later API error stops; never return to the browser route.
- Each primary request keeps its existing 45-second budget, or 180 seconds
  for the archive. The one metadata lookup and one alternate request are
  separately bounded by the same limits; total failure time can therefore
  increase. There is no retry loop or guarantee of recovery.
- Permission, TLS, local I/O, 401/403/404/429 and integrity failures stop.
  When GitHub `release-manifest.json` (`/latest/release-manifest.json`) or a
  pinned `vMAJOR.MINOR.PATCH/<asset>` download fails with `timeout`,
  `dns_failure` or `connection_failure` on GitHub, fetch may try the fixed
  official mirror (`https://console.puretokensx.com/releases/puretokens-skill`,
  declared in `release-manifest.json` via `mirrorOrigin` for pinned assets) at
  most once and must still pass all manifest schema/commit checks plus the exact
  SHA-256 (and size when known) from the verified manifest/metadata before
  extraction or execution. The mirror never replaces checksum verification.
- When upgrading an installation whose verified local executor binary already
  matches the target release's `executorSha256` and `platform`, fetch downloads
  the compact `puretokens-skill-<version>-skills.zip` text bundle (`skillsBundle`)
  instead of re-downloading the platform binary archive.
- Same-version integrity success still skips archive download, writes and
  init. No media POST or paid task is part of installation acceptance.
