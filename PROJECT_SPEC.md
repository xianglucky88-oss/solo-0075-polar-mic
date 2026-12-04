# 传声器指向测量台产品规格

测量单只传声器方位频响的录音工程师使用本工作台。录音工程师导入不同角度的双声道测量录音，第二声道为同步参考。工作台对每条 PCM 录音做相干归一化频响估计，以 0 度为轴向基准计算极图、半功率交点和前后比。

## 输入和产物

导入 JSON。`captures` 的每项含 `angle` 和 Base64 编码的 `wav`，左轨接被测传声器，右轨接同步参考。各录音需为同采样率的双声道 PCM16。其余字段为 `fft`、`frequencies`、`minimum_coherence`、`max_gap`。角度单位为度，频率单位为 Hz。

载入或导入一组转台录音，选择频点查看极图、半功率宽度和前后比。逐角度装入原音后可在浏览器音频控件回听，也可下载完整 JSON 测量报告。

## 计算规则

每段录音至少有三个窗口。对两轨做加窗频谱，按参考自谱和交叉谱估计幅值与相位。削顶、参考过弱及相干度不足保留对应原因。仅从有效轴向基准归一化，缺测或相邻间距超过上限的角段断开。

## 工作流

| 工作流 | 操作 | 成功表现 | 异常或反例 | 检查名 |
| --- | --- | --- | --- | --- |
| 解析同步测量文件 | 导入测量 JSON | 读取两轨 PCM 并检查采样率与窗数 | 单声道、截断或异采样率失败 | `format` |
| 以同步参考估计频带响应 | 计算测量 | 同一频带使用独立参考通道估计电平、相位和相干性 | 参考静音或相干不足留出缺测 | `reference` |
| 建立轴向基准 | 查看所选频带的极图 | 零度为 0 dB，报告仍保留绝对轴向电平 | 缺少有效零度时无法报告相对轴向量 | `axis` |
| 半功率与前后比 | 查看所选频带的指标 | 从相邻有证据的方位估计半功率交点和前后比 | 极图中孤立采样不能完成插值 | `beam` |
| 断开证据不足的角段 | 设定角距门限后重算 | 角段断开且报告保留独立有效采样 | 跨度超限时不生成相交点 | `gap` |
| 双叶多瓣跨带跟踪验收 | 载入双频双叶资料并计算 | 跨零段合并、强弱交换、等宽争议配对保留待查 | 把并列方案静默二选一或把未证实端报成宽度 | `lobes` |

## 多叶角段与跨频带跟踪规则

双叶型传声器的最强瓣可能位于侧面，相邻频带的最强瓣也可能交换。在既有 0° 轴向基准指标之外：

1. 每个频带以本带最强可信采样（状态 `measured` 且有 `gain_db`）的电平加 `halfPower`（−3.0103 dB）作为**统一半功率线**，该线对本带所有角段一致，不按各瓣峰值分别划线。
2. 在 0°–360° 圆环上枚举线以上的极大连续采样序列，识别全部连通角段；跨越 360°/0° 接缝的后缀与前缀自动合并为同一跨零段。
3. 段端只有在两个**相邻有效点**分处线两侧、且边的角距不超过 `max_gap` 时，才用线性插值给出真实交点并报告端点角；录音无效（无 `gain_db`）或角距超限的一端保留为 `confirmed=false`，`reason` 为 `invalid` 或 `gap`，并保留线以上最外采样的 `evidence_angle`；两端未全部证实的段不报告 `width`。
4. 相邻频带（`bands[i]` 与 `bands[i+1]`）以各瓣圆弧的圆环重叠宽度为边权，求总共同角宽最大的一对一匹配（每瓣至多一个延续，允许不延续）。用子集 DP 求最优值并重建全部最优方案：唯一方案输出为 `tracking[].pairs`（`confirmed`）；存在多个最优方案时，所有方案共有的配对保留为 `confirmed`，其余争议配对进入 `disputed`（`pending`），全部方案列入 `schemes` 供人工待查。
5. 真 0° 轴灵敏度继续由 `Band.AxisDB`（0° 录音的绝对相干增益）单独保留与展示，不参与最强采样归一化。

`lobes` 检查使用 `internal/product/dual.go` 的确定性双频资料（24 个 15° 方位、500/1000 Hz）：500 Hz 最强为 105° 宽侧瓣（峰 +2 dB，0° 跨零瓣峰 −0.5 dB），1000 Hz 最强为 0° 跨零瓣（峰 +2 dB）；1000 Hz 的 75°/135° 对称分裂瓣与 500 Hz 的 105° 宽瓣形成两条等宽重叠，产生两个总分相同的最优方案。检查还追加 330° 静音（`invalid` 端）与删除 30° 并收紧门限（`gap` 端）两个变异分支。

## 模块与边界

`cmd/workbench` 启动进程。`internal/webkit` 负责 HTTP 协议、请求大小限制和检查入口。`internal/product` 负责 JSON 输入、调用领域逻辑和输出。`web/js` 负责表单、图形或播放控件和导出交互。

- `internal/measure/aggregate.go` 提供 `aggregate`。
- `internal/measure/angles.go` 提供 `angleBrackets`。
- `internal/measure/beam.go` 提供 `beam`、`crossing`。
- `internal/measure/calibrate.go` 提供 `calibrate`。
- `internal/measure/grid.go` 提供 `order`。
- `internal/measure/lobes.go` 提供 `segmentLobes`、`trackPair`、`arcOverlap`。
- `internal/measure/measure.go` 提供 `Analyze`。
- `internal/measure/metrics.go` 提供 `atAngle`、`metrics`。
- `internal/measure/spectrum.go` 提供 `analyze`。
- `internal/measure/validate.go` 提供 `validate`。
- `internal/measure/wav.go` 提供 `DecodeWAV`。
- `internal/measure/window.go` 提供 `window`。
- `internal/product/dual.go` 提供双频验收资料 `dualInput` 与 `VerifyDualReport`；`GET /api/polar-mic/sample/dual` 返回该资料。

## 验证

`./build/workbench -check all` 通过同一服务路由执行上述样例和失败分支（含 `lobes` 双叶验收）。项目使用确定性合成数据，不需要账户、数据库或远程服务；`go test ./...` 覆盖角段合并、未证实端与跨带匹配的纯算法语义。
