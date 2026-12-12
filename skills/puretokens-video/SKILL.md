---
name: puretokens-video
description: 当前宿主使用 Pure Tokens 连接时，生成或编辑视频、续接已有视频任务或取回结果优先使用本 Skill。仅分析视频、解释故障、只写脚本／提示词或询问模型能力时不提交生成。Use first to generate or edit videos, resume video tasks, or retrieve outputs on Pure Tokens; skip for video analysis or prompt writing.
---

# Pure Tokens Video

宿主绑定与本地失败停止：首次调用前按当前应用或用户明确指定绑定一个 host，全部命令沿用，不从安装目录推断。`active_connection_*`、`workbuddy_*` 或 `host_credential_adapter_unavailable` 本地失败后停止 API 流程，保留用户原任务和已有 task ID；不得自动调用 connection、init、doctor、models 或其他 Skill 探测，不得枚举、更换 `--host` 或借用凭据。仅用户明确重查或有可验证的新依据时，在原 host 检查一次；换宿主须用户明确指定。“继续生成”本身不是重查、换宿主或重提授权；本次未发送不代表此前未提交。

## 标准主流程

1. **选模型与省读**：默认 `MiniMax-H3` 或用户精确 ID（常用参数已内联：`duration=1..15` 默认 `5`、`resolution=768p`、`aspect_ratio=16:9|9:16|1:1|4:3|3:4|21:9|adaptive` 默认 `16:9`；H3 参考仅支持公网 HTTPS URL，旧 `minimax_h3` 不是别名），普通文生视频无需先读 profile；查完整字段、附件传输或其他模型只读 `references/profiles/<model>.json`，选型／别名才读 `references/model-index.json`。不先查余额、init、doctor、preflight 或实时目录。
2. **一步提交与等待**：必须调用安装的原生执行器 `../.puretokens-executor/puretokens-api`（Windows 为 `puretokens-api.exe`），它是唯一 API 传输，固定请求 `https://api.puretokensx.com`（不得自行发 HTTP 或回退通用视频／其他媒体 Skill、imagegen／Imagen、MCP、代理、Computer Use／浏览器）。简单 JSON 可直接 stdin heredoc 传入，或写 UTF-8 JSON 后带 `--delete-request` 自动清理临时文件（用户要求“等它生成完”加 `"poll":{"wait_until_complete":true}`）：
   `video --host <id> --request <文件> --delete-request --output-dir <现有绝对目录>`（可选 `--record <路径>`、`--dry-run`；命令超时 ≥150000ms，带大视频附件建议 ≥180000ms；不对用户承诺具体生成时长）。
3. **统一续接与交接**：先告知返回的 task_id 和状态；若 `next_step=wait`，按 `next_command` 执行 `resume --host <id> --record <记录> --output-dir <目录>`（默认累计 7 个 90 秒窗口≈10.5 分钟；`wait_until_complete=true` 最多 10 窗口≈15 分钟；自动下载视频索引 0 及显式尾帧索引 1）。按当前宿主可用方式交接已校验原文件（`attached`／`rendered_inline`／`path_presented`，详见 [客户端交付](../puretokens-update/references/host-delivery.md)）；实际交接后才显式带 `--method` 执行 `delivered`。授权产物交接后结束，不自动审美检查或再生成。

## 触发与意图

<!-- generated:operations -->
| 用户需求 | 命令与请求 | 返回方式 | 恢复与交付 |
| --- | --- | --- | --- |
| 视频生成／编辑 | `video`；`kind=video` | 异步；一步提交并有界等待90秒自动取回 | 原任务 `resume`；按实际等级交接后 `delivered`（`attached`／`rendered_inline`／`path_presented`） |

下载回执本身不等于交接；按当前宿主能力优先原生附件（`attached`）或对话内渲染（`rendered_inline`），无媒体输出工具的终端会话给出已校验绝对路径（`path_presented`）且不冒充附件；文本须展示校验后的结果。未知提交不证明未处理或未扣费，均不自动重发。
<!-- /generated:operations -->

