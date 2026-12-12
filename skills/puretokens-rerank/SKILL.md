---
name: puretokens-rerank
description: 当前宿主使用 Pure Tokens 连接，用户明确要求用重排模型将给定查询与候选文本按相关性排序并保存 JSON 时使用。普通排序、解释重排或只改变已有分数的展示顺序不触发收费请求。Rerank candidate documents for a query and save a new JSON file on Pure Tokens.
---

# Pure Tokens Rerank

宿主绑定与本地失败停止：首次调用前按当前应用或用户明确指定绑定一个 host，全部命令沿用，不从安装目录推断。`active_connection_*`、`workbuddy_*` 或 `host_credential_adapter_unavailable` 本地失败后停止 API 流程，保留用户原任务和已有 task ID；不得自动调用 connection、init、doctor、models 或其他 Skill 探测，不得枚举、更换 `--host` 或借用凭据。仅用户明确重查或有可验证的新依据时，在原 host 检查一次；换宿主须用户明确指定。“继续生成”本身不是重查、换宿主或重提授权；本次未发送不代表此前未提交。

## 标准主流程

1. **校验输入与新输出文件**：确认显式非空 `query`（≤8192 字符）、1–64 条候选字符串（每条 ≤32768 字符，总请求 ≤1 MiB，不隐式读文件／URL；超限先说明拆分次数，跨批不冒充全局重排）、精确模型 `qwen3.7-text-rerank`（可选 `top_n` 为 1..候选数）及尚不存在的绝对 `.json` 路径（不覆盖已有文件）。未指定文件名时，在已明确且获准写入的工作区／输出目录选择唯一新文件名并告知结果；目录不明确时才询问，不把任意当前工作目录、系统目录或 Skill 安装目录当作输出授权。
2. **同步执行一次**：写权限受限的 UTF-8 JSON（`model`、`query`、`documents`、可选 `top_n`、`output_file`），解析同级 `../.puretokens-executor/puretokens-api`（Windows 为 `puretokens-api.exe`）执行 `rerank --host <host> --request <绝对路径> --delete-request`。执行器是唯一传输，单次 `POST https://api.puretokensx.com/v1/rerank`（固定 `return_documents=false`，同步 90 秒，响应 ≤2 MiB，无重试／轮询；不读配置或回退其他工具／Jev／聊天）。
3. **汇报排序摘要**：成功文件为 `{"results":[{"rank":1,"index":0,"relevance_score":0.8}]}`。仅 `ok=true`、`next_step=done`、`output_verified=true` 时报告保存路径与相关性顺序摘要（保留零基原编号与原始分数，不改分、不回显全文）。

## 输入与输出

<!-- generated:operations -->
| 用户需求 | 命令与请求 | 返回方式 | 恢复与交付 |
| --- | --- | --- | --- |
| 文本相关性重排 | `rerank`；`model / query / documents / top_n? / output_file` | 同步；一次请求最多90秒 | 无任务查询或结果找回；不自动重发 |

向量／重排按明确请求保存新的 JSONL／JSON 文件；仅验证成功后报告产物。向量不铺进聊天，重排摘要与文件排序一致；accepted 但 output_verified=false 仍停止，未知提交不证明未处理或未扣费，均不自动重发。
<!-- /generated:operations -->

## 分值与停止条件

- `relevance_score` 不是概率、正确率或跨请求校准分；仅按用户公式重排已有分数时本地计算，不再付费调用。
- `not_submitted` 才可按已明确内容修正请求；`unknown` 或 `accepted` 且 `output_verified=false` 均停止、不自动重发、不声称未扣费，重做前先消除“超时／没文件等于免费”的误解。失败只报脱敏阶段、原因与下一步。
- 只问概念／用法读本地说明；查可见模型才交 puretokens-models（`kind=rerank`）。示例按需读 [请求与回执](references/executor-usage.md)，宿主见 [宿主说明](../puretokens-update/references/desktop-hosts.md)，契约与异常见 [执行契约](references/execution-contract.json)、[行为场景](references/behavior-scenarios.json)。
