#!/usr/bin/env python3
"""Exercise the production WAL archive command with synthetic local files."""
import subprocess
import tempfile
import unittest
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

SCRIPT = Path(__file__).resolve().parents[1] / "deployments/backup/archive-wal.sh"


class ArchiveWALTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        root = Path(temporary.name)
        self.source = root / "wal"
        self.source.write_bytes(b"synthetic completed segment")
        self.archive = root / "archive"
        self.archive.mkdir()
        self.destination = self.archive / "segment"

    def publish(self, source):
        return subprocess.run(
            ["sh", str(SCRIPT), str(source), str(self.destination)],
            capture_output=True, check=False,
        ).returncode

    def test_identical_retry(self):
        self.assertEqual(self.publish(self.source), 0)
        inode = self.destination.stat().st_ino
        self.assertEqual(self.publish(self.source), 0)
        self.assertEqual(self.destination.stat().st_ino, inode)
        self.assertEqual(self.destination.read_bytes(), self.source.read_bytes())

    def test_preserve_partial_or_conflicting_archive(self):
        for old in (b"", b"different segment"):
            self.destination.write_bytes(old)
            self.assertNotEqual(self.publish(self.source), 0)
            self.assertEqual(self.destination.read_bytes(), old)

    def test_failed_copy_never_publishes(self):
        self.assertNotEqual(self.publish(self.source.with_name("absent")), 0)
        self.assertEqual(list(self.archive.iterdir()), [])

    def test_concurrent_publishers(self):
        other = self.source.with_name("other")
        other.write_bytes(b"other completed segment")
        sources = [self.source, other] * 4
        with ThreadPoolExecutor(max_workers=len(sources)) as pool:
            results = list(pool.map(self.publish, sources))
        winner = self.destination.read_bytes()
        self.assertIn(winner, (self.source.read_bytes(), other.read_bytes()))
        for source, result in zip(sources, results):
            self.assertEqual(result == 0, source.read_bytes() == winner)
        self.assertEqual(list(self.archive.iterdir()), [self.destination])


if __name__ == "__main__":
    unittest.main()