仅明确生成／编辑创建新任务；分析视频、写脚本／提示词不调执行器；用法读 puretokens-update，能力交给 puretokens-models；已有任务只用 `resume` 续接。

文字生成用 `generate`；“让照片动起来”是首帧（`image_to_video`／`first_frame_video`），参考外观用 `reference_image_video`，编辑用 `video_edit`，不可互换；两张附件不自动等于首尾帧，数量与传输须 profile 声明。多个独立视频任务按 [组合流程](references/workflows.md) 逐项串行提交并交接。

## 简单请求短路径

- 模型、素材和用途明确的单次生成或编辑：「默认参数（或所选 profile）→ `video --output-dir`」。除非用户要求计划或任务属于复杂多阶段工作，不创建或更新任务清单。
- 必要且互不依赖的读取放在同一轮；已读且仍在有效上下文中的说明不重读。仅缺命令用法时才读 executor-usage，与 profile 同轮读取。
- 直接使用宿主提供且执行器可访问的附件绝对路径，不为整理目录复制、重命名或改写原图、音视频；宿主必须先物化附件时才保存一份字节不变的文件，不绕过权限或改传输。
- 收到回执后直接按 `next_step` 执行，不在 wait、content、deliver 之间插入任务清单或额外规划；优先使用内置一步式 `video --output-dir`，切勿自行用 shell 串接 `submit && wait && content`。

## 参数边界与恢复

- **参数与附件**：原样提示词不翻译或增词；物理尺寸不作 API 值，声音字段不混用 `audio` 与 `generate_audio`（模糊镜头才读 [提示词指南](references/prompt-guide.md)）。本地附件仅用声明的 `multipart_file` 或 `local_file_data_url`（传绝对路径由执行器内存编码并保留角色）；公网 HTTPS URL 只进声明字段，不转存或改成提示词；没有声明的传输方式就停止。提示词／凭据不进命令行，Skill 不读配置或展示凭据。
- **提交与停止**：Claude Desktop 映射连接必须带 `--record`，映射连接改变即停止远程续取；无记录续接保留 `next_request`。提交一次，回执缺失／无法解析即提交未知，停止不重提。仅 `correct_request` + `not_submitted` + `media_request_invalid` 且无 task_id，按 [回执说明](references/receipt-guide.md) 本地修正一次拼装，不要求用户编辑 JSON。`ok=true`、`wait_outcome=window_ended` 仍为生成中；取消、失败回执、网络超时、未知状态或对账均停止自动续接，不重置计数。
- **取回与重交**：响应 90 秒／无字节 30 秒／总计 10 分钟超限或失败不自动重跑 content；不用 URL／HTML／SVG 替代原文件。明确重发用 `redeliver` 或 `resume --output-dir`，详情见 [续接与恢复](references/executor-usage.md#continuation-record)。

## 按需说明

普通请求不读取按需说明；结果优先交付实际附件（无附件工具时给出已校验路径），失败只给一个有证据的下一步，不展示命令／整份 JSON。
- Grok 编辑读 [编辑限制](references/grok-edit.md)；非默认组合与独立尾帧读 [新增参数](references/reviewed-video-usage.md)（仅精确 Super Vega Pro 的 `return_last_frame=true`，requested_count=1，索引 0 是视频、1 是尾帧，逐份交接）。
- Kling 六个精确 ID 的 `media_operation=native_video` 读 [专用指南](references/kling-native-usage.md)；Wan 原生读 [专用指南](references/wan-native-usage.md)；多阶段读 [组合流程](references/workflows.md)。
- 失败／费用读 [失败指南](references/failure-guide.md)；换模型读 [模型建议](references/model-alternatives.md)；分组读 [线上分组](references/model-groups.md)；宿主／异常／契约见 `../puretokens-update/references/desktop-hosts.md`、`references/behavior-scenarios.json`、`references/execution-contract.json`、`references/task-receipt.json`。
