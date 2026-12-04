# 传声器指向测量台产品规格

测量单只传声器方位频响的录音工程师使用本工作台。录音工程师导入不同角度的双声道测量录音，第二声道为同步参考。工作台对每条 PCM 录音做相干归一化频响估计，以 0 度为轴向基准计算极图、半功率交点和前后比。

## 输入和产物

导入 JSON。`captures` 的每项含 `angle` 和 Base64 编码的 `wav`，左轨接被测传声器，右轨接同步参考。各录音需为同采样率的双声道 PCM16。其余字段为 `fft`、`frequencies`、`minimum_coherence`、`max_gap`。角度单位为度，频率单位为 Hz。

载入或导入一组转台录音，选择频点查看极图、半功率宽度和前后比。逐角度装入原音后可在浏览器音频控件回听，也可下载完整 JSON 测量报告。

## 计算规则

每段录音至少有三个窗口。对两轨做加窗频谱，按参考自谱和交叉谱估计幅值与相位。削顶、参考过弱及相干度不足保留对应原因。仅从有效轴向基准归一化，缺测或相邻间距超过上限的角段断开。

## 扫测辅助平面指向因子规则

工单 `work_order` 给出因子门槛 `threshold`、报告精度 `factor_decimals` 与整圈功率每度最大变化 `max_change_per_degree`，并可给 `planned_stations` 计划方位网格；扫测单 `sweeps` 给出实测频率、起止角、转动方向与角弧累计传递功率范围（线性传递功率·度）。

- 因子定义为 D = 实测轴向功率 P₀ 除以整圈角平均功率，即 D = 360 / ∫₀³⁶⁰ q(θ)dθ，q = P/P₀。轴向功率取自 0° 定点的有效 `GainDB`（10^(GainDB/10)）；无通过现有判据的 0° 读数时该带结论为 `pending/axis_unavailable`。
- 仅 `status:"measured"` 的定点读数作为锚点；扫测单只在其实测频率与该带 `Actual`（FFT bin 频率）相符时入带，其累计范围与每度变化限制都除以 P₀ 换到轴向基准。
- 相邻可信定点按圆周顺序成对：仅当角距 ≤ `max_gap` 且该弧内没有计划缺站或失败录音时，把弧内网格节点按角度线性插在两锚点连线上；否则曲线在该段自由，只受非负与斜率限制。
- 功率曲线在角度证据网格（全部站角与本带匹配扫测的弧端，跨零弧在 0° 分段）上为分段线性；节点功率非负，每段满足 |Δq| ≤ (M/P₀)·Δθ，包围跨零的首尾段同样约束。扫测弧积分用梯形系数写成线性区间约束；全部在用扫测必须由同一条曲线解释。
- 用两阶段单纯形分别求整圈积分的最小/最大值，换算 D 的最紧可证区间，端点按工单精度向外取整为报告范围，全精度界保留在 `proven_min/max`。整段（全精度下界）≥ 门槛判 `pass`；整段上界 < 门槛判 `fail`；跨门槛或数值无界/证据不足判 `pending`；联合约束不可行判 `conflict`，并依次定位定点与工单不相容、单张扫测与定点不相容、或最小不相容扫测核及两两冲突，输出涉及的扫测单 id 与方位。
- 复核人停用扫测单经 `disabled_sweeps` 与 `disable_log` 随同一 POST 重算；网格对停用保持稳定（仍含全部匹配单弧端），停用后可行集扩大、范围只放宽。报告 `acceptance` 段回显工单、全部扫测单及状态、停用记录、各带范围/结论/冲突与各站状态，保证可复算。

## 工作流

| 工作流 | 操作 | 成功表现 | 异常或反例 | 检查名 |
| --- | --- | --- | --- | --- |
| 解析同步测量文件 | 导入测量 JSON | 读取两轨 PCM 并检查采样率与窗数 | 单声道、截断或异采样率失败 | `format` |
| 以同步参考估计频带响应 | 计算测量 | 同一频带使用独立参考通道估计电平、相位和相干性 | 参考静音或相干不足留出缺测 | `reference` |
| 建立轴向基准 | 查看所选频带的极图 | 零度为 0 dB，报告仍保留绝对轴向电平 | 缺少有效零度时无法报告相对轴向量 | `axis` |
| 半功率与前后比 | 查看所选频带的指标 | 从相邻有证据的方位估计半功率交点和前后比 | 极图中孤立采样不能完成插值 | `beam` |
| 断开证据不足的角段 | 设定角距门限后重算 | 角段断开且报告保留独立有效采样 | 跨度超限时不生成相交点 | `gap` |
| 扫测单辅助平面指向验收 | 载入工单与匀速扫测单，按频带查看因子范围/结论，停用单张扫测重算 | 定点单独跨门槛待查；两张重叠且同跨缺站的扫测合用后整段达标判通过；改动一张后两张各自可行却共同无解时点名冲突单 | 轴向缺测、频率与实际频带不符、累计范围倒置、联合无解 | `sweep` |

## 模块与边界

`cmd/workbench` 启动进程。`internal/webkit` 负责 HTTP 协议、请求大小限制和检查入口。`internal/product` 负责 JSON 输入、调用领域逻辑和输出。`web/js` 负责表单、图形或播放控件和导出交互。

- `internal/measure/aggregate.go` 提供 `aggregate`。
- `internal/measure/angles.go` 提供 `angleBrackets`。
- `internal/measure/beam.go` 提供 `beam`、`crossing`。
- `internal/measure/calibrate.go` 提供 `calibrate`。
- `internal/measure/grid.go` 提供 `order`。
- `internal/measure/measure.go` 提供 `Analyze`。
- `internal/measure/metrics.go` 提供 `atAngle`、`metrics`。
- `internal/measure/spectrum.go` 提供 `analyze`。
- `internal/measure/validate.go` 提供 `validate`。
- `internal/measure/wav.go` 提供 `DecodeWAV`。
- `internal/measure/window.go` 提供 `window`。
- `internal/measure/acceptance.go` 提供 `Acceptance`、弧几何与冲突诊断。
- `internal/measure/lp.go` 提供 `solveLP`（两阶段单纯形）。
- `internal/measure/scenario_sweep.go` 提供 `SweepScenario`、`CloneInput` 确定性核对样例。
- `web/js/acceptance.js` 提供验收面板渲染与停用交互，`web/js/labels.js` 提供状态/结论中文标签。

## 验证

`./build/workbench -check all` 通过同一服务路由执行上述样例和失败分支（含 `sweep` 三阶段核对）。项目使用确定性合成数据，不需要账户、数据库或远程服务。`go test ./...` 另含 LP 手算例与扫测场景的包内断言；`examples/` 提供可导入的三阶段 JSON 样例。
