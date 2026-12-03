import assert from "node:assert/strict";
import { readFile, readdir } from "node:fs/promises";
import path from "node:path";
import test from "node:test";

import { repositoryRoot } from "../scripts/skill-registry.mjs";
import { MAX_CANVAS_EDGES, MAX_CANVAS_NODES, validateSwitchManifest } from "../scripts/validate-switch-pack.mjs";

function build43ShotMvGoldenFixture() {
  const transitions = ["flash_white", "cut", "crossfade", "fade_black"];
  const impactSpecs = [
    { text: "说真话", start_sec: 5.0, end_sec: 6.2, style: "command", position: "center" },
    { text: "体面", start_sec: 12.0, end_sec: 13.2, style: "echo_left", position: "left" },
    { text: "安稳", start_sec: 13.5, end_sec: 14.8, style: "echo_right", position: "right" },
    { text: "伤疤", start_sec: 20.0, end_sec: 21.8, style: "slam_red", position: "center" },
    { text: "她", start_sec: 28.0, end_sec: 29.5, style: "gold_her", position: "top" },
    { text: "按回胸膛\n归静", start_sec: 235.0, end_sec: 240.0, style: "quiet_outro", position: "bottom" }
  ];

  const shots = [];
  for (let i = 0; i < 43; i++) {
    const startSec = Number((i * 5.5).toFixed(1));
    const endSec = Number(((i + 1) * 5.5).toFixed(1));
    const shotImpacts = impactSpecs.filter((w) => w.start_sec >= startSec && w.start_sec < endSec);
    shots.push({
      shot_id: `S${String(i + 1).padStart(2, "0")}`,
      section: i < 4 ? "前奏" : i < 38 ? "主歌与副歌" : "尾奏",
      title: `分镜 ${i + 1}`,
      start_sec: startSec,
      end_sec: endSec,
      duration_sec: 5.5,
      scene_id: i % 2 === 0 ? "BG-01" : "BG-02",
      character_refs: i === 3 ? ["CH-04:dark_rock", "CH-01:default", "CH-02:default", "CH-03:default"] : ["CH-04:dark_rock"],
      prop_refs: i % 3 === 0 ? ["PR-01", "PR-02"] : ["PR-03"],
      start_keyframe_id: i < 4 ? `KF-0${i}` : null,
      end_keyframe_id: i === 42 ? "KF-03" : null,
      camera: "平视平稳侧面慢跟拍",
      visual_prompt: "纯黑白灰苍茫戈壁长路，主角下颌咬肌收紧、浓眉锁紧、目光沉静直视前方",
      video_motion_prompt: "人物步伐沉重均匀向前移动，灰白细沙平缓掠过衣袂，镜头匀速跟拍",
      sfx_prompts: i === 0 ? ["沉重木担砸地闷响"] : [],
      transition_out: transitions[i % transitions.length],
      lip_sync: i >= 4 && i <= 36,
      dialogue_or_lyric: i >= 4 && i <= 36
        ? [{ speaker_id: "CH-04", type: "lyric", start_sec: startSec + 0.3, end_sec: endSec - 0.3, text: `第${i + 1}句歌词` }]
        : [],
      impact_words: shotImpacts
    });
  }

  return {
    schema_version: "1.0",
    import_mode: "create",
    project: {
      name: "43镜黑白灰高燃摇滚 MV Golden Fixture",
      type: "mv",
      aspect_ratio: "16:9",
      resolution: "2K",
      style: {
        mode: "custom",
        name: "黑白灰高燃大片×人物微彩质感",
        ref_image: null,
        prompt: "顶级暗黑写实3D电影CG质感，纯黑白灰影调与人物克制低饱和微彩，无文字水印",
        negative_prompt: "二次元, 卡通, 塑料感, 水印"
      },
      default_models: { image: null, video: null, tts: null }
    },
    assets: {
      characters: [
        {
          id: "CH-04",
          name: "主角行者",
          status: "ready",
          description: "硬朗厚重中年行者，物理面部状态克制鲜明",
          voice_id: null,
          voice_style: null,
          variants: [
            { variant_id: "default", label: "原图锁骨相母版", status: "ready", file: "assets/characters/CH-04_default.jpg", face_ref_file: null, aspect_ratio: "3:4" },
            { variant_id: "dark_rock", label: "主造型", status: "to_generate", aspect_ratio: "3:4", ref_asset_ids: ["CH-04:default"], gen_prompt: "暗黑写实全身定妆照，无文字水印" },
            { variant_id: "CH-04b", label: "旧影银甲", status: "to_generate", aspect_ratio: "3:4", ref_asset_ids: ["CH-04:default"], gen_prompt: "冷硬暗银战甲侧背影，无文字水印" }
          ]
        },
        { id: "CH-01", name: "同行者甲", status: "ready", variants: [{ variant_id: "default", label: "默认", status: "ready", file: "assets/characters/CH-01.jpg", aspect_ratio: "3:4" }] },
        { id: "CH-02", name: "同行者乙", status: "ready", variants: [{ variant_id: "default", label: "默认", status: "ready", file: "assets/characters/CH-02.jpg", aspect_ratio: "3:4" }] },
        { id: "CH-03", name: "同行者丙", status: "ready", variants: [{ variant_id: "default", label: "默认", status: "ready", file: "assets/characters/CH-03.jpg", aspect_ratio: "3:4" }] }
      ],
      scenes: [
        { id: "BG-01", name: "黑白灰大漠", status: "to_generate", aspect_ratio: "16:9", description: "主歌场景", gen_prompt: "纯黑白灰戈壁大漠空镜，绝对无人物" },
        { id: "BG-02", name: "雷暴黑岩孤峰", status: "to_generate", aspect_ratio: "16:9", description: "副歌高潮场景", gen_prompt: "黑白灰雷暴火海黑岩孤峰空镜，绝对无人物" }
      ],
      props: [
        { id: "PR-01", name: "冷铁电吉他", status: "to_generate", aspect_ratio: "16:9", gen_prompt: "炭黑古木与锻打冷铁电吉他特写" },
        { id: "PR-02", name: "旧木扁担", status: "to_generate", aspect_ratio: "16:9", gen_prompt: "厚重旧木行李扁担特写" },
        { id: "PR-03", name: "碎裂琉璃盏", status: "to_generate", aspect_ratio: "16:9", gen_prompt: "透明碎裂琉璃盏微距高速摄影" }
      ],
      keyframes: [
        { id: "KF-00", name: "开篇钩子", status: "to_generate", aspect_ratio: "16:9", ref_asset_ids: ["CH-04:dark_rock", "BG-02", "PR-01", "PR-02"], gen_prompt: "风暴中松担拎吉他中近景" },
        { id: "KF-01", name: "大漠挑担", status: "to_generate", aspect_ratio: "16:9", ref_asset_ids: ["CH-04:dark_rock", "BG-01", "PR-02"], gen_prompt: "苍茫大漠孤身挑担" },
        { id: "KF-02", name: "孤峰呐喊", status: "to_generate", aspect_ratio: "16:9", ref_asset_ids: ["CH-04:dark_rock", "BG-02", "PR-01"], gen_prompt: "黑岩孤峰火海怀抱吉他呐喊" },
        { id: "KF-03", name: "黎明收刀", status: "to_generate", aspect_ratio: "16:9", ref_asset_ids: ["CH-04:dark_rock", "BG-01"], gen_prompt: "灰白黎明手掌按灭胸口余烬" }
      ],
      audio: [
        { id: "AUD-MAIN", name: "主音轨", role: "main_music", status: "ready", file: "assets/audio/main.mp3", duration_sec: 247.0 }
      ]
    },
    episodes: [
      {
        episode_id: "EP-01",
        title: "43镜导演终极版",
        main_audio_id: "AUD-MAIN",
        shots
      }
    ]
  };
}

