# PigDesk

[简体中文](README.md) · [繁體中文](README.zh-Hant.md) · [English](README.en.md)

Control the primary screen of your Windows PC from an Android phone or another Windows PC. PigDesk includes Tailscale, so you do not need a separate VPN app or router port forwarding.

[Downloads and release notes](https://github.com/ShaXiaozhu/PigDesk/releases) · [Build status](https://github.com/ShaXiaozhu/PigDesk/actions/workflows/clients.yml)

| Platform | Release file | Role |
| --- | --- | --- |
| Windows x64 | `PigDesk-windows-x64.zip` | Controller or host |
| Android arm64 | `PigDesk.apk` | Controller for Windows |

## First connection

1. Download the same version on both devices. On Windows, extract the entire ZIP into a dedicated writable folder and run `pigdesk.exe`. On Android, open the APK and confirm installation.
2. Sign in to the same personal Tailscale account on both devices. On the host PC, open **My devices**, set a unique access password of at least 10 characters and enable **Allow devices on my account to connect**.
3. Select a computer under **Online PCs**, enter the host password and choose **Save and connect**. On Android, you can also scan the pairing QR code shown on the host.
4. Click, drag or switch to scrolling mode. Use the toolbar to send text and special keys. Reconnect from the address book after a session ends.

## Language and updates

Use the globe icon on the home screen to choose System default, 简体中文, 繁體中文 or English. The change takes effect immediately and is saved on this device. Unsupported system languages fall back to English.

Select **Check for updates** on the home screen. No GitHub token is required. Windows verifies the Ed25519 signature before replacing files and restarting. Android checks the package name, version and signing certificate before opening the system installer.

**Upgrading from 0.1.118+1** requires a manual download on both platforms. The older updater expects a build suffix and Android also expects the old filename. Install the new APK over the existing app using the same signing identity. On Windows, exit through the tray menu before extracting the new ZIP. If an earlier test build has a different Android signature, back up your data and verify that you can sign in again before uninstalling. Uninstalling clears local data.

## Devices and privacy

- Only personal devices owned by the same account can request access. Tailscale must allow TCP 32118 within the private network. An online PC still needs PigDesk running with incoming connections enabled.
- Search the address book, edit nicknames, remove devices or restore them. Removal blocks access on this client and clears the saved password here. If a device is lost, revoke it in Tailscale and change the access password.
- Windows uses DPAPI and Android uses Keystore to protect saved credentials. Save passwords only on trusted devices. Keep the network state directory private.
- Closing the Windows window leaves PigDesk running in the tray. Choose **Stop now** or disable incoming connections to stop sharing. Right-click the tray icon to exit.

## Limitations

This experimental client uses the PD2 protocol, challenge-response authentication and a local loopback connection. Only the primary screen is shared. JPEG frames are limited to 1280 pixels on the longer side and 18 FPS, with at most two frames awaiting acknowledgment. Latency depends on the direct or relayed path. Audio, file transfer, lock-screen login, privilege elevation, secure desktops, system services and complex shortcuts are unsupported. PigDesk has not undergone an independent security audit. Keep another way to recover access to your computer.

## Building and releasing

GitHub Actions uses Flutter 3.29.3, Go 1.25.5 and Python 3. Windows requires Visual Studio C++ and MinGW. Android builds use Linux, JDK 17, Android SDK 35 and NDK 27.2.12479018. Follow the workflow environment, set `VERSION` and `GITHUB_OUTPUT`, then run `python tools/build.py`. Intermediate packages are for testing only.

On the official repository’s main branch, both builds must pass before signing and publishing a prerelease. Update [RELEASE_NOTES.md](RELEASE_NOTES.md) in the release commit. Otherwise the release uses the commit title. Restrict write access to main and store the 32-byte random signing seed as standard Base64 in the Actions secret `PIGDESK_SIGNING_SEED`. Keep an offline backup. Never commit private keys, tokens, real account details or device state.
