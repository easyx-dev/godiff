---
name: install
description: 在本机构建生产版 Godiff，覆盖安装到本机的应用位置（macOS / Windows / Linux）。用户要求把当前工作树装到本机、覆盖本机已安装的 Godiff 时使用。
allowed-tools: Bash, Read, Grep, Glob
---

# 在本机构建并覆盖安装 Godiff

把当前工作树构建成本机的生产版 Godiff，覆盖本机已安装的那个，装完直接可用。它只
落在这台机器上：不提交、不打 tag、不推送任何东西，正式发版走 `/deploy`。

macOS、Windows、Linux 都支持，装的是本机平台。`go tool mygo build` 不带
`-platform` 就构建本机，各平台的产物与安装方式不同，按第 5、6 节里对应的那一段
做。任何一步失败就停下来修好，不要装一个半成品上去。

## 1. 确认起点

```sh
go env GOOS GOARCH          # darwin / windows / linux，下面按它选小节
git status --short          # 这次装进去的就是这些改动
jq -r .version version.json
```

再记下本机已装的版本，装完对比用；读不到就是首次安装：

```sh
# macOS
defaults read /Applications/Godiff.app/Contents/Info.plist CFBundleShortVersionString 2>/dev/null
# Linux
ls "$HOME/.local/godiff.app" 2>/dev/null
```

```powershell
# Windows
(Get-Item "$env:LOCALAPPDATA\Programs\Godiff\Godiff.exe" -ErrorAction SilentlyContinue).VersionInfo.FileVersion
```

这个命令不改版本号，所以装出来的应用仍然报 `version.json` 里的版本，只是带上了尚未
发布的改动。要一个真正的版本号，先走 `/deploy`；这一点要在报告里说清楚。

## 2. 退出正在运行的应用

覆盖一个正在运行的 Godiff 会留下坏状态，先让它退出。Godiff 只是审阅视图，重新
打开同一个仓库即可，不会丢数据，所以退不掉就直接强杀。按刚才的 `GOOS` 选一段：

```sh
# macOS：软退，退不掉再 pkill -x Godiff
osascript -e 'quit app "Godiff"' 2>/dev/null || true
# Linux
pkill -x godiff || true
```

```powershell
# Windows
taskkill /IM Godiff.exe /F 2>$null
```

确认进程没了再往下走。

## 3. 跑完整检查

需要 Bun 或 Node.js 22.6+：`mygo.config.ts` 由它求值，`mygo i18n check` 与
`mygo build` 都会用到。与 CI 一致，任何一条失败都先修好再继续，不要跳过，也不要
先装上去再说：

```sh
test -z "$(gofmt -l .)"
go build ./...
go vet ./...
go tool mygo vet .
go tool mygo i18n check
CGO_ENABLED=0 go test ./...
```

PowerShell 里没有 `VAR=x cmd` 这种前缀写法，最后一条写成
`$env:CGO_ENABLED=0; go test ./...`。改动涉及共享状态时再加 `-race`。

## 4. 生产构建

```sh
go tool mygo build
```

不带 `-platform` 就构建本机架构，产物在 `build/<goos>-<goarch>/`：

- macOS：`Godiff.app` 与磁盘映像，ad-hoc 签名由 mygo 自己完成，不要手动
  `codesign`。
- Windows：`Godiff.exe` 与 `Godiff Setup <版本> <arch>.exe`（NSIS；机器上没有
  NSIS 时 mygo 会自己下载）。
- Linux：`godiff`、`godiff-<版本>-linux-<arch>.tar.gz`、
  `godiff_<版本>_<arch>.deb` 与 `install.sh`。

本机构建没有 CI 的签名凭据：macOS 是 ad-hoc、Windows 不签名，配置里也没有更新
私钥，构建会提示 `Not signing an update`（没有更新清单与增量包），这些都属正常。
但构建里已经带上了更新源：官方发布更高版本后，这个本机构建也会提示更新，安装后
会覆盖本机的改动。测试时留意这一点。

`build/` 是产物目录，不要提交。

## 5. 覆盖安装

### macOS

```sh
app="build/darwin-$(go env GOARCH)/Godiff.app"
test -d "$app"
rm -rf /Applications/Godiff.app
ditto "$app" /Applications/Godiff.app
```

用 `ditto` 而不是 `cp -R`：它保留符号链接、资源派生与签名密封。`rm -rf` 之前确认
删的就是 `Godiff.app`。`/Applications` 对 admin 组可写，本机不需要 sudo。

### Windows

```powershell
$setup = Get-ChildItem "build\windows-$(go env GOARCH)\*Setup*.exe" | Select-Object -First 1
& $setup.FullName /S
```

