---
name: puretokens-update
description: 用户询问 Pure Tokens 是什么、有什么用、怎么开始、网页与 Switch／Skills 的区别，或要求安装、升级、检查版本、检查当前连接、验证认证、诊断安装和了解 Skills 用法时使用。Install, update, check version, verify connection/auth, inspect installation, or read Pure Tokens Skills help and getting-started guides.
---

# Pure Tokens Update

宿主绑定与本地失败停止：首次调用前按当前应用或用户明确指定绑定一个 host，全部命令沿用，不从安装目录推断。`active_connection_*`、`workbuddy_*` 或 `host_credential_adapter_unavailable` 本地失败后停止 API 流程，保留用户原任务和已有 task ID；不得自动调用 puretokens-connection、init、doctor、models 或其他 Skill 探测，不得枚举、更换 `--host` 或借用凭据。仅用户明确重查或有可验证的新依据时，在原 host 检查一次；换宿主须用户明确指定。“继续生成”本身不是重查、换宿主或重提授权；本次未发送不代表此前未提交。

## 标准主流程

1. **按意图单选入口**（不串跑）：产品介绍／怎么开始／用法 → 只读 `references/usage-guide.md` 简答结束（零命令、零联网）；核验公开身份 → `puretokens-connection`；检查当前连接／认证 → 一次 `init`；检查文件／事务 → `install-inspect`；排查加载位置 → `doctor`。
2. **安装或更新**：已安装本版用 `../.puretokens-executor/puretokens-skill-fetch.sh`（Windows `.ps1`）；首次安装按 `references/release-download.md` 从官方匿名 Releases API 下载稳定 fetch，校验 size 与 SHA-256 digest 后带 `--release-metadata`／`-ReleaseMetadata` 执行一次。
3. **宿主识别与汇报**：已知 host 直接传 `--host`／`-Host`，未知时让 fetch 自动识别（仅 `current_host_unconfirmed` 询问一次）；汇总实际 host、版本与 init 结果，不另跑重复检查或体验任务。


只响应主动的安装、升级、检查或帮助请求；普通媒体生成不自动更新、初始化或诊断。静态介绍不承诺最新模型、分组、价格或账户权限；异常时才读 `references/behavior-scenarios.json`。

## 检查、安装和更新

直接使用官方 fetch，不先下载在线 README 或 `raw.githubusercontent.com`，不委托通用 skill-installer、CUA 或浏览器兜底，不在正常安装中审计整份脚本、探测 PowerShell、重复核对清单或创建 probe／shim／Python 补丁。

安装需当前会话命令、HTTPS 与临时／目标目录写权限；不默认要求完全访问。fetch 未启动报“安装尚未开始”；下载失败报“安装未完成”，保留 stage、error_code、非零 http_status（0 不代表 403），不暴露原始异常或配置，Agent 不自行追加重试。权限与恢复细则按需读 `references/install-permissions.md`：仅 `recovery_status=restored` 才确认恢复；同一个失败只说明已确认结果和一个由 `next_step` 支持的下一步。

同步后脚本自动跑一次同宿主 init；失败报“安装已完成，连接验证未完成”，不回滚、不重装。已有结果不另跑一次 init。

```text
macOS/Linux: sh <fetch脚本绝对路径> check-update --host <当前宿主ID>
macOS/Linux: sh <fetch脚本绝对路径> install
macOS/Linux: sh <fetch脚本绝对路径> update --host <当前宿主ID>
Windows: powershell.exe -NoProfile -ExecutionPolicy Bypass -File <fetch脚本绝对路径> check-update -Host <当前宿主ID>
```

Windows 的 install／update 替换子命令即可；ExecutionPolicy 仅作用于当前进程。

宿主 ID 为 claude-code、codex、workbuddy、gemini-cli、grok-build、opencode、trae、claude-desktop、dsh-desktop、deepseek-harness、minimax-code、zcode、kimi-code、qoder、pi、hermes、evox、vscode、octop、oh-my-pi、minimax-code-cli、qwen-code、codebuddy-code、copilot-cli、factory-droid、mimo-coder、paseo；自动识别不了时才询问。自定义路径同时传 `--target`／`-Target` 绝对目录并保留 host，Octop 必须指定工作区目标；其他任意支持 Skill 的第三方客户端也可传入自定义小写宿主 ID（`[a-z0-9][a-z0-9-]{0,63}`）并配合 `--target`／`-Target` 绝对目录安装，之后在本机终端运行 `puretokens-api auth set --host <id>` 录入 Key 即可。普通安装只用已校验稳定发布资产，不回退 main 或源码归档；维护者明确指定本地检出时可执行 sync。

`check-update` 只比较版本。同版 install／update 仅在执行器校验和与全部受管清单（十二份）通过且无未完成事务时返回 `already current and verified`：不下载 ZIP、不写入、不 init。缺失、修改或未完成事务停止并保留现场；明确检查才读 `references/installation-recovery.md` 跑只读 `install-inspect`，明确修复才跑官方 `repair`。

sync 独占管理锁、事务与 `.puretokens-managed.json`（十一个通用 Skill、一个平台执行器与当前系统脚本），不检查或迁移旧插件，不修改用户配置。收到 `Pure Tokens Skills <版本> synchronized with the native API executor at <目录>` 才报本次同步完成；`cleanup_status: pending` 单独说明，不改报失败。

## 初始化与诊断

解析同级 `../.puretokens-executor/puretokens-api`（Windows 为 `puretokens-api.exe`）。`init --host <host-id>` 请求固定 `https://api.puretokensx.com/v1` 与 `/v1/media/models`（最多两次只读请求共用 20 秒预算，无重试、无付费任务）；仅 `configuration_status=verified` 且 `api_identity_confirmed`、`credential_verified` 均为 true 时认证通过。`doctor --host <host-id>` 额外检查当前宿主已知目录的版本／重复项。

仅执行器在内存中读取当前宿主有效连接；未反映在有效文件中的会话覆盖必须停止。连接未识别／未验证不等于“尚未配置”，保留现有连接，不索取 Key；宿主目录细节见 `references/desktop-hosts.md`，契约见 `references/execution-contract.json`。
