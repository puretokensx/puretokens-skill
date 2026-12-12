---
name: puretokens-image
description: 当前宿主使用 Pure Tokens 连接时，生成或编辑图片、续接已有图片任务或取回结果优先使用本 Skill。索要现有图标或图片、仅看图、OCR、解释截图、只写提示词或询问模型能力时不提交生成。Use first to generate or edit images, resume image tasks, or retrieve outputs on Pure Tokens; skip for viewing, OCR, existing icons, or prompt writing.
---

# Pure Tokens Image

宿主绑定与本地失败停止：首次调用前按当前应用或用户明确指定绑定一个 host，全部命令沿用，不从安装目录推断。`active_connection_*`、`workbuddy_*` 或 `host_credential_adapter_unavailable` 本地失败后停止 API 流程，保留用户原任务和已有 task ID；不得自动调用 connection、init、doctor、models 或其他 Skill 探测，不得枚举、更换 `--host` 或借用凭据。仅用户明确重查或有可验证的新依据时，在原 host 检查一次；换宿主须用户明确指定。“继续生成”本身不是重查、换宿主或重提授权；本次未发送不代表此前未提交。

## 标准主流程

1. **选模型与省读**：默认 `gpt-image-2.6` 或用户精确 ID（常用参数已内联：`n=1`、`image_size=1K|2K|4K` 默认 `1K`、`aspect_ratio=1:1|2:3|3:2|3:4|4:3|4:5|5:4|9:16|16:9|21:9` 默认 `1:1`、`quality=auto|low|medium|high`、`output_format=jpeg|png|webp|gif|svg` 默认 `jpeg`），常规默认请求无需先读 profile；查完整字段或其他模型只读 `references/profiles/<model>.json`，选型／别名才读 `references/model-index.json`。不先查余额、init、doctor、preflight 或实时目录。
2. **一步生成并自动取回**：必须调用安装的原生执行器 `../.puretokens-executor/puretokens-api`（Windows 为 `puretokens-api.exe`），它是唯一 API 传输，固定请求 `https://api.puretokensx.com`（不得自行发 HTTP 或回退其他媒体 Skill、imagegen／Imagen、MCP、代理、Computer Use／浏览器）。简单 JSON 可直接 stdin heredoc 传入，或写 UTF-8 JSON 后带 `--delete-request` 自动清理临时文件（命令超时 ≥150000ms）：
   - **单张生成／编辑（或同一 brief 用 `n` 出多张候选）**：`image --host <id> --request <文件> --delete-request --output-dir <现有绝对目录>`（可选 `--record <路径>`、`--dry-run`）。
   - **2～4 张独立图片批量生成（如“三个不同国籍的美女”、分别生成多张不同图片）**：单次调用 `image-batch --host <id> --request <文件> --delete-request --output-dir <现有绝对目录>`（可选 `--dry-run`）。请求 JSON 格式为 `{"items":[{...}, ...]}`（仅限 `image`，单批硬上限 4 项）；执行器会先离线全量预检（0 扣费）、按项顺序提交并写各自独立 task record（遇 `401`/`402`/`403`/`429`/`5xx`/网络或未知状态立即熔断停发后续项）、在共享 90 秒窗口内并行轮询并即时下载校验已完成图片，最后统一交接并用各 item 的 `record_path` 执行 `delivered`（未完成项按各自 `next_command` 用 `resume` 续等）。超过 4 张时按 ≤4 张分批，先完成上一批交付再跑下一批。严禁同一轮并发启动多个 `puretokens-api` 进程。
3. **续接与如实交接**：先告知返回的 task_id 和状态；若 `next_step=wait`，按 `next_command` 执行 `resume --host <id> --record <记录> --output-dir <目录>`（默认累计 3 个 90 秒窗口，约 4.5 分钟）。按当前宿主可用方式交接已校验原文件（`attached`／`rendered_inline`／`path_presented`，详见 [客户端交付](../puretokens-update/references/host-delivery.md)）；实际交接后才显式带 `--method` 执行 `delivered`。授权产物交接后结束，不自动审美检查或再生成。

## 触发与意图

<!-- generated:operations -->
| 用户需求 | 命令与请求 | 返回方式 | 恢复与交付 |
| --- | --- | --- | --- |
| 图片生成／编辑 | `image`；`kind=image` | 异步；一步提交并有界等待90秒自动取回 | 原任务 `resume`；按实际等级交接后 `delivered`（`attached`／`rendered_inline`／`path_presented`） |

