<p align="center">
  <a href="./CHANGELOG.md">English</a> · <strong>中文</strong>
</p>

# 更新日志

## 2.6.1 - 2026-12-31

- 安装和更新优先使用 GitHub。网络、TLS 握手或服务端故障时才转用 Console 官方镜像，执行前校验入口脚本版本、大小和 SHA-256。

## 2.6.0 - 2026-12-24

- 同步 12 月 24 日媒体目录，新增 Muse 2.0 图片和视频、Grok Imagine Video 1.5，更新 Grok Imagine Image 2.0。提交前校验参考素材、帧数量和分辨率。旧任务仍按原 ID 恢复。
- 区分图片暂时无法取回与过期。请求超限时保留原件，不根据 HTTP 413 推断扣费或自动重提。
- 修复 `session-compress` 可能截断对话、替换图片或删除源文件的问题。超过 50 MiB 只移除 JSON 格式空白，仍超限则不写替换文件。

## 2.5.0 - 2026-12-24

- 新增离线 `puretokens-api session-compress`。宿主能导出并替换完整会话快照时，只有序列化包体积超过 50 MiB 才自动压缩，去重媒体/Base64、旧工具回执和敏感字段，保留近期决定与任务标识。原快照不覆盖，压缩后仍超限会在上游请求前停止。

- 新增原件审图、只读输入、有限结论复用、部分恢复和可选独立审图。交付与创作定稿继续分开记录。
- 连续图片项目支持轻量参考资产、待处理记录、明确撤回决定和跨会话恢复，不重放完整图片历史。
- 带记录的图片任务在上传前保存提交编号。兼容网关支持找回丢失的回执，查不到仍保留未知状态，不重复建单。
- 支持的图片、视频、音频参考素材优先直传。大文件上传独立计时，带防覆盖条件的上传中断后可重试一次。
- GPT 2.6 支持的本地局部重绘只直传原图，PNG 蒙版随请求提交。直传不可用时保留原有文件上传方式，并分别提示参考图解析失败、像素超限和蒙版错误。

## 2.4.1 （未发布）

- 新增本地原件审图、只读输入、有限摘要复用和部分质检恢复。支持宿主授权的独立审图，不增加生成请求，不修改客户端配置。
- 创作备注支持参考资产、当前任务和明确撤回旧决定。保留原任务续接、原文件和独立交付确认。

## 2.4.0 - 2026-12-19

- 同步 `seedance-2.6`、`seedance-2.6-flash`、`kling-4.5-preview`，按型号校验时长、分辨率、声音开关和参考素材，防止尾帧被当作首帧。
- 支持批内共享、按段增量编辑、按依赖分批、项目检查点、离线对照图和批量交付记账。技术状态与创作确认分开保存。
- 新增精简成功回执、可选本地统计与离线预检。参考图按原始字节传输。同步安装目录的模型资料及图片过期恢复说明。

## 2.3.0 - 2026-12-13

- **对齐 `stepaudio-3-gen-preview` 全量参数**：为 `POST /v1/audio/generate` 正式开放结构化 `scripts`（`[{speaker?, text}]`，总字数 ≤ 1000）与全局 `instruction`（≤ 500，两者至少其一），支持可选 `roles`（`[{name, description}]`，总字数 ≤ 500）、`speed`（`0.5–2`）、`volume`（`0.1–2`）、`sample_rate`（`8000`/`16000`/`22050`/`24000`/`48000`）、`text_normalization`（`standard`/`enhanced`）及 `pronunciation_map`（JSON 对象 ≤ 4096 字节），同步更新原生执行器、JSON Schema 与音频 Skill 文档。
- **修复 StepFun `stream_format` 协议差异**：对 `stepaudio-3-gen-preview` 上行请求不再发送 `stream_format`（避免阶跃上游在流式模式下拒绝 `wav` 返回 HTTP 400），同时保留 ElevenLabs 模型的 `stream_format=audio`。

## 2.2.0 - 2026-12-12

- **404 / `model_not_found` 分组排查与双路径引导**：在 `puretokens-api` 错误引导、`model-groups.md` 与 `puretokens-audio` 中补全 `model_not_found` / HTTP `404` 及 `model_not_allowed` / HTTP `403` 的分组查询（`models --groups`）与双路径引导——既可在 Pure Tokens Switch 为当前 Key 补充对应分组，也可在本地为特定模型绑定补充 Key。
- **按模型作用域绑定补充 Key（`auth set|status|clear --name --models`）**：支持在私有目录 `<host>.d/<profile>.json` 为特定模型或 `prefix*` 前缀绑定补充 API Key（精确匹配优先于最长前缀，冲突/损坏 fail-closed，绝不跨多把 Key 做网络试错），并在异步任务记录中锁定 `auth_profile` 与 `connection_id`，确保 `resume`、`wait`、`redeliver` 与 `image-batch` 始终沿用原提交凭据。

## 2.1.0 - 2026-12-12

### 新功能
- **图片专用有界批量生成（`puretokens-api image-batch`）**：在原生执行器中新增图片批量子命令（`runtime/executor/image_batch.go`、`runtime/executor/main.go`），单次调用支持 `2～4` 张独立图片的生成或编辑（视频、音频及其他模块继续保持原有单条/串行策略；超过 4 张按每批 `≤4` 张交接后再跑下一批）。
  - **全量离线预检（0 扣费）**：发送任何网络请求前统一校验 `--output-dir`、全部项目的模型/参数/本地附件与唯一非已有 `record_path`；任意一项不合法整批拦下（支持 `--dry-run` 返回 `batch_status: "validated"`，0 次 POST）。
  - **独立任务记录与异常立即熔断**：为每张图片原子落盘各自独立的任务记录，按序提交并在遭遇 `401`/`402`/`403`/`429`/`5xx`、传输失败或提交状态 `unknown` 时立即熔断停发后续项（标记 `not_submitted`，0 扣费）。
  - **共享 90 秒窗口并行轮询与单独续接**：在同一个 90 秒前台窗口内对所有已受理项并发轮询、完成一张即刻下载并做字节校验；超时未完成的项保留各自进度并附带 `resume --host <id> --record <路径> --output-dir <目录>` 指引，杜绝同一轮并发拉起多个执行器进程或泄露提示词与凭据。
- **契约 Schema、测试与 Skill 指引同步**：新增 `schemas/image-batch-request.schema.json` 与 `schemas/image-batch-receipt.schema.json`，更新 `schemas/support-summary.schema.json`（允许 `image-batch`），补充 Go 单测与契约夹具校验（`runtime/executor/image_batch_test.go`、`runtime/executor/schema_examples_test.go`、`test/executor-schema.test.mjs`），并同步更新 `puretokens-image` 文档（`SKILL.md`、`references/workflows.md`、`references/executor-usage.md`）。

## 2.0.0 - 2026-12-12

### 架构精简与破坏性变更
- **合并 `puretokens-connection` 至 `puretokens-update`（11 → 10 个 Skill，12 → 11 份受管清单）**：连接指引、宿主绑定排查与安装更新统一收口至 `puretokens-update`，升级时按受管校验清单干净退场旧 `puretokens-connection/` 目录。
- **全量宿主与交付文档单点沉淀**：将原本分散在各 Skill 中的 `hosts/*`、`delivery/*`、`desktop-hosts.md`、`host-delivery.md`、`host-errors.md`、`unsupported-hosts.md` 与 `claude-mapped-connection.md` 统一收拢到 `skills/puretokens-update/references/` 单份维护，安装目录体积接近减半（约 `2.9 MB → 1.4 MB`）。
- **精简 `SKILL.md` 主入口**：将默认模型与可选列表（`gpt-image-2.6`、`MiniMax-H3`、默认音频模型）前置进各 `SKILL.md`，并移除顶层文档中的旧分步 `submit`/`wait`/`content` 冗余指引（底层 CLI 仍保持兼容）。