`/S` 是静默安装：按用户装到 `%LOCALAPPDATA%\Programs\Godiff`，不需要管理员，同名
文件直接覆盖，所以这就是升级。静默安装不弹最后那一页，也就不会自动启动它，也
不建桌面快捷方式。

`go tool mygo build` 在 Windows 上缺 NSIS 时会自己下载；在别的平台上它只产出
`Godiff.exe`（`Skipping the Windows installer`），这时直接把
`build\windows-<arch>\` 里的文件拷过去：

```powershell
New-Item -ItemType Directory -Force "$env:LOCALAPPDATA\Programs\Godiff" | Out-Null
Copy-Item "build\windows-$(go env GOARCH)\*" "$env:LOCALAPPDATA\Programs\Godiff" -Recurse -Force
```

### Linux

```sh
version=$(jq -r .version version.json)
dir="build/linux-$(go env GOARCH)"
sh "$dir/install.sh" "$dir/godiff-$version-linux-$(go env GOARCH).tar.gz"
```

用普通用户跑，不要 `sudo`：`install.sh` 会拒绝 root。它把应用装进
`~/.local/godiff.app`，桌面入口写到 `~/.local/share/applications/godiff.desktop`，
不需要包管理器，也不需要密码；`install.sh` 与 `tar.gz` 是 `build/linux-<arch>/`
里并排的两个文件，`tar.gz` 里只有应用本身。

`mygo.config.ts` 配了 `linux.command: "godiff"`，所以 `install.sh` 会把
`godiff` 命令装进 `~/.local/bin`；`.deb` 装的是 `/usr/bin/godiff`。应用菜单里的
**Godiff → Install Command Line Tool…** 仍可用。

## 6. 验证

装完要真看一眼，不能只看退出码。

macOS：

```sh
defaults read /Applications/Godiff.app/Contents/Info.plist CFBundleShortVersionString
codesign -dv /Applications/Godiff.app 2>&1 | grep Signature    # 期望 adhoc
GODIFF_CAPTURE=/tmp/godiff-install.png /Applications/Godiff.app/Contents/MacOS/Godiff
```

读 `/tmp/godiff-install.png`，确认新版能启动、界面画得对。本地构建的文件不带
`com.apple.quarantine`，正常打开不会被 Gatekeeper 拦。

Windows 与 Linux 用装好的可执行文件确认版本与用法：

```powershell
# Windows
(Get-Item "$env:LOCALAPPDATA\Programs\Godiff\Godiff.exe").VersionInfo.FileVersion
& "$env:LOCALAPPDATA\Programs\Godiff\Godiff.exe" --help
```

```sh
# Linux
"$HOME/.local/godiff.app/godiff" --help
```

命令行工具不用重装：macOS 的 `godiff` 指向 `/Applications/Godiff.app`，其他平台
指向应用自己的可执行文件，覆盖后自然指向新版。macOS 上
`head -3 "$(command -v godiff)"` 确认一下即可，没有这个命令就提示用户用菜单
**Godiff → Install Command Line Tool…**，不要去改 PATH。

不要自动替用户打开应用抢焦点，把打开方式写进报告。

## 7. 报告

- 平台、旧版本 → 新版本（首次安装就写「首次安装 <版本>」），并说明这是
  `version.json` 的版本号加工作树里未发布的改动，正式版本号走 `/deploy`。
- 产物路径、安装位置、签名状态（macOS 是 ad-hoc）与验证结果。
- 怎么打开：macOS `open -a Godiff`，Windows 开始菜单里的 Godiff，Linux 应用
  菜单里的 Godiff。
- 提醒 `build/` 没有进版本库：`git status` 里应该只有这次的源码改动。

## 出问题怎么办

- 检查失败：修好再从头跑第 3 步，不要装一个检查不过的版本。
- 应用退不掉、或第 5 步装不进去：停下来报告，不要留下半个应用。
- macOS 覆盖后打不开：先在终端直接跑
  `/Applications/Godiff.app/Contents/MacOS/Godiff` 看报错；被 Gatekeeper 拦下时
  在「系统设置 → 隐私与安全性」里放行，或者重新 `go tool mygo build` 再装一次。
- Windows 的安装器没生成或跑不起来：`go tool mygo build` 会自己下载 NSIS，重跑
  一次；还不行就照第 5 节 Windows 那一段的拷贝方式装，或者直接跑那个 Setup exe
  交互安装。
- Linux 的 `install.sh` 报「root」或「installs on Linux」：用要使用的那个普通
  用户重跑，不要 sudo。
- 用户没有明确要求时，不要改版本号、提交、打 tag 或推送。
