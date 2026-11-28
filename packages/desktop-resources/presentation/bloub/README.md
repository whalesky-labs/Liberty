# bloub 原生动画来源

本目录维护 Liberty 实时翻译页使用的第三方动画来源。上游为 [jeremy-prt/bloub](https://github.com/jeremy-prt/bloub)，固定提交 `b4bb3c1b5f93c7b87a2e8d620f667c4093d97749`，核实日期 2026-11-26。[source.json](source.json) 记录源码及许可证 SHA-256；`upstream/` 的 11 个 TypeScript 文件与该提交一致，未修改上游动画参数。

上游 `BloubBot.vue` 是展示层，`src/bot` 是不依赖 Vue 或浏览器的动画引擎。Liberty 构建脚本直接运行固定的 `BotEngine.sample(t)`，生成 30 fps 的矢量帧；MyGo 播放这些原始轮廓、眼睛变换、遮罩与彗星彩色轨迹。它不是挂载 Vue 组件，也不是手工仿画。运行时不执行 JavaScript、不加载网站、不逐帧解码视频。

实时页按实际会话状态选择动画：待机为 idle 中性眼神，收听为 `attentif` 专注眼神，准备模型为 comet，结束保存为 thinking，暂停为 `somnolent`，完成为 `heureux`，失败为 `triste`，中断为 `confus`。表情均由固定上游引擎生成；暂停、完成、失败和中断使用静态帧。原始完整 14 态 showcase 帧仍保留在资源与渲染对照测试中，不在实时页循环播放。

深浅主题沿用应用主题，真实拾音另加轻微缩放和光晕；不改变原始眼神数据。视图另绘制状态徽标，以播放、音量条、暂停、完成或警示符号加强识别，音量条只响应真实输入。窗口隐藏、失焦或减少动态效果时停止动画。上游编辑器、鼠标跟随和 swirl 页面转场未接入。

生成：

```sh
node scripts/generate-native-bloub.mjs
node scripts/generate-native-bloub.mjs --check
```

也由 `pnpm native:presentation:generate` 和 `pnpm native:presentation:check` 调用。压缩生成物嵌入 `apps/native/internal/desktop/presentation/`，不可手工修改。修改上游版本时应重新核对源码身份、生成数据、原生/SVG 渲染对照、主题与性能。

帧内数值按 Go 绘制器实际使用的 float32 精度序列化，消除宿主浮点运算尾数差异；SVG 路径、矩阵字符串和序列元数据保持上游输出。检查仍对解压后的完整 JSON 逐字节比较，不使用浮点容差放过漂移。

[MIT 许可证](LICENSE)及 [NOTICE](NOTICE) 随候选包合并到 `THIRD_PARTY_NOTICES.txt`。上游明确说明许可证覆盖代码，不涵盖其模仿的 x.ai 角色设计；署名及无关联声明保留在 NOTICE 中。