### 新功能与体验增强
- **适配 8K 超清图像输出校验**：将 `puretokens-api` 的 `maxImageBytes` 由 `25 MiB` 提升至 `50 MiB`、`maxDecodedImagePixels` 由 `32 MiPixels` 提升至 `68 MiPixels`，完整支持 `8192×8192` 8K 方图下载与本地像素解码校验（`runtime/executor/main.go`、`runtime/executor/media_validation.go`、`runtime/executor/reviewed-media-policy.json`）。
- **临时请求清理与单宿主默认识别**：为 `puretokens-api` 新增 `--delete-request` 参数自动清理临时请求 JSON；在独立单宿主安装根的 `runtime.json` 中写入 `defaultHost` 兜底识别（`puretokens-skill-install.{sh,ps1}`）。
- **拉取脚本官方镜像回退**：允许 `puretokens-skill-fetch.{sh,ps1}` 在 GitHub `release-manifest.json` 遇到 `timeout`、`dns_failure` 或 `connection_failure` 时，有限回退一次官方镜像 `https://console.puretokensx.com/releases/puretokens-skill/latest/release-manifest.json`（权限、TLS、4xx 或校验失败仍直接停止），并同步更新中英文 README 安装提示词。
- **同步路由故障排查与直传错误码补全**：为同步 `audio`、`evaluation` 与 `retrieval` 链路接入统一的 `mergeSyncFailureAction` 诊断建议，在 `403` / `model_not_allowed` 时提示 `models --groups`、在 `401` 时提示 `auth status` / `auth set`，并补充 R2 直传错误码 `invalid_reference_media` 与 `media_upload_ticket_error`（`runtime/executor/error_guidance.go`、`runtime/executor/public_errors.go`）。
- **线上媒体目录同步（54 个模型）**：同步 `https://console.puretokensx.com/api/product/docs/model-catalog`，新增 `gemini-nano-banana-3`（支持 8K 与 `local_file_data_url`）、`happywan`、`happywan-prime`（安全收口未审查的 `native_generation` 嵌套输入，完整保留所有平面图生视频/参考能力）及 `seedance-2.5-flash`。
- **零起点漫剧共创与多语言体验**：为 `puretokens-switch-pack` 补充“无脚本先引导共创再出 `.zip` 包”流程；为 `puretokens-balance`、`puretokens-update`、`puretokens-switch-pack` 补充按用户语言回复规范，并在 `puretokens-audio` 中显式标注多语种 TTS 模型支持。

## 1.0.13 - 2026-12-05

- 在 `puretokens-api` 中正式接入 API Key 原生直传 R2 预签名上传能力（`runtime/executor/direct_upload.go`、`runtime/executor/main.go`）：本地参考图/视频完成压缩后，先向 `POST /v1/media/uploads` 申请预签名 PUT 票据，再以精确 `Content-Length` 与 `upload_headers`（严禁携带 `Authorization: Bearer`）直传二进制字节到 Cloudflare R2，最后携带不透明归属标识 `ptp_ref_v1_...` 以 `application/json` 提交至图片/视频生成与编辑接口（自动对齐单值/数组字段形态，且不在任务记录或回执中泄露 `upload_url` 或 `asset_id`）。
- 完整保留向后兼容：当网关尚未启用直传接口（如 404/503）、MIME 不在直传白名单或 R2 直传 `PUT` 失败时，自动无缝回退至原有 `multipart/form-data` 上传通道。

## 1.0.12 - 2026-12-04

- 将“多个独立媒体任务须逐项串行提交并交接、不在同一轮并发调用多个执行器”的规则直接前置写进 `puretokens-image`、`puretokens-video` 与 `puretokens-audio` 的主入口 `SKILL.md`，避免宿主 AI 未读二级流程文档时同轮并发提交导致抢占带宽或撞限流。
- 保持 6 平台 Go 执行器二进制字节与 `1.0.11` 完全一致（`executorSha256` 不变），已安装 `1.0.11` 的用户升级时仅下载精简 `skills.zip`。

## 1.0.11 - 2026-12-04

- 将 `puretokens-api` 中 > 8 MiB 参考视频压缩升级为跨平台三层策略（`runtime/executor/upload_transport.go`、`runtime/executor/main.go`）：（1）优先使用本机 `ffmpeg`（全封装格式）；（2）未装 `ffmpeg` 时，macOS 自动回退系统自带 `/usr/bin/avconvert`、Windows 10/11 自动回退系统自带 `powershell.exe` + WinRT `MediaTranscoder` 硬件编码（免安装覆盖 `.mp4`/`.mov`/`.m4v`）；（3）转码前移至建连之前执行，若未能压缩且视频仍超过 50 MiB 直传安全上限，直接本地快速拦截（`not_submitted`，不消耗网络等待），给出压缩、安装 `ffmpeg` 或改用公网 HTTPS 链接的明确指引。
- 补齐余额不足与未配置 API Key 引导：在 `runtime/executor/error_guidance.go` 中补充 HTTP `402` 的官方钱包充值兜底链接（`https://console.puretokensx.com/wallet`），并在 `runtime/executor/credentials.go` 与宿主诊断文档中为缺记录／缺 Key／无内置适配器状态补充安全上手指引（前往 `https://console.puretokensx.com` 获取 Key 并通过 Switch 配置，或在本机终端执行 `puretokens-api auth set --host <host>`，严禁在聊天中粘贴 Key）。

## 1.0.10 - 2026-12-04

- 在 `puretokens-api` 中新增零外部依赖的大参考图内存自动瘦身（`runtime/executor/upload_transport.go`）：对非蒙版、无透明通道且 > 1 MiB 的 PNG 以及超 2048px 的大 JPEG 参考图，在内存中按比例缩至长边 ≤ 2048px 并转码为高质量 JPEG（`q=88`）再上传（2K/4K 参考图上传体积与 R2 暂存负担降低约 5–10 倍，不改硬盘原图；蒙版、透明 PNG 与 ≤ 1 MiB 小图保持原字节不变）。
- 为 > 8 MiB 的参考视频新增机会式 `ffmpeg` 瘦身：本机恰好已装 `ffmpeg` 时在临时文件自动压缩为 ≤ 1080p H.264/AAC MP4（传完立即删除临时文件），未装 `ffmpeg` 时静默原样直传；同时将大附件提交的 `ResponseHeaderTimeout` 从 90 秒放宽至 120 秒。

## 1.0.9 - 2026-12-03

- 彻底修复 `puretokens-api` 大附件（参考图、蒙版、参考视频与音频）上传 90 秒超时问题（`runtime/executor/upload_transport.go`）：对 `multipart/*` 及 ≥ 256 KiB 的 `POST` 请求强制启用 HTTP/1.1 + 64 KiB 读写缓冲（绕开跨海/代理链路上的 HTTP/2 大包流控卡顿），并拆分上传与等响应超时（完整上传结束后再计 90 秒 `ResponseHeaderTimeout`，上传总上限 5 分钟；常规小请求保持 90 秒）。
- 为交互式终端（TTY）下的 `puretokens-api auth set --host <id>` 补充输入前提示语与保存成功友好提示（输出至 `stderr`，同时保留 `stdout` 纯 JSON 回执兼容脚本管道）。
- 在 `puretokens-switch-pack` 中正式废除 `.swpkg` 自定义后缀并取消本地文件夹与裸 `switch.manifest.json` 导入交付，全链路统一仅使用标准 `<项目名>.zip` 项目包（根目录含 `switch.manifest.json` 与 `assets/`，通过系统原生 `zip -r` / PowerShell `Compress-Archive` 打包，零 Python 依赖），同步更新 `SKILL.md`、契约、场景、注册表、双语 README 与使用指南。

## 1.0.8 - 2026-12-03

- 放开安装与拉取脚本（`puretokens-skill-fetch.{sh,ps1}`、`puretokens-skill-install.{sh,ps1}`）对任意第三方 Skill 客户端的支持：允许传入自定义小写 `--host <id>`（`[a-z0-9][a-z0-9-]{0,63}`）配合显式绝对路径 `--target <dir>` 安装与更新（未传 `--target` 时仍安全拒绝、不猜测全局目录）；配合本机终端 `puretokens-api auth set --host <id>` 即可让任意客户端使用全部 11 个 Pure Tokens Skills，无需等待专属适配器。
- 保持 6 平台 Go 执行器二进制字节与 `1.0.7` 完全一致（`executorSha256` 不变），已安装 `1.0.7` 的用户升级时仅下载精简 `skills.zip`。

## 1.0.7 - 2026-11-29

- 新增官方 Skill `puretokens-switch-pack` 及零 Python 依赖的 Node 校验器（`schemas/switch-manifest-v1.schema.json`、`scripts/validate-switch-pack.mjs`），完整覆盖 Pure Tokens Switch（AI 漫剧）v2.0／v1.0 开放项目包规范（`mv`、`comic_drama`、`short_film`、`merge` 与 `.swpkg` 二次迭代闭环），100% 对齐 Rust 源码中的 `schema_version`（`2.0`/`1.0`）、300 节点／600 连线 DAG 上限、`project.creation_mode`、`default_models.{image_group,video_group}`、`episodes[].export_settings`、单镜 `mood`/`gen_duration_sec`/`video_mode`/`video_model`/`video_group`、`end_keyframe_id`、`transition_out`、`lip_sync` 与 `impact_words` 字段，并沉淀纯单镜、物理动作与肌肉状态、多跳 DAG 资产依赖与单屏单词跳字四条高质量创作铁律。

