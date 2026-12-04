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

## 验证

`./build/workbench -check all` 通过同一服务路由执行上述样例和失败分支。项目使用确定性合成数据，不需要账户、数据库或远程服务。独立测试套件留待后续维护。

## 器件角频容差包络验收（`internal/envelope`）

对照器件的角度-频率容差包络做合格判定，经 `POST /api/envelope-acceptance` 提交，`GET /api/envelope-acceptance/sample` 取内置样本。

### 数据与插读

- 规格上下界与实测各自是一张圆周角度 × 对数频率表，断点可以不同。角度按圆周处理，末角允许写成首角 +360 的封口行；频率取自然对数后参与计算。
- 每个表格单元按声明的对角线（`back` 为左下-右上 `\`，`forward` 为左上-右下 `/`）拆成两个三角形，三角形内用重心坐标做分段线性插读。规格断点落在实测单元内部时，断点两侧分别在各自规格三角形内取值，规则不被打穿。
- 实测单元只有四个顶点全部可信（`trusted`）、且四条边的角距与对数频率距都不超过工单门限（`max_angle_gap_deg`、`max_log_freq_gap`）时，单元内部才算有证据；任一条件不满足即按未测处理。

### 分区、连通与判定

在合同角频矩形（`contract`）内用确定性细栅逐像素分类，面积单位为“度 × ln(Hz)”：

- 已确认高出上界（`above`）、低过下界（`below`）、未测（`unmeasured`）三类区域分开统计。
- 连通按 4-邻接：仅在角点相触不合并；角度维按圆周回绕，过零度的连通合并为一个区域并标记 `crosses_zero`，同时给出两瓣角度范围。
- 同侧越界只有连续区域面积达到 `area_threshold` 才判不合格。
- 每个未测区都当成可能与相邻的同侧越界区接通（仅边邻接计入，点相触不计），接通后面积可能达门槛则判待测（`pending`）；证据覆盖不足也判待测。只有证据覆盖区内结论充分才签合格（`pass`）。

### 复查样本（`-check`）

| 检查名 | 复查点 |
| --- | --- |
| `envelope_breakpoint` | 规格断点落在实测单元内部，越界区与未测区边邻接接通后达门槛 → 待测 |
| `envelope_seam` | 超限区跨零度，两瓣靠圆周回绕合并且达标 → 不合格 |
| `envelope_corner` | 左高右低两块越界仅在角点斜触，不同侧不合并、各自不达标且全覆盖 → 合格 |
| `envelope_below` | 低过下界独立成片且达标 → 不合格，与高出通道分开 |
| `envelope_clean` | 全覆盖且在界内 → 合格 |
| `envelope_format` | 非法输入经生产路由返回 422 |
