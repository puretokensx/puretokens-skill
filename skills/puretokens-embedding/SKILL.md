---
name: puretokens-embedding
description: 当前宿主使用 Pure Tokens 连接，用户明确要求将给定文本生成 embedding／向量并保存为 JSONL 时使用。只解释向量、设计检索方案、普通聊天或建设数据库不触发请求。Generate text embeddings to a new JSONL file on Pure Tokens.
---

# Pure Tokens Embedding

宿主绑定与本地失败停止：首次调用前按当前应用或用户明确指定绑定一个 host，全部命令沿用，不从安装目录推断。`active_connection_*`、`workbuddy_*` 或 `host_credential_adapter_unavailable` 本地失败后停止 API 流程，保留用户原任务和已有 task ID；不得自动调用 connection、init、doctor、models 或其他 Skill 探测，不得枚举、更换 `--host` 或借用凭据。仅用户明确重查或有可验证的新依据时，在原 host 检查一次；换宿主须用户明确指定。“继续生成”本身不是重查、换宿主或重提授权；本次未发送不代表此前未提交。

## 标准主流程

1. **校验输入与新输出文件**：确认 1–64 条显式非空文本（单条 ≤32768 字符，总请求 ≤1 MiB，不隐式读文件／URL 或建库；超限先说明拆分次数）、精确审核模型（默认使用 `qwen3.7-text-embedding`，另支持 `qwen3.7-text-embedding-flash`、`voyage-4-large`）及尚不存在的绝对 `.jsonl` 路径（不覆盖已有文件）。未指定文件名时，在已明确且获准写入的工作区／输出目录选择唯一新文件名并告知结果；目录不明确时才询问，不把任意当前工作目录、系统目录或 Skill 安装目录当作输出授权。
2. **同步执行一次**：写权限受限的 UTF-8 JSON（`model`、`input` 数组、`output_file`；仅 Voyage 可加 `input_type=query|document`、`output_dimension=256|512|1024|2048`），解析同级 `../.puretokens-executor/puretokens-api`（Windows 为 `puretokens-api.exe`）执行 `embedding --host <host> --request <绝对路径> --delete-request`。执行器是唯一传输，单次 `POST https://api.puretokensx.com/v1/embeddings`（同步 90 秒，响应 ≤2 MiB，无重试／轮询；不读配置或回退其他工具）。
3. **汇报摘要**：成功文件每行 `{index,dimensions,embedding}`。仅 `ok=true`、`next_step=done`、`output_verified=true` 时报告条数、维度与输出路径，不把向量数组铺满聊天，不宣称已建库。

## 输入与输出

<!-- generated:operations -->
| 用户需求 | 命令与请求 | 返回方式 | 恢复与交付 |
| --- | --- | --- | --- |
| 文本向量 | `embedding`；`model / input / output_file` | 同步；一次请求最多90秒 | 无任务查询或结果找回；不自动重发 |

向量／重排按明确请求保存新的 JSONL／JSON 文件；仅验证成功后报告产物。向量不铺进聊天，重排摘要与文件排序一致；accepted 但 output_verified=false 仍停止，未知提交不证明未处理或未扣费，均不自动重发。
<!-- /generated:operations -->

## 停止条件与按需说明

- `not_submitted` 才可按已明确内容修正请求；`unknown` 或 `accepted` 且 `output_verified=false` 均停止、不自动重发、不声称未扣费，新请求须用户知情决定。失败只报脱敏阶段、原因与下一步，不打印正文／向量／凭据。
- 只问用法读本地说明；查可见模型才交 puretokens-models（`kind=embedding`）。示例按需读 [请求与回执](references/executor-usage.md)，宿主见 [宿主说明](../puretokens-update/references/desktop-hosts.md)，契约与异常见 [执行契约](references/execution-contract.json)、[行为场景](references/behavior-scenarios.json)。