- 新增一步式命令（`image`、`video`、`generate`，支持 `--output-dir` 与 `--dry-run`），单次调用完成「提交一次 → 原子落盘任务记录 → 90 秒有界等待 → 自动下载校验」；升级 `resume --output-dir` 统一收口续等、下载与本地校验，并支持 `models --groups`；原有分步命令保持兼容。
- 用加固版纯 Go 只读 SQLite 3 + WAL 读取器（按页 `ReadAt`、按 key 跳过超大无关溢出页、拒绝活动 `-journal` 与 UTF-16、读后一致性校验）替代 C 转译 SQLite 依赖，执行器体积缩减约 32%（约 12 MB → 8 MB），平台安装包降至约 3.8–4.3 MB。
- 将发布版本号与 Go 编译链接参数解耦（改为动态读取同级 `runtime.json`／`manifest.json`），使纯 Skill／模型配置更新时 `executorSha256` 真正不变，`update` 仅下载约 794 KB 的 `skills.zip`。
- 前台等待窗口统一收敛至 90 秒并干净捕获 `SIGINT`／`SIGTERM`，同时按总时长保留默认自动续等预算（图片 3 窗口≈4.5 分钟；视频与异步音频 7 窗口≈10.5 分钟、每窗口 4 次查询；显式 `wait_until_complete=true` 最高 10 窗口），CLI `delivered` 强制显式传入 `--method <attached|rendered_inline|path_presented>`，回执输出可执行 `next_command`。
- 新增统一宿主连接兜底契约与本地终端凭证管理（`references/unified-connection-contract.md`）：优先读取宿主自身当前生效配置（手改配置、CC Switch 与 Switch 常规模式始终优先、绝不被旧统一文件覆盖），无原生配置／适配器时回退读取 `~/.puretokens/connections/<host>.json`（Windows 为 `%LOCALAPPDATA%\puretokens\connections\<host>.json`），并支持用户在本机终端通过 `puretokens-api auth set|clear|status --host <host>`（仅 stdin、强制 `0600`）手动创建、查询或清理。注：Skill 1.0.7 执行器已具备读取与本地手动管理能力；当前 Switch 客户端仍保持写入各宿主原生配置及 Claude Desktop 的 `puretokens-skills-connection.json`，Switch 自动写入该统一连接文件将于后续 Switch 版本跟进。聚焦五个主力客户端（`codex`、`claude-desktop`、`deepseek-harness`、`zcode`、`opencode`）并新增 `npm run smoke:host` 无头真机冒烟脚本。

## 1.0.6 - 2026-11-17

- 修复明确请求的 GPT 2.6 SVG 内嵌 PNG／JPEG 被误拒绝的问题；取回和本地恢复均保留原始字节，继续校验真实类型、完整解码、像素预算及 XML／CSS 安全边界。不将此修复当作其他图片下载停滞的根因。
- 同步公开目录中的 `dola-seedream-5.5` 与 `gemini-3.1-flash-image`，保留各自编辑路由和 URL／本地参考图限制；默认仍为 `gpt-image-2.6` 与 `MiniMax-H3`。
- 单列 `seedance-2.5-flash` 已审查参数适配：4–30 整数秒、480p／720p、明确画幅及首尾帧／参考素材传输；不继承标准 2.5 的音频开关和高分辨率。安装该参数文件不代表账户已开通或公开目录已开放该模型。

- 已完成图片取回失败时增加同任务临时下载链接兜底：仅请求一次10分钟有效的官方 API 域名链接，不自动访问、不修改原任务记录、不冒充附件交付；依赖配套网关接口。不重新生成、不自动重试、不增加运行环境，不扩展音视频。

- 根据真实文件字节修正本地 PNG／JPEG／WebP 图生图 multipart 类型声明，保留原参考图、蒙版和顺序。
- 修复 TRAE 在连接未变时因显示名称或生成偏好变化误拦截；保留账户回执、端点、认证、Key 和事务校验。Oh My Pi 放行已审查的模型／工具偏好、仍包含默认连接的过滤设置及无关 dotenv 赋值；路径、profile、凭据覆盖和畸形文件仍停止，不导入环境值、不改宿主配置。
- Windows Claude Desktop 第三方连接改读与 Switch 一致的 Local AppData，支持系统重定向目录，不读取旧 Roaming 副本，也不在目录缺失时回退；其他桌面客户端路径不变。
- 简化 Claude Desktop 映射凭据交接：v2 取消配置指纹和固定配置 ID，仅用现有本地连接 token 确认专用 Key 的归属。格式、自定义配置 ID、模型及显示偏好不再影响同一连接，并发读取也只核对有效连接。保留有效 v1 兼容、私有文件保护和任务身份，不放行旧绑定不匹配。Switch 通过 Apply 自动维护记录，用户无需处理指纹；先发布兼容执行器再配套写入端，不改服务端、不增加运行环境。

## 1.0.5 - 2026-11-15

- 媒体取回回执新增脱敏下载进度：已收字节、已知时的预期长度、首字节与最近进展耗时、正常读取结束及本地文件校验结果。该诊断块不含地址、凭据、媒体内容或本地路径。
- 明确反复取回失败时保留原任务并提交已有脱敏证据，不再反复要求继续。生成、下载超时及自动重试规则不变；本地文件校验通过不等于客户端附件已交付。

## 1.0.4 - 2026-11-10

- 图片生成和编辑请求会真正发送所选模型声明的默认尺寸，不再只在校验中使用默认值。GPT 2.6 未指定时补齐 `1K` 和 `1:1`；用户明确指定的尺寸及各模型的尺寸规则优先。
- 新回执与任务记录保留实际使用的安全尺寸参数，不改变已有任务恢复、模型选择、质量、数量或重试行为，不增加用户运行环境和前置请求。

## 1.0.3 - 2026-11-08

- 修正安装内宿主说明：六个新增 CLI、Oh My Pi、MiniMax Code CLI 和有条件的 Claude Desktop 映射连接已随 1.0.0 分发，不再误写成仅源码支持；同步所有自包含 Skill，不改变连接校验或宣称实机验收通过。
- 纳入 1.0.2 之后的轻量安装／媒体指引、同次调用已验证下载元数据及路由复用；保留完整校验、失败边界和同任务恢复。
- 增加已审查的 Voyage float 向量参数、Wan 原生公网 file/link 输入并同步媒体选型目录；默认模型和历史任务恢复保持不变。

## 1.0.2 - 2026-11-08

- 官方发布下载返回 502／503／504 时，允许一次同版本 GitHub 官方匿名资产 API 下载；保留完整校验、旧文件保护和有界失败处理，不要求 Token 或新增运行环境。
- 首次安装指引和匿名发布检查采用经过校验的官方 API 资产；权限、TLS、超时、限流及完整性失败仍停止。

## 1.0.1 - 2026-11-08

- 模型目录回执只展示已审查的公开结构，保留现有模型参数；目录同步及 profile 发布遇到未审查元数据时停止。实际 API 参数校验和已有任务恢复保持不变。
- 精简公开验收记录并增加隐私回归检查。

## 1.0.0 - 2026-11-08

- 发布 1.0 版本，保持固定 API、凭据隔离和已有任务恢复契约；修正 Windows 测试夹具的所有者与 ACL，并完整读取及关闭附件请求体，避免平台测试泄漏文件句柄。
- 六个平台发布包均包含 MIT 许可证，并核验其原始内容与版本来源。

- 精简安装及特殊媒体入口；同版核验后复用当前宿主加载提示与一个示例，不下载、不写入、不重复 init。拆分元数据／安装包超时，报告脱敏下载阶段并限制 curl 无进展等待。新增新请求的受控参数错误，仅允许一次保持用户意图的拼装修正；已有／未知任务仍停止。向量／重排可在已获准目录选择新文件名，减少追问；保持原生附件及视频／尾帧独立索引，不新增用户依赖或自动计费重试。

- 将安装后的全客户端长说明拆为短索引、按宿主执行与交付说明，通用原生交付协议每个 Skill 仅保留一份。保持共享目录不绑定单一客户端、一个平台执行器及当前宿主凭据隔离；增加生成文件／链接／过期宿主检查与共享目录同版快返、升级、本地定制保护回归。不安装其他客户端、不迁移独立目录、不增加运行依赖。

- 新增 Qwen Code、CodeBuddy Code、Copilot CLI、Factory Droid、MiMo Coder 安装与凭据适配，以及限定本地 Codex 引擎的 Paseo 适配。只读同宿主连接，拒绝多 Key 与覆盖歧义，保留无关偏好并复用既有专用 API。同步宿主契约与 macOS／Windows 合成 writer 夹具。Antigravity CLI 暂不支持。

