# AGENTS.md

给在本仓库里工作的 AI 代理与协作者的说明。人类读者请看 [README.md](README.md)。

## 项目

Godiff 是一个原生、极简、纯本地的 Git 差异查看器：审阅工作树相对 `HEAD` 的改动
并把它们提交上去。界面由 [MyGo](https://mygo.egoist.dev/) 在 GPU 上绘制，没有
任何 JavaScript；HTML 与 SVG 预览交给系统 web view。

- 模块路径：`github.com/easyx-dev/godiff`
- Go 版本：见 `go.mod`（`go 1.27.1`）
- 版权：`© 2026 easyx-dev`（`LICENSE`、`mygo.config.ts`、`locales/*.json` 的
  `aboutCopyright` 三处必须一致）
- 主要开发平台：macOS（CI 的检查在 `macos-15-intel` 上跑，MyGo 的原生层也是在这里
  验证的；发布的 Windows 与 Linux 安装包在 `ubuntu-latest` 上构建）

## 目录结构

```
cmd/godiff            入口，仅一行，调用 internal/app.Main
internal/app          应用与视图：窗口与会话、布局、diff 的行、Files 标签页与
                      查看器、查找、分组、菜单、主题、设置窗口
internal/cli          安装到 PATH 的 godiff 命令（开发构建装的是 godiff-dev），
                      以及 --cwd 选项的解析
internal/config       ~/.godiff/godiff.jsonc 的设置与跨次运行记住的状态
internal/editor       在用户的编辑器里打开文件
internal/git          通过 git 命令访问仓库：改动、历史、提交、文件内容、工作树
internal/diff         补丁解析与词级差异
internal/highlight    基于 Chroma 的语法高亮
internal/fileicon     文件图标数据（来自 @pierre/trees，见下）
internal/proc         各平台的进程细节
locales               中英文文案与生成的类型化访问器
tools                 genicon / genassets / genfileicons 代码生成器
resources             icon.svg（图标的源）
icon                  macOS 的 .icns、Assets.car 与资源目录（生成物，已提交）
mygo.config.ts        应用配置（签名、公证与更新源按环境变量条件启用）
version.json          版本号的唯一来源（配置与 CI 都读它）
.github/workflows     CI 与发布（见「发布」一节）
.agents/skills        MyGo 维护规范（见「MyGo」一节）与 /deploy、/install 两个
                      skill（见「发布」一节）
```

## 常用命令

```sh
go run ./cmd/godiff       # 跑一次应用，改动后不自动重建
go tool mygo dev          # 边改边重建
go build ./...            # 构建所有包
go test ./...             # 含视图测试，无需开窗口
go tool mygo vet .        # MyGo 专有的静态检查（存进构造值的元素、goroutine 捕获）
go tool mygo build        # 在 build/ 里产出 .app 与磁盘映像
go generate ./...         # 由 resources/icon.svg 生成图标与其 macOS 资源目录
go tool mygo generate     # 由 locales/*.json 生成访问器
go tool mygo i18n check   # 校验两份文案
go run ./tools/genfileicons <@pierre/trees 包>   # 更新文件图标
```

`build/` 与 `.mygo/` 是构建产物，`.zcode/plans/` 是本地草稿，都在 `.gitignore`
里。

`mygo.config.ts` 由 Bun 或 Node.js 22.6+ 求值，凡是要读配置的命令（`go tool
mygo build`、`dev`、`generate`、`i18n check`）都需要其中之一；`go run`、
`go build` 与 `go test` 不需要。

## 代码规范

- **格式**：`gofmt` 之后 `gofmt -l .` 必须为空（CI 会检查）。
- **静态检查**：`go vet ./...` 与 `go tool mygo vet .` 都必须通过。
- **注释语言**：Go 源码注释一律用英文，完整句子、句首小写、约 72–80 列换行、
  句末带句号。面向用户的文案走 `locales/*.json`，不要写进代码。
- **包注释**：每个包第一个文件首行写 `// Package x ...`，说明这个包负责什么。
- **导出符号**：全部要有文档注释，用陈述句描述它是什么（例如
  `// Settings are the user's preferences.`）。没有 linter 强制这一条，属人工
  约定，请遵守。
- **不加分节线**：不用 `// ----` 之类的装饰性分隔线。
- **错误与日志前缀**：面向用户的错误串用 `godiff:` 前缀，与现有代码一致。
- 新增设置项要同步四处：`internal/config/config.go` 的 `Settings` 与
  `normalize`、`locales/en.json`、`locales/zh-Hans.json`、设置窗口
  (`internal/app/settings.go`)。
- 新增用户可见文案：只改 `locales/en.json` 与 `locales/zh-Hans.json`
  （`en` 是 source），然后跑 `go tool mygo generate`。

## 测试

- `go test ./...` 能驱动视图而不开窗口；UI 问题优先用 `ui.NewTester` 复现，
  覆盖元素消失又出现的额外帧，以及焦点、输入与快捷键行为。
- CI 跑 `CGO_ENABLED=0 go test ./...`；改动共享状态时加 `-race`。
- 调试用的环境变量：`GODIFF_DEBUG=1`（记录每条 git 命令与耗时、超过 4ms 的帧、
  主线程等待超过 30ms 的情况）、`GODIFF_SNAPSHOTS=<dir>`（保存视图 PNG）、
  `GODIFF_CAPTURE=<file.png>`（加载完成后截窗口图并退出）、`GODIFF_NAME=<name>`
  （让构建与已安装的应用区分开）、`GODIFF_STARTUP_PROFILE=<file>`、
  `GODIFF_CPUPROFILE`。

## MyGo

MyGo 是本项目唯一的 UI 依赖，`internal/app`、`internal/cli` 等大量包直接用它。
改动 UI 之前先读 `.agents/skills/mygo-maintenance/SKILL.md`（UI 生命周期、元素
与身份的绑定、输入与动作、后台任务与重绘、验证方式），并用
`go list -m -f '{{.Dir}}' github.com/egoist/mygo` 找到固定版本的源码，以源码
为准确认 API 是否存在。

## 发布

- tag 是唯一的发布入口：推一个 `v<版本>` 的 tag，`.github/workflows/release.yml`
  先跑格式、构建、vet、i18n 检查与测试，再建 draft Release，然后并行构建三个平台
  （macOS 通用 dmg、Windows 与 Linux 的 amd64/arm64 安装包）。tag 运行时每个
  平台都带 `-upload`：安装包与签名的 `update-<platform>.json`、增量包直接进入
  draft，最后工作流把它发布出去。
- 自动更新与签名：`go tool mygo keygen` 生成的私钥放在仓库 secret
  `MYGO_UPDATER_PRIVATE_KEY`，公钥在 `mygo.config.ts` 的 `updates.publicKey`。
  密钥更换后已安装的应用会拒绝新版本，**不要**重新生成。macOS 与 Windows 的
  签名也来自 secrets，缺失时构建自动跳过：
  - macOS：`MACOS_CERTIFICATE`、`MACOS_CERTIFICATE_PASSWORD`、`APPLE_ID`、
    `APPLE_TEAM_ID`、`APPLE_APP_PASSWORD`（工作流从证书导出签名 identity）
  - Windows：`WINDOWS_CERTIFICATE`、`WINDOWS_CERTIFICATE_PASSWORD`
- tag 必须与 `version.json` 的 `version` 一致（工作流会校验），版本号的另一处在
  `internal/app/appicon.go` 的兜底值。
- 完整流程用 `/deploy` skill（`.agents/skills/deploy/SKILL.md`）：检查、提版本
  号、整理更新日志、提交、打 tag、推送。
- 只在本机换一版生产构建用 `/install` skill：跑与 CI 相同的检查，
  `go tool mygo build` 构建本机平台，再覆盖安装到本机的应用位置（macOS 的
  `/Applications`、Windows 的 `%LOCALAPPDATA%\Programs`、Linux 的 `~/.local`）；
  它不改版本号，也不提交，步骤在 `.agents/skills/install/SKILL.md`。本机构建没有
  签名凭据，macOS 是 ad-hoc，也没有更新私钥（会提示 `Not signing an update`），
  属正常。
- 只想演练构建、不发布时，在 Actions 里手动运行 Release 工作流
  （`workflow_dispatch`）：它只构建并上传产物，不创建 Release。
- 应用内自动更新：`mygo.Use(native.Plugin)` 与菜单里的「检查更新…」；开发构建与
  包管理器安装的应用不检查，开发构建会说明原因。

## 提交

- 提交信息用英文祈使句、首字母大写、描述做了什么，例如
  `Add a Files tab with the work tree's tree and a viewer for any file`。
- 用户可见的功能改动同时更新 `CHANGELOG.md` 的「未发布」一节。

## 不要改动

- `github.com/egoist/mygo` 依赖（`go.mod` 的 `tool` 与 `require`、`go.sum`、
  各处 import、`.agents/skills/mygo-maintenance/`）：这是本项目的框架依赖，
  不是可改名或替换的东西。升级版本要单独一次提交，并跑完 `go build ./...`、
  `go test ./...`、`go tool mygo vet .`、`go tool mygo generate` 与
  `go tool mygo i18n check`；mygo 的版本要求会抬高 `go.mod` 的 `go` 指令
  （当前版本要求 Go 1.27.3 以上），CI 会按 `go-version-file: go.mod` 跟随。
- `internal/fileicon/LICENSE`、`internal/fileicon/data.go` 与
  `tools/genfileicons/main.go` 里的版权头：文件图标来自 @pierre/trees，版权归
  Pierre Computer Company（Apache-2.0），必须保留。
- 生成物不要手改：`locales/catalog_gen.go`（`go tool mygo generate`）、
  `internal/fileicon/data.go`（`go run ./tools/genfileicons`）、
  `internal/app/icon.png` 与 `icon/`（`go generate ./...`）。生成物都已提交，
  所以 `go build` 与 `go test` 不需要 CLI 或 Xcode。
