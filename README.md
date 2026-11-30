# review-doc

**English** | [简体中文](README.zh-CN.md)

Review Markdown documents, Claude's plans and local HTML pages in your browser or directly in VS Code instead of the terminal.
Comment on any passage, rewrite text in place, approve or decline sections, then paste
one block back to Claude.

This repository contains two Claude Code plugins:

| Plugin | What it does |
|---|---|
| [`review-doc`](plugins/review-doc) | Review Markdown, plans and local HTML pages with comments, rewrites and approvals |
| [`context-warning`](plugins/context-warning/README.md) | Show coloured warnings as the session's context window fills up |

![A review page for a Markdown document](docs/screenshots/page.png)

## What it does

When Claude writes a plan, or when you ask it to review a document or an HTML page,
`review-doc` turns it into a review page on your own machine and hands you the link. On that page you
can:

- select any passage and leave a comment;

  ![A comment on a selected passage](docs/screenshots/comment.png)

- switch to Edit text and rewrite text in place; the page shows what changed;

  ![A rewrite shown as a change](docs/screenshots/edit.png)

- jump through a long document or plan from a contents rail, which becomes a drawer
  on a narrow screen;
- approve or decline each section or step;
- finish with Approve, Decline or Request changes. That copies your whole answer, and
  you paste it into Claude.

Nothing leaves your computer. The pages are served from `127.0.0.1` and deleted after
96 hours (you can change that).

## Install

You need Claude Code, Bash, `curl` and `tar`. No Go, Git or Python is required for
review-doc. On Windows, run the installer from Git Bash.

```
curl -fsSL https://raw.githubusercontent.com/levin-design/docs-review/main/plugins/review-doc/install.sh | bash
```

The installer downloads the matching release binary and the page resources it needs.
It prints a `/plugin marketplace add ...` command containing the correct absolute path
for your machine. Run that command in Claude Code, then:

```
/plugin install review-doc@levin-design-docs-review
/reload-plugins
```

A running session does not see a newly installed plugin until you reload it.

The installer supports three environment variables:

| Variable | Default | Purpose |
|---|---|---|
| `REVIEW_DOC_VERSION` | `latest` | Release to install; both `1.3.0` and `v1.3.0` are accepted |
| `REVIEW_DOC_INSTALL_DIR` | `${XDG_DATA_HOME:-$HOME/.local/share}/docs-review` | Plugin resources and release source files |
| `REVIEW_DOC_BIN_DIR` | `$HOME/.local/bin` | The `reviewdoc` command symlink or launcher |

For example, install a specific release with:

```
curl -fsSL https://raw.githubusercontent.com/levin-design/docs-review/main/plugins/review-doc/install.sh | REVIEW_DOC_VERSION=1.3.0 bash
```

To upgrade, run the installer again. It replaces the installed program and resources
while preserving your settings in `~/.review-doc/config.json`.

**Optional, for VS Code users:** the first time a page is made inside a VS Code
terminal, Claude asks once whether pages should open in VS Code's built-in browser.
Say yes and it installs a small extension from this repository's release. Say no and
pages open in your normal browser.

## First use

Ask Claude to review a document:

```
/vet notes.md
```

or an HTML page:

```
/vet page.html
```

or just say "let me review notes.md in the browser". `/vet` is the one command to type;
the plugin loads the right part for the file on its own. If another skill is also called
`vet`, use the full name, `/review-doc:vet`. The page opens on its own and
Claude also gives you the link. Comment, rewrite, approve or decline, then press one of
the buttons at the bottom and paste what it copied into Claude.

## Markdown review and Mermaid

Markdown review accepts `.md` and `.markdown` files, including tables and fenced code
blocks. In documents and plans, fenced `mermaid` blocks render as diagrams:

```mermaid
flowchart LR
    Draft --> Review
    Review -->|Request changes| Draft
    Review -->|Approve| Done
```

The Mermaid runtime is bundled and served locally, so diagrams do not depend on a CDN.
If a diagram is invalid or the local server is unavailable, its source stays visible
and the rest of the review page remains usable.

## Plan review

You do not need to do anything. Whenever Claude writes a plan into a `.claude/plans/`
folder (in plan mode, for example), the page is made automatically and Claude gives
you the link. Decline a step to say "not this one"; Request changes sends Claude back
to revise the plan.

![A plan page with one task approved](docs/screenshots/plan.png)

If the Markdown changes while its page is open, the page notices and offers to reload:

![The page offering to reload after its source changed](docs/screenshots/reload.png)

## HTML review

`/vet page.html` shows the page itself, with its own styles, scripts, images and
fonts, inside the review page. Three modes sit in the header:

