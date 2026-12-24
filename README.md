# Godiff

一个原生、极简、纯本地的 Git 差异查看器，用来审阅改动并把它们提交上去。

整个窗口由 [MyGo](https://mygo.egoist.dev/) 在 GPU 上绘制，没有一行 JavaScript：
字体、强调色、深色模式、菜单与毛玻璃效果都跟随系统。HTML 与 SVG 预览交给系统
的 web view，和浏览器渲染出来的效果一致。

<img width="1222" height="844" alt="Godiff 审阅改动的界面" src="https://github.com/user-attachments/assets/a665076b-af70-4c70-b487-fe93b70cfa71" />

## 功能

### 审阅本地改动

- 对照 `HEAD` 审阅已暂存、未暂存与未跟踪的文件，全部收在同一个可滚动的
  文件卡片流里，卡片头部在滚动时吸顶。
- **分栏与统一**两种 diff 布局，带语法高亮、词级改动高亮；未改动的行可以一次
  展开 100 行或全部展开。新增与删除的文件只占一列。
- **已读标记**：标记为已读的文件会折叠，一旦它再次改动就自动展开。生成的文件
  （lockfile、`*.min.js`、`linguist-generated` 等）与依赖目录默认折叠。

### 提交与历史

- 在侧栏的 **Commit** 按钮里，为选中的文件填写标题与说明并提交，其余已暂存的
  内容保持暂存状态。
- **History** 标签页浏览提交记录、审阅任意一次提交，或者把工作树与某个分支
  分叉点做比较。

### 浏览整个仓库

- **Files** 标签页（<kbd>⌘3</kbd>）：工作树的文件树，被忽略的文件也列出并置灰，
  改动的文件按审阅时的样子标记；任意文件都能打开查看。
- Markdown 用应用自身的配色渲染，HTML 与 SVG 在系统 web view 里连同自带 CSS
  和图片一起预览，图片按图片显示，其余文件以只读代码编辑器打开，带行号、自动
  换行与查找。Markdown、HTML 与 SVG 都可以在预览与源码之间切换。
- 查看器跟随设置里的代码字体、字号、行高、换行与空白显示。目录在展开时才读取，
  所以再大的目录在展开前都没有代价。

### 查找与导航

- **在 diff 中查找**（<kbd>⌘F</kbd>），输入框就在工具栏刷新按钮旁边；另有
  **文件过滤**（<kbd>⌘P</kbd>）与**命令栏**（<kbd>⌘K</kbd>）。
- 侧栏按下鼠标即选中文件、目录与提交，并把新选中项高亮；目录展开与按钮动作在
  松开鼠标时触发。
- 改动过的图片直接预览；文件树带改动计数与状态字母；工作树被监听，写入稳定后
  自动重新载入审阅，并保持你正在读的文件与行不动。

### 子模块

- 提交或自身工作树有改动的子模块，会在文件树里带上 **Submodule** 标签，内部的
  改动文件嵌套在它下面，从子模块自己的仓库读取，提交时作为 gitlink 提交。

### 外观与语言

- **文件图标**：按文件类型着色，取自 [@pierre/trees](https://www.npmjs.com/package/@pierre/trees)。
- **设置**（<kbd>⌘,</kbd>）：主题（跟随系统 / 浅色 / 深色）、界面字体与字号、
  代码字体与字号和行高、diff 布局、自动换行、空白显示与语言，改动即时生效并写入
  `godiff.jsonc`。
- **拖选代码**后 <kbd>⌘C</kbd> 即可复制，行号不会被复制进去。
- **中英文双语**：视图、命令栏、对话框、菜单与快捷键全部支持，默认中文。

### 更新

- 已安装的应用每天在后台检查一次新版本；**Godiff → 检查更新…** 可以随时手动
  检查，查看更新说明并安装，装完重启进入新版本。开发构建与包管理器安装的版本
  不会自动更新。

## 安装

从 [Releases](https://github.com/easyx-dev/godiff/releases) 下载，安装包在打
tag 时由 [CI](.github/workflows/release.yml) 在三个平台上构建：

- **macOS**：`Godiff <版本>.dmg`，一个通用包，Apple Silicon 与 Intel 都能用。
  发布流程已接好 Developer ID 签名与公证，配置证书后产物可直接打开；目前尚未
  配置证书，所以仍是 ad-hoc 签名，首次打开会被 Gatekeeper 拦下，在「系统设置 →
  隐私与安全性」里点「仍要打开」即可。
- **Windows**：`Godiff Setup <版本> <arch>.exe`，按 CPU 选 `amd64` 或 `arm64`，
  装到用户目录，能在应用内更新。配置代码签名证书后安装器会带上签名，否则
  SmartScreen 仍会提示。
- **Linux**：`godiff_<版本>_<arch>.deb`（装好后 `godiff` 命令就在 PATH 里），
  或者 `godiff-<版本>-linux-<arch>.tar.gz`（解开后跑里面的 `install.sh` 装到
  `~/.local`）。

发布产物随附签名的更新清单，有旧版本时还会生成增量包，安装后的应用据此自动更新。

从源码跑见下面的「用法」；想在本机构建生产版并覆盖安装，见「开发」里的
[「在本机构建生产版并覆盖安装」](#在本机构建生产版并覆盖安装)。

## 用法

```sh
go run ./cmd/godiff [<commit> | <branch>] [<path>]
```

- `godiff`：审阅当前所在仓库里未提交的改动。
- `godiff HEAD~1`：审阅某次提交（对照它的第一父提交）。
- `godiff main`：把工作树（无论是否已提交）与从 `main` 分叉出来的位置比较。
- `godiff ../other-repo`：打开另一个仓库。

每个仓库都在自己的窗口里打开。菜单 **Godiff → Install Command Line Tool…**
会安装一个 `godiff` 命令，它在哪个仓库里运行就打开哪个仓库。从 Finder 或 Dock
启动时会重新打开上次的仓库，**File → Open Recent** 列出最近打开的十个。

命令行还接受 `--commit <ref>`、`--branch <ref>` 与 `--cwd <dir>`（启动器传给
应用、`open` 不传递的目录），`-h` / `--help` 显示用法。

### 快捷键

| 按键 | |
|---|---|
| <kbd>⌘K</kbd> | 命令栏 |
| <kbd>⌘P</kbd> | 过滤文件 |
| <kbd>⌘F</kbd> | 在 diff 中查找 |
| <kbd>J</kbd> / <kbd>K</kbd> | 下一个 / 上一个改动块 |
| <kbd>⌘↩</kbd> | 在提交视图里提交 |
| <kbd>⌘⇧B</kbd> | 显示 / 隐藏侧栏 |
| <kbd>⌘1</kbd> / <kbd>⌘2</kbd> / <kbd>⌘3</kbd> | Changes / History / Files |
| <kbd>⌥Z</kbd> | 切换自动换行 |
| <kbd>⌘⇧O</kbd> | 用编辑器打开文件 |
| <kbd>⌘R</kbd> | 刷新改动 |
| <kbd>⌘+</kbd> / <kbd>⌘-</kbd> / <kbd>⌘0</kbd> | 调整代码字号 |
| <kbd>⌘,</kbd> | 设置 |
| <kbd>⇧?</kbd> | 全部快捷键 |

## 配置

设置存放在 `~/.godiff/godiff.jsonc`（菜单 **Godiff → Open Config File…**），
文件一改动就应用到已打开的窗口。**Settings** 窗口（<kbd>⌘,</kbd>）可以直接改，
改完写回这个文件：

```jsonc
{
  "settings": {
    "codeFontFamily": "",          // 例如 "JetBrains Mono"；留空为 SF Mono
    "codeFontSize": 14,
    "codeLineHeight": 0,           // 0 表示按字号推导
    "diffStyle": "split",          // 或 "unified"
    "editorCommand": "",           // 例如 "zed {file}:{line}"
    "language": "zh",              // 或 "en"、"auto"（跟随系统）
    "sidebarPosition": "left",     // 或 "right"
    "showWhitespace": false,
    "theme": "system",             // 或 "light"、"dark"
    "uiFontFamily": "",            // 例如 "Helvetica Neue"；留空为系统字体
    "uiFontSize": 0,               // 0 表示系统自身字号（macOS 上是 13）
    "wordWrap": false
  }
}
```

应用文案放在 `locales/en.json` 与 `locales/zh-Hans.json`，由
`go tool mygo generate` 生成 `locales/catalog_gen.go` 里的类型化访问器（生成
结果会提交，所以 `go build` 与 `go test` 都不需要 CLI）。MyGo 自身的控件与菜单
会跟随同一语言。

文件用 `$GODIFF_EDITOR` 或 `editorCommand` 打开（`{file}`、`{line}` 与 `{repo}`
会被替换），没有配置时用 VS Code，再没有就用系统默认关联的应用。

## 开发

构建、`mygo dev` 与 `generate` 需要 Bun 或 Node.js 22.6+（`mygo.config.ts`
由它们求值）；`go run`、`go build` 与 `go test` 不需要。

```sh
go run ./cmd/godiff       # 跑一次应用，改动后不自动重建
go tool mygo dev          # 应用边改边重建
go build ./...            # 命令与每个包
go test ./...             # 含视图测试，无需开窗口
go tool mygo build        # 在 build/ 里产出 Godiff.app 与磁盘映像
go generate ./...         # 应用图标：resources/icon.svg → internal/app/icon.png，
                          # 以及 macOS 的资源目录图标 icon/Assets.car
go tool mygo generate     # 由 locales/*.json 生成访问器
go tool mygo i18n check   # 检查两份文案
go run ./tools/genfileicons <@pierre/trees 包>  # 更新文件图标
```

`go generate` 用 `tools/genicon` 把 `resources/icon.svg` 渲染成内嵌的
`internal/app/icon.png`，再用 `tools/genassets` 通过 Xcode 的 `actool` 由它构建
`icon/Assets.car`；两者的产物都已提交，所以 `go build` 以及没有 Xcode 的构建都
不需要它们。`mygo.config.ts` 把这张 PNG 指定为应用的 `icon`，把资源目录指定为
`macos.icon`；版本号来自 `version.json`，签名与公证只在 CI 提供证书时启用。

开发构建（`go run` 与 `mygo dev`）安装的命令行工具叫 `godiff-dev`，与已安装的
`godiff` 并存，打开的是那个构建本身，不会顶替正式版装的 `godiff`。

`GODIFF_SNAPSHOTS=<dir> go test ./internal/app` 会保存测试驱动过的视图 PNG；
`GODIFF_CAPTURE=<file.png>` 让应用在加载完成后截一张自己窗口的图再退出。
`GODIFF_DEBUG=1` 会记录每条 git 命令及其耗时、构建超过 4ms 的帧，以及主线程
让工作等待超过 30ms 的情况。`GODIFF_NAME=<name>` 让某个构建与已安装的应用区分
开（否则它会抢走窗口），`GODIFF_STARTUP_PROFILE=<file>` 写出启动头几秒的 CPU
profile。

### 在本机构建生产版并覆盖安装

想把这份工作树构建成生产版、并让本机已安装的 Godiff 换成它，不用自己记命令：
在会读项目 skill 的 AI agent 里执行

```text
/install
```

装到哪里按平台分：macOS 是 `/Applications/Godiff.app`，Windows 是
`%LOCALAPPDATA%\Programs\Godiff`，Linux 是 `~/.local/godiff.app`。每一步与失败
时的处理写在 [.agents/skills/install/SKILL.md](.agents/skills/install/SKILL.md)
（agent 把 `.agents/skills/<名字>/SKILL.md` 当作 skill，名字就是 `install`）。

agent 不认这个 skill 时，把下面这段贴给它：

```text
读 .agents/skills/install/SKILL.md，在本机构建 Godiff 的生产版并覆盖安装：跑与 CI
相同的检查，go tool mygo build，退出正在运行的 Godiff，按文档里对应平台的步骤
安装，最后确认版本号与能启动。不要改版本号，也不要提交。
```

只支持本机构建本机安装（macOS、Windows、Linux 都行），需要装好 Go 与 Bun 或
Node.js 22.6+。它装的是 `version.json` 的版本号加上工作树里未发布的改动，不会
改版本号，也不会提交；想要一个正式的版本号与各平台的安装包，见
[.agents/skills/deploy/SKILL.md](.agents/skills/deploy/SKILL.md)。

代码分成这几部分：

- `cmd/godiff`：入口，只有一行，调用 `internal/app`。`mygo.config.ts` 的 `main`
  字段指向它，`go tool mygo` 据此构建与监听。
- `internal/app`：应用与它的视图：窗口与会话（`window.go`）、布局（`view.go`、
  `sidebar.go`、`diffview.go`、`commit.go`、`palette.go`）、diff 表面的行
  （`rows.go`）、Files 标签页与查看器（`files.go`、`fileview.go`）、查找、分组、
  菜单与主题。
- `internal/config`：`~/.godiff/godiff.jsonc` 的设置，以及跨次运行记住的状态
  （已读文件、布局、最近仓库）。
- `internal/cli`：应用安装的 `godiff` 命令与它读取的 `--cwd` 选项。
  `internal/editor`：在用户的编辑器里打开文件。
- `internal/git`：通过 `git` 命令访问仓库：改动、历史、提交、生成文件、文件内容
  （`git cat-file --batch`），以及工作树的文件与读取（`files.go`）。
- `internal/diff`：解析补丁与词级差异。
- `internal/highlight`：用 Chroma 做语法高亮。
- `locales`：中英文的应用文案，以及 `go tool mygo generate` 由它们写出的访问器。
  `tools`：`genicon` 与 `genassets`（应用图标与 macOS 资源目录）、
  `genfileicons`。
- `internal/fileicon`：@pierre/trees 的文件图标；`internal/proc` 各平台的进程细节。

## 已知限制

暂不支持在应用内直接编辑文件、跳转到定义、`a..b` 区间比较，也没有把同一个文件
已暂存与未暂存的部分拆成两张卡片（Godiff 把文件相对 `HEAD` 的改动显示为一张）。

## 致谢

- [egoist/godiff](https://github.com/egoist/godiff)：本仓库是它的 fork，现在的
  实现是基于它重构的。
- [MyGo](https://mygo.egoist.dev/)：本项目使用的原生 UI 框架。
- [@pierre/trees](https://www.npmjs.com/package/@pierre/trees)：文件图标数据
  来自它的包，版权归 Pierre Computer Company，Apache-2.0 许可，见
  `internal/fileicon/LICENSE`。
- [codiff](https://github.com/nkzw-tech/codiff)：Licht 与 Dunkel 两套配色方案
  出自该项目。
- [Chroma](https://github.com/alecthomas/chroma)：语法高亮与它的词法分析器。

## 许可

MIT，见 [LICENSE](LICENSE)。
