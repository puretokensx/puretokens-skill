import assert from "node:assert/strict";
import { test } from "node:test";
import { execFile as execFileCallback } from "node:child_process";
import { promisify } from "node:util";
import { cp, mkdir, mkdtemp, readFile, readdir, rm, writeFile, chmod, stat, symlink } from "node:fs/promises";
import { createHash } from "node:crypto";
import os from "node:os";
import path from "node:path";
import { repositoryRoot } from "../scripts/skill-registry.mjs";
const execFile = promisify(execFileCallback);
const commit = "a".repeat(40);
const version = "0.17.0";
const scripts = ["puretokens-skill-install.sh", "puretokens-skill-install.ps1", "puretokens-skill-fetch.sh", "puretokens-skill-fetch.ps1"];

test("PowerShell download diagnostics classify exceptions and suppress private messages", async t => {
  try { await execFile("pwsh", ["-NoProfile", "-Command", "$PSVersionTable.PSVersion.ToString()"]); }
  catch (error) { if (error.code === "ENOENT") { t.skip("PowerShell is unavailable; Windows execution remains unverified"); return; } throw error; }
  const { stdout } = await execFile("pwsh", ["-NoProfile", "-File", path.join(repositoryRoot, "test/support/windows-download-diagnostics.ps1")]);
  assert.match(stdout, /14 failure cases and one explicit successful continuation passed/);
});

async function fixture(t) {
  const root = await mkdtemp(path.join(os.tmpdir(), "pt-distribution-test-"));
  t.after(() => rm(root, { recursive: true, force: true }));
  const source = path.join(root, "puretokens-skill");
  await mkdir(path.join(source, "runtime/executor/bin"), { recursive: true });
  await mkdir(path.join(source, "scripts"));
  await mkdir(path.join(root, "home"));
  await mkdir(path.join(root, "tmp"));
  await writeFile(path.join(source, "README.md"), "fixture\n");
  await writeFile(path.join(source, "LICENSE"), "MIT License fixture\n");
  await writeFile(path.join(source, "package.json"), JSON.stringify({ version }, null, 2));
  await cp(path.join(repositoryRoot, "skills"), path.join(source, "skills"), { recursive: true });
  for (const script of scripts) await cp(path.join(repositoryRoot, "runtime", script), path.join(source, "runtime", script));
  // Match the shell installer, including a translated shell on Apple Silicon.
  const architecture = (await execFile("uname", ["-m"])).stdout.trim();
  const platform = `${process.platform === "darwin" ? "darwin" : "linux"}-${["arm64", "aarch64"].includes(architecture) ? "arm64" : "amd64"}`;
  // Exercise inventory validation with the actual candidate executable.
  const binary = await readFile(path.join(repositoryRoot, "runtime/executor/bin", `puretokens-api-${platform}`));
  const binaryPath = `bin/puretokens-api-${platform}`;
  await writeFile(path.join(source, "runtime/executor", binaryPath), binary, { mode: 0o755 });
  await writeFile(path.join(source, "runtime/executor/manifest.json"), JSON.stringify({
    schemaVersion: 1, name: "puretokens-api-executor", version,
    artifacts: { [platform]: { path: binaryPath, sha256: createHash("sha256").update(binary).digest("hex") } }
  }, null, 2));
  const env = { ...process.env, HOME: path.join(root, "home"), CODEX_HOME: path.join(root, "home/.codex"),
    XDG_CONFIG_HOME: path.join(root, "home/.config"), OPENCODE_CONFIG_DIR: "",
    TMPDIR: path.join(root, "tmp"), GITHUB_SHA: commit };
  return { root, source, platform, env, target: path.join(root, "target") };
}

test("repackaging replaces the archive and removes deleted members", async t => {
  const f = await fixture(t);
  const builder = path.join(f.source, "scripts/package-platform-releases.mjs");
  await cp(path.join(repositoryRoot, "scripts/package-platform-releases.mjs"), builder);
  const obsolete = path.join(f.source, "skills/puretokens-image/obsolete.json");
  await writeFile(obsolete, "{}");
  await execFile(process.execPath, [builder], { env: f.env });
  await rm(obsolete);
  await execFile(process.execPath, [builder], { env: f.env });
  const releases = path.join(f.source, "dist/releases");
  const { stdout } = await execFile("unzip", ["-Z1", path.join(releases, `puretokens-skill-${version}-${f.platform}.zip`)]);
  assert.doesNotMatch(stdout, /obsolete.json/);
  assert.equal(stdout.split("\n").filter(p => /runtime\/executor\/bin\/.+/.test(p)).length, 1);
  assert.equal(JSON.parse(await readFile(path.join(releases, "release-manifest.json"), "utf8")).sourceCommit, null);
  assert.equal((await readdir(releases)).some(p => p.endsWith(".tmp")), false);
});

