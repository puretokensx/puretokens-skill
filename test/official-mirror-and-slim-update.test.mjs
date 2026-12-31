import assert from "node:assert/strict";
import { execFile as execFileCallback } from "node:child_process";
import { createHash } from "node:crypto";
import { chmod, cp, mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { promisify } from "node:util";
import { repositoryRoot } from "../scripts/skill-registry.mjs";

const execFile = promisify(execFileCallback);
const sha256 = bytes => createHash("sha256").update(bytes).digest("hex");

async function prepareFixture(t) {
  const root = await mkdtemp(path.join(os.tmpdir(), "pt-mirror-slim-"));
  t.after(() => rm(root, { recursive: true, force: true }));
  const architecture = (await execFile("uname", ["-m"])).stdout.trim();
  const platform = `${process.platform === "darwin" ? "darwin" : "linux"}-${["arm64", "aarch64"].includes(architecture) ? "arm64" : "amd64"}`;
  const binary = await readFile(path.join(repositoryRoot, "runtime/executor/bin", `puretokens-api-${platform}`));
  const executorSha = sha256(binary);

  const buildVersionSource = async (ver, dirName) => {
    const src = path.join(root, dirName);
    await mkdir(path.join(src, "runtime/executor/bin"), { recursive: true });
    await cp(path.join(repositoryRoot, "skills"), path.join(src, "skills"), { recursive: true });
    for (const file of ["puretokens-skill-install.sh", "puretokens-skill-install.ps1", "puretokens-skill-fetch.sh", "puretokens-skill-fetch.ps1"]) {
      await cp(path.join(repositoryRoot, "runtime", file), path.join(src, "runtime", file));
    }
    await writeFile(path.join(src, "LICENSE"), "MIT\n");
    await writeFile(path.join(src, "README.md"), `# ${ver}\n`);
    await writeFile(path.join(src, "package.json"), JSON.stringify({ version: ver }, null, 2));
    await writeFile(path.join(src, "runtime/executor/bin", `puretokens-api-${platform}`), binary, { mode: 0o755 });
    await writeFile(path.join(src, "runtime/executor/manifest.json"), JSON.stringify({
      schemaVersion: 1, name: "puretokens-api-executor", version: ver,
      artifacts: { [platform]: { path: `bin/puretokens-api-${platform}`, sha256: executorSha } }
    }, null, 2));
    return src;
  };

  const v1Source = await buildVersionSource("1.0.5", "v1-source");
  const v2Stage = path.join(root, "v2-stage");
  await mkdir(v2Stage);
  const v2Source = await buildVersionSource("1.0.6", "v2-stage/puretokens-skill");
  await execFile("zip", ["-qr", path.join(root, "platform.zip"), "puretokens-skill"], { cwd: v2Stage });

  const skillsStage = path.join(root, "skills-stage/puretokens-skill");
  await mkdir(path.join(skillsStage, "runtime"), { recursive: true });
  await cp(path.join(v2Source, "skills"), path.join(skillsStage, "skills"), { recursive: true });
  for (const file of ["LICENSE", "README.md", "package.json", "runtime/puretokens-skill-install.sh", "runtime/puretokens-skill-install.ps1", "runtime/puretokens-skill-fetch.sh", "runtime/puretokens-skill-fetch.ps1"]) {
    await cp(path.join(v2Source, file), path.join(skillsStage, file));
  }
  await execFile("zip", ["-qr", path.join(root, "skills.zip"), "puretokens-skill"], { cwd: path.join(root, "skills-stage") });

  const selectorSha = sha256(await readFile(path.join(v2Source, "runtime/puretokens-skill-install.sh")));
  const platformZipSha = sha256(await readFile(path.join(root, "platform.zip")));
  const skillsZipSha = sha256(await readFile(path.join(root, "skills.zip")));

  const writeManifest = async (mirrorOrigin = "https://console.puretokensx.com/releases/puretokens-skill", overrideSkillsSha = skillsZipSha) => {
    const manifest = {
      schemaVersion: 2,
      version: "1.0.6",
      sourceCommit: "b".repeat(40),
      ...(mirrorOrigin ? { mirrorOrigin } : {}),
      installers: { shell: { filename: "puretokens-skill-install.sh", sha256: selectorSha } },
      skillsBundle: { filename: "puretokens-skill-1.0.6-skills.zip", sha256: overrideSkillsSha, bytes: (await readFile(path.join(root, "skills.zip"))).length },
      files: { [platform]: { filename: `puretokens-skill-1.0.6-${platform}.zip`, sha256: platformZipSha, executorSha256: executorSha } }
    };
    await writeFile(path.join(root, "release.json"), JSON.stringify(manifest, null, 2));
  };
  await writeManifest();

  const tools = path.join(root, "tools");
  const home = path.join(root, "home");
  const tmp = path.join(root, "tmp");
  await mkdir(tools);
  await mkdir(home);
  await mkdir(tmp);

  const curl = path.join(tools, "curl");
  await writeFile(curl, `#!/bin/sh
while [ "$#" -gt 0 ]; do
  case "$1" in --output) destination=$2; shift 2 ;; https:*) request_url=$1; shift ;; *) shift ;; esac
done
printf '%s\\n' "$request_url" >> "$PT_FIXTURE/requests"
if [ -n "\${PT_GITHUB_DOWNLOAD_EXIT:-}" ]; then
  case "$request_url" in
    https://github.com/puretokensx/puretokens-skill/releases/download/v1.0.6/*)
      printf '%s' "\${PT_GITHUB_DOWNLOAD_HTTP:-000}"
      exit "$PT_GITHUB_DOWNLOAD_EXIT" ;;
  esac
fi
case "$request_url" in
  https://github.com/puretokensx/puretokens-skill/releases/latest/download/release-manifest.json) file=release.json ;;
  https://github.com/puretokensx/puretokens-skill/releases/download/v1.0.6/puretokens-skill-install.sh|https://console.puretokensx.com/releases/puretokens-skill/v1.0.6/puretokens-skill-install.sh) file=v2-stage/puretokens-skill/runtime/puretokens-skill-install.sh ;;
  https://github.com/puretokensx/puretokens-skill/releases/download/v1.0.6/puretokens-skill-1.0.6-skills.zip|https://console.puretokensx.com/releases/puretokens-skill/v1.0.6/puretokens-skill-1.0.6-skills.zip) file=skills.zip ;;
  https://github.com/puretokensx/puretokens-skill/releases/download/v1.0.6/puretokens-skill-1.0.6-${platform}.zip|https://console.puretokensx.com/releases/puretokens-skill/v1.0.6/puretokens-skill-1.0.6-${platform}.zip) file=platform.zip ;;
  *) exit 99 ;;
esac
cp "$PT_FIXTURE/$file" "$destination"
printf 200
`);
  await chmod(curl, 0o700);
  const env = { ...process.env, HOME: home, TMPDIR: tmp, PATH: `${tools}${path.delimiter}${process.env.PATH}`, PT_FIXTURE: root };
  return { root, v1Source, v2Source, platform, target: path.join(root, "target"), env, writeManifest };
}

test("unchanged executor SHA-256 upgrades via compact skills.zip without downloading platform binary zip", async t => {
  const f = await prepareFixture(t);
  await execFile("sh", [path.join(f.v1Source, "runtime/puretokens-skill-install.sh"), "sync", "--source", f.v1Source, "--target", f.target], { env: f.env });
  const { stdout } = await execFile("sh", [path.join(f.v2Source, "runtime/puretokens-skill-fetch.sh"), "update", "--target", f.target], { env: f.env });
  assert.match(stdout, /Pure Tokens Skills 1\.0\.6 synchronized/);
  const requests = (await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n");
  assert.ok(requests.some(url => url.endsWith("/puretokens-skill-1.0.6-skills.zip")));
  assert.ok(!requests.some(url => url.endsWith(`-${f.platform}.zip`)), "must skip platform binary archive when executorSha256 matches");
});

test("official mirror recovers GitHub timeout on pinned assets using GitHub SHA-256 and rejects untrusted mirror or TLS errors", async t => {
  const f = await prepareFixture(t);
  const { stdout, stderr } = await execFile("sh", [path.join(f.v2Source, "runtime/puretokens-skill-fetch.sh"), "install", "--target", f.target], {
    env: { ...f.env, PT_GITHUB_DOWNLOAD_EXIT: "28", PT_GITHUB_DOWNLOAD_HTTP: "000" }
  });
  assert.match(stdout, /Pure Tokens Skills 1\.0\.6 synchronized/);
  assert.match(stderr, /status=official_mirror_fallback/);
  const requests = (await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n");
  assert.deepEqual(requests, [
    "https://github.com/puretokensx/puretokens-skill/releases/latest/download/release-manifest.json",
    "https://github.com/puretokensx/puretokens-skill/releases/download/v1.0.6/puretokens-skill-install.sh",
    "https://console.puretokensx.com/releases/puretokens-skill/v1.0.6/puretokens-skill-install.sh",
    `https://console.puretokensx.com/releases/puretokens-skill/v1.0.6/puretokens-skill-1.0.6-${f.platform}.zip`
  ]);

  // Certificate verification failure (exit 60) must NEVER fall back to mirror.
  await writeFile(path.join(f.root, "requests"), "");
  const tlsTarget = path.join(f.root, "tls-target");
  await assert.rejects(execFile("sh", [path.join(f.v2Source, "runtime/puretokens-skill-fetch.sh"), "install", "--target", tlsTarget], {
    env: { ...f.env, PT_GITHUB_DOWNLOAD_EXIT: "60", PT_GITHUB_DOWNLOAD_HTTP: "000" }
  }), /error_code=tls_failure/);
  const tlsRequests = (await readFile(path.join(f.root, "requests"), "utf8")).trim().split("\n");
  assert.ok(!tlsRequests.some(url => url.includes("console.puretokensx.com")));

  // Foreign mirrorOrigin in manifest must be rejected immediately.
  await f.writeManifest("https://untrusted.example.invalid/mirror");
  await assert.rejects(execFile("sh", [path.join(f.v2Source, "runtime/puretokens-skill-fetch.sh"), "install", "--target", tlsTarget], {
    env: f.env
  }), /mirror origin is unsupported/);
});
