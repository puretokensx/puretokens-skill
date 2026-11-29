// Pure Node.js (zero external dependencies, zero Python) validator for
// Pure Tokens Switch v2.0 / v1.0 open project packages (`switch.manifest.json`).
// Mirrors the Rust preflight rules in `standard_manifest.rs` and `drama_mv_ass.rs`.
import { readFile, stat } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

export const MAX_MANIFEST_BYTES = 8 * 1024 * 1024;
export const MAX_CANVAS_NODES = 300;
export const MAX_CANVAS_EDGES = 600;

const SCHEMA_VERSIONS = new Set(["2.0", "1.0"]);
const PROJECT_TYPES = new Set(["mv", "music_video", "comic_drama", "drama", "short_film", "canvas", "freeform", "commercial", "ad", "explainer"]);
const CREATION_MODES = new Set(["drama", "mv", "canvas", "commercial", "explainer"]);
const IMPORT_MODES = new Set(["create", "merge"]);
const ASPECT_RATIOS = new Set(["16:9", "9:16", "3:4", "4:3", "1:1", "2.35:1"]);
const RESOLUTIONS = new Set(["720p", "1080p", "2K", "4K"]);
const STYLE_MODES = new Set(["preset", "custom"]);
const ASSET_STATUSES = new Set(["ready", "to_generate"]);
const AUDIO_ROLES = new Set(["main_music", "bgm", "sfx", "voiceover"]);
const SHORT_CLIP_STRATEGIES = new Set(["freeze_tail", "speed_fit", "slow_fit"]);
const SUBTITLE_PRESETS = new Set(["drama", "mv_lyrics"]);
const VIDEO_MODES = new Set(["firstFrame", "allReference", "all_reference"]);
const TRANSITIONS = new Set(["cut", "crossfade", "fade_black", "flash_white"]);
const DIALOGUE_TYPES = new Set(["lyric", "dialogue", "narration"]);
const IMPACT_STYLES = new Set(["command", "echo_left", "echo_right", "slam_red", "gold_her", "quiet_outro"]);
const IMPACT_POSITIONS = new Set(["center", "left", "right", "top", "bottom"]);

export function validateRelativeAssetPath(raw) {
  if (typeof raw !== "string") return "素材路径必须为字符串";
  const trimmed = raw.trim().replaceAll("\\", "/");
  if (!trimmed || trimmed.includes("\0")) return "素材路径为空或包含非法字符";
  if (path.isAbsolute(trimmed) || /^[A-Za-z]:/.test(trimmed) || trimmed.startsWith("/")) {
    return `素材路径必须为相对路径：${raw}`;
  }
  const segments = trimmed.split("/").filter(Boolean);
  if (segments.length === 0) return `素材路径无效：${raw}`;
  for (const part of segments) {
    if (part === "..") return `素材路径不允许越界访问：${raw}`;
  }
  return null;
}

