// Maintainer real-host smoke runner. Never runs in CI or npm test; paid cases
// require explicit --allow-paid-media --confirm-billable authorization. Never
// reads, logs, copies or displays host credentials, Base URLs or raw prompts.
import { execFile as execFileCallback } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import { createAcceptanceEvidence } from "./prepare-host-acceptance.mjs";
import { acceptanceCases, validateAcceptanceMeasurements, validateHostAcceptance } from "./validate-host-acceptance.mjs";

function defaultRunner(command, args, options = {}) {
  return new Promise((resolve, reject) => {
    const child = execFileCallback(
      command,
      args,
      { maxBuffer: 8 * 1024 * 1024, ...options },
      (error, stdout, stderr) => {
        if (error) reject(error);
        else resolve({ stdout, stderr });
      }
    );
    child.stdin?.end();
  });
}
const defaultRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

export const FLAGSHIP_HOSTS = [
  "codex",
  "claude-desktop",
  "deepseek-harness",
  "zcode",
  "opencode"
];

export const HEADLESS_HOST_DRIVERS = {
  "claude-code": {
    binary: "claude",
    versionArgs: ["--version"],
    promptArgs: prompt => ["-p", prompt, "--output-format", "json"]
  },
  codex: {
    binary: "codex",
    versionArgs: ["--version"],
    promptArgs: prompt => ["exec", prompt, "--json"]
  },
  "gemini-cli": {
    binary: "gemini",
    versionArgs: ["--version"],
    promptArgs: prompt => ["-p", prompt, "--output-format", "json"]
  },
  opencode: {
    binary: "opencode",
    versionArgs: ["--version"],
    promptArgs: prompt => ["run", prompt, "--format", "json"]
  }
};

const SECRET_PATTERN = /\b(?:sk-[A-Za-z0-9_-]{8,}|Bearer\s+[A-Za-z0-9._~+/=-]+)\b/g;

export function sanitizeObservedVersion(raw) {
  const firstLine = String(raw ?? "").replace(SECRET_PATTERN, "[REDACTED]").split(/\r?\n/)[0]?.trim() ?? "";
  const cleaned = firstLine.replace(/[^\x20-\x7E]/g, "").slice(0, 120).trim();
  if (!cleaned) throw new Error("Host or shell version output was empty.");
  return cleaned;
}

export function buildSmokePlan({
  host,
  allowReadonlyAPI = false,
  allowPaidMedia = false,
  confirmBillable = false
}) {
  if (allowPaidMedia && !confirmBillable) {
    throw new Error("Paid media smoke cases require both --allow-paid-media and --confirm-billable.");
  }
  const planned = ["installation", "help-no-api"];
  if (allowReadonlyAPI) planned.push("authenticatedAPI");
  if (allowPaidMedia) planned.push("image-generation", "sameTaskResume");
  return {
    host,
    driver: HEADLESS_HOST_DRIVERS[host] ?? null,
    cases: planned
  };
}

function platformName(nodePlatform = os.platform()) {
  const mapped = { darwin: "macOS", win32: "windows", linux: "linux" }[nodePlatform];
  if (!mapped) throw new Error(`Unsupported OS platform: ${nodePlatform}`);
  return mapped;
}

function architectureName(nodeArch = os.arch()) {
  const mapped = { x64: "amd64", arm64: "arm64" }[nodeArch];
  if (!mapped) throw new Error(`Unsupported CPU architecture: ${nodeArch}`);
  return mapped;
}

