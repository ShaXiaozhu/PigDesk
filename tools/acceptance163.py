"""Mechanical validation of reviewed physical input-to-complete-display evidence.

This is deliberately NOT a lab benchmark parser. Synthetic Go decode,
hosted VMs, Android emulators and Flutter submission logs can never supply
the optical end-point evidence. Keep evidence in a private local directory.
The operator must verify the device, carrier, route, optical recording and
quality independently; this script only checks the evidence and arithmetic.
"""
from __future__ import annotations

import argparse
from dataclasses import dataclass
from fractions import Fraction
import hashlib
import json
import math
from pathlib import Path
import re
import subprocess
import sys

SCHEMA = "pigdesk-physical-display-v1"
SCENES = ("click-full", "scroll-full", "window-switch")
PATHS = ("direct", "relay")
MIN_TRIALS = 30
TARGET_US = 50_000
MIN_FPS = 240
HEX40 = re.compile(r"[0-9a-f]{40}\Z")
HEX64 = re.compile(r"[0-9a-f]{64}\Z")


class EvidenceError(ValueError):
    pass


def require(condition, reason):
    if not condition:
        raise EvidenceError(reason)


def strict_int(value):
    return type(value) is int


def file_evidence(root: Path, artifact: dict):
    require(isinstance(artifact, dict), "artifact object required")
    rel, digest = artifact.get("file"), artifact.get("sha256")
    require(isinstance(rel, str) and bool(rel) and not Path(rel).is_absolute(),
            "artifact file must be local relative path")
    require(isinstance(digest, str) and HEX64.fullmatch(digest), "invalid artifact SHA256")
    file = (root / rel).resolve()
    require(file.is_relative_to(root) and file.is_file(), "invalid or missing artifact")
    require(file.stat().st_size > 0, "empty artifact")
    h = hashlib.sha256()
    with file.open("rb") as stream:
        while block := stream.read(1 << 20):
            h.update(block)
    require(h.hexdigest() == digest, "artifact SHA256 differs")
    return file


@dataclass(frozen=True)
class VideoTiming:
    fps: Fraction
    frame_count: int
    rounding_s: Fraction = Fraction(0)


def video_probe(file: Path) -> VideoTiming:
    """Verify decoded presentation timestamps against the camera cadence."""
    try:
        raw = subprocess.run(
            ["ffprobe", "-v", "error", "-show_frames", "-count_frames", "-select_streams", "v:0",
             "-show_entries", "stream=avg_frame_rate,r_frame_rate,time_base,nb_read_frames:"
             "frame=best_effort_timestamp", "-of", "json", str(file)],
            check=True, capture_output=True, text=True, timeout=300,
        )
        result = json.loads(raw.stdout)
        stream = result["streams"][0]
        fps = Fraction(stream["avg_frame_rate"])
        nominal_fps = Fraction(stream["r_frame_rate"])
        time_base = Fraction(stream["time_base"])
        frame_count = int(stream["nb_read_frames"])
        timestamps = [int(frame["best_effort_timestamp"]) for frame in result["frames"]]
    except (OSError, ValueError, KeyError, IndexError, ZeroDivisionError, subprocess.SubprocessError) as exc:
        raise EvidenceError("ffprobe could not verify recorded video") from exc
    require(not raw.stderr.strip(), "ffprobe reported a video decoding error")
    require(fps == nominal_fps and fps >= MIN_FPS and time_base > 0,
            "require original >=240fps CFR recording")
    require(len(timestamps) == frame_count and frame_count >= 2, "missing decoded frame timestamps")

    # Containers may round a fractional tick period. Permit adjacent ticks
    # that round down/up, and keep every frame within a tick of the grid.
    period = 1 / (fps * time_base)
    ticks, scale = period.numerator, period.denominator
    shortest = ticks // scale
    longest = (ticks + scale - 1) // scale
    require(shortest >= 1, "video time base is too coarse to verify frame cadence")
    first = previous = timestamps[0]
    for index, timestamp in enumerate(timestamps[1:], 1):
        require(shortest <= timestamp - previous <= longest
                and abs((timestamp - first) * scale - index * ticks) < scale,
                f"video frame {index}: non-uniform presentation timestamps")
        previous = timestamp
    # When the grid uses fractional ticks, reserve one tick at each end
    # of the optical interval for timestamp quantization, then round up.
    return VideoTiming(fps, frame_count, 2 * time_base if scale != 1 else Fraction(0))