下载回执本身不等于交接；按当前宿主能力优先原生附件（`attached`）或对话内渲染（`rendered_inline`），无媒体输出工具的终端会话给出已校验绝对路径（`path_presented`）且不冒充附件；文本须展示校验后的结果。未知提交不证明未处理或未扣费，均不自动重发。
<!-- /generated:operations -->

仅明确生成／编辑才建任务；现有图标／图片走宿主检索，看图、OCR、写提示词不调执行器；用法读 puretokens-update，能力交给 puretokens-models；已有任务只续接。

“分别给我 A、B、C 三张图”是三份独立图片：2～4 张独立图片优先使用 `image-batch` 单次调用统一提交并并行取回（详细边界见 [独立图片清单](references/workflows.md#独立图片清单)）；超过 4 张按每批 ≤4 张交付完再做下一批；禁止在同一轮并发起多个独立 `puretokens-api` 进程。“生成包含 A、B、C 的海报”是一份合成图；单张合影还是多张独立图不明确时先一句确认。同一 brief 候选图才用 `n`。编辑／参考保留每图角色及修改范围。

## 简单请求短路径

- 模型、素材和用途明确的单次生成或编辑：「默认参数（或所选 profile）→ `image --output-dir`」。除非用户要求计划或任务属于复杂多阶段工作，不创建或更新任务清单。
- 必要且互不依赖的读取放在同一轮；已读且仍在有效上下文中的说明不重读。仅缺命令用法时才读 executor-usage，与 profile 同轮读取。
- 直接使用宿主提供且执行器可访问的附件绝对路径，不为整理目录复制、重命名或改写原图；宿主必须先物化附件时才保存一份字节不变的文件，不绕过权限或改传输。
- 收到回执后直接按 `next_step` 执行，不在 wait、content、deliver 之间插入任务清单或额外规划；优先使用内置一步式 `image --output-dir`，切勿自行用 shell 串接 `submit && wait && content`。
- `next_step` 不扩大授权；只取用户要求的索引，实际交接后停止，不补取其他未交付项。

## 参数边界与恢复

- **参数与附件**：仅用 profile 声明的字段、值和 `media_operation`；物理尺寸不作 API 值（歧义见 [提示词指南](references/prompt-guide.md)）。`gpt-image-2.6` 本地编辑走 `https://api.puretokensx.com/v1/images/edits`、`media_operation: "image_edit"` 和 `image` 字段；公网参考走 generations 的 `parameters.image`。本地附件仅用声明的 `multipart_file` 或 `local_file_data_url`（传绝对路径由执行器内存编码，不手写 data URL）；公网 HTTPS URL 只进声明字段，不转存或改写成提示词；没有声明的传输方式就停止。提示词／凭据不进命令行，Skill 不读配置或展示凭据。
- **提交与停止**：提交一次，回执缺失／无法解析即提交未知，停止不重提。仅 `correct_request` + `not_submitted` + `media_request_invalid` 且无 task_id，按 [回执说明](references/receipt-guide.md) 本地修正一次拼装，不要求用户编辑 JSON。`ok=true`、`wait_outcome=window_ended` 仍为生成中；取消、失败回执、网络超时、未知状态或对账均停止自动续接，不重置计数。映射连接改变即停止远程续取；无记录续接保留 `next_request`。
- **取回、链接兜底与重交**：按 0..n-1 逐索引取回交接，超限或失败不自动重跑 content。仅 `next_step=download_link` 按 [用法](references/executor-usage.md) 单次取链接，`present_link` 展示有效期后停止（不访问、不算附件、不 delivered）。不用 URL／HTML／手写 SVG 替代原文件；明确重发用 `redeliver` 或 `resume --output-dir`，缺失或不满足原请求格式／完整性才换目录取同索引，详情见 [续接与恢复](references/executor-usage.md#continuation-record)。

## 按需说明

普通请求不读取按需说明；结果优先交付实际附件（无附件工具时给出已校验路径），失败只给一个有证据的下一步，不展示命令／整份 JSON。
- GIF／SVG 明确 `output_format` 读 [格式](references/image-formats.md)；公网图配本地蒙版用 `masked_image_edit` 读 [用法](references/executor-usage.md)。
- 组合读 [组合流程](references/workflows.md)；失败／费用读 [失败指南](references/failure-guide.md)；换模型读 [模型建议](references/model-alternatives.md)（同意后才新建任务）；分组读 [线上分组](references/model-groups.md)；宿主／异常／契约见 `../puretokens-update/references/desktop-hosts.md`、`references/behavior-scenarios.json`、`references/execution-contract.json`、`references/task-receipt.json`。
