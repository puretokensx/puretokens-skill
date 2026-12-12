# vscode 结果交付

沿用当前宿主绑定和 [通用交付规则](../host-delivery.md)，仅使用符合当前模式和前提的协议。

## VS Code 的原生 artifacts 工具

适用模式：本地 IDE；媒体：图片、视频。

前提：当前聊天确实提供 artifacts 工具且接受当前工作区的本地文件。官方页面将其标为 Preview；功能入口或工具不可用时，不虚构调用。

动作：按实际工具 schema 提交校验后的本地图片或视频。工具每次更新会替换当前 artifacts 列表，更新时保留本次任务已经展示的其他文件；不把用户输入图片功能当作输出交付能力。

确认：工具确认文件已进入 artifacts／媒体展示后，执行 `delivered --record <文件> --index <索引> --method rendered_inline`；不可用时改按已校验本地路径协议以 `path_presented` 记账。音频仍使用当前会话明确提供的原生能力或本地路径协议。

依据：VS Code 官方 Artifacts 页面：图片和视频 carousel、内置 artifacts 工具、每次更新替换列表。文档说明不是本项目实机验收。
- 官方资料：https://code.visualstudio.com/docs/agents/run/artifacts

## 无媒体输出工具时的已校验本地路径交接

适用模式：本地桌面、本地 IDE、本地 CLI／终端、远程执行；媒体：图片、视频、音频。

前提：当前会话未提供原生媒体附件（`attached`）或对话内本地媒体渲染（`rendered_inline`）工具，且执行器已完成原文件字节与格式校验。

动作：保留执行器校验后的绝对路径原文件，向用户给出完整路径（支持链接的面板附 file:// 链接，本机终端可提示不自动执行的系统打开命令；远程会话须明确标明为远端路径），绝不把文件读给模型充当交付，也不声称聊天已附加媒体。

确认：向用户提供已校验路径说明后，执行 `delivered --record <文件> --index <索引> --method path_presented`，如实完成本项记录并推进后续索引，不冒充附件交接或播放验收。

依据：依据当前会话工具 schema 确无媒体输出通道及执行器本地完整性证明；记录等级为 `path_presented`。
