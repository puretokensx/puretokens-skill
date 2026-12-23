# 连续图片制作

仅对用户已授权的独立请求使用。下列命令都由当前绑定的同一个原生执行器运行。把 JSON 放在 stdin。终端工具提前返回句柄时，在同一次工具脚本内有界续读原进程，直到退出或宿主预算用尽。不得把轮询宿主进程变成重新运行命令。保持每次只运行一个执行器。工具超时或断线后按现有记录核对结果。

## 连续任务

普通单张仍走入口。开始连续修改、跨批或项目接续时，由主会话沿用项目私有目录和短名称，不要求用户管理命令。接手、压缩或中断后，先用 `image-state --output-dir <目录> --plan <名称>` 看目标、有效版本、确认、角色与场景原件、淘汰原因、当前记录、质检和下一步。用户最新明确决定优先。按决定、阶段、交付或中断更新同一份短备注，不逐轮追加历史。已确认的生成参考直接传原路径，保持角色、顺序、尺寸、质量和模型。首轮无状态按现有记录核对，不能由缺失推断未提交。

独立项共用 shared，按 2～4 项分组，依赖上一张或用户选择就分阶段。每批所需检查走[独立审图](visual-review.md)，交付与定稿分别处理。未获原稿保存许可时用 image 或 image-batch 和明确记录，仍可在获准范围内单独维护短备注和审图。没有持久化许可只在会话内保留短状态。不要改宿主配置、联网探测或额外上传。

## 一次性批量

`image-batch --host <id> --compact --output-dir <绝对目录>` 接受 2～4 个独立请求。单张仍用 `image`。不需要跨会话保留提示词时，使用 stdin 或临时请求文件加 `--delete-request`。

```json
{"shared":{"operation":"generate","prompt":"雨后街道，积水反射路灯","parameters":{"aspect_ratio":"16:9"}},"items":[{"model":"gpt-image-2.6"},{"model":"gpt-image-2.6-flare"}]}
```

仅在两个模型都获授权时使用此例。共用参考图可在 shared 声明 attachments，单项可替换为自己的有序列表。共享提示词与单项差异遵循下方合并规则。存在先后依赖就分阶段，不将依赖项放入一次性批量。

## 保留创作资产与跨批续接

仅当项目允许保留提示词时用 `image-plan --host <id> --output-dir <项目绝对目录> --plan <唯一名称> --compact`。首批从 stdin 读入以下结构。用现有私有目录，每个项目独立。名称、label、资产名和段名限 1～64 个字母、数字、下划线或连字符。单计划 1～1000 项，限一项一图，JSON 最多 2 MiB。只引用明确授权的本地原图。严禁凭据、私密配置、网址、data URL 或二进制内容进入计划或备注。

```json
{
  "assets":{"hero":"/项目/已确认人物.png"},
  "shared":{
    "model":"gpt-image-2.6","operation":"edit","media_operation":"image_edit",
    "parameters":{"image_size":"4K","quality":"high","aspect_ratio":"16:9"},
    "attachments":[{"field":"image","path":"@hero"}],
    "parts":{"10角色":"保持人物五官和发型","20服装":"青色外套","30镜头":"平视半身","90约束":"画面无文字"}
  },
  "items":[
    {"label":"A","parts":{"40表情":"欲言又止"}},
    {"label":"B","parts":{"40表情":"忍住泪水"}},
    {"label":"C","attachments":[{"field":"image","path":"#A"}],"parts":{"40表情":"眼神更坚定"}}
  ]
}
```

- 按顺序选最多四项。引用 `#A` 自动建立依赖，`depends_on:["A"]` 只表达先后关系。依赖必须指向此前的项。例中先做 A、B，之后 C 才可使用 A 的已交付原图。自然语言含义、角色选择、用户是否需要拍板由 Agent 判断。要求用户选择候选才决定下一张时，等用户选择后另建增量计划。
- 首次传入 `--dry-run` 只检验结构、引用和本阶段有效请求，不保存计划、不发请求。通常无需额外预检。每次正式调用先在本地预检整组，保留原熔断、连接绑定与独立任务记录。不会启动后台作业。
- `image-state --output-dir <同目录> --plan <名称>` 仅读当前游标、备注、最多四份任务记录和当前审图摘要。已登记审图时本地核对当前原件与对照摘要，不给模型加载像素或历史原稿。之前各批已交付，按从零开始的序号定位 `pt-名称.0000.task.json`。状态是本地快照。先核对失败、对账、延期、自动等待窗口和用户授权。下载完未交付用原 `resume --host <id> --record <路径>` 本地复验。仅已知正常 pending 才按原回执续等。无回执、无 ID、unknown 或缺记录时停下核对，不能补发。
- 本批实际交付、完成所需质检和决定后，按 `next_start` 调 `image-plan --host <id> --output-dir <同目录> --plan <名称> --start <next_start> --reviewed --compact`。后续阶段不重复传 JSON。进度不符、重复请求、文件变化、提交未知均阻止自动续批。锁冲突不要并发运行。确认进程已退出后才可移除对应遗留锁。不要删除防重记录或通过改名绕过。
- 在同目录中，`pt-名称.recipe.json` 是私有创作原稿，保存基础段和差异、素材路径与摘要，不用 `--delete-request`。游标记录原稿摘要和阶段。每个 `pt-request-*.json` 在该项提交前独占创建，按模型、路由、完整提示词、规范化参数和有序附件角色及摘要防重复。仅覆盖本目录内的原生计划，不是服务端幂等保证。独立工具、普通 image 和 image-batch 的历史须按原记录核对。不同编排器不可同时接管同一任务。