- **Use:** the page works as usual, links and buttons included;
- **Comment:** select any text on the page and leave a comment;
- **Edit text:** rewrite text in place; the page underlines what changed.

![An HTML page with a comment and a rewrite](docs/screenshots/html.png)

Finish with Approve or Request changes and paste the answer into Claude. Claude applies
it to the page's source. If the page is built by a script or a template, Claude changes
the script's input and builds the page again, rather than editing the output. After a
Request changes the page reloads itself, keeps the earlier round's comments, and lists
anything it can no longer show in a strip under the header.

Looking at the page through a small local server? Give Claude the address you see:

```
/vet http://127.0.0.1:8000/page.html
```

Claude finds the file behind it, tells you which one, and reviews that file. Only
addresses on your own machine work, and only for servers that serve files from a
folder. Dev servers that build pages dynamically are not supported yet; build or save
the page and review the resulting file.

The page is served from its own folder, so its neighbours (stylesheets, images) load
too. For that reason a page needs a folder of its own: one that sits directly in your
home folder or at the top of a drive is refused.

## Settings

Open ⚙ Settings at the bottom of any page:

![The settings panel](docs/screenshots/settings.png)

or use the terminal command:

```
/review-doc:settings
/review-doc:settings set stale-hours 48
/review-doc:settings set auto-open off
/review-doc:settings reset
```

| Name | Values | Default | What it does |
|---|---|---|---|
| `stale-hours` | 1 to 720 | 96 | Pages older than this many hours are deleted, and unsaved comments older than this are dropped |
| `auto-open` | on, off | on | Opens each new page right after it is made |
| `tooltips` | on, off | on | Shows the small labels that explain each button on a review page |
| `md` | on, off | on | Markdown document pages |
| `html` | on, off | on | HTML pages |
| `plan` | on, off | on | Plan pages, made automatically when Claude writes a plan |
| `choice` | on, off | on | Choice screens (see below) |

Settings live in `~/.review-doc/config.json`.

## Advanced: choice screens

When Claude needs you to pick between options that are easier to judge by looking,
ask it to show them as a choice screen. Each option becomes a card; pick one, add a
note, and paste the answer back.

![A choice screen with one option picked](docs/screenshots/choice.png)

## Troubleshooting

- **Every file edit shows a hook error.** The `reviewdoc` binary may be missing.
  Re-run the installer, or run `make build` in `plugins/review-doc` for a source checkout.
- **No page after installing.** Type `/reload-plugins` or restart Claude Code.
- **The link starts with `file://`.** All ports from 7777 to 7787 are taken, so no
  local server could start. The page still works; settings are then changed with
  `/review-doc:settings`. The draft number in At a glance needs the server, so such a page stays at Draft 1.
- **A page says it has expired.** Pages are kept for `stale-hours`. Ask Claude to
  review the file again to make a new one.
- **Pages open in VS Code although you use another editor.** Cursor and some other
  editors set `TERM_PROGRAM=vscode`. Turn `auto-open` off, or decline the extension.
- **In the Claude desktop app, no browser window opens.** That is on purpose: Claude
  opens the page in the app's own browser pane instead. Both lines it hands over still
  open the page anywhere else.
- **An HTML page is refused because of its folder.** HTML review shares the page's
  whole folder with the frame that shows it, so a page directly in your home folder or
  at the top of a drive is not opened. Move it into a folder of its own.
- **An address is refused.** Only addresses on your own machine are followed, to the
  file behind them. Dev servers that build pages dynamically are not supported yet;
  build or save the page and review the resulting file.
- **Something else.** The server writes to `~/.review-doc/server.log`. Please attach
  its last lines to a bug report.

## Development and manual install

For development from a source checkout, Go is required:

```
git clone https://github.com/levin-design/docs-review.git
make -C docs-review/plugins/review-doc build
```

Then add the clone as a local marketplace:

```
/plugin marketplace add ./docs-review
/plugin install review-doc@levin-design-docs-review
/reload-plugins
```

Run the Go tests or build all six release binaries with:

```
make -C docs-review/plugins/review-doc test
make -C docs-review/plugins/review-doc dist
```

The cross-compiled binaries are written to `plugins/review-doc/dist`. Prebuilt binaries
for macOS, Linux and Windows on amd64 and arm64 are also available from the
[latest release](https://github.com/levin-design/docs-review/releases/latest).

To install the VS Code extension by hand, download `review-doc-opener.vsix` from the
same release and run `code --install-extension review-doc-opener.vsix`.

## License and credit

MIT, see [LICENSE](LICENSE). Made by [Filip Muszynski](https://github.com/filmuszynski).
Python-Markdown is bundled under its own license in
`plugins/review-doc/presenter/vendor/markdown/LICENSE.md`.
