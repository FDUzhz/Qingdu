# 轻渡 1.1 投屏测试

使用这台 Apple 芯片 Mac 上的合成中英文文字画面。每段共 180 帧，前 30 帧静止，随后纵向滚动。编码和浏览器回放分开计时。以下是一次本机结果，未包含 ScreenCaptureKit 抓取真实桌面、两台机器的网络往返、Windows 解码和显示器刷新。不能把这组数据当作跨机帧率或完整端到端延迟。

| 合成画面 | VideoToolbox 编码吞吐 | Chrome 滚动阶段绘制 | 目标码率 |
| --- | ---: | ---: | ---: |
| 2560 × 1600 | 59.6 fps | 59.6 fps | 26 Mbps |
| 3456 × 2160 | 59.2 fps | 57.9 fps | 48 Mbps |

浏览器通过回环 HTTP 按原始时间戳接收视频，运行发布版的 WebCodecs 解码与画布代码。滚动阶段从 550 ms 开始统计，到最后一帧停止采样，包含画布绘制，未统计物理显示器的扫描输出。两次回放均使用一条连接。VideoToolbox 在要求硬件编码和低延迟的配置下成功创建会话，额外的硬件状态属性查询返回 -12900，未作为硬件利用率的证据。

## 首屏灰度 SSIM

合成相同初始画面，模拟 1.0 默认与高清档的缩放及 JPEG 质量，再还原到源尺寸。与 1.1 浏览器实际解码绘制的第一张画面一起对照原图。SSIM 越接近 1 表示结构越相似。此处仅衡量静态文字样张，无法换算成感知清晰度提升倍数。

| 源尺寸 | 1.0 默认模拟 | 1.0 高清模拟 | 1.1 H.264 |
| --- | ---: | ---: | ---: |
| 2560 × 1600 | 0.774 | 0.943 | 0.998 |
| 3456 × 2160 | 0.682 | 0.868 | 0.997 |

## 复现

需要 macOS、Xcode 工具链、Node.js、playwright-core、支持 H.264 的 Chrome 和 FFmpeg。以下命令在项目根目录执行，不录制真实桌面。

```sh
export CHROME="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
for width in 2560 3456; do
  work="$(mktemp -d)"
  tests/encoder.sh "$work" "$width"
  node tests/playback.cjs "$work"
  tests/quality.sh "$work"
done
go test -race ./...
node tests/smoke.cjs dist/轻渡.app/Contents/MacOS/Qingdu
```

联测对视频接口注入失败，验证 JPEG 回退和键鼠映射，并通过测试配对传输和校验 Windows 更新包。真实双机测试建议在 Windows 全屏查看 Mac 上滚动的长文档，分别检查自动、原生和异地模式的帧率、码率与文字边缘，再验证定格、恢复、断线重连和 Mac 端停止授权。
