"""Tests for check_docs.py. Run: python3 -m unittest discover .github/scripts"""

import tempfile
import unittest
from pathlib import Path

import check_docs

SQL = """CREATE TABLE `clubs` (
  `id` INT NOT NULL,
  `name` VARCHAR(255) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_clubs_name` (`name`)
);
"""
DBML = """Table clubs {
  id int [pk]
  name varchar(255) [not null]

  indexes {
    name [name: 'idx']
  }

  Note: 'A club.'
}
"""


class CheckDocs(unittest.TestCase):
    def test_anchors_match_github(self):
        text = "# 🔴 GET `/clubs/{clubId}`\n## A [link](x.md): `a_b`\n## Same\n## Same\n```\n# code\n```\n"
        self.assertEqual(check_docs.anchors(text), {"-get-clubsclubid", "a-link-a_b", "same", "same-1"})

    def test_links(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder).resolve()
            (root / "api").mkdir()
            (root / "api" / "b.md").write_text("# One heading\n")
            (root / "api" / "a.md").write_text(
                "# Top\n[ok](b.md#one-heading) [ok](#top) [ok](https://example.com/x) `[code](no.md)`\n"
                "```\n[code](no.md)\n```\n[`x`](missing.md)\n[bad](b.md#two)\n[bad](#bottom)\n[ref]: gone.md\n[out](../../etc)\n"
            )
            self.assertEqual(
                check_docs.check_links(root, ["api"]),
                [
                    "api/a.md:6: missing.md: no such file",
                    "api/a.md:7: b.md#two: no such heading",
                    "api/a.md:8: #bottom: no such heading",
                    "api/a.md:9: gone.md: no such file",
                    "api/a.md:10: ../../etc: no such file",
                ],
            )

    def test_schema(self):
        self.assertEqual(check_docs.check_schema(SQL, DBML), [])
        self.assertEqual(len(check_docs.check_schema(SQL, DBML.replace("  name varchar", "  title varchar"))), 2)
        self.assertEqual(len(check_docs.check_schema(SQL, "")), 2)
        self.assertEqual(len(check_docs.check_schema("", DBML)), 1)


if __name__ == "__main__":
    unittest.main()
