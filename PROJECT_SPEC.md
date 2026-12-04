# 传声器指向测量台产品规格

测量单只传声器方位频响的录音工程师使用本工作台。录音工程师导入不同角度的双声道测量录音，第二声道为同步参考。工作台对每条 PCM 录音做相干归一化频响估计，以 0 度为轴向基准计算极图、半功率交点和前后比。

## 输入和产物

导入 JSON。`captures` 的每项含 `angle` 和 Base64 编码的 `wav`，左轨接被测传声器，右轨接同步参考。各录音需为同采样率的双声道 PCM16。其余字段为 `fft`、`frequencies`、`minimum_coherence`、`max_gap`。角度单位为度，频率单位为 Hz。

也可提交双激励工单：提供 `excitations`（恰好两路，各含 `name`、`start_min`/`start_max` 起始频率区间、`max_drift` 单位时间最大漂移 Hz/s、`target` 目标频率与 `tolerance` 容差）后即按双激励模式计算，`frequencies` 留空。每路激励一个频带，极图沿用激励名称。

载入或导入一组转台录音，选择频点查看极图、半功率宽度和前后比。逐角度装入原音后可在浏览器音频控件回听，也可下载完整 JSON 测量报告。

## 计算规则

每段录音至少有三个窗口。对两轨做加窗频谱，按参考自谱和交叉谱估计幅值与相位。削顶、参考过弱及相干度不足保留对应原因。仅从有效轴向基准归一化，缺测或相邻间距超过上限的角段断开。

双激励模式下，逐窗在参考轨识别窄带峰（不低于最强峰 1/16 幅度的局部峰），按各激励的起始区间与漂移锥归属检测：每个检测必须能唯一解释，两路同频格或身份多解的窗不参与估计。停发后若两种身份都可能接回，待后续参考证据排除一条路径后再恢复归属；录音结束仍多解的窗不报告该激励测值。仅把落在工单目标频率容差内的可信窗计入该激励的相干与幅相估计，停发、多解、偏离与干扰的时间段按角度留存回查。

## 工作流

| 工作流 | 操作 | 成功表现 | 异常或反例 | 检查名 |
| --- | --- | --- | --- | --- |
| 解析同步测量文件 | 导入测量 JSON | 读取两轨 PCM 并检查采样率与窗数 | 单声道、截断或异采样率失败 | `format` |
| 以同步参考估计频带响应 | 计算测量 | 同一频带使用独立参考通道估计电平、相位和相干性 | 参考静音或相干不足留出缺测 | `reference` |
| 建立轴向基准 | 查看所选频带的极图 | 零度为 0 dB，报告仍保留绝对轴向电平 | 缺少有效零度时无法报告相对轴向量 | `axis` |
| 半功率与前后比 | 查看所选频带的指标 | 从相邻有证据的方位估计半功率交点和前后比 | 极图中孤立采样不能完成插值 | `beam` |
| 断开证据不足的角段 | 设定角距门限后重算 | 角段断开且报告保留独立有效采样 | 跨度超限时不生成相交点 | `gap` |
| 跟踪双激励各时段频率 | 导入双激励工单 | 两路一起跳频格仍按漂移锥保持身份，拾音响应分别归属 | 同频格或身份多解的窗不用于估计 | `track` |
| 停发接回与旁瓣抑制 | 计算双激励测量 | 中断路重新出现时按漂移锥接回，旁瓣强于停发路也不误认 | 停发段未剔除或身份接错即失败 | `resume`、`sidelobe` |
| 多解接回的证据恢复 | 双路同时停发后接回 | 后续参考证据排除一条路径后恢复归属 | 始终多解的段不报告该激励测值 | `ambiguity` |
| 目标频率容差内取值 | 查看激励极图 | 仅容差内的可信读数进入该激励极图 | 偏离段计入测值即失败，偏离段可回查 | `deviation` |

## 模块与边界

`cmd/workbench` 启动进程。`internal/webkit` 负责 HTTP 协议、请求大小限制和检查入口。`internal/product` 负责 JSON 输入、调用领域逻辑和输出。`web/js` 负责表单、图形或播放控件和导出交互。

- `internal/measure/aggregate.go` 提供 `aggregate`。
- `internal/measure/angles.go` 提供 `angleBrackets`。
- `internal/measure/beam.go` 提供 `beam`、`crossing`。
- `internal/measure/calibrate.go` 提供 `calibrate`。
- `internal/measure/detect.go` 提供 `detectTones`。
- `internal/measure/grid.go` 提供 `order`。
- `internal/measure/measure.go` 提供 `Analyze`。
- `internal/measure/metrics.go` 提供 `atAngle`、`metrics`。
- `internal/measure/spectrum.go` 提供 `analyze`。
- `internal/measure/track.go` 提供 `track`。
- `internal/measure/validate.go` 提供 `validate`。
- `internal/measure/wav.go` 提供 `DecodeWAV`。
- `internal/measure/window.go` 提供 `window`。

## 验证

`./build/workbench -check all` 通过同一服务路由执行上述样例和失败分支。项目使用确定性合成数据，不需要账户、数据库或远程服务。独立测试套件留待后续维护。
