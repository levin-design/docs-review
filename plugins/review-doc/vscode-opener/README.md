# review-doc opener

Opens review-doc pages in VS Code's built-in browser instead of the system browser.
Part of the [review-doc](https://github.com/levin-design/docs-review) plugin for Claude Code.

It only opens review pages served on this machine
(`http://127.0.0.1:<port>/review/<name>.html` or the same on `localhost`) and ignores
every other link.
