---
name: puretokens-switch-pack
description: 当用户要求为 Pure Tokens Switch（AI 漫剧）生成标准 `.zip` 导入项目包、把剧本／分镜／MV 方案打包导入 Switch，或从 Switch 导出的 `.zip` 项目包做二次迭代时使用。仅普通写故事或纯讨论创意且无导入 Switch 意图时不触发。Author and package Pure Tokens Switch v2.0/v1.0 open project .zip packages (mv, comic_drama, short_film, merge) without Python.
---

# Pure Tokens Switch 标准创作与打包（`puretokens-switch-pack`）

本 Skill 指导外部 Agent 按 Pure Tokens Switch（AI 漫剧）开放项目包规范（`v2.0`，兼容 `v1.0`）完成前期创作、资产清单编排与逐镜分镜撰写，并**统一打包输出标准 `<项目名>.zip` 压缩包**（根目录包含 `switch.manifest.json` 与 `assets/`）供用户一键导入 Switch。

**本地零依赖边界**：本 Skill 是纯本地创作与清单打包流程，**零 Python 依赖**（不要求创作者安装 Python，不调用 `.py` 脚本），不读取宿主凭据，也不私自调用付费生图／生视频 API。缺失图片或音频一律标记 `"status": "to_generate"` 并写清 `gen_prompt` 与 `ref_asset_ids`，导入 Switch 后由内置纯 Rust 预检器校验并在画布自动连线批量补图、热回填与合成导出。

## 标准主流程

1. **按用户已有内容分流起点**：
   - **零起点创作引导（尚无剧本／歌词／明确梗概）**：全程按用户当前对话语言引导与撰写对白／歌词（保留用户指定语种），不要直接盲编故事并立刻打包 `.zip`；先用一轮低门槛问答（最多 4 个带示例选项的问题）确认：**类型**（漫剧／音乐 MV／短片广告）、**题材或一句话想法**（没灵感时先主动给 3 个完整脑洞供挑选）、**画风与画幅**（如国漫厚涂／日系赛博／电影写实，`9:16` 或 `16:9`）、**体量与现有素材**（集数／大致时长，以及是否已有音频或参考图，无素材可全部标记 `to_generate`）。方向定下后，先输出简版「故事大纲 + 核心角色／场景 + 分镜节奏」确认或微调，再编写完整 `switch.manifest.json` 并打包 `.zip`。
   - **明确授权自由发挥**（如“随便帮我原创一个示例漫剧包”）：不反问，直接原创完整高质量故事、角色、分镜并打包 `.zip`。
   - **已有剧本／歌词／梗概或导出 `.zip`**：直接进入下方提取设定、编排清单与打包流程。
2. **确认场景与模式**：提取项目类型（`mv`／`comic_drama`／`short_film`／`canvas`／`commercial`／`explainer`）、创作模式 `project.creation_mode`（`drama`／`mv`／`canvas`／`commercial`／`explainer`）、导入模式（`create`／`merge`）、画幅与全局画风（`project.style`），并盘点用户已有的本地图片／音频素材。
3. **编写 `switch.manifest.json` 并整理 `assets/`**：严格对照 [Schema v2.0/v1.0](references/schema_v1.json)（新包推荐 `"schema_version": "2.0"`，兼容 `"1.0"`）组织 `project`（含可选 `default_models.{image,image_group,video,video_group,tts}`）、`assets`（角色多造型、场景、道具、关键帧、音频）与 `episodes[]`（含可选 `export_settings` 与逐镜 `shots[]`，支持单镜 `mood`、`gen_duration_sec`、`video_mode`、`video_model`、`video_group`），遵守下方四条高质量创作铁律。
4. **本地结构自检并必须打包为 `<项目名>.zip`**：确认清单 UTF-8 合法、相对路径无越界（禁止绝对路径与 `..`）、全部 ID 引用闭环、DAG 无环且满足画布上限（≤300 节点、≤600 边），以及 `impact_words` 时间合法不叠字。随后**必须将项目根目录打包为标准 `<项目名>.zip`**（确保解压根目录直接包含 `switch.manifest.json` 与 `assets/`，禁止用 Python，也不再指导用户导入文件夹或裸 `switch.manifest.json`）：
   - macOS / Linux：进入项目目录后执行 `zip -r ../<项目名>.zip switch.manifest.json assets`（无 `assets/` 时仅打包 `switch.manifest.json`）；
   - Windows PowerShell：在项目目录内执行 `Compress-Archive -Path switch.manifest.json,assets -DestinationPath ..\<项目名>.zip -Force`（无 `assets/` 时仅传入 `switch.manifest.json`）。
5. **交付结果**：向用户汇报最终 `<项目名>.zip` 绝对路径、已有资产数（0 积分直入库）与待生成资产数（画布自动建节点连线）、分镜总数，提醒在 Switch「AI 漫剧」一键导入该 `.zip` 项目包（Switch 内置纯 Rust 预检校验器会自动完成完整体检）。

## 四大支持场景