- 图片默认改为精确 `gpt-image-2.6`，向量默认设为 `qwen3.7-text-embedding`；保留用户明确选择、已有任务身份及视频默认 `MiniMax-H3`，请求中仍须显式写入模型 ID。
- 在取回和恢复中保持用户指定的图片格式，包括原始 GIF 字节和附件；格式不符时停止且不重提，允许用户明确选择新目录取回同任务同索引，不覆盖旧文件。
- 补齐 GPT 2.6 公网原图与单个本地 PNG 蒙版的 JSON 编辑，覆盖安装 profile 缺失路径。
- 新增 GPT 2.6 安全静态 SVG 原文件交付、Super Vega Pro 视频与尾帧独立恢复，以及六个精确 Kling 型号的 contents/settings/options 严格校验。只复用已有主体／音色 ID，不包含资源创建、音色克隆或实时语音；音频翻译待精确模型协议确认后再开放。

- 同步当前图片／视频模型及参数限制，补齐 Kling 已审核平面参数入口；退役 Kling ID 移出新任务选项，不影响历史任务取回。
- 本地图片及首尾帧按原角色在内存中编码至现有 JSON 接口；新增 Gemini 配音／Lyria 音乐独立异步任务，复用原任务恢复并校验 WAV／MP3 交付，不自动重复提交。

- 新增 Claude Desktop 映射模式适配：使用 Switch 既有应用配置写入的同宿主连接，绑定当前 profile 与任务连接标识；更换连接后保留原任务、不重提。无需额外弹窗，不借其他客户端 Key、不新增凭据交换或媒体代理。

- 为同任务媒体取回增加 90 秒响应头等待和 30 秒无字节读取上限，保留 10 分钟总传输预算；修正读取文件头时的超时误报，拆分响应等待与正文计时，明确下载失败后停止自动重试。不增加生成请求、凭据或传输方式。

- 对齐 MiniMax 安装器与执行器的目录空白处理，CLI 旧目录尚待迁移时不抢先创建默认目录；补齐新增宿主向量／重排的专用调用夹具并检查音频、Jev 和向量／重排输出。
- 补齐 Oh My Pi 命名 profile、受限配置目录及明确 YAML 覆盖文件的兼容，对齐安装器、doctor 与凭据选择；增加 profile 隔离、禁止回退和专用路由夹具，阻止未确认的项目 dotenv 选择。
- 新增 Oh My Pi 和 MiniMax Code CLI 默认本地会话适配、独立安装入口与严格覆盖拒绝。
- 兼容 DSH 严格旧版扁平凭证引用文件，不迁移、不使用环境凭证兜底。
- 同步线上 Wan 3.0 视频画幅限制，保留当前图片、视频默认模型。
- 缺少新同宿主连接记录的 Claude 旧映射配置，以及 Antigravity 进程内凭证，继续在本地明确停止；不误导为安装失败，不借其他宿主连接。

## 0.19.8 - 2026-10-24

- 同步线上 Kling V3/Turbo 和 Super Vega 的专用媒体声明，保留已审核参数限制及当前默认模型。
- 更新 Switch 客户端的安装与连接说明，覆盖 Claude Desktop、Grok Build 的配置变化，并明确 DeepSeek Bot 与已支持 Harness 客户端的区别。
- 按用户要求分别交付不同图片，每项独立生成、记录和附加；中断后保留已交付项，不用拼图代替，也不重复已完成的图片。
- 区分获取现有图标与付费生成；用户只要一张合成图时，不擅自拆成多个任务。

## 0.19.6 - 2026-10-21

- 新增 TRAE 安装及 Switch 已保存连接的只读适配，客户端版本或连接有歧义时安全停止。
- 对齐 ChatGPT 展示名称，沿用已有 Codex 宿主标识和配置路径。
- 按线上目录更新模型选择，视频默认改为精确 ID `MiniMax-H3`，将 `minimax_h3` 和 `seedance2.0` 移出新任务选项，不改写已有任务。
- 新增 11 个经审核的 Kling、Vidu、MiniMax-H3 和 Super Vega 视频模型配置，保留精确模型 ID，提交前校验参考素材组合和参数。
- 新增九款 ElevenLabs 模型的专用音频适配，覆盖配音、转录、音效、同步音乐和变声，保留 StepFun 异步音乐流程。

## 0.19.5 - 2026-10-18

- 新增文本向量和重排 Skill，分别将向量保存为 JSONL、相关性排序保存为 JSON。
- 一次安装全部十个 Skill，安装完成提示包含新增能力。
- 新增两款 Wan 3.0 视频模型和 Grok 生成画幅 `21:9`／`5:2`，保持当前图片和视频默认模型。
- 将 `grok-imagine-image-2.0` 移出新任务的模型选项，保留已有任务的恢复和交付。
- 修正 Grok 视频编辑选项，不支持的模型和参数会在提交前停止。
- 更新客户端兼容说明及 Switch 专用模型配置引导。

## 0.19.4 - 2026-10-15

- 保持安装提示词简短，由安装工程处理客户端／平台选择、校验、初始化及结果说明。
- 识别受支持的原生客户端启动进程，不读取配置；沿用已确认客户端，宿主有歧义时仅确认一次。
- 脱敏报告下载和写入失败，分别说明文件安装与连接验证结果。
- 修正 Windows 事务计划解析，兼容 Windows PowerShell 5.1 和 PowerShell 7 的中断恢复。
- 隔离 OpenCode 测试目录，并补充旧版 JSON 数组行为的离线回归。

## 0.19.3 - 2026-10-15

- 有界宿主识别增加原生 Grok Build、Qoder CLI 启动器；沿用已明确的客户端，有歧义时只确认一次。
- 下载目录、安装目录、暂存复制及替换失败统一输出脱敏阶段、安装状态和下一步，明确区分已验证恢复与未知文件状态。
- 同步已完成后，init 启动、超时或输出捕获失败只报告连接未验证；身份与凭据证据同时通过才报告验证成功。
- 保持安装提示词简短，同步安装说明、契约及 Shell／PowerShell 离线回归覆盖。

## 0.19.2 - 2026-10-15

- 可复制安装提示词压缩至三行，只包含安装目标、官方稳定入口和安装操作；客户端／系统选择、校验、初始化及失败引导由安装器和已安装说明承担。
- Octop 缺少工作区目标时，在下载发布资源或写入安装前提示确认，保留已明确的客户端和目录。

## 0.19.1 - 2026-10-15

- 压缩中英文安装提示词，直接下载官方稳定 fetch，不先读取 README。
- fetch 最多检查八层直接启动进程的名称和父 PID，明确的原生 Codex／OpenCode 启动器可自动识别；未知解释器或编辑器在下载发布资源、写入安装前停止，只确认缺失客户端。
- 保留显式宿主、自定义目标、平台校验、安全升级，以及独立的连接验证结果。
- 使用新分发版本，不覆盖 0.19.0。

## 0.19.0 - 2026-10-14

- 恢复 `puretokensx/puretokens-skill` 的稳定版安装与更新下载，支持从旧仓库安装升级，提供经过校验的 macOS、Windows 和 Linux 安装包。
- 增加本地安装检查和用户明确要求后的修复，保留本地定制及未知文件。
- 图片、视频遇到适合更换模型的失败时，依据当前连接推荐兼容模型，新建计费任务前征得同意。
- 按精确模型查询线上分组，使用 Switch 实际名称，并引导保留已有分组。
- 跨会话保留终态失败原因，支持再次交付原任务结果，有可验证的本地文件时直接复用。
- 产品介绍和入门问题读取本地帮助，明确区分当前连接验证与公开 API 身份检查。
- 提供各客户端的加载步骤、简短示例，以及更明确的图片、视频、配音和音乐交付指引。
- 按当前公开目录同步 29 个图片、视频模型，更新 GPT Image 限制和 H3 参数，支持对允许生成 8 张图片的模型逐张交付并恢复原任务。

## 0.18.9（迁移草稿）- 2026-10-12

- 将官方安装和更新入口准备迁移至 `puretokensx/puretokens-skill`，保留校验和验证及固定版本下载。

## 0.18.8 - 2026-10-04

- 在完整安装提示词中提前说明命令执行、HTTPS 下载及目录权限要求；保留一句话安装入口，不默认要求完全访问。
- 区分 Windows 网络权限拒绝、HTTPS 安全上下文不可用、普通 TLS 错误与 HTTP 拒绝，输出脱敏的失败阶段和下一步，不泄露异常详情或自动重试。
- 用户明确继续且当前授权有效后才恢复安装；文件已同步但连接验证失败时，只继续 init，不重新安装；同步状态未知时仍先诊断。
- 同步安装说明、更新 Skill 场景及回归测试，覆盖旧文件保护和独立继续连接验证。

## 0.18.7 - 2026-10-04