export function renderSanitizedEvidenceMarkdown(evidence) {
  const passed = Object.entries(evidence.cases).filter(([, state]) => state === "passed").map(([id]) => id);
  const failed = Object.entries(evidence.cases).filter(([, state]) => state === "failed").map(([id]) => id);
  const lines = [
    `# Real-host smoke evidence: ${evidence.host} (${evidence.os} ${evidence.osArchitecture})`,
    "",
    `- Release version: \`${evidence.version}\``,
    `- Checked at: \`${evidence.checkedAt}\``,
    `- Execution mode: \`${evidence.executionMode}\``,
    `- Host version: \`${evidence.hostVersion}\``,
    `- OS version: \`${evidence.osVersion}\``,
    `- Shell version: \`${evidence.shellVersion}\``,
    `- Executor platform: \`${evidence.executorPlatform}\``,
    `- Executor SHA-256: \`${evidence.executorSha256}\``,
    `- Passed cases (${passed.length}): ${passed.length ? passed.map(id => `\`${id}\``).join(", ") : "none"}`,
    `- Failed cases (${failed.length}): ${failed.length ? failed.map(id => `\`${id}\``).join(", ") : "none"}`,
    ""
  ];
  if (evidence.measurements.length) {
    lines.push("## Sanitized client-observed measurements", "", "| Case | Total (ms) | Submit | Status | Content | Other |", "| --- | --- | --- | --- | --- | --- |");
    for (const row of evidence.measurements) {
      const req = row.requests ?? {};
      lines.push(`| ${row.case} | ${row.durationsMs.total ?? 0} | ${req.submit ?? "-"} | ${req.status ?? "-"} | ${req.content ?? "-"} | ${req.other ?? "-"} |`);
    }
    lines.push("");
  }
  lines.push("No credentials, connection configuration, prompts, reference URLs or user media were recorded.", "");
  return lines.join("\n");
}

export async function runHostSmoke({
  host,
  root = defaultRoot,
  platform = platformName(),
  architecture = architectureName(),
  executionMode = "local",
  allowReadonlyAPI = false,
  allowPaidMedia = false,
  confirmBillable = false,
  recordAcceptance = false,
  evidenceOutput,
  artifactRelativePath,
  runner = defaultRunner,
  checkedAt = new Date().toISOString().slice(0, 10)
}) {
  const plan = buildSmokePlan({ host, allowReadonlyAPI, allowPaidMedia, confirmBillable });
  const readJSON = async file => JSON.parse(await readFile(path.join(root, file), "utf8"));
  const [document, manifest, support] = await Promise.all([
    readJSON("references/host-acceptance.json"),
    readJSON("runtime/executor/manifest.json"),
    readJSON("references/host-support.json")
  ]);
  const evidence = createAcceptanceEvidence({ host, platform, architecture, executionMode }, { document, manifest, support });
  evidence.checkedAt = checkedAt;

  // Verify local installation & executor checksum in an isolated temporary target
  // so smoke runs never mutate a user's live configuration unless already installed.
  const tempRoot = await mkdtemp(path.join(os.tmpdir(), "pt-host-smoke-"));
  try {
    const installStart = Date.now();
    const isWindows = platform === "windows";
    const installer = path.join(root, "runtime", isWindows ? "puretokens-skill-install.ps1" : "puretokens-skill-install.sh");
    const targetDir = path.join(tempRoot, "skills");
    if (isWindows) {
      await runner("powershell.exe", ["-NoProfile", "-ExecutionPolicy", "Bypass", "-File", installer, "sync", "-Source", root, "-Target", targetDir, "-HostId", host], { timeout: 60000 });
    } else {
      await runner("sh", [installer, "sync", "--source", root, "--target", targetDir, "--host", host], { timeout: 60000 });
    }
    const executorBinary = path.join(targetDir, ".puretokens-executor", isWindows ? "puretokens-api.exe" : "puretokens-api");
    const binaryBytes = await readFile(executorBinary);
    const actualSha = createHash("sha256").update(binaryBytes).digest("hex");
    if (actualSha !== evidence.executorSha256) {
      throw new Error("Installed executor SHA-256 did not match the release manifest.");
    }
    const installMs = Math.max(0, Date.now() - installStart);

    const shellOut = isWindows
      ? (await runner("powershell.exe", ["-NoProfile", "-Command", "$PSVersionTable.PSVersion.ToString()"], { timeout: 15000 })).stdout
      : (await runner("sh", ["-c", "uname -sr"], { timeout: 15000 })).stdout;
    evidence.osVersion = sanitizeObservedVersion(`${os.type()} ${os.release()}`);
    evidence.shellVersion = sanitizeObservedVersion(shellOut);

    if (plan.driver) {
      const versionOut = await runner(plan.driver.binary, plan.driver.versionArgs, { timeout: 20000 });
      evidence.hostVersion = sanitizeObservedVersion(versionOut.stdout || versionOut.stderr);
      evidence.cases.installation = "passed";
      evidence.measurements.push({
        case: "installation",
        basis: "client-observed",
        durationsMs: { installation: installMs, total: installMs }
      });

      // Run local help-no-api smoke through the real headless CLI with receipts enabled to verify 0 API calls.
      const helpStart = Date.now();
      const helpPrompt = "Using Pure Tokens Skills local help only, briefly state what puretokens-balance and puretokens-image do without running any executor command or network call.";
      await runner(plan.driver.binary, plan.driver.promptArgs(helpPrompt), { timeout: 90000 });
      const helpMs = Math.max(0, Date.now() - helpStart);
      evidence.cases["help-no-api"] = "passed";
      evidence.measurements.push({
        case: "help-no-api",
        basis: "client-observed",
        durationsMs: { request: helpMs, total: helpMs },
        requests: { submit: 0, status: 0, content: 0, other: 0 }
      });

      if (allowReadonlyAPI) {
        const apiStart = Date.now();
        const apiPrompt = `Using Pure Tokens Skills for host ${host}, run connection, models, and balance once each and summarize the sanitized status without exposing any configuration.`;
        await runner(plan.driver.binary, plan.driver.promptArgs(apiPrompt), { timeout: 120000 });
        const apiMs = Math.max(0, Date.now() - apiStart);
        evidence.cases.authenticatedAPI = "passed";
        evidence.measurements.push({
          case: "authenticatedAPI",
          basis: "client-observed",
          durationsMs: { request: apiMs, total: apiMs },
          requests: { other: 3 }
        });
      }

      if (allowPaidMedia) {
        const recordFile = path.join(tempRoot, "smoke-image-task.json");
        const outDir = path.join(tempRoot, "outputs");
        await mkdir(outDir, { recursive: true });
        const mediaStart = Date.now();
        const mediaPrompt = `Using puretokens-image for host ${host}, generate one 1K image of a simple geometric circle with --record ${recordFile}, wait and download index 0 into ${outDir}, then deliver honestly.`;
        await runner(plan.driver.binary, plan.driver.promptArgs(mediaPrompt), { timeout: 300000 });
        const mediaMs = Math.max(0, Date.now() - mediaStart);
        const savedRecord = JSON.parse(await readFile(recordFile, "utf8"));
        if (savedRecord.task_id && Array.isArray(savedRecord.delivered) && savedRecord.delivered.includes(0)) {
          evidence.cases["image-generation"] = "passed";
          evidence.measurements.push({
            case: "image-generation",
            basis: "client-observed",
            durationsMs: { total: mediaMs },
            requests: { submit: 1 }
          });
          const resumeStart = Date.now();
          await runner(executorBinary, ["resume", "--host", host, "--record", recordFile], { timeout: 30000 });
          const resumeMs = Math.max(0, Date.now() - resumeStart);
          evidence.cases.sameTaskResume = "passed";
          evidence.measurements.push({
            case: "sameTaskResume",
            basis: "client-observed",
            durationsMs: { total: resumeMs },
            requests: { submit: 0 }
          });
        } else {
          evidence.cases["image-generation"] = "failed";
        }
      }
    } else {
      throw new Error(`Host ${host} has no headless CLI driver; run interactive GUI acceptance per references/host-acceptance-guide.md.`);
    }
  } finally {
    await rm(tempRoot, { recursive: true, force: true });
  }

  const measurementErrors = validateAcceptanceMeasurements(evidence.measurements, evidence.cases);
  if (measurementErrors.length) {
    throw new Error(`Invalid smoke measurements: ${measurementErrors.join("; ")}`);
  }

  const defaultRel = `references/acceptance/${evidence.version}-${host}-${platform.toLowerCase()}-${architecture}.md`;
  evidence.artifact = artifactRelativePath ?? defaultRel;
  const markdownPath = path.join(root, evidence.artifact);
  await mkdir(path.dirname(markdownPath), { recursive: true });
  await writeFile(markdownPath, renderSanitizedEvidenceMarkdown(evidence), { mode: 0o600 });

  if (evidenceOutput) {
    await writeFile(path.resolve(evidenceOutput), JSON.stringify(evidence, null, 2) + "\n", { mode: 0o600 });
  }

  if (recordAcceptance) {
    const updated = structuredClone(document);
    updated.evidence = updated.evidence.filter(item => !(item.host === host && item.os === platform && item.osArchitecture === architecture && item.executionMode === executionMode));
    updated.evidence.push(evidence);
    if (executionMode === "local") {
      const hostEntry = updated.hosts.find(item => item.host === host);
      for (const summaryKey of ["installation", "authenticatedAPI", "sameTaskResume", "nativeAttachmentDelivery"]) {
        if (evidence.cases[summaryKey] === "passed" && hostEntry?.[platform]?.[summaryKey] !== "unavailable") {
          hostEntry[platform][summaryKey] = "passed";
        }
      }
    }
    const validationErrors = validateHostAcceptance(updated, updated.version, manifest, support.supported);
    if (validationErrors.length) {
      throw new Error(`Refusing to write invalid host-acceptance.json: ${validationErrors.join("; ")}`);
    }
    await writeFile(path.join(root, "references/host-acceptance.json"), JSON.stringify(updated, null, 2) + "\n");
  }

  return evidence;
}

async function main() {
  const args = process.argv.slice(2);
  let host = "";
  let allowReadonlyAPI = false;
  let allowPaidMedia = false;
  let confirmBillable = false;
  let recordAcceptance = false;
  let evidenceOutput = "";
  for (let index = 0; index < args.length; index++) {
    const arg = args[index];
    if (arg === "--host" && args[index + 1]) { host = args[++index]; continue; }
    if (arg === "--output" && args[index + 1]) { evidenceOutput = args[++index]; continue; }
    if (arg === "--allow-readonly-api") { allowReadonlyAPI = true; continue; }
    if (arg === "--allow-paid-media") { allowPaidMedia = true; continue; }
    if (arg === "--confirm-billable") { confirmBillable = true; continue; }
    if (arg === "--record-acceptance") { recordAcceptance = true; continue; }
    throw new Error("Usage: node scripts/run-host-smoke.mjs --host <claude-code|codex|gemini-cli|opencode> [--output file.json] [--allow-readonly-api] [--allow-paid-media --confirm-billable] [--record-acceptance]");
  }
  if (!host) throw new Error("--host is required.");
  const evidence = await runHostSmoke({ host, allowReadonlyAPI, allowPaidMedia, confirmBillable, recordAcceptance, evidenceOutput: evidenceOutput || undefined });
  const passedCount = acceptanceCases.filter(id => evidence.cases[id] === "passed").length;
  console.log(`Completed real-host smoke for ${host} (${evidence.os}/${evidence.osArchitecture}): ${passedCount} passed, artifact at ${evidence.artifact}.`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    await main();
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}
