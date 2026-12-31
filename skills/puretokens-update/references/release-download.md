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
5. Only GitHub timeout, DNS or connection failure, TLS handshake interruption
   or HTTP 5xx permits one Console fallback for the failed file. Explicit
   certificate trust failures, local security or permission errors, HTTP 4xx,
   invalid metadata and verification errors stop. Never disable TLS checks.

## Console fallback

Use https://console.puretokensx.com/releases/puretokens-skill/latest/release-manifest.json
with independent HTTPS verification. If GitHub selected a stable tag, replace
latest with that tag before reading the manifest. Require schemaVersion 2,
a numeric MAJOR.MINOR.PATCH version matching any selected tag and a 40-character
lowercase hex sourceCommit. Read fetchers[filename] for the exact OS script.
Require positive bytes up to 32 MiB and a lowercase 64-hex sha256. Download
v<version>/<filename> from the same fixed origin. Verify size and SHA-256
against the manifest and any known GitHub evidence before running install
locally. Never execute unverified bytes or retry a failed Console request.
Use GitHub metadata options only with authenticated-by-HTTPS GitHub metadata.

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

Without supplied bootstrap metadata, try GitHub release downloads first.
A complete HTTP 502, 503 or 504 allows one GitHub API lookup and asset GET. Once that asset passes size and digest verification,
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
  checks. Never return to the browser route.
- Each primary request keeps its existing 45-second budget, or 180 seconds
  for the archive. The one metadata lookup and one alternate request are
  separately bounded by the same limits; total failure time can therefore
  increase. There is no retry loop or guarantee of recovery.
- The same Console fallback conditions above apply to GitHub release files
  and API requests. Pin to the known version, otherwise use latest for the
  manifest only. Use the fixed Console origin even for older manifests
  without mirrorOrigin. Reject conflicting origins. Remain on Console for
  this invocation after switching. Verify the manifest and asset SHA-256
  and any known GitHub size and digest. Console failure stops.
- When upgrading an installation whose verified local executor binary already
  matches the target release's `executorSha256` and `platform`, fetch downloads
  the compact `puretokens-skill-<version>-skills.zip` text bundle (`skillsBundle`)
  instead of re-downloading the platform binary archive.
- Same-version integrity success still skips archive download, writes and
  init. No media POST or paid task is part of installation acceptance.
