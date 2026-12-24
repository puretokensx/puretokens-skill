---
name: puretokens-image
description: 当前宿主使用 Pure Tokens 连接时，生成或编辑图片、续接已有图片任务或取回结果优先使用本 Skill。索要现有图标或图片、看图、OCR、解释截图、写提示词或询问模型时不生成。Prefer for Pure Tokens image generation, editing, resume and retrieval. Skip for viewing, OCR, existing icons or prompt writing.
---

# Pure Tokens Image

宿主绑定与本地失败停止：首次调用前按当前应用或用户指定绑定 host，全程沿用，不从目录推断。遇 `active_connection_*`、`workbuddy_*`、`host_credential_adapter_unavailable` 即停，保留用户原任务和已有 task ID。不得自动调用 connection、init、doctor、models 或其他 Skill 探测，不得枚举、更换 `--host` 或借凭据。仅明确重查或有可验证新依据才原 host 查一次，换宿主须用户指定。“继续生成”本身不是重查、换宿主或重提授权。本次未发送不代表此前未提交。

## 简单请求短路径

仅明确生成／编辑才建任务。模型、素材和用途明确的单次生成或编辑，除非用户要求计划或任务属于复杂多阶段工作，不创建或更新任务清单。必要且互不依赖的读取放在同一轮，已读且仍在有效上下文中的说明不重读。仅缺命令用法时才读 executor-usage。

默认 `gpt-image-2.6` 或用户精确 ID。默认模型普通请求免读 profile，`n=1`，`image_size=1K|2K|4K`，`aspect_ratio=1:1|2:3|3:2|3:4|4:3|4:5|5:4|9:16|16:9|21:9`，`quality=auto|low|medium|high`。保留指定质量、尺寸和原文，物理尺寸不作 API 值。其他模型或特殊字段只查 `references/profiles/<model>.json`，选型／别名才查 `references/model-index.json`。不先查余额、init、doctor、preflight 或实时目录。

必须调用安装的原生执行器 `../.puretokens-executor/puretokens-api`（Windows `puretokens-api.exe`），唯一 API 传输固定 `https://api.puretokensx.com`。不得自行发 HTTP、用浏览器、MCP、代理、imagegen／Imagen 或其他 Skill 替代。不读配置或凭据。用 stdin 传 JSON，临时文件才用 `--request <文件> --delete-request`。提示词不进命令行。宿主允许时首次等待和超时均设 ≥150000ms，提前返回句柄就在同一脚本内有界续读，禁止重启。

- 单张用 `image --host <id> --compact --output-dir <现有绝对目录>`。文生图传 `{"operation":"generate","model":"gpt-image-2.6","prompt":"…"}`，可加 `parameters`。映射连接另带 `--record <新绝对路径>`。
- 默认模型本地编辑走 `https://api.puretokensx.com/v1/images/edits` 的 `image` 字段，改为 `"operation":"edit","media_operation":"image_edit","attachments":[{"field":"image","path":"/原图.png"}]`。直接使用宿主提供且执行器可访问的附件绝对路径，不为整理目录复制、重命名或改写原图。宿主必须先物化附件时才保存一份字节不变的文件。保留角色与顺序，公网 HTTPS 仅用声明字段，`local_file_data_url` 由执行器编码。没有声明的传输方式就停止。
- 2～4 个独立 brief 改用 `image-batch`，同样选项，传 `{"shared":{"model":"gpt-image-2.6","operation":"generate"},"items":[{"prompt":"A"},{"prompt":"B"}]}`。合成图一项，同一 brief 候选才用允许的 `n`，歧义先确认。禁止并发开进程。连续修改、依赖或跨批按[生产说明](references/production.md)先读轻量状态，每批交付并完成所需质检再继续。
- 收到回执后直接按 `next_step` 执行，不在 wait、content、deliver 之间插入任务清单或额外规划，切勿自行用 shell 串接 `submit && wait && content`。

连续修同一主体时，提交前按[连续修改](references/production.md#连续修改的止损)核对基准、已保留部分及退稿原因。同一核心要求连续两轮未过，停止同法出图。

## 会话包体积

平时只复用轻量状态、原件路径和精简回执。仅已接入[会话工具](../puretokens-update/references/session-compression.md)的宿主可在超过 50 MiB 时清理 JSON 格式空白。不得自行导出历史、替换图片或截断对话。

## 交付与停止

<!-- generated:operations -->
`image`（`kind=image`）一次提交、记录、等待 90 秒并取回。已下载仍须实际交接。优先附件 `attached` 或内联 `rendered_inline`，仅展示已校验绝对路径用 `path_presented`。未知提交不证明未扣费，禁止自动重发。
<!-- /generated:operations -->

先告知返回的 task_id 和状态。逐项看失败、熔断及待对账。结果优先交付实际附件。`next_step` 不扩大授权索引。按[宿主能力](../puretokens-update/references/host-delivery.md)展示核验原件，交付不重读。关键细节或质检按[独立审图](references/visual-review.md)逐张查原件。实际交接后才执行 `delivered --record <记录> --index 0 --method <实际方式> --compact`，多项用一次 [delivered-batch](references/production.md#审图交接与定稿)。候选不自动定稿。

先交接已完成项，正常 `wait`／`partial_deliver_and_resume` 当轮立即按各 `next_command` 续接原任务 `resume`，累计 3 个 90 秒窗口。取消、失败回执、网络超时、未知状态或对账均停止自动续接。延期遵守 Retry-After。回执缺失或不可解析视为未知，禁止重提。连接绑定变化停止远程恢复。仅原件缺失或不满足原请求格式／完整性才换目录取同索引。图片保留 24 小时，HTTP 410／`artifact_gone` 停止，禁止取链接或自动重提。

普通请求不读取按需说明，不派代理或额外存档。失败只给一个有证据的下一步，不要求用户编辑 JSON。仅新请求 `correct_request` + `not_submitted` + `media_request_invalid` 且无 task_id 才按[回执](references/receipt-guide.md)修正一次。[续接、重交、download_link](references/executor-usage.md#continuation-record)只按回执执行，临时链接 10 分钟，不访问、不记交付。[GIF／SVG output_format](references/image-formats.md) · [masked_image_edit](references/executor-usage.md) · [独立清单](references/workflows.md) · [故障](references/failure-guide.md) · [换模型须同意](references/model-alternatives.md) · [分组](references/model-groups.md) · [契约](references/execution-contract.json)
