# 更新日志

本项目的所有重要改动都记录在这里，格式遵循
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/)，版本号遵循
[语义化版本](https://semver.org/spec/v2.0.0.html)。

## [未发布]

### 新增

- 文件树（Changes 与 Files 标签页）的文件与目录可以右键复制相对路径或绝对路径；
  diff 中某一行的右键菜单可以连同行号复制路径（`path:line`）。

## [0.2.0]

### 新增

- 自动重新载入：监听工作树，写入稳定后重新载入审阅，并保持正在阅读的文件与行
  不动；工具栏的刷新按钮与 <kbd>⌘R</kbd> 用于手动刷新。
- Git 子模块：有改动的子模块会在卡片头部、文件树的行以及提交的文件列表里带上
  **Submodule** 标签，它自己的改动文件在文件树下嵌套显示，在审阅区带 diff 显示，
  从子模块的仓库读取；提交时作为 gitlink 提交。
- 界面的字体与字号成为独立设置（`uiFontFamily` 与 `uiFontSize`），应用绘制的
  一切除代码外都跟随它们。
- **Files** 标签页（<kbd>⌘3</kbd>）：工作树的文件树，被忽略的文件也列出并置灰，
  改动的文件按审阅时的样子标记，目录在展开时读取，任意文件都能打开查看。
  Markdown 会渲染，HTML 与 SVG 在系统 web view 里连同自带 CSS 和图片一起预览，
  图片按图片显示，其余文件以只读代码编辑器打开，带行号、自动换行、查找与应用
  自身的语法配色。Markdown、HTML 与 SVG 都可以在预览与源码之间切换。原先的
  Files 标签页现在是 **Changes** 标签页（<kbd>⌘1</kbd>）。文件过滤
  （<kbd>⌘P</kbd>）在 git 已知的文件里查找，因此被忽略的文件靠浏览到达，匹配数
  最多显示 2000。目录在展开时于后台读取，查看器显示的文件随工作树变化重新读取，
  没变化时保持原有位置。

### 变更

- 在 diff 中查找移入工具栏刷新按钮旁边；改动不再需要在横幅里等待刷新。
- 设置窗口改为表单，设置按外观、Diff 与字体分组：标签与控件对齐、控件等宽、
  动作按钮独占底部。数字是带步进器的输入框（与 AppKit 的样式一致），取代控件
  自带的一对 − 与 + 按钮；无论字号多大，窗口都保持动作按钮可见。
- 代码按 `cmd/godiff` 与 `internal/…` 划分：应用与其视图在 `internal/app`，
  设置与记忆的状态在 `internal/config`，安装的命令在 `internal/cli`，编辑器
  启动在 `internal/editor`，仓库、补丁、高亮、文件图标与进程等包不变。
- 发布开始提供安装包：打 tag 时在 macOS、Windows 与 Linux 上构建 x86-64 与
  ARM64 的安装包并发布 Release。

## [0.1.0]

### 新增

- 一个原生、极简、纯本地的 Git 差异查看器，用于审阅改动并把它们提交上去：对照
  `HEAD` 的已暂存、未暂存与未跟踪文件，分栏与统一两种 diff 布局并带语法高亮与
  词级高亮，已读标记，History，图片预览，带改动计数的文件树，文件图标，在 diff
  中查找，文件过滤与命令栏。

[未发布]: https://github.com/easyx-dev/godiff/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/easyx-dev/godiff/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/easyx-dev/godiff/releases/tag/v0.1.0
