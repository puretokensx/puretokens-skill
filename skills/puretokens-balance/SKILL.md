---
name: puretokens-balance
description: 查询当前 Pure Tokens 连接的账户钱包余额、当前 Key 剩余额度，或询问消费记录和额度范围差异时使用。Check Pure Tokens wallet balance, API key remaining allowance, or usage log guidance.
---

# Pure Tokens Balance

宿主绑定与本地失败停止：首次调用前按当前应用或用户明确指定绑定一个 host，全部命令沿用，不从安装目录推断。`active_connection_*`、`workbuddy_*` 或 `host_credential_adapter_unavailable` 本地失败后停止 API 流程，保留用户原任务和已有 task ID；不得自动调用 connection、init、doctor、models 或其他 Skill 探测，不得枚举、更换 `--host` 或借用凭据。仅用户明确重查或有可验证的新依据时，在原 host 检查一次；换宿主须用户明确指定。“继续生成”本身不是重查、换宿主或重提授权；本次未发送不代表此前未提交。

## 标准主流程

1. **分流**：仅询问消费记录入口或额度范围差异时直接按下方说明回答，不调执行器、不联网。
2. **执行一次查询**：解析同级 `../.puretokens-executor/puretokens-api`（Windows 为 `puretokens-api.exe`，不依赖 PATH），调用 `balance --host <host>`。执行器复用现有 API Key（内存补齐 `sk-` 前缀，不改配置）先请求 `GET https://console.puretokensx.com/api/product/console/api-keys/usage`，成功后再匿名请求 `GET https://console.puretokensx.com/api/product/console/status` 换算 USD；共用 30 秒截止时间，无重试、无需 Web 登录态或浏览器。其他 API Skill 固定 `https://api.puretokensx.com` 不变。
3. **一行展示**：按 `result.remaining`、`unit` 与 `scope` 默认只回复一行（按用户当前对话语言回复同等语义，不向非中文用户硬套中文句式；不输出 JSON／配置／长技术说明）：
   - `account_wallet`：**当前账户钱包余额：10.00 USD。**
   - `key_allowance`：**当前 Key 剩余额度：10.00 USD（不代表账户钱包余额）。**
   非零且小于 0.01 显示“低于 0.01 USD”，负值如实说明欠额；仅用户要求详情时补充 `used`／`total`。

## 范围与消费记录

- `unlimited_quota=true` 返回账户钱包余额，false 返回当前 Key 额度；不含订阅套餐额度。仅用户问总可用、订阅或金额差异时解释并提供 [Pure Tokens 官网 · 钱包](https://console.puretokensx.com/wallet)（仅供用户自行访问，不浏览器代查）。
- 余额按 `total_available` 与公开 `quota_per_unit` 换算，不再减已用、不使用旧 billing 接口或 `100000000` 占位值；不猜人民币金额，不为每次生成自动查余额。
- 用户主动问消费明细或某次扣费时提供 [Pure Tokens 官网 · 使用记录](https://console.puretokensx.com/usage-logs)，按时间与模型核对；不用余额差推断扣费，不承诺退款。

## 失败与边界

- 失败只读结构化回执，不重试、不估算填零、不索 Key。401／403 仅表示余额接口拒绝，若生图／视频连接可用则说明“余额查询被拒绝（状态码），但生图连接可用，请保留现有配置并向 Pure Tokens 反馈”。本地诊断码（`balance_usage_auth_rejected`、`balance_usage_unavailable`、`balance_unit_metadata_unavailable`）默认用自然语言解释，排查时才给出；缺换算信息时引导稍后重试或到官网查看。
- 额度／余额不足按分类说明并提供 [Pure Tokens 官网 · 钱包充值](https://console.puretokensx.com/wallet)（额度不足同时提醒检查 Key 限额）。官网链接仅在当前对话正常且有明确依据时提供。
- 未反映在有效文件中的会话覆盖必须停止；本地连接未识别／未验证不等于“尚未配置”。宿主细节见 `../puretokens-update/references/desktop-hosts.md`，契约与异常按需读 `references/execution-contract.json`、`references/behavior-scenarios.json`。
