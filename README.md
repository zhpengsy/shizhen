# 拾帧 2.2.2 · Windows 原生版

Windows 11 x64 截图、录屏工具，使用 [MyGo](https://mygo.run/zh/docs) 和 Go 编写。双击 `dist\拾帧-原生版.exe` 即可运行。主窗口、截图编辑器、录制控制条和媒体预览都使用 MyGo 原生 UI。程序不加载 WebView2，不需要安装 Go、Node.js 或 FFmpeg。

## 切换到原生版

1. 如果 1.8.0 已经常驻后台，先右键托盘图标，选择“退出拾帧”。只关主窗口会让旧版继续占用快捷键。
2. 打开 `dist\拾帧-原生版.exe`。原生版沿用当前用户的保存目录、截图选项和快捷键。旧版程序可保留，切换时先退出正在运行的版本。
3. 程序默认使用低内存模式。若更看重高分屏或多屏上的涂抹流畅度，可以在设置里打开 **GPU 加速**，从托盘退出后重新启动。这个选项只影响界面绘制。MP4 继续使用系统媒体组件。
4. 如需更换登录时启动的版本，把原生版放在固定位置，再在原生版的设置中开启登录启动。

## 常驻后台

默认点击主窗口右上角的 **×** 或按 `Alt + F4`，拾帧会留在系统托盘。主窗口隐藏后仍然可以用全局快捷键截图、录屏。操作完成或取消后，主窗口继续保持隐藏。最小化按钮仍然会将窗口放在任务栏。

普通截图和长截图完成或取消后，拾帧不会自动弹出主窗口。即使从主窗口点击“开始截图”，结束后也会回到托盘。原本最小化的窗口会保持最小化。开启“复制到剪贴板”后，点蓝色对勾即可在原来的应用里按 `Ctrl + V` 粘贴。

- **打开窗口**　单击任务栏右下角的拾帧图标，或再次双击程序。图标可能藏在时钟旁的上箭头里。
- **从托盘操作**　右键点击图标可以截图、开始录屏、打开保存目录或进入设置。录屏时菜单会提供暂停、继续和停止保存。悬停在图标上可以查看当前状态和快捷键。
- **登录时启动**　在“设置 → 后台运行”里打开“登录 Windows 时在后台启动”。此选项默认关闭，开启后再次登录会直接进入托盘。移动程序位置后需要重新开启。
- **彻底退出**　右键点击托盘图标选择“退出拾帧”，或使用设置底部的“退出拾帧”。录屏时选择“停止录制并退出”会先保存视频。希望关闭主窗口直接退出时，可以关闭“关闭时隐藏到托盘”。

后台常驻时不会自动截图或录屏。录屏控制条或选区窗口中的 `Alt + F4` 只结束当前操作。

静默启动时只加载托盘和快捷键。关闭主窗口约 1.2 秒后，拾帧会释放隐藏窗口和缩略图，重新打开时再创建窗口。使用 GPU 框选、录制 MP4 或生成视频缩略图时，任务管理器里会暂时多出同名进程。它们使用同一个 exe，操作完成后自动退出，保留托盘进程。纯软件模式下的普通截图和 GIF 录制直接在主进程执行。

## 多屏幕使用

截图、长截图和区域录屏都可以直接在任意屏幕上拖框。即使从主屏点击开始，也可以移到副屏框选。选区跨越屏幕时，工具栏会留在选区占用面积较大的那一屏。工具栏和调色板会自动避开 Windows 任务栏，截图范围不受影响。屏幕上下错开时，跨屏矩形里没有屏幕覆盖的地方可能会留黑。

选择“全屏”时，拾帧使用启动捕获那一刻鼠标所在的屏幕。截图时，屏幕顶部可直接拖动框选。把鼠标移到目标屏幕后按 `Ctrl + A` 可选中整屏，按 `Esc` 或单击右键可取消。录屏框选后也可以点击工具栏里的全屏图标。

## 滚动截长图

1. 把网页、聊天记录或文档滚到想截取的起点。使用“框选区域”模式，点击“开始截图”、按截图快捷键或从托盘选择“截图”。
2. 单击选中窗口，或拖动框选需要滚动的内容，尽量避开固定的导航栏、输入框、滚动条和动画。在添加标注之前，点击选区工具栏中的 **长截图**（上下双箭头），或按 `L`。
3. 蓝框出现后，可以把鼠标移到框内向下滚动，也可以点悬浮条的 **自动滚动**。拾帧会逐段拼接，悬浮条显示当前宽度和总高度。点“暂停滚动”可随时切回手动。悬浮条可以拖动，蓝框与悬浮条都会请求 Windows 从截图中排除。拼接过程不包含鼠标指针。
4. 点击悬浮条的“完成”，或再按一次全局截图快捷键，进入长图编辑。滚轮和右侧滑块可以上下浏览，顶部的“查看全图”可切换到整图视图。可继续裁剪、画箭头、打马赛克或加文字。
5. 编辑完点蓝色对勾保存，或按 `Ctrl + C` 仅复制、`Ctrl + S` 仅保存。点击“最近文件”中的长图可滚动查看。

长截图只对当前选区生效。下次截图仍使用原来的截图范围。旧版本中保存的“长截图”范围会自动切换为“框选区域”。

自动滚动会向蓝框中心的窗口逐次发送滚轮消息，拼好一段后才继续。让蓝框中心落在需要滚动的正文上。到达页面末尾、窗口被遮挡、内容无法对齐或应用不响应时，自动滚动会暂停。此时可以手动继续或点击“完成”。

手动滚动时建议保留一段上一屏的内容。看到“未对齐”时，往回滚一点再慢慢向下滚。重复行、空白区域、快速跳页或大面积动态内容都可能影响拼接。完成时只保留已成功对齐的部分。当前支持纵向向下滚动，选区最小为 64 × 96 像素，成图最长 30,000 像素且总像素不超过 2,400 万。

## 框选录屏

1. 切换到“录屏”，选择“框选区域”，点击“选择录制区域”。
2. 按住鼠标左键拖出范围。松开后可以拖动边缘或角点，也可以直接输入宽度和高度。尺寸无效时会保留输入并提示修改，按 Esc 可撤销这次输入。拖动框内空白处移动选区。方向键每次移动 1 像素，按住 Shift 时每次移动 10 像素。
3. 点击“开始录制”或按 Enter。倒计时结束，悬浮条开始计时后再操作。**红框会一直标出录制范围，暂停时变为橙色，继续时恢复红色**。鼠标可以穿过边框。悬浮条尽量放在选区外，可以手动拖动。
4. 点击暂停键可暂停或继续，点击红色方块结束录制并按所选格式保存。结束或取消后边框消失。

## 录制 GIF 动图

1. 切换到“录屏”，在“录制格式”里选择 **GIF**，选择“框选区域”或“全屏”。
2. 选择 5、10 或 15 FPS，默认 10 FPS。区域越小、帧率越低，动图一般越小。GIF 无声，适合录制几秒钟的操作演示。
3. 点击开始按钮，或使用录屏快捷键。红框、倒计时、鼠标指针、暂停和继续与 MP4 录制相同。暂停时间不会计入动图。
4. 点击红色方块或再次按录屏快捷键，保存到当前目录。在“最近文件”里点击带 GIF 标记的缩略图即可循环播放。

拾帧会记住录制格式。托盘和录屏快捷键沿用该选择。切回 MP4 后，会恢复上次使用的 MP4 帧率和声音来源。GIF 会合并静止画面并只写入发生变化的区域，颜色数量有限，渐变可能会出现色带。

## 截图和标注

1. 在“截图 → 框选区域”中点击“开始截图”。移动鼠标就能自动框住整个窗口。例如从浏览器移到微信，蓝框会跟着切到微信。单击锁定窗口，或按住鼠标左键拖动截取局部。按住 `Alt` 可暂时关闭窗口吸附。点击工具栏的“重新框选”可再次选择窗口。
2. 使用工具栏添加矩形、椭圆、箭头、画笔、荧光笔、文字、序号或马赛克。文字用 Enter 确认，Shift + Enter 换行。拖动工具栏左侧的手柄可移开工具栏。
3. 选择移动工具后可拖动标注，选中后按 Delete 删除，双击文字可重新编辑。`Ctrl + Z` 撤销，`Ctrl + Y` 重做。
4. 点击蓝色对勾或按 Enter 保存 PNG 或 JPG，默认同时复制到剪贴板。也可以按 `Ctrl + C` 仅复制，或按 `Ctrl + S` 仅保存。
5. 从“最近文件”打开一张截图，点击“编辑”可重新裁剪和标注。保存副本会保留原图。已有文件中的标注已合并到图片里。

画笔和荧光笔会在鼠标位置预览颜色和粗细。选择“马赛克 → 涂抹”后，圆圈显示每一笔的覆盖范围，切换粗细时会同步变大或变小。选择“框选”后，拖动时会显示虚线边框。序号工具会预览下一个数字。保存和复制时，图片里只保留实际画下的标注。

窗口重叠时会优先选中鼠标下方最上层的窗口。保存的是屏幕定格时蓝框内可见的内容。如果需要完整的窗口画面，请先把目标窗口切到最前面。

## 识别文字

1. 框选有文字的区域，点击工具栏里图钉左边的 **识别文字**（四角框里的 T），也可以按 `Ctrl + Shift + C`。
2. 识别出的文字优先显示在选区右侧。可以拖动文字区边缘移动位置，用滚轮浏览长文本。识别不会改动剪贴板。
3. 拖选需要的字句或多行文字，按 `Ctrl + C` 复制。要复制全部内容，先按 `Ctrl + A` 全选。未选中文字时按 `Ctrl + C` 不会改动剪贴板。复制成功后截图界面收起，按 `Ctrl + V` 即可粘贴纯文字。
4. 按 `Esc` 关闭文字区，回到原选区继续调整或标注。未识别到文字时也会保留选区。

普通截图、拼接后的长图和“最近文件”里的静态图片预览都可以识别文字。桌面贴图支持右键选择“识别文字”。截图选区和贴图中的 `Ctrl + C` 仍然复制图片。识别使用包含标注的选区成图，单独提取文字不会保存截图。

拾帧按需调用本机 [Windows OCR](https://learn.microsoft.com/zh-cn/uwp/api/windows.media.ocr?view=winrt-26100)，图片不会上传，识别结束后临时进程退出。免安装版能否使用取决于系统和已安装的识别语言。小字、相近字符和复杂排版可能识别有误，粘贴编号或金额时请核对原图。

## 钉在桌面

框选或标注后，点击工具栏里保存按钮左边的 **图钉**，或按 `F3`。截图会带着标注浮在其他窗口上方，可以同时放多张。每张贴图外都有一圈蓝色细边框，复制或保存时不带边框。拼好的长图和“最近文件”中的静态图片预览也支持贴图。`F3` 只在这些界面里生效。

- **移动与缩放**　按住贴图拖动，滚轮围绕鼠标位置缩放。图片放大后超出屏幕时，按住 `Shift` 滚动或用方向键查看其他部分。按 `Ctrl + 0` 恢复初始大小。
- **复制与保存**　右键选择“复制图片”或“保存到截图目录”，也可以选中贴图后按 `Ctrl + C` 或 `Ctrl + S`。缩放只影响显示，复制和保存都会保留完整选区的原始分辨率。
- **临时隐藏**　右键点击拾帧托盘图标，选择“隐藏全部贴图”。需要时从同一处选择“显示全部贴图”。
- **关闭**　双击贴图、点击右上角的 × 或在贴图获得焦点后按 `Esc`。小贴图也可用右键菜单关闭。

钉图时不会自动保存文件或改动剪贴板。主窗口隐藏到托盘后，贴图仍然保留。关闭贴图或退出拾帧后，未保存的贴图会消失。

## 文件与设置

首页显示最近 4 个文件，点击“查看全部”可以浏览当前目录中由拾帧生成的最近 40 个文件。要找更早的文件，点击“打开目录”。预览 GIF 时会边解码边播放。返回列表时，未变动的文件可以复用已有缩略图。隐藏到托盘会清空这些预览。

开启“复制到剪贴板”后，如果保存位置不可用，拾帧仍会尝试复制截图。看到“截图已复制，但未能保存”时，可以先按 `Ctrl + V` 粘贴，再到设置中检查保存位置。仅保存（`Ctrl + S`）不会修改剪贴板。若文件已保存但复制失败，可以从预览中重新复制。

默认保存位置为 `%USERPROFILE%\Pictures\拾帧`。通过右上角的齿轮可以更换目录、设置是否包含鼠标指针，以及修改快捷键。更换保存位置不会移动已有文件。设置保存在 `%APPDATA%\拾帧\settings.json`。

## 自定义全局快捷键

1. 点击右上角的齿轮，找到“全局快捷键”，点击要修改的那一行。
2. 直接按下想用的组合键，例如 `Ctrl + Alt + A`。如果其他软件拦截了按键，也可以用鼠标点选 Ctrl、Alt、Shift，再从右侧列表选择主按键。
3. 点击“保存”立即生效，重启后保留。按 Esc 取消修改。想恢复原来的设置或关闭某项快捷键，点“恢复默认”或“停用”，再点“保存”。

字母、数字、方向键等需要配合 Ctrl 或 Alt 使用。F1 至 F11、F13 至 F24 和 PrtSc 可以单独使用。Windows [保留了 F12](https://learn.microsoft.com/zh-cn/windows/win32/api/winuser/nf-winuser-registerhotkey)，实际可用组合以系统注册结果为准。

保存时如果按键冲突，原来的快捷键会继续生效。启动时如果自定义组合暂时被占用，设置页会标出“未注册”。释放该组合后可重新保存，或换一个组合。

应用打开、最小化或隐藏在托盘时都能用全局快捷键。使用默认设置时，首选组合被占用会自动尝试备用组合。

| 操作 | 首选 | 备用 |
| --- | --- | --- |
| 开始截图 | Ctrl + Alt + S | Ctrl + Shift + F7 |
| 开始或停止录屏 | Ctrl + Alt + R | Ctrl + Shift + F8 |
| 暂停或继续录屏 | Ctrl + Alt + P | Ctrl + Shift + F9 |

框选时可按 `Ctrl + A` 选中鼠标所在的整块屏幕，按 `Esc` 或单击右键取消。输入文字或拖动期间按 `Esc` 先退出当前编辑。倒计时期间可以点击叉号取消。当两组快捷键都被占用时，仍可用窗口按钮操作。

## 录制说明

- 截图延时发生在画面定格之前。录屏倒计时发生在框选之后。边框优先画在选区外侧，贴近屏幕边缘时向内显示。程序使用 Windows 11 的[窗口捕获排除功能](https://learn.microsoft.com/zh-cn/windows/win32/api/winuser/nf-winuser-setwindowdisplayaffinity)排除边框和悬浮条。
- 录制区域最小为 64 × 64 像素，奇数宽高会裁去最右一列或最下一行。画面繁忙或分辨率较高时实际帧率可能低于目标值。
- 结束录屏后请等待保存完成再退出。强制结束进程可能导致正在写入的文件无法播放。
- MP4 使用 H.264 视频和 AAC 音频，可选 15、24 或 30 FPS。默认静音，系统声音和麦克风一次选一个。声音不可用时，请检查系统默认音频设备及麦克风权限，或切回静音。无法编码时可尝试缩小录制区域。
- MP4 录制和预览使用 Windows Media Foundation。精简版 Windows 或 N 版可能需要补齐媒体组件。锁屏、受保护的视频或某些独占全屏应用可能无法捕获。

## 开发和构建

在 Windows 11 x64 上使用 Go 1.27.3 和 MyGo `v1.0.0-beta.13`。构建标签 `mygo_nowebview` 排除 WebView2 后端。以下命令在项目根目录执行。

```powershell
go generate .
go test -tags mygo_nowebview ./...
go vet -tags mygo_nowebview ./...
go build -tags mygo_nowebview -trimpath -ldflags "-s -w -H=windowsgui" -o ".\dist\拾帧-原生版.exe" .
```

`go generate .` 生成图标和 Windows 版本资源。设置页和 Windows 文件属性共用 `internal/release/version.go` 中的版本号。开发时可用 `go run -tags mygo_nowebview .` 启动。进程环境变量 `MYGO_GPU` 已指定时优先于界面设置，`0` 使用软件渲染，`1` 启用系统支持的硬件渲染。

用 `go test -tags mygo_nowebview -run '^$' -bench . -benchmem . ./internal/capture` 测量截图颜色转换、局部标注合成、长图拼接与分段、GIF 首帧和文件列表。`B/op` 表示每次操作累计分配的字节数。下方的原生窗口测试另行测量 Windows 进程的私有工作集。

普通测试用合成图片和离屏界面验证窗口吸附、缩放、标注导出、滚动拼接和 GIF。以下是可选的系统测试。

```powershell
# 使用合成图案和测试音验证系统 H.264 / AAC 编码，并向自有的隐藏测试窗口发送滚轮消息
$env:SHIZHEN_MEDIA_TEST = '1'
$env:SHIZHEN_WHEEL_TEST = '1'
go test -tags mygo_nowebview -count=1 ./internal/capture
Remove-Item Env:\SHIZHEN_MEDIA_TEST
Remove-Item Env:\SHIZHEN_WHEEL_TEST

# 枚举窗口位置，在隐藏窗口中验证原生界面和媒体预览
$env:SHIZHEN_NATIVE_TEST = '1'
go test -tags mygo_nowebview -count=1 -run '^Test(Native(Window|WindowScan|Gallery|Pins)|CaptureWorkerControls)$' .

# 使用合成图片和本机中文 OCR 测试识别与重试，不改动系统剪贴板
$env:SHIZHEN_OCR_TEST = '1'
go test -tags mygo_nowebview -count=1 -v -run '^TestNativeOCR(Panel)?$' .
Remove-Item Env:\SHIZHEN_OCR_TEST

# 临时创建测试托盘图标，验证唤回和登录静默启动，不修改 Windows 启动项
$env:SHIZHEN_TRAY_TEST = '1'
go test -tags mygo_nowebview -count=1 -run '^TestNativeTray$' .
go test -tags mygo_nowebview -count=1 -run '^TestLoginToTray$' . -args --mygo-opened-at-login
Remove-Item Env:\SHIZHEN_TRAY_TEST

# 使用合成素材和本机多屏尺寸，测量私有工作集及笔迹帧耗时
$env:SHIZHEN_TEST_DIR = (New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid()))).FullName
$env:SHIZHEN_MEDIA_TEST = '1'
go test -tags mygo_nowebview -count=1 -run '^TestMediaFoundation$' ./internal/capture
Remove-Item Env:\SHIZHEN_MEDIA_TEST
$env:SHIZHEN_PROFILE = '1'
foreach ($gpu in '0', '1') {
    $env:SHIZHEN_PROFILE_GPU = $gpu
    go test -tags mygo_nowebview -count=1 -v -run '^TestNativeProfile$' . -args --mygo-opened-at-login
}
Remove-Item -LiteralPath (Join-Path $env:SHIZHEN_TEST_DIR 'pattern.mp4')
Remove-Item -LiteralPath $env:SHIZHEN_TEST_DIR
Remove-Item Env:\SHIZHEN_TEST_DIR, Env:\SHIZHEN_PROFILE_GPU
Remove-Item Env:\SHIZHEN_PROFILE
Remove-Item Env:\SHIZHEN_NATIVE_TEST

# 以下两项会使用真实桌面，分别验证边框与主屏左上角 320 × 180 的录制
$env:SHIZHEN_BORDER_TEST = '1'
go test -tags mygo_nowebview -count=1 -run TestDesktopBorder .
Remove-Item Env:\SHIZHEN_BORDER_TEST
$env:SHIZHEN_DESKTOP_TEST = '1'
go test -tags mygo_nowebview -count=1 -run TestDesktop ./internal/capture
Remove-Item Env:\SHIZHEN_DESKTOP_TEST
```

## 源码结构

- `main_windows.go`、`tray_windows.go`、`shortcuts_windows.go` 管理应用生命周期、托盘和全局快捷键。
- `worker_windows.go` 负责临时捕获进程、视频缩略图进程和托盘之间的通信。捕获使用匿名管道传递配置、操作和状态。仅在选择“钉在桌面”时，捕获进程才会传回选区成图的像素。停止录屏会等待编码器写完文件。
- `pin_windows.go` 和 `pin_view_windows.go` 管理置顶贴图窗口、缩放、移动、复制和保存。
- `ocr_windows.go` 将选区灰度图通过匿名管道交给临时进程。`internal/capture/ocr*.go` 调用 Windows 文字识别，处理长图分段和文字间距。
- `dashboard_windows.go`、`settings_windows.go`、`gallery_windows.go` 和 `widgets_windows.go` 实现主窗口、设置、预览与悬浮控制条。
- `session_windows.go` 调度捕获，`desktop_windows.go` 和 `snap_windows.go` 处理多屏与窗口吸附，`border_windows.go` 显示录制边框。
- `picker_windows.go`、`toolbar_windows.go`、`ink_windows.go`、`editor_windows.go` 直接操作截图像素。画笔和马赛克只更新触及的图块，导出不包含选框和鼠标预览。
- `internal/capture` 封装 GDI 取帧、长图拼接、GIF、Media Foundation 和 [MyGo 音频采集](https://mygo.run/zh/docs/plugins/audiocapture)。编码器接口与 NV12 转换部分改编自 MyGo 的 `plugins/render`。

许可见[第三方声明](assets/NOTICES.txt)。
