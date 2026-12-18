<img src="branding/PigDesk.png" width="88" height="88" alt="PigDesk">

# PigDesk

[简体中文](README.md) · [繁體中文](README.zh-Hant.md) · [English](README.en.md)

Control the primary screen of your Windows PC from an Android phone or another Windows PC. PigDesk includes Tailscale, so you do not need a separate VPN app or router port forwarding.

[Downloads and release notes](https://github.com/ShaXiaozhu/PigDesk/releases)

| Platform | Release file | Role |
| --- | --- | --- |
| Windows x64 | `PigDesk-windows-x64.zip` | Controller or host |
| Android arm64 | `PigDesk.apk` | Controller for Windows |

## First connection

1. Download the same version on both devices. On Windows, extract the entire ZIP into a dedicated writable folder and run `pigdesk.exe`. On Android, open the APK and confirm installation.
2. Sign in to the same personal Tailscale account on both devices. On a fresh Windows installation, your other personal devices on that account can view and control this desktop. Only sign in on devices you trust.
3. Select the target under **Online PCs** and click **Connect**. On Android you can also scan the QR code in **My devices** on the PC. If the host has an additional password, enter and save it on first connection.
4. Click, drag or switch to scrolling mode. Use the toolbar to send text and special keys. Reconnect from the address book after a session ends.

## Session settings

Select the sliders icon during a session. Update both ends for full functionality. Older hosts stream at a fixed quality.

- **Controls** — Tap and drag directly or use the trackpad. Slide to move, tap to click, hold to right-click and scroll with two fingers. View only disables keyboard and pointer input on this client.
- **Zoom** — Enable Zoom and pan to pinch and drag the viewport. Turn it off to interact while zoomed in. Reset view restores the original scale.
- **Quality** — Economy, Balanced, High quality and Smooth cap the long edge and FPS at 960 / 15, 1280 / 18, 1920 / 24 and 1280 / 30 respectively. Actual rates vary with network and device performance.
- **Decoding and metrics** — Choose the Flutter engine or a separate software JPEG decoder. The performance overlay shows resolution, FPS, receive rate, decode time and session round-trip time.
- **Audio** — Enable system audio sharing in My devices on the host PC, then enable Play remote audio in session settings. Sharing is off by default and resets when the host app exits.

## Language and updates

Use the globe icon on the home screen to choose System default, 简体中文, 繁體中文 or English. The change takes effect immediately and is saved on this device. Unsupported system languages fall back to English.

Select **Check for updates** on the home screen. No GitHub token is required. Windows verifies the Ed25519 signature before replacing files and restarting. Android checks the package name, version and signing certificate before opening the system installer.

**Upgrading from 0.1.118** requires a manual download on both platforms. The older updater expects a build suffix and Android also expects the old filename. Install the new APK over the existing app using the same signing identity. On Windows, exit through the tray menu before extracting the new ZIP. If an earlier test build has a different Android signature, back up your data and verify that you can sign in again before uninstalling. Uninstalling clears local data.

## Devices and privacy

- Only personal devices owned by the same account can request access. An online PC still needs PigDesk running with incoming connections enabled.
- Search the address book, edit nicknames, remove devices or restore them. Removal blocks access on this client and clears the saved password here. If a device is lost, revoke it in Tailscale and change the access password.
- Windows uses DPAPI and Android uses Keystore to protect saved credentials. Save passwords only on trusted devices. Keep the network state directory private.
- Closing the Windows window leaves PigDesk running in the tray. Choose **Stop now** or disable incoming connections to stop sharing. Right-click the tray icon to exit.

## Limitations

Only the primary screen is shared. Microphone input, file transfer, lock-screen login, privilege elevation, secure desktops, system services and complex shortcuts are unsupported. PigDesk has not undergone an independent security audit. Keep another way to recover access to your computer.

## Common questions

**Why can't I connect to an online PC?** Check that both devices run the same version and the PC accepts incoming connections. Upgraded PCs without a previous password stay paused until you enable access. Existing passwords still apply.

**How do I restrict access?** Add a password or pause incoming connections in **My devices**. Closing the window keeps the PC available. Use the tray menu to quit.

## References and acknowledgments

- [RustDesk](https://github.com/rustdesk/rustdesk) was the basis for early versions and informed the remote desktop interface. The current client implements its own desktop transport and does not use RustDesk connection services.
- [Tailscale](https://github.com/tailscale/tailscale) provides [tsnet](https://pkg.go.dev/tailscale.com/tsnet) for embedded networking, peer discovery and identity checks.
- [Flutter](https://github.com/flutter/flutter) powers the Windows and Android interface. [Go](https://github.com/golang/go) powers networking and desktop streaming.
- [qr_flutter](https://pub.dev/packages/qr_flutter) generates device QR codes and [mobile_scanner](https://pub.dev/packages/mobile_scanner) scans them on Android.
- [malgo](https://github.com/gen2brain/malgo) handles Windows audio capture and playback. [image](https://pub.dev/packages/image) provides the alternative JPEG decoder.