- 同步 29 个图片／视频模型及 GPT Image 参数；默认图片模型设为 `gpt-image-2.5-flare`，默认视频模型设为 `minimax_h3`，用户指定模型保持优先。
- 增加官方 DeepSeek Harness Desktop、MiniMax Code Desktop 的安装与连接适配，明确本地会话和自定义目录的使用范围。
- 修复 VS Code 读取 Switch 多模型配置：同一受支持连接共用一把 Key 时可正常解析；连接冲突时明确报错。
- 修正 H3 首尾帧请求，使用 `image_to_video` 并保留两个参考帧。
- 增加 `puretokens-audio` 的配音、录音转写、声音及异步音乐指令，以及 `puretokens-evaluate` 的 Jev Choice／Score／Noul 文本评估指令。
- 优化图片／视频意图判断、参数指引和组合流程，保留原始提示词、歌词及附件字节。
- 改进任务响应诊断、原任务恢复及本地产物重交；提交结果未知时不会自动重复提交。
- 完善中英文安装指引，统一同步八个 Skill 和一个平台原生执行器，无需额外安装用户运行环境。
- 增加默认关闭的匿名运营完成回执，不携带账户、配置或内容数据。
- 扩展客户端连接、模型权限、附件处理、任务恢复和专用接口的自动化验证。

## 0.18.6 - 2026-09-19

- 修复包含模型名小数点和历史输出后缀的公共任务编号被误拒绝的问题。提交、状态／等待／下载、任务记录和支持摘要使用一致的有界规则，不改写编号，继续拒绝路径、URL、编码输入及控制字符。
- 将流程测试中的通用编号替换为网关实际格式的图片／视频编号，补充共享边界样例和原生回执／Schema 往返检查；先在旧代码上复现“未取得有效任务编号”，再验证修复。
- 同步 Web 项目的任务编号契约并重建六个平台执行器。不修改网关路由或凭据，不自动重试结果未知的提交；本修复无法找回旧执行器已经丢弃的编号。
- 维护者已在离线回归和构建检查通过、真实媒体验收仍待完成的情况下批准发布 0.18.6 稳定版。本次记录独立的版本发布例外，150 项客户端／系统检查仍保留为待完成，不沿用 0.18.5 的授权。

## 0.18.5 - 2026-09-18

- 按公开目录更新 `gpt-image-2`、`gpt-image-2.5`、`gpt-image-2(Sub)`，移除 Flare/Sunburst 条目；校验 1K、十种比例、单张输出、最多十张参考图、声明的质量/格式及尺寸与比例联动约束。
- 精确模型 ID 的括号后缀贯通查询、profile、提交、回执和任务记录，同时阻止非法路径；继续使用网关提供的异步任务契约。
- 增加 Hermes、EvoX、VS Code、Octop 注册、受限配置读取适配、安装路径与隔离测试。Octop 必须显式指定本地工作区 Skill 目录，SQLite 读取器编译进执行器，无新增用户运行环境。
- Hermes 凭据池/覆盖项、EvoX 选择冲突、VS Code 多匹配连接、Octop 非默认存储或选择不明确时安全停止。测试夹具不等于真实客户端验收。
- 同步 Web、Switch、Skill 的职责和支持边界。维护者批准 0.18.5 一次性直接发布稳定版；150 项待完成的客户端/系统检查仍保持 pending，不代表真实客户端验收。

## 0.18.4 - 2026-09-17

- Shell 安装完成后的清理被拒绝时，单独报告清理状态，尝试释放本次锁并继续 init，不重试被拒绝的删除、不把已完成同步改报失败。
- PNG/JPEG 使用有界解码检查像素数据，拒绝空或截断 WebP 容器；保留原任务及下载证明校验。
- 模型目录筛选与提交共用参数、必需参考输入和首尾帧互斥约束。
- OpenCode 安装和诊断统一显式／XDG 目录规则，检查已声明的共享 Skill 副本，不删除重复安装。
- 统一 connection／init／doctor 意图，公共宿主说明改为单源生成，补齐多图、图片编辑、视频的离线命令轨迹测试。
- 保留 0.18.3 实机证据，不将通过状态沿用到 0.18.4。维护者批准 0.18.4 在 118 项实机摘要检查仍待完成的情况下例外发布稳定版，工程检查、可重现构建和发布包校验仍须通过；后续版本的正常验收门禁不变。

## 0.18.3 - 2026-09-16

- 按当前目录更新 Image 2.5 Flare 和 Sunburst：生成与编辑支持 `3:1`、`1:3`，拒绝已移除的 `4:5`、`5:4`，不自动转换比例。
- 刷新 23 个模型的目录，保留 Image 2 和全部视频参数，包括已审查的 Seedance 首尾帧操作。
- 执行器回执新增允许列表支持摘要，包含本次调用诊断及已校验的网关请求 ID；不新增请求、配置读取、自动导出或任务记录持久化。
- 精简图片／视频入口，恢复细节按需读取，补充实用示例和按现象排障说明；保留宿主绑定、提交一次和原生附件交付边界。
- 同步供应商同步生图及兼容请求 ID 的双仓库归属契约；仅更新 Skill 不会部署网关修改。

## 0.18.2 - 2026-09-12

- 修复 OpenCode 未配置默认聊天模型时拒绝有效已保存服务的问题；仅在默认值缺省时验证唯一已启用的匹配服务，明确选择失败不回退其他连接。
- 支持有界 JSONC 合并、已声明的 XDG／项目／系统管理配置及 OpenCode 原生 API Key 存储；歧义、不支持的插件、动态认证和无效覆盖值均安全停止，不修改用户配置。
- 区分已保存服务验证与当前聊天身份，重建所有平台执行器；0.18.1 实机验收留作历史，不将旧版通过状态沿用到新候选版。

## 0.18.1 - 2026-09-12

- 默认安装改为固定已验证稳定发布清单，只下载当前系统／架构的平台包；缺包不再回退 main 或整库源码，维护者显式本地源码同步保留。
- 同版安装／更新核验执行器及全部受管清单后直接返回，不下载包、不写入、不 init；缺失或改动文件停止，不自动修复。
- 安装后 init 的两次只读请求共用 20 秒总预算；连接验证失败不回滚已完成的文件同步。
- 平台包只包含当前系统脚本；显式发布前核验全部六个平台包和实际上传的草稿资源。未完成实机验收时阻止稳定发布，不阻止本地开发检查。

- 补齐 Pi 注册、媒体入口说明与安装生命周期测试；按实际认证优先级解析已验证端点对应的内联认证，不支持的引用和更高优先级认证不再静默回退。
- 已全部交付的任务恢复后直接结束。跨 Windows/POSIX 系统保留任务身份；实际交付仍要求本机绝对路径及字节证明，只通过显式输出目录重新下载原任务。
- Windows 按系统架构选执行器，覆盖 64 位系统中的 32 位 PowerShell。统一 Pi 目录规则，增加中文、空格路径及非法目录无写入回归。
- 发布门禁要求同一分发版本内容不可变，工程门禁不再复用 Go 测试缓存。真实安装、API 可用与完整媒体交付继续分级验收，夹具不替代实机证据。

## 0.18.0 — 2026-09-07

- 重新采集官方媒体目录至23个模型，新增 grok-imagine、grok-imagine-1、grok-video-1.5；保留单独来源且已确认的 Nano Banana 画幅及 Seedance 首尾帧补充资料。

- 删除旧 Node 安装／卸载命令、历史迁移 ZIP、退役 Skill／运行时清理及内嵌历史快照；统一原生安装入口，保留当前受管更新的完整性保护。

- 按产品要求取消所有安装中的 Codex 旧插件检查与迁移；同步 Skill 后执行当前宿主 init 并汇报结果。

- 修复其他宿主安装到共享目录时误触发 Codex 插件迁移；安装回执标明当前宿主并保留 init 结果，明确 Qoder 使用原生安装流程而非直接复制旧载荷。

- 将宿主专属排查移至按需说明，清理维护记录中的旧状态；适配器契约校验复用宿主矩阵，未知宿主在目录解析前拒绝，多个适配器共享严格 JSON 解析。

- 新增 Kimi Code 与 Qoder 本地宿主安装、固定 API 凭据适配、诊断及隔离测试；真实 API 与附件交付仍待实机验收。

- 图片首次默认查询提前至 5 秒，保留 120 秒窗口；下载时计算文件摘要，减少额外读取。完成记录可本地验证并重交附件，对账记录仍单独查询原任务。

- 精简媒体主指令，按需读取错误说明，精确模型直接读取 profile。正常等待窗口结束改为进行中回执，允许一次有界前台续等，记录保留预算并返回下一步动作；区分无效媒体与文件超限。

- 补齐 Image 2.5 flare／sunburst 最多 6 张参考图编辑，以及三款 Nano Banana 的 4:5／5:4 宽高比；lite 仍限 1K。

- 按已确认的 Web 模型资料新增 Image 2.5 flare／sunburst、质量档位记录和 Seedance 首尾帧操作，禁止首尾帧混用其他参考媒体；保留原 gpt-image-2 参数，线上权限仍以 API 为准。