async function mockDownloads(f, mode = "platform", apiMode = "valid") {
  const tools = path.join(f.root, "tools");
  await mkdir(tools);
  await execFile("zip", ["-qr", path.join(f.root, "platform.zip"), "puretokens-skill"], { cwd: f.root });
  const checksum = createHash("sha256").update(await readFile(path.join(f.root, "platform.zip"))).digest("hex");
  const selectorChecksum = createHash("sha256").update(await readFile(path.join(f.source, "runtime/puretokens-skill-install.sh"))).digest("hex");
  const executorChecksum = createHash("sha256").update(await readFile(path.join(f.source, "runtime/executor/bin", `puretokens-api-${f.platform}`))).digest("hex");
  await writeFile(path.join(f.root, "release.json"), JSON.stringify({ schemaVersion: 2, version, sourceCommit: commit, installers: {
    shell: {filename: "puretokens-skill-install.sh", sha256: selectorChecksum},
  }, files: {
    [f.platform]: { filename: `puretokens-skill-${version}-${f.platform}.zip`, sha256: mode === "bad-checksum" ? "0".repeat(64) : checksum, executorSha256: executorChecksum }
  } }, null, 2));
  const apiFiles = [
    [101, "release-manifest.json", "release.json"],
    [102, "puretokens-skill-install.sh", "puretokens-skill/runtime/puretokens-skill-install.sh"],
    [103, `puretokens-skill-${version}-${f.platform}.zip`, "platform.zip"],
    [104, "puretokens-skill-fetch.sh", "puretokens-skill/runtime/puretokens-skill-fetch.sh"]
  ];
  const metadata = {tag_name: `v${version}`, draft: false, prerelease: false, body: 'Ignored "quoted" text and braces {}\n with escapes', assets: []};
  for (const [id, name, file] of apiFiles) {
    const bytes = await readFile(path.join(f.root, file));
    metadata.assets.push({id, name, state: "uploaded", size: bytes.length, digest: `sha256:${createHash("sha256").update(bytes).digest("hex")}`,
      url: `https://api.github.com/repos/puretokensx/puretokens-skill/releases/assets/${id}`,
      browser_download_url: `https://github.com/puretokensx/puretokens-skill/releases/download/v${version}/${name}`});
  }
  if (apiMode === "wrong-tag") metadata.tag_name = "v9.9.9";
  if (apiMode === "draft") metadata.draft = true;
  if (apiMode === "prerelease") metadata.prerelease = true;
  if (apiMode === "missing") metadata.assets = [];
  if (apiMode === "duplicate") metadata.assets.push(metadata.assets[0]);
  if (apiMode === "wrong-origin") metadata.assets[0].url = "https://example.invalid/asset";
  if (apiMode === "wrong-browser-url") metadata.assets[0].browser_download_url = "https://example.invalid/asset";
  if (apiMode === "bad-digest") metadata.assets[0].digest = `sha256:${"0".repeat(64)}`;
  if (apiMode === "wrong-size") metadata.assets[0].size++;
  await writeFile(path.join(f.root, "github-release.json"), JSON.stringify(metadata));
  if (apiMode === "malformed") await writeFile(path.join(f.root, "github-release.json"), '{"tag_name":"v0.17.0",');
  if (apiMode === "duplicate-key") await writeFile(path.join(f.root, "github-release.json"), JSON.stringify(metadata).replace('"draft":false', '"draft":false,"draft":true'));
  const curl = path.join(tools, "curl");
  await writeFile(curl, `#!/bin/sh
printf '%s\\n' "$*" >> "$PT_FETCH_FIXTURE/download-options"
while [ "$#" -gt 0 ]; do
  case "$1" in --output) destination=$2; shift 2 ;; https:*) request_url=$1; shift ;; *) shift ;; esac
done
printf '%s\\n' "$request_url" >> "$PT_FETCH_FIXTURE/requests"
if [ -n "\${PT_FAIL_MATCH:-}" ]; then
  case "$request_url" in *"$PT_FAIL_MATCH"*)
    printf '%s' "$PT_FAIL_HTTP"
    printf '%s' 'private-exception-must-not-leak' >&2
    exit "$PT_FAIL_EXIT" ;;
  esac
fi
case "$request_url" in
  https://api.github.com/repos/puretokensx/puretokens-skill/releases/latest|https://api.github.com/repos/puretokensx/puretokens-skill/releases/tags/v${version}) file=github-release.json ;;
  https://api.github.com/repos/puretokensx/puretokens-skill/releases/assets/101) file=release.json ;;
  https://api.github.com/repos/puretokensx/puretokens-skill/releases/assets/102) file=puretokens-skill/runtime/puretokens-skill-install.sh ;;
  https://api.github.com/repos/puretokensx/puretokens-skill/releases/assets/103) file=platform.zip ;;
  https://github.com/puretokensx/puretokens-skill/releases/latest/download/release-manifest.json)
    if [ "$PT_FETCH_MODE" = missing ]; then printf 404; exit 0; fi
    file=release.json ;;
  https://console.puretokensx.com/releases/puretokens-skill/latest/release-manifest.json|https://console.puretokensx.com/releases/puretokens-skill/v${version}/release-manifest.json)
    file=release.json ;;
  https://github.com/puretokensx/puretokens-skill/releases/download/v${version}/puretokens-skill-install.sh|https://console.puretokensx.com/releases/puretokens-skill/v${version}/puretokens-skill-install.sh)
    file=puretokens-skill/runtime/puretokens-skill-install.sh ;;
  https://github.com/puretokensx/puretokens-skill/releases/download/v${version}/puretokens-skill-${version}-${f.platform}.zip|https://console.puretokensx.com/releases/puretokens-skill/v${version}/puretokens-skill-${version}-${f.platform}.zip)
    if [ -n "\${PT_INSTALL_DURING_DOWNLOAD:-}" ]; then
      sh "$PT_INSTALL_DURING_DOWNLOAD/runtime/puretokens-skill-install.sh" sync --target "$PT_FIXTURE_TARGET" --source "$PT_INSTALL_DURING_DOWNLOAD" > "$PT_FETCH_FIXTURE/concurrent-update"
    fi
    file=platform.zip ;;
  *) exit 99 ;;
esac
cp "$PT_FETCH_FIXTURE/$file" "$destination"
printf 200
`);
  await chmod(curl, 0o700);
  return { ...f.env, PATH: `${tools}${path.delimiter}${f.env.PATH}`, PT_FETCH_FIXTURE: f.root, PT_FETCH_MODE: mode };
}

