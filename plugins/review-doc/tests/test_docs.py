# -*- coding: utf-8 -*-
"""The public documentation says what the plugin really does, in the spec's order."""
import io
import os
import re

from harness import test, HERE

import settings

REPO = os.path.dirname(os.path.dirname(os.path.dirname(HERE)))
SECTIONS = ["What it does", "Install", "First use", "Markdown review and Mermaid",
            "Plan review", "HTML review", "Settings", "Advanced: choice screens",
            "Troubleshooting", "Development and manual install", "License and credit"]
SHOTS = ["page", "comment", "edit", "settings", "reload", "plan", "html", "choice"]


def read(*parts):
    with io.open(os.path.join(REPO, *parts), encoding="utf-8") as fh:
        return fh.read()


@test
def test_readme_follows_the_spec_order():
    heads = re.findall(r"^## (.+)$", read("README.md"), re.M)
    assert heads == SECTIONS, heads


@test
def test_readme_names_the_real_commands_and_settings():
    text = read("README.md")
    for needle in ("/plugin marketplace add", "levin-design/docs-review",
                   "/plugin install review-doc@levin-design-docs-review", "/reload-plugins",
                   "/vet notes.md", "/review-doc:vet", "/review-doc:settings", "install.sh",
                   "127.0.0.1", "7777", "TERM_PROGRAM", "server.log"):
        assert needle in text, needle
    for name in settings.CLI_NAMES:
        assert "`%s`" % name in text, name
    assert "—" not in text, "no em dashes"


@test
def test_screenshots_exist_and_the_readme_shows_them():
    text = read("README.md")
    linked = re.findall(r"\]\((docs/screenshots/[^)]+)\)", text)
    for rel in linked:
        assert os.path.isfile(os.path.join(REPO, rel)), rel
    for name in SHOTS:
        path = os.path.join(REPO, "docs", "screenshots", name + ".png")
        with open(path, "rb") as fh:
            assert fh.read(8) == b"\x89PNG\r\n\x1a\n", name
        assert "docs/screenshots/%s.png" % name in linked, name


@test
def test_contributing_and_issue_templates():
    c = read("CONTRIBUTING.md")
    for needle in ("python plugins/review-doc/tests/run.py", "Python 3.10", "node", "bash",
                   "CHANGELOG.md", "[Unreleased]", "docs/screenshots/make.py"):
        assert needle in c, needle
    for name in ("bug_report.md", "feature_request.md"):
        t = read(".github", "ISSUE_TEMPLATE", name)
        assert t.startswith("---\nname: "), name
    bug = read(".github", "ISSUE_TEMPLATE", "bug_report.md")
    for needle in ("Operating system", "Python version", "review-doc version", "server.log"):
        assert needle in bug, needle


@test
def test_adr_index_lists_0020():
    index = read("docs", "adr", "README.md")
    assert "[0020](0020-html-review-ships-proofreading-first.md)" in index
    adr = read("docs", "adr", "0020-html-review-ships-proofreading-first.md")
    for head in ("## Context", "## Decision", "## Consequences", "## Alternatives"):
        assert head in adr, head
    assert "1.3" in adr and "—" not in adr


@test
def test_readme_covers_html_review():
    text = read("README.md")
    for needle in ("/vet page.html", "127.0.0.1:8000", "not supported yet", "folder of its own"):
        assert needle in text, needle


@test
def test_readme_links_to_the_chinese_version():
    english = read("README.md")
    chinese = read("README.zh-CN.md")
    assert "[简体中文](README.zh-CN.md)" in english
    assert "[English](README.md)" in chinese
    for heading in ("## 安装", "## Markdown 评审与 Mermaid", "## 故障排查", "## 开发与手动安装"):
        assert heading in chinese, heading
    for rel in re.findall(r"\]\((docs/screenshots/[^)]+)\)", chinese):
        assert os.path.isfile(os.path.join(REPO, rel)), rel
