# 更新日志 / Changelog

仅保留当前版本与未发布改动；发行记录见 Git 历史和 [GitHub Releases](https://github.com/whalesky-labs/Liberty/releases)。 / This file retains the current version and unreleased work; older records remain in Git history and GitHub Releases.

## Unreleased

- 四款主动游戏加入路线探索、排队调度、产线布局和六日种植规划，各含三关；支持暂停、续局、重试及个人纪录，schema v15 原子保存，不改变 LP 与岗位奖励。 / Added three challenges each for mining routes, shop queues, production lines and six-day crop planning, with pause, saved progress, retries and personal records; schema v15 saves atomically without changing LP or job rewards.

- 修复增强过载暂停期间仍保留分离窗口而产生额外延迟的问题：冷却期原音频立即进入 ASR，增强使用单线程降低调度开销。 / Fixed extra latency while overlap enhancement was paused: raw PCM now reaches ASR immediately during cooldown, with single-thread inference for enhancement.

- 升级生产 CPU 推理依赖至 Torch 2.14.1，移除已到期漏洞例外；Intel 使用应用托管的固定原生组件，新增下载、文件完整性与许可清单。 / Upgraded production CPU inference to Torch 2.14.1, removed expired vulnerability exceptions, and added managed pinned Intel native assets with integrity checks and notices.
- 发布入口新增显式稳定通道，保留完整质量门禁、草稿事务、资产核验和断点恢复，核验 stable latest。 / Added an explicit stable publication channel with complete gates, verified draft transactions, recovery and latest verification.

- 新增首次启动模型准备引导：选择下载源、一键准备基础运行环境与模型、查看进度与重试、稍后配置及持久化关闭状态；重试保留已就绪组件，点击遮罩不会关闭引导。 / Added first-launch setup with download-source selection, basic runtime/model preparation, progress, retry and persistent dismissal; retries preserve ready components, and backdrop clicks keep the guide open.

## 2.0.0 - 待发布 / Unreleased

目标版本已进入构建准备，尚未发布或通过稳定版验收；构建与剩余门槛见[2.0.0 发行准备](docs/releases/2.0.0.md)。 / The target version is in build preparation, not yet published or cleared for stable delivery; see the [2.0.0 release preparation](docs/releases/2.0.0.md).

### 中文

- macOS 麦克风改用 AVAudioEngine，校验连续采样时间并排空结束尾块；修复采集进程退出后 PCM 尚未读完、流式识别不足 60 ms 尾音遗漏和动态静音阈值导致的切段延迟。
- 增加可选双人重叠增强：应用管理固定模型与引擎、按需检测分离、连续声道对齐、定稿合并及中英提示。负载过高时明确暂停增强、继续转写原音频并自动重试，不将回退视为分离成功。
- 为增强模型加入三平台资源哈希、目录清单、许可证和安全扫描覆盖；新增音频连续性、尾块、负载恢复及安装完整性回归。正常音量最终麦克风复验和全程双人增强性能仍待完成。
- 使用、架构、交付与模块文档统一以当前 Native 契约说明资料、协议和验证；精简过程记录，启动恢复提示同步中英文，源码清单检查直接校验允许的输入。

- 本地会议统一进入主窗口工作区，默认显示逐字稿，同页完成纪要整理、处理信息查看与集中导出；窄窗口切换内容，保留草稿和来源定位。讲话人支持选择人员管理记录或自定义姓名，可选同步建档，区分单句与整组修改；schema v14 持久化身份快照并检查人员变化冲突。

- 增加独立源码重建验收：在仓库外的临时副本中重建共享生成物并检查 Native、历史兼容与三目标编译。修复主展示生成器遗漏动画重建/校验的问题；完整发布门禁仍保留现有要求。
- 便携升级验收改由基线候选创建自己的数据库，核对升级、快照恢复和回退后重开时的 schema，避免用当前版本预建数据库掩盖真实升级路径。

### English

- macOS microphone capture now uses AVAudioEngine with continuous sample-time checks and final-buffer draining. Fixed PCM truncation after capture-process exit, missing streaming-ASR tails shorter than 60 ms and delayed segmentation caused by dynamic silence thresholds.
- Added optional two-speaker overlap enhancement with managed pinned models/engines, selective separation, continuous channel alignment, merged final captions and bilingual controls. Under load, enhancement explicitly pauses while original audio continues through ASR, then retries; fallback is not counted as successful separation.
- Added three-platform resource hashes, exact inventories, notices and scanner coverage for optional enhancement, plus continuity, tail, load-recovery and installation regressions. Final normal-volume microphone verification and sustained full enhancement remain pending.
- Updated usage, architecture, delivery and module documentation around current Native data, protocol and validation contracts. Simplified process records, aligned bilingual recovery guidance, and checked source inventories against their supported inputs.

- Local meetings now open a transcript-first workspace in the main window, with notes, processing details and export in the same context. Narrow windows switch views while retaining drafts and source navigation. Speakers can use directory records or custom names with optional directory creation, scoped to a segment or voice group; schema v14 persists identity snapshots and detects identity changes.

- Added isolated source regeneration acceptance: an external temporary copy regenerates shared resources, and verifies Native, historical compatibility and all three build targets. Fixed omitted animation generation/validation in the presentation entry point. Complete release gates retain their existing requirements.
- Portable upgrade acceptance now lets the previous candidate create its own database and checks schema versions across upgrade, snapshot restore and reopening, instead of pre-seeding the database with the current version.

## 2.0.0-alpha.4 - 2026-11-28

### 中文

- 恢复三平台原生安装包交付：macOS Apple Silicon/Intel 提供 ad-hoc 临时签名 DMG，Windows x64 提供当前用户 MSI；保留便携归档、独立来源清单和 SHA-256，新增有序 MSI 产品版本与安装器解包、内嵌架构及版本核验。不宣称 Developer ID、公证或可信发布者签名。
- 原生会议流程支持最多 32 个文件批量入队、逐项状态与失败项重试；无 Key 基础流程继续复用持久化队列与资源预算，不自动调用 AI。
- 结果工作台新增逐句回听、倍速、正文和讲话人校对，并检查过期编辑冲突；修改后的内容进入后续导出，既有 AI 来源变化时提示复核。
- 人工纪要独立保存、关联原文来源并用于默认 TXT/Markdown/DOCX 导出，后续 AI 完成不覆盖人工稿；共享 schema v13 增加相应迁移。回退 alpha.3 或更早二进制须使用兼容的升级前资料快照。
- 增加 macOS 13+ 系统声音和 Windows WASAPI 回环适配及麦克风混音；实时输入和翻译偏好持久化，模型准备与下载入口集中到设置。系统录音权限、设备切换及长时间实机验收仍待完成。
- 系统设置按用途分组，新增磁盘/麦克风权限指引、本地存储统计、内存分析与性能指示器开关；更新检查使用独立原生窗口，按版本和通道显示 GitHub Release 正文，处理缓存、限流与重试，用户点击后才前往下载。
- 调整双语主题、菜单、前进/后退导航、滚动条及资源页面；编辑、窗口和朗读菜单跟随应用语言并保留原生角色与快捷键。修复 Windows 标题栏外观同步，补齐窗口、任务栏、可执行文件和安装快捷方式图标。
- 调整签到、盲盒和商店布局；成功结算后展示独立盲盒结果，关闭或刷新不会重复发奖，结算后刷新失败仍保留奖励显示。
- 仍为独立资料目录的 Native 预发行候选，尚未完成稳定生产验收；首次本地使用需下载运行环境与模型。GUI/无障碍、目标设备 ASR、低配置预算、安装升级/回退等验收未全部闭合。当前 Python/Torch 安全例外于 2026-11-30 到期，每次交付须重新扫描，不表示零漏洞。

### English

- Restored native installers for all three targets: ad-hoc-signed DMGs for Apple Silicon/Intel Macs and a Windows x64 per-user MSI. Portable archives, provenance and SHA-256 remain, with ordered MSI product versions and extracted installer architecture/version checks. This does not claim Developer ID signing, notarization or trusted publisher signing.
- Added batches of up to 32 files, per-item admission status and retries for failed items. Basic workflows without API keys retain the durable queue and resource budget, without starting AI automatically.
- Added segment playback, speed control, transcript and speaker corrections with stale-edit conflict checks. Saved changes flow into later exports, and changed AI source material is marked for review.
- Added independent manual minutes with source links and default TXT/Markdown/DOCX exports; later AI completion does not overwrite them. Shared schema v13 provides the corresponding migration. Rolling back to alpha.3 or earlier binaries requires a compatible pre-upgrade profile snapshot.
- Added macOS 13+ system-audio and Windows WASAPI loopback adapters with microphone mixing. Live input/translation preferences persist, with model preparation and downloads organized in Settings. Recording permissions, device changes and long-session device acceptance remain pending.
- Reorganized Settings and added disk/microphone permission guidance, local storage reports, memory analysis and performance-indicator controls. A dedicated native update window selects versions/channels, displays GitHub release notes and handles caching, rate limits and retries; downloads open only when requested.
- Refined bilingual themes, menus, back/forward navigation, scrollbars and resource pages. Edit, Window and Speech menus follow the application language while retaining native roles and shortcuts. Fixed Windows title-bar appearance and restored icons for windows, taskbars, executables and installed shortcuts.
- Refined check-in, blind-box and store layouts. Committed blind-box rewards appear in a separate result dialog; dismissal or refresh does not award them again, and refresh failure does not hide a settled reward.
- This remains a Native prerelease candidate with an isolated profile, without completed stable production acceptance. First use requires runtime/model downloads. GUI/accessibility, target-device ASR, resource budgets and installation upgrade/rollback acceptance remain incomplete. Current Python/Torch security exceptions expire on November 30, 2026; each delivery must rerun scans and does not imply zero vulnerabilities.