test("puretokens-switch-pack schema matches repository schema and contains zero Python scripts", async () => {
  const [repoSchema, skillSchema] = await Promise.all([
    readFile(path.join(repositoryRoot, "schemas/switch-manifest-v1.schema.json"), "utf8"),
    readFile(path.join(repositoryRoot, "skills/puretokens-switch-pack/references/schema_v1.json"), "utf8")
  ]);
  assert.equal(skillSchema, repoSchema);
  const parsed = JSON.parse(repoSchema);
  const shotProps = parsed.properties.episodes.items.properties.shots.items.properties;
  assert.ok(shotProps.end_keyframe_id);
  assert.deepEqual(shotProps.transition_out.enum, ["cut", "crossfade", "fade_black", "flash_white", null]);
  assert.equal(shotProps.lip_sync.type, "boolean");
  assert.ok(shotProps.mood);
  assert.ok(shotProps.gen_duration_sec);
  assert.ok(shotProps.video_mode);
  assert.ok(shotProps.video_model);
  assert.ok(shotProps.video_group);
  assert.ok(shotProps.impact_words);
  assert.deepEqual(parsed.properties.schema_version.enum, ["2.0", "1.0"]);
  assert.ok(parsed.properties.project.properties.creation_mode);
  assert.ok(parsed.properties.project.properties.default_models.properties.image_group);
  assert.ok(parsed.properties.project.properties.default_models.properties.video_group);
  assert.ok(parsed.properties.episodes.items.properties.export_settings);
  assert.equal(MAX_CANVAS_NODES, 300);
  assert.equal(MAX_CANVAS_EDGES, 600);
  assert.deepEqual(parsed.$defs.impactWord.properties.style.enum, ["command", "echo_left", "echo_right", "slam_red", "gold_her", "quiet_outro"]);
  assert.deepEqual(parsed.$defs.impactWord.properties.position.enum, ["center", "left", "right", "top", "bottom", null]);

  // Verify zero .py files and zero retired .swpkg references anywhere under skills/puretokens-switch-pack
  async function walk(dir) {
    const entries = await readdir(dir, { withFileTypes: true });
    for (const entry of entries) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) await walk(full);
      else {
        assert.ok(!entry.name.endsWith(".py"), `unexpected Python script: ${full}`);
        const content = await readFile(full, "utf8");
        assert.doesNotMatch(content, /swpkg/i, `retired .swpkg reference found in ${full}`);
      }
    }
  }
  await walk(path.join(repositoryRoot, "skills/puretokens-switch-pack"));

  const contract = JSON.parse(await readFile(path.join(repositoryRoot, "skills/puretokens-switch-pack/references/execution-contract.json"), "utf8"));
  assert.deepEqual(contract.operations.authorManifest.supportedOutputFormats, ["zip"]);
  assert.equal(contract.operations.authorManifest.maxCanvasNodes, 300);
  assert.equal(contract.operations.authorManifest.maxCanvasEdges, 600);
});

