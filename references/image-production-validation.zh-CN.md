# Pure Tokens 2.4.0 连续图片制作验收

2026-12-19，在 macOS arm64、Apple M1、Go 1.26.0 上验证。基线取自开始工作时的 2.3.0 工作区，包含已有的图片过期处理改动。测试未向真实模型发单。验证对象为发布前的候选版本。

## 读表方法

| 指标 | 升级前 | 升级后 | 减少 |
| --- | ---: | ---: | ---: |
| 图片 SKILL.md | 2,645 tokens | 1,658 tokens | 37.3% |
| 当时十个入口合计（视频目录同步前） | 16,027 tokens | 14,762 tokens | 7.9% |
| 默认单图首次读取，宿主交付能力已知 | 2,645 tokens | 1,658 tokens | 37.3% |
| 单图执行器调用，含模拟交付后记账 | 2 | 2 | 0% |
| 四项执行器调用，含模拟交付后记账 | 5 | 2 | 60.0% |
| 单张下载成功回执 | 1,285 B | 512 B | 60.2% |
| 四项下载成功回执 | 3,760 B | 2,059 B | 45.2% |
| 四种视角的请求 JSON | 950 tokens | 273 tokens | 71.3% |
| 跨会话交给模型的状态文本，单项样本 | 800 B | 661 B | 17.4% |
| 四项离线预检中位耗时 | 0.706 ms | 0.259 ms | 63.4% |

- 入口按 UTF-8 文件全文用 o200k_base 计数。默认单图走内联字段，两版均不额外读取模型目录。常规读取行与第一行是同一份内容，不能相加。已在有效上下文内时无需重复读取。宿主注入、隐式历史及视觉编码没有计入。
- 命令数来自本地 HTTP 模拟和交接桩。执行器收到立即完成的任务，单图两版都是一次生成和一次记账。四项旧接口逐项记账，新接口一次提交交接清单。两种方式的四项任务均发送四个生成 POST、四个原件 GET。宿主实际展示、原图质检、超时续读及手动恢复另计。命令数不能换算为真实模型请求次数。
- 下载成功回执包含末尾换行，模拟输出目录长 89 字节。测量的是默认完整格式与显式 compact 的首份生成结果，实际长度随路径、任务 ID、状态及计时数字变化。失败、待对账、提交未知、延期或部分结果仍按完整回执处理。
- 提示词样本见 TestProductionPromptEquivalence。相同基础段加四个不同视角，完整 JSON 从 3,455 B 降至 985 B。逐项断言展开后的提示词完全一致。测试计的是 Agent 构建请求的文本量，不代表上游模型少收到内容。
- 恢复样本比较直接读取同一份 v1 原记录与 image-state 的摘要。摘要给出当前计划、任务、路径、未交付状态和下一步，创作备注为空。此处没有假设旧客户端会把所有记录放进模型上下文。另加 1,000 个历史图片文件和 1,000 个记录文件后，当前摘要保持逐字节一致。每组读 100 次，五组每次平均耗时的中位值约 0.141 ms。使用小型合成图片，衡量目录规模影响，不衡量千张高清图片的解码。摘要仅访问当前游标、对应备注和本批最多四份记录。加载原稿、核验原图和按项目聚合历史另计。
- 预检为同一份四项普通文生图，调用进程内 executeImageBatch 的 dry-run，五轮各 500 次。基线依次为 623844、706246、701992、797294、861965 ns/op。变更后依次为 238820、247732、359747、258718、334175 ns/op。包括解析、校验、profile 和回执处理。未测启动、网络、图片生成、宿主推理或交付延迟。原件无损传输可能增加大图上传时间。

## 宿主计时范围

执行器只统计本次进程内的耗时。工具提前返回进程句柄时，续读和交付可能晚于任务完成。用量事件数不能直接换算为底层网络请求数，累计用量也不能作为当前上下文长度。本次未做线上前后对照。

复查时在宿主日志中按一次任务的起止事件定界，按调用 ID 对齐工具启动、提前返回、进程续读和最终交付。对同一份任务记录关联显式保存的各次 metrics 文件。比较 total、wait、request、content_response、download 与 verification，再查宿主的请求开始、首字、重连、用量和完成事件。缺少的事件保持未知。不要导出完整会话、命令参数、附件或密钥。

## 验收范围

| 场景 | 本地证据 |
| --- | --- |
| 单张文生图、等待、取回、重复续接 | TestOneStepImageSubmitsWaitsAndDownloadsInSingleCall、TestProductionMeasurements |
| 单张大图编辑、直传、双参考图、顺序与原件一致 | TestProductionSingleEditOriginals、TestDirectUploadMultiImageEditWithOriginalBytesAndNoAuthOnR2、TestProductionIndependentEditsAndDependencies |
| 四张独立图、四加一分批、前置依赖、局部继承与删除、交付前恢复、重复计划 | TestProductionStagesAndRecovery、TestProductionPromptEquivalence |
| 同提示词跨模型、部分失败、熔断、对账和延期 | TestProductionSharedComparisonAndFailures、TestProductionStopConditions、TestProductionRetryDeferralIsPerTask |
| 中断、提交未知、旧记录与未验证原件 | TestProductionInterruptionThenSameTask、TestTransportFailureSubmissionIsUnknown、TestLegacyDownloadRecordCanResumeButCannotAcknowledgeUnprovenFile |
| 部分记账失败、原件被替换、并发项目、历史积累 | TestProductionPartialAcknowledgement、TestProductionIsolationAndDryRun、TestProductionBoundedHistory |

复测命令在仓库根目录运行。

```sh
npm run check
npm run release:validate
cd runtime/executor
go test -race -run '^Test(Production|ImageBatch|OneStep|LegacyDownloadRecord|TransportFailureSubmission|InterruptedWait)' -count=1
go test -run '^TestProductionMeasurements$|^TestProductionBoundedHistory$|^TestProductionPromptEquivalence$' -v -bench '^BenchmarkProductionLocal$' -benchtime=500x -count=5
```

npm run check 已通过，Go 全套测试和 go vet 通过，同步视频目录后，Node 共 291 项，其中 287 项通过、0 项失败、4 项跳过。专项竞态测试通过。临时目录中安装的 2.4.0 原生程序完成了单图和计划模式的离线预检。npm run release:validate 已通过，包括已更新的公共模型目录、版本和六个平台的可复现构建。真实宿主验收仍待进行。本机没有 PowerShell，四项相关测试跳过。验证期间未改客户端安装目录或业务项目。

## 业务项目的边界

[原生工作流](../skills/puretokens-image/references/production.md)负责按项展开、依赖分批、参考摘要、原任务恢复、文件验证、预览索引和交接记账。项目保留导演决定、画风锚点、镜头语义、跨曲资产、审图意见、定稿、归档和全项目看板。现有项目工具继续管理已有计划，原生计划不读取其他工具的指纹。新计划只用一套编排入口。不要同时用两个工具对同一清单发单。项目以后可让看板读取任务记录和 image-state，无需重写已有项目文件。
