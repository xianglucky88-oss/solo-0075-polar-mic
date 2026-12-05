# 传声器指向测量台产品规格

测量单只传声器方位频响的录音工程师使用本工作台。录音工程师导入不同角度的双声道测量录音，第二声道为同步参考。工作台对每条 PCM 录音做相干归一化频响估计，以 0 度为轴向基准计算极图、半功率交点和前后比。

## 输入和产物

导入 JSON。`captures` 的每项含 `angle` 和 Base64 编码的 `wav`，左轨接被测传声器，右轨接同步参考。各录音需为同采样率的双声道 PCM16。其余字段为 `fft`、`frequencies`、`minimum_coherence`、`max_gap`。角度单位为度，频率单位为 Hz。

可选 `acceptance` 字段承载侧后窄陷验收工单：顶层给出每站等长、互不重叠的 `silence_blocks` 与 `excitation_blocks`（样本序号半开区间），`orders` 逐项给出请求 `frequency`、参考 `minimum_amplitude`、`required_decay_db` 与 `confidence`，工单也可自带块定义覆盖顶层。窄陷频点必须出现在 `frequencies` 中。

载入或导入一组转台录音，选择频点查看极图、半功率宽度和前后比。逐角度装入原音后可在浏览器音频控件回听，也可下载完整 JSON 测量报告。带验收工单时，报告对应 `bands[].null` 给出每站参考/拾音真幅度的置信区间、状态、相对衰减签发与区间约束的半功率交角。

## 计算规则

每段录音至少有三个窗口。对两轨做加窗频谱，按参考自谱和交叉谱估计幅值与相位。削顶、参考过弱及相干度不足保留对应原因。仅从有效轴向基准归一化，缺测或相邻间距超过上限的角段断开。

窄陷验收以每站静音块标定的平稳高斯白噪声为底噪证据（标定确认同站同通道静音与激发噪声水平相同，不同站/通道可不同），计入 16-bit 量化误差：

- 静音块单频点周期图能量按等效自由度卡方分布给出噪声方差的双侧置信区间，并以量化噪声方差为确定性下限。
- 激发块能量按非中心卡方分布反解同频正弦真幅度。仅当参考幅度置信上界低于 `minimum_amplitude` 才判 `not_excited`；参考区间跨过门槛判 `review`；参考下界达标后拾音仍无法与底噪分开时给 `pickup_unresolved`，只有幅度上界、不报零或相位；可靠且可分辨的响应仍须通过原相干筛查，否则判 `incoherent`。削顶或静音/激发证据不足的台位判 `review`。
- 仅当 0° 台位为可信测得点（`axis_pass`）才作零轴归一化；传递幅度有可信正下界的台位才进入相对衰减签发，相对电平置信上界不高于 `-required_decay_db` 才确认达到衰减。
- 半功率交角按现有 `max_gap` 用相邻有证据台位的幅度区间约束角度上下界；上界台位、未激发与待查台位不得当作测得点，也不得跨过补点。

## 工作流

| 工作流 | 操作 | 成功表现 | 异常或反例 | 检查名 |
| --- | --- | --- | --- | --- |
| 解析同步测量文件 | 导入测量 JSON | 读取两轨 PCM 并检查采样率与窗数 | 单声道、截断或异采样率失败 | `format` |
| 以同步参考估计频带响应 | 计算测量 | 同一频带使用独立参考通道估计电平、相位和相干性 | 参考静音或相干不足留出缺测 | `reference` |
| 建立轴向基准 | 查看所选频带的极图 | 零度为 0 dB，报告仍保留绝对轴向电平 | 缺少有效零度时无法报告相对轴向量 | `axis` |
| 半功率与前后比 | 查看所选频带的指标 | 从相邻有证据的方位估计半功率交点和前后比 | 极图中孤立采样不能完成插值 | `beam` |
| 断开证据不足的角段 | 设定角距门限后重算 | 角段断开且报告保留独立有效采样 | 跨度超限时不生成相交点 | `gap` |
| 侧后窄陷联合验收 | 带验收工单计算测量 | 区分未激发与拾音仅给上界，按置信度给区间并签发衰减与交角 | 削顶或静音证据不足留待查，零轴失去下界不签发 | `accept` |

## 模块与边界

`cmd/workbench` 启动进程。`internal/webkit` 负责 HTTP 协议、请求大小限制和检查入口。`internal/product` 负责 JSON 输入、调用领域逻辑和输出。`web/js` 负责表单、图形或播放控件和导出交互。

- `internal/measure/accept.go` 提供 `Analyze` 窄陷验收主流程、块校验与单站证据。
- `internal/measure/acceptstats.go` 提供卡方、F 与非中心卡方分布原语。
- `internal/measure/acceptbeam.go` 提供区间约束的半功率交角。
- `internal/measure/acceptdecay.go` 提供相对衰减签发。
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

## 验证

`./build/workbench -check all` 通过同一服务路由执行上述样例和失败分支。项目使用确定性合成数据，不需要账户、数据库或远程服务。独立测试套件留待后续维护。
