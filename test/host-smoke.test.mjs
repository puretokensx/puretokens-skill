import assert from "node:assert/strict";
import { cp, mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { FLAGSHIP_HOSTS, HEADLESS_HOST_DRIVERS, buildSmokePlan, renderSanitizedEvidenceMarkdown, runHostSmoke, sanitizeObservedVersion } from "../scripts/run-host-smoke.mjs";
import { repositoryRoot } from "../scripts/skill-registry.mjs";
import { validateHostAcceptance } from "../scripts/validate-host-acceptance.mjs";

test("headless smoke drivers cover flagship CLI hosts and gate billable runs", () => {
  assert.deepEqual(FLAGSHIP_HOSTS, ["codex", "claude-desktop", "deepseek-harness", "zcode", "opencode"]);
  assert.deepEqual(Object.keys(HEADLESS_HOST_DRIVERS).sort(), ["claude-code", "codex", "gemini-cli", "opencode"]);
  assert.throws(() => buildSmokePlan({ host: "codex", allowPaidMedia: true, confirmBillable: false }), /confirm-billable/);
  const safePlan = buildSmokePlan({ host: "claude-code" });
  assert.deepEqual(safePlan.cases, ["installation", "help-no-api"]);
  const fullPlan = buildSmokePlan({ host: "codex", allowReadonlyAPI: true, allowPaidMedia: true, confirmBillable: true });
  assert.deepEqual(fullPlan.cases, ["installation", "help-no-api", "authenticatedAPI", "image-generation", "sameTaskResume"]);
});

test("smoke version sanitizer strips bearer tokens and sk- secrets", () => {
  const cleaned = sanitizeObservedVersion("codex-cli 0.42.0 Bearer secret.token.value sk-abcdefghijklmnop\nextra line");
  assert.doesNotMatch(cleaned, /secret\.token|sk-abcdef/);
  assert.match(cleaned, /\[REDACTED\]/);
});

test("smoke runner validates checksums, measurements and host-acceptance schema without touching live credentials", async t => {
  if (process.platform === "win32") {
    t.skip("POSIX installer smoke fixture runs on macOS/Linux");
    return;
  }
  const root = await mkdtemp(path.join(os.tmpdir(), "pt-smoke-repo-"));
  t.after(() => rm(root, { recursive: true, force: true }));
  await cp(path.join(repositoryRoot, "skills"), path.join(root, "skills"), { recursive: true });
  await cp(path.join(repositoryRoot, "runtime"), path.join(root, "runtime"), { recursive: true });
  await mkdir(path.join(root, "references/acceptance"), { recursive: true });
  for (const file of ["package.json", "LICENSE", "README.md", "references/host-acceptance.json", "references/host-support.json"]) {
    await cp(path.join(repositoryRoot, file), path.join(root, file));
  }

  const calls = [];
  const fakeRunner = async (cmd, args, opts) => {
    calls.push({ cmd, args });
    if (cmd === "sh" && args[0]?.endsWith("puretokens-skill-install.sh")) {
      const { execFile } = await import("node:child_process");
      const { promisify } = await import("node:util");
      return promisify(execFile)(cmd, args, opts);
    }
    if (cmd === "sh" && args[0] === "-c") return { stdout: "Darwin 25.0.0\n", stderr: "" };
    if (cmd === "codex" && args[0] === "--version") return { stdout: "codex 1.0.0\n", stderr: "" };
    if (cmd === "codex" && args[0] === "exec") return { stdout: '{"ok":true}\n', stderr: "" };
    throw new Error(`Unexpected command: ${cmd} ${args.join(" ")}`);
  };

  const arch = os.arch() === "arm64" ? "arm64" : "amd64";
  const osName = os.platform() === "darwin" ? "macOS" : "linux";
  const evidence = await runHostSmoke({
    host: "codex",
    root,
    platform: osName,
    architecture: arch,
    recordAcceptance: true,
    runner: fakeRunner,
    checkedAt: "2026-11-25"
  });

  assert.equal(evidence.cases.installation, "passed");
  assert.equal(evidence.cases["help-no-api"], "passed");
  assert.equal(evidence.cases.authenticatedAPI, "pending");
  const updated = JSON.parse(await readFile(path.join(root, "references/host-acceptance.json"), "utf8"));
  const manifest = JSON.parse(await readFile(path.join(root, "runtime/executor/manifest.json"), "utf8"));
  const support = JSON.parse(await readFile(path.join(root, "references/host-support.json"), "utf8"));
  assert.deepEqual(validateHostAcceptance(updated, updated.version, manifest, support.supported), []);
  const markdown = await readFile(path.join(root, evidence.artifact), "utf8");
  assert.equal(markdown, renderSanitizedEvidenceMarkdown(evidence));
  assert.ok(calls.some(row => row.cmd === "codex" && row.args[0] === "exec"));
});
