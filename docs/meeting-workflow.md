# 原生会议导入、校对与纪要

本文描述 Native 源码行为，不代表所有平台实机或生产验收已完成。

## 无 Key 基础流程

本地导入、转写、说话人处理、回听校对、人工纪要与非 AI 导出不要求 API Key。AI 整理由用户主动发起，所选服务可能收费；开始转写、批量创建与人工保存不会自动请求 AI。

## 首次启动与模型准备

引导上方每 6 秒轮播一页会议功能介绍，可暂停或点击分页切换。开启系统减弱动态效果时可手动翻页。下方固定显示下载配置与操作。关闭后，可从「系统设置 → 运行环境 → 打开配置引导」再次查看。

The guide cycles through meeting features every six seconds above the download controls. Pause it or select a page to read at your own pace. With reduced motion enabled, pages change manually. Reopen it from Settings → Runtime Environment → Open setup guide.

新建的可写资料首次打开时，主窗口显示配置引导：选择下载源后点击“开始下载”，应用安装并验证转写运行环境、音视频工具及基础语音/说话人模型。弹窗跟随主窗口的深浅外观和强调色，以统一清单显示各组件状态与下载进度；失败提示位于清单上方，重试会保留已经就绪的组件。下载源选择在点击准备时保存，清单状态与当前选择保持一致；尚未点击下载时不会自动安装。

点击弹窗外部的遮罩不会关闭引导，也不会触发后台页面操作。“稍后配置”或 Esc 会保存关闭状态，下次启动不再弹出。下载已开始时关闭弹窗会在后台继续，退出整个客户端则中断安装，之后可从设置重试。选择“模型设置”可进入现有配置页面。已有会议、运行时安装记录、下载源或系统运行时配置的资料，以及只读/远端模式，不弹首次引导。关闭引导不代表模型已经就绪。

基础模型准备好之后可以离线转写，不需要 API Key。实时翻译和双人重叠增强仍在设置中单独按需下载。

New writable profiles show a first-launch setup dialog. Choose a download source and explicitly start preparation; Liberty downloads and verifies the runtime, media tools and basic speech/speaker models. Progress and failures use the same installation state as Settings. Retries preserve ready components. Clicking the backdrop neither dismisses the guide nor activates the page behind it. Set up later or Escape dismisses the guide and persists that decision without cancelling background installation; exiting the application interrupts installation, which can be retried from Settings. Configured profiles and read-only/remote sessions are not interrupted. Live translation and overlap enhancement remain separate optional downloads.

## 批量导入

新建任务支持一次选择最多 32 个音视频文件。每个文件使用独立标题，共享本次语言、讲话人、热词与模板配置，逐个持久化后交给现有队列。队列并发继续受 CPU 与内存预算控制。

列表显示的是“加入队列”状态，转写是否完成以任务队列为准。单项创建失败不阻止其他项；再次创建只处理尚未成功的项。关闭页面不删除已入队任务；应用重开从持久化队列恢复。未提交的选择列表不跨应用重启保留。

## 会议工作区

本地会议从列表标题、结果按钮或新建完成入口进入主窗口内的同一工作区。完成项直接显示逐字稿；处理中展示当前阶段，完成后原文在同一位置出现。列表只展示主要状态和时间信息，详细参数及默认折叠的诊断日志在“处理信息”查看。远端只读详情继续使用独立的 `jobs.read` 授权，不能因为页面合并扩大为结果读取权限。

“整理纪要”在同页展开人工纪要、AI 配置与生成历史；可用内容宽度不足时切换“逐字稿／会议纪要”，不另开结果或纪要窗口。收起面板保留草稿，返回列表保留当前会议会话；切换另一场会议与退出时检查未保存内容。阅读位置按来源和任务保存为最多 32 项的会话内记录，不跨应用重启恢复。AI 任务由应用服务管理，关闭或收起面板不取消已接受的生成。

