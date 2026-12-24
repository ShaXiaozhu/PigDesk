# PigDesk 162：独立公网端点测试 / Split-endpoint public relay lab

此测试不是完整客户端真机验收。它在两台独立设备上运行生产编解码器，
强制连接官方公开 DERP 中继，交换合成 1920×1080 屏幕（交替更新每个像素的 RGB）。
不采集用户桌面、不登录用户 tailnet、不使用真实设备身份或私钥。
安卓通过自身公网连接；USB/ADB 只传送和启动测试程序，不用于网络转发。

This is an isolated production-codec/DERP benchmark, not complete app or
display-present acceptance. It uses fresh test-only identities, synthetic
1080p editor scenes and exact RGBA comparison. Two endpoints time a request,
the first received packet, first decoded strip and full decoded frame using
the controller's monotonic clock. No synchronized clocks are required.

## 实体 Windows + Android / Physical Windows + Android

使用可信提交的完整仓库，Go 1.25.5（以仓库当前 CI 为准）。
先确认两台专用设备及网络已获明确授权。不要在个人远控会话中运行。

1. Build the Windows binary from its normal build environment (PowerShell).

   ```powershell
   $env:CGO_ENABLED = '1'
   go test -mod=mod -c -o pigdesk-split-windows.exe ./mesh
   ```

2. Build the Android arm64 test binary using the same NDK API 24 toolchain
   used for the client (Linux SDK/NDK build environment). On another build OS,
   choose that platform's corresponding NDK prebuilt toolchain directory.

   ```bash
   GOOS=android GOARCH=arm64 CGO_ENABLED=1 \
     CC="$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64/bin/aarch64-linux-android24-clang" \
     go test -mod=mod -c -o pigdesk-split-android ./mesh
   ```

   Copy the resulting test binary to a dedicated, authorized **physical**
   Android handset over USB. `adb -d` selects a physical USB device, not an
   emulator. No `adb reverse`, `adb forward`, VPN tunnel or USB networking
   is needed. Use the handset's own cellular connection (turn off Wi-Fi
   manually for the carrier test); the Windows host should use its own
   independent broadband connection. Record operator/region, not public IP
   addresses or device serials.

   ```bash
   adb -d push pigdesk-split-android /data/local/tmp/pigdesk-split-android
   adb -d shell chmod 700 /data/local/tmp/pigdesk-split-android
   ```

3. Select the same **currently advertised** official public DERP hostname
   on both processes. Verify availability and region at
   <https://login.tailscale.com/derpmap/default>.
   The following example uses `derp7e.tailscale.com` only if present there;
   use the appropriate official nearby node for a measured trial. The lab
   independently rejects hosts not in that map on each process.

   On Windows:

   ```powershell
   $env:PIGDESK_SPLIT_ROLE = 'host'
   $env:PIGDESK_SPLIT_RELAY = 'derp7e.tailscale.com'
   $env:PIGDESK_SPLIT_COUNT = '8'
   .\pigdesk-split-windows.exe -test.run='^TestRelaySplit162$' -test.v -test.timeout=5m
   ```

   On the USB control terminal (Android handset owns the network socket):

   ```bash
   adb -d shell -t 'PIGDESK_SPLIT_ROLE=control PIGDESK_SPLIT_RELAY=derp7e.tailscale.com PIGDESK_SPLIT_COUNT=8 /data/local/tmp/pigdesk-split-android -test.run=^TestRelaySplit162$ -test.v -test.timeout=5m'
   ```

4. Each process prints `SPLIT162_KEY nodekey:...`. Copy **only** the
   temporary public key (not the prefix) into the counterpart prompt,
   and press Enter. The relay test runs once, with one warmup and a bounded
   3–16 measured frames (same count on both endpoints). Remove the temporary
   binary after the test:
   
   ```bash
   adb -d shell rm /data/local/tmp/pigdesk-split-android
   ```

5. Preserve the `SPLIT162_FRAME`, `SPLIT162_RESULT` and
   `SPLIT162_HOST` timing rows only, together with the trusted build commit
   and locally verified network/device types. Do not share session keys,
   device serials or private screen content. Repeat on other official nodes
   with identical frames, counts, network conditions and versions.

## Hosted smoke

The existing Relay lab can exercise the same protocol with **two separate
processes on one hosted runner**, each opening its own public DERP connection:

```bash
PIGDESK_LAB=1 PIGDESK_SPLIT_LAB=1 go test -mod=mod -count=1 -v -run '^TestRelaySplitHosted162$' ./mesh
```

This is not a physical-device or two-carrier test. The test/relay-162
workflow runs the smoke automatically; ordinary build-only tests skip it.

## Metrics and limitations

- `firstPacketUs`: request to the first received DERP data packet.
- `firstStripDecodedUs`: request to completion of the first decoded
  production strip.