test("43-shot MV golden sample structure passes Rust-aligned Node validator", () => {
  const manifest = build43ShotMvGoldenFixture();
  const result = validateSwitchManifest(manifest);
  assert.equal(result.valid, true, result.errors.join("; "));
  assert.equal(result.counts.shots, 43);
  assert.equal(result.counts.readyCharacters, 4);
  assert.equal(result.counts.toGenerateIdentities, 2);
  assert.equal(result.counts.toGenerateScenes, 2);
  assert.equal(result.counts.toGenerateProps, 3);
  assert.equal(result.counts.toGenerateKeyframes, 4);
  assert.equal(result.counts.readyAudio, 1);
  // 1 referenced ready node (CH-04:default) + 11 to_generate nodes = 12 canvas nodes
  assert.equal(result.counts.canvasNodes, 12);
  // 2 variant edges + 4 (KF-00) + 3 (KF-01) + 3 (KF-02) + 2 (KF-03) = 14 edges
  assert.equal(result.counts.canvasEdges, 14);
});

test("validator covers comic_drama, short_film, and merge mode cleanly", () => {
  const mergeDrama = {
    schema_version: "1.0",
    import_mode: "merge",
    project: {
      name: "多集漫剧第二季增量包",
      type: "comic_drama",
      aspect_ratio: "9:16",
      resolution: "720p",
      style: { mode: "preset", name: "国漫厚涂", prompt: "国漫厚涂电影光影" }
    },
    assets: {
      characters: [
        {
          id: "CH-01",
          name: "女主",
          status: "to_generate",
          voice_id: "voice-heroine",
          voice_style: "清冷克制",
          variants: [{ variant_id: "default", label: "常服", status: "to_generate", gen_prompt: "常服全身" }]
        }
      ],
      scenes: [{ id: "BG-01", name: "古巷", status: "to_generate", gen_prompt: "雨夜古巷空镜，无人物" }]
    },
    episodes: [
      {
        episode_id: "EP-02",
        title: "第二集",
        shots: [
          {
            shot_id: "S01",
            title: "开场对白",
            duration_sec: 4,
            scene_id: "BG-01",
            character_refs: ["CH-01:default"],
            visual_prompt: "雨夜古巷女主转身",
            video_motion_prompt: "镜头缓推，雨水顺伞沿滴落",
            transition_out: "fade_black",
            lip_sync: true,
            dialogue_or_lyric: [{ speaker_id: "CH-01", type: "dialogue", text: "你终于来了。" }]
          }
        ]
      }
    ]
  };
  const result = validateSwitchManifest(mergeDrama);
  assert.equal(result.valid, true, result.errors.join("; "));
  assert.ok(result.warnings.some((w) => w.includes("merge")));
});