- Windows 安装器调用执行器时不再创建额外控制台窗口，捕获 UTF-8 输出并保留退出码检查，不引入 shell 或提权。

- Windows 暂存清理被宿主拒绝时保留已完成安装并继续独立连接验证；成功前验证管理清单，修正 WorkBuddy 适配失败时的误导提示。

- 官网引导限定为模型仍可回复时的三类需求：额度／余额不足、主动查询消费明细、额度范围差异；仅入口与范围说明不发起 API 请求，不新增 Key 管理或渠道状态跳转。

- 额度与余额不足统一引导用户前往官网钱包充值页面；额度不足仍提醒检查 Key 限额。

- 六个 Skill 与执行器补齐额度、认证、权限、限流、参数、服务和交付错误的下一步引导；保留原任务与未知提交边界，保护余额／公开身份检查特例，不再把模型缺失直接归因于 Key 分组。

- 对齐续接、下载完整性和固定提交目录选择契约；明确有／无记录流程、旧文件冲突及宿主路由，统一失败回执必填字段并补防漂移检查。

- Harden attachment streaming against changed/truncated input; verify recorded download digests before reuse and delivery.
- Validate model parameters before persisting task records and restrict safe string projections.
- Always use the pinned installer for host directory selection, including new hosts beside old installers.
- Bind executors to source/build inputs and require reproducible six-platform release verification; add native artifact smoke tests.
- Add Linux host acceptance slots and distinguish summary counts from detailed evidence.

- Add ZCode local host installation, update, unique enabled connection adapter and diagnostics; real-host acceptance remains pending.

- 六个 Skill、原生安装更新和诊断新增 Claude Desktop、DSH Desktop。Claude Desktop 使用当前选中的第三方网关配置；DSH 使用所选 Harness 模型和版本化凭据引用，不回退到其他宿主或环境变量 Key。
- 原生执行器内置有边界的 YAML 解析，新增凭据回归和 macOS／Windows 安装路径夹具，用户无需额外安装运行环境。
- 明确本地执行限制、共享目录与覆盖优先级；两个客户端真实 API 和附件交付仍待验收。本候选包含下列尚未发布的 0.17.1 修复。

## 0.17.1 — 2026-09-06

- 图片任务接受回执后先等待 20 秒，再每隔 3 秒查询，最多 40 次、每个等待窗口 120 秒。复用现有 retry_not_before 字段，工具交接和续接只等待剩余时间，旧记录无需迁移。API Retry-After 优先，不把本地等待说成服务端返回值；视频轮询与单次提交规则不变。
- 首次查询余额前按现有 CC Switch 规则补齐缺失的 `sk-` 前缀，修复裸 Key 能生图但被余额入口拒绝的问题；仅在请求内存中处理，不修改配置、截断后缀或改变其他 API 认证。
- 余额错误回执同时隐藏原始与补齐后的凭据，区分余额认证拒绝与公开换算信息失败；不再把余额单独返回 401／403 认定为可用的生图连接或 Key 无效。
- 补充裸 Key／带前缀 Key、不重试、不影响生图认证及 JSON 转义凭据回显测试，重建六个平台执行器与迁移包。
- 更新前核对完整受管文件清单及旧版迁移清单；不再仅凭同名覆盖目录，发现新增／修改文件或符号链接时停止。中断恢复遇到改动保留原目录和备份。
- 增加有边界的 GIF 帧数据和 WebM 容器／轨道／块检查，拒绝仅文件头或截断输出，坏文件不进入保存和复用成功流程。
- 错误文字改用受控公开分类，仅保留 API 实际返回的已知公开码；用户明确续接对账记录时只查询一次同任务状态。
- 修复受管来源信息辅助函数，补充回归、模糊测试及 Windows 文件保护夹具；真实宿主验收增加独立证据校验，不能用本地测试冒充通过。

## 0.17.0 — 2026-09-05

- 修复余额查询：使用现有 CC Switch API Key 用量接口和公开 USD 换算信息，简洁显示实际钱包余额或当前 Key 额度，不包含订阅额度。拒绝把旧“不限额”占位值或缺失换算信息当作金额，不需要浏览器登录，也不增加媒体生成前置查询。
- 修复继续任务时数量、参数、原始操作和任务 ID 丢失的问题；跨命令保留 Retry-After 等待要求，不自动重提生成任务。
- 新增显式任务记录、同任务恢复和宿主交付确认；记录不保存提示词、参考媒体或凭据。
- 新增按需诊断、参数预检查和按声明能力筛选模型；普通生成仍只使用已安装的选中模型 profile，缺少请求所需声明时最多刷新一次。
- 为媒体下载提供独立且有上限的等待窗口，以及可操作的本地失败提示；修复 JSON 转义后的凭据脱敏和本地参考地址校验。
- 新增轻量更新检查、固定源码提交下载，以及已发布匹配资源时的校验平台包选择；处理 Gemini 目录优先级和 Windows PowerShell UTF-8。
- 统一安装后的示例、公开契约和响应 schema；保留旧版本迁移入口，并继续区分自动化测试与真实宿主验收。

## 0.16.0 — 2026-09-05

- 修复 Codex TOML 布尔值等合法配置解析，支持明确声明的配置目录、profile 和凭据来源。
- 拆分 submit/status/wait/content：提交立即回传 task_id，失败保留任务，禁止重定向重复 POST，网络与等待统一截止时间。
- 执行器按模型 profile 校验参数、数量、参考图 transport 和附件操作；修复 JSON 公网参考图被拒绝及 multipart 字符串转义。
- 校验媒体签名和容器边界，清理失败下载；保护并发创建的输出文件，支持不具备硬链接能力的输出目录，区分下载与宿主交付。
- 统一旧 CLI 到平台安装器，加入并发锁、回滚和中断恢复；全新 Codex 安装不再强制依赖插件 CLI。
- init 分开验证公开身份和凭据认证；余额改用现有 bearer 计费接口，明确不推断币种或账户范围。
- 增加真实行为回归和宿主验收状态，收紧过度的“已验证”表述；精简媒体 Skill 并提供跨平台命令示例。

## 0.15.2 — 2026-09-05

- 将 `init` 失败改为可执行的脱敏提示。执行器和 macOS/Linux、Windows 安装器现在会区分：当前连接解析失败、缺少凭据、WorkBuddy 凭据歧义、网络失败、API 拒绝身份检查及返回的 HTTP 状态、响应无法读取和 API 身份不匹配。非计费的 `init` 检查失败不会影响 Skill 已安装成功。

## 0.15.1 — 2026-09-05

- 修正凭据解析：Claude Code、Codex、WorkBuddy、Gemini CLI、Grok Build 和 OpenCode 均从 Pure Tokens Switch 写入的、当前生效且有明确字段契约的连接记录中取 Key。Codex 改为读取 `config.toml` 中当前 provider 的 token，不再读取 `auth.json`；不依赖 provider 标签。每个适配器先验证记录指向 Pure Tokens，再只在内存中保留一把 Key 用于固定请求。Trae 仍是手工配置例外，因为 Switch 刻意不写入或读取其受管凭据记录。

## 0.15.0 — 2026-09-04

- 新增随 Skill 安装的、经过 SHA-256 校验的单次原生 API 执行器。用户不需要安装 Node、npm、Python、Go、MCP、代理、sidecar 或后台服务即可执行媒体、余额、连接和模型请求。
- Images 和 Videos 现在统一调用受管执行器访问固定 Pure Tokens API，支持已声明的 multipart 附件、有边界的同任务轮询和原生媒体字节交付。每次计费提交最多发送一次；结果不确定时绝不自动创建替代任务。
- 重建平台安装器和迁移归档，使执行器与六个 Skill 一起同步。Claude Code、Codex、WorkBuddy、Gemini CLI、Grok Build 和 OpenCode 均已有已验证的凭据适配器；Trae 仍是手工配置例外，因为 Switch 不会为它写入受管凭据记录。
- 增加 multipart 流式传输、按媒体类型的附件大小限制、响应大小检查、reconciliation 处理、同任务继续查询测试、非媒体内容拒绝测试及全平台二进制校验。
- 新增明确的 `init` 指令。安装和更新完成后会自动执行一次安全的固定 API 身份检查，并输出带版本的使用须知，包含生图、生视频、模型、余额、参考媒体和更新示例。

## 0.14.3 — 2026-09-04

