---
name: puretokens-models
description: 查询当前 Pure Tokens 连接的图片／视频模型、参数、媒体操作，或明确查询音频／Jev／embedding／rerank 模型在认证目录的可见性、精确型号对应哪个线上分组时使用。Query Pure Tokens image/video model schemas, discover visible audio/Jev/embedding/rerank models, or look up model groups.
---

# Pure Tokens Models

宿主绑定与本地失败停止：首次调用前按当前应用或用户明确指定绑定一个 host，全部命令沿用，不从安装目录推断。`active_connection_*`、`workbuddy_*` 或 `host_credential_adapter_unavailable` 本地失败后停止 API 流程，保留用户原任务和已有 task ID；不得自动调用 puretokens-connection、init、doctor、models 或其他 Skill 探测，不得枚举、更换 `--host` 或借用凭据。仅用户明确重查或有可验证的新依据时，在原 host 检查一次；换宿主须用户明确指定。“继续生成”本身不是重查、换宿主或重提授权；本次未发送不代表此前未提交。

## 标准主流程

1. **按查询目标选择单次命令**（不串跑、不先做普通生成预检）：
   - 图片／视频能力与参数：`models --host <host>`（有筛选条件时传 `--request <UTF-8筛选JSON>`，调用一次 `GET https://api.puretokensx.com/v1/media/models`）。
   - 音频／Jev／向量／重排可见模型：`models --host <host> --request <含 kind=audio|evaluation|embedding|rerank 的筛选JSON>`（调用一次 `GET /v1/models` 并与本地审核 ID 取交集）。
   - 精确型号所属线上分组：读 [线上分组指引](references/model-groups.md)，调用匿名 `models --groups`（或 `model-groups`，不读凭据）。
2. **只报返回事实**：按实际返回的精确 ID、capabilities、参数与条件限制展示，缺失写“目录未声明”，清理临时筛选文件；选型比较按需读 [选型指南](references/selection-guide.md)。


从本 SKILL.md 绝对目录解析同级 `../.puretokens-executor/puretokens-api`（Windows 为 `puretokens-api.exe`），不依赖 PATH。仅原生执行器在内存中解析当前宿主连接；不读／展示配置或索 Key，不使用 Computer Use、浏览器或其他传输回退。详细字段见 `references/execution-contract.json`，异常见 `references/behavior-scenarios.json`。仅问某专项用法时读对应 Skill 本地说明，不联网。

## 专用目录查询（音频／Jev／向量／重排）

每次查询只发一次 `GET https://api.puretokensx.com/v1/models`，只列出与本地已审核精确 ID 的交集，不按名称前缀猜能力、不回退媒体目录或静态名单；不同类别分别查询，未限定范围的 `models` 仍只查图片／视频目录。

- **音频**：`{"kind":"audio"}`（可加精确 `model` 或 `operation`：`speech`／`transcribe`／`generate`／`music`／`music_sync`／`voice_change`），返回 `matching_scope=reviewed_audio_models_listed_by_api`。
- **Jev 评估**：`{"kind":"evaluation"}`（可加精确 `model`），与 `jev-latest`、`jev-1.13.0`、`jev-preview` 相交，返回 `reviewed_evaluation_models_listed_by_api`。
- **向量与重排**：`{"kind":"embedding"}`（与 `qwen3.7-text-embedding`、`qwen3.7-text-embedding-flash`、`voyage-4-large` 相交）或 `{"kind":"rerank"}`（与 `qwen3.7-text-rerank` 相交）。

以上结果仅代表本次认证目录可见，不证明固定接口上线、当前权限、价格、实机或质量；没有列出只说明本次未返回，不能断言下线。实际任务交给对应专项 Skill，普通任务不先查 `models`。

## 图片／视频目录查询与展示

- 每次只调用一次 `GET https://api.puretokensx.com/v1/media/models`，不重试、不提交媒体。筛选文件可含 `kind`、精确 `model`、`operation`（如 `image_to_video`、`reference_image_video`、`reference_video`、`reference_audio`、`video_edit`）和 `parameters`，例如 `{"kind":"video","operation":"image_to_video","parameters":{"resolution":"720p"}}`。
- 只基于返回的 `capabilities`、`input_schema.properties`、`input_schema.constraints` 与 `input_schema.operations` 匹配；`constraints` 不是请求字段，绝不写入 API body。不对质量、速度或价格做无根据排序；仅问价格时不调用无报价字段的目录。
- 用户问“哪个能做 X”时先列兼容模型与声明依据，不直接提交生成；用户选定后再交给 `puretokens-image` 或 `puretokens-video`。
- 目录为空或缺失模型时只说明本次未返回，不断言分组错误或模型退役（`input_schema.lifecycle` 是轮询协议而非退役状态）；线上与本地 profile 不一致时说明差异，不手改受管 profile。

## 线上分组与连接边界

询问型号对应分组或确认权限拒绝后读 [线上分组指引](references/model-groups.md) 用 `model-groups`；公开归属不代表当前 Key 权限，缺字段给通用指引、不猜分组名。未反映在有效文件中的会话覆盖必须停止；本地连接未识别／未验证不等于“尚未配置”，宿主细节按需读 `references/desktop-hosts.md`。
