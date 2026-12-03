import assert from "node:assert/strict";
import { execFile as execFileCallback } from "node:child_process";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { promisify } from "node:util";

import { repositoryRoot } from "../scripts/skill-registry.mjs";

const execFile = promisify(execFileCallback);
const installer = path.join(repositoryRoot, "runtime/puretokens-skill-install.sh");
const fetcher = path.join(repositoryRoot, "runtime/puretokens-skill-fetch.sh");

test("custom third-party host installs cleanly when paired with explicit absolute --target", async t => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), "pt-custom-host-"));
  t.after(() => rm(tmp, { recursive: true, force: true }));
  const target = path.join(tmp, "cursor-skills");

  const { stdout } = await execFile("sh", [installer, "sync", "--source", repositoryRoot, "--host", "cursor", "--target", target]);
  assert.match(stdout, /synchronized with the native API executor/);

  const verify = await execFile("sh", [installer, "verify-installed", "--host", "cursor", "--target", target]);
  assert.match(verify.stdout, /init_status=not_run/);

  const pkg = JSON.parse(await readFile(path.join(repositoryRoot, "package.json"), "utf8"));
  const installed = JSON.parse(await readFile(path.join(target, "puretokens-image/skill.json"), "utf8"));
  assert.equal(installed.version, pkg.version);
});

test("custom host without --target and invalid host IDs fail closed before any write or network call", async t => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), "pt-custom-host-neg-"));
  t.after(() => rm(tmp, { recursive: true, force: true }));
  const target = path.join(tmp, "skills");

  await assert.rejects(
    execFile("sh", [installer, "sync", "--source", repositoryRoot, "--host", "cursor"]),
    /unsupported host.*--target/
  );
  await assert.rejects(
    execFile("sh", [installer, "sync", "--source", repositoryRoot, "--host", "../evil", "--target", target]),
    /unsupported host/
  );
  await assert.rejects(
    execFile("sh", [installer, "sync", "--source", repositoryRoot, "--host", "BadHost", "--target", target]),
    /unsupported host/
  );
  await assert.rejects(
    execFile("sh", [fetcher, "install", "--host", "cursor"]),
    /custom_host_target_required/
  );
  await assert.rejects(
    execFile("sh", [fetcher, "install", "--host", "../evil", "--target", target]),
    /invalid_host_id/
  );
});
