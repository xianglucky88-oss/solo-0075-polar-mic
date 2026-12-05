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

同一麦克风分两次装夹（水平面、竖直面）联合复核使用 `POST /api/polar-mic/reconcile`，样例来自 `GET /api/polar-mic/reconcile/sample`。该复核在两次装夹的有限角度修正范围和独立电参考的增益误差范围内，搜索能同时解释所有校核频率在正背两条共有射线上的修正；同一装夹的角度修正与两批增益差对所有频率共用。声压级以 dB 记，只在有效相邻角之间按角度线性插读，缺记录的交线不参与，覆盖只标缺证。存在多组可行修正且使主管要签的覆盖边界变化超过 `coverage_limit` 时，频带标为未定；明确矛盾时报告指出哪条射线在哪个频带冲突。签得过的频带给出以共有正轴为基准的两面已证覆盖，两个截面之间没有实际测量的方位不出覆盖值。

## 运行检查

```sh
./build/workbench -check all
```

`-check` 也接受单个工作流名。检查通过生产 HTTP 入口，使用内置确定性数据。详细规则和工作流见 `PROJECT_SPEC.md`。独立测试套件留待后续维护。