## 增量修改

另选新计划名，引用上一计划已交付项的从零开始的 index。若要求直接修改上一张成图，还须将 attachments 换成那张已复验的原图路径。默认沿用上一项的输入参考。仅在本轮授权范围内复用。

```json
{"from":{"plan":"first","index":0},"items":[{"label":"D","parts":{"20服装":"保留青色外套，仅修正肩甲并补全披风","40表情":null,"50气质":"临战时坚定的目光"}}]}
```

继承顺序为已选项、shared、单项。同名参数和段覆盖，null 删除，attachments 整组有序替换，空数组清空。prompt 为整段基础文字，有新值时整体替换。最终提示词为基础文字加按段名升序排列的值，以换行连接，不拼接旧轮次。用带数字前缀的固定段名，最多 32 段。修改旧要求时覆盖原槽，跨段冲突由 Agent 清除。原稿可按此规则还原实际文字，超限报错，不截断。用户淘汰的版本不得再作为基底。

## 审图、交接与定稿

`image-preview --output-dir <绝对目录>` 从 stdin 读 `{"items":[{"record_path":"/项目/记录.json","index":0}]}`，1～4 份独立记录。仅本地校验后生成每格 384 像素的 JPEG 对照图，按行从左到右列出原件路径、尺寸、SHA-256。PNG、JPEG、GIF 首帧支持预览，每图最多 3200 万像素且边长不超过 16384。其他格式直接看原件。预览只作初筛，相同摘要不反复加载。关键表演、面部、服装、指定质检逐张看原尺寸。交付始终用原文件。

仅实际交接后才运行 `delivered-batch`，以上每项另填 `method` 为实际的 `attached`、`rendered_inline` 或 `path_presented`。只填已完成交接的项。每项独立核验和保存，逐项检查结果。失败不回滚已记账的其他项，不换方法重写历史。重交遵循 [原任务恢复](executor-usage.md#continuation-record)。

可选 `image-note --output-dir <同目录> --plan <名称>` 以完整快照更新创作备注，首次 revision 为 0，之后用 image-state 的当前 revision。最多 4096 字节。只记录用户已经确认的定稿，不把预览、下载、交接或 reviewed 当成确认。retired 包含本计划名或项 label 时禁止再从对应项继承。仅用户明确撤回淘汰时，在新快照中移出对应 retired 和 reasons，并在本次加 `"restore":["A"]`。撤回定稿从 confirmed 删除。版本冲突先重读再合并最新决定。无计划时也可独立使用，records 可列同目录最多四个当前记录绝对路径，替换旧批次。references 最多八个角色与原件路径。

```json
{"revision":0,"goal":"核对服装","active":"B","retired":["A"],"reasons":{"A":"衣领不符"},"references":{"hero":"/项目/人物.png"},"confirmed":[],"todo":"等用户确认衣领"}
```

## 按需诊断

默认仍返回标准回执。`--compact` 仅缩短完整成功，异常查看原回执。用 `--metrics <新的绝对文件>` 单独保存本次数字统计，文件已存在就停止。timings_ms 是互斥阶段，含 preparation、request、wait、content_response、download、verification、total 中观测到的项。validation_us、attachments_us、submission_us 为其中的局部计时，不叠加。附件准备包括直接上传准备，流式发送包含在提交耗时中。wait 是本地等待，不能分离服务端排队和推理。polls 是状态读取次数，receipt_bytes 为输出字节数，batch_success_ratio 为已下载数除以本批总项数。按任务汇总 resume_invocations 可看显式恢复次数。以本次记录路径和宿主工具起止事件关联本地统计，宿主侧另看单次输入、首字、请求数和重连，不能从累计 token 或执行器时间推算。
