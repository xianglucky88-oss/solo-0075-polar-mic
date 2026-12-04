# 扫测辅助平面指向验收 · 核对样例

这组 JSON 是「转台平面指向验收」的确定性核对数据，可直接在工作台页面点
「扫测验收核对样例」载入，或用「导入项目」选择本目录文件，也可以 POST 到
`/api/polar-mic` 复算。所有录音由内置确定性合成数据生成，11 个定点站
（0°–330° 每 30°，唯独 120° 为计划缺站，没有录音），频带实际频率 1000 Hz。

工单参数（`work_order`）：

- `threshold = 1.45`：平面指向因子门槛 D ≥ 1.45 才达标；
- `factor_decimals = 2`：报告范围按 2 位小数向外取整；
- `max_change_per_degree = 0.015`：整圈线性传递功率每度最大变化（与扫测累计
  功率同一基准），跨零角弧同样适用；
- `planned_stations`：完整计划方位网格，含无录音的 120°。

两张扫测单部分重叠且都跨过 120° 缺站：

| 扫测单 | 角弧 | 方向 | 累计功率范围（线性功率·度） | 真实曲线积分 |
| --- | --- | --- | --- | --- |
| `SW-01` | 60°→135° | 角度增大 `inc` | [33, 43] | 38.1375 |
| `SW-02` | 105°→180° | 角度增大 `inc` | [24, 34] | 29.1000 |

两张弧在 [105°,135°] 重叠（含 120°），各自还有不重叠段。定点读数编码的
轴向归一功率曲线在 120° 有深谷（q=0.22），相邻可信定点为 90°（q=0.62）与
150°（q=0.55），中间有计划缺站，按规则不得线性插读。

## 三个文件与预期结论

| 文件 | 情形 | 预期结论 | 可证因子范围（全精度） |
| --- | --- | --- | --- |
| `sweep-acceptance.json` | 两张扫测单合用 | `pass`（通过） | D ≈ [1.4800, 1.5301]，工单精度报告 `[1.47, 1.54]`，整段 ≥ 1.45 |
| `sweep-fixed-only.json` | `disabled_sweeps` 停用两张单 | `pending` / `threshold_crossed`（待查） | D ≈ [1.3781, 1.5301]，跨过 1.45，定点单独不足以签发 |
| `sweep-conflict.json` | 把 `SW-01` 累计范围改为 [52, 56] | `conflict`（已证无解） | 诊断点名 `SW-01` 与 `SW-02` 两两冲突，相关方位含 120° |

冲突变体的关键性质：改动后的 `SW-01` 单独与全部定点、非负和每度变化限制
仍然相容（存在一条曲线，但其因子区间整体低于门槛，判 `fail`）；`SW-02`
单独也相容（`pass`）；唯有两张合用时不存在同一条功率曲线。工作台的
`./build/workbench -check sweep` 把这三段以及停用重算、跨零约束、频率匹配、
报告往返保留全部走生产 HTTP 入口断言一遍。

## 复算方式

```sh
# 构建并运行包含本核对的全部工作流检查
mkdir -p build && CGO_ENABLED=0 go build -o build/workbench ./cmd/workbench
./build/workbench -check sweep

# 或启动服务后用 curl 复算
./build/workbench -addr 127.0.0.1:8080
curl -s -X POST http://127.0.0.1:8080/api/polar-mic \
  -H 'Content-Type: application/json' \
  --data-binary @examples/sweep-acceptance.json | python3 -m json.tool
```

页面上取消勾选任一扫测单即写入 `disabled_sweeps` 与 `disable_log` 并经同一
接口重算；下载的「传声器测量报告.json」中 `acceptance` 段保留工单、全部扫测单
原始字段、每张单的 `used/disabled/frequency_mismatch` 状态、停用记录、各带
范围与结论和冲突诊断，接手人可据此复算。
