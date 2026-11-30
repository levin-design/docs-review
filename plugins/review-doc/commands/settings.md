---
description: Show or change review-doc settings (how long pages are kept, auto-open, tooltips, page types)
argument-hint: "[show | set <name> <value> | reset]"
---

Run the review-doc settings command and show the user what it prints.

1. The arguments are: `$ARGUMENTS`. If there are none, use `show`.
2. Run the plugin's Go binary, which lives next to the plugin root:

   ```bash
   "${CLAUDE_PLUGIN_ROOT}/bin/reviewdoc" settings <arguments>
   ```

   If the binary is missing, build it once:
   `cd "${CLAUDE_PLUGIN_ROOT}/go" && go build -o ../bin/reviewdoc ./cmd/reviewdoc`.

3. Show the output in a code block, unchanged. Exit code 2 means the name or value was
   not accepted: show the error line, then this table.

   | Name | Values | Default | What it does |
   |---|---|---|---|
   | `stale-hours` | 1 to 720 | 96 | Pages older than this many hours are deleted, and unsaved comments older than this are dropped |
   | `auto-open` | on, off | on | Opens each new page right after it is rendered |
   | `tooltips` | on, off | on | Shows the small labels that explain each button on a review page |
   | `md` | on, off | on | Markdown document pages |
   | `html` | on, off | on | HTML pages |
   | `plan` | on, off | on | Plan pages, rendered automatically when Claude writes a plan |
   | `choice` | on, off | on | Options and explainer screens |

4. Changes apply at once, with no restart. A page that is already open keeps working
   when its type is switched off; only new pages stop. The same settings are in every
   review page under ⚙ Settings.

Examples: `/review-doc:settings set stale-hours 48`, `/review-doc:settings set plan off`,
`/review-doc:settings reset`.
