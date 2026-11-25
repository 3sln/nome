"""Regression checks for the checkpoint workload inputs and scaling report."""
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

import rebaseline
REPO = Path(__file__).resolve().parents[2]


class RealisticBook(unittest.TestCase):
    def test_features_at_both_sizes(self):
        for chapters in (12, 48):
            with self.subTest(chapters=chapters):
                book = subprocess.run(
                    [sys.executable, REPO / "kin/scripts/benchbook.py",
                     "--realistic", str(chapters)], capture_output=True, text=True)
                self.assertEqual(book.returncode, 0, book.stderr)
                html = book.stdout
                self.assertEqual(html.count('<article id="c'), chapters)
                self.assertEqual(html.count('<li><a href="#c'), chapters)
                self.assertEqual(html.count('<span class="footnote"'), 10 * chapters)
                self.assertIn("target-counter(attr(href), page)", html)
                self.assertIn("leader(dotted)", html)
                self.assertIn("string-set: chapter content()", html)
                self.assertIn("content: string(chapter)", html)
                self.assertIn(".aside { float: right", html)

    def test_checkpoint_uses_same_named_page_geometry(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            prepare = subprocess.run(
                [sys.executable, REPO / "bench/path10x/workloads.py",
                 root, "book12", "realistic12"], capture_output=True, text=True)
            self.assertEqual(prepare.returncode, 0, prepare.stderr)
            native = root / "realistic12/doc0.html"
            chrome = root / "chrome-realistic12/doc0.html"
            self.assertTrue(native.is_file())
            self.assertTrue(chrome.is_file())
            self.assertEqual(native.read_bytes(), chrome.read_bytes())
            self.assertIn("@page chapter", native.read_text())
            self.assertIn("margin:0", (root / "chrome-book12/doc0.html").read_text())
            self.assertFalse((root / "book48").exists())

    def test_normalizes_each_native_arm_by_its_own_page_count(self):
        small = dict(pages=100, cpu_median=2, instructions_median=1000)
        large = dict(pages=300, cpu_median=7, instructions_median=3060)
        data = {"realistic12": {"before-go": small, "chrome": small},
                "realistic48": {"before-go": large, "chrome": large}}
        self.assertTrue(callable(getattr(rebaseline, "realistic_scaling", None)))
        report = rebaseline.realistic_scaling(data)
        self.assertEqual(list(report), ["before-go"])
        self.assertAlmostEqual(report["before-go"]["cpu"]["ratio"], 7 / 6)
        self.assertTrue(report["before-go"]["cpu"]["above_10_percent"])
        self.assertAlmostEqual(report["before-go"]["instructions"]["ratio"], 1.02)
        self.assertFalse(report["before-go"]["instructions"]["above_10_percent"])
        self.assertEqual(rebaseline.realistic_scaling({"realistic12": data["realistic12"]}), {})


if __name__ == "__main__":
    unittest.main()
