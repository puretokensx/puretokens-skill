# Original image review validation / 原件审图验收

2026-12-23 · macOS arm64 · Go 1.26.0 · Node 26.9.0 for repository tests only.

## What changed / 设计与边界

The earlier workflow kept a cursor and original download proofs. A contact sheet helped with selection, but a crash could lose partial visual findings. The new local commands use the same records and project lock. The main host owns decisions, storage and handoff. An authorized reviewer receives only an original-file checklist and returns text. The host supplies capabilities and enforces permissions. The executor cannot verify agent isolation, visual competence, human approval or how a viewer scales pixels.

原来的游标、原件下载证明和初筛图不能恢复中途完成的视觉判断。现在只在连续工作或需要质检时按需读取[审图说明](../skills/puretokens-image/references/visual-review.md)。每个项目复用原记录、项目锁、原子写入和修订号。只读输入无需创建状态。备注可脱离原稿独立使用。原件和有序对照角色、内容、目标共同决定复用。复核读取当前原件的本地字节，不把像素带进主会话。项目保留最近最多 128 条结论，超出后旧项可能需要复核。宿主负责真实授权、权限与视觉能力，执行器不启动代理。将来视频可以沿用能力分流、版本化目标和文字结论，须另定义视频时间段、音轨及原件校验。当前命令只接受图片。

## Measurements / 测量

A single offline run compares the existing compact plan and batch handoff path with the same path plus checkpoints. TestReviewDistinct uses 100 different tiny PNG outputs, 25 batches and one partial review interruption. Both runs exercise the native lifecycle with a loopback server. Timings include filesystem and scheduling variability. Reports and host acknowledgements are fixtures. Recovery means the mean of 50 in-process image-state calls after the last batch. Tool bytes count generation, acknowledgement and review JSON, excluding the separate recovery loop. Paths and receipt sizes vary.

| 同一脚本的两种流程 | 不登记审图 | 开启审图 |
| --- | ---: | ---: |
| 本地全流程，含模拟 HTTP 与文件写入 | 5.521 s | 6.782 s |
| 其中审图命令与模拟回填 | 0 | 0.777 s |
| 工具文字输出合计 | 64,915 B | 103,163 B |
| 最后一次状态大小 | 1,991 B | 3,054 B |
| 恢复平均耗时 | 1.92 ms | 12.26 ms |
| 模拟生成 POST / 原件 GET | 100 / 100 | 100 / 100 |
| 部分质检中断后可从本地直接复用的结论 | 未记录 | 2 项，余下 2 项待检 |
| 主入口 o200k_base，基线 75cc91b 与本次代码 | 1,658 tokens | 1,621 tokens |

Additional on-demand text costs 1,570 tokens for visual review and 2,571 for the production guide in this tokenizer. Ordinary single images load neither guide by default. The added work increases local time and JSON volume. A real model's processing time, client image encoding, visual reviewer startup, billed tokens and complete user-visible latency were not measured.

下表是**输入策略模拟**。基线假设主会话逐张加载一次原件，独立流程假设一次委派一批、每项逐张查验，命中相同内容与目标时复用。图片字节数按磁盘编码大小计算，实际客户端可能重新编码。模型往返按一次显式视觉请求记一次，不含工具内部调用。模拟没有调用视觉模型。

| 指标 | 主会话逐张检查 | 独立审图 |
| --- | ---: | ---: |
| 100 张不同图，主会话图片输入 | 100 次，10,487 B | 0 次，0 B |
| 100 张不同图，计划的视觉请求，假定无中断 | 主会话 100 次 | 主会话 0 次，审图代理 25 批 |
| 同一张图重复 100 次，同一目标的重复视觉读取 | 99 次 | 0 次，首次检查 1 次 |
| 重复 100 次使用下述横幅尺寸估算主会话输入 | 143,988,000 B | 0 B |

The distinct images still require 100 visual inspections. Grouping changes who sees them. Hosts without isolation keep necessary checks inline. The repeat test uses identical synthetic PNGs and distinct records. It verifies exactly one new finding, even across batches. Local hashing and required generation uploads remain. No percentage speedup or reduction in total host traffic follows from this estimate.

## Evidence / 分项证据

- **真实宿主单样本**。一次不继承历史的独立代理读取仓库品牌横幅原件的逐字节副本，2131 × 738 PNG，1,439,880 B。使用本地合成任务记录。主会话收到 662 B 结构化文字和 37 B 保存回执，未加载图片。标题识别正确，代理注明无法确认逐像素显示。恢复后保留待交付状态。没有生成、认证或真实附件交付。独立代理的内部模型往返数和等待时间未知。
- **本机二进制**。同一横幅，15 次独立进程的中位数，含启动时间。无缓存只读选取 188.21 ms、443 B，已审复查 29.77 ms、887 B，已审状态恢复 37.35 ms、1,323 B。较长的命中回执含短结论。机器同期在构建，耗时只反映本次样本。
- **20 轮编辑**。TestReviewEdits 使用上一版、两名角色和场景四个原件，逐项比对上传字节和顺序。保留 high 和 4K 请求参数，模拟返回小图。每次 HTTP 增加 10 ms，20 次 POST、20 次 GET，原件总计 191,377 B，整轮 4.489 s。未验证真实 4K 生成质量。
- **弱网**。TestReviewLimitedUplink 以实际流式请求体字节数除以 64,000 B/s，每个 HTTP 请求再加 350 ms。977,457 B 参考原件的模拟建单与下载往返共 15.986 s，审图、记录与恢复新增 0 次生成接口调用、0 s 模拟传输。未限制真实网络，也未估算宿主视觉模型上行。
- **异常与兼容**。TestReviewRoutesAndReadOnly、TestReviewStandaloneAndScope、TestReviewFreshnessAndUserReversal、TestReviewReferenceAndCheckpointBoundaries 和 TestReviewBoundedCache 覆盖权限不足、代理失败、就地检查、无视觉、原件或对照变更、角色变化、旧修订、强制复查、缓存淘汰、撤回与交付分离。TestProduction 系列覆盖单张、并行项目、未知提交熔断和同任务续接。中断后两次恢复共一次建单，未知提交没有补发。安装测试在临时目录调用已安装执行器。真实宿主和操作系统矩阵仍按 host-acceptance.json 记录。

Reproduce offline from the repository root with `npm run check`. For verbose measurements use `cd runtime/executor` and `go test -count=1 -v -run '^TestReview(Edits|LongRun|Distinct|LimitedUplink)$'`. Real host inspection requires a separately authorized, isolated visual session. No additional runtime, background service, global compression change or paid generation is required.
