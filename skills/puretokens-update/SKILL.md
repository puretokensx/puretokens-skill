---
name: puretokens-update
description: 用户询问 Pure Tokens 是什么、有什么用、怎么开始、网页与 Switch／Skills 的区别，或要求安装、升级、检查版本、检查当前连接、验证认证、诊断安装和了解 Skills 用法时使用。Install, update, check version, verify connection/auth, inspect installation, or read Pure Tokens Skills help and getting-started guides.
---

# Pure Tokens Update

宿主绑定与本地失败停止：首次调用前按当前应用或用户指定绑定 host，全程沿用，不从目录推断。遇 `active_connection_*`、`workbuddy_*`、`host_credential_adapter_unavailable` 即停，保留用户原任务和已有 task ID。不得自动调用 connection、init、doctor、models 或其他 Skill 探测，不得枚举、更换 `--host` 或借凭据。仅明确重查或有可验证新依据才原 host 查一次，换宿主须用户指定。“继续生成”本身不是重查、换宿主或重提授权。本次未发送不代表此前未提交。

## 标准主流程

只响应主动的安装、升级、检查或帮助请求；普通媒体生成不自动更新、初始化或诊断。按意图单选入口（不串跑）：
1. **介绍／入门／用法**：只读 `references/usage-guide.md` 简答结束（零命令、零联网；静态介绍不承诺最新模型／分组／价格／权限）。
2. **会话包体积优化**：仅宿主已获授权且支持导出并采用请求快照时，按 [会话工具](references/session-compression.md) 使用离线 `session-compress`。超过 50 MiB 只清理 JSON 格式空白，仍超限则停止替换。不得自行读取历史或声称能拦截客户端流量。
3. **核验公开身份**：运行一次 `connection --host <host>`；**检查当前连接／认证**：运行一次 `init`（不先跑 `connection` 再重复 `init`）；**检查文件／事务**：`install-inspect`；**排查加载位置**：`doctor`。
4. **安装或更新**：已安装本版用同级 `../.puretokens-executor/puretokens-skill-fetch.sh`（Windows `.ps1`）；首次安装按 `references/release-download.md` 优先从 GitHub 稳定 API 取 fetch，网络、TLS 握手或 5xx 故障时才用 Console。验证大小和 SHA-256 后执行一次。GitHub 路线可复用 `--release-metadata`／`-ReleaseMetadata`。不下载在线 README 或 `raw.githubusercontent.com`，不委托通用 installer／CUA／浏览器，不创建 probe／shim 补丁。

## 检查、安装和更新

```text
macOS/Linux: sh <fetch脚本绝对路径> check-update --host <当前宿主ID>
macOS/Linux: sh <fetch脚本绝对路径> install
macOS/Linux: sh <fetch脚本绝对路径> update --host <当前宿主ID>
Windows: powershell.exe -NoProfile -ExecutionPolicy Bypass -File <fetch脚本绝对路径> check-update -Host <当前宿主ID>
```

Windows 的 install／update 替换子命令即可。已知 host 直接传 `--host`／`-Host`，未知时让 fetch 自动识别（仅 `current_host_unconfirmed` 询问一次）。

宿主 ID 为 claude-code、codex、workbuddy、gemini-cli、grok-build、opencode、trae、claude-desktop、dsh-desktop、deepseek-harness、minimax-code、zcode、kimi-code、qoder、pi、hermes、evox、vscode、octop、oh-my-pi、minimax-code-cli、qwen-code、codebuddy-code、copilot-cli、factory-droid、mimo-coder、paseo；自动识别不了时才询问。自定义路径同时传 `--target`／`-Target` 绝对目录并保留 host（Octop 必须指定工作区目标）；任意第三方客户端也可传自定义小写宿主 ID（`[a-z0-9][a-z0-9-]{0,63}`）配合 `--target` 安装，再在本机终端运行 `puretokens-api auth set`（可省略 `--host`，交互提示支持中文别名或回车默认 `custom`）录入 Key。普通安装只用稳定发布资产，不回退 main 或源码归档；维护者指定本地检出时可用 sync。

- **幂等与恢复**：`check-update` 只比版本；同版 install／update 在执行器校验和与 11 份受管清单通过且无未完成事务时返回 `already current and verified`（不下载 ZIP、不写入、不 init）。缺失／修改／未完成事务停止并保留现场；检查读 `references/installation-recovery.md` 跑只读 `install-inspect`，修复跑官方 `repair`。收到 `Pure Tokens Skills <版本> synchronized with the native API executor at <目录>` 才报完成；`cleanup_status: pending` 单独说明，不改报失败。
- **失败与 init**：fetch 未启动报“安装尚未开始”；下载失败报“安装未完成”，保留 stage、error_code、非零 http_status，不自行重试（权限与恢复见 `references/install-permissions.md`，仅 `recovery_status=restored` 确认恢复；失败只给一个由 `next_step` 支持的下一步）。同步后脚本自动跑一次同宿主 init，已有结果不另跑一次 init；init 失败报“安装已完成，连接验证未完成”，不回滚重装。

## 初始化与诊断

解析同级 `../.puretokens-executor/puretokens-api`（Windows 为 `puretokens-api.exe`）。
- **`connection --host <host-id>`**（仅用户明确核验固定 API 公开身份标识时单次 `GET https://api.puretokensx.com/v1`，无重试）：仅当返回同时满足 `status="ok"`、`name="Pure Tokens API"`、`base_url="/v1"` 时确认公开身份（说明未验证凭据、余额或模型权限）；否则报无法确认，不归因于用户配置或要求换 Key（以上汇报均按用户当前对话语言回复同等语义，不向非中文用户硬套中文句式）。
- **`init --host <host-id>`**：请求固定 `https://api.puretokensx.com/v1` 与 `/v1/media/models`（最多两次只读请求共用 20 秒预算，无重试、无付费任务）；仅 `configuration_status=verified` 且 `api_identity_confirmed`、`credential_verified` 均为 true 时认证通过。`doctor --host <host-id>` 额外检查当前宿主目录的版本／重复项。

仅执行器在内存中读取当前宿主有效连接；未反映在有效文件中的会话覆盖必须停止。连接未识别／未验证不等于“尚未配置”，保留现有连接、不索 Key；宿主见 `references/desktop-hosts.md`，契约与异常见 `references/execution-contract.json`、`references/behavior-scenarios.json`。