- `endMarkerUs`: request to end marker receipt, including inline decode
  of already received strips.
- `fullDecodedUs`: request to complete decode and end marker receipt;
  the exact RGBA comparison occurs outside this timing. The result includes
  network, production encode and production Go decode, not Flutter rendering,
  touch processing, GDI capture or display present. It is not a click-to-photon
  measurement.
- `SPLIT162_HOST`: production encode/encode-and-send time, measured locally
  on the host; never add timings measured on separate clocks.
- `SPLIT162_RESULT`: excludes the first warmup; reports sample count,
  median and nearest-rank P95 with lossless verification. A small sample
  cannot establish a universal latency SLA.

If a public node is unavailable, do not report a successful measurement.
For stable routing conclusions, repeat under real carrier conditions and
include the failed trials. Full-client acceptance still requires the actual
Windows/Android apps, input, capture, decode, rendering, and real display
latency. No Oracle server or other unauthorized relay is used.

# 163：50ms 分层验证 / Layered 50 ms verification

## Diagnostic repeatability (NOT complete remote-control acceptance)

The v163 lab adds two distinct synthetic 1920×1080 independent refresh scenes
(`editor-full` and `window-switch`), three warmup frames per scene, and twenty
measured frames per scene with alternating screens. Every measured pixel must
match exactly. Each diagnostic emits metadata, per-frame rows, host encode
timings, and nearest-rank P95/maximum/full-decode-within-50ms counts. A slow
or failed attempt must not be discarded. Use identical fixtures and the same
harness on the previous code and the candidate code. Do not mix paths or
scenes when comparing percentiles.

On a hosted runner, run only once per commit:

```bash
PIGDESK_LAB=1 PIGDESK_SPLIT163_LAB=1 go test -mod=mod -count=1 -v \
  -run '^TestRelaySplit(Codec|Hosted)163$' ./mesh
```

`direct-loopback` consists of separate processes using a local TCP socket; it
only establishes a local codec/transport lower bound. `public-derp` consists of
separate processes with independent public DERP sockets on the **same** hosted
runner, using the currently advertised NYC DERP node. It is not a two-carrier
test. Neither path measures Windows input/GDI capture, the real Flutter
client, physical display presentation, or network recovery. Logs explicitly
say `physicalDisplayMeasured=false`.

To use two independently connected authorized physical devices for the
standalone codec diagnostic, build/deploy as in the 162 instructions above,
then replace the endpoint invocation with:

```powershell
$env:PIGDESK_SPLIT163_ROLE = 'host'
$env:PIGDESK_SPLIT163_MODE = 'public-derp'
$env:PIGDESK_SPLIT163_RELAY = '<currently advertised official hostname>'
$env:PIGDESK_SPLIT163_COUNT = '20'
.\pigdesk-split-windows.exe -test.run='^TestRelaySplit163$' -test.v -test.timeout=3m
```

```bash
adb -d shell -t 'PIGDESK_SPLIT163_ROLE=control PIGDESK_SPLIT163_MODE=public-derp PIGDESK_SPLIT163_RELAY=<same-official-hostname> PIGDESK_SPLIT163_COUNT=20 /data/local/tmp/pigdesk-split-android -test.run=^TestRelaySplit163$ -test.v -test.timeout=3m'
```

Exchange only the two temporary public keys and preserve `SPLIT163_META`,
`SPLIT163_HOST`, `SPLIT163_FRAME`, and `SPLIT163_RESULT` without keys, addresses,
serials, personal screen data or credentials. Even on physical devices this
test is **request-to-decoded-RGBA**, not real input-to-display.

## Physical acceptance — required before claiming the 50 ms target

Test the actual candidate Windows and Android clients, on authorized physical
devices with independent mainland China Telecom broadband and China Mobile
cellular network exits. Disable Android Wi-Fi and USB networking. No
simulator, ADB reverse, same-network substitute or hosted benchmark can meet
this gate.

- Verify candidate build commit and both tested package SHA256 digests.
- Keep an explicit 1920×1080 source and transmission target and identical
  JPEG quality to the baseline. Verify that no dynamic drop in resolution
  or quality occurred. Use safe synthetic data, not personal desktop content.
- Run both actual routes (`direct`, `relay`) and three scenes each:
  `click-full` (click changes the whole screen), `scroll-full` (scroll
  changes the whole visible content) and `window-switch` (switch between
  two different full-screen windows). If a path cannot connect, it is
  a failed acceptance condition, not permission to skip that route.
- For the actual window-switch scene, open the local fixture in two
  **separate Windows browser windows**, with `?window=A` and `?window=B`
  appended to the local file URL. Set both windows to browser full-screen
  (1920×1080) and switch between them using the remote client. Verify all
  five static markers and the full distinct window content; the in-canvas
  "Window pattern (diagnostic only)" option is not an OS window switch.