test("bootstrap reuses its verified metadata and pins every download without extra lookups", async t => {
  const f = await fixture(t);
  const env = await mockDownloads(f);
  const metadata = path.join(f.root, "github-release.json");
  const before = await readFile(metadata);
  const {stdout} = await execFile("sh", [path.join(f.source, "runtime/puretokens-skill-fetch.sh"), "install", "--target", f.target, "--release-metadata", metadata], {env});
  assert.match(stdout, /synchronized with the native API executor/);
  assert.deepEqual((await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n"),
    [101, 102, 103].map(id => `https://api.github.com/repos/puretokensx/puretokens-skill/releases/assets/${id}`));
  assert.deepEqual(await readFile(metadata), before);
  assert.deepEqual(await readdir(path.join(f.root, "tmp")), []);
});

test("TLS handshake interrupted after GitHub bootstrap keeps the API tag and verifies Console bytes", async t => {
  const f = await fixture(t);
  const env = {...await mockDownloads(f), PT_FAIL_MATCH: "api.github.com/", PT_FAIL_EXIT: "35", PT_FAIL_HTTP: "302"};
  const args = [path.join(f.source, "runtime/puretokens-skill-fetch.sh"), "check-update", "--target", f.target,
    "--release-metadata", path.join(f.root, "github-release.json")];
  await execFile("sh", args, {env});
  const root = `https://console.puretokensx.com/releases/puretokens-skill/v${version}`;
  assert.deepEqual((await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n"), [
    "https://api.github.com/repos/puretokensx/puretokens-skill/releases/assets/101",
    `${root}/release-manifest.json`, `${root}/puretokens-skill-install.sh`
  ]);
  await writeFile(path.join(f.root, "release.json"), "{}");
  await assert.rejects(execFile("sh", args, {env}), /size or checksum mismatch/);
});

for (const mode of ["wrong-self-digest", "wrong-self-size", "duplicate-self", "draft", "symlink", "oversize"]) {
  test(`bootstrap rejects ${mode} metadata before network or installation writes`, async t => {
    const f = await fixture(t);
    const env = await mockDownloads(f);
    const metadata = path.join(f.root, "github-release.json");
    const release = JSON.parse(await readFile(metadata, "utf8"));
    const self = release.assets.find(a => a.name === "puretokens-skill-fetch.sh");
    if (mode === "wrong-self-digest") self.digest = "sha256:" + "0".repeat(64);
    if (mode === "wrong-self-size") self.size++;
    if (mode === "duplicate-self") release.assets.push(self);
    if (mode === "draft") release.draft = true;
    await writeFile(metadata, mode === "oversize" ? " ".repeat(2097153) : JSON.stringify(release));
    let input = metadata;
    if (mode === "symlink") { input = path.join(f.root, "linked-release.json"); await symlink(metadata, input); }
    await assert.rejects(execFile("sh", [path.join(f.source, "runtime/puretokens-skill-fetch.sh"), "install", "--target", f.target, "--release-metadata", input], {env}), error => {
      assert.match(error.stderr, /stage=verify_bootstrap_metadata error_code=validation_failed/);
      return true;
    });
    await assert.rejects(stat(path.join(f.root, "requests")), {code: "ENOENT"});
    await assert.rejects(stat(f.target), {code: "ENOENT"});
    assert.deepEqual(await readdir(path.join(f.root, "tmp")), []);
  });
}

for (const status of [502, 503, 504]) {
  test(`official asset API recovers HTTP ${status} without changing release or repeating installation`, async t => {
    const f = await fixture(t);
    const env = {...await mockDownloads(f), PT_FAIL_MATCH: "https://github.com/", PT_FAIL_HTTP: String(status), PT_FAIL_EXIT: "0"};
    const wrapper = path.join(f.source, "runtime/puretokens-skill-fetch.sh");
    const {stdout} = await execFile("sh", [wrapper, "install", "--target", f.target], {env});
    assert.match(stdout, /synchronized with the native API executor/);
    const requests = (await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n");
    assert.equal(requests.length, 5);
    assert.equal(requests.filter(x => x.startsWith("https://github.com/")).length, 1);
    assert.equal(requests.filter(x => x === "https://api.github.com/repos/puretokensx/puretokens-skill/releases/latest").length, 1);
    for (const id of [101, 102, 103]) assert.equal(requests.filter(x => x.endsWith(`/assets/${id}`)).length, 1);
    const options = await readFile(path.join(f.root, "download-options"), "utf8");
    assert.ok(options.includes("Accept: application/octet-stream"));
    assert.doesNotMatch(options, /Authorization|--retry|--insecure|codeload|raw\.githubusercontent/);
    const before = await stat(path.join(f.target, ".puretokens-executor/runtime.json"));
    await writeFile(path.join(f.root, "requests"), "");
    const again = await execFile("sh", [wrapper, "update", "--target", f.target], {env});
    assert.match(again.stdout, /already current and verified; no archive downloaded, no files changed, init not run/);
    assert.equal((await stat(path.join(f.target, ".puretokens-executor/runtime.json"))).mtimeMs, before.mtimeMs);
    assert.doesNotMatch(await readFile(path.join(f.root, "requests"), "utf8"), new RegExp("assets/103|[.]zip"));
    assert.equal((await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n").length, 4);
    assert.deepEqual(await readdir(path.join(f.root, "tmp")), []);
  });
}

for (const mode of ["wrong-tag", "draft", "prerelease", "missing", "duplicate", "wrong-origin", "wrong-browser-url", "bad-digest", "wrong-size", "malformed", "duplicate-key"]) {
  test(`official asset fallback rejects ${mode} before installation`, async t => {
    const f = await fixture(t);
    const env = {...await mockDownloads(f, "platform", mode), PT_FAIL_MATCH: "https://github.com/", PT_FAIL_HTTP: "504", PT_FAIL_EXIT: "0"};
    await assert.rejects(execFile("sh", [path.join(f.source, "runtime/puretokens-skill-fetch.sh"), "install", "--target", f.target], {env}), error => {
      assert.match(error.stderr, /error_code=validation_failed/);
      assert.doesNotMatch(error.stderr, /private-exception|example.invalid/);
      return true;
    });
    await assert.rejects(stat(f.target), {code: "ENOENT"});
    assert.ok((await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n").length <= 3);
    assert.deepEqual(await readdir(path.join(f.root, "tmp")), []);
  });
}

test("official asset fallback resolves a pinned tag when only the archive route fails", async t => {
  const f = await fixture(t);
  const env = {...await mockDownloads(f), PT_FAIL_MATCH: ".zip", PT_FAIL_HTTP: "504", PT_FAIL_EXIT: "0"};
  await execFile("sh", [path.join(f.source, "runtime/puretokens-skill-fetch.sh"), "install", "--target", f.target], {env});
  const requests = (await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n");
  assert.equal(requests.length, 5);
  assert.equal(requests[3], `https://api.github.com/repos/puretokensx/puretokens-skill/releases/tags/v${version}`);
  assert.ok(requests[4].endsWith("/assets/103"));
});

test("GitHub and Console outage stops without looping", async t => {
  const f = await fixture(t);
  const env = {...await mockDownloads(f), PT_FAIL_MATCH: "https://", PT_FAIL_HTTP: "504", PT_FAIL_EXIT: "0"};
  await assert.rejects(execFile("sh", [path.join(f.source, "runtime/puretokens-skill-fetch.sh"), "install", "--target", f.target], {env}), error => {
    assert.match(error.stderr, /error_code=http_error http_status=504/);
    return true;
  });
  assert.equal((await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n").length, 3);
  await assert.rejects(stat(f.target), {code: "ENOENT"});
  assert.deepEqual(await readdir(path.join(f.root, "tmp")), []);
});

test("check-update reads stable metadata and its verified selector only", async t => {
  const f = await fixture(t);
  const env = await mockDownloads(f);
  const wrapper = path.join(f.source, "runtime/puretokens-skill-fetch.sh");
  const { stdout } = await execFile("sh", [wrapper, "check-update", "--target", f.target], { env });
  assert.match(stdout, /installed=not_installed available=0.17.0/);
  await assert.rejects(readFile(path.join(f.target, ".puretokens-executor/runtime.json")));
  const requests = (await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n");
  assert.equal(requests.length, 2);
  assert.ok(requests[0].includes("/releases/latest/download/"));
  assert.ok(requests[1].includes(`/releases/download/v${version}/`));
  assert.deepEqual(await readdir(path.join(f.root, "tmp")), []);
});

test("downloads bound metadata separately and stop stalled archive reads without retry", async t => {
  const f = await fixture(t);
  const env = await mockDownloads(f);
  const { stderr } = await execFile("sh", [path.join(f.source, "runtime/puretokens-skill-fetch.sh"), "install", "--target", f.target], { env });
  const calls = (await readFile(path.join(f.root, "download-options"), "utf8")).trim().split("\n");
  assert.equal(calls.length, 3);
  for (const call of calls.slice(0, 2)) assert.match(call, /--max-time 45(?: |$)/);
  assert.match(calls[2], /--max-time 180(?: |$)/);
  assert.match(calls[2], /--speed-limit 1 --speed-time 30(?: |$)/);
  for (const call of calls) {
    assert.match(call, /--connect-timeout 15(?: |$)/);
    assert.doesNotMatch(call, /--retry/);
  }
  assert.equal((stderr.match(/stage=download_platform_archive status=started/g) ?? []).length, 1);
  assert.doesNotMatch(stderr, /https:|source\.zip|token=/);
});

for (const [options, detected, relativeTarget] of [
  [[], "codex", ".agents/skills"],
  [[], "opencode", ".config/opencode/skills"],
  [["--host", "opencode"], "node", ".config/opencode/skills"],
  [["--target"], "node", null]
]) {
  test(`fetch resolves the correct target through its verified selector (${options.join(" ") || detected})`, async t => {
    const f = await fixture(t);
    const env = await mockDownloads(f);
    const calls = path.join(f.root, "process-queries");
    env.PT_PROCESS_QUERIES = calls;
    const ps = path.join(f.root, "tools/ps");
    await writeFile(ps, `#!/bin/sh
printf '%s\\n' "$2" >> "$PT_PROCESS_QUERIES"
printf '1 /opt/${detected}\\n'
`);
    await chmod(ps, 0o700);
    const target = relativeTarget ? path.join(f.env.HOME, relativeTarget) : f.target;
    await mkdir(path.join(target, ".puretokens-executor"), { recursive: true });
    const runtime = path.join(target, ".puretokens-executor/runtime.json");
    const before = JSON.stringify({ name: "puretokens-api-executor", version: "0.16.0" });
    await writeFile(runtime, before);
    const args = options[0] === "--target" ? ["--target", target] : options;
    const { stdout } = await execFile("sh", [path.join(f.source, "runtime/puretokens-skill-fetch.sh"), "check-update", ...args], { env });
    assert.match(stdout, /installed=0.16.0 available=0.17.0/);
    assert.equal(await readFile(runtime, "utf8"), before);
    if (options.length) await assert.rejects(readFile(calls), { code: "ENOENT" });
    else assert.equal((await readFile(calls, "utf8")).trim().split("\n").length, 1);
    assert.equal((await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n").length, 2);
    assert.deepEqual(await readdir(path.join(f.root, "tmp")), []);
  });
}

test("download failures identify the stage and safe category without retries or target changes", async t => {
  const f = await fixture(t);
  const base = await mockDownloads(f);
  await mkdir(f.target);
  await writeFile(path.join(f.target, "sentinel"), "keep");
  const cases = [
    ["release-manifest.json", "read_release_manifest", "403", "0", "http_error", 1],
    ["install.sh", "download_selector", "429", "0", "http_error", 2],
    ["install.sh", "download_selector", "000", "28", "timeout", 3],
    ["release-manifest.json", "read_release_manifest", "000", "6", "dns_failure", 2],
    ["release-manifest.json", "read_release_manifest", "000", "60", "tls_failure", 1],
    [".zip", "download_platform_archive", "000", "35", "tls_failure", 4],
    ["release-manifest.json", "read_release_manifest", "000", "7", "connection_failure", 2],
    ["release-manifest.json", "read_release_manifest", "404", "0", "http_error", 1],
    ["release-manifest.json", "read_release_manifest", "200", "28", "timeout", 2],
    [".zip", "download_platform_archive", "404", "0", "http_error", 3],
  ];
  for (const [match, stage, http, exit, category, count] of cases) {
    await writeFile(path.join(f.root, "requests"), "");
    await assert.rejects(execFile("sh", [path.join(f.source, "runtime/puretokens-skill-fetch.sh"), "install", "--target", f.target], {
      env: { ...base, PT_FAIL_MATCH: match, PT_FAIL_HTTP: http, PT_FAIL_EXIT: exit }
    }), error => {
      assert.ok(error.stderr.includes(`stage=${stage} error_code=${category} http_status=${Number(http)}`));
      assert.match(error.stderr, /installation_status=not_completed installed_files_changed=false/);
      assert.doesNotMatch(error.stderr, /private-exception-must-not-leak/);
      return true;
    });
    assert.equal((await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n").length, count);
    assert.deepEqual(await readdir(f.target), ["sentinel"]);
    assert.equal(await readFile(path.join(f.target, "sentinel"), "utf8"), "keep");
  }
});

for (const [exitCode, category] of [["35", "TLS handshake failure"], ["28", "timeout"], ["6", "dns_failure"], ["7", "connection_failure"]]) {
  test(`release-manifest.json falls back once to official mirror on GitHub ${category} and keeps mirror route`, async t => {
    const f = await fixture(t);
    const base = await mockDownloads(f);
    const env = { ...base, PT_FAIL_MATCH: "https://github.com/", PT_FAIL_HTTP: "000", PT_FAIL_EXIT: exitCode };
    const { stdout, stderr } = await execFile("sh", [path.join(f.source, "runtime/puretokens-skill-fetch.sh"), "install", "--target", f.target], { env });
    assert.match(stdout, /synchronized with the native API executor/);
    assert.match(stderr, /status=official_mirror_fallback/);
    const requests = (await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n");
    assert.deepEqual(requests, [
      "https://github.com/puretokensx/puretokens-skill/releases/latest/download/release-manifest.json",
      "https://console.puretokensx.com/releases/puretokens-skill/latest/release-manifest.json",
      `https://console.puretokensx.com/releases/puretokens-skill/v${version}/puretokens-skill-install.sh`,
      `https://console.puretokensx.com/releases/puretokens-skill/v${version}/puretokens-skill-${version}-${f.platform}.zip`
    ]);
    assert.deepEqual(await readdir(path.join(f.root, "tmp")), []);
  });
}

test("download wrapper installs only the verified stable platform package", async t => {
  const f = await fixture(t);
  const env = await mockDownloads(f);
  const standalone = path.join(f.root, "puretokens-skill-fetch.sh");
  await cp(path.join(f.source, "runtime/puretokens-skill-fetch.sh"), standalone);
  const { stdout } = await execFile("sh", [standalone, "install", "--target", f.target], { env });
  assert.match(stdout, /synchronized with the native API executor/);
  const installed = JSON.parse(await readFile(path.join(f.target, ".puretokens-executor/runtime.json"), "utf8"));
  assert.equal(installed.version, version);
  const requests = await readFile(path.join(f.root, "requests"), "utf8");
  assert.doesNotMatch(requests, /codeload|commits\/main|raw\.githubusercontent/);
  assert.equal(requests.trim().split("\n").length, 3);
  assert.deepEqual(await readdir(path.join(f.root, "tmp")), []);
});

test("an unavailable child installer reports safe state without exposing shell errors or retrying", async t => {
  const f = await fixture(t);
  const env = await mockDownloads(f);
  await mkdir(f.target);
  await writeFile(path.join(f.target, "sentinel"), "keep");
  const launcher = path.join(f.root, "tools/sh");
  await writeFile(launcher, `#!/bin/sh
if [ "$2" = "$PT_REJECT_INSTALLER_COMMAND" ]; then
  printf 'private-execution-error %s\\n' "$1" >&2
  exit 126
fi
exec /bin/sh "$@"
`);
  await chmod(launcher, 0o700);
  for (const [command, phase, state, changed, count] of [
    ["locate", "select_target", "not_completed", "false", 2],
    ["sync", "sync", "unconfirmed", "unknown", 3]
  ]) {
    await writeFile(path.join(f.root, "requests"), "");
    await assert.rejects(execFile("/bin/sh", [path.join(f.source, "runtime/puretokens-skill-fetch.sh"), "install", "--target", f.target], {
      env: { ...env, PT_REJECT_INSTALLER_COMMAND: command }
    }), error => {
      assert.match(error.stderr, new RegExp(`stage=${phase} error_code=installer_unavailable installation_status=${state} installed_files_changed=${changed}`));
      assert.match(error.stderr, /next_step=review_host_execution_permissions/);
      assert.doesNotMatch(error.stderr, /private-execution-error|puretokens-download\./);
      return true;
    });
    assert.equal((await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n").length, count);
    assert.deepEqual(await readdir(f.target), ["sentinel"]);
  }
});

test("published checksum mismatch stops before target mutation", async t => {
  const f = await fixture(t);
  const env = await mockDownloads(f, "bad-checksum");
  await assert.rejects(execFile("sh", [path.join(f.source, "runtime/puretokens-skill-fetch.sh"), "update", "--target", f.target], { env }), /checksum mismatch/);
  await assert.rejects(readFile(path.join(f.target, ".puretokens-executor/runtime.json")));
  assert.deepEqual(await readdir(path.join(f.root, "tmp")), []);
});

for (const mode of ["platform", "bad-checksum"]) {
  test(`fresh official bootstrap upgrades an old-repository installation safely (${mode})`, async t => {
    const f = await fixture(t);
    const oldSource = path.join(f.root, "old-source");
    await cp(f.source, oldSource, { recursive: true });
    await writeFile(path.join(oldSource, "package.json"), JSON.stringify({ version: "0.16.0" }, null, 2));
    const oldFetch = path.join(oldSource, "runtime/puretokens-skill-fetch.sh");
    await writeFile(oldFetch, (await readFile(oldFetch, "utf8")).replaceAll(
      "github.com/puretokensx/puretokens-skill", "github.com/PureTokens/puretokens-skill"));
    await execFile("sh", [path.join(oldSource, "runtime/puretokens-skill-install.sh"), "sync",
      "--target", f.target, "--source", oldSource], { env: f.env });
    await writeFile(path.join(f.target, "unmanaged.txt"), "keep personal files");
    const snapshot = async () => {
      const result = {};
      const walk = async directory => {
        for (const entry of await readdir(directory, { withFileTypes: true })) {
          const full = path.join(directory, entry.name);
          if (entry.isDirectory()) await walk(full);
          else result[path.relative(f.target, full)] = {
            sha: createHash("sha256").update(await readFile(full)).digest("hex"),
            mtime: (await stat(full)).mtimeMs
          };
        }
      };
      await walk(f.target);
      return result;
    };
    const before = await snapshot();
    const env = await mockDownloads(f, mode);
    await assert.rejects(execFile("sh", [path.join(f.target, ".puretokens-executor/puretokens-skill-fetch.sh"),
      "check-update", "--target", f.target], { env }), /read_release_manifest/);
    assert.match(await readFile(path.join(f.root, "requests"), "utf8"), /github\.com\/PureTokens\//);
    assert.deepEqual(await snapshot(), before);
    await writeFile(path.join(f.root, "requests"), "");
    const bootstrap = path.join(f.root, "current-official-fetch.sh");
    await cp(path.join(f.source, "runtime/puretokens-skill-fetch.sh"), bootstrap);
    if (mode === "bad-checksum") {
      await assert.rejects(execFile("sh", [bootstrap, "update", "--target", f.target], { env }), /checksum mismatch/);
      assert.deepEqual(await snapshot(), before, "failed verification rewrote the old installation");
    } else {
      await execFile("sh", [bootstrap, "update", "--target", f.target], { env });
      assert.equal(JSON.parse(await readFile(path.join(f.target, ".puretokens-executor/runtime.json"), "utf8")).version, version);
      assert.doesNotMatch(await readFile(path.join(f.target, ".puretokens-executor/puretokens-skill-fetch.sh"), "utf8"), /github\.com\/PureTokens\//);
    }
    assert.equal(await readFile(path.join(f.target, "unmanaged.txt"), "utf8"), "keep personal files");
    const requests = (await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n");
    assert.equal(requests.length, 3);
    assert.ok(requests.every(url => url.startsWith("https://github.com/puretokensx/puretokens-skill/releases/")));
    assert.deepEqual(await readdir(path.join(f.root, "tmp")), []);
  });
}

test("unpublished or invalid stable metadata never falls back to main or source", async t => {
  const f = await fixture(t);
  const env = await mockDownloads(f, "platform");
  const releaseFile = path.join(f.root, "release.json");
  const release = JSON.parse(await readFile(releaseFile, "utf8"));
  for (const change of [{sourceCommit: null}, {schemaVersion: 1}, {version: "0.18.1-rc.1"}, {version: "../unsafe"}]) {
    await writeFile(releaseFile, JSON.stringify({...release, ...change}, null, 2));
    await writeFile(path.join(f.root, "requests"), "");
    await assert.rejects(execFile("sh", [path.join(f.source, "runtime/puretokens-skill-fetch.sh"), "install", "--target", f.target], { env }));
    assert.equal((await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n").length, 1);
    await assert.rejects(stat(f.target));
  }
  await writeFile(releaseFile, JSON.stringify(release, null, 2));
  await assert.rejects(execFile("sh", [path.join(f.source, "runtime/puretokens-skill-fetch.sh"), "install", "--target", f.target], {env:{...env, PT_FETCH_MODE:"missing"}}), /read_release_manifest/);
  assert.doesNotMatch(await readFile(path.join(f.root, "requests"), "utf8"), /codeload|commits\/main/);
});

test("legacy sibling installer is replaced by the pinned directory selector", async t => {
  const f = await fixture(t);
  const env = await mockDownloads(f);
  const bootstrap = path.join(f.root, "bootstrap");
  await mkdir(bootstrap);
  await cp(path.join(f.source, "runtime/puretokens-skill-fetch.sh"), path.join(bootstrap, "puretokens-skill-fetch.sh"));
  await writeFile(path.join(bootstrap, "puretokens-skill-install.sh"), "#!/bin/sh\nexit 79\n");
  const { stdout } = await execFile("sh", [path.join(bootstrap, "puretokens-skill-fetch.sh"), "check-update", "--target", f.target], { env });
  assert.match(stdout, /available=0.17.0/);
  assert.match(await readFile(path.join(f.root, "requests"), "utf8"), /releases\/download\/v0\.17\.0\/puretokens-skill-install\.sh/);
  assert.deepEqual(await readdir(path.join(f.root, "tmp")), []);
});

test("sync rejects an older download after a newer version wins the installation lock", async t => {
  const f = await fixture(t);
  const newer = path.join(f.root, "newer-source");
  await cp(f.source, newer, { recursive: true });
  await writeFile(path.join(newer, "package.json"), JSON.stringify({ version: "0.18.0" }, null, 2));
  await writeFile(path.join(newer, "skills/puretokens-image/newer-marker"), "preserve newer installation");
  const env = { ...await mockDownloads(f), PT_INSTALL_DURING_DOWNLOAD: newer, PT_FIXTURE_TARGET: f.target };
  await assert.rejects(execFile("sh", [path.join(f.source, "runtime/puretokens-skill-fetch.sh"), "update", "--target", f.target], { env }), /downgrade was stopped under the update lock/);
  assert.equal(JSON.parse(await readFile(path.join(f.target, ".puretokens-executor/runtime.json"), "utf8")).version, "0.18.0");
  assert.equal(await readFile(path.join(f.target, "puretokens-image/newer-marker"), "utf8"), "preserve newer installation");
  assert.equal((await readdir(f.target)).some(file => file.includes("stage") || file.includes("lock")), false);
});

test("release provenance rejects committed source without a matching executable build proof", async t => {
  const f = await fixture(t);
  const builder = path.join(f.source, "scripts/package-platform-releases.mjs");
  await cp(path.join(repositoryRoot, "scripts/package-platform-releases.mjs"), builder);
  await writeFile(path.join(f.source, "scripts/build-executor.mjs"), "// fixture build input\n");
  await writeFile(path.join(f.source, "runtime/executor/main.go"), "package main\n");
  const git = args => execFile("git", args, { cwd: f.source, env: f.env });
  await git(["init"]);
  await git(["add", "."]);
  await git(["-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-m", "fixture"]);
  const { stdout: committed } = await git(["rev-parse", "HEAD"]);
  const env = { ...f.env, GITHUB_SHA: committed.trim() };
  const manifestFile = path.join(f.source, "dist/releases/release-manifest.json");
  await execFile(process.execPath, [builder], { env });
  const draft = JSON.parse(await readFile(manifestFile, "utf8"));
  assert.equal(draft.sourceCommit, null);
  for (const extension of ["sh", "ps1"]) {
    const name = `puretokens-skill-fetch.${extension}`;
    const bytes = await readFile(path.join(f.source, "dist/releases", name));
    assert.deepEqual(draft.fetchers[name], {bytes: bytes.length, sha256: createHash("sha256").update(bytes).digest("hex")});
  }
  for (const file of ["runtime/executor/main.go", "scripts/build-executor.mjs", "skills/puretokens-image/SKILL.md"]) {
    const before = await readFile(path.join(f.source, file), "utf8");
    await writeFile(path.join(f.source, file), `${before}\nmodified fixture\n`);
    await execFile(process.execPath, [builder], { env });
    assert.equal(JSON.parse(await readFile(manifestFile, "utf8")).sourceCommit, null, file);
    await writeFile(path.join(f.source, file), before);
  }
  await writeFile(path.join(f.source, "runtime/executor/untracked.go"), "package main\n");
  await execFile(process.execPath, [builder], { env });
  assert.equal(JSON.parse(await readFile(manifestFile, "utf8")).sourceCommit, null);
});

test("pinned selector handles new hosts even beside a marked old installer", async t => {
 const f = await fixture(t);
 const env = { ...await mockDownloads(f), ZCODE_DATA_BASE_DIR: path.join(f.root, "ZCode base") };
 const entry = path.join(f.root,"old-entry"); await mkdir(entry);
 await cp(path.join(f.source,"runtime/puretokens-skill-fetch.sh"),path.join(entry,"puretokens-skill-fetch.sh"));
 await writeFile(path.join(entry,"puretokens-skill-install.sh"), '#!/bin/sh\n# puretokens-locate-v1\necho unsupported-host >&2\nexit 1\n');
 await execFile("sh",[path.join(entry,"puretokens-skill-fetch.sh"),"install","--host","zcode"],{env});
 assert.ok(await readFile(path.join(env.ZCODE_DATA_BASE_DIR,".zcode/skills/puretokens-image/SKILL.md")));
 const requests=await readFile(path.join(f.root,"requests"),"utf8");
 assert.ok(requests.includes(`/releases/download/v${version}/puretokens-skill-install.sh`));
});

test("same-version install and update verify inventories without archive, writes or init", async t => {
  const f = await fixture(t);
  const env = await mockDownloads(f);
  const wrapper = path.join(f.source, "runtime/puretokens-skill-fetch.sh");
  await execFile("sh", [wrapper, "install", "--target", f.target], {env});
  async function snapshot(directory) {
    const result = {};
    for (const entry of await readdir(directory, {withFileTypes:true})) {
      const full = path.join(directory, entry.name);
      if (entry.isDirectory()) result[entry.name] = await snapshot(full);
      else result[entry.name] = {sha: createHash("sha256").update(await readFile(full)).digest("hex"), mtime:(await stat(full)).mtimeMs};
    }
    return result;
  }
  const before = await snapshot(f.target);
  for (const command of ["install", "update"]) {
    await writeFile(path.join(f.root, "requests"), "");
    const {stdout} = await execFile("sh", [wrapper, command, "--target", f.target, "--host", "codex"], {env});
    assert.match(stdout, /already current and verified/);
    assert.doesNotMatch(stdout, /Pure Tokens Skill init:/);
    assert.match(stdout, /init_status=not_run/);
    assert.match(stdout, /Next:/);
    assert.equal((stdout.match(/Example \(not executed\):/g) ?? []).length, 1);
    assert.doesNotMatch(stdout, /then start a new conversation/);
    assert.deepEqual(await snapshot(f.target), before);
    const requests = (await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n");
    assert.equal(requests.length, 2);
    assert.ok(requests.every(url=>!url.endsWith(".zip")));
  }
});

test("clients sharing a root retain one host-neutral installation without archive downloads or rewrites", async t => {
  const f = await fixture(t);
  const env = { ...await mockDownloads(f), PASEO_HOME: "", COPILOT_HOME: "", CLAUDE_CONFIG_DIR: "", MINIMAX_DATA_DIR: "", MAVIS_DATA_DIR: "" };
  const wrapper = path.join(f.source, "runtime/puretokens-skill-fetch.sh");
  const registry = JSON.parse(await readFile(path.join(repositoryRoot, "references/host-support.json"), "utf8"));
  const groups = new Map();
  for (const host of registry.supported) {
    if (!host.globalSkillDirectory) continue;
    const list = groups.get(host.globalSkillDirectory) ?? [];
    list.push(host.id);
    groups.set(host.globalSkillDirectory, list);
  }
  async function snapshot(directory) {
    const result = {};
    for (const entry of await readdir(directory, { withFileTypes: true })) {
      const full = path.join(directory, entry.name);
      result[entry.name] = entry.isDirectory() ? await snapshot(full) : {
        sha: createHash("sha256").update(await readFile(full)).digest("hex"),
        mtime: (await stat(full)).mtimeMs
      };
    }
    return result;
  }
  for (const [directory, hosts] of groups) {
    if (hosts.length < 2) continue;
    const target = path.join(env.HOME, directory.slice(2));
    await execFile("sh", [wrapper, "install", "--target", target], { env });
    const before = await snapshot(target);
    for (const host of hosts) {
      await writeFile(path.join(f.root, "requests"), "");
      const update = () => execFile("sh", [wrapper, "update", "--host", host], { env });
      // Desktop and CLI share a root, but only the CLI supports Linux.
      if (host === "minimax-code" && process.platform !== "darwin") {
        await assert.rejects(update, error => {
          assert.match(error.stderr, /stage=select_target error_code=validation_failed/);
          assert.match(error.stderr, /MiniMax Code requires local macOS or Windows Desktop/);
          assert.match(error.stderr, /installed_files_changed=false/);
          assert.doesNotMatch(error.stdout, /already current and verified|Pure Tokens Skill init:/);
          return true;
        });
      } else {
        const { stdout } = await update();
        assert.match(stdout, /already current and verified/);
        assert.doesNotMatch(stdout, /Pure Tokens Skill init:/);
      }
      assert.deepEqual(await snapshot(target), before, `${host}: shared files were rewritten`);
      const requests = (await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n");
      assert.equal(requests.length, 2);
      assert.ok(requests.every(url => !url.endsWith(".zip")));
      await readFile(path.join(target, "puretokens-update/references/hosts", `${host}.md`));
    }
    assert.equal((await readdir(target)).filter(name => name.startsWith(".puretokens-executor")).length, 1);
    assert.ok(!(await readdir(target)).some(name => /stage|backup|lock/.test(name)));
  }
});

test("shared-root upgrades retain both host references and refuse local customizations", async t => {
  const f = await fixture(t);
  const env = { ...f.env, PASEO_HOME: "", PTP_OPERATIONS_RECEIPTS: "" };
  const installer = path.join(f.source, "runtime/puretokens-skill-install.sh");
  const target = path.join(env.HOME, ".agents/skills");
  const old = path.join(f.root, "old-source");
  await cp(f.source, old, { recursive: true });
  await writeFile(path.join(old, "package.json"), JSON.stringify({ version: "0.16.0" }, null, 2));
  const retired = "puretokens-update/references/hosts/retired-host.md";
  await writeFile(path.join(old, "skills", retired), "obsolete managed reference\n");
  const sync = source => execFile("sh", [installer, "sync", "--target", target, "--source", source], { env });
  await sync(old);
  await sync(f.source);
  assert.equal(JSON.parse(await readFile(path.join(target, ".puretokens-executor/runtime.json"), "utf8")).version, version);
  await assert.rejects(readFile(path.join(target, retired)), { code: "ENOENT" });
  for (const host of ["codex", "paseo"]) {
    await execFile("sh", [installer, "verify-installed", "--host", host], { env });
    const file = `puretokens-update/references/hosts/${host}.md`;
    assert.deepEqual(await readFile(path.join(target, file)), await readFile(path.join(f.source, "skills", file)));
  }
  const peer = path.join(target, "puretokens-update/references/hosts/paseo.md");
  const peerBytes = await readFile(peer);
  for (const filename of ["codex.md", "personal-notes.md"]) {
    const local = path.join(target, "puretokens-update/references/hosts", filename);
    const original = await readFile(local).catch(error => { if (error.code === "ENOENT") return null; throw error; });
    await writeFile(local, "preserve this local customization\n");
    await assert.rejects(sync(f.source), /ownership|file changes/);
    assert.equal(await readFile(local, "utf8"), "preserve this local customization\n");
    assert.deepEqual(await readFile(peer), peerBytes);
    if (original) await writeFile(local, original); else await rm(local);
  }
  assert.equal((await readdir(target)).filter(name => name.startsWith(".puretokens-executor")).length, 1);
  assert.ok(!(await readdir(target)).some(name => /stage|backup|lock/.test(name)));
});

test("Gemini same-version verification accepts shared roots, HOME aliases and trailing slashes", async t => {
  const f = await fixture(t);
  const env = await mockDownloads(f);
  const wrapper = path.join(f.source, "runtime/puretokens-skill-fetch.sh");
  const shared = path.join(f.env.HOME, ".agents/skills");
  await execFile("sh", [wrapper, "install", "--target", shared], {env});
  const alias = path.join(f.root, "home-alias");
  await symlink(f.env.HOME, alias, "dir");
  for (const [home, target] of [[f.env.HOME, null], [alias, null], [alias, `${shared}/`]]) {
    await writeFile(path.join(f.root, "requests"), "");
    const args = [wrapper, "update", "--host", "gemini-cli"];
    if (target) args.push("--target", target);
    const {stdout} = await execFile("sh", args, {env:{...env, HOME:home}});
    assert.match(stdout, /already current and verified/);
    assert.doesNotMatch(stdout, /Pure Tokens Skill init:/);
    assert.equal((await readFile(path.join(f.root,"requests"),"utf8")).trim().split("\n").length, 2);
  }
});

test("same-version shortcut rejects a newer sync between identity and inventory verification", async t => {
  const f = await fixture(t);
  const env = await mockDownloads(f);
  const wrapper = path.join(f.source, "runtime/puretokens-skill-fetch.sh");
  await execFile("sh", [wrapper, "install", "--target", f.target], {env});
  const newer = path.join(f.root, "newer-source");
  await cp(f.source, newer, {recursive:true});
  await writeFile(path.join(newer,"package.json"), JSON.stringify({version:"99.0.0"},null,2));
  await writeFile(path.join(newer,"skills/puretokens-image/newer-marker"),"preserve newer installation");
  const shim = path.join(f.root, "tools/sh");
  await writeFile(shim, `#!/bin/sh
if [ "\${2:-}" = verify-installed ]; then
  /bin/sh "$PT_NEWER_SOURCE/runtime/puretokens-skill-install.sh" sync --target "$PT_FIXTURE_TARGET" --source "$PT_NEWER_SOURCE" > "$PT_FETCH_FIXTURE/concurrent-update"
fi
exec /bin/sh "$@"
`, {mode:0o755});
  await writeFile(path.join(f.root,"requests"),"");
  await assert.rejects(execFile("sh", [wrapper,"update","--target",f.target], {
    env:{...env, PT_NEWER_SOURCE:newer, PT_FIXTURE_TARGET:f.target}
  }), error => {
    assert.match(error.stderr, /installed release changed during verification/);
    assert.doesNotMatch(error.stdout, /already current and verified/);
    return true;
  });
  assert.equal(JSON.parse(await readFile(path.join(f.target,".puretokens-executor/runtime.json"),"utf8")).version,"99.0.0");
  assert.equal(await readFile(path.join(f.target,"puretokens-image/newer-marker"),"utf8"),"preserve newer installation");
  assert.doesNotMatch(await readFile(path.join(f.root,"requests"),"utf8"),/\.zip/);
});

test("same-version changed or missing files and recovery stages stop without repair", async t => {
  const f = await fixture(t);
  const env = await mockDownloads(f);
  const wrapper = path.join(f.source, "runtime/puretokens-skill-fetch.sh");
  await execFile("sh", [wrapper, "install", "--target", f.target], {env});
  const file = path.join(f.target, "puretokens-image/SKILL.md");
  const original = await readFile(file);
  for (const change of ["modified", "missing", "stage", "executor"]) {
    if (change === "modified") await writeFile(file, "user changes");
    if (change === "missing") await rm(file);
    const stage = path.join(f.target, ".puretokens-skill-stage.unresolved");
    if (change === "stage") await mkdir(stage);
    const binary = path.join(f.target, ".puretokens-executor/puretokens-api");
    const originalBinary = change === "executor" ? await readFile(binary) : null;
    if (originalBinary) await writeFile(binary, "invalid executable");
    await writeFile(path.join(f.root, "requests"), "");
    await assert.rejects(execFile("sh", [wrapper, "update", "--target", f.target], {env}));
    assert.doesNotMatch(await readFile(path.join(f.root, "requests"), "utf8"), /\.zip/);
    if (change === "modified") assert.equal(await readFile(file,"utf8"), "user changes");
    if (change === "missing") await assert.rejects(stat(file));
    if (change === "stage") await rm(stage, {recursive:true});
    if (originalBinary) await writeFile(binary, originalBinary);
    await writeFile(file, original);
  }
});

test("stable selector checksum is verified before execution", async t => {
  const f = await fixture(t);
  const env = await mockDownloads(f);
  const release = JSON.parse(await readFile(path.join(f.root,"release.json"),"utf8"));
  release.installers.shell.sha256 = "0".repeat(64);
  await writeFile(path.join(f.root,"release.json"),JSON.stringify(release,null,2));
  await assert.rejects(execFile("sh",[path.join(f.source,"runtime/puretokens-skill-fetch.sh"),"install","--target",f.target],{env}),/selector checksum mismatch/);
  await assert.rejects(stat(f.target));
});

test("explicit stable repair recovers verified committed stages and missing managed files only", async t => {
  const f = await fixture(t);
  const env = await mockDownloads(f);
  const wrapper = path.join(f.source, "runtime/puretokens-skill-fetch.sh");
  await execFile("sh", [wrapper, "install", "--target", f.target], {env});
  const stage = path.join(f.target, ".puretokens-skill-stage.committed");
  await mkdir(path.join(stage, "backup"), {recursive:true});
  await cp(path.join(f.target,"puretokens-image"),path.join(stage,"backup/puretokens-image"),{recursive:true});
  await writeFile(path.join(stage,"transaction-v1"),"");
  await writeFile(path.join(stage,"committed"),"");
  await writeFile(path.join(stage,"plan"),"replace puretokens-image\n");
  await assert.rejects(execFile("sh",[wrapper,"update","--target",f.target],{env}), /transaction requires review/);
  await execFile("sh",[wrapper,"repair","--target",f.target],{env});
  await assert.rejects(stat(stage), {code:"ENOENT"});
  const file = path.join(f.target,"puretokens-image/SKILL.md");
  const original = await readFile(file,"utf8");
  await rm(file);
  await execFile("sh",[wrapper,"repair","--target",f.target],{env});
  assert.equal(await readFile(file,"utf8"),original);
  await writeFile(file,"preserve my edits");
  await assert.rejects(execFile("sh",[wrapper,"repair","--target",f.target],{env}), /local additions, changes or unknown ownership/);
  assert.equal(await readFile(file,"utf8"),"preserve my edits");
});

test("explicit repair preserves unknown or modified recovery stage data", async t => {
  const f = await fixture(t);
  const env = await mockDownloads(f);
  const wrapper = path.join(f.source,"runtime/puretokens-skill-fetch.sh");
  await execFile("sh",[wrapper,"install","--target",f.target],{env});
  const stage = path.join(f.target,".puretokens-skill-stage.personal");
  await mkdir(path.join(stage,"backup"),{recursive:true});
  await writeFile(path.join(stage,"transaction-v1"),"");
  await writeFile(path.join(stage,"committed"),"");
  await writeFile(path.join(stage,"plan"),"replace puretokens-image\n");
  const personal=path.join(stage,"personal.txt");
  await writeFile(personal,"keep transaction addition");
  const before=await readFile(path.join(f.target,"puretokens-image/SKILL.md"));
  await assert.rejects(execFile("sh",[wrapper,"repair","--target",f.target],{env}),/failed verification/);
  assert.equal(await readFile(personal,"utf8"),"keep transaction addition");
  assert.deepEqual(await readFile(path.join(f.target,"puretokens-image/SKILL.md")),before);
});
