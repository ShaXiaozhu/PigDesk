<img src="branding/PigDesk.png" width="88" height="88" alt="PigDesk">

# PigDesk

[简体中文](README.md) · [繁體中文](README.zh-Hant.md) · [English](README.en.md)

用 Android 手机或另一台 Windows 电脑，远程操作你自己的 Windows 主屏幕。PigDesk 内置 Tailscale，无需另装 VPN 客户端，也无需在路由器上开放端口。

[下载与更新记录](https://github.com/ShaXiaozhu/PigDesk/releases)

| 平台 | 发布文件 | 用途 |
| --- | --- | --- |
| Windows x64 | `PigDesk-windows-x64.zip` | 控制其他电脑，或作为被控端 |
| Android arm64 | `PigDesk.apk` | 控制 Windows 电脑 |

## 第一次连接

1. 两端下载同一版本。Windows 请完整解压到独立、可写的目录，运行 `pigdesk.exe`。Android 安装 APK 后按系统提示确认。
2. 两端登录同一个 Tailscale 个人账号。新安装的 Windows 端会允许该账号下的其他个人设备查看和控制桌面。请只在自己信任的设备上登录。
3. 在手机或另一台电脑的「在线电脑」中选择目标，点击「连接」。也可以用手机扫描电脑「我的设备」中的二维码。若目标另设了访问密码，首次连接时输入并保存。
4. 点击、拖动或使用滚动模式操作主屏幕。工具栏可以发送文字或特殊按键。断开会话后，可以从地址簿重新连接。

## 语言与更新

点击主页右上角的地球图标，选择跟随系统、简体中文、繁体中文或 English。选择保存在当前设备，切换无需重启。系统语言不在支持范围时使用英语。

在主页点击「检查更新」即可下载，无需 GitHub 令牌。Windows 校验 Ed25519 签名后替换文件并重启。Android 核对包名、版本和签名证书后由系统确认安装。

**从 0.1.118 迁移** 请在两端手动下载本次更新。旧版只识别带构建后缀的版本号，安卓还限定了旧文件名。Android 沿用签名，可覆盖安装。Windows 请从托盘退出旧版，再完整解压新包。更早的临时签名包若发生签名冲突，先备份数据并确认可重新登录，再考虑卸载。卸载会清除本地数据。

## 设备与隐私

- 只有同账号的个人设备可申请连接。在线状态只表示设备在网，目标还需运行 PigDesk 并允许接收。
- 地址簿支持搜索、备注、删除和恢复。删除会阻止该设备访问本机并清除已保存的密码。记录仅在本机生效。设备遗失时，请从 Tailscale 管理端撤销设备并更换访问密码。
- Windows 使用 DPAPI，Android 使用 Keystore 保护快捷登录。只在可信设备保存密码。不要共享网络状态目录。
- Windows 关闭主窗口后仍在托盘运行。需要停止共享时，点击「立即停止」或关闭接收。右键托盘图标可退出。

## 能力边界

仅支持主屏幕，JPEG 长边最多 1280 像素，上限 18 FPS，最多两帧在途。直连或中继路径会影响延迟。暂不支持音频、文件传输、锁屏登录、提权、安全桌面、系统服务或复杂组合键。尚未经独立安全审计，请保留其他恢复电脑的方式。

## 常见问题

**电脑在线，为什么连不上？** 请检查两端是否为相同版本，以及电脑上的「接收同账号设备连接」是否已开启。旧版未设置密码的电脑升级后会保留暂停状态。此前已设置的访问密码继续生效。

**如何限制访问？** 在「我的设备」中加设密码，或暂停接收。关闭主窗口后电脑仍可被访问，完全退出请使用托盘菜单。

## 参考项目与致谢

- [RustDesk](https://github.com/rustdesk/rustdesk) 是早期版本的开发基础，也为远程桌面交互设计提供了参考。当前版本已独立实现桌面传输，不使用 RustDesk 连接服务。
- [Tailscale](https://github.com/tailscale/tailscale) 的 [tsnet](https://pkg.go.dev/tailscale.com/tsnet) 提供内置组网、设备发现和账号身份校验。
- [Flutter](https://github.com/flutter/flutter) 用于 Windows 和 Android 界面，[Go](https://github.com/golang/go) 用于网络连接和桌面传输。
- [qr_flutter](https://pub.dev/packages/qr_flutter) 生成设备二维码，[mobile_scanner](https://pub.dev/packages/mobile_scanner) 用于手机扫码。
