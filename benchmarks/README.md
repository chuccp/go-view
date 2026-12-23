# go-view benchmarks

三个基准覆盖不同路径：

| 基准 | 场景 |
|---|---|
| `goview-document` | 约 2 万字符 Markdown，每帧改变布局宽度 |
| `goview-grid` | 30×20 单元格，每帧更新文本和背景 |
| `goview-partial` | 30×20 单元格，每帧只更新一个单元格 |

## 运行

```sh
BENCH_WARMUP=120 BENCH_FRAMES=600 \
go run ./benchmarks/goview-document

BENCH_WARMUP=120 BENCH_FRAMES=600 \
go run ./benchmarks/goview-grid

BENCH_WARMUP=120 BENCH_FRAMES=600 \
go run ./benchmarks/goview-partial
```

环境变量：

| 变量 | 作用 |
|---|---|
| `BENCH_WARMUP` | 预热帧数，默认 120 |
| `BENCH_FRAMES` | 测量帧数，默认 600 |
| `BENCH_AUTOSTART` | 不等待 Window 激活自动开始 |
| `BENCH_TRACE` | 输出启动和测量阶段 |
| `BENCH_PROFILE` | 写入 CPU profile |

输出 JSON：

```json
{
  "frames": 600,
  "wallUs": 9990000,
  "p50Us": 16650,
  "p95Us": 17800,
  "p99Us": 18000,
  "maxUs": 22000,
  "jankFrames": 2,
  "fullRedrawFrames": 0,
  "avgDamageRatio": 0.004,
  "avgLayoutUs": 120,
  "avgRecordUs": 340,
  "avgRecordedNodes": 1.2,
  "avgReusedNodes": 598,
  "allocBytes": 409600,
  "allocBytesPerFrame": 682
}
```

## Renderer

强制 GPU：

```sh
GOUI_RENDERER=gpu go run ./benchmarks/goview-grid
```

强制 CPU：

```sh
GOUI_RENDERER=cpu go run ./benchmarks/goview-grid
```

帧诊断：

```sh
GOUI_FRAME_STATS=1 \
GOUI_RENDERER=gpu \
go run ./benchmarks/goview-partial
```

## 基准原则

- 同一机器、同一显示器和同一 DPI。
- 使用相同的 Go 版本和 renderer。
- 运行多次，报告 p50/p95/p99 范围，不使用单次结果作结论。
- 对比其他框架时，保持场景内容、更新粒度和字体一致。
- CPU 时间与 frame interval 分开看。
- 同时检查 layout/record 阶段、damage 比例、full redraw 和节点复用。

基准不是稳定性测试。发布前还应运行 race、原生 smoke 和真实交互测试。
