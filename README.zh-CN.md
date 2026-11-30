# review-doc

[English](README.md) | **简体中文**

在浏览器或 VS Code 中评审 Markdown 文档、Claude 计划和本地 HTML 页面，而不必只在终端里阅读。
你可以评论任意段落、直接改写文本、批准或拒绝各个部分，再将整理好的反馈一次性粘贴回 Claude。

本仓库包含两个 Claude Code 插件：

| 插件 | 功能 |
|---|---|
| [`review-doc`](plugins/review-doc) | 通过评论、改写和批准操作评审 Markdown、计划及本地 HTML 页面 |
| [`context-warning`](plugins/context-warning/README.md) | 在会话上下文窗口逐渐占满时显示分级颜色警告 |

![Markdown 文档评审页面](docs/screenshots/page.png)

## 功能介绍

当 Claude 编写计划，或你要求它评审文档、HTML 页面时，`review-doc` 会在本机生成评审页面并提供链接。你可以在页面上：

- 选中任意段落并留下评论；

  ![针对所选段落的评论](docs/screenshots/comment.png)

- 切换到 **Edit text**，直接改写文本，页面会显示修改内容；

  ![以变更形式显示的改写](docs/screenshots/edit.png)

- 通过目录栏浏览长文档或计划；窄屏下目录会变为抽屉，并随阅读位置标记当前章节；
- 批准或拒绝每个章节或步骤；
- 使用 **Approve**、**Decline** 或 **Request changes** 完成评审。页面会复制完整反馈，你只需将其粘贴回 Claude。

所有评审数据都保存在本机。页面通过 `127.0.0.1` 提供，并会在 96 小时后删除，保留时间可以修改。

## 安装

你需要 Claude Code、Bash、`curl` 和 `tar`。使用 `review-doc` 不需要安装 Go、Git 或 Python。
在 Windows 上，请通过 Git Bash 运行安装器。

```bash
curl -fsSL https://raw.githubusercontent.com/levin-design/docs-review/main/plugins/review-doc/install.sh | bash
```

安装器会下载与系统匹配的 Release 二进制及所需页面资源，并输出一条包含本机绝对路径的
`/plugin marketplace add ...` 命令。在 Claude Code 中运行该命令，然后执行：

```text
/plugin install review-doc@levin-design-docs-review
/reload-plugins
```

已经运行的会话需要重新加载插件，才能识别新安装的插件。

安装器支持三个环境变量：

| 变量 | 默认值 | 用途 |
|---|---|---|
| `REVIEW_DOC_VERSION` | `latest` | 要安装的 Release，支持 `1.3.0` 或 `v1.3.0` 格式 |
| `REVIEW_DOC_INSTALL_DIR` | `${XDG_DATA_HOME:-$HOME/.local/share}/docs-review` | 插件资源和 Release 源文件的安装位置 |
| `REVIEW_DOC_BIN_DIR` | `$HOME/.local/bin` | `reviewdoc` 命令符号链接或启动器的位置 |

例如，安装指定版本：

```bash
curl -fsSL https://raw.githubusercontent.com/levin-design/docs-review/main/plugins/review-doc/install.sh | REVIEW_DOC_VERSION=1.3.0 bash
```

需要升级时，重新运行同一个安装器即可。安装器会替换程序和资源，同时保留
`~/.review-doc/config.json` 中的设置。

**VS Code 用户可选功能：**首次在 VS Code 终端中生成页面时，Claude 会询问是否希望页面在
VS Code 内置浏览器中打开。同意后，它会从本仓库的 Release 安装一个小型扩展；拒绝后，页面会在普通浏览器中打开。

## 首次使用

让 Claude 评审一个 Markdown 文档：

```text
/vet notes.md
```

或评审一个 HTML 页面：

```text
/vet page.html
```

也可以直接说“在浏览器中评审 notes.md”。通常只需输入 `/vet`，插件会根据文件类型加载相应能力。
如果另一个技能也叫 `vet`，请使用完整名称 `/review-doc:vet`。页面会自动打开，Claude 也会提供链接。
完成评论、改写、批准或拒绝后，点击页面底部的结论按钮，再把复制好的反馈粘贴回 Claude。

## Markdown 评审与 Mermaid

Markdown 评审支持 `.md` 和 `.markdown` 文件，包括表格和围栏代码块。在文档和计划中，
标记为 `mermaid` 的代码块会渲染为图形：

```mermaid
flowchart LR
    Draft --> Review
    Review -->|Request changes| Draft
    Review -->|Approve| Done
```

Mermaid 运行时已内置并通过本地服务加载，图形渲染不依赖 CDN。如果图形语法无效或本地服务不可用，
页面会保留 Mermaid 源码，其余评审内容仍可正常使用。

## 计划评审

你无需进行额外操作。只要 Claude 将计划写入 `.claude/plans/` 目录，例如在计划模式下，
插件就会自动生成页面，并由 Claude 提供链接。拒绝某个步骤表示“不采用这一步”；
点击 **Request changes** 会让 Claude 返回并修改计划。

![包含一个已批准任务的计划页面](docs/screenshots/plan.png)

如果页面打开期间 Markdown 源文件发生变化，页面会检测到变化并提示重新加载：

![源文件变化后提示重新加载的页面](docs/screenshots/reload.png)

## HTML 评审

`/vet page.html` 会在评审页面中显示原页面，并保留其样式、脚本、图片和字体。页头提供三种模式：

