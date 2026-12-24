# 技术架构与模块依赖

[项目首页](../README.md) · [技术决策](DECISIONS.md) · [测试与验收](TESTING.md)

轻渡使用一份 Go 源码构建两个桌面程序。运行角色为 `mac` 和 `pc`。两端都在回环地址启动本机 HTTP 服务，原生窗口加载各自的页面。Mac 额外提供跨设备服务，Windows 负责发起到 Mac 的连接。远控方向可以切换，网络连接的发起方仍是 Windows。

## 运行拓扑

```mermaid
flowchart LR
  subgraph PC["Windows"]
    W["WebView2 或默认浏览器"] --> L["本机服务与代理"]
    L --> D["下载目录和本机选项"]
    H["Windows 桌面共享"] --> P["反向会话轮询"]
  end
  subgraph Mac["macOS"]
    M["WKWebView"] --> A["本机服务"]
    N["设备服务 TCP 47826"] --> B["传输与共享 API"]
    A --> B
    B --> F["历史、文件副本和只读目录"]
    B --> S["Mac 屏幕采集与输入"]
    B --> R["Windows 反向会话"]
    A --> R
  end
  L -->|HTTPS| N
  P -->|HTTPS| N
```

图中箭头表示调用方向。Windows 共享桌面时，画面通过轮询后的回传请求到达 Mac，键鼠事件通过轮询响应返回 Windows。

## 从入口追踪代码

| 入口与模块 | 职责和依赖 |
| --- | --- |
| [main.go](../main.go) | `main` 选择角色并启动监听，`initApp` 加载身份和配置。`local` 处理本机请求，`network` 校验设备，`proxy` 把 Windows 的业务请求转发给 Mac。 |
| [Mac 窗口](../menu_darwin.m) · [Go 桥接](../platform_darwin.go) · [Windows 窗口](../platform_windows.go) · [图标](../icons_windows.go) | macOS 使用 AppKit 与 WKWebView。Windows 使用 Win32 与 WebView2，通过 `/ready` 确认首屏，启动异常时可切换默认浏览器。 |
| [页面](../web/index.html) · [应用](../web/app.js) · [工作区](../web/workspace.js) · [播放器](../web/video.js) | 页面按播放器、工作区、应用的顺序载入脚本。应用负责状态同步、导航与操作，工作区管理筛选、历史和任务，播放器负责解码、定格和恢复。 |
| [pairing.go](../pairing.go) · [main.go](../main.go) | 局域网发现与撤回、TLS 配对、证书绑定和地址更新。 |
| [transfer.go](../transfer.go) · [batch.go](../batch.go) | `api` 分派传输、共享、批量操作和远控请求。文件接收、重试比对、目录读取和 ZIP 输出共用 Mac 的记录与授权状态。 |
| [本机选项](../local_options.go) · [下载](../downloads.go) · [Windows 落盘](../downloads_windows.go) · [偏好](../preferences.go) | 本机移除标记、下载目标和外观偏好独立保存。自选目录下载经过来源检查、临时文件写入和同名处理。 |
| [shots.go](../shots.go) · [Mac 截图](../shots_darwin.go) · [Windows 截图](../shots_windows.go) | 本机截图暂存、预览、保存与清理。用户选择发送后才进入传输记录。 |
| [screen.go](../screen.go) · [video.go](../video.go) · [Mac 编码](../video_darwin.m) | 限时授权、键鼠检查与释放、Mac 视频流和单帧回退。 |
| [reverse.go](../reverse.go) · [Windows 桌面](../desktop_windows.go) | Mac 管理反向会话，Windows 轮询画面请求和输入事件，调用系统接口采集主屏幕或执行已授权输入。 |

## 连接与访问边界

| 通道 | 生命周期 | 可以做什么 |
| --- | --- | --- |
| 两端 `127.0.0.1` 随机 TCP 端口 | 应用运行期间 | 提供内嵌页面。启动凭据通过 `/start` 换取本机 Cookie，管理操作受 Host、来源和凭据检查约束。 |
| Mac UDP 47826 | 主动配对的 3 分钟内 | 响应局域网查找。若广播受限，可手动输入 IPv4 地址。 |
| Mac TCP 47826 | Mac 服务运行期间 | 使用 TLS 1.3 和设备证书。接收私有 IPv4 或 `100.64.0.0/10` 地址的请求。 |
| Mac TCP 47827 | 手动生成下载链接后，最多 5 分钟 | 在所选地址上以 HTTP 提供内置 Windows 程序。链接仅适合可信网络。 |

首次配对时 Windows 发起 `POST /join`，双方根据同一对设备证书生成核对码。Mac 本机通过 `/approve` 确认。Windows 收到成功的 `/api/state` 后保存对端身份和地址。撤回请求时，Mac 同时核对设备身份与本次请求标识，避免旧请求取消新配对。

## 数据流与状态

**传输与查看**　Mac 页面直接调用本机业务接口。Windows 页面通过本机代理访问同一组 `/api/*` 接口。文件经 `/api/file` 写入 Mac，文字经 `/api/text` 写入记录。客户端带上 `rev` 轮询状态，版本一致时沿用已有列表。大屏模式通过 `showID` 指定要预览的记录。

**Windows 控制 Mac**　Mac 通过系统选择器授权指定显示器。Windows 从 `/api/video` 读取 H.264 视频，兼容画面与原画定格走 `/api/frame`。控制事件经 `/api/input` 到达 Mac，服务端检查权限、授权期限和设备身份。

**Mac 控制 Windows**　Windows 确认授权后发起 `/api/reverse/start`，再通过 `poll` 和 `picture` 交换任务与画面。Mac 页面只调用本机 `/reverse/frame` 和 `/reverse/input`。只读模式仅启动画面轮询。停止共享或会话失效后清理输入状态。

| 位置 | 保存内容 |
| --- | --- |
| `device.pem` | 本机设备证书和私钥。 |
| `settings.json` | 配对信息。Mac 另存传输记录、文字、收藏和共享目录路径。 |
| Mac 的 `files/<ID>` | 按记录标识保存文件副本，展示名称取自记录。 |
| `local-options.json`、`preferences.json` | 本机移除标记、下载选项和界面偏好。 |
| 进程或页面内存 | 待核对请求、屏幕授权、临时截图、文本草稿与传输队列。 |

默认数据目录为 Mac 的 `~/Library/Application Support/Qingdu` 和 Windows 的 `%APPDATA%\Qingdu`。测试通过 `-data` 指定独立目录。构建依赖和产物路径见 [README](../README.md#构建与验证)。
