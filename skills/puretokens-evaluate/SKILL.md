---
name: puretokens-evaluate
description: 当前宿主使用 Pure Tokens 连接，用户要求用 Jev／JEV／TypeSafe 对文本或结构化文本做分类、选项选择、按标准评分或是否判断时使用。仅解释概念、设计评估标准、看图、生成媒体或普通聊天不触发付费评估。Evaluate text with Jev / TypeSafe choice, score, or yes/no questions on Pure Tokens.
---

# Pure Tokens Evaluate

宿主绑定与本地失败停止：首次调用前按当前应用或用户明确指定绑定一个 host，全部命令沿用，不从安装目录推断。`active_connection_*`、`workbuddy_*` 或 `host_credential_adapter_unavailable` 本地失败后停止 API 流程，保留用户原任务和已有 task ID；不得自动调用 connection、init、doctor、models 或其他 Skill 探测，不得枚举、更换 `--host` 或借用凭据。仅用户明确重查或有可验证的新依据时，在原 host 检查一次；换宿主须用户明确指定。“继续生成”本身不是重查、换宿主或重提授权；本次未发送不代表此前未提交。

## 标准主流程

1. **绑定宿主与合并问题**：固定 `--host <id>`，默认模型 `jev-latest`（另支持精确 `jev-1.13.0`、`jev-preview`，不把 `jev` 当 API ID）。把同一文本 `state` 的独立判断合并到一次请求（本地上限 1 MiB、64 题、JSON 深度 32；超限先说明拆分与次数，不静默截断）。
2. **同步执行一次**：写权限受限的 UTF-8 JSON（仅含 `model`、`state`、`questions`），解析同级 `../.puretokens-executor/puretokens-api`（Windows 为 `puretokens-api.exe`）执行 `evaluate --host <host> --request <绝对路径> --delete-request`。执行器是唯一传输，单次 `POST https://api.puretokensx.com/typesafe/v1/systemone`（同步最多 90 秒，无 task_id／轮询／重试；不读配置、不回退其他工具或 Skill）。
3. **展示结果**：仅 `next_step=done` 展示校验后的数值／选项：choice 报选项与概率，score 报分数与原档位（0 起可小数），noul 报“是”的概率（不私自设 0.5 阈值）。`confidence` 非已验证正确率，不能据此触发外部操作。

## 适用范围与题型

<!-- generated:operations -->
| 用户需求 | 命令与请求 | 返回方式 | 恢复与交付 |
| --- | --- | --- | --- |
| Jev 文本评估 | `evaluate`；`model / state / questions` | 同步；一次请求最多90秒 | 无任务查询或结果找回；不自动重发 |

仅展示通过校验的文本／结构化结果；未知提交不证明未处理或未扣费，均不自动重发。
<!-- /generated:operations -->

| 需求 | 类型 | 必需信息 |
| --- | --- | --- |
| 分类／选候选项 | `choice` | 1–255 个明确选项（含义清晰时描述可为 null） |
| 按标准评分 | `score` | 2–10 档从低到高标准 |
| 是否判断 | `noul` | 明确是／否问题（可描述 true／false） |

只接受文本／结构化文本；不评估图片／视频／音频，不做 OCR 冒充看原件。保留指定文案与档位顺序，不擅自添标准；仅调整已有分数权重／排序时本地计算并标明派生，不再付费调用。只问用法读本地说明，查可用模型交给 puretokens-models。

## 停止条件与按需说明

- 批量请求在用户有限范围内串行逐项执行，先说明条数与预计次数，遇失败／取消立即停止；继续时只跑未尝试项。
- `submission_outcome=unknown` 不能声称未扣费，不自动重提；用户要求重做前先说明可能再次计费。
- 宿主／交付见 [客户端交付](../puretokens-update/references/host-delivery.md)（Jev 直接展示文本，无需附件工具）；示例按需读 [命令与请求示例](references/executor-usage.md)，回执读 [回执说明](references/receipt-guide.md)，契约与异常见 `references/execution-contract.json`、`references/behavior-scenarios.json`。
