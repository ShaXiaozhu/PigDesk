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
