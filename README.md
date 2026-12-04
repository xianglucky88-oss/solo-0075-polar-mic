# 传声器指向测量台

录音工程师导入不同角度的双声道测量录音，第二声道为同步参考。工作台对每条 PCM 录音做相干归一化频响估计，以 0 度为轴向基准计算极图、半功率交点和前后比。

## 在 Linux 上启动

安装 Go 1.23 或以上版本和现代浏览器。运行使用 Go 标准库和嵌入式静态资源。

```sh
mkdir -p build && CGO_ENABLED=0 go build -o build/workbench ./cmd/workbench
./build/workbench -addr 127.0.0.1:8080
```

浏览器打开 `http://127.0.0.1:8080`；并行启动多个仓库时，为每个进程指定不同的 `-addr` 端口。页面会自动打开内置样例。

载入或导入一组转台录音，选择频点查看极图、半功率宽度和前后比。逐角度装入原音后可在浏览器音频控件回听，也可下载完整 JSON 测量报告。

## 项目输入

导入 JSON。`captures` 的每项含 `angle` 和 Base64 编码的 `wav`，左轨接被测传声器，右轨接同步参考。各录音需为同采样率的双声道 PCM16。其余字段为 `fft`、`frequencies`、`minimum_coherence`、`max_gap`。角度单位为度，频率单位为 Hz。

通过 `GET /api/polar-mic/sample` 获取内置项目 JSON。将同结构的 JSON 提交到 `POST /api/polar-mic` 可得到工作流结果或可读错误。服务默认仅监听本机。浏览器前端使用 HTML、CSS 和原生 JavaScript 模块。

`GET /api/polar-mic/sample/dual` 返回确定性的双频双叶验收资料：500 Hz 带最强瓣在 105° 侧面宽瓣、0° 跨零瓣较弱，1000 Hz 带最强瓣为 0° 跨零瓣（强弱交换），75°/135° 两个对称分裂瓣与 105° 宽瓣等宽重叠，形成两个总共同角宽相同的最优配对。页面上的“双叶跨零/强弱交换验收”按钮可直接载入该资料。

## 多叶角段与跨频带跟踪

双叶型传声器的最强瓣可能在侧面，相邻频带的最强瓣也可能交换，因此报告在原有以 0° 为基准的 `width` 之外，新增 `bands[].lobes` 与 `tracking`：

- 每个频带取本带最强**可信**采样（`gain_db` 有效），以其 −3.0103 dB（半功率）为该带唯一统一线；线上的每个连通角段输出为一个瓣。
- 段端交点只在两个相邻有效采样夹出、且角距不超过 `max_gap` 时由线性插值给出；角距超限或录音无效时该端 `confirmed=false` 并保留 `reason`（`gap`/`invalid`）与证据采样角，整段 `width` 留空。
- 跨越 0°/360° 接缝的同一段在圆环上合并为一个瓣（`cross_zero=true`），宽度按展开坐标跨零计算。
- 相邻频带按各瓣已证实角域的圆环重叠宽度建图，求总共同角宽最大的一对一延续（每瓣最多一个延续）；唯一最优方案记入 `tracking[].pairs`（`status=confirmed`）；存在并列最大方案时，共有延续仍确认，争议配对进入 `disputed`（`status=pending`），全部最优方案列入 `schemes` 待查。
- 真 0° 轴灵敏度仍由 `bands[].axis_db` 单独保留，不受最强采样归一化影响，页面“真零轴灵敏度”读数不变。

## 运行检查

```sh
./build/workbench -check all
```

`-check` 也接受单个工作流名（`format`、`reference`、`axis`、`beam`、`gap`、`lobes`）。`lobes` 经生产 HTTP 入口运行双频验收资料，并追加无效录音端与角距超限端两个变异分支。详细规则和工作流见 `PROJECT_SPEC.md`。领域算法另有 `go test ./...` 单元测试（跨零合并、未证实端、并列争议匹配等）。