- 修正直连执行契约：Image、Video、Models、Connection 和 Balance 必须私密地在内存中解析当前匹配连接的一把凭据，并通过宿主终端或原生 HTTPS 能力直接请求固定 API；不得因为没有单独的“已认证媒体接口”就在请求前拒绝。
- 明确默认 `gpt-image-2` 的图片编辑路径：当前用户附件直接用已声明的 `image` 字段，以 multipart 提交到 `POST /v1/images/edits`，不再输出虚构的“没有编辑接口”校验提示。
- 恢复已发布 0.13.x 更新器硬编码请求的旧版升级归档，使旧安装可以升级到本版本。该归档只包含供旧更新器静态校验的不可执行兼容标记；当前安装不会使用或依赖 Node 媒体运行器。

## 0.14.2 — 2026-09-04

- 将 Images、Videos、Models、Connection 和 Balance 的固定宿主原生 API 路径收紧为唯一执行路径：明确禁止 Computer Use、浏览器或桌面 UI 自动化、打开 Pure Tokens Switch/Desktop，以及回退调用其他生图或生视频 Skill。
- 为缺少宿主原生 API 执行器增加契约和场景校验：在任何请求前以本地 validation 失败停止，不再搜索可见生成界面或请求 Computer Use 权限。
- 当前宿主使用 Pure Tokens 连接时，将 `puretokens-image` 和 `puretokens-video` 声明为普通图片、视频请求的第一选择，优先于通用 `imagegen`、Imagen 或视频 Skill；契约也明确了宿主侧元数据边界：若宿主忽略已安装 Skill 优先级，Skill 本身无法在运行时强制改变宿主选择。

## 0.14.1 — 2026-09-04

- 降低普通媒体请求的上下文负担：生图和生视频先读取紧凑模型索引，再只读取被选中模型的 profile；完整异常场景只在命中对应特殊路径时读取。
- 将单个大模型选择文件替换为生成的逐模型 profile，同时继续保持一个受控基础模型目录和发布新鲜度校验。
- 使用当前仅源码安装器和 Skill 重新构建一次性旧版迁移归档；其中不再包含 Node 运行器、直连 API 执行器或已废弃的单体模型选择文件。

## 0.14.0 — 2026-09-04

- 将所有受支持宿主的直连路径从自定义 Node 运行器切换为宿主原生的认证 HTTPS/API 能力。图片、视频、模型、连接和余额均固定请求 `https://api.puretokensx.com`，不使用 MCP、代理、sidecar 或本地执行器。
- 明确第三方 CC Switch 和用户手动配置宿主的连接契约：仅可为固定请求在内存中使用当前匹配凭据；Skill 不检查 provider 标签，也不暴露连接配置。
- 更新安装和升级流程：不再安装 API 运行器；只有精确识别为旧官方 Node 运行器时才删除。同步更新用户文档、契约、场景和校验。

## 0.13.26 — 2026-09-04

- 移除自定义临时安装载荷 ZIP 及其下载链路。安装和更新现在先获取本仓库 `main` 的最新官方本地检出，再从该检出运行仅负责同步的原生脚本；脚本自身不再下载任何内容。仅保留一个未在用户安装说明中链接的旧版迁移归档，用于已发布的 0.13.25 更新器：它的升级路径已硬编码为这个文件，否则会无法完成迁移。

## 0.13.25 — 2026-09-04

- 修复 Codex 等受管宿主在真正发出 Images/Videos API 请求前可能卡住的问题：所有受管运行器 POST 统一只接受有界、规范的 Base64 请求体参数；标准输入请求体会立即被拒绝，不再等待宿主可能永远不关闭的 EOF。
- 增加运行器 90 秒总期限以及脱敏的结构化 JSON 失败回执和执行阶段。Skill 现在能区分“本地校验阶段未提交”和“提交是否被接受未知”，且不会重复创建付费任务。
- 明确运行器启动前被宿主策略拦截的处理：它是本地 `validation` 失败，不会产生 API 请求、任务 ID、HTTP 响应或计费结论。图片和视频 Skill 只会引导用户在可批准外部网络执行的会话中重试。

## 0.13.24 — 2026-09-03

- 修复旧 Codex 插件迁移漏洞：安装器现在按已列出的精确 `puretokens-media` 插件 selector 卸载，并再次列出验证其已不存在；无法证明移除成功时停止且不输出同步成功回执。确认移除后明确要求完全重启 Codex，因为已打开对话会保留已加载的旧 Skill 指令。

## 0.13.23 — 2026-09-03

- 将 Agent 安装提示收敛为仓库地址；所有引导细节移入一次下载的官方安装包。原生安装器现在接收宿主 ID，自行推导标准 Skill 目录、校验解压安装包并同步，不再第二次下载安装包。

## 0.13.22 — 2026-09-03

- 将 Agent 安装引导改为“单次下载紧凑载荷”：解压后的最新原生安装器显式接收已校验源目录，不再先下载 runtime 安装器、再第二次下载载荷。

## 0.13.21 — 2026-09-03

- 将可复制的 Agent 安装提示明确为：更新时先从本仓库 `main/runtime` 引导下载最新平台安装器，不得让已安装的旧更新器直接运行，解决旧更新器无法自我更新的循环。

## 0.13.20 — 2026-09-03

- 提升短宿主命令窗口中的原生 Skill 更新可靠性：紧凑载荷先通过 GitHub 官方 API raw-content endpoint 尝试 20 秒；仅当该路径失败时，才通过 GitHub raw-content 路径再尝试一次、最多 20 秒。每次更新还会先引导下载最新平台安装器，避免旧安装器持续使用过期网络路径。静态载荷校验成功前，绝不使用第三方镜像、反复重试来源或开始同步目标目录。

## 0.13.19 — 2026-09-03

- 收紧直连凭据绑定：运行器只会在宿主已记录的配置明确指向固定 Pure Tokens endpoint 时使用该 Key；绝不会将本地、客户端受管或其他连接的 Key 发送给 Pure Tokens API。配置 URL 仅用于确认凭据来源；余额、连接、模型、Images 和 Videos 请求仍全部使用固定公开 API URL。

## 0.13.17 — 2026-09-03

- 针对宿主命令执行窗口较短的问题优化 `puretokens-update`：原生安装器不再下载完整仓库 ZIP，而是下载不含文档和品牌资源、仍会静态校验的紧凑官方安装载荷；单次载荷下载硬性限制为 45 秒。宿主超时或中断现在只会标记为“未确认同步完成”，绝不会谎称更新成功或猜测版本。

## 0.13.16 — 2026-09-03

- 为 `puretokens-update` 增加仅限 Codex 的旧插件迁移：同步 Codex 的 `~/.agents/skills` 时，会在 Skill 同步成功后只通过官方 Codex 插件接口检查并移除精确匹配且已安装的 `puretokens-media`。如果无法检查或卸载（包括工作区受管场景），会明确提示用户到 Plugins 操作或联系管理员，绝不虚报成功。

## 0.13.15 — 2026-09-03

- `puretokens-update` 成功完成后会在安装、升级和旧 Skill 清理结果后，明确报告本次同步的官方 Skill 版本号。

## 0.13.14 — 2026-09-03

- 调整 `puretokens-update` 和两个原生安装器：当前 Skill 全部同步成功后，会删除已验证的旧受管 Skill 目录，并清理早期安装器遗留的隐藏旧版本备份，避免宿主继续发现废弃的 `puretokens_media` 指令。任何非受管的当前、旧版或隐藏备份目录仍会在预检阶段触发冲突，绝不会被删除。

## 0.13.13 — 2026-09-03

- 面向用户的 Skill 更新链路改为官方原生平台安装器：macOS/Linux 使用 Shell，Windows 使用 PowerShell。安装和升级会在同步前下载并静态校验官方 `main` 载荷，用户无需安装 Node、npm、Git、包管理器或依赖。

## 0.13.11 — 2026-09-03

- 当前请求中的本地视觉参考图现在会直接使用所选模型已声明的 multipart `image_edit` operation，同时在提示词中保留用户的参考图意图；绝不上传、转存、伪造 URL，也不会把无法传输的附件静默改成纯文生图。
- 落实图片尺寸表达约束：`width`、`height` 等成对字段必须完整；用户同时给出多种尺寸表达时，只提交资料声明优先级最高的一种。
- 明确视频 operation 的意图映射：首帧请求使用 `image_to_video` 及其声明字段（包括 Wan 的 `first_frame_image`）；已声明 `generate_audio` 时才将“带声音/静音”映射为布尔参数。仅附图片但未说明首帧或参考图角色时，会在计费前询问。

## 0.13.10 — 2026-09-03

- 已将安装载荷中的媒体 profile 与当前 Pure Tokens 基础模型目录同步。`gpt-image-2`、`seedream-5.0-pro`、`nano-banana-2`、`nano-banana-2-lite`、`nano-banana-pro` 现在均声明原生 `image_edit` operation。
- 未指定模型的当前本地图片编辑现在与普通生图一样默认使用 `gpt-image-2`。Skill 仍只会通过已声明 operation 发送附件，绝不自动切换模型。

