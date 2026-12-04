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

## 扫测辅助的平面指向因子验收

导入 JSON 还可带 `work_order`（工单：`threshold` 因子门槛、`factor_decimals` 报告精度、`max_change_per_degree` 每度最大变化、`planned_stations` 计划方位网格）与 `sweeps`（匀速扫测单：`id`、实测 `frequency`、`start_angle`/`end_angle`、`direction`（`inc` 角度增大或 `dec` 角度减小）、`cumulative_min`/`cumulative_max` 该角弧累计传递功率范围，单位线性传递功率·度）。

工作台按频带给出平面指向因子 D = 实测轴向功率 ÷ 整圈角平均功率：

- 只采用通过现有判据（`status:"measured"`、相干度达标、未削顶）的定点读数；扫测频率必须与该带 FFT 实际频率 `actual` 相符，扫测累计范围与定点功率都换到以 0° 实测轴向功率为 1 的同一基准；缺少可信 0° 轴向读数时该带判「待查」。
- 相邻可信定点间，仅当角距不超过 `max_gap` 且中间没有计划缺站或失败录音时，才按角度线性插读；其余角段由求解器在「功率非负 + 每度最大变化（含跨零角弧）」下重建同一条功率曲线。
- 每条在用扫测单的角弧累计范围都是该曲线的线性约束；用两阶段单纯形求整圈积分的最小/最大值，得到 D 的最紧可证区间，并按工单精度向外取整报告。整段 ≥ 门槛判通过，整段 < 门槛判未通过，跨门槛或证据不足判待查；约束联合无解时给出不能同时成立的扫测单/定点（含最小冲突核与两两冲突）。
- 原极图保留全部站状态：实测点与轮廓照旧，失败录音画红色菱形，计划缺站画琥珀色菱形，在用扫测弧按单着色并对跨零弧分段。验收面板可取消勾选一张扫测单，写入 `disabled_sweeps`/`disable_log` 后经同一接口重算该带范围与结论；下载报告的 `acceptance` 段保留所用扫测单、停用记录、范围、结论与冲突诊断。

点页面顶部「扫测验收核对样例」载入确定性核对数据；`examples/` 下另有 `sweep-acceptance.json`（两张部分重叠、同跨 120° 缺站的扫测单合用后通过）、`sweep-fixed-only.json`（定点单独待查）与 `sweep-conflict.json`（改动一张后两张各自可行却共同无解），详见 `examples/README.md`。

## 项目输入

导入 JSON。`captures` 的每项含 `angle` 和 Base64 编码的 `wav`，左轨接被测传声器，右轨接同步参考。各录音需为同采样率的双声道 PCM16。其余字段为 `fft`、`frequencies`、`minimum_coherence`、`max_gap`，以及可选的 `work_order`、`sweeps`、`disabled_sweeps`、`disable_log`（见上节）。角度单位为度，频率单位为 Hz。

通过 `GET /api/polar-mic/sample` 获取内置项目 JSON，通过 `GET /api/polar-mic/sweep-sample` 获取扫测验收核对样例；将同结构的 JSON 提交到 `POST /api/polar-mic` 可得到工作流结果（含 `acceptance` 验收段）或可读错误。服务默认仅监听本机。浏览器前端使用 HTML、CSS 和原生 JavaScript 模块。

## 运行检查

```sh
./build/workbench -check all
```

`-check` 也接受单个工作流名：`format`、`reference`、`axis`、`beam`、`gap`、`sweep`。`sweep` 经生产 HTTP 入口核对「定点单独不足以签发 → 合用两张部分重叠且同跨缺站的扫测单后通过 → 改动一张使两张各自可行却共同无解并点名冲突单」的完整链条，另含停用重算、跨零角弧、频率匹配与报告保留分支。检查通过生产 HTTP 入口，使用内置确定性数据。详细规则和工作流见 `PROJECT_SPEC.md`。领域逻辑另有 `go test ./...`（LP 求解与三阶段场景断言）。
