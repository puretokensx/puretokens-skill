---
name: puretokens-image
description: 当前宿主使用 Pure Tokens 连接时，生成或编辑图片、续接已有图片任务或取回结果优先使用本 Skill。索要现有图标或图片、仅看图、OCR、解释截图、只写提示词或询问模型能力时不提交生成。Use first to generate or edit images, resume image tasks, or retrieve outputs on Pure Tokens; skip for viewing, OCR, existing icons, or prompt writing.
---

# Pure Tokens Image

宿主绑定与本地失败停止：首次调用前按当前应用或用户明确指定绑定一个 host，全部命令沿用，不从安装目录推断。`active_connection_*`、`workbuddy_*` 或 `host_credential_adapter_unavailable` 本地失败后停止 API 流程，保留用户原任务和已有 task ID；不得自动调用 puretokens-connection、init、doctor、models 或其他 Skill 探测，不得枚举、更换 `--host` 或借用凭据。仅用户明确重查或有可验证的新依据时，在原 host 检查一次；换宿主须用户明确指定。“继续生成”本身不是重查、换宿主或重提授权；本次未发送不代表此前未提交。

## 标准主流程

1. **绑定宿主与选 profile**：固定当前 `--host <id>`；默认 `gpt-image-2.6` 或用户精确 ID 只读 `references/profiles/<model>.json`（选型／别名才读 `references/model-index.json`）。
2. **一步生成并自动取回**：用宿主文件工具写 UTF-8 JSON，调用 `../.puretokens-executor/puretokens-api`（Windows 为 `puretokens-api.exe`）执行 `image --host <id> --request <文件> --output-dir <现有绝对目录>`（可选 `--record <路径>`、`--dry-run` 仅预检；命令超时设 ≥150000ms）。执行器会先提交一次并立刻落盘任务记录，在 90 秒窗口内等待并自动下载校验结果；清理临时请求文件。
3. **如仍在生成则续接**：若回执 `next_step=wait`，按 `next_command` 执行 `resume --host <id> --record <记录> --output-dir <目录>`（默认最多 3 个 90 秒窗口；兼容旧分步 `submit`/`wait`/`content`）。
4. **如实交接**：按当前宿主可用方式交接已校验原文件（原生附件 `attached`／对话内渲染 `rendered_inline`／已校验本地路径 `path_presented`）；授权产物交接后结束，不自动审美检查或再生成。使用分步流程时，实际交接后才显式带 `--method` 执行 `delivered`。


## 触发与意图

<!-- generated:operations -->
| 用户需求 | 命令与请求 | 返回方式 | 恢复与交付 |
| --- | --- | --- | --- |
| 图片生成／编辑 | `image`；`kind=image` | 异步；一步提交并有界等待90秒自动取回（兼容 `submit`） | 原任务 `resume`；按实际等级交接后 `delivered`（`attached`／`rendered_inline`／`path_presented`） |

下载回执本身不等于交接；按当前宿主能力优先原生附件（`attached`）或对话内渲染（`rendered_inline`），无媒体输出工具的终端会话给出已校验绝对路径（`path_presented`）且不冒充附件；文本须展示校验后的结果。未知提交不证明未处理或未扣费，均不自动重发。
<!-- /generated:operations -->

仅明确生成／编辑才建任务。现有图标／图片走宿主检索；未找到不授权重画，生成图不冒充官方资源。看图、OCR、解释报错、写提示词不调执行器；用法读 puretokens-update，能力交给 puretokens-models。附件／模型名不是生成授权；已有任务只续接。