“导出”集中选择当前支持的逐字稿 TXT、纪要／组合 Markdown 和纪要 Word，再打开系统保存对话框。存在未保存编辑时明确区分“保存后导出”和“导出已保存版本”；保存失败或来源冲突不会继续导出。原文与人工稿同时修改时，原文保存可使纪要来源校验失败，需要保留草稿重新核对。

## 回听与校对

完成的本地结果支持“回听此句”和 0.75、1、1.25、1.5、2 倍速。回放限定到任务绑定原文件的该句时间区间；原文件移走或格式无法解码时显示失败，不向网络寻找替代。单句上限 120 秒，解码缓存最多 6 MiB；macOS 使用临时私有 WAV 与系统播放器，正常停止后删除，Windows 使用内存音频。

“校对此句”允许修改正文和该句讲话人，不会把改名应用到其他句子；原有讲话人全局改名仍独立保留。保存检查原内容、时间范围与讲话人是否仍一致，冲突时保留编辑文字并要求重新核对。已验证分离结果修改 speaker 投影；分离不可用时修改原逐字稿。历史未验证标签不开放逐句编辑。

AI 历史输入与结果不覆盖。逐字稿变化后，如果当前纪要来源摘要不一致，工作区显示复核提示。正文和讲话人修正会进入后续导出及新一轮主动 AI 整理。

## 讲话人与人员管理

点击原文中的讲话人可在同一工作区设置该讲话人的所有片段；“校对此句”中的人员选择仅作用于当前句。两者可按姓名或部门搜索人员管理中的记录，或填写自定义姓名；自定义姓名默认只用于本场会议，可主动勾选同时保存到人员管理。同名建档会提示明确选择已有记录；确为不同人员应先在人员管理补充部门。

人员关联按任务与片段保存 ID、姓名、部门和讲话人分组快照。更改或删除人员档案不会静默改写既有会议；失效选择可重新选择或改用自定义姓名。为了让文本导出和远端 DTO仍能区分，同名投影包含部门，必要时补显示序号；不能只按姓名合并人员。新增人员与片段更新在同一 SQLite 事务提交，过期原文或身份冲突不会留下新人员。

原文显示、搜索、筛选和后续导出使用保存的投影；后续主动 AI 整理使用明确选择的人员快照。历史 AI 输入与人工纪要保持不变，人员身份变化也纳入纪要复核与保存冲突检查。未配置 Key 不影响人员设置；只读和远端结果不获得本地人员写入能力。

## 人工纪要与来源

同页纪要区可直接编写或校订概述、议题、决议、待办、风险与后续跟进，各列表每行一项。人工稿单独存储；后续 AI 完成不会覆盖它。并发保存采用修订号，来源在编辑期间变化也会拒绝保存。会议切换或应用关闭会检查尚未保存的编辑。

各章节可搜索并关联原文来源，单章最多 50 条。查看来源在同一工作区按片段标识定位原文，支持返回此前筛选与阅读位置，可进一步回听；不会自动推断 AI 陈述的出处。来源属于人工核对链接，不表示系统已判断事实正确。

默认 TXT/Markdown 组合和纪要导出使用保存后的人工内容；默认 Word 导出将六个章节映射到现有正式模板。显式选择历史 AI run 的 Word 导出仍保持该历史结果。只读 Native 窗口也能读取人工稿。

## 存储与验证边界

schema v13 引入的 `meeting_drafts` 按任务保存人工稿、修订号、AI 来源标识、逐字稿摘要及章节来源。Go 从共享 SQL 生成并执行迁移；删除任务通过外键同步删除人工稿。迁移前备份、失败重试和重复启动遵循原有规则，v14 的 `segment_people` 保存显式人员快照，`meeting_drafts.people_sha256` 保存人员证据；字符串改名入口会清理不再匹配的关联。禁止把已升级的用户库直接交给仅支持 v13 或更早 schema 的二进制。

系统声音见[实时翻译说明](live-translation.md)。低配置、语音质量和设备验证以[ASR 验证资产](../benchmarks/asr/README.md)为准，交叉编译不能代替 Windows/Intel 实机验收。
