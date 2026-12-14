import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import sync_release as release


class ReleaseSiteTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.site = self.root / "website/content"
        (self.site / "changelog").mkdir(parents=True)
        self.build = self.root / "build.gradle.kts"
        self.build.write_text('version = "1.6.0"\nval nativePackageVersion = "1.6.0"\n')
        self.notes = self.root / "docs/release/1.6.0-notes.md"
        self.notes.parent.mkdir(parents=True)
        self.notes.write_text("# Daemonitor 1.6.0\n\nNew features.\n\n## Details\n\nExample.")
        for page in ("index.md", "changelog/index.md"):
            (self.site / page).write_text(f"Before\n{release.BEGIN}\n{release.END}\nAfter")
        patches = patch.multiple(release, ROOT=self.root, SITE=self.site)
        patches.start()
        self.addCleanup(patches.stop)

    def test_sync_is_repeatable_and_preserves_history(self):
        self.notes.with_name("1.5.0-notes.md").write_text("# Daemonitor 1.5.0\n\nPrevious.")
        release.sync(False, "v1.6.0")
        release.sync(True)
        history = (self.site / "changelog/index.md").read_text()
        self.assertLess(history.index("### Details"), history.index("Previous."))
        self.assertTrue(history.startswith("Before"))
        self.assertTrue(history.endswith("After"))
        self.notes.write_text("# Daemonitor 1.6.0\n\nEdited.")
        with self.assertRaisesRegex(ValueError, "Stale"):
            release.sync(True)

    def test_wrong_tag_or_missing_notes_blocks_release(self):
        with self.assertRaisesRegex(ValueError, "tag"):
            release.sync(False, "v1.5.0")
        self.notes.unlink()
        with self.assertRaises(FileNotFoundError):
            release.sync(False)

    def test_incomplete_notes_and_missing_markers_fail(self):
        self.notes.write_text("# Daemonitor 1.6.0\n\n## No summary")
        with self.assertRaisesRegex(ValueError, "summary"):
            release.sync(False)
        with self.assertRaisesRegex(ValueError, "markers"):
            release.update("No markers", "Changes")


if __name__ == "__main__":
    unittest.main()
