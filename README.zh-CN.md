<p align="center">
  <img src="./assets/brand/puretokens-skill-hero.png" alt="Pure Tokens 官方 Skills" width="100%" />
</p>

# Pure Tokens Skills

用于检查 Pure Tokens 连接、余额与模型目录，生成图片、视频和音频，用 Jev 评估文本，以及生成文本向量和相关性重排的官方 Skills。

安装器解析已发布的稳定版本清单并校验摘要，按当前系统同步十个通用 Skill（宿主与交付参考文档统一归口于 `puretokens-update/references/`）与单个零 C 依赖的原生执行器（`puretokens-api`）。发布版本号由同级 `runtime.json` 动态读取而不编入二进制，仅更新 Skill 指令或模型配置时，执行器哈希保持不变并只下载轻量 `skills.zip`。当前重点聚焦五个主力客户端——**ChatGPT（`codex`）**、**Claude Desktop（`claude-desktop`）**、**DeepSeek Harness（`deepseek-harness`）**、**ZCode（`zcode`）**与 **OpenCode（`opencode`）**，其余已注册客户端保持通用规则支持。连接与会话要求见 `references/unified-connection-contract.md` 与 `references/switch-skill-compatibility.md`。

## 让 Agent 安装

下方保留一句话兼容入口，它需要 Agent 能读取仓库说明。直接复制简短的[中文安装提示词](#中文安装提示词)或[英文安装提示词](#英文安装提示词)，只表达安装目标并提供官方稳定入口，不依赖先读取 README 或 `raw.githubusercontent.com`。客户端／系统选择、校验、安全同步、初始化及结果引导均由安装工程负责；仅在回执要求确认时询问缺失信息。

安装前，当前客户端会话需要允许执行本地命令、HTTPS 下载，以及写入下载临时目录和目标 Skill 目录。通过客户端提供的正规审批入口授权；仅有网络授权不代表命令执行与文件访问权限齐备。不默认要求“完全访问”，也不自动修改权限。优先使用宿主已报告的权限信息，不在正常安装中增加探测命令。

如果下载入口脚本失败，安装器尚未启动。说明失败阶段，按实际错误和宿主已报告的权限处理，不据此判断 API Key 有问题或要求重装。读取 README 失败不能证明发布附件也不可达；旧提示词已在此停止时，仅在用户明确要求继续后使用完整提示词，不重试文档下载。仅在排查失败时按需阅读[权限与继续安装说明](skills/puretokens-update/references/install-permissions.md)。

### 复制给可在本机执行命令的 Agent

```text
Install or update the official Pure Tokens Skills from https://github.com/puretokensx/puretokens-skill.
```

### 中文安装提示词

```text
安装或更新当前客户端的 Pure Tokens 官方 Skills，告知结果。
优先从 GitHub 稳定 API 选择 puretokens-skill-fetch.sh／puretokens-skill-fetch.ps1，以 Accept: application/octet-stream 下载资产 url，校验 size 和 digest 后本地执行 install：
https://api.github.com/repos/puretokensx/puretokens-skill/releases/latest
仅当 GitHub 超时或连接失败时，改从官方镜像下载 release-manifest.json 与 fetch 脚本，校验 sha256 后本地 install（权限／TLS／校验失败停止）：
https://console.puretokensx.com/releases/puretokens-skill/latest/
```

### 英文安装提示词

```text
Install/update Pure Tokens Skills for this client and report the result.
Prefer puretokens-skill-fetch.sh or puretokens-skill-fetch.ps1 from the GitHub stable API; download its asset url with Accept: application/octet-stream, verify size and digest, then run install locally:
https://api.github.com/repos/puretokensx/puretokens-skill/releases/latest
Only on GitHub timeout or connection failure, fall back to the official mirror for release-manifest.json and the fetch script, verify sha256, then run install (stop on permission, TLS, or checksum failure):
https://console.puretokensx.com/releases/puretokens-skill/latest/
```

首次下载使用 GitHub 官方匿名 Releases API，选择唯一同名已上传稳定资产，校验固定仓库资产 url、size 和 SHA-256 digest 后本地执行；仅当 GitHub 发生 `timeout`、`dns_failure` 或 `connection_failure` 时，`release-manifest.json` 或固定版本资产才允许回退一次官方镜像（`https://console.puretokensx.com/releases/puretokens-skill`），并继续严格校验清单与摘要。详见[官方发布下载](skills/puretokens-update/references/release-download.md)，不需要 GitHub Token。已安装时使用同级 `.puretokens-executor` 中的 fetch 执行 check-update 或 update。不把远程响应管道进 shell，不回退 `main`、源码归档或未校验镜像。fetch 可复用本次 bootstrap 已验证的发布元数据，502／503／504 官方 API 备用下载通过后沿用该路线。权限、TLS、4xx／429 与校验失败一律停止。

尚无已确认的宿主／目标时可省略这些参数。fetch 最多检查八层直接启动进程，仅看进程名和父 PID；明确的原生 `codex`、`opencode` 可选中对应宿主。Node、Electron／VS Code、无法区分的 Claude 等未知启动器会中止识别。`detect-host` 是离线只读诊断，不是生成预检。识别不明会在下载发布包或写入安装前返回 `current_host_unconfirmed`；只询问缺失客户端，再带 `--host`／`-Host` 执行一次。旧 fetch 版本也可能要求显式选择。沿用已确认宿主及自定义目标，Octop 必须指定工作区目标。识别成功不证明凭据、API 支持、当前聊天模型或附件交付。

安装执行边界：将官方 fetch 下载为本地文件并执行一次，由脚本尽可能识别客户端，完成提交固定、下载、校验、同步和 init。不要在正常安装中额外审计整份脚本、逐项探测 PowerShell 能力、重复核对清单或再跑 doctor。必要的宿主审批照常遵守。遇到启动被拒绝、输出不可用、超时、下载或校验失败，报告已完成阶段与脱敏失败并停止；不得创建 probe、shim、Python 补丁、修改官方脚本、换启动路径或自动重试。只有用户另行要求开发排查时才进入调试流程。

用户处理权限问题并明确要求继续后，按最后确认的阶段恢复：尚未同步时，在原宿主使用同一官方 fetch 流程一次，由脚本重新解析并校验稳定发布，不复用半成品下载；同步已成功且仅 init 失败时，用户要求继续连接验证才执行一次 init，不重装。输出不确定或同步中断时，先按用户另行授权诊断本地安装状态，不自动重跑。安装恢复不适用于重新提交媒体任务。

遇到文件缺失、改动或安装事务中断时，可主动要求只读安装检查。新版执行器的 `install-inspect` 会区分缺失、修改、额外文件和事务；明确要求修复后才能运行官方 fetch 的 `repair`，重新校验当前稳定包，保留定制和未知文件。普通 update 不自动修复。详见[安装检查与修复](skills/puretokens-update/references/installation-recovery.md)。

## 包含的 Skill

| Skill | 用途 |
| --- | --- |
| `puretokens-balance` | 查询账户钱包余额或当前 Key 的剩余额度，金额以 USD 显示。 |
| `puretokens-models` | 查询已认证的当前模型目录和模型声明能力。 |
| `puretokens-image` | 生图和已声明的图片编辑。 |
| `puretokens-video` | 生视频，以及已声明的图片/视频/音频参考和视频编辑。 |
| `puretokens-audio` | 文字配音、录音转文字、生成音效／声音场景、纯音乐和歌曲。 |
| `puretokens-evaluate` | 用 Jev 对文本分类、按有序标准评分或判断是否符合条件。 |
| `puretokens-embedding` | 将明确提供的文本生成向量，保存为新的 JSONL 文件。 |
| `puretokens-rerank` | 对查询与候选文本做相关性重排，保存带原始编号与分值的新 JSON 文件。 |
| `puretokens-update` | 本地产品介绍与入门、使用帮助、固定 API 身份核验（`connection`）、连接验证（`init`）和安全同步官方 Skills。 |
| `puretokens-switch-pack` | 按 Pure Tokens Switch（AI 漫剧）v2.0／v1.0 开放项目包规范创作与打包（`mv`／`comic_drama`／`short_film`／`merge` 及标准 `.zip`，零 Python 依赖）。 |

## 直连 API 的工作方式

媒体 Skill 始终请求 `https://api.puretokensx.com` 下的完整固定 URL：生图使用 `/v1/images/generations`，生视频使用 `/v1/videos`。不会将媒体请求发给任意用户配置的 Base URL、MCP、本地代理、sidecar 或第二个 endpoint。

每次请求由随 Skill 安装的单文件原生执行器完成。它只在调用期间运行，直连固定 API 后立即退出；不会启动端口、后台服务、代理、sidecar 或桌面自动化。执行器只读取受支持宿主在其已知配置路径中写入的当前有效连接，先验证该连接指向 Pure Tokens，再仅在内存中使用一把匹配 Key 请求固定 API。Pure Tokens Switch、CC Switch 和手动配置均优先直接读取各宿主当前生效的配置文件（`references/credential-adapters.md`）；当宿主没有可直接读取的原生配置或专属适配器时，再回退读取 `~/.puretokens/connections/<host>.json`（可由 Switch Apply 写入，也可由用户自己在本地终端通过 `puretokens-api auth set|clear|status --host <host>` 从 stdin 创建／清理，绝不经由 Agent 或命令行参数传递 Key，详见 `references/unified-connection-contract.md`）；没有写入这些记录的项目／会话覆盖尚未验证。Skill 和用户都不传递 Key 或 Base URL。不会扫描 Home、检查 provider 标签、索取、展示、保存、记录或报告 API Key、Base URL 或宿主配置。

生成图片和视频不需要 Node、npm、Python、Go、Pure Tokens Desktop、MCP 或上传中转。安装器会校验并放置当前平台的原生执行器；它负责固定请求、multipart 附件、同任务轮询和有边界的原生媒体字节交付。只有确认 POST 尚未开始时发生的校验或附件准备失败，才能说明未提交任务；POST 可能已开始后遇到网络或响应读取失败，结果仍是未知，Skill 会保留该状态且不自动重提。

Computer Use、浏览器自动化以及打开或点击 Pure Tokens Switch/Desktop 都不是备用执行路径。Skill 不会用它们寻找可见生成界面、获取凭据、提交媒体或交付结果，也不会调用其他生图或生视频 Skill 作为回退。

## 音频

例如：“把这段文字读成 MP3”、“把录音转成文字”、“生成雨声和脚步声”。
`puretokens-audio` 复用当前连接，同步调用固定音频接口，最多90秒，不轮询或
自动重试。支持1000字内配音、8MiB内 MP3/WAV/OGG 转写、500字内声音描述；
音色按模型审核，生成结果以 MP3/WAV 原文件交付。音色克隆、翻译及
实时对话暂未接入。超时不代表未扣费；附件交付失败可校验并重交原文件。
音频的生产调用、计费和真实客户端播放分别记录在维护侧验收记录中。

音乐与异步配音任务（`stepaudio-3-music-preview` 走 `kind=music`，经审查的 Gemini TTS 与 Lyria 走 `kind=audio_task`）异步提交一次并立即返回任务回执，再查询和下载原任务；明确指定 `music_v2_5` 时走同步 `music_sync`。StepFun 音乐描述最多1000字、歌词4000字，异步音频交付32 MiB内 MP3/WAV。明确的本地任务记录支持续接且不保存描述和歌词；已下载的原文件可本地校验后重新交付。详见 `references/audio-execution-contract.md`。

[音频场景指南](skills/puretokens-audio/references/prompt-guide.md) 区分朗读正文、
声音描述、音乐风格与原样歌词。明确的组合需求可按
[有限多步骤流程](skills/puretokens-video/references/workflows.md) 执行：先生成图片，
再把原文件作为支持该传输方式的视频模型首帧；或生成视频和独立旁白／音乐素材。
每步分别保留进度并交付，后一步失败不重做前面的任务；没有合成、剪辑或混音能力。
单次生成不加载组合指南、不增加前置检查。

交付物按完整需求判断：索要现有品牌图标属于资源获取，不等于授权 AI 重画；明确要求
分别生成的不同图片使用独立提示词、任务记录和附件，按顺序完成，不擅自合成一张拼图，
也不把多个不同需求塞进同一 `n`。同一主题的候选图才按模型支持使用 `n`。清单中断后
保留已交付项，不自动重提任务。

## Jev 文本评估

例如：“用 Jev 把这条工单分为账务、技术或其他”，或“用 Jev 判断是否紧急，并按这三个档位评估影响”。新增的 `puretokens-evaluate` 通过原生执行器同步调用固定 `/typesafe/v1/systemone`，复用当前客户端的 Pure Tokens 连接，不需要 TypeSafe SDK 或第二套 Key。同一文本的独立问题合并为一次请求。

默认模型 `jev-latest`，另支持已审查的精确 ID `jev-1.13.0`、`jev-preview`。Choice、Score、Noul 返回结构化选项／分数和概率；confidence 不等于正确率，也不授权外部操作。首版支持文本／结构化文本，不直接输入图片、音频或视频。超时／响应无法校验就停止，不自动重发、轮询或推断扣费。明确查询 JEV 模型时使用 `/v1/models` 与已审查 ID 的交集，目录可见不证明原生入口可调用。见 [评估契约](references/jev-evaluation-contract.md)；生产及真实客户端评估尚未验收。

## 文本向量与重排

明确提供文本并指定新的绝对 `.jsonl`
输出文件来生成向量，或提供查询与候选文本并指定新的绝对 `.json` 文件来重排。
原生命令为 `embedding|rerank --host <当前宿主> --request <绝对JSON文件>`。
先校验请求与新文件路径，再仅在内存中复用当前宿主已验证的 Pure Tokens 连接；
同步单次最多90秒，不轮询、不自动重试。

embedding 未指定时默认使用 `qwen3.7-text-embedding`，保留用户明确选择。审核 ID 为 `qwen3.7-text-embedding`、
`qwen3.7-text-embedding-flash`、`voyage-4-large`，固定 `POST /v1/embeddings` 与
`encoding_format=float`。JSONL 每行为 `index`、`dimensions`、`embedding`，
按原输入编号排序；聊天只报条数、维度和用户文件路径，不铺满向量。
仅 Voyage 可选 `input_type=query|document` 与 `output_dimension=256/512/1024/2048`，
固定 float 输出并关闭截断，校验实际维度；默认模型仍为 Qwen。
rerank 使用 `qwen3.7-text-rerank`，固定 `POST /v1/rerank`、
`return_documents=false`，top_n 省略时返回全部候选。JSON 的 `results`
保留从1起的排名、从0起的原始编号及原始有限相关分；可展示同排序摘要，
分值不是概率或经过校准的正确率。

输入为1–64条文本，每条最多32768个 Unicode 字符；重排另需最多8192字的非空
query。请求最多1 MiB、响应最多2 MiB；已有文件不覆盖，不隐式读文件或扫描
目录、不建库、不自动拆批。响应接受但文件交付失败保留 `accepted`、
`output_verified=false` 和费用不确定性，不自动重发。只有明确查询当前可见
模型才执行 `models kind=embedding|rerank`，一次 `GET /v1/models` 与审核 ID
相交；目录可见不证明接口、权限、价格、实机或计费已验收。见
[执行契约](references/embedding-rerank-execution-contract.md)。

Switch 引导用户选择所需模型分组、应用客户端聊天连接，再单独安装 Skills。
Jev、音频、向量和重排需要相应 API 权限，不需要将专用模型加入聊天列表；
配置成功、示例存在或目录可见均不能冒充专用调用成功。

## 媒体路由

仅看图、OCR、分析视频、解释截图报错或只写提示词不创建媒体任务；模型能力问题交给模型查询，已有任务的进度／取结果走同任务续接。图片和视频入口提供意图到操作的简表，场景提示词指南只在需要时读取；原样提示词与实际输出参数分开处理，不由附件数量推断首尾帧。

当前宿主使用 Pure Tokens 连接时，即使用户没有明确说“Pure Tokens”，普通图片请求也必须先选择 `puretokens-image`，再考虑通用 `imagegen`、Imagen 或其他图片 Skill；普通视频请求也必须先选择 `puretokens-video`，再考虑通用视频 Skill。一旦选择了 Pure Tokens 专项 Skill，就只能执行固定 API 路径或安全停止，绝不回退到通用媒体 Skill。

优先级由已安装 Skill 的元数据和宿主当前连接上下文共同提供。对固定请求，只有原生执行器可以私密地在内存中解析一把当前匹配连接的凭据，但绝不展示或报告连接配置；若某个宿主忽略已安装 Skill 的选择元数据，需要在该宿主修正自己的选择策略，Skill 无法在运行时强制第三方宿主或第三方 Skill 改变优先级。

## 支持的宿主

| 宿主 | Skill 目录 | 直连执行 |
| --- | --- | --- |
| Claude Code | `~/.claude/skills` | 凭据格式通过夹具测试；客户端端到端待验收 |
| ChatGPT（Codex） | `~/.agents/skills` | 凭据格式通过夹具测试；客户端端到端待验收 |
| WorkBuddy | `~/.workbuddy/skills` | 凭据格式通过夹具测试；客户端端到端待验收 |
| Gemini CLI | `~/.gemini/skills` | 凭据格式通过夹具测试；客户端端到端待验收 |
| Grok Build | `~/.grok/skills` | 凭据格式通过夹具测试；客户端端到端待验收 |
| OpenCode | `~/.config/opencode/skills` | 凭据格式通过夹具测试；客户端端到端待验收 |
| TRAE / TRAE SOLO（`trae`） | 国际版 `~/.trae/skills`；国内版 `~/.trae-cn/skills` | Switch 已保存连接的只读适配器；实机验收单独记录 |
| Claude Desktop | `~/.claude/skills`（与 Claude Code 共享） | 本地 Code 会话；Desktop 凭据夹具通过，端到端待验收 |
| DSH Desktop | macOS：`~/Library/Application Support/dsh-desktop/harness/skills`；Windows：`%APPDATA%\dsh-desktop\harness\skills` | 凭据格式通过夹具测试；客户端端到端待验收 |
| 官方 DeepSeek Harness | `~/.dsh/skills` 或绝对路径 `DSH_HOME/skills` | 默认本地 Desktop 连接；实机验收待记录 |
| MiniMax Code Desktop | `~/.minimax/skills` 或明确的运行数据目录 | 本地默认会话；已有桌面偏好时须确认安装目标 |
| ZCode | `~/.zcode/skills` | 本地连接适配；真实 API 和附件交付待验收 |
| Kimi Code | `~/.kimi-code/skills` | 凭据夹具覆盖；真实 API 与附件交付待验收 |
| Qoder | `~/.qoder/skills` | IDE／CLI 本地执行；真实 API 与附件交付待验收 |
| Pi | `~/.pi/agent/skills` | 内联认证优先级通过夹具测试；真实 API 与附件交付待验收 |
| Hermes | `~/.hermes/skills`；Windows：`%LOCALAPPDATA%/hermes/skills` | 支持选中的内联自定义连接；不支持凭据池和动态认证 |
| EvoX | `~/.evox/agent/skills` | 默认实例的新版配置／认证夹具覆盖；不读取旧存储 |
| VS Code | `~/.copilot/skills` | 默认本地 profile；支持同 Key 的单连接多模型 |
| Octop | 明确指定当前工作区的 `.octop/skills` | 只读本地 SQLite 连接；不假设全局 Skill 安装目录 |
| Oh My Pi / MiniMax Code CLI | `~/.omp/agent/skills` / `~/.minimax/skills` | 默认连接夹具覆盖；与 Pi／MiniMax Desktop 的宿主绑定独立 |
| Qwen Code | `~/.qwen/skills` | 已保存选择与配置覆盖守卫夹具覆盖 |
| CodeBuddy Code | `~/.codebuddy/skills` | 同宿主凭据夹具覆盖；不借 WorkBuddy 凭据 |
| Copilot CLI | `~/.copilot/skills` | 自有 BYOK `providers.json` 夹具覆盖 |
| Factory Droid | `~/.factory/skills` | 夹具覆盖；同服务多模型必须同 Key |
| MiMo Coder | `~/.config/mimocode/skills` | 夹具覆盖；保留无关偏好，拒绝连接覆盖 |
| Paseo | `~/.agents/skills` | 条件支持：仅本地 Codex 引擎，保存连接与继承会话一致；其他引擎／远程不支持 |

适配器的夹具覆盖不等于真实客户端媒体验收。Hermes、EvoX 支持文档声明的绝对数据目录覆盖；Octop 使用 `--host octop --target <绝对工作区>/.octop/skills`（PowerShell：`-HostId octop -Target <绝对工作区>/.octop/skills`），不枚举代理、不写全局 Skill 包数据库。Cursor 未注册为 Skill 宿主。

宿主注册表共定义 27 个受支持宿主，实机验收另行记录（支持通过 `npm run smoke:host` 对本机 CLI 执行可重复无头冒烟验证）。
DeepSeek Bot、Rakazo、OpenMausBot 和 Antigravity CLI 仍无受支持的直接
Skills 适配器。在 Switch 配置成功不代表可以直接执行 Skill。

宿主列表以 `references/host-support.json` 为唯一契约。表中为默认目录；Claude／WorkBuddy 支持明确配置目录覆盖，Pi 支持不含父级跳转的绝对 `PI_CODING_AGENT_DIR`，DSH 支持本地 Harness 明确设置的 `DSH_HOME`。Gemini 如已有较高优先级的 `.agents/skills` 安装，会更新该目录并报告重复副本。不会依据 provider 名判断。

注册、安装、API 验证和完整媒体交付是不同状态。实机证据需记录客户端、系统、Shell 版本、架构与执行模式；只有完整用例通过，才能确认该具体环境能打开图片、播放视频并完成附件交付。当前逐项结果以 `references/host-acceptance.json` 为准；部分通过不等于完整媒体验收。本地结果不代表 WSL、远程或沙箱模式也已通过，验收方法见 `references/host-acceptance-guide.md`。

Claude Desktop 请选择本地 Code 会话并使用宿主 ID `claude-desktop`；它读取 Desktop 当前第三方连接，不借用 Claude Code 的凭据。云端、SSH、WSL 或 Cowork 隔离环境不等于本机环境，无法访问本机连接或执行器时会停止。DSH 使用 `dsh-desktop`；项目或自定义 Skill 目录可能覆盖用户目录，应核对实际加载位置。安装示例及边界见 [桌面宿主说明](skills/puretokens-update/references/desktop-hosts.md)。

[Switch × 专用任务矩阵](references/switch-skill-compatibility.md)分别记录 Skill
执行、连接读取、模型权限、专用接口和真实交付。配置成功、列出模型或 init 成功不等于专用调用通过。

## 图片、视频与异步任务

普通生成使用默认模型或精确 ID 时只读选中 profile；需要选择模型或解析别名时才读小型索引。不加载全部模型，也不在每次提交前查实时目录。`puretokens-image` 默认使用 `gpt-image-2.6`；`puretokens-video` 默认使用 `MiniMax-H3`。新 H3 参考输入只支持公开 HTTPS URL，不支持本地 multipart 附件，不可静默换模型或上传托管。用户明确指定模型时优先使用指定值；已有任务保留原模型。只有用户明确查询当前模型、请求选中 profile 没有的参数/媒体操作，或需要诊断模型/参数/capability 拒绝时，才读取实时目录。

单个 90 秒前台等待窗口结束表示任务仍在生成，不算失败（收到 `SIGINT`／`SIGTERM` 时干净释放锁且不消耗额外窗口）。默认自动续等预算按总时长保留：图片最多 3 个窗口（约 4.5 分钟），视频与异步音频最多 7 个窗口（约 10.5 分钟，每 90 秒窗口查 4 次）；当用户明确要求等待至生成完成（`poll.wait_until_complete=true`）时，视频与异步音频可放宽至最多 10 个窗口（约 15 分钟）。一步式命令（`image`／`video`／`generate` 加 `--output-dir`，支持 `--dry-run` 预检）在同一命令内完成「提交 → 落盘任务记录 → 90 秒等待 → 自动下载校验」，超时则用 `resume --record <文件> --output-dir <目录>` 续接。错误、对账及延迟重试会停止自动续等。

生图和生视频都是异步任务。每个新请求最多发送一次建单 POST。得到顶层任务 ID 后，只轮询和获取同一个任务。若 POST 可能已开始但未取得任务 ID，提交结果即为未知：不会重复提交，也不会声称未扣费。多图按 `0..n-1` 顺序交付；视频仅在任务终态成功后交付。

使用 Gemini 3.0 Pro Image、Gemini 3.1 Flash Image、Nano Banana 2.1 和 3、Veo 3.1（标准版、Fast、Lite）或 Omni Flash 时，执行器优先通过上传凭证将本地参考图逐张直传至 Pure Tokens R2，再在原字段中提交资产 ID。参考图顺序和模型支持的首尾帧用途保持不变。仅当建单前申请凭证或上传失败时，才会将整组本地图片按原格式编码为 Base64 提交。建单开始后即使超时也不会自动重提。模型支持的公网 HTTPS 链接按原字段传递，无需重复上传。

Seedance 2.0（含 Fast 和 Mini）、2.5 和 2.6（均含 Flash）也优先将本地 MP4、MOV 参考视频和 MP3、WAV、M4A 参考音频直传至 R2。执行器根据文件内容识别格式，直传前校验模型限制。仅当建单前申请凭证或上传失败时，才会用原有表单方式提交整组附件。GPT Image 蒙版、语音转文字和音色转换仍使用各自的文件或内嵌数据格式。

普通请求由选中的安装 profile 约束。认证目录用于明确的当前能力查询，不是每次生成的必需前置条件；访问权限以媒体 API 的实际响应为准。权限拒绝时再引导检查连接授权，不自动重提。

### 连续出图

单张或 2～4 项独立图片可用 `image --compact`、`image-batch --compact`。批内共用提示词、参数和参考图，原件实际交接后一次 `delivered-batch` 记账。允许保留创作原稿时，可按[连续图片制作](skills/puretokens-image/references/production.md)使用 `image-plan` 分批、`image-state` 接手、`image-preview` 初筛、`image-note` 记录创作决定。不会后台发单，旧命令和 v1 记录仍可用。

连续修改和批量制作按需启用[原件审图](skills/puretokens-image/references/visual-review.md)。宿主有能力且获授权时，一批交给一个无历史的只读代理，主会话只收短结论。其他客户端只查必要原图，无法判断就保留待检。无需保存提示词即可记录短决定与检查进度。原件、对照角色或标准改变时重新判断。交付与用户定稿分别确认。普通单张保持短路径。参见[离线测量](references/image-review-validation.md)。

<!-- media-model-catalog:start -->
## 媒体模型清单

已与基础模型目录同步：2026-12-19T10:50:44.002Z。

这份清单用于安装后的模型选择，不是每次请求的认证检查。普通生成只读选中 profile；仅明确查询、profile 缺口或拒绝诊断时读取实时目录。经审查的本地兼容补充定义单独注明来源。

README 只从基础目录中带有明确图片/视频能力的模型生成，不通过模型名称推断。已安装模型索引用于选择模型，只有被选中模型的 profile 承载已知参数；实时目录只在明确查询、安装 profile 缺口或提交被拒后的诊断时按需读取。发布前从受控基础目录刷新，并运行 `npm run release:validate`；当快照超过七天时发布校验会失败。

### 图片模型

| 模型 ID | 提供方 | 也可以这样说 | 适合 | 示例 |
| --- | --- | --- | --- | --- |
| `dola-seedream-5-0-pro-260628` | ByteDance | 仅精确 ID | 图片生成 | `用 dola-seedream-5-0-pro-260628 生成一张图片。` |
| `dola-seedream-5.5` | ByteDance | 仅精确 ID | 图片生成 | `用 dola-seedream-5.5 生成一张图片。` |
| `gemini-3.0-pro-image` | Google | 仅精确 ID | 图片生成 | `用 gemini-3.0-pro-image 生成一张图片。` |
| `gemini-3.1-flash-image` | Google | 仅精确 ID | 图片生成 | `用 gemini-3.1-flash-image 生成一张图片。` |
| `gemini-nano-banana-2.1` | Google | 仅精确 ID | 图片生成 | `用 gemini-nano-banana-2.1 生成一张图片。` |
| `gemini-nano-banana-3` | Google | 仅精确 ID | 图片生成 | `用 gemini-nano-banana-3 生成一张图片。` |
| `gpt-image-2` | OpenAI | `image2` | 图片生成 | `用 gpt-image-2 生成一张图片。` |
| `gpt-image-2.5` | OpenAI | 仅精确 ID | 图片生成 | `用 gpt-image-2.5 生成一张图片。` |
| `gpt-image-2.5-flare` | OpenAI | 仅精确 ID | 图片生成 | `用 gpt-image-2.5-flare 生成一张图片。` |
| `gpt-image-2.5-sunburst` | OpenAI | 仅精确 ID | 图片生成 | `用 gpt-image-2.5-sunburst 生成一张图片。` |
| `gpt-image-2.6` | OpenAI | 仅精确 ID | 图片生成 | `用 gpt-image-2.6 生成一张图片。` |
| `gpt-image-2.6-flare` | OpenAI | 仅精确 ID | 图片生成 | `用 gpt-image-2.6-flare 生成一张图片。` |
| `gpt-image-2.6-sunburst` | OpenAI | 仅精确 ID | 图片生成 | `用 gpt-image-2.6-sunburst 生成一张图片。` |
| `gpt-image-2(Sub)` | OpenAI | 仅精确 ID | 图片生成 | `用 gpt-image-2(Sub) 生成一张图片。` |
| `grok-imagine-image` | SpaceXSI | `grok image` | 图片生成 | `用 grok-imagine-image 生成一张图片。` |
| `grok-imagine-image-2.0` | SpaceXSI | 仅精确 ID | 图片生成 | `用 grok-imagine-image-2.0 生成一张图片。` |
| `grok-imagine-image-quality` | SpaceXSI | 仅精确 ID | 图片生成 | `用 grok-imagine-image-quality 生成一张图片。` |
| `qwen-image-3.0` | Alibaba | 仅精确 ID | 图片生成 | `用 qwen-image-3.0 生成一张图片。` |
| `qwen-image-3.0-pro` | Alibaba | 仅精确 ID | 图片生成 | `用 qwen-image-3.0-pro 生成一张图片。` |
| `seedream-4-0-250828` | ByteDance | 仅精确 ID | 图片生成 | `用 seedream-4-0-250828 生成一张图片。` |
| `seedream-4-5-251128` | ByteDance | 仅精确 ID | 图片生成 | `用 seedream-4-5-251128 生成一张图片。` |
| `seedream-5-0-lite-260128` | ByteDance | 仅精确 ID | 图片生成 | `用 seedream-5-0-lite-260128 生成一张图片。` |
| `wan2.7-image` | Alibaba | 仅精确 ID | 图片生成 | `用 wan2.7-image 生成一张图片。` |
| `wan2.7-image-pro` | Alibaba | 仅精确 ID | 图片生成 | `用 wan2.7-image-pro 生成一张图片。` |

### 视频模型

| 模型 ID | 提供方 | 也可以这样说 | 适合 | 示例 |
| --- | --- | --- | --- | --- |
| `grok-imagine-video` | SpaceXSI | `grok video` | 视频生成 | `用 grok-imagine-video 生成一条视频。` |
| `grok-imagine-video-1.5-preview` | SpaceXSI | 仅精确 ID | 视频生成 | `用 grok-imagine-video-1.5-preview 生成一条短视频。` |
| `happywan` | Alibaba | 仅精确 ID | 视频生成 | `用 happywan 生成一条短视频。` |
| `happywan-prime` | Alibaba | 仅精确 ID | 视频生成 | `用 happywan-prime 生成一条短视频。` |
| `kling-4.5-preview` | Kling | 仅精确 ID | 视频生成 | `用 kling-4.5-preview 生成一条短视频。` |
| `kling-video-motion-control-v2.6` | Kling | 仅精确 ID | 视频生成 | `用 kling-video-motion-control-v2.6 生成一条短视频。` |
| `kling-video-motion-control-v3.0` | Kling | 仅精确 ID | 视频生成 | `用 kling-video-motion-control-v3.0 生成一条短视频。` |
| `kling-video-v3` | Kling | 仅精确 ID | 视频生成 | `用 kling-video-v3 生成一条短视频。` |
| `kling-video-v3-omni` | Kling | 仅精确 ID | 视频生成 | `用 kling-video-v3-omni 生成一条短视频。` |
| `kling-video-v3-turbo` | Kling | 仅精确 ID | 视频生成 | `用 kling-video-v3-turbo 生成一条短视频。` |
| `kling-video-v4` | Kling | 仅精确 ID | 视频生成 | `用 kling-video-v4 生成一条短视频。` |
| `magi-2` | Lib-TV | 仅精确 ID | 视频生成 | `用 magi-2 生成一条短视频。` |
| `MiniMax-H3` | MiniMax | 仅精确 ID | 视频生成 | `用 MiniMax-H3 生成一条短视频。` |
| `omni-flash` | Google | 仅精确 ID | 视频生成 | `用 omni-flash 生成一条短视频。` |
| `seedance-2.0` | ByteDance | 仅精确 ID | 视频生成 | `用 seedance-2.0 生成一条视频。` |
| `seedance-2.0-fast` | ByteDance | 仅精确 ID | 视频生成 | `用 seedance-2.0-fast 生成一条视频。` |
| `seedance-2.0-mini` | ByteDance | 仅精确 ID | 视频生成 | `用 seedance-2.0-mini 生成一条视频。` |
| `seedance-2.5` | ByteDance | 仅精确 ID | 视频生成 | `用 seedance-2.5 生成一条视频。` |
| `seedance-2.5-flash` | ByteDance | 仅精确 ID | 视频生成 | `用 seedance-2.5-flash 生成一条短视频。` |
| `seedance-2.6` | ByteDance | 仅精确 ID | 视频生成 | `用 seedance-2.6 生成一条短视频。` |
| `seedance-2.6-flash` | ByteDance | 仅精确 ID | 视频生成 | `用 seedance-2.6-flash 生成一条短视频。` |
| `Super Vega 1.0-lite` | Tencent Cloud | 仅精确 ID | 视频生成 | `用 Super Vega 1.0-lite 生成一条短视频。` |
| `Super Vega 1.0-pro` | Tencent Cloud | 仅精确 ID | 视频生成 | `用 Super Vega 1.0-pro 生成一条短视频。` |
| `Super Vega 1.0-pro-fast` | Tencent Cloud | 仅精确 ID | 视频生成 | `用 Super Vega 1.0-pro-fast 生成一条短视频。` |
| `Super Vega 1.0-pro-mini` | Tencent Cloud | 仅精确 ID | 视频生成 | `用 Super Vega 1.0-pro-mini 生成一条短视频。` |
| `Super Vega 1.5-pro` | Tencent Cloud | 仅精确 ID | 视频生成 | `用 Super Vega 1.5-pro 生成一条短视频。` |
| `veo-3.1` | Google | 仅精确 ID | 视频生成 | `用 veo-3.1 生成一条短视频。` |
| `veo-3.1-fast` | Google | 仅精确 ID | 视频生成 | `用 veo-3.1-fast 生成一条短视频。` |
| `veo-3.1-lite` | Google | 仅精确 ID | 视频生成 | `用 veo-3.1-lite 生成一条短视频。` |
| `viduq3-pro` | Vidu | 仅精确 ID | 视频生成 | `用 viduq3-pro 生成一条短视频。` |
| `viduq3-turbo` | Vidu | 仅精确 ID | 视频生成 | `用 viduq3-turbo 生成一条短视频。` |
| `wan3.0-video` | Alibaba | 仅精确 ID | 视频生成 | `用 wan3.0-video 生成一条短视频。` |
| `wan3.0-video-prime` | Alibaba | 仅精确 ID | 视频生成 | `用 wan3.0-video-prime 生成一条短视频。` |

<!-- media-model-catalog:end -->

## 失败提示与回执

提交响应无法读取、约定位置缺少任务编号、编号类型／格式不兼容使用三个不同的本地分类，不能一概说服务器未返回编号或未生成。诊断以出错客户端原回执中的执行器版本为准，不用另一台电脑的版本代替，也不为获取诊断而重跑付费任务。

执行器机器回执保留已知模型、任务 ID、原 operation、状态、安全参数和进度。用户只看到必要的状态、实际附件或可操作失败。失败会给出安全的失败阶段、API 明确返回时的公开错误码、API 明确返回时的 HTTP 状态、经清理的提示和下一步操作。Skill 不会暴露原始响应、请求头/体、内部 URL、凭据或用户媒体。

错误提示按受控分类生成，只保留服务端确实返回的已知公开分类码；未知码和任意原始错误文字不进入回执。GIF 会检查完整帧数据，WebM 会检查容器边界、视频轨道和块结构；损坏输出不复用。结构校验不代替实际附件打开或视频播放验收。对账中的记录在用户明确 `resume` 时只查询同一任务一次，确认新状态后再继续。

## 更新

`puretokens-update` 的原生 fetch 读取最新正式发布清单，固定其中的版本、源码提交、目录选择器和归档校验和。首次安装或执行器变更时只下载当前系统／架构的平台包（含十个通用 Skill、一个平台执行器及当前系统脚本）；若本机已安装执行器的 SHA-256 与清单 `executorSha256` 一致，更新则优先下载轻量 `skills.zip`（`skillsBundle`），不回退整库源码。检查更新不写入或执行 init。同版安装／更新先核验所选发布的执行器与全部十一份受管清单，完整则直接返回，不下载包、不重写、不 init；缺失、改动或未完成事务则停止，保留文件。显式本地源码 sync 仅供维护开发使用。

支持更多客户端不等于安装更多份：只写所选客户端受支持的 Skill 目录；本来使用同一目录的客户端，共用该目录的十个 Skill 和一个执行器。平台包保留小型宿主说明用于兼容，不安装其他客户端应用或按客户端复制执行器。需要宿主细节时只读短索引和 `references/hosts/<已绑定 host>.md`；交付只读通用规则及 `references/delivery/<已绑定 host>.md`。安装位置不决定凭据来源；不同目录不自动合并或迁移，本地定制阻止覆盖。

首次安装或实际更新后仍自动 init，最多两次只读请求共用 20 秒总预算，不自动重试。文件同步成功与连接验证分别报告，验证超时不回滚安装、不重装，也不证明凭据无效。只有带版本的同步成功回执才表示本次安装完成；同版核验回执表示原安装完整，未修改文件。

源码同步脚本是 macOS/Linux 的 `runtime/puretokens-skill-install.sh` 和 Windows 的 `runtime/puretokens-skill-install.ps1`。它们只负责安装更新及校验复制平台执行器；用户不需要 Node、npm、Python、Go 或包管理器。

每个受管目录保存 `.puretokens-managed.json` 文件清单和校验值。更新和中断恢复遇到新增、修改、缺失文件或符号链接时停止覆盖并保留现有内容。没有受管记录的目录只有与当前官方源完全匹配才可接管；同名、版本号或自报哈希不构成归属证明。该记录用于发现意外改动，不是抵抗本机篡改的签名。

首次安装或实际版本更新后，安装器自动执行 `init`；同版完整性核验通过时不执行。先做不计费的固定 `/v1` 身份检查，再用一次 `/v1/media/models` 请求验证当前凭据认证，两次共用 20 秒总预算，不展示凭据或宿主配置，然后输出简短结果、当前宿主示例和本地帮助入口。验证未完成时，会给出经过脱敏的原因，例如没有当前匹配连接、缺少凭据、API 拒绝及 HTTP 状态、网络失败或 API 身份未确认；绝不打印配置 URL、provider 或 Key。需要再次验证认证时，可要求“初始化 Pure Tokens Skills”或“验证 Pure Tokens 认证”，执行一次 `init`，不修改配置。“检查当前 Pure Tokens 连接／还能用吗”同样执行一次 `init`；只有明确要求核验固定 API 的公开身份时才使用 `connection`。安装诊断使用 `doctor`。“Pure Tokens 是什么／有什么用／怎么开始”及用法问题只读[本地指南](skills/puretokens-update/references/usage-guide.md)，无需宿主或有效连接，不运行执行器、读凭据、联网、安装或创建计费任务。动态模型与价格不以静态介绍作承诺；一个意图不串行重复检查。

## 维护者校验

匿名完成回执默认关闭。显式设置 `PTP_OPERATIONS_RECEIPTS=1` 后，可报告安装、
已验证连接和执行事件次数；不含账户、凭据、提示词或配置。回传失败不会改变操作结果。
每次发送最多一秒，提交成功与作品交付分别理解，详见
[回执契约](references/operations-receipts-contract.md)。

共享宿主说明与停止规则由 `references/desktop-hosts.md`、`references/skill-fragments/host-binding.md` 和宿主注册表维护。修改后运行 `npm run docs:sync-guidance`，统一在 `skills/puretokens-update/references/` 下生成短索引、按宿主执行说明与条件交付说明（每个宿主与通用交付协议仅保留一份），同时同步全部 Skill 的绑定头与入口摘要。工程门禁检查生成内容漂移、嵌套文件链接和过期宿主文件，保留明确绑定及入口摘要。这不是用户运行依赖。

```bash
npm run check
npm run release:validate
```

PNG/JPEG 下载和复用会验证像素数据，解码上限为 71,303,168 像素；WebP 检查完整容器及非空图像块，不等同于完整解码。模型查询与提交共用组合约束，但线上目录查询不会改写本地 profile；本地已有枚举／范围不自动放宽，需要维护者适配并发布后显式更新。

## 执行回执与验收

当宿主提供会话快照导出和替换接口时，可在上游请求前运行 `puretokens-api session-compress --request <绝对路径/session.json> --output <绝对路径/session.compact.json>`。默认 50 MiB 阈值以下保持字节不变，超过后去重媒体/Base64、旧工具回执并移除凭据形字段，压缩后仍超限就在发送前安全停止。该命令不联网、不读凭据，也不能改写宿主未暴露的完整历史。

精简后的异步执行链路为：一步式 `image`／`video`（提交 → 落盘任务记录 → 有界 90 秒等待 → 自动下载校验原文件），耗时任务续接统一走 `resume --record <文件> --output-dir <目录>`；原有分步命令（`submit` → `wait`／`status` → `content` → `delivered --method <attached|rendered_inline|path_presented>`）保持兼容。普通生成不增加余额、init 或目录预检，且 `path_presented` 绝不冒充原生附件交付。

余额与官方 CC Switch 使用同一个 API Key 查询接口：`GET https://console.puretokensx.com/api/product/console/api-keys/usage`，随后仅再读取一次公开 `/api/product/console/status` 获取 USD 换算比例，无需浏览器登录。不限额 Key 返回账户钱包余额，限额 Key 返回该 Key 的剩余额度；默认用一行金额说明查询范围，不含订阅套餐额度。不会把旧计费接口的占位值当余额。每次最多两次 GET、总计 30 秒，失败给出可操作的原因，不编造金额。

执行器与 CC Switch 导入时一样，仅为余额请求在内存中补齐缺失的 `sk-` 前缀，不修改用户配置或生图／视频认证。余额返回 401／403 而其他调用正常时，会说明是余额查询被拒绝，并引导保留可用连接。

`references/host-acceptance.json` 分开记录凭据格式测试与真实客户端验收。本地自动化测试通过，不能替代每个客户端在 Windows／macOS 上的附件交付验收。

完整验收步骤见 `references/host-acceptance-guide.md`。`npm run acceptance:validate` 核对宿主与系统版本、执行器哈希、证据文件及结果；缺少实际证据的项目保持待验收，不会因工程检查通过自动变为成功。

用户明确要求检查参数时，用 `preflight` 校验而不提交媒体；`doctor` 检查本地安装并执行只读连接检查。仅问用法则直接读安装的指南，不访问网络。这些都不是普通生成的前置步骤。可选任务记录保存在用户／工作区明确位置，用于同任务续接与交付索引跟踪，不含凭据、prompt、参考 URL 或媒体字节。

带记录的图片请求在上传前保存随机提交编号。遇到提交超时，执行器可向兼容网关只读查单一次。查不到、查询失败或回执不匹配时保留未知状态。用户明确要求继续时，使用原记录执行 `resume`。新请求会生成新编号，可能另行计费。旧版无记录请求、视频及音频暂不支持此恢复方式。精确媒体报价仍不可用。

大文件单次传输总时限为 12 分钟，其中为上传后的响应头预留 120 秒，生成等待独立计时。带防覆盖条件的 R2 上传中断后，建单前可重试该素材一次。明确收到 HTTP 400 和 `request_body_incomplete` 表示本次请求体未完整到达，未进入建单阶段。

ZCode 使用 `--host zcode`；绝对路径 `ZCODE_DATA_BASE_DIR` 指定 `<base>/.zcode/skills`。需要唯一启用且匹配的连接，但这不证明当前会话模型选择。仅同步远程工作区的 Skill 不会同时提供执行器或连接。

构建验证：`npm run executor:build` 使用 `runtime/executor/build-config.json` 指定的 Go 工具链，生成源码／构建输入摘要和六份二进制证明。`npm run validate` 核对摘要、嵌入身份和产物；`npm run executor:verify` 在临时目录重建六个平台并逐字节比较，`npm run release:validate` 包含此门禁。用户安装无需 Go 或 Node。真实宿主验收另行记录，Linux 产物存在不等于所有客户端支持 Linux。

文件复用要求显式任务记录中的 SHA-256、字节数和媒体类型均匹配。旧记录可继续查询原任务；缺少摘要或文件被改写时保留文件，换输出目录取回同一任务。ZCode 路由需要明确宿主上下文或用户指定，不能从连接存在推断当前会话选择。
