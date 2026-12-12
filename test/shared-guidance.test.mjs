import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { cp, mkdir, mkdtemp, readFile, readdir, rm, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { syncSkillGuidance } from "../scripts/sync-skill-guidance.mjs";
import { repositoryRoot } from "../scripts/skill-registry.mjs";

test("shipped host guidance does not retain pre-release availability claims", async () => {
  const read = file => readFile(path.join(repositoryRoot, file), "utf8");
  const support = JSON.parse(await read("references/host-support.json"));
  const registry = JSON.parse(await read("skills/index.json"));
  const hosts = ["qwen-code", "codebuddy-code", "copilot-cli", "factory-droid", "mimo-coder", "paseo", "oh-my-pi", "minimax-code-cli", "claude-desktop"];
  const stale = /unreleased source|source-only|not yet stable release/i;
  for (const host of hosts) {
    const entry = support.supported.find(item => item.id === host);
    assert.ok(entry, host);
    assert.doesNotMatch(entry.guidance, stale, host);
    assert.equal(entry.credentialAdapter, "fixture-tested", host);
    assert.match(entry.guidance, /(?:pending|remain separate)/i, host);
  }
  const desktop = await read("references/desktop-hosts.md");
  assert.doesNotMatch(desktop, stale);
  const mapped = await read("references/claude-mapped-connection.md");
  // A new binding revision can be unreleased while the host adapter has shipped.
  assert.doesNotMatch(mapped, /(?:Claude Desktop support|Skills support|mapped Skills support)[^\n]*(?:unreleased source|source-only|not yet stable release)/i);
  assert.match(mapped, /Skills support shipped in 1\.0\.0/);
  assert.match(mapped, /compatible versions/);
  assert.match(mapped, /API\s+permission and real attachment delivery remain independent acceptance checks/);
  assert.match(mapped, /Missing legacy companion returns `active_connection_endpoint_unsupported`/);
  {
    const root = "skills/puretokens-update/references";
    assert.equal(await read(`${root}/claude-mapped-connection.md`), mapped);
    for (const host of hosts) {
      const text = await read(`${root}/hosts/${host}.md`);
      assert.doesNotMatch(text, stale, `puretokens-update/${host}`);
      assert.match(text, /shipped in (?:Skills )?1\.0\.0/i, `puretokens-update/${host}`);
    }
  }
});

test("shared guidance is generated, detects drift and synchronizes self-contained Skills", async t => {
  assert.deepEqual(await syncSkillGuidance(repositoryRoot), []);
  const root = await mkdtemp(path.join(os.tmpdir(), "pt-guidance-"));
  t.after(() => rm(root, { recursive: true, force: true }));
  await cp(path.join(repositoryRoot, "skills"), path.join(root, "skills"), { recursive: true });
  await mkdir(path.join(root, "runtime/executor"), { recursive: true });
  await cp(path.join(repositoryRoot, "runtime/executor/audio-profiles.json"), path.join(root, "runtime/executor/audio-profiles.json"));
  await mkdir(path.join(root, "references/skill-fragments"), { recursive: true });
  for (const file of ["host-delivery.json", "host-support.json", "desktop-hosts.md", "claude-mapped-connection.md", "direct-api-execution-contract.json", "operation-guidance.json", "skill-fragments/host-binding.md", "skill-fragments/receipt-guide.md", "skill-fragments/media-workflows.md", "skill-fragments/model-alternatives.md", "skill-fragments/model-groups.md"]) {
    await cp(path.join(repositoryRoot, "references", file), path.join(root, "references", file));
  }
  const fragment = path.join(root, "references/skill-fragments/host-binding.md");
  const next = (await readFile(fragment, "utf8")).replace("首次调用前", "开始调用前");
  await writeFile(fragment, next);
  const mappedContractPath = path.join(root, "references/claude-mapped-connection.md");
  const mappedContract = (await readFile(mappedContractPath, "utf8")) + "\nSynthetic contract-sync fixture.\n";
  await writeFile(mappedContractPath, mappedContract);
  const drift = await syncSkillGuidance(root);
  assert.equal(drift.filter(file => file.endsWith("/SKILL.md")).length, 9);
  assert.equal(drift.filter(file => file.endsWith("/desktop-hosts.md")).length, 1);
  assert.equal(drift.filter(file => file.endsWith("/claude-mapped-connection.md")).length, 1);
  assert.deepEqual(await syncSkillGuidance(root, { write: true }), drift);
  assert.deepEqual(await syncSkillGuidance(root), []);
  const registry = JSON.parse(await readFile(path.join(root, "skills/index.json"), "utf8"));
  for (const skill of registry.skills) {
    const text = await readFile(path.join(root, skill.entry), "utf8");
    if (skill.name !== "puretokens-switch-pack") {
      assert.ok(text.includes(next.trim()));
    }
    if (skill.name === "puretokens-update") {
      assert.equal(await readFile(path.join(root, path.dirname(skill.entry), "references/claude-mapped-connection.md"), "utf8"), mappedContract);
    }
    const manifest = JSON.parse(await readFile(path.join(root, skill.manifest), "utf8"));
    if (manifest.sourceSha256) assert.equal(manifest.sourceSha256, createHash("sha256").update(text).digest("hex"));
    assert.doesNotMatch(text, /\.\.\/\.\.\/references\/skill-fragments/);
  }
  const altered = [
    "skills/puretokens-update/references/hosts/codex.md",
    "skills/puretokens-update/references/delivery/vscode.md",
    "skills/puretokens-update/references/host-errors.md"
  ];
  for (const file of altered) await writeFile(path.join(root, file), "fixture drift\n");
  const missing = "skills/puretokens-update/references/hosts/opencode.md";
  await rm(path.join(root, missing));
  assert.deepEqual((await syncSkillGuidance(root)).sort(), [...altered, missing].sort());
  await syncSkillGuidance(root, { write: true });
  assert.deepEqual(await syncSkillGuidance(root), []);
  for (const directory of ["hosts", "delivery"]) {
    const stale = path.join(root, "skills/puretokens-update/references", directory, "retired-host.md");
    await writeFile(stale, "unreviewed stale guidance\n");
    await assert.rejects(syncSkillGuidance(root), /unreviewed host reference/);
    assert.equal(await readFile(stale, "utf8"), "unreviewed stale guidance\n");
    await rm(stale);
  }
});

test("installed host guides only link to packaged references", async () => {
  const registry = JSON.parse(await readFile(path.join(repositoryRoot, "skills/index.json"), "utf8"));
  for (const skill of registry.skills.filter(item => item.name === "puretokens-update")) {
    const root = path.join(repositoryRoot, path.dirname(skill.entry), "references");
    const guides = ["desktop-hosts.md", "host-errors.md", "unsupported-hosts.md"];
    for (const directory of ["hosts", "delivery"]) {
      const files = await readdir(path.join(root, directory)).catch(error => {
        if (error.code === "ENOENT" && directory === "delivery") return [];
        throw error;
      });
      guides.push(...files.map(file => `${directory}/${file}`));
    }
    if (guides.some(file => file.startsWith("delivery/"))) guides.push("host-delivery.md");
    for (const name of guides) {
      const guide = path.join(root, name);
      const text = await readFile(guide, "utf8");
      for (const [, target] of text.matchAll(/(?<!!)\[[^\]]+\]\(([^)]+)\)/g)) {
        if (/^(?:https?:|#)/.test(target)) continue;
        const file = path.resolve(path.dirname(guide), target.split("#")[0]);
        assert.ok(file.startsWith(root + path.sep), `${skill.name}: link escapes packaged references`);
        await assert.doesNotReject(readFile(file), `${skill.name}: missing ${target}`);
      }
    }
  }
});

test("connection and initialization have one consistent intent mapping", async () => {
  const contract = JSON.parse(await readFile(path.join(repositoryRoot, "skills/puretokens-update/references/execution-contract.json"), "utf8"));
  assert.equal(contract.result.requiresNewHostConversationAfterSuccess, false);
  assert.deepEqual(contract.operations.intentRouting, {
    publicServiceIdentity: "connection_public_identity_only",
    generalConnectionCheck: "init",
    explicitAuthenticationCheck: "init",
    installationDiagnostics: "doctor",
    usageQuestion: "local_guide_only",
    productIntroduction: "local_guide_only",
    gettingStarted: "local_guide_only",
    doNotChainChecksForOneIntent: true
  });
  const update = await readFile(path.join(repositoryRoot, "skills/puretokens-update/SKILL.md"), "utf8");
  assert.doesNotMatch(update, /同步后执行同宿主 init/);
  assert.match(update, /不另跑一次 init/);
});
