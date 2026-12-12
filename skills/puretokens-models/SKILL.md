---
name: puretokens-models
description: 查询当前 Pure Tokens 连接的图片／视频模型、参数、媒体操作，或明确查询音频／Jev／embedding／rerank 模型在认证目录的可见性、精确型号对应哪个线上分组时使用。Query Pure Tokens image/video model schemas, discover visible audio/Jev/embedding/rerank models, or look up model groups.
---

# Pure Tokens Models

宿主绑定与本地失败停止：首次调用前按当前应用或用户明确指定绑定一个 host，全部命令沿用，不从安装目录推断。`active_connection_*`、`workbuddy_*` 或 `host_credential_adapter_unavailable` 本地失败后停止 API 流程，保留用户原任务和已有 task ID；不得自动调用 connection、init、doctor、models 或其他 Skill 探测，不得枚举、更换 `--host` 或借用凭据。仅用户明确重查或有可验证的新依据时，在原 host 检查一次；换宿主须用户明确指定。“继续生成”本身不是重查、换宿主或重提授权；本次未发送不代表此前未提交。

## 标准主流程

解析同级 `../.puretokens-executor/puretokens-api`（Windows 为 `puretokens-api.exe`，不依赖 PATH；唯一传输固定 `https://api.puretokensx.com`，不读配置或回退浏览器）。按查询目标单选一次（不串跑、不做普通生成预检；筛选 JSON 可加 `--delete-request` 自动清理）：
- **图片／视频目录**：`models --host <host>`（可选 `--request <筛选JSON> --delete-request`，单次 `GET https://api.puretokensx.com/v1/media/models`）。筛选支持 `kind`、精确 `model`、`operation` 与 `parameters`，例如 `{"kind":"video","operation":"image_to_video","parameters":{"resolution":"720p"}}`。
- **专用目录（音频／Jev／向量／重排）**：`models --host <host> --request <含 kind=audio|evaluation|embedding|rerank 的JSON> --delete-request`（单次 `GET /v1/models` 并仅与本地已审核精确 ID 取交集；不同类别分别查询）。
- **线上分组**：询问精确型号所属分组或确认权限拒绝后读 [线上分组指引](references/model-groups.md)，调用匿名 `models --groups`（不读凭据）。

## 展示与边界

- **图片／视频**：仅基于返回的 `capabilities`、`input_schema.properties`／`constraints`／`operations` 回答，缺失写“目录未声明”；`constraints` 绝不写入 API body。问“哪个能做 X”先列兼容模型与依据，用户选定后再交给 `puretokens-image`／`puretokens-video`；选型比较按需读 [选型指南](references/selection-guide.md)。不对质量／速度／价格无根据排序，仅问价格不调无报价目录。
- **专用交集范围**：音频支持 `model`／`operation`（`speech`／`transcribe`／`generate`／`music`／`music_sync`／`voice_change`）；Jev 交集 `jev-latest`／`jev-1.13.0`／`jev-preview`；向量交集 `qwen3.7-text-embedding`／`qwen3.7-text-embedding-flash`／`voyage-4-large`；重排交集 `qwen3.7-text-rerank`。目录可见不证明接口上线、权限、价格或质量；未列出不断言下线或分组错误（`input_schema.lifecycle` 是轮询协议）。
- 仅问专项用法读对应本地说明，不联网。线上与本地 profile 差异如实说明，不手改受管 profile；未反映在有效文件中的会话覆盖必须停止。宿主细节见 `../puretokens-update/references/desktop-hosts.md`，契约与异常按需读 `references/execution-contract.json`、`references/behavior-scenarios.json`。