- **Use：**正常使用页面，包括链接和按钮；
- **Comment：**选中页面中的任意文本并留下评论；
- **Edit text：**直接改写文本，页面会用下划线标出修改内容。

![包含评论和改写的 HTML 页面](docs/screenshots/html.png)

完成后点击 **Approve** 或 **Request changes**，再将反馈粘贴给 Claude。Claude 会把反馈应用到页面源代码。
如果页面由脚本或模板生成，Claude 会修改脚本输入并重新构建，而不是直接编辑生成结果。
执行 **Request changes** 后，页面会自动重新加载并保留上一轮评论；无法继续对应到新内容的项目会列在页头下方。

如果正在通过本地静态服务器查看页面，可以把当前地址交给 Claude：

```text
/vet http://127.0.0.1:8000/page.html
```

Claude 会找到地址背后的文件，说明找到的是哪个文件，并评审该文件。仅支持本机地址，
以及从目录提供静态文件的服务器。动态构建页面的开发服务器暂不支持；请先构建或保存页面，再评审生成的文件。

页面会从其所在目录提供，因此相邻的样式表、图片等资源也能加载。出于安全考虑，页面必须位于独立目录中；
直接位于用户主目录或磁盘根目录的页面会被拒绝。

## 设置

打开任意页面底部的 **Settings**：

![设置面板](docs/screenshots/settings.png)

或者使用终端命令：

```text
/review-doc:settings
/review-doc:settings set stale-hours 48
/review-doc:settings set auto-open off
/review-doc:settings reset
```

| 名称 | 可选值 | 默认值 | 作用 |
|---|---|---|---|
| `stale-hours` | 1 到 720 | 96 | 删除超过指定小时数的页面，并清理同样过期的未保存评论 |
| `auto-open` | on、off | on | 生成新页面后立即打开 |
| `tooltips` | on、off | on | 显示评审页面按钮的说明标签 |
| `md` | on、off | on | Markdown 文档页面 |
| `html` | on、off | on | HTML 页面 |
| `plan` | on、off | on | Claude 编写计划时自动生成计划页面 |
| `choice` | on、off | on | 选项对比页，见下文 |

设置保存在 `~/.review-doc/config.json`。

## 高级：选项对比页

当 Claude 需要你从多个选项中做选择，而这些选项更适合通过视觉比较来判断时，可以让它生成选项对比页。
每个选项会显示为一张卡片；选择一项、添加备注，再将结果粘贴回 Claude。

![已选择一个选项的对比页面](docs/screenshots/choice.png)

## 故障排查

- **每次编辑文件都出现 hook 错误。**可能是 `reviewdoc` 二进制缺失。请重新运行安装器；
  如果使用源码检出，则在 `plugins/review-doc` 中运行 `make build`。
- **安装后没有生成页面。**输入 `/reload-plugins` 或重启 Claude Code。
- **链接以 `file://` 开头。**7777 到 7787 的端口均被占用，因此无法启动本地服务器。
  页面仍然可以使用，但此时需通过 `/review-doc:settings` 修改设置；At a glance 中的草稿编号依赖服务器，因此会保持为 Draft 1。
- **页面提示已过期。**页面按 `stale-hours` 设置保留。让 Claude 重新评审该文件即可生成新页面。
- **使用其他编辑器时页面仍在 VS Code 中打开。**Cursor 等编辑器会设置 `TERM_PROGRAM=vscode`。
  可以关闭 `auto-open`，或拒绝安装 VS Code 扩展。
- **在 Claude 桌面应用中没有打开浏览器窗口。**这是预期行为：Claude 会在应用内置浏览器窗格中打开页面。
  它提供的 URL 和文件路径仍可在其他浏览器中使用。
- **HTML 页面因所在目录而被拒绝。**HTML 评审会向评审框架共享页面所在的整个目录，
  因此不会打开直接位于用户主目录或磁盘根目录的页面。请将页面移动到独立目录。
- **地址被拒绝。**插件只会访问本机地址并定位其背后的文件。动态构建页面的开发服务器暂不支持；
  请先构建或保存页面，再评审生成的文件。
- **其他问题。**服务器日志写入 `~/.review-doc/server.log`。提交问题报告时，请附上日志末尾内容。

## 开发与手动安装

从源码进行开发时需要安装 Go：

```bash
git clone https://github.com/levin-design/docs-review.git
make -C docs-review/plugins/review-doc build
```

然后将源码目录添加为本地插件市场：

```text
/plugin marketplace add ./docs-review
/plugin install review-doc@levin-design-docs-review
/reload-plugins
```

运行 Go 测试，或构建全部六个平台的 Release 二进制：

```bash
make -C docs-review/plugins/review-doc test
make -C docs-review/plugins/review-doc dist
```

交叉编译产物写入 `plugins/review-doc/dist`。也可以直接从
[最新 Release](https://github.com/levin-design/docs-review/releases/latest) 下载 macOS、Linux 和 Windows
在 amd64、arm64 架构上的预编译二进制。

如需手动安装 VS Code 扩展，请从同一个 Release 下载 `review-doc-opener.vsix`，然后运行
`code --install-extension review-doc-opener.vsix`。

## 许可证与致谢

采用 MIT 许可证，详见 [LICENSE](LICENSE)。由 [Filip Muszynski](https://github.com/filmuszynski) 创建。
`plugins/review-doc/presenter/vendor/markdown/LICENSE.md` 中保留了随附 Python-Markdown 的许可证。