def nearest_rank95(values):
    ordered = sorted(values)
    return ordered[(95 * len(ordered) + 99) // 100 - 1]


def validate(manifest: dict, root: Path, commit: str, *, probe=video_probe,
             apk_sha: str | None = None, windows_sha: str | None = None):
    root = root.resolve()
    require(isinstance(manifest, dict) and manifest.get("schema") == SCHEMA, "wrong evidence schema")
    require(isinstance(commit, str) and HEX40.fullmatch(commit), "expected full candidate commit SHA")
    require(manifest.get("commit") == commit, "evidence belongs to a different candidate commit")
    packages = manifest.get("packages")
    require(isinstance(packages, dict), "tested package digests required")
    for name, expected in (("android_sha256", apk_sha), ("windows_sha256", windows_sha)):
        value = packages.get(name)
        require(isinstance(value, str) and HEX64.fullmatch(value), "invalid tested package digest")
        if expected is not None:
            require(value == expected, "tested package does not match candidate artifact")
    for role, os_name, carrier in (("host", "Windows", "China Telecom"),
                                   ("controller", "Android", "China Mobile")):
        endpoint = manifest.get(role)
        require(isinstance(endpoint, dict), "missing endpoint")
        require(endpoint.get("os") == os_name and endpoint.get("operator") == carrier
                and endpoint.get("country") == "CN" and endpoint.get("physical") is True,
                "acceptance requires real mainland China Mobile Android and Telecom Windows")
        require(isinstance(endpoint.get("metro"), str) and endpoint["metro"].strip(),
                "record endpoint metro, not IP or device ID")
    require(manifest.get("independent_network_exits") is True
            and manifest.get("usb_networking") is False
            and manifest.get("controller_cellular_data") is True,
            "the two endpoints must use independent operator connections, not USB/ADB forwarding")
    profile = manifest.get("quality_profile")
    require(isinstance(profile, dict), "quality profile required")
    require(profile.get("source_width") == 1920 and profile.get("source_height") == 1080
            and profile.get("candidate_width") == 1920 and profile.get("candidate_height") == 1080
            and profile.get("baseline_width") == 1920 and profile.get("baseline_height") == 1080
            and strict_int(profile.get("baseline_jpeg_quality"))
            and 1 <= profile["baseline_jpeg_quality"] <= 100
            and profile.get("candidate_jpeg_quality") == profile["baseline_jpeg_quality"]
            and profile.get("quality_reduced") is False,
            "1080p and baseline JPEG quality must be maintained")
    sessions = manifest.get("sessions")
    require(isinstance(sessions, list) and len(sessions) == len(PATHS) * len(SCENES),
            "need all six route/scene acceptance sessions")
    expected = {(p, s) for p in PATHS for s in SCENES}
    digests = set()
    results = []
    for session in sessions:
        require(isinstance(session, dict), "invalid session")
        pair = session.get("path"), session.get("scene")
        require(pair in expected, "duplicate or unrecognized route/scene")
        expected.remove(pair)
        prefix = "/".join(pair)
        require(session.get("route_log_verified") is True and session.get("quality_verified") is True,
                f"{prefix}: verify actual route and no quality reduction with real client logs/recording")
        require(session.get("recording_original_cfr") is True
                and session.get("complete_remote_frame_visible") is True,
                f"{prefix}: native CFR optical capture of touch and entire controlled image required")
        video = session.get("video")
        recording = file_evidence(root, video)
        log = file_evidence(root, session.get("route_log"))
        require(recording != log, "recording and actual client log must be distinct artifacts")
        require(video["sha256"] not in digests, "do not reuse the same optical recording across sessions")
        digests.add(video["sha256"])
        timing = probe(recording)
        require(timing.fps >= MIN_FPS and timing.frame_count > 0,
                f"{prefix}: require original >=240fps optical clip")
        trials = session.get("trials")
        require(isinstance(trials, list) and MIN_TRIALS <= len(trials) <= 200,
                f"{prefix}: record 30..200 consecutive attempts, including failures")
        samples, last = [], -1
        for index, sample in enumerate(trials, 1):
            require(isinstance(sample, dict) and sample.get("sequence") == index,
                    f"{prefix}: missing, duplicate or unordered attempt")
            before, complete = sample.get("last_frame_before_contact"), sample.get("first_complete_frame")
            require(strict_int(before) and before > last and before < timing.frame_count,
                    f"{prefix}: invalid or overlapping contact index #{index}")
            require(strict_int(complete) and before < complete < timing.frame_count,
                    f"{prefix}: #{index} never produced a complete visible frame, or frame index is invalid")
            require(sample.get("complete") is True and sample.get("quality_unchanged") is True,
                    f"{prefix}: #{index} incomplete or reduced quality")
            # Conservative interval bound. Contact occurred sometime after
            # the pre-contact frame; completion may have been at the end
            # of the first complete frame. Include one full extra camera
            # interval and round UP to a microsecond, without float drift.
            bound_s = Fraction(complete - before + 1) / timing.fps + timing.rounding_s
            samples.append(math.ceil(bound_s * 1_000_000))
            last = complete
        ordered = sorted(samples)
        median = Fraction(ordered[(len(ordered)-1)//2]+ordered[len(ordered)//2], 2)
        results.append({
            "path": pair[0], "scene": pair[1], "samples": len(samples),
            "optical_bound_median_us": math.ceil(median),
            "optical_bound_p95_us": nearest_rank95(samples),
            "optical_bound_max_us": ordered[-1],
            "within_50ms": sum(n <= TARGET_US for n in samples),
            "meets_limit": ordered[-1] <= TARGET_US,
        })
    require(not expected, "missing route/scene acceptance sessions")
    return results


def main(argv=None):
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--evidence", required=True, type=Path, help="local manifest; no upload")
    p.add_argument("--commit", required=True, help="full candidate commit SHA")
    p.add_argument("--android-sha256", required=True, help="expected Android candidate package SHA256")
    p.add_argument("--windows-sha256", required=True, help="expected Windows candidate package SHA256")
    p.add_argument("--optical-reviewed", action="store_true",
                   help="only after authorized reviewer independently checked every clip/log and device/network/quality metadata")
    args = p.parse_args(argv)
    try:
        require(args.evidence.is_file(), "no physical acceptance evidence")
        require(args.evidence.stat().st_size <= 4 * 1024 * 1024, "evidence manifest too large")
        for digest in (args.android_sha256, args.windows_sha256):
            require(HEX64.fullmatch(digest), "invalid expected package SHA256")
        manifest = json.loads(args.evidence.read_text(encoding="utf-8"))
        result = validate(manifest, args.evidence.resolve().parent, args.commit,
                          apk_sha=args.android_sha256, windows_sha=args.windows_sha256)
        meets = all(r["meets_limit"] for r in result)
        status = "reviewed-sample-target-met" if meets and args.optical_reviewed else "not-accepted"
        print(json.dumps({"status": status, "optical_review_confirmed": args.optical_reviewed,
                          "scope": "sampled physical sessions only; no universal latency guarantee",
                          "results": result}, ensure_ascii=False, indent=2))
        if not meets:
            print("At least one measured attempt exceeds the conservative 50 ms bound.", file=sys.stderr)
        elif not args.optical_reviewed:
            print("Evidence structure alone is not physical acceptance. Review recordings and logs.", file=sys.stderr)
        return 0 if status == "reviewed-sample-target-met" else 1
    except (EvidenceError, OSError, ValueError, TypeError) as exc:
        print(f"Physical acceptance not met: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