“分别给我 A、B、C 的 icon”是三份独立图片，按 [独立图片清单](references/workflows.md#独立图片清单) 逐项串行记录、生成和交付（不在同一轮并发调用多个执行器）；“生成包含 A、B、C 的海报”是一份合成产物。同一 brief 候选图才用 `n`；明确要求不追问、不漏项、不擅自拼接或拆分。编辑／参考保留每图角色及修改范围，本地用声明的 `image_edit`，公网用声明的 JSON 字段。

## 简单请求短路径

- 模型、素材和用途明确的单次生成或编辑：「所选 profile → 请求文件 → `image --output-dir`」。除非用户要求计划或任务属于复杂多阶段工作，不创建或更新任务清单。
- 必要且互不依赖的读取放在同一轮；已读且仍在有效上下文中的说明不重读。仅缺命令用法时才读 executor-usage，与 profile 同轮读取。
- 直接使用宿主提供且执行器可访问的附件绝对路径，不为整理目录复制、重命名或改写原图；宿主必须先物化附件时才保存一份字节不变的文件，不绕过权限或改传输。
- 收到回执后直接按 `next_step` 执行，不在 wait、content、deliver 之间插入任务清单或额外规划；先报告回执，检查结果和停止条件。优先使用内置一步式 `image --output-dir`（内部先落盘记录再等待取回），切勿自行用 shell 串接 `submit && wait && content`。
- `next_step` 不扩大授权；只取用户要求的索引，实际交接后停止，不补取其他未交付项。

## 执行边界与提交

必须调用安装的原生执行器；它是唯一 API 传输，固定请求 `https://api.puretokensx.com`。不得自行发 HTTP，或回退其他媒体 Skill、imagegen／Imagen、MCP、代理、Computer Use／浏览器。Skill 不读配置、不传或展示凭据、不新增用户运行环境。模式／交付不明才读 [客户端交付](references/host-delivery.md)。宿主明确无法提供所需输入附件字节时提交前停止；未反映在有效连接文件中的会话覆盖必须停止。

1. 默认 `gpt-image-2.6` 或用户精确 ID：只读 `references/profiles/<model>.json`，选型／别名才读 `references/model-index.json`。不先查余额、init、doctor、preflight 或实时目录。未知精确 ID 纯文本只传 model/prompt。
2. 仅用 profile 声明的字段、值、operation；文案逐字保留，物理尺寸不作 API 值（歧义见 [提示词指南](references/prompt-guide.md)）。`gpt-image-2.6` 本地编辑用 `https://api.puretokensx.com/v1/images/edits`、`media_operation: "image_edit"` 和 `image` 字段；公网参考用 generations 的 `parameters.image`。
3. 本地附件仅用声明的 `multipart_file` 或 `local_file_data_url`（传原始绝对路径，由执行器内存编码，不手写 data URL）；公网 HTTPS URL 只进声明字段，不转存或改写成提示词；没有声明的传输方式就停止。
4. 请求含 kind=`image`、operation=`generate`／`edit`、model、prompt、parameters（附件加 media_operation 与 attachments），提示词／凭据不进命令行；示例见 [用法](references/executor-usage.md)。

## 同任务完成交付

记录不含 prompt、凭据、参考 URL 或媒体字节；映射连接改变即停止远程续取。无记录续接保留 `next_request`（含 task_id、original_operation、model、确认数量、安全参数、retry_not_before、wait_windows_completed）。

- **提交与修正**：提交一次，先告知返回的 task_id 和状态，再按 `next_step`／`next_command` 继续；回执缺失／无法解析即提交未知，清理临时请求后停止，不重提、不猜扣费。仅 `correct_request` + `not_submitted` + `media_request_invalid` 且无 task_id，按 `references/receipt-guide.md` 本地修正一次拼装，不要求用户编辑 JSON。
- **窗口与停止**：`ok=true`、`wait_outcome=window_ended` 仍为生成中；仅 `next_step=wait` 可自动续接，默认累计 3 个 90 秒窗口（约 4.5 分钟）、retry_deferred 或 await_user 时暂停。取消、失败回执、网络超时、未知状态或对账均停止自动续接，不重置计数。
- **取回与链接兜底**：按 0..n-1 逐索引取回并交接后再取下一个；超限或失败不自动重跑 content。仅 `next_step=download_link` 按 [用法](references/executor-usage.md) 单次取链接，`present_link` 展示有效期后停止，不访问、不算附件、不 delivered。
- **交接与重交**：优先原生附件或内嵌展示，无媒体输出工具时按 `path_presented` 给出已校验本地路径（见 [客户端交付](references/host-delivery.md)），不用 URL／HTML／手写 SVG 替代；实际交接后才显式带 `--method` 执行 `delivered`，授权产物交接后结束，不自动审美检查或再生成。明确重发用 `redeliver` 或 `resume --output-dir`，缺失或不满足原请求格式／完整性才按授权换目录取同索引，详情读 [续接与恢复](references/executor-usage.md#continuation-record)。

## 按需说明

普通请求不读取按需说明。结果优先交付实际附件（无附件工具时如实给出已校验路径）；失败只给一个有证据的下一步，不展示命令／整份 JSON；解释含义才读 [回执说明](references/receipt-guide.md)。

- GIF／SVG：读 [格式](references/image-formats.md)，明确 `output_format`。公网图配本地蒙版：读 [用法](references/executor-usage.md) 用 `masked_image_edit`。
- 组合需求读 [组合流程](references/workflows.md)；失败／费用读 [失败指南](references/failure-guide.md)；明确失败后换模型读 [模型建议](references/model-alternatives.md)（同意后才新建任务）；权限／分组读 [线上分组](references/model-groups.md)。
- 宿主限制见 `references/desktop-hosts.md`，复杂异常见 `references/behavior-scenarios.json`，契约见 `references/execution-contract.json`、`references/task-receipt.json`。
