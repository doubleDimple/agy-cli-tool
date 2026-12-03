# AGY Orbit HUD

给 Antigravity CLI（`agy`）加一只终端小猫。Mac 上的像素猫蹲在输入框上边线的右端，对话变长时跟着输入区移动。agent 工作时它会跑起来，一轮结束后短暂显示本轮 token 和当前模型额度。Linux 和 SSH 会话可以在终端最底行显示字符小猫。

agy 自己的模式、模型和推理强度行（如 `auto · Gemini 4 Neon · high`）继续由 agy 绘制，切换模型或模式时也随它更新。HUD 使用 `statusLine.stack_with_default` 将项目信息放在原生行下方。[agy 状态栏配置](https://antigravity.google/docs/cli/statusline/)

![小猫在窝里休息、工作时奔跑的像素动画](docs/orbit-preview.gif)

## 本地 Mac

从源码安装需要 Go 1.17 或更高版本。安装器使用 Xcode Command Line Tools 的 `clang` 编译原生小猫。系统尚未安装这些工具时可运行 `xcode-select --install`。

```sh
git clone https://github.com/doubleDimple/agy-cli-tool.git
cd agy-cli-tool
./install.sh
```

已克隆过仓库或正在使用旧版 HUD 时，在原仓库目录运行 `git pull --ff-only` 和 `./install.sh` 即可升级。进入你要工作的项目目录，再启动新的 agy 会话，状态栏便会显示那个项目的名称。

**启用可点击的像素猫**：在你平时运行 agy 的 Mac 本地终端（例如 Termius 的 Local Terminal）执行以下命令一次。按 macOS 提示允许「屏幕录制」，如果系统提示重开终端，重开后进入你的项目运行 `agy`。

```sh
~/.local/bin/agy-hud pet-access
agy
```

启用后，插件会在项目状态行左侧画四个属于这次 agy 会话的色块。它在本机内存中取样前台终端窗口，通过色块和输入框边线定位，图像使用后立即释放。切到同一 Termius 窗口的其他标签页、其他窗口或其他应用时，猫和用量面板会一起隐藏。回到原标签页并看到标记后，小猫重新出现。

默认使用 agy 状态行内的字符猫。要恢复这种显示并停止窗口取样，可运行 `~/.local/bin/agy-hud pet-access off`。像素定位支持真彩和 256 色，SSH、低色彩模式和很窄的终端会使用字符猫。
- **空闲时**小猫待在固定的猫窝里。思考、规划、调用工具、审阅和等待确认时，小猫会跑动。只要还有后台任务或子代理在运行，它就会继续跑。
- **一轮完成时**弹出用量摘要，显示本轮输入与输出 token 的增量，以及当前模型的额度。约六秒后摘要自动收起。开始下一轮时也会收起。计数缺失或回退的方向显示 `—`。
- **单击小猫**可展开详情，查看项目、Git 分支、当前模型、会话累计输入与输出 token、模型额度和重置时间。摘要自动收起后，仍可点开查看刚完成一轮的用量，直到下一轮开始。再单击一次收起。

要在这次会话使用纯文本显示，可运行 `AGY_HUD_PET=off agy`。要直接看到完整的一行统计，可运行 `AGY_HUD_VIEW=full agy`。

## Linux 和 SSH

在实际运行 agy 的主机上安装 HUD。有 tmux 3.2 或更新版本时，可以在终端底部点击字符小猫。用以下命令启动会话。

```sh
~/.local/bin/agy-hud live
```

字符小猫位于最底行的右端。使用支持终端鼠标事件的 SSH 客户端时，点击猫可展开统计，再点收起。两种姿态和完成摘要使用同一个计时器，即使 agy 暂时没有新的状态更新，猫也能持续跑动或按时收起摘要。

仅有 GNU Screen（`screen`）时，`live` 使用它播放动画和完成摘要。Screen 的底栏仅支持显示。想在这种环境下持续查看完整统计，可以运行 `AGY_HUD_VIEW=full agy`。

也可以直接运行 `agy` 使用输入框下方的状态栏。此时显示随 agy 的回调更新，等待期间可能停在同一帧。终端标签页标题显示工作状态与项目名，SSH 会话还会显示远端主机名。

## 额度和 token 怎么读

以下是一轮完成后，中英文原生浮层显示的同一组示例数据。默认语言为英语。

```text
api                              Done
Turn in / out               840 / 160
Quota       5h 32% used · resets in 24m

api                            已完成
本轮输入 / 输出              840 / 160
额度          5h 已用 32% · 24m 后重置
```

`840 / 160` 表示本轮新增 840 个输入 token 和 160 个输出 token。详情中的 `Session in / out` 是会话累计值。`5h 32% used` 表示当前模型五小时窗口的用量。同组模型可能共享该窗口。多个周期都有数据时，优先展示更紧张的窗口，详情可再显示第二个周期。服务仅返回绝对余额时，HUD 显示剩余数量。可在 agy 里运行 `/usage` 对照额度。[状态栏数据接口](https://antigravity.google/docs/cli/statusline/) · [模型额度](https://antigravity.google/docs/cli/commands/usage/)

## 语言和预览

```sh
agy-hud lang zh              # 保存中文偏好
agy-hud lang en              # 恢复英语
AGY_HUD_LANG=zh agy          # 仅这次会话使用中文
agy-hud preview --lang zh    # 用示例数据预览中文终端小猫
agy-hud preview --full       # 对照完整统计行
```

若 `~/.local/bin` 未加入 `PATH`，请使用 `~/.local/bin/agy-hud`。也可以从源码运行 `go build -o agy-hud .`，再用 `./agy-hud preview --width 40` 看窄屏效果。用 `AGY_HUD_ASCII=1 agy` 切换终端状态图标，用 `NO_COLOR=1 agy` 关闭终端状态颜色。

中文版的终端预览会显示这些状态。

```text
agy-cli-tool [__=^.^=__] 就绪
agy-cli-tool ~\_=^.^=/_ 规划中
agy-cli-tool [__=^.^=__] ✓ 完成 · +2.8k tok · 5h 已用 92%
```

## 安装位置和卸载

安装器将命令放在 `~/.local/bin/agy-hud`，将状态栏与标题命令写入 `~/.gemini/antigravity-cli/settings.json`，并把安装前这两项设置保存在同目录的 `agy-hud-installation.json`。已有适配当前系统和 CPU 的二进制时，可直接运行 `./agy-hud setup`。若通过 agy 插件管理器安装，可在项目目录运行 `agy plugin install ./`，再在 agy 输入框中执行 `/agy-orbit-setup`。

agy 的 `/statusline off` 和 `/title off` 分别控制输入框下方的状态行和标签页标题，使用对应的 `on` 命令可重新启用。要卸载小猫并恢复原有设置，执行以下命令。

```sh
~/.local/bin/agy-hud uninstall
```

通过插件管理器安装的用户还可执行 `agy plugin uninstall agy-orbit-hud` 移除设置命令。
