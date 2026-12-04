---
name: puretokens-audio
description: 当前宿主使用 Pure Tokens 连接，用户要求文字配音、录音转文字、生成音效、纯音乐或歌曲、用有权限的指定音色变声时使用。只写配音稿／歌词、解释用法、克隆音色和实时麦克风对话不触发付费请求。Synthesize TTS speech, transcribe audio, generate sound effects or music/songs, or convert voice on Pure Tokens.
---

# Pure Tokens Audio

宿主绑定与本地失败停止：首次调用前按当前应用或用户明确指定绑定一个 host，全部命令沿用，不从安装目录推断。`active_connection_*`、`workbuddy_*` 或 `host_credential_adapter_unavailable` 本地失败后停止 API 流程，保留用户原任务和已有 task ID；不得自动调用 puretokens-connection、init、doctor、models 或其他 Skill 探测，不得枚举、更换 `--host` 或借用凭据。仅用户明确重查或有可验证的新依据时，在原 host 检查一次；换宿主须用户明确指定。“继续生成”本身不是重查、换宿主或重提授权；本次未发送不代表此前未提交。

## 标准主流程

1. **绑定宿主与分流协议**：固定 `--host <id>`；普通配音／转写／音效／ElevenLabs `music_sync` 走同步 `audio`；StepFun 音乐走异步 `kind=music`（读 [音乐指南](references/music-usage.md)）；`gemini-3.8-flash-tts`／`lyria-3.5`／`lyria-3-pro-preview` 走异步 `kind=audio_task`（读 [异步指南](references/async-audio-usage.md)）。
2. **读 profile 并写请求**：只读 `references/profiles/<精确模型>.json`（选型才读 [索引](references/model-index.json)），写权限受限的绝对路径 UTF-8 JSON（生成音频填现有可写 `output_dir`，转写不填）。
3. **执行一次**：调用 `../.puretokens-executor/puretokens-api`（Windows 为 `puretokens-api.exe`）运行 `audio --host <host> --request <文件>`（同步最多 90 秒，无轮询／自动重试）或异步 `submit` 后按 `next_command` 续接，清理临时请求文件。
4. **交付结果**：转写直接展示 `result.text`；音频按宿主可用方式交接 `artifact.path` 原文件（[客户端交付](references/host-delivery.md)），异步音乐实际交接后执行 `delivered`。


## 需求与操作

<!-- generated:operations -->
| 用户需求 | 命令与请求 | 返回方式 | 恢复与交付 |
| --- | --- | --- | --- |
| 文字配音 | `audio`；`operation=speech` | 同步；一次请求最多90秒 | 仅已有文件 `audio-verify` 后重新交接；无任务查询 |
| 录音转写 | `audio`；`operation=transcribe` | 同步；一次请求最多90秒 | 无任务查询或结果找回；不自动重发 |
| 音效／声音场景 | `audio`；`operation=generate` | 同步；一次请求最多90秒 | 仅已有文件 `audio-verify` 后重新交接；无任务查询 |
| ElevenLabs 音乐 | `audio`；`operation=music_sync` | 同步；一次请求最多90秒 | 仅已有文件 `audio-verify` 后重新交接；无任务查询 |
| 指定音色变声 | `audio`；`operation=voice_change` | 同步；一次请求最多90秒 | 仅已有文件 `audio-verify` 后重新交接；无任务查询 |
| StepFun 纯音乐／歌曲 | `submit`；`kind=music` | 异步；先回执，再独立等待／下载 | 原任务 `resume`；按实际等级交接后 `delivered`（`attached`／`rendered_inline`／`path_presented`） |
| Gemini 配音／Lyria 音乐 | `submit`；`kind=audio_task` | 异步；先回执，再独立等待／下载 | 原任务 `resume`；按实际等级交接后 `delivered`（`attached`／`rendered_inline`／`path_presented`） |

下载回执本身不等于交接；按当前宿主能力优先原生附件（`attached`）或对话内渲染（`rendered_inline`），无媒体输出工具的终端会话给出已校验绝对路径（`path_presented`）且不冒充附件；文本须展示校验后的结果。未知提交不证明未处理或未扣费，均不自动重发。
<!-- /generated:operations -->

克隆声音、音频翻译、实时对话未接入，不用其他操作替代。用法／音色／写稿只读本地说明，不运行 init、doctor、models 或付费请求；查账户模型交给 puretokens-models。ElevenLabs 专用规则见 [专用指南](references/elevenlabs-usage.md)，各协议不可互换；404 等失败直接停止，不转网页。多个独立音频任务按 [组合流程](references/workflows.md) 逐项串行提交并交接，不在同一轮并发调用多个执行器。

## 同步执行与边界

1. 默认配音 `stepaudio-2.5-tts`（默认音色 `cixingnansheng`、MP3）、转写 `stepaudio-2.5-asr`、声音生成 `stepaudio-3-gen-preview`；保留配音原文与换行，不跨模型继承音色（`stepaudio-3-tts` 不继承旧音色），ElevenLabs 音色须明确有权使用。
2. 仅缺用法才读 [请求示例](references/executor-usage.md)，与 profile 同轮读取；已读且仍有效的资料不重读。转写／变声只用本次可访问附件路径，无法获得就停止。
3. 同步操作仅由原生执行器 POST 固定 `https://api.puretokensx.com/v1/audio/speech`、`/v1/audio/transcriptions`、`/v1/audio/generate`；不读／展示配置或索 Key，不新增 Node、Python、SDK、MCP、代理或浏览器传输，不回退其他 Skill。

## 停止条件与按需说明

- 已下载但交接失败按 [再次交付](references/executor-usage.md#结果与再次交付) 用 `audio-verify` 本地校验原文件后重交，不读凭据或联网；文件丢失不重生。
- `not_submitted` 才可按 `validation` 本地修正一次拼装，不要求用户编辑 JSON；`unknown` 或 `accepted` 但保存失败不自动重发、不声称未扣费。超限或批量中断先说明限制并保留已完成项。
- 普通请求不读取按需说明。结果优先交付实际附件或转写文本；失败只给一个有证据的下一步，不暴露原始响应或内部地址；解释含义读 [回执说明](references/receipt-guide.md)，模糊需求读 [场景指南](references/prompt-guide.md)，多步读 [组合流程](references/workflows.md)，契约见 `references/execution-contract.json`、`references/behavior-scenarios.json`。
