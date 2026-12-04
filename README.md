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

## 器件角频容差包络验收

`POST /api/envelope-acceptance` 接收规格圆周表（上下界）、实测角频格、合同角频范围与面积门槛、角距/对数频率距门限。规格与实测表各自按声明的对角线把单元拆成两个三角形，在角度与对数频率坐标上做分段线性插读；实测单元需四顶点可信且角距、频距均不超限才算有证据。

报告把已确认高出上界、低过下界和未测区域分开，按 4-邻接求连续区（仅点相触不合并、过零度合并），同侧连续越界区面积达到合同门槛才判不合格；未测区若可能与相邻同侧越界区接通并凑够门槛则判待测，证据充分才签合格。样本见 `GET /api/envelope-acceptance/sample`，规则与复查样本见 `PROJECT_SPEC.md`。

## 运行检查

```sh
./build/workbench -check all
```

`-check` 也接受单个工作流名。检查通过生产 HTTP 入口，使用内置确定性数据。详细规则和工作流见 `PROJECT_SPEC.md`。独立测试套件留待后续维护。