test("validator rejects cyclic ref_asset_ids, path traversal, invalid enums, and overlapping impact_words", () => {
  const cyclic = build43ShotMvGoldenFixture();
  cyclic.assets.keyframes[0].ref_asset_ids = ["KF-01"];
  cyclic.assets.keyframes[1].ref_asset_ids = ["KF-00"];
  const cyclicRes = validateSwitchManifest(cyclic);
  assert.equal(cyclicRes.valid, false);
  assert.ok(cyclicRes.errors.some((e) => e.includes("循环依赖")));

  const traversal = build43ShotMvGoldenFixture();
  traversal.assets.audio[0].file = "../secrets/audio.mp3";
  const travRes = validateSwitchManifest(traversal);
  assert.equal(travRes.valid, false);
  assert.ok(travRes.errors.some((e) => e.includes("越界")));

  const badEnum = build43ShotMvGoldenFixture();
  badEnum.episodes[0].shots[0].transition_out = "wipe_left";
  badEnum.episodes[0].shots[0].impact_words = [
    { text: "词一", start_sec: 1.0, end_sec: 2.5, style: "unknown_style", position: "diagonal" },
    { text: "词二", start_sec: 2.0, end_sec: 3.0, style: "command", position: "center" }
  ];
  const enumRes = validateSwitchManifest(badEnum);
  assert.equal(enumRes.valid, false);
  assert.ok(enumRes.errors.some((e) => e.includes("transition_out")));
  assert.ok(enumRes.errors.some((e) => e.includes("impact_words.style")));
  assert.ok(enumRes.errors.some((e) => e.includes("impact_words.position")));
  assert.ok(enumRes.errors.some((e) => e.includes("时间重叠")));

  // v2.0 round-trip fields pass, while invalid v2.0 enums fail closed.
  const v2 = build43ShotMvGoldenFixture();
  v2.schema_version = "2.0";
  v2.project.creation_mode = "mv";
  v2.project.default_models = { image: "gpt-image-2.6", image_group: "default", video: "MiniMax-H3", video_group: "default", tts: null };
  v2.episodes[0].export_settings = {
    burn_subtitles: true,
    beat_lock_mode: true,
    short_clip_strategy: "slow_fit",
    subtitle_preset: "mv_lyrics",
    outro_title_overlay: true,
    outro_title_text: "说真话",
    impact_words_enabled: true
  };
  v2.episodes[0].shots[0].mood = "苍凉肃杀";
  v2.episodes[0].shots[0].gen_duration_sec = 6;
  v2.episodes[0].shots[0].video_mode = "allReference";
  v2.episodes[0].shots[0].video_model = "MiniMax-H3";
  v2.episodes[0].shots[0].video_group = "default";
  const v2Res = validateSwitchManifest(v2);
  assert.equal(v2Res.valid, true, v2Res.errors.join("; "));

  v2.project.creation_mode = "unknown_mode";
  v2.episodes[0].export_settings.short_clip_strategy = "stretch";
  v2.episodes[0].shots[0].video_mode = "magicMode";
  v2.episodes[0].shots[0].gen_duration_sec = 999;
  const v2Bad = validateSwitchManifest(v2);
  assert.equal(v2Bad.valid, false);
  assert.ok(v2Bad.errors.some((e) => e.includes("creation_mode")));
  assert.ok(v2Bad.errors.some((e) => e.includes("short_clip_strategy")));
  assert.ok(v2Bad.errors.some((e) => e.includes("video_mode")));
  assert.ok(v2Bad.errors.some((e) => e.includes("gen_duration_sec")));
});