- Use alternating high-contrast synthetic desktop images with a unique,
  visible frame/scene marker and sharp small text in multiple distributed
  regions. Record **entire** controller display plus touch contact using an
  original >=240 FPS constant-frame-rate camera. No frame interpolation,
  time-stretched slow-motion export, cropped-only marker, or in-app screen
  recording. The optical record must let a reviewer see when all rows and
  regions have been updated, not just the first strip. On-screen Flutter
  submission metrics are useful for diagnosis, not proof of display present.
- Record at least 30 consecutive independent interactions per route/scene
  (six sessions, 180 attempts minimum). No discarded slow attempts or
  retries counted as the original attempt. Separate interactions to leave
  only one target state under test; vary spacing so input is not aligned
  with an unusually favorable refresh phase.
- For each attempt mark the **last camera frame before contact** and the
  **first camera frame known to show the complete final remote image**,
  using zero-based indices in the original clip. If incomplete or quality
  was reduced, explicitly mark failure. Compute a conservative upper
  bound: `ceil((complete - before + 1) * 1,000,000 / FPS)` microseconds.
  The extra camera frame interval covers sampling uncertainty. The test
  target is **every recorded attempt <= 50,000 us**, not a favorable
  median. Also report P50/P95/max. This validates only the observed
  conditions, never a universal Internet guarantee.
- Validate actual route during each session and preserve relevant client
  telemetry (input token, capture/encode, decode, render submission where
  available). Inspect the footage and logs locally and generate SHA256 for
  each artifact. Do not post private recordings or device identifiers to
  public GitHub; use synthetic scenes and keep recordings in a private
  evidence folder.

The offline mechanical evidence verifier is `tools/acceptance163.py` (Python
3.10+ and ffprobe). It cannot independently determine whether an operator
description or optical annotation is genuine. A trusted authorized reviewer
must first check all recordings, operator/route evidence, case completeness,
quality, and actual package identity. Merely passing metadata validation is
not permission to publish.

Manifest schema (illustrative, deliberately incomplete; fill only with
actual reviewed data):

```json
{
  "schema": "pigdesk-physical-display-v1",
  "commit": "<candidate full commit SHA>",
  "packages": {
    "android_sha256": "<tested package SHA256>",
    "windows_sha256": "<tested package SHA256>"
  },
  "host": {
    "os": "Windows",
    "operator": "China Telecom",
    "country": "CN",
    "metro": "<actual metro>",
    "physical": true
  },
  "controller": {
    "os": "Android",
    "operator": "China Mobile",
    "country": "CN",
    "metro": "<actual metro>",
    "physical": true
  },
  "independent_network_exits": true,
  "usb_networking": false,
  "controller_cellular_data": true,
  "quality_profile": {
    "source_width": 1920,
    "source_height": 1080,
    "baseline_width": 1920,
    "baseline_height": 1080,
    "candidate_width": 1920,
    "candidate_height": 1080,
    "baseline_jpeg_quality": 86,
    "candidate_jpeg_quality": 86,
    "quality_reduced": false
  },
  "sessions": [
    {
      "path": "relay",
      "scene": "click-full",
      "route_log_verified": true,
      "quality_verified": true,
      "recording_original_cfr": true,
      "complete_remote_frame_visible": true,
      "video": {"file": "relay-click.mp4", "sha256": "<actual digest>"},
      "route_log": {"file": "relay-click.txt", "sha256": "<actual digest>"},
      "trials": [
        {
          "sequence": 1,
          "last_frame_before_contact": null,
          "first_complete_frame": null,
          "complete": false,
          "quality_unchanged": false
        }
      ]
    }
  ]
}
```

Supply all six sessions, recorded clip and route log file for each, and every
attempt in sequence (30–200 each). Use distinct clips per scene/path.
The command below first checks hashes, clip cadence using decoded presentation timestamps in `ffprobe`, frame bounds,
conservative per-attempt values, and the complete case matrix. If the expected
frame period uses fractional container ticks, the bound includes two ticks of
rounding allowance. It **fails** absent evidence, if any
attempt was over 50ms or incomplete, or if independent review was omitted.

```bash
python tools/acceptance163.py --evidence /private/evidence/manifest.json \
  --commit "$CANDIDATE_SHA" \
  --android-sha256 "$TESTED_ANDROID_SHA" --windows-sha256 "$TESTED_WINDOWS_SHA"
```

Only the authorized reviewer who actually checked the evidence may add
`--optical-reviewed`. Do not substitute the schema unit tests or
`SPLIT163_RESULT` for an optical measurement. A successful mechanical
result is labeled `reviewed-sample-target-met`, with the limited sampled
scope explicitly stated. The unit tests use mock attachments solely for
schema and arithmetic regression:

```bash
python tools/test_acceptance163.py
```
