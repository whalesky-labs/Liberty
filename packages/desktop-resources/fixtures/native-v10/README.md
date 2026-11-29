# 数据与文档兼容样本

此目录保存 schema v0–v10 的合成数据库、JSON、XLSX 和 DOCX，用于验证 Native 的数据读取、迁移、业务事务与导出。样本由测试构造，不来自用户资料、真实凭据或媒体。`manifest.json` 记录来源摘要、每个文件及归档的大小和 SHA-256。

`samples.tar.gz` 保持不可变，`pnpm native:compat` 先核对完整清单，再解包到独立临时目录执行回归。修改实现时不要刷新期望值掩盖行为变化；有意改变业务规则时，新增独立回归并记录格式边界。当前迁移规则由共享 `database/` 与 Native schema 执行器维护，样本不作为新 schema 的生成源。

成长配饰有一个明确的期望转换：`funded/use-over-99` 场景读取商店时，测试只在内存中调整 `clover-bow` 的装备标志、商品状态和配饰槽投影，使已有库存选择保持有效。原始归档、数量、时间、奖励、身份及其余字段不变；独立的卸下、替换、刷新和重开测试验证当前行为。

日期样本的固定上下文为 UTC+08:00：输入保存 UTC 时刻，签到和每日上限按固定偏移计算。带 `compatibility` 标签的 jobdb 测试恢复此上下文，不修改应用本地日期规则或其他时区测试。host 的 Runner 样本使用显式桌面目标与绑定输入摘要的合成运行时，不代表真实运行时安装验收。

跨进程锁、恢复凭据 journal 与重放由 Native 自身回归验证。样本重放不替代真实平台、安装事务、签名或发布核验，详见[原生架构](../../../../docs/architecture/native-desktop-architecture.md)和[发布要求](../../../../docs/architecture/release-readiness.md)。
