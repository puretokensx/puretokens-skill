# codex 结果交付

沿用当前宿主绑定和 [通用交付规则](../host-delivery.md)，仅使用符合当前模式和前提的协议。

## Codex Desktop 的本地媒体消息

适用模式：本地桌面；媒体：图片、视频、音频。

前提：当前 Codex Desktop 会话明确声明以 Markdown 图片语法展示本地图片、视频或音频；这是当前应用的条件协议，不推广至 Codex CLI、IDE 或远程执行模式。

动作：在用户可见回复中发出 ![图片](/absolute/output.png)、![视频](/absolute/output.mp4) 或 ![音频](/absolute/output.mp3)，路径必须来自本次已校验结果，使用真实绝对路径；有原生预览或附件工具时按其 schema 使用。

确认：发出当前应用声明支持的本地媒体语法后，执行 `delivered --record <文件> --index <索引> --method rendered_inline`（有原生附件工具时用 `attached`）；不能据此声称用户已经打开或播放。

依据：Codex Desktop 当前会话注入的 Images/Visuals/Files 协议；未得到这一声明的会话使用通用原生文件协议或本地路径协议。公开通用文档不作为此格式的静态保证。

## Codex CLI 与 IDE 的本地路径交接

适用模式：本地 CLI／终端、本地 IDE；媒体：图片、视频、音频。

前提：当前是 Codex CLI 终端或未声明本地媒体内嵌协议的 IDE 会话。

动作：与 Codex Desktop 的内嵌协议区分：不在纯文本终端用 Markdown 图片语法伪装播放音视频。直接给出已校验原文件的绝对路径与格式信息，可附不自动执行的本机打开命令提示。

确认：向用户输出已校验路径后，执行 `delivered --record <文件> --index <索引> --method path_presented`；仅当前会话明确注入 Desktop 媒体协议时才使用 `rendered_inline`。

依据：依据当前 Codex CLI／IDE 会话工具与协议边界，如实区分终端路径交接与桌面内嵌展示。

## 无媒体输出工具时的已校验本地路径交接

适用模式：本地桌面、本地 IDE、本地 CLI／终端、远程执行；媒体：图片、视频、音频。

前提：当前会话未提供原生媒体附件（`attached`）或对话内本地媒体渲染（`rendered_inline`）工具，且执行器已完成原文件字节与格式校验。

动作：保留执行器校验后的绝对路径原文件，向用户给出完整路径（支持链接的面板附 file:// 链接，本机终端可提示不自动执行的系统打开命令；远程会话须明确标明为远端路径），绝不把文件读给模型充当交付，也不声称聊天已附加媒体。

确认：向用户提供已校验路径说明后，执行 `delivered --record <文件> --index <索引> --method path_presented`，如实完成本项记录并推进后续索引，不冒充附件交接或播放验收。

依据：依据当前会话工具 schema 确无媒体输出通道及执行器本地完整性证明；记录等级为 `path_presented`。