export function validateSwitchManifest(manifest, { checkFilesRoot = null } = {}) {
  const errors = [];
  const warnings = [];
  const counts = {
    readyCharacters: 0,
    readyIdentities: 0,
    readyScenes: 0,
    readyProps: 0,
    readyKeyframes: 0,
    readyAudio: 0,
    toGenerateCharacters: 0,
    toGenerateIdentities: 0,
    toGenerateScenes: 0,
    toGenerateProps: 0,
    toGenerateKeyframes: 0,
    episodes: 0,
    shots: 0,
    canvasNodes: 0,
    canvasEdges: 0
  };

  if (!manifest || typeof manifest !== "object" || Array.isArray(manifest)) {
    return { valid: false, errors: ["清单根节点必须是 JSON 对象"], warnings, counts };
  }

  if (!SCHEMA_VERSIONS.has(manifest.schema_version)) {
    errors.push(`不支持的清单版本：${manifest.schema_version}（当前支持 2.0 / 1.0）`);
  }
  if (!IMPORT_MODES.has(manifest.import_mode)) {
    errors.push(`无效的 import_mode：${manifest.import_mode}`);
  } else if (manifest.import_mode === "merge") {
    warnings.push("当前版本桌面端预检可能提示 merge 暂按新建导入；请留意 Switch 预检提示。");
  }

  const project = manifest.project;
  if (!project || typeof project !== "object") {
    errors.push("缺少 project 字段");
  } else {
    if (typeof project.name !== "string" || !project.name.trim()) {
      errors.push("项目名称 project.name 不能为空");
    }
    if (!PROJECT_TYPES.has(project.type)) {
      errors.push(`不支持的 project.type：${project.type}`);
    }
    if (project.creation_mode != null && project.creation_mode !== "" && !CREATION_MODES.has(String(project.creation_mode).trim().toLowerCase())) {
      errors.push(`不支持的 project.creation_mode：${project.creation_mode}`);
    }
    if (!ASPECT_RATIOS.has(project.aspect_ratio)) {
      errors.push(`不支持的 project.aspect_ratio：${project.aspect_ratio}`);
    }
    if (project.resolution != null && !RESOLUTIONS.has(project.resolution)) {
      errors.push(`不支持的 project.resolution：${project.resolution}`);
    }
    const style = project.style;
    if (!style || typeof style !== "object") {
      errors.push("缺少 project.style");
    } else {
      if (!STYLE_MODES.has(style.mode)) errors.push(`无效的 project.style.mode：${style.mode}`);
      if (typeof style.name !== "string" || !style.name.trim()) errors.push("project.style.name 不能为空");
      if (typeof style.prompt !== "string" || !style.prompt.trim()) errors.push("project.style.prompt 不能为空");
      if (style.ref_image != null && String(style.ref_image).trim() !== "") {
        const pathErr = validateRelativeAssetPath(style.ref_image);
        if (pathErr) errors.push(pathErr);
      }
    }
  }

  const assets = manifest.assets ?? {};
  const knownKeys = new Set();
  const readyKeys = new Set();
  const toGenerateNodes = []; // { key, refs }

  const characters = Array.isArray(assets.characters) ? assets.characters : [];
  for (const ch of characters) {
    if (!ch || typeof ch.id !== "string" || !ch.id.trim()) {
      errors.push("characters 中存在缺少 id 的条目");
      continue;
    }
    if (knownKeys.has(ch.id)) errors.push(`重复的角色 ID：${ch.id}`);
    knownKeys.add(ch.id);
    if (!ASSET_STATUSES.has(ch.status)) errors.push(`角色 ${ch.id} 状态无效：${ch.status}`);
    const variants = Array.isArray(ch.variants) ? ch.variants : [];
    if (variants.length === 0) {
      warnings.push(`角色 ${ch.id} 未声明 variants`);
      counts.toGenerateCharacters++;
      continue;
    }
    let primaryIdx = variants.findIndex((v) => v?.variant_id === "default");
    if (primaryIdx < 0) primaryIdx = variants.findIndex((v) => v?.status === "ready");
    if (primaryIdx < 0) primaryIdx = 0;

    variants.forEach((variant, idx) => {
      if (!variant || typeof variant.variant_id !== "string" || !variant.variant_id.trim()) {
        errors.push(`角色 ${ch.id} 存在缺少 variant_id 的造型`);
        return;
      }
      const key = `${ch.id}:${variant.variant_id}`;
      if (knownKeys.has(key)) errors.push(`重复的角色造型 ID：${key}`);
      knownKeys.add(key);
      if (!ASSET_STATUSES.has(variant.status)) errors.push(`角色造型 ${key} 状态无效：${variant.status}`);
      const isPrimary = idx === primaryIdx;
      const refs = Array.isArray(variant.ref_asset_ids) ? variant.ref_asset_ids : [];
      if (variant.face_ref_file != null && String(variant.face_ref_file).trim() !== "") {
        const pathErr = validateRelativeAssetPath(variant.face_ref_file);
        if (pathErr) errors.push(`${key}: ${pathErr}`);
      }
      if (variant.status === "ready") {
        if (typeof variant.file === "string" && variant.file.trim()) {
          const pathErr = validateRelativeAssetPath(variant.file);
          if (pathErr) errors.push(`${key}: ${pathErr}`);
          readyKeys.add(key);
          if (isPrimary) {
            readyKeys.add(ch.id);
            counts.readyCharacters++;
          } else {
            counts.readyIdentities++;
          }
        } else {
          warnings.push(`角色造型 ${key} 标记为 ready 但未提供 file`);
          if (isPrimary) counts.toGenerateCharacters++;
          else counts.toGenerateIdentities++;
          toGenerateNodes.push({ key, refs });
        }
      } else {
        if (isPrimary) counts.toGenerateCharacters++;
        else counts.toGenerateIdentities++;
        toGenerateNodes.push({ key, refs });
      }
    });
  }

  for (const [field, readyKey, genKey] of [
    ["scenes", "readyScenes", "toGenerateScenes"],
    ["props", "readyProps", "toGenerateProps"],
    ["keyframes", "readyKeyframes", "toGenerateKeyframes"]
  ]) {
    const list = Array.isArray(assets[field]) ? assets[field] : [];
    for (const item of list) {
      if (!item || typeof item.id !== "string" || !item.id.trim()) {
        errors.push(`${field} 中存在缺少 id 的条目`);
        continue;
      }
      if (knownKeys.has(item.id)) errors.push(`重复的资产 ID：${item.id}`);
      knownKeys.add(item.id);
      if (!ASSET_STATUSES.has(item.status)) errors.push(`${item.id} 状态无效：${item.status}`);
      const refs = Array.isArray(item.ref_asset_ids) ? item.ref_asset_ids : [];
      if (item.status === "ready" && typeof item.file === "string" && item.file.trim()) {
        const pathErr = validateRelativeAssetPath(item.file);
        if (pathErr) errors.push(`${item.id}: ${pathErr}`);
        readyKeys.add(item.id);
        counts[readyKey]++;
      } else {
        counts[genKey]++;
        toGenerateNodes.push({ key: item.id, refs });
      }
    }
  }

  const audioIds = new Set();
  const audios = Array.isArray(assets.audio) ? assets.audio : [];
  for (const audio of audios) {
    if (!audio || typeof audio.id !== "string" || !audio.id.trim()) {
      errors.push("audio 中存在缺少 id 的条目");
      continue;
    }
    if (knownKeys.has(audio.id)) errors.push(`重复的音频 ID：${audio.id}`);
    knownKeys.add(audio.id);
    audioIds.add(audio.id);
    if (!AUDIO_ROLES.has(audio.role)) errors.push(`音频 ${audio.id} role 无效：${audio.role}`);
    if (!ASSET_STATUSES.has(audio.status)) errors.push(`音频 ${audio.id} 状态无效：${audio.status}`);
    if (audio.status === "ready" && typeof audio.file === "string" && audio.file.trim()) {
      const pathErr = validateRelativeAssetPath(audio.file);
      if (pathErr) errors.push(`${audio.id}: ${pathErr}`);
      counts.readyAudio++;
    }
  }

  // Validate ref_asset_ids references and run Kahn topological sort for cycle + canvas bounds.
  const genMap = new Map(toGenerateNodes.map((n) => [n.key, n]));
  const inDegree = new Map();
  const dependents = new Map();
  const referencedReady = new Set();
  let edgeCount = 0;

  for (const node of toGenerateNodes) {
    inDegree.set(node.key, 0);
  }
  for (const node of toGenerateNodes) {
    for (const dep of node.refs) {
      if (!knownKeys.has(dep)) {
        errors.push(`资产 ${node.key} 引用了未定义的 ref_asset_ids：${dep}`);
        continue;
      }
      if (dep === node.key) {
        errors.push(`资产 ${node.key} 不能自引用`);
        continue;
      }
      if (genMap.has(dep)) {
        inDegree.set(node.key, (inDegree.get(node.key) ?? 0) + 1);
        if (!dependents.has(dep)) dependents.set(dep, []);
        dependents.get(dep).push(node.key);
        edgeCount++;
      } else if (readyKeys.has(dep)) {
        referencedReady.add(dep);
        edgeCount++;
      }
    }
  }

  const queue = [];
  for (const [k, deg] of inDegree.entries()) {
    if (deg === 0) queue.push(k);
  }
  let visited = 0;
  while (queue.length > 0) {
    const cur = queue.shift();
    visited++;
    for (const child of dependents.get(cur) ?? []) {
      const next = (inDegree.get(child) ?? 0) - 1;
      inDegree.set(child, next);
      if (next === 0) queue.push(child);
    }
  }
  if (visited !== toGenerateNodes.length) {
    errors.push("待生成资产的 ref_asset_ids 存在循环依赖，无法构建画布 DAG");
  }

  counts.canvasNodes = referencedReady.size + toGenerateNodes.length;
  counts.canvasEdges = edgeCount;
  if (counts.canvasNodes > MAX_CANVAS_NODES) {
    errors.push(`画布节点数（${counts.canvasNodes}）超过单张画布上限（${MAX_CANVAS_NODES}）`);
  }
  if (counts.canvasEdges > MAX_CANVAS_EDGES) {
    errors.push(`画布连线数（${counts.canvasEdges}）超过单张画布上限（${MAX_CANVAS_EDGES}）`);
  }

  // Validate episodes & shots
  const episodes = Array.isArray(manifest.episodes) ? manifest.episodes : [];
  if (episodes.length === 0) {
    errors.push("episodes 至少需要包含 1 集");
  }
  counts.episodes = episodes.length;
  const seenEpisodes = new Set();

  for (const ep of episodes) {
    if (!ep || typeof ep.episode_id !== "string" || !ep.episode_id.trim()) {
      errors.push("存在缺少 episode_id 的剧集");
      continue;
    }
    if (seenEpisodes.has(ep.episode_id)) errors.push(`重复的 episode_id：${ep.episode_id}`);
    seenEpisodes.add(ep.episode_id);
    if (ep.main_audio_id != null && ep.main_audio_id !== "" && !audioIds.has(ep.main_audio_id)) {
      errors.push(`剧集 ${ep.episode_id} 引用了未定义的 main_audio_id：${ep.main_audio_id}`);
    }
    if (ep.export_settings != null) {
      if (typeof ep.export_settings !== "object" || Array.isArray(ep.export_settings)) {
        errors.push(`剧集 ${ep.episode_id} 的 export_settings 必须为对象`);
      } else {
        const exp = ep.export_settings;
        if (exp.short_clip_strategy != null && !SHORT_CLIP_STRATEGIES.has(String(exp.short_clip_strategy).trim().toLowerCase())) {
          errors.push(`剧集 ${ep.episode_id} 的 export_settings.short_clip_strategy 无效：${exp.short_clip_strategy}`);
        }
        if (exp.subtitle_preset != null && !SUBTITLE_PRESETS.has(String(exp.subtitle_preset).trim().toLowerCase())) {
          errors.push(`剧集 ${ep.episode_id} 的 export_settings.subtitle_preset 无效：${exp.subtitle_preset}`);
        }
      }
    }
    const shots = Array.isArray(ep.shots) ? ep.shots : [];
    if (shots.length === 0) {
      errors.push(`剧集 ${ep.episode_id} 缺少分镜 shots`);
      continue;
    }
    const seenShots = new Set();
    const episodeImpactCues = [];
    for (const shot of shots) {
      counts.shots++;
      if (!shot || typeof shot.shot_id !== "string" || !shot.shot_id.trim()) {
        errors.push(`剧集 ${ep.episode_id} 存在缺少 shot_id 的分镜`);
        continue;
      }
      if (seenShots.has(shot.shot_id)) errors.push(`剧集 ${ep.episode_id} 重复的 shot_id：${shot.shot_id}`);
      seenShots.add(shot.shot_id);
      if (typeof shot.duration_sec !== "number" || !Number.isFinite(shot.duration_sec) || shot.duration_sec <= 0) {
        errors.push(`分镜 ${shot.shot_id} 的 duration_sec 必须大于 0`);
      }
      if (shot.gen_duration_sec != null && (!Number.isInteger(shot.gen_duration_sec) || shot.gen_duration_sec < 1 || shot.gen_duration_sec > 600)) {
        errors.push(`分镜 ${shot.shot_id} 的 gen_duration_sec 必须为 1..600 的整数`);
      }
      if (shot.video_mode != null && !VIDEO_MODES.has(shot.video_mode)) {
        errors.push(`分镜 ${shot.shot_id} 的 video_mode 无效：${shot.video_mode}`);
      }
      if (typeof shot.visual_prompt !== "string" || !shot.visual_prompt.trim()) {
        errors.push(`分镜 ${shot.shot_id} 缺少 visual_prompt`);
      }
      if (shot.scene_id != null && shot.scene_id !== "" && !knownKeys.has(shot.scene_id)) {
        errors.push(`分镜 ${shot.shot_id} 引用了未定义的 scene_id：${shot.scene_id}`);
      }
      for (const ref of Array.isArray(shot.character_refs) ? shot.character_refs : []) {
        if (!knownKeys.has(ref)) errors.push(`分镜 ${shot.shot_id} 引用了未定义的 character_ref：${ref}`);
      }
      for (const ref of Array.isArray(shot.prop_refs) ? shot.prop_refs : []) {
        if (!knownKeys.has(ref)) errors.push(`分镜 ${shot.shot_id} 引用了未定义的 prop_ref：${ref}`);
      }
      for (const kfField of ["start_keyframe_id", "end_keyframe_id"]) {
        const kf = shot[kfField];
        if (kf != null && kf !== "" && !knownKeys.has(kf)) {
          errors.push(`分镜 ${shot.shot_id} 引用了未定义的 ${kfField}：${kf}`);
        }
      }
      if (shot.transition_out != null && !TRANSITIONS.has(shot.transition_out)) {
        errors.push(`分镜 ${shot.shot_id} 的 transition_out 无效：${shot.transition_out}`);
      }
      if (shot.lip_sync !== undefined && typeof shot.lip_sync !== "boolean") {
        errors.push(`分镜 ${shot.shot_id} 的 lip_sync 必须为布尔值`);
      }
      for (const line of Array.isArray(shot.dialogue_or_lyric) ? shot.dialogue_or_lyric : []) {
        if (!line || !DIALOGUE_TYPES.has(line.type)) {
          errors.push(`分镜 ${shot.shot_id} 存在无效的 dialogue_or_lyric.type`);
        }
        if (!line || typeof line.text !== "string" || !line.text.trim()) {
          errors.push(`分镜 ${shot.shot_id} 存在空的 dialogue_or_lyric.text`);
        }
        if (line?.audio_file != null && String(line.audio_file).trim() !== "") {
          const pathErr = validateRelativeAssetPath(line.audio_file);
          if (pathErr) errors.push(`分镜 ${shot.shot_id} dialogue audio_file: ${pathErr}`);
        }
      }
      for (const word of Array.isArray(shot.impact_words) ? shot.impact_words : []) {
        if (!word || typeof word.text !== "string" || !word.text.trim()) {
          errors.push(`分镜 ${shot.shot_id} 存在空的 impact_words.text`);
          continue;
        }
        if (typeof word.start_sec !== "number" || typeof word.end_sec !== "number" ||
            !Number.isFinite(word.start_sec) || !Number.isFinite(word.end_sec) ||
            word.start_sec < 0 || word.end_sec <= word.start_sec) {
          errors.push(`分镜 ${shot.shot_id} 的 impact_words 时间范围无效（${word.start_sec}..${word.end_sec}）`);
        } else {
          episodeImpactCues.push({ shotId: shot.shot_id, text: word.text, start: word.start_sec, end: word.end_sec });
        }
        const style = word.style ?? "command";
        if (!IMPACT_STYLES.has(style)) {
          errors.push(`分镜 ${shot.shot_id} 的 impact_words.style 无效：${style}`);
        }
        if (word.position != null && !IMPACT_POSITIONS.has(word.position)) {
          errors.push(`分镜 ${shot.shot_id} 的 impact_words.position 无效：${word.position}`);
        }
      }
    }

    // Check single-screen impact_words non-overlap invariant per episode.
    episodeImpactCues.sort((a, b) => a.start - b.start || a.end - b.end);
    for (let i = 1; i < episodeImpactCues.length; i++) {
      const prev = episodeImpactCues[i - 1];
      const cur = episodeImpactCues[i];
      if (cur.start < prev.end) {
        errors.push(`剧集 ${ep.episode_id} 的 impact_words 发生时间重叠：「${prev.text}」(${prev.start}-${prev.end}s) 与「${cur.text}」(${cur.start}-${cur.end}s)`);
      }
    }
  }

  void checkFilesRoot;
  return { valid: errors.length === 0, errors, warnings, counts };
}

export async function validateSwitchManifestFile(manifestPath) {
  const info = await stat(manifestPath);
  if (info.size > MAX_MANIFEST_BYTES) {
    return { valid: false, errors: ["清单文件超过 8 MiB 上限"], warnings: [], counts: {} };
  }
  const raw = await readFile(manifestPath, "utf8");
  const parsed = JSON.parse(raw.replace(/^\uFEFF/, ""));
  return validateSwitchManifest(parsed);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const file = process.argv[2];
  if (!file) {
    process.stderr.write("Usage: node scripts/validate-switch-pack.mjs <switch.manifest.json>\n");
    process.exit(1);
  }
  const result = await validateSwitchManifestFile(file);
  process.stdout.write(`${JSON.stringify(result, null, 2)}\n`);
  if (!result.valid) process.exit(1);
}