- **`mv`（音乐 MV）**：`assets.audio` 声明 `role: "main_music"` 并绑定到 `episodes[].main_audio_id`；可在 `episodes[].export_settings` 预设 `beat_lock_mode`、`short_clip_strategy`（`freeze_tail` / `speed_fit` / `slow_fit`）、`subtitle_preset`（`mv_lyrics` / `drama`）、`outro_title_overlay`、`outro_title_text`、`impact_words_enabled`；分镜按秒精确卡点（`start_sec` / `end_sec` / `duration_sec`），演唱镜开启 `lip_sync: true`（绑定音频后导入时 Switch 会自动按起止时间切片对口型音频）并填写 `dialogue_or_lyric`（`type: "lyric"`）与双层字幕词眼 `impact_words`。
- **`comic_drama`（多集 AI 漫剧）**：支持多集 `episodes[]`、角色多造型 `variants[]`（引用格式 `CH-01:default`、`CH-01:battle`）、音色 `voice_id`／`voice_style` 与台词 `type: "dialogue" | "narration"`。
- **`short_film`（短片／广告／宣传片）**：锁定核心道具 `props[]`、起止关键帧（`start_keyframe_id` / `end_keyframe_id`）、单镜视频模式 `video_mode`（`firstFrame` / `allReference`）与目标画幅（`16:9`／`9:16`／`3:4`／`4:3`／`1:1`／`2.35:1`；`resolution` 支持 `720p`／`1080p`／`2K`／`4K`）。
- **`import_mode: "merge"` 与反向导出 `.zip` 二次迭代闭环**：用户从 Switch 导出标准 `.zip` 项目包（Switch 默认输出 `schema_version: "2.0"`）后，Agent 解压读取既有 `switch.manifest.json`，保留已有 `ready` 资产与稳定 ID，只修改或追加新造型／新分镜／新集数（标记 `"import_mode": "merge"`；注：Switch 预检会明确提示当前桌面端对 `merge` 的兼容处理方式，Agent 不得虚构静默覆盖）。

## 高质量创作铁律

1. **纯单镜原则（禁止镜内硬切）**：禁止在单颗 4–8 秒分镜的 `visual_prompt` 或 `video_motion_prompt` 中写跨时空、跨场景或跨人物硬切（极易引发 AI 视频抽搐变形）。需要切景或切人物时，必须拆成两颗独立短镜，由 Switch 时间轴通过 `transition_out`（`cut`／`crossfade`／`fade_black`／`flash_white`）完成精准转场。
2. **物理动作与面部肌肉状态原则**：`video_motion_prompt` 只写镜头下可拍摄的物理运动（运镜、肢体位移、衣袂／烟尘／光影变化），不写抽象心理活动；人物面部情绪必须落成具体肌肉物理状态（如“下颌咬肌收紧、浓眉锁紧、嘴唇闭紧”），避免空泛情绪形容词。
3. **多跳 DAG 资产依赖原则**：
   - 角色衍生造型（如 `CH-04:dark_rock`）、关键首尾帧（`KF-XX`）务必通过 `ref_asset_ids` 声明上游依赖（如 `["CH-04:dark_rock", "BG-02", "PR-01"]`），Switch 导入后会自动按 Kahn 拓扑分层连线并在选图后热回填。
   - `ref_asset_ids` 必须严格无环；单张画布总节点 ≤ 300、总连线 ≤ 600，单节点最多自动挂接 8 张 `ready` 参考图；场景空镜 `BG` 务必注明“无人物”。
4. **单屏单词跳字原则（`impact_words`）**：
   - 仅用于高潮词眼／书法跳字（与底部常规歌词 `dialogue_or_lyric` 分层渲染），推荐 **1–4 字无标点留白**，同屏同一时刻只出现一个词眼，**严格错开 `start_sec` / `end_sec` 绝不叠字**（`end_sec > start_sec >= 0`）。
   - 样式枚举仅限：`command`（默认居中白字重击）、`echo_left`（左侧回声）、`echo_right`（右侧回声）、`slam_red`（居中猩红重击）、`gold_her`（暖金柔光）、`quiet_outro`（收尾静谧衬线）；`position` 可选 `center` / `left` / `right` / `top` / `bottom`；多行词眼用 `\n` 换行（Switch 自动转为 ASS `\N` 并转义 `{`、`}`、`\`）。

## 协议硬边界与文件大小限制

- 清单文件 `switch.manifest.json` ≤ 8 MiB（UTF-8）；单张源图片 ≤ 32 MiB（支持 PNG／JPEG／WebP，导入 Switch 时自动适配 4 MiB 库内约束）；单条音轨 ≤ 16 MiB。
- `file` 必须为相对路径（禁止绝对路径、`..` 越界或 `\0`）；标记 `"status": "ready"` 时对应文件应真实存在，不得虚构路径；文件缺失时改为 `"status": "to_generate"` 并补全 `gen_prompt`。
- 完整字段定义见 [schema_v1.json](references/schema_v1.json)，行为边界见 `references/behavior-scenarios.json`，契约见 `references/execution-contract.json`。
