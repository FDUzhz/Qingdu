# 测试与验收

[项目首页](../README.md) · [验证进度](PROGRESS.md) · [双机检查表](../tests/DEVICES.md) · [投屏性能复现](../tests/PERFORMANCE.md)

下列 shell 命令从仓库根目录执行，默认使用 Apple 芯片 Mac。构建需要 Go 1.26、Xcode 工具链和 macOS SDK。播放器模拟需要 Node.js，图标校验需要 Python 3，界面联测还需要 Chrome 和 `playwright-core`。

## 选择检查范围

| 改动 | 先运行 | 还需确认 |
| --- | --- | --- |
| 文档 | 检查 Markdown 链接、标题锚点、命令路径、版本与 `git diff --check` | GitHub 上能从首页找到各文档，引用的文件已纳入 Git |
| 配对、证书或网络 | Go 竞态测试、静态检查、双端联测 | 局域网发现、手动地址、旧客户端、异地重连 |
| 文件、目录或下载 | Go 竞态测试、双端联测 | 真机路径、磁盘不可写、断线重试和内容比对 |
| 页面或键盘交互 | JavaScript 语法检查、重新构建、双端联测 | 两端原生窗口、键盘焦点、大字与深色模式 |
| 投屏、解码或控制 | Go 竞态测试、播放器模拟、双端联测 | 两个方向的真实授权、拖拽、撤权和断网恢复 |
| 窗口、图标或发布 | 双平台构建、签名与资源检查、Windows 原生测试 | 启动、兼容模式、缩放、升级与数据保留 |

## 1. 后端与跨平台检查

```sh
go test -race -count=1 ./...
go vet ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c -o "$(mktemp -d)/Qingdu.test.exe" .
```

最后一条只编译 Windows 测试程序。要运行 Windows 专属的启动等待和 DPI 测试，在装有 Go 的 Windows x64 开发机上执行以下 PowerShell 命令。

```powershell
go test -count=1 -run 'TestStartup|TestCompatibilityDPI' .
```

针对单个故障可先缩小范围。例如下面的命令覆盖撤回配对、并发重试、过期授权和拖动释放。

```sh
go test -race -count=1 -run 'TestWithdrawOnlyMatchingAttempt|TestTransferOverlappingRetries|TestViewerGrant|TestDragRecovery' .
```

## 2. 前端与播放器

```sh
node --check web/app.js
node --check web/workspace.js
node --check web/video.js
node tests/desktop-player.cjs
```

[播放器模拟](../tests/desktop-player.cjs)使用可控时钟和模拟解码器。JPEG 超时后应释放拖拽，恢复后丢弃迟到的旧画面。H.264 解码器持续无输出时应超时并切换档位。关闭播放器后定时器应清理完毕。

## 3. 构建和校验

```sh
QD_OUTPUT=dist ./build.sh
codesign --verify --deep --strict dist/轻渡.app
cmp dist/Qingdu.exe dist/轻渡.app/Contents/Resources/Qingdu.exe
python3 tests/icons.py dist
(cd dist && shasum -a 256 -c SHA256SUMS.txt)
```

所有命令应返回 0。两份 Windows 程序应逐字节相同，图标脚本应确认 DPI 清单与多尺寸图标，校验文件应覆盖 Windows 程序和 Mac ZIP。签名结构检查和发行公证是两项独立检查。

## 4. 双端界面联测

[联测脚本](../tests/smoke.cjs)读取打包后的 Mac 可执行文件。更改 `web/` 后先重新构建，否则会加载旧页面。若本机已能解析 `playwright-core`，可直接执行最后两行。下面的安装方式将测试依赖放入临时目录。

```sh
test_deps="$(mktemp -d)"
npm install --prefix "$test_deps" --no-save playwright-core
export NODE_PATH="$test_deps/node_modules"
export CHROME="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
node tests/smoke.cjs dist/轻渡.app/Contents/MacOS/Qingdu
```

脚本以 `-headless -loopback` 启动两个角色，分别使用临时数据目录。确保本机 TCP 和 UDP 47836 可用，避免多份联测同时占用。脚本将界面截图写入 `/private/tmp/qd*.png`，其中可能出现设备名称和本机地址。

**通过条件**　进程以 0 退出并输出 `smoke passed`。脚本会主动制造地址错误、配对被拒、连接中断和视频失败。排查失败时先查看首个断言和页面异常，再检查端口、Chrome 路径、打包版本及界面截图。

## 5. 真机验收

按[双机检查表](../tests/DEVICES.md)执行与本次改动有关的场景。使用测试文件、独立测试账户和空白编辑器。每次记录系统及客户端版本、显示缩放、网络类型、操作、预期和实际结果。身份信息及私人内容需从反馈材料中移除。

| 场景 | 验收要求 |
| --- | --- |
| 配对与撤回 | 两端核对码一致，拒绝或取消后可重试，旧请求无法撤销新请求。 |
| 重试与保存 | 成功结果对应完整内容，重试同一任务只生成一条传输记录，同名文件保留原件。用两端 SHA-256 比对测试文件。 |
| 记录和共享 | 本机移除可恢复，Windows 仅能两端删除自己发送的记录。停止目录共享后新的读取请求应失败。 |
| 屏幕控制 | 只读、定格和失去有效画面时输入受限。停止后旧会话无法继续控制，鼠标恢复释放状态。 |
| 窗口与无障碍 | 首屏不依赖对端响应。最小化恢复后可进入主界面或兼容模式。键盘可打开和关闭预览，焦点回到原操作位置。 |

涉及性能时，按[合成画面测试](../tests/PERFORMANCE.md)复现编码和播放，再单独记录真实双机首帧时间、滚动帧率、输入响应和恢复耗时。报告中标明测量方向、样本与网络条件。把通过、失败和待验证项分别更新到[进度页](PROGRESS.md)。
