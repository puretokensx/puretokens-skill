# Grok 和 Muse 视频输入

两者均用 `operation=generate`。只用选中 profile 声明的公网 HTTPS 原件，在 `parameters` 保持各组素材的原顺序。禁止把本地附件上传到第三方或将视频编辑改成生成。

| 用途 | media_operation | 输入 |
| --- | --- | --- |
| 文字或混合参考 | `video_generation` | 提示词及声明的参考数组 |
| 指定首帧 | `image_to_video` | `first_frame_image` |
| 指定尾帧 | `last_frame_video` | `last_frame_image`，Muse 还必须带 `first_frame_image` |

- `grok-imagine-video-1.5` 支持 1–15 秒。纯文字或仅首帧可用 1080p。尾帧或任意参考图限 480p、720p，参考图最多 14 张。仅有实际首帧或尾帧时可传空提示词 `"prompt":""`。不支持 `video_edit`。要求冲突时保留原要求并说明限制，不自动降低分辨率。
- `muse-video-2.0` 需要提示词，4–30 秒，固定 720p。首尾帧与 `reference_images` 合计最多 20 张，`reference_videos` 和 `reference_audios` 各最多 5 项。`mute_voice` 仅控制人声。未声明 `previous_video`，不得把续写猜成编辑或自动拼接。

旧版 `grok-imagine-video`、`grok-imagine-video-1.5-preview`、`muse-video` 不再用于新任务。不得自动映射型号。旧任务仍用原记录和任务 ID 取回。
