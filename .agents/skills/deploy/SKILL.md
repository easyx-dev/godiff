---
name: deploy
description: 发一版 Godiff：完善未提交的改动与更新日志、提升版本号、提交、打 tag 并推送，由 tag 触发 CI 构建各平台安装包并发布 Release。用户要求给 Godiff 发版、发布新版本时使用。
argument-hint: "[<version>] 例如 0.2.0，省略时按语义化版本推断并让你确认"
allowed-tools: Bash, Read, Edit, Write, Grep, Glob, AskUserQuestion
---

# 给 Godiff 发版

为 Godiff 发一个新版本。tag 是本项目唯一的发布入口：推上去的 tag 会触发
`.github/workflows/release.yml`，在 macOS、Windows、Linux 上构建安装包，并把
`CHANGELOG.md` 里这一版的段落原样作为 Release 正文发布出去。

按下面的顺序做完，不要跳过检查，也不要留半成品改动。

## 1. 确认起点

```sh
git fetch origin
git status --short
git branch --show-current          # 必须是 main
git log --oneline HEAD..origin/main   # 必须为空：本地不能落后于远端
```

`main` 之外的分支、落后于 `origin/main`、或者 `gh auth status` 不通过（发
Release 要 `gh` 已登录），先停下来告诉用户。

## 2. 定版本号

- 调用时给了版本号就用它，先确认它形如 `X.Y.Z`，并且大于 `version.json` 里
  当前的版本。
- 没给：看「未发布」一节，有新增或变更就递增 minor，只有修复就递增 patch。
  用 AskUserQuestion 让用户确认推断出来的版本号，不要自己拍板。
- 本地或远端已经有 `v<version>` 这个 tag 就停下：发布过的版本号不重发。

## 3. 提升版本号

两处必须一致，改完确认没有第三处：

- `version.json` 的 `version`
- `internal/app/appicon.go` 里 `version = "..."` 的兜底值

## 4. 完善 `CHANGELOG.md`

- 在「未发布」标题处就地把它改成 `## [<version>]`，内容不动；标题格式跟文件里
  已有的 `## [0.1.0]` 一致，不加日期。
- 在它上面新开一个空的「未发布」，只保留 `## [未发布]` 标题，不留空的分类标题。
- 底部按现有格式补链接引用：本次用
  `[<version>]: https://github.com/easyx-dev/godiff/compare/v<上一版本>...v<version>`，
  并把 `[未发布]` 的比较起点改成 `v<version>`。

这一节会原样成为 GitHub Release 的正文，所以：

- 只写用户能感知的变化，一句一件事，简洁准确，不说废话、不写自我评价。
- 能脱离链接独立读懂：不出现「上面那个 PR」「见下」这类指代。
- 沿用现有的中文措辞与约 60 列换行；分类只用文件里已有的
  `### 新增` / `### 变更` / `### 修复` / `### 移除`，不要新造分类。
- 如果这一版只是基础设施改动、用户毫无感知，就如实写一句它带来了什么
  （例如发布开始提供哪些平台的安装包），不要硬凑。
- 「未发布」是空的就先补写这一版的内容，不能发一个空正文的 Release（工作流会
  因此失败）。

## 5. 跑完整检查

需要 Bun 或 Node.js 22.6+（`mygo.config.ts` 由它求值），否则 `mygo build`、
`mygo generate` 与 `mygo i18n check` 都会失败。发版还需要更新签名私钥已经在仓库
secret 里，否则 tag 的检查会失败：

```sh
gh secret list | grep -q '^MYGO_UPDATER_PRIVATE_KEY'
```

任何一条检查失败都先修好再继续，不要往下走：

```sh
test -z "$(gofmt -l .)"
go build ./...
go vet ./...
go tool mygo vet .
go tool mygo i18n check
CGO_ENABLED=0 go test ./...
go tool mygo build        # 本机平台的打包冒烟测试：图标、资源、.app 与磁盘映像
```

`go test` 在 macOS 上跑；改动涉及共享状态时再加 `-race`。本机构建没有签名凭据，
macOS 是 ad-hoc，也没有更新私钥（会提示 `Not signing an update`），属正常。

## 6. 提交

先逐条看 `git status` 与 `git diff`，把属于本次发布的改动都改到能交付：测试
通过、注释齐全、用户可见的改动在更新日志里有对应条目。属于草稿或临时文件的
不要提交，`build/` 之类的产物也不要带进去。

提交信息用英文祈使句、首字母大写，描述做了什么；发版准备的这次提交用
`Release <version>`。一次提交能说清就一次提交，说不清就按改动分几次。

## 7. 打 tag 并推送

```sh
git tag -a v<version> -m "Release <version>"
git push origin main
git push origin v<version>
```

tag 要打在包含版本号与更新日志的那次提交上。

## 8. 报告

给用户 `gh run list --workflow release.yml --limit 1` 里那条运行的链接（找不到
就用 `gh run list --limit 1`；需要时用 `gh run watch` 盯着），说明它会先建 draft
Release，再构建 macOS 通用包、Windows 与 Linux 的 amd64 / arm64 安装包；tag 运行时
各平台用 `-upload` 把安装包连同签名的更新清单与增量包直接传进 draft，全部通过后
工作流自动发布 Release。签名与公证取决于证书 secrets，缺失时会跳过。

## 出问题怎么办

- 推送之前任何一步失败：把本地 tag 删掉（`git tag -d v<version>`），修好重来。
- 推送之后 CI 失败：**不要**移动或强推已经推上去的 tag。修好问题后发下一个
  patch 版本；确实要重发同一个版本号，先拿到用户的明确同意，再
  `git push origin :refs/tags/v<version>` 删掉远端 tag 重来。
- 任何时候都不要 `git push --force`，也不要移动已推送的 tag。
