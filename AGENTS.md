# AI 记忆与文档地图

**拾帧** 是 Windows 11 x64 上的截图、录屏和视频剪辑工具。Go 与 MyGo 原生界面共用一个可执行文件。托盘常驻，剪辑独立启动。日常操作见 [README](README.md)。

[按任务选读](#按任务选读) · [文档地图](#文档地图) · [工程入口](#工程入口) · [开发边界](#开发边界) · [改完同步](#改完同步)

## 按任务选读

先看对应行，再按链接到函数和测试。跨模块问题沿“界面动作 → 状态变化 → 文件或窗口结果”追踪。

| 要改什么 | 先读哪里 | 从哪个文件下手 | 容易漏掉的检查 |
| --- | --- | --- | --- |
| 启动、常驻内存、关闭窗口、开机自启 | [托盘生命周期](docs/arch/应用与进程.md#托盘生命周期) | [应用](internal/app/app_windows.go) · [托盘](internal/app/tray_windows.go) | 截完图不抢走粘贴目标的焦点 |
| 首页布局、截图录屏选项、拖入视频或草稿 | [设置与文件](docs/plan/截图录屏与文件.md#设置与文件) | [首页](internal/app/home_windows.go) · [文件网格](internal/app/gallery_view_windows.go) · [启动剪辑](internal/app/movie_windows.go) | 小窗口弹层、快捷键冲突、筛选后返回、只加载首页展示的缩略图 |
| 主题模式、深浅色、跟随系统 | [主题切换](docs/rules/原生界面与交互.md#主题切换) | [模式与同步](internal/app/theme_windows.go) · [共享颜色](internal/widget/widgets_windows.go) · [剪辑配色](internal/movie/theme_windows.go) | 旧配置、打开中的剪辑器、截图和成片颜色 |
| 设置页、快捷键编辑 | [设置与文件](docs/plan/截图录屏与文件.md#设置与文件) | [设置布局](internal/app/settings_windows.go) · [键帽与录入](internal/app/shortcut_view_windows.go) · [注册](internal/app/shortcuts_windows.go) · [配置](internal/app/preferences_windows.go) | 最小窗口、自动和停用状态、注册失败能回退、旧配置可用 |
| 历史文件、媒体预览 | [设置与文件](docs/plan/截图录屏与文件.md#设置与文件) | [图库](internal/app/gallery_windows.go) · [预览](internal/app/preview_windows.go) | 切换文件后只播放当前内容 |
| 多屏、窗口吸附、选区偏移、底部遮挡 | [三种坐标](docs/arch/捕获与画面.md#三种坐标) | [显示器](internal/desktop/desktop_windows.go) · [窗口扫描](internal/desktop/snap_windows.go) · [框选](internal/picker/picker_windows.go) | 负坐标、混合缩放、任务栏和手动拖选 |
| 工具栏、画笔、马赛克、长截图 | [截图与长图](docs/plan/截图录屏与文件.md#截图与长图) | [工具栏](internal/picker/toolbar_windows.go) · [笔迹](internal/picker/ink_windows.go) · [拼接](internal/capture/stitch.go) | 鼠标提示不进成图，滚动结束后重新进入编辑 |
| 标注改样式、调整手柄、预览图片 | [像素与内存](docs/arch/捕获与画面.md#像素与内存) | [标注](internal/picker/objects_windows.go) · [图片预览](internal/app/photo_windows.go) · [分块绘制](internal/widget/tiles_windows.go) | 拖动不影响截图范围，缩放不改变复制内容 |
| 识别文字、贴图 | [识别与贴图](docs/plan/截图录屏与文件.md#识别与贴图) | [文字面板](internal/ocr/panel_windows.go) · [贴图](internal/pin/window_windows.go) | 只复制所选文字，贴图缩放不改变原图 |
| 录制区域、红框、暂停、音频、GIF | [录制流程](docs/plan/截图录屏与文件.md#录制流程) | [会话](internal/app/session_windows.go) · [边框](internal/desktop/border_windows.go) · [录制](internal/capture/record_windows.go) | 停止要等文件写完，GIF 无声 |
| 剪辑布局、预览、素材、右键、波形 | [剪辑操作地图](docs/plan/视频剪辑.md#操作与入口) | [工作区](internal/movie/workspace_windows.go) · [预览与属性](internal/movie/view_windows.go) · [时间轴](internal/movie/strip_windows.go) | 小窗口面板互斥、字幕输入焦点、时间轴缩放、预览定位 |
| 自动字幕、语音模型、SRT | [自动字幕](docs/plan/视频剪辑.md#自动字幕) | [识别窗口](internal/movie/speech_windows.go) · [模型设置](internal/app/models_windows.go) · [本机识别](internal/speech/recognize_windows.go) | 首次下载、离线校验、取消、静音、区间替换、整批撤销 |
| 区间删除、变速、联动、撤销 | [时间与轨道](docs/arch/视频剪辑架构.md#时间与轨道) | [联动算法](internal/editor/ripple.go) · [界面操作](internal/movie/edit_windows.go) | 跨片段、带动效的图层、独立配乐 |
| 区间预览、只导出一段 | [导出分流](docs/arch/视频剪辑架构.md#导出分流) | [播放](internal/movie/player_windows.go) · [导出对话框](internal/movie/dialog_windows.go) · [合成](internal/capture/render_windows.go) | 动效、配乐和淡入淡出从区间起点续接 |
| 草稿恢复、导出和音画不同步 | [草稿与恢复](docs/tables/本地数据索引.md#草稿与恢复) · [导出分流](docs/arch/视频剪辑架构.md#导出分流) | [恢复](internal/movie/recovery_windows.go) · [合成](internal/capture/render_windows.go) | 旧草稿、取消导出、原素材不改写 |
| 跨进程异常、缩略图、协议 | [子进程](docs/arch/应用与进程.md#子进程) | [启动参数](internal/worker/command_windows.go) · [分派](internal/app/worker_windows.go) | 父子进程都要检查，标准输出用于协议 |

## 文档地图

| 类别 | 专题 |
| --- | --- |
| 架构 | [应用与进程](docs/arch/应用与进程.md) · [捕获与画面](docs/arch/捕获与画面.md) · [视频剪辑架构](docs/arch/视频剪辑架构.md) |
| 功能流程 | [截图录屏与文件](docs/plan/截图录屏与文件.md) · [视频剪辑](docs/plan/视频剪辑.md) |
| 本地数据 | [设置、输出、草稿和传输格式](docs/tables/本地数据索引.md) |
| 开发约束 | [开发与验证](docs/rules/开发与验证.md) · [原生界面与交互](docs/rules/原生界面与交互.md) |

## 工程入口

- [main_windows.go](main_windows.go) 保留启动和资源生成指令。[go.mod](go.mod) 定义 Go 和 MyGo 版本。[资源生成器](cmd/resource/main.go) 使用[版本信息](internal/release/version.go)。
- 从仓库根目录运行 PowerShell 7。常规验证用 `go test -tags mygo_nowebview ./...` 和 `go vet -tags mygo_nowebview ./...`。小改先跑[对应包](docs/rules/开发与验证.md#按改动验证)。构建见 [README](README.md#开发和构建)。
- 搜索实现可用 `rg -n 'DeleteRange|TestRangeRipple' internal`。追调用关系先看[包依赖](docs/arch/应用与进程.md#包依赖)。

## 开发边界

- 用中文沟通。Windows 原生构建保留 `mygo_nowebview`。功能实现和测试放在对应的 `internal/` 包。根目录保留薄入口。
- `app` 组装窗口和任务。底层包不反向引用 `app`。`editor` 维护纯时间轴规则，`movie` 接收界面动作，`capture` 执行取帧和编码。
- 优先使用生成的测试画面和临时目录。保护用户原文件、剪贴板、托盘实例和登录设置。区分普通测试与[真实桌面测试](docs/rules/开发与验证.md#真实桌面测试)。
- 构建产物放 `build/` 或 `dist/`。使用当前分支，按用户要求决定是否提交、推送或更新运行中的程序。

## 改完同步

行为变化同步 [README](README.md) 和相关流程。模块、协议、数据和验证命令变化同步对应专题。新增、移动或删除专题时更新上面的入口，运行 `node scripts/check-docs.mjs` 验证。维护方式见[文档维护](docs/rules/开发与验证.md#文档维护)。
