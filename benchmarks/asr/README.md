# Liberty ASR 验证资产

本目录只提交验证契约，不提交会议媒体、人工标注或设备证据。默认 ASR 保持 FunASR；基准结果只能作为后续引擎决策的输入，不能自动修改产品默认值。

Go/MyGo 重构改变客户端与调度实现，不自动改变 ASR 引擎或本目录验收标准。`native:runtime:acceptance` 的固定合成音频、`native:meeting:acceptance` 的窗口链路和 `native:build:matrix` 的编译结果均不能替代这里的真实媒体质量与 8 GiB 设备证据。当前命令分工见[开发指南](../../docs/development.md)。

## 本地准备

1. 将脱敏媒体和人工标注放在受控目录。标注 JSON 使用 `schemaVersion=1`、`transcript` 和可选的 `speakerTurns: [{ startMs, endMs, speaker }]`。
2. 按 `manifest.schema.json` 创建被忽略的 `manifest.local.json`。每个文件填写 SHA-256；`engines` 必须各有一个 `baseline` 和 `candidate`，`command` 是 Python 与 Runner 的命令前缀，脚本会追加任务参数。
3. 运行 `pnpm asr:fixtures:check`，再运行 `pnpm asr:benchmark`。脚本不下载、不替换样本，不记录媒体绝对路径，也不读取或输出凭据变量。
4. 在对应物理设备按 `smoke-input.example.json` 创建被忽略的 `smoke.local.json`，逐项填写 `passed`、`failed` 或 `blocked` 和可审计说明，再运行 `pnpm platform:smoke`。
5. 将三类平台同一 commit 的 smoke 与基准 JSON 放进同一证据目录，运行 `pnpm asr:evidence:check -- --evidence-dir <目录>`。

`run-asr-benchmark.mjs` 直接执行两个 Runner，计算 CER、WER、DER、失败率、P95 实时率、峰值 RSS、CPU、冷启动、总耗时和安装目录大小。若仓库有未提交改动，它默认拒绝生成正式证据；`--allow-dirty` 只能生成探索结果，聚合门禁仍会拒绝该结果。

8 GiB 是性能证据档位，不是“至少 8 GiB 即等价”。更高配置设备可以完成兼容 smoke，但不能关闭低配置性能门禁。

## 实时双人重叠增强筛选

`python/funasr-runner/tools/evaluate_live_overlap.py` 提供独立、显式运行的候选筛选，不改变应用设置、实时 Runner、运行时依赖或用户资料。`live-overlap-inputs.json` 只固定这项实验的源码、权重、许可证及纯 Python wheel 的 URL、版本和 SHA-256；它不是客户端安装清单。若候选通过质量、资源和目标设备验收，产品接入仍须回到共享 `runtime-manifest.json`、三平台锁与安装验证流程。

可选候选为 `tdanet-2ms`、`tdanet-4ms`、`mossformer2`。TDANet 两版本各约 28.5 MiB，MossFormer2 原始训练 checkpoint 约 639 MiB（包含优化器；推理时不使用优化器）。下载物只放隔离目录。脚本逐件核验，再从固定源码构造模型、以 `weights_only=True` 加载并严格匹配参数；TDANet 旧 checkpoint 的版本对象仅以 pickle 字节码检查替换成普通字符串，不执行普通 pickle 回退。额外 wheel 只在实验进程中 zip-import，不向应用托管 Python 安装包。代码许可证和模型声明仍不能代替完整分发许可审查。

准备三类控制样例：单人、无重叠轮换、双人重叠。当前工具只接受明确标注 `synthetic: true` 的合成语音，媒体必须为每条最多 10 秒、16 kHz、单声道 PCM16 WAV，填写实际大小和 SHA-256。文件相对 manifest 定位，禁止绝对路径、路径越界和符号链接；报告只保存错误数、时间、摘要和资源数据，不保存逐字稿或媒体路径。

Manifest 结构：`schemaVersion: 1`、`synthetic: true`、`utterances` 对象与 `cases` 数组。每个 utterance 含 `file`、`size`、`sha256`、`text`；每个 case 含唯一 `id`、一或两个 utterance ID 的 `speakers`、`gapMs`。`gapMs` 为 -1000..1000 的整数，负数表示重叠，或 `"full"` 表示同时开始。两路各使用 0.5 增益。三组必须用同一输入、模型、线程数和 Runner 进行比较。

