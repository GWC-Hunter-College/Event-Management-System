#!/usr/bin/env python3
"""Checks the backend docs. Run it from anywhere: python3 .github/scripts/check_docs.py

- Every relative link and #anchor in the Markdown under api/ and database/ resolves.
- database/docs/schema.dbml has the same tables and columns as the baseline schema.
"""

import re
import sys
from pathlib import Path
from urllib.parse import unquote

ROOT = Path(__file__).resolve().parents[2]
DOCS = ("api", "database")
SCHEMA = "database/migrations/schema/2026_09_29_baseline_up.sql"
DBML = "database/docs/schema.dbml"

FENCE = re.compile(r"^ {0,3}(```|~~~).*?^ {0,3}\1[^\n]*$", re.M | re.S)
CODE = re.compile(r"(`+)(?!`).+?(?<!`)\1(?!`)")
LINK = re.compile(r"""\]\(\s*<?([^)\s>]+)>?(?:\s+["'][^)]*)?\)|^ {0,3}\[[^\]]+\]:\s*(\S+)|(?:href|src)="([^"]+)\"""", re.M)


def blank(match):
    """Removes a match but keeps its line breaks, so line numbers still count."""
    return "\n" * match.group().count("\n")


def anchors(markdown):
    """The anchors GitHub gives a file's headings, plus any explicit HTML ids."""
    text = FENCE.sub(blank, markdown)
    found = set(re.findall(r'<\w+ (?:id|name)="([^"]+)"', text))
    seen = {}
    for heading in re.findall(r"^ {0,3}#{1,6}[ \t]+(.*?)[ \t]*#*$", text, re.M):
        heading = re.sub(r"!?\[([^\]]*)\]\([^)]*\)", r"\1", heading)
        heading = re.sub(r"<[^>]+>", "", heading)
        slug = re.sub(r"[^\w\- ]", "", heading.lower()).replace(" ", "-")
        count = seen.get(slug, 0)
        seen[slug] = count + 1
        found.add(f"{slug}-{count}" if count else slug)
    return found


def links(markdown):
    """Each link target with its line number, ignoring code."""
    text = CODE.sub(blank, FENCE.sub(blank, markdown))
    for match in LINK.finditer(text):
        yield text.count("\n", 0, match.start()) + 1, next(filter(None, match.groups()))


def check_links(root, folders):
    problems = []
    for path in sorted(p for folder in folders for p in (root / folder).rglob("*.md")):
        for line, link in links(path.read_text(encoding="utf-8")):
            if re.match(r"[a-z][a-z0-9+.-]*:|//", link, re.I):
                continue
            where = f"{path.relative_to(root)}:{line}"
            target, _, anchor = unquote(link).partition("#")
            file = (path.parent / target).resolve() if target else path
            if not file.is_relative_to(root) or not file.exists():
                problems.append(f"{where}: {link}: no such file")
            elif anchor and file.suffix == ".md" and anchor not in anchors(file.read_text(encoding="utf-8")):
                problems.append(f"{where}: {link}: no such heading")
    return problems


def sql_columns(sql):
    return {
        (table, column)
        for table, body in re.findall(r"^CREATE TABLE `(\w+)` \(\n(.*?)^\)", sql, re.M | re.S)
        for column in re.findall(r"^\s+`(\w+)` ", body, re.M)
    }


def dbml_columns(dbml):
    columns = set()
    for table, body in re.findall(r"^Table (\w+) \{\n(.*?)^\}", dbml, re.M | re.S):
        body = re.sub(r"^  indexes \{.*?^  \}", "", body, flags=re.M | re.S)
        columns |= {(table, column) for column in re.findall(r"^  (\w+) ", body, re.M)}
    return columns


def check_schema(sql, dbml):
    ours, theirs = sql_columns(sql), dbml_columns(dbml)
    if not ours:
        return [f"{SCHEMA}: found no tables"]
    return [f"{DBML}: {t}.{c} is in the baseline schema but not here" for t, c in sorted(ours - theirs)] + [
        f"{DBML}: {t}.{c} isn't in the baseline schema" for t, c in sorted(theirs - ours)
    ]


def main():
    problems = check_links(ROOT, DOCS)
    problems += check_schema((ROOT / SCHEMA).read_text(encoding="utf-8"), (ROOT / DBML).read_text(encoding="utf-8"))
    print("\n".join(problems) or "Docs OK")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
