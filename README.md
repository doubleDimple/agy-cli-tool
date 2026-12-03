# AGY Orbit HUD

在远端运行 `agy` 时，用一行状态栏查看当前项目、Git 分支、会话 token 和模型额度。终端标题同步显示项目名与工作状态，SSH 会话还会带上远端主机名。

![轨道灯从就绪切换到思考、执行工具和待确认的终端预览](docs/orbit-preview.gif)

## 本地预览

在运行 agy 的 Linux 或 macOS 主机上，从项目根目录执行。源码编译需要 Go 1.17 或更高版本。

```sh
go build -o agy-hud .
./agy-hud preview
```

预览使用示例用量，在交互终端播放一轮后自动退出。用 `./agy-hud preview --width 40` 查看窄屏效果，用 `./agy-hud preview --ascii` 试用 ASCII 图标。

## 安装和启用

```sh
./install.sh
agy
```

安装器将程序放到 `~/.local/bin/agy-hud`，并把状态栏和标题命令写入远端用户的 `~/.gemini/antigravity-cli/settings.json`。之后在任意项目中启动新的 agy 会话就会生效。先前的两项设置保存在同目录的 `agy-hud-installation.json`。

如果服务器上已有适配其系统和 CPU 的二进制，直接运行 `./agy-hud setup` 即可安装，服务器无需 Go。若使用 agy 插件管理器，在仓库中运行 `agy plugin install ./`，再在 agy 的输入框中执行 `/agy-orbit-setup`。

## 状态栏读法

| 显示 | 含义 |
| --- | --- |
| `agy-cli-tool │ feat/hud*` | 项目目录名和当前 Git 分支。星号表示有未提交的改动，分离 HEAD 时显示短提交号。 |
| `⠁●⢀ 思考中` | 轨道灯随 agy 回调换帧。收到 `thinking` 时显示「思考中」，收到 `working` 时显示「处理中」。 |
| `[!] 待确认` | 有工具操作等待你确认。状态栏和标签页标题同步切换到这个标记。 |
| `↑12.4k ↓2.1k` | 当前会话累计的输入、输出 token。窄屏合并显示总数。 |
| `5h 已用 92% │ 24m 后重置` | 当前模型适用的额度和重置时间。如果有多个周期，优先显示剩余比例最低的窗口，宽屏可显示第二个周期。服务只返回数量时，直接显示剩余数量。 |
| `上下文 86%`、`子代理 2` | 上下文占用达到 80% 或有子代理运行时，按可用宽度显示。 |

状态栏位于 agy 输入框下方并靠右排列。在支持全屏的终端中，可在 agy 的 `/config` 里选择全屏渲染，让输入框贴近窗口底部。使用内联模式时，状态栏跟随输入框。真实会话中的动画和数据随 agy 更新，等待期间如果没有新回调，轨道灯会停在当前帧。可用 `/usage` 对照账号额度。[状态栏接口](https://antigravity.google/docs/cli/statusline/) · [终端标题](https://antigravity.google/docs/cli/title) · [显示设置](https://antigravity.google/docs/settings)

终端字体缺少盲文图形时，可以用 `AGY_HUD_ASCII=1 agy` 启动，轨道灯会切换为三格 ASCII 图标。用 `NO_COLOR=1 agy` 关闭状态颜色。

## 暂停和卸载

在 agy 中使用 `/statusline off` 或 `/title off` 可分别暂停显示，对应的 `on` 命令可再次启用。要卸载并恢复安装前的设置，在 shell 中执行：

```sh
~/.local/bin/agy-hud uninstall
```

如果通过插件管理器安装了设置命令，再执行 `agy plugin uninstall agy-orbit-hud`。
