# AGY Orbit HUD

在 Antigravity CLI 的状态区显示项目、本轮 token 和模型额度。直接启动 `agy`，输入框下方的状态区右侧会出现项目名和一颗带轨道的像素星球。空闲时星球静止，思考、规划、调用工具或有后台任务时，一颗卫星绕着轨道转。每轮结束，星球旁边会显示本轮输入、输出 token 和当前模型额度。

![终端实录：卫星绕星球转动，完成后显示本轮用量](docs/orbit-preview.gif)

星球由四行终端字符绘制，支持真彩和 256 色，深浅背景都用终端本身的底色。切换标签页时，星球和对话一起切走。原生的 `auto · Gemini 4 Neon · high` 等信息仍由 agy 绘制，HUD 通过 `stack_with_default` 显示在它下方。[agy 状态栏接口](https://antigravity.google/docs/cli/statusline/)

## 安装

在**实际运行 agy 的主机**安装。Mac 自带「终端」、Termius 的本地终端，以及通过 SSH 连接到同一主机的客户端使用相同的插件。源码安装需要 Go 1.17 或更高版本。

```sh
git clone https://github.com/doubleDimple/agy-cli-tool.git
cd agy-cli-tool
./install.sh
```

升级时在已克隆的仓库运行 `git pull --ff-only` 和 `./install.sh`。随后在工作项目的目录里重新启动 `agy`。从 0.2.x 升级时，安装器会让旧浮窗退出。终端应用可以一直开着，新版无需屏幕录制权限。

在 Windows 原生 PowerShell 中，克隆仓库并进入目录后可以从源码安装。

```powershell
go build -o agy-hud.exe .
.\agy-hud.exe setup
agy
```

## 动画和点击

| 启动方式 | 图标的位置和交互 |
| --- | --- |
| `agy` | 输入框下方右侧。每次 agy 调用状态栏时更新动画和用量。用 `AGY_HUD_VIEW=full agy` 可同时显示详细统计行。 |
| `~/.local/bin/agy-hud pet`，有 tmux 3.2+ | 终端右下方，工作时每秒刷新四帧。点击星球展开项目、分支、模型、用量和重置时间，再点击收起。需要终端传递鼠标事件。 |
| `~/.local/bin/agy-hud pet`，仅有 GNU Screen | 最底行的字符星球独立播放环绕动画，并显示完成摘要。 |
| `agy-hud pet`，没有上述工具 | 直接启动普通 agy，使用内置状态区。 |

普通状态栏随 agy 的事件刷新。若工作期间没有新事件，动画会停在当前帧。完成摘要的展示时间是六秒，普通状态栏在到期后的下一次刷新收起，tmux 和 Screen 则会按时收起。使用这两种后端时也可显式运行 `agy-hud live`，并在命令后追加平常传给 agy 的参数。

## 怎么读用量

星球旁边的 `Turn in/out 840 / 160` 表示这一轮新增 840 个输入 token 和 160 个输出 token。`—` 表示计数缺失或发生了重置。点击后详情中的 `Session in/out` 是会话累计值。

`5h 32% used` 表示当前模型五小时额度已用 32%。多个窗口都有数据时，摘要优先显示更紧张的窗口，详情会显示第二个窗口和重置时间。服务仅提供绝对余额时显示剩余数量，也可以在 agy 输入框运行 `/usage` 对照。[agy 模型额度说明](https://antigravity.google/docs/cli/commands/usage/)

## 语言和预览

HUD 默认使用英语，以下命令可以切换语言，或用示例数据预览完整的环绕动画。

```sh
~/.local/bin/agy-hud lang zh
~/.local/bin/agy-hud lang en
~/.local/bin/agy-hud preview
```

`preview --lang zh --width 40` 可以预览窄屏中文布局。`AGY_HUD_LANG=zh agy` 只覆盖当前会话的语言。使用 `AGY_HUD_ASCII=1 agy` 或 `NO_COLOR=1 agy` 可以切换成字符轮廓星球。

## 安装位置和卸载

在 macOS 和 Linux 上，可执行文件安装到 `~/.local/bin/agy-hud`，Windows 上安装到 `%USERPROFILE%\.local\bin\agy-hud.exe`。安装器会更新 `~/.gemini/antigravity-cli/settings.json` 中的状态栏和标题命令，并将原设置保存在同目录的 `agy-hud-installation.json`。已有适配主机的二进制时可以直接运行 `agy-hud setup`。也可以运行 `agy plugin install ./`，再在 agy 输入框执行 `/agy-orbit-setup`。

`/statusline off` 和 `/title off` 分别控制状态栏和标题，使用对应的 `on` 命令可重新启用。要卸载 HUD 并恢复安装前的设置，在 macOS 或 Linux 上运行 `~/.local/bin/agy-hud uninstall`，在 Windows 上从源码目录运行 `go run . uninstall`。通过插件管理器安装的用户还可执行 `agy plugin uninstall agy-orbit-hud` 移除设置命令。