## 0.13.9 — 2026-09-02

- 收紧无法传输的当前本地参考图：所选模型未声明兼容的原生 multipart 参考输入时，Skill 会在任何付费请求前停止，只接受用户提供该图的公网 HTTPS URL，或在新的明确请求中忽略附件并改为纯文生图。绝不查看、概括、复刻、上传、检索该图，也绝不把它静默转写为文生图提示词。
- 将已确认的原生媒体交付设为本轮硬结束边界：交付请求结果后只返回一次完成回执并结束；没有新的明确用户请求时，不检查成片、不搜索历史或工作区、不调用无关 Skill，也不创建新的媒体任务。

## 0.13.8 — 2026-09-01

- 在直连运行器中关闭 WorkBuddy 的标准输入绕过：所有 WorkBuddy `POST` 现在会在参数校验阶段拒绝 `--json-stdin` 和 `--multipart-stdin`，只接受有界 Base64 请求体参数。
- 将原生视频附件设为严格路由：已声明的图片、视频或音频 operation 必须使用其声明的 multipart 路径和字段，不能降级为只含文本的 JSON 视频请求。Seedance 2.0 Mini 的参考图视频必须使用 `reference_image_video` 并提交 1–9 个 `reference_images` multipart 文件；当前宿主会话无法提供附件字节时，Skill 会在计费前停止。

## 0.13.7 — 2026-09-01

- 修复 WorkBuddy 媒体提交在真正请求 API 前卡住的问题：其 Bash 链路现在将有界 JSON 请求体或 multipart 描述对象作为规范 Base64 参数传给运行器，不再依赖标准输入。运行器只在内存中解码，仍只请求同一固定且已认证的 API 路径。

## 0.13.6 — 2026-09-01

- 将媒体提交结果未知设为硬结束边界：已开始的 `POST` 没有可用宿主输出且没有已验证任务 ID 时，Skill 只返回一次回执并结束当前回复，不再调用工具、读状态、轮询或延长后续处理。后续没有任务 ID 的“继续”请求必须先明确确认要创建一次新的付费任务。

## 0.13.5 — 2026-09-01

- 将客户端下载页的 Agent 提示词收敛为一句可直接复制的官方仓库安装提示。
- 加固安装契约：新克隆的官方 `main` 是只读安装载荷。校验失败或克隆变脏时必须停止；绝不运行生成器、文档同步、格式化、修复命令、Git 写入或任何为让校验通过而改写源码的命令。
- 防止运行器在已开始 `POST` 后返回空、截断、格式异常或不可用输出时重复提交付费媒体任务。Skill 现在将此情形视为提交结果未知；仅继续已验证返回的任务 ID，绝不自动创建替代任务。
- 修复 WorkBuddy 按模型保存 Pure Tokens `/v1/...` 资源 URL 时无法解析凭据的问题。运行器仍只接受无 query、无 fragment 的固定 API origin，要求唯一无歧义凭据，并且只会请求固定允许的 API 路径。

## 0.13.4 — 2026-09-01

- 新增确定的模型访问分组恢复路径：允许的一次诊断后，如果当前认证目录仍未返回用户指定的精确图片或视频模型，Skill 会引导用户在 Pure Tokens 客户端配置中勾选包含该模型的分组，确保受管 Key 覆盖所选分组，执行“验证并应用”，然后新开宿主会话并明确重试。
- 除非认证 API 明确返回模型到分组的映射，Skill 不会猜测分组名称或声称模型属于某个分组。

## 0.13.3 — 2026-09-01

- 将受管固定端点凭据运行器扩展至所有具备已批准、可审计本地连接契约的受支持宿主：Claude Code、Codex、WorkBuddy、Gemini CLI、Grok Build、OpenCode。每个解析器只接受精确匹配的 Pure Tokens 配置，只在内存中为允许的固定 API 请求保留一个无歧义凭据，绝不展示、保存或索取凭据。
- 所有 API 专项 Skill、安装载荷契约、宿主矩阵和校验现在统一使用这六个受管运行器执行 API 身份检查、模型目录、余额、Images、Videos、同任务状态查询和原生媒体交付。
- 将 Trae 明确标记为唯一的手动凭据配置例外。其产品契约没有已批准的本地凭据解析器，因此 Skill 会安全停止，不会扫描或推断 Trae 用户状态。

## 0.13.2 — 2026-09-01

- 新增已验证的 WorkBuddy 受管直连运行器绑定。它只在内存中从 WorkBuddy 模型配置狭义匹配 `https://api.puretokensx.com/v1` 的模型凭据，只用于允许的固定 API 路径，绝不展示、保存或索取凭据。
- 明确宿主矩阵：七个宿主都可安装，但目前只有 Grok Build 和 WorkBuddy 已验证可执行带认证的直连媒体请求。其他宿主会安全停止，不再暗示通用 HTTP 请求会继承聊天模型凭据。
- 为已验证运行器补齐受限、按资料声明的 multipart 附件提交，并加固原生媒体交付：固定路径白名单、仅常规文件附件、附件数量和大小限制、内容类型检查、交付大小上限、禁止覆盖以及失败部分文件清理。
- 清除“Skill 不读取配置”与“受管运行器在内存中狭义绑定凭据”之间的矛盾描述。Skill 仍不会展示、比较或报告宿主配置。

## 0.13.1 — 2026-09-01

- 新增受管的 Grok Build 直连 API 运行器。它只在内存中狭义解析已配置的 Pure Tokens 模型凭据，只发送到允许的固定 Pure Tokens API 路径，绝不打印、保存或索取该凭据。
- `sync`、`install` 和 `upgrade` 现在会在专项 Skill 同级安装或原子升级受管 `.puretokens-runtime`；若存在非受管运行器冲突，会在改动任何 Skill 前停止。
- 移除“所有宿主都会向通用 HTTP 请求自动注入模型凭据”的错误假设。Grok Build 的 API 身份、模型目录、余额、Images、Videos、任务状态和媒体内容请求现在使用受管直连运行器，而不是通用 Fetch/WebFetch。

## 0.13.0 — 2026-09-01

- 六个可安装 Skill 的名称和目录统一为 Agent Skills 标准 kebab-case：`puretokens-balance`、`puretokens-connection`、`puretokens-models`、`puretokens-image`、`puretokens-video`、`puretokens-update`。
- `sync` 会先将已验证的旧受管 Skill 目录移到可恢复的隐藏备份，再安装当前目录；遇到非受管冲突时仍拒绝改动。
- 只声明并校验当前支持的七个宿主：Claude Code、Codex、WorkBuddy、Gemini CLI、Grok Build、OpenCode、Trae。每个宿主都通过其已记录的全局 Skill 目录手动安装源文件。
- 从当前产品说明中移除已废弃的交付机制和合并媒体 Skill。
- 为全部受支持宿主明确直连执行契约：使用已有运行时认证、请求固定完整 HTTPS URL、接收 JSON 任务响应、查询同一任务状态并交付原生媒体字节。图片和视频没有替代执行路径。

## 0.12.3 — 2026-08-31

- 图片和视频任务处理与公开媒体契约对齐：`reconciliation_required: true` 优先于生命周期状态，会停止常规轮询、保留同一任务 ID，绝不提交替代任务或推断退款。
- 状态查询遇到 HTTP `429` 时，会在本轮预算内遵循有效 `Retry-After`，且只继续查询同一任务；其他服务端、传输和超时读取仍是有界停止条件。
- 图片编辑按 transport 区分：公网 URL 编辑必须存在精确声明的 JSON `image_edit` operation，原生附件必须存在精确声明的 multipart operation。参考图字段本身不授权编辑，也不会静默降级。

## 0.12.2 — 2026-08-31

- 图片和视频失败回执统一包含阶段、可用时的 HTTP 状态、安全的用户提示、下一步和服务返回的限流等待时间。
- 明确禁止在失败输出中暴露原始错误体、上游标识、内部 URL、堆栈、请求数据、凭据和用户媒体。

## 0.12.1 — 2026-08-31

- 优化图片请求理解：区分文生图、视觉参考和编辑；输入图片角色不明确时先询问；生成简报时保留用户已声明的意图。
- 明确 `n` 只表示同一简报的变体。多个不同资产不会被静默塞入 `n`、丢弃或拆成多笔付费任务。

## 0.12.0 — 2026-08-30

- 普通文生图和文生视频使用已安装的版本化模型选择资料直接提交，不再为每个任务读取媒体目录预检。
- 实时媒体目录只在明确查询、安装资料缺口或一次拒绝后诊断时按需读取。目录读取失败不能阻止有效核心生成，也不会自动重提。
- 加强异步任务处理：只规范化已声明的顶层任务 ID；未知状态停止；保留不确定提交结果；绝不自动重提。