使用已验证、隔离的项目运行时解释器执行（下列 `python` 指该绝对路径），所有参数路径须为绝对路径、报告须不存在：

```sh
python -I -B python/funasr-runner/tools/evaluate_live_overlap.py prepare \
  --candidate tdanet-4ms --assets /absolute/isolated-overlap-assets
python -I -B python/funasr-runner/tools/evaluate_live_overlap.py run \
  --candidate baseline --assets /absolute/isolated-overlap-assets \
  --fixtures /absolute/synthetic-fixtures.json \
  --asr-model /absolute/verified-stream-model --vad-model /absolute/verified-vad-model \
  --output /absolute/new-baseline.json
python -I -B python/funasr-runner/tools/evaluate_live_overlap.py run \
  --candidate tdanet-4ms --assets /absolute/isolated-overlap-assets \
  --fixtures /absolute/synthetic-fixtures.json \
  --asr-model /absolute/verified-stream-model --vad-model /absolute/verified-vad-model \
  --output /absolute/new-candidate.json
python -I -B python/funasr-runner/tools/evaluate_live_overlap.py summarize \
  --baseline-report /absolute/new-baseline.json --candidate-report /absolute/new-candidate.json \
  --output /absolute/new-summary.json
```

每个候选应串行执行，避免 CPU 争用污染耗时。CER 包含删、替、插字；分离的两路以对参考稿最有利的排列计分，但保留两路全部文字以惩罚重复。这是质量上界，不能当成已实现的讲话人归属或字幕合并。RTF 是“分离＋逐路 ASR”耗时除以原音频时长，包含 ASR 的 1 秒静音收尾计算，不含加载、翻译、GUI、重叠检测或持续窗口拼接；RSS 是实验单进程高水位，不是完整客户端进程树。Windows 资源统计返回未测。三个控制组缺失、模型/输入不同、计数无效会拒绝比较；不减少重叠错误、损伤单人/轮换或 RTF≥1 都会阻断初筛。即使初筛无阻断，`integrationReady` 仍为 false，真实麦克风语料、误触发率、连续声道对齐、全部进程资源和目标设备必须另外验收。

### 受控重叠触发实验

对候选的 `prepare` 和 `run` 都加 `--overlap-gate`，可启用独立检测后再分离的路径。当前仅固定 darwin/arm64 实验用 ONNX Runtime wheel，拒绝其他平台冒用；该运行时与 Pyannote segmentation 3.0 ONNX 转换资产同样核验摘要，额外下载约 22 MiB，不加入产品依赖。模型转换来源为 sherpa-onnx 的 `speaker-segmentation-models` 发行资产，原模型 MIT 许可证随输入保存，完整分发审查尚未完成。安装使用临时隔离目录，不修改托管解释器。

检测使用七类 powerset 输出中的双人类别，连续至少 150 ms 才进入分离；单人、轮换和短噪点保留原转写。阈值固定在实验输入中，不使用参考文字、case 分类或能量猜测。测试仅处理最长 9 秒的短片段，加上下文到 10 秒；这不是已实现的实时检测器。启用后的 RTF 包含检测耗时，报告记录触发结果及持续时间，仍须验收短重叠漏检和真实多人误触发。未触发时不执行分离和第二路转写，不能把全部样例强制分离造成的单人退化带入产品。

### 当前产品重叠增强对照

`evaluate_live_overlap.py run --runtime-enhancement` 使用产品的 `live_overlap.py` 有界窗口、实际检测阈值、声道对齐和字幕合并；`--candidate baseline` 为未增强对照，`--candidate tdanet-4ms` 为增强。其余 `--assets`、`--fixtures`、`--asr-model`、`--vad-model`、`--output` 与上面的独立筛选相同；增强还需 `--runtime-model` 与 `--runtime-engine` 指向 Installer 已验证的可选资源目录。文件按生产 manifest 再次核对，不执行下载。两份报告都使用相同 `--runtime-enhancement` 参数，再用 `summarize` 比较。

生产路径的短片段对照关闭特征随机扰动；未重叠区计普通 CER，重叠区允许参考说话顺序交换，但两个输出的全部文字、重复和幻觉都计入，不能丢掉较差一路。它仍是短样本筛查：完整连续音频、真实麦克风、翻译持久化与 GUI 必须单独验证，不能把 `screenBlockers: []` 当作全产品验收通过。
