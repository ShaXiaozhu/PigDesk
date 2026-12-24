"""Offline schema/arithmetic tests; simulated attachments are NOT real evidence."""
import copy
from fractions import Fraction
import hashlib
import json
from pathlib import Path
import tempfile
import unittest
from subprocess import CompletedProcess
from unittest.mock import patch

from acceptance163 import (
    EvidenceError, PATHS, SCENES, SCHEMA, VideoTiming, main, nearest_rank95, validate, video_probe,
)

COMMIT = "a" * 40


class AcceptanceTests(unittest.TestCase):
    def setUp(self):
        self.folder = tempfile.TemporaryDirectory()
        self.root = Path(self.folder.name)
        self.addCleanup(self.folder.cleanup)

    def artifact(self, name):
        data = f"schema test only; not actual evidence: {name}".encode()
        (self.root / name).write_bytes(data)
        return {"file": name, "sha256": hashlib.sha256(data).hexdigest()}

    def mock_manifest(self):
        manifest = {
            "schema": SCHEMA, "commit": COMMIT,
            "packages": {"android_sha256": "1"*64, "windows_sha256": "2"*64},
            "host": {"os": "Windows", "operator": "China Telecom", "country": "CN",
                     "metro": "test only", "physical": True},
            "controller": {"os": "Android", "operator": "China Mobile", "country": "CN",
                           "metro": "test only", "physical": True},
            "independent_network_exits": True, "usb_networking": False,
            "controller_cellular_data": True,
            "quality_profile": {
                "source_width": 1920, "source_height": 1080,
                "baseline_width": 1920, "baseline_height": 1080,
                "candidate_width": 1920, "candidate_height": 1080,
                "baseline_jpeg_quality": 86, "candidate_jpeg_quality": 86,
                "quality_reduced": False,
            },
            "sessions": [],
        }
        for path in PATHS:
            for scene in SCENES:
                stem = f"{path}-{scene}"
                manifest["sessions"].append({
                    "path": path, "scene": scene,
                    "route_log_verified": True, "quality_verified": True,
                    "recording_original_cfr": True, "complete_remote_frame_visible": True,
                    "video": self.artifact(stem + ".fake"),
                    "route_log": self.artifact(stem + ".log"),
                    "trials": [
                        {"sequence": i+1, "last_frame_before_contact": i*40,
                         "first_complete_frame": i*40+11,
                         "complete": True, "quality_unchanged": True}
                        for i in range(30)
                    ],
                })
        return manifest

    def check(self, manifest, **kwargs):
        return validate(manifest, self.root, COMMIT, probe=lambda _: VideoTiming(Fraction(240), 1500), **kwargs)

    def test_conservative_bound_and_outlier(self):
        m = self.mock_manifest()
        result = self.check(m)
        self.assertTrue(all(r["meets_limit"] for r in result))
        self.assertEqual(result[0]["optical_bound_max_us"], 50_000)
        m["sessions"][0]["trials"][-1]["first_complete_frame"] += 1
        r = self.check(m)[0]
        self.assertEqual(r["optical_bound_p95_us"], 50_000)
        self.assertEqual(r["optical_bound_max_us"], 54_167)
        self.assertEqual(r["within_50ms"], 29)
        self.assertFalse(r["meets_limit"])
        self.assertEqual(nearest_rank95(list(range(20))), 18)

    def test_camera_cadence(self):
        def probe(timestamps, time_base):
            payload = {
                "streams": [{"avg_frame_rate": "240/1", "r_frame_rate": "240/1",
                             "time_base": time_base, "nb_read_frames": str(len(timestamps))}],
                "frames": [{"best_effort_timestamp": tick} for tick in timestamps],
            }
            response = CompletedProcess([], 0, stdout=json.dumps(payload), stderr="")
            with patch("acceptance163.subprocess.run", return_value=response):
                return video_probe(self.root / "test.mp4")

        self.assertEqual(probe([0, 80, 160, 240, 320], "1/19200"), VideoTiming(Fraction(240), 5))
        for timestamps in ([0, 80, 168, 240, 320], [0, 80, 80, 240, 320], [0, 80, 240, 320]):
            with self.subTest(timestamps=timestamps), self.assertRaisesRegex(EvidenceError, "non-uniform"):
                probe(timestamps, "1/19200")
        self.assertEqual(probe([0, 4, 8, 12, 17, 21], "1/1000"),
                         VideoTiming(Fraction(240), 6, Fraction(2, 1000)))
        with self.assertRaisesRegex(EvidenceError, "non-uniform"):
            probe([0, 4, 8, 12, 16, 20, 24], "1/1000")

    def test_timestamp_rounding_increases_optical_bound(self):
        result = validate(self.mock_manifest(), self.root, COMMIT,
                          probe=lambda _: VideoTiming(Fraction(240), 1500, Fraction(2, 1000)))
        self.assertTrue(all(row["optical_bound_max_us"] == 52_000 for row in result))
        self.assertTrue(all(not row["meets_limit"] for row in result))

    def test_gate_rejects_missing_mismatched_and_unreviewable(self):
        d = self.mock_manifest()
        # A hosted sample, incomplete scene matrix, or stale commit cannot
        # even satisfy the consistency check.
        for key, value in (("commit", "b"*40), ("independent_network_exits", False),
                           ("usb_networking", True), ("controller_cellular_data", False)):
            x = copy.deepcopy(d)
            x[key] = value
            with self.assertRaises(EvidenceError):
                self.check(x)
        x = copy.deepcopy(d); x["controller"]["physical"] = False
        with self.assertRaises(EvidenceError):
            self.check(x)
        x = copy.deepcopy(d); x["sessions"].pop()
        with self.assertRaises(EvidenceError):
            self.check(x)
        x = copy.deepcopy(d); x["sessions"][0]["trials"][-1]["first_complete_frame"] = None
        with self.assertRaises(EvidenceError):
            self.check(x)
        x = copy.deepcopy(d); x["quality_profile"]["candidate_jpeg_quality"] -= 1
        with self.assertRaises(EvidenceError):
            self.check(x)
        x = copy.deepcopy(d); x["sessions"][0]["video"]["sha256"] = "a" * 64
        with self.assertRaises(EvidenceError):
            self.check(x)
        with self.assertRaises(EvidenceError):
            self.check(d, apk_sha="b"*64)
        # These mock files cannot pass the real ffprobe path.
        file = self.root/"fake-manifest.json"
        file.write_text(json.dumps(d))
        packages = ["--android-sha256", "1"*64, "--windows-sha256", "2"*64]
        self.assertNotEqual(main(["--evidence", str(file), "--commit", COMMIT, *packages, "--optical-reviewed"]), 0)
        self.assertNotEqual(main(["--evidence", str(self.root/"missing.json"), "--commit", COMMIT, *packages]), 0)
        # The CLI may never pronounce a release-ready result using only the
        # hashes asserted by the manifest itself.
        with self.assertRaises(SystemExit) as error:
            main(["--evidence", str(file), "--commit", COMMIT, "--optical-reviewed"])
        self.assertEqual(error.exception.code, 2)


if __name__ == "__main__":
    unittest.main()
