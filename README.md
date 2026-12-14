# 拾帧 1.7.4

Windows 11 x64 截图、录屏工具，使用 [MyGo](https://mygo.run/zh/docs) 和 Go 编写。双击 `dist\拾帧.exe` 即可运行。界面和图标都在程序里，运行时无需安装 Go、Node.js 或 FFmpeg。

## 常驻后台

默认点击主窗口右上角的 **×** 或按 `Alt + F4`，拾帧会留在系统托盘。主窗口隐藏后仍然可以用全局快捷键截图、录屏。操作完成或取消后，主窗口继续保持隐藏。最小化按钮仍然会将窗口放在任务栏。

普通截图和长截图完成或取消后，拾帧不会自动弹出主窗口。即使从主窗口点击“开始截图”，结束后也会回到托盘。原本最小化的窗口会保持最小化。开启“复制到剪贴板”后，点蓝色对勾即可在原来的应用里按 `Ctrl + V` 粘贴。

- **打开窗口**　单击任务栏右下角的拾帧图标，或再次双击程序。图标可能藏在时钟旁的上箭头里。
- **从托盘操作**　右键点击图标可以截图、开始录屏、打开保存目录或进入设置。录屏时菜单会提供暂停、继续和停止保存。悬停在图标上可以查看当前状态和快捷键。
- **登录时启动**　在“设置 → 后台运行”里打开“登录 Windows 时在后台启动”。此选项默认关闭，开启后再次登录会直接进入托盘。移动程序位置后需要重新开启。
- **彻底退出**　右键点击托盘图标选择“退出拾帧”，或使用设置底部的“退出拾帧”。录屏时选择“停止录制并退出”会先保存视频。希望关闭主窗口直接退出时，可以关闭“关闭主窗口后留在系统托盘”。

后台常驻时不会自动截图或录屏。录屏控制条或选区窗口中的 `Alt + F4` 只结束当前操作。

## 多屏幕使用

截图、长截图和区域录屏都可以直接在任意屏幕上拖框。即使从主屏点击开始，也可以移到副屏框选。选区跨越屏幕时，工具栏会留在选区占用面积较大的那一屏。屏幕上下错开时，跨屏矩形里没有屏幕覆盖的地方可能会留黑。

选择“全屏”时，拾帧使用启动捕获那一刻鼠标所在的屏幕。也可以进入框选模式后，把鼠标移到目标屏幕，点击“全屏”或按 `Ctrl + A`。

## 滚动截长图

1. 把网页、聊天记录或文档滚到想截取的起点。选择“截图 → 长截图”，点击“选择长截图区域”。也可以右键托盘图标，选择“截长图”。
2. 单击选中窗口，或拖动框选需要滚动的内容。可以调整选区，尽量避开固定的导航栏、输入框、滚动条和动画。点击“开始长截图”或按 Enter。
3. 蓝框出现后，可以把鼠标移到框内向下滚动，也可以点悬浮条的 **自动滚动**。拾帧会逐段拼接，悬浮条显示当前宽度和总高度。点“暂停滚动”可随时切回手动。悬浮条可以拖动，蓝框与悬浮条都会请求 Windows 从截图中排除。拼接过程不包含鼠标指针。
4. 点击悬浮条的“完成”，或再按一次全局截图快捷键，进入长图编辑。滚轮和右侧滑块可以上下浏览，顶部的“查看全图”可切换到整图视图。可继续裁剪、画箭头、打马赛克或加文字。
5. 编辑完点蓝色对勾保存，或按 `Ctrl + C` 仅复制、`Ctrl + S` 仅保存。点击“最近文件”中的长图可滚动查看。

普通截图框选后，在添加标注之前也能点击工具栏的上下双箭头图标或按 `L`。从托盘或截图工具栏临时截长图不会改变默认截图范围。

自动滚动会向蓝框中心的窗口逐次发送滚轮消息，拼好一段后才继续。让蓝框中心落在需要滚动的正文上。到达页面末尾、窗口被遮挡、内容无法对齐或应用不响应时，自动滚动会暂停。此时可以手动继续或点击“完成”。

手动滚动时建议保留一段上一屏的内容。看到“未对齐”时，往回滚一点再慢慢向下滚。重复行、空白区域、快速跳页或大面积动态内容都可能影响拼接。完成时只保留已成功对齐的部分。当前支持纵向向下滚动，选区最小为 64 × 96 像素，成图最长 30,000 像素且总像素不超过 2,400 万。

## 框选录屏

1. 切换到“录屏”，选择“框选区域”，点击“选择录制区域”。
2. 按住鼠标左键拖出范围。松开后可以拖动边缘或角点，也可以直接输入宽度和高度。拖动框内空白处移动选区。方向键每次移动 1 像素，按住 Shift 时每次移动 10 像素。
3. 点击“开始录制”或按 Enter。倒计时结束，悬浮条开始计时后再操作。**红框会一直标出录制范围，暂停时变为橙色，继续时恢复红色**。鼠标可以穿过边框。悬浮条尽量放在选区外，可以手动拖动。
4. 点击暂停键可暂停或继续，点击红色方块结束并保存 MP4。结束或取消后边框消失。

## 截图和标注

1. 在“截图 → 框选区域”中点击“开始截图”。移动鼠标就能自动框住整个窗口。例如从浏览器移到微信，蓝框会跟着切到微信。单击锁定窗口，或按住鼠标左键拖动截取局部。按住 `Alt` 可暂时关闭窗口吸附。点击工具栏的“重新框选”可再次选择窗口。
2. 使用工具栏添加矩形、椭圆、箭头、画笔、荧光笔、文字、序号或马赛克。马赛克可框选或涂抹。文字用 Enter 确认，Shift + Enter 换行。拖动工具栏左侧的手柄可移开工具栏。
3. 选择移动工具后可拖动标注，选中后按 Delete 删除，双击文字可重新编辑。`Ctrl + Z` 撤销，`Ctrl + Y` 重做。
4. 点击蓝色对勾或按 Enter 保存 PNG 或 JPG，默认同时复制到剪贴板。也可以按 `Ctrl + C` 仅复制，或按 `Ctrl + S` 仅保存。
5. 从“最近文件”打开一张截图，点击“编辑”可重新裁剪和标注。保存副本会保留原图。已有文件中的标注已合并到图片里。

窗口重叠时会优先选中鼠标下方最上层的窗口。保存的是屏幕定格时蓝框内可见的内容。如果需要完整的窗口画面，请先把目标窗口切到最前面。

## 文件与设置

“最近文件”按时间列出当前目录中由拾帧生成的最近 40 个文件。点击缩略图可预览或在资源管理器中定位。要找更早的文件，点击“打开目录”。

默认保存位置为 `%USERPROFILE%\Pictures\拾帧`。通过右上角的齿轮可以更换目录、设置是否包含鼠标指针，以及修改快捷键。更换保存位置不会移动已有文件。设置保存在 `%APPDATA%\拾帧\settings.json`。

## 自定义全局快捷键

1. 点击右上角的齿轮，找到“全局快捷键”，点击要修改的那一行。
2. 直接按下想用的组合键，例如 `Ctrl + Alt + A`。如果其他软件拦截了按键，也可以用鼠标点选 Ctrl、Alt、Shift，再从右侧列表选择主按键。
3. 点击“保存”立即生效，重启后保留。按 Esc 取消修改。想恢复原来的设置或关闭某项快捷键，点“恢复默认”或“停用”，再点“保存”。

字母、数字、方向键等需要配合 Ctrl 或 Alt 使用。F1 至 F11、F13 至 F24 和 PrtSc 可以单独使用。Windows [保留了 F12](https://learn.microsoft.com/zh-cn/windows/win32/api/winuser/nf-winuser-registerhotkey)，实际可用组合以系统注册结果为准。

保存时如果按键冲突，原来的快捷键会继续生效。启动时如果自定义组合暂时被占用，设置页会标出“已占用”。释放该组合后可重新保存，或换一个组合。

应用打开、最小化或隐藏在托盘时都能用全局快捷键。使用默认设置时，首选组合被占用会自动尝试备用组合。

| 操作 | 首选 | 备用 |
| --- | --- | --- |
| 开始截图 | Ctrl + Alt + S | Ctrl + Shift + F7 |
| 开始或停止录屏 | Ctrl + Alt + R | Ctrl + Shift + F8 |
| 暂停或继续录屏 | Ctrl + Alt + P | Ctrl + Shift + F9 |

框选时可按 `Ctrl + A` 选中鼠标所在的整块屏幕，按 `Esc` 或单击右键取消。输入文字或拖动期间按 `Esc` 先退出当前编辑。倒计时期间可以点击叉号取消。当两组快捷键都被占用时，仍可用窗口按钮操作。

## 录制说明

- 截图延时发生在画面定格之前。录屏倒计时发生在框选之后。边框优先画在选区外侧，贴近屏幕边缘时向内显示。程序使用 Windows 11 的[窗口捕获排除功能](https://learn.microsoft.com/zh-cn/windows/win32/api/winuser/nf-winuser-setwindowdisplayaffinity)排除边框和悬浮条。
- 视频使用 H.264 编码，声音使用 AAC。录制区域最小为 64 × 64 像素，奇数宽高会裁去最右一列或最下一行。画面繁忙或分辨率较高时实际帧率可能低于目标值。
- 结束录屏后请等待“录屏已保存”再退出。强制结束进程可能导致正在写入的 MP4 无法播放。
- 可选 15、24 或 30 FPS。默认静音，系统声音和麦克风一次选一个。声音不可用时，请检查系统默认音频设备及麦克风权限，或切回静音。无法编码时可尝试缩小录制区域。
- 程序使用系统的 WebView2 运行时和 Media Foundation。精简版 Windows 或 N 版缺少组件时，按启动或录制时的提示补齐组件。锁屏、受保护的视频或某些独占全屏应用可能无法捕获。

## 开发和构建

开发环境为 Windows 11 x64、Go 1.27.3。`go.mod` 锁定 MyGo `v1.0.0-beta.13`。在项目根目录用 PowerShell 执行以下命令。

```powershell
go generate .
go run .
```

`go generate .` 生成图标与 Windows 资源，首次构建或修改图标时运行一次即可。Web 界面在 `web` 目录中，Go 通过 `embed` 直接嵌入，无单独的前端构建步骤。

```powershell
go test ./...
go vet ./...
go build -trimpath -ldflags "-s -w -H=windowsgui" -o ".\dist\拾帧.exe" .
```

普通单元测试不访问桌面或音频设备。完整验证时可以分别启用以下测试。

```powershell
# 使用合成图案和合成测试音验证系统 H.264 / AAC 编码器
$env:SHIZHEN_MEDIA_TEST = '1'
go test -count=1 -run TestMediaFoundation ./internal/capture
Remove-Item Env:\SHIZHEN_MEDIA_TEST

# 使用 WebView2 渲染带固定页眉、页脚的本地测试页，验证滚动拼接
$env:SHIZHEN_PAGE_TEST = '1'
go test -count=1 -run TestScrollWebPage ./internal/capture
# 可选，用自己的透明小测试窗口验证 WebView2 对滚轮消息的响应
$env:SHIZHEN_WHEEL_TEST = '1'
go test -count=1 -run TestWheelWebView ./internal/capture
Remove-Item Env:\SHIZHEN_WHEEL_TEST
Remove-Item Env:\SHIZHEN_PAGE_TEST

# 读取窗口位置并在隐藏的 WebView2 中验证悬停吸附、预览清晰度、快捷键、截图编辑、长图、导出和录制选区
$env:SHIZHEN_WEB_TEST = '1'
go test -count=1 -run TestWebView .

# 临时创建托盘图标，测试关闭、休眠、唤回和设置，模拟登录启动时不修改 Windows 启动项
$env:SHIZHEN_TRAY_TEST = '1'
go test -count=1 -run TestWebViewTray .
go test -count=1 -run TestLoginToTray . -args --mygo-opened-at-login
Remove-Item Env:\SHIZHEN_TRAY_TEST
Remove-Item Env:\SHIZHEN_WEB_TEST

# 在桌面显示一小块测试图，检查边框位置、颜色、鼠标穿透和录制排除
$env:SHIZHEN_BORDER_TEST = '1'
go test -count=1 -run TestDesktopBorder .
Remove-Item Env:\SHIZHEN_BORDER_TEST

# 在可交互桌面上临时采集主屏左上角 320 × 180 区域，测试结束自动清理
$env:SHIZHEN_DESKTOP_TEST = '1'
go test -count=1 -run TestDesktop ./internal/capture
Remove-Item Env:\SHIZHEN_DESKTOP_TEST
```

主窗口在 `main_windows.go`，托盘菜单和后台运行在 `tray_windows.go`，使用 [MyGo 托盘接口](https://mygo.run/zh/docs/menus)和[应用生命周期接口](https://mygo.run/zh/docs/app)。快捷键在 `shortcuts_windows.go` 和 `web/shortcuts.js`，截图与录屏流程在 `session_windows.go`，录制边框在 `border_windows.go`。选区与标注由 `web/tools.js`、`web/markup.js` 和 `editor_windows.go` 处理，目录和预览接口在 `library_windows.go`。`internal/capture` 封装 GDI 取帧、Media Foundation 写入和 [MyGo 音频采集插件](https://mygo.run/zh/docs/plugins/audiocapture)。编码器接口与 NV12 转换部分改编自 MyGo 的 `plugins/render`。许可见 [第三方声明](assets/NOTICES.txt)。
