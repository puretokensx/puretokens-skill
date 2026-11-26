# claude-desktop 结果交付

沿用当前宿主绑定和 [通用交付规则](../host-delivery.md)，仅使用符合当前模式和前提的协议。

## Claude Desktop 的本地媒体预览入口

适用模式：本地桌面；媒体：图片、视频。

前提：当前是 Claude Desktop 本地 Code 会话。官方文档只声明用户点击聊天中的本地图片／视频路径可在 Browser pane 打开。

动作：如当前会话另有原生附件工具，优先按通用协议以 `attached` 交付；否则向用户提供已校验原文件的可点击本地路径入口，不承诺聊天已附加媒体，音频能力不从这段文档推断。

确认：仅提供可点击本地路径入口时，执行 `delivered --record <文件> --index <索引> --method path_presented`，如实记录路径交接而不冒充附件；不代用户控制浏览器验证。

依据：Claude Code Desktop 官方 Preview your app：点击图片／视频文件路径打开预览。该入口不是新的 API 传输或本项目附件验收。
- 官方资料：https://code.claude.com/docs/en/desktop#preview-your-app

## 无媒体输出工具时的已校验本地路径交接

适用模式：本地桌面、本地 IDE、本地 CLI／终端、远程执行；媒体：图片、视频、音频。

前提：当前会话未提供原生媒体附件（`attached`）或对话内本地媒体渲染（`rendered_inline`）工具，且执行器已完成原文件字节与格式校验。

动作：保留执行器校验后的绝对路径原文件，向用户给出完整路径（支持链接的面板附 file:// 链接，本机终端可提示不自动执行的系统打开命令；远程会话须明确标明为远端路径），绝不把文件读给模型充当交付，也不声称聊天已附加媒体。

确认：向用户提供已校验路径说明后，执行 `delivered --record <文件> --index <索引> --method path_presented`，如实完成本项记录并推进后续索引，不冒充附件交接或播放验收。

依据：依据当前会话工具 schema 确无媒体输出通道及执行器本地完整性证明；记录等级为 `path_presented`。
