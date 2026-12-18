# PigDesk

[简体中文](README.md) · [繁體中文](README.zh-Hant.md) · [English](README.en.md)

用 Android 手机或另一台 Windows 电脑，远程操作你自己的 Windows 主屏幕。PigDesk 内置 Tailscale，无需另装 VPN 客户端，也无需在路由器上开放端口。

[下载与更新记录](https://github.com/ShaXiaozhu/PigDesk/releases) · [构建状态](https://github.com/ShaXiaozhu/PigDesk/actions/workflows/clients.yml)

| 平台 | 发布文件 | 用途 |
| --- | --- | --- |
| Windows x64 | `PigDesk-windows-x64.zip` | 控制其他电脑，或作为被控端 |
| Android arm64 | `PigDesk.apk` | 控制 Windows 电脑 |

## 第一次连接

1. 两端下载同一版本。Windows 请完整解压到独立、可写的目录，运行 `pigdesk.exe`。Android 安装 APK 后按系统提示确认。
2. 两端登录同一个个人 Tailscale 账号。在被控电脑上打开「我的设备」，设置至少 10 个字符的独立访问密码，开启「接收同账号设备连接」。
3. 在主控端选择「在线电脑」，点选目标，输入访问密码并选择「保存并连接」。手机也可以扫描被控端显示的配对二维码。
4. 点击、拖动或使用滚动模式操作主屏幕。工具栏可以发送文字或特殊按键。断开会话后，可以从地址簿重新连接。

## 语言与更新

点击主页右上角的地球图标，选择跟随系统、简体中文、繁体中文或 English。选择保存在当前设备，切换无需重启。系统语言不在支持范围时使用英语。

在主页点击「检查更新」即可下载，无需 GitHub 令牌。Windows 校验 Ed25519 签名后替换文件并重启。Android 核对包名、版本和签名证书后由系统确认安装。

**从 0.1.118+1 迁移** 请在两端手动下载本次更新。旧版只识别带构建后缀的版本号，安卓还限定了旧文件名。Android 沿用签名，可覆盖安装。Windows 请从托盘退出旧版，再完整解压新包。更早的临时签名包若发生签名冲突，先备份数据并确认可重新登录，再考虑卸载。卸载会清除本地数据。

## 设备与隐私

- 只有同账号的个人设备可申请连接。默认使用 Tailscale 私网 TCP 32118，访问策略需要允许这条连接。在线状态只表示设备在网，目标还需运行 PigDesk 并允许接收。
- 地址簿支持搜索、备注、删除和恢复。删除会阻止该设备访问本机并清除已保存的密码。记录仅在本机生效。设备遗失时，请从 Tailscale 管理端撤销设备并更换访问密码。
- Windows 使用 DPAPI，Android 使用 Keystore 保护快捷登录。只在可信设备保存密码。不要共享网络状态目录。
- Windows 关闭主窗口后仍在托盘运行。需要停止共享时，点击「立即停止」或关闭接收。右键托盘图标可退出。

## 能力边界

实验版本使用 PD2 协议、随机挑战验证及本机回环通信。仅支持主屏幕，JPEG 长边最多 1280 像素，上限 18 FPS，最多两帧在途。直连或中继路径会影响延迟。暂不支持音频、文件传输、锁屏登录、提权、安全桌面、系统服务或复杂组合键。尚未经独立安全审计，请保留其他恢复电脑的方式。

## 构建与发布

GitHub Actions 使用 Flutter 3.29.3、Go 1.25.5 和 Python 3。Windows 需要 Visual Studio C++、MinGW，Android 构建机需要 Linux、JDK 17、Android SDK 35 和 NDK 27.2.12479018。按工作流配置环境，指定 `VERSION` 和 `GITHUB_OUTPUT` 后运行 `python tools/build.py`。中间包仅用于测试。

正式仓库的 main 分支在双端验证通过后签名并发布预发布版。发布提交应同步更新 [RELEASE_NOTES.md](RELEASE_NOTES.md)，未更新时使用提交标题。保护主分支写权限，将 32 字节随机种子以标准 Base64 保存在 Actions 密钥 `PIGDESK_SIGNING_SEED` 中并离线备份。禁止提交密钥、令牌、真实账号和设备状态。
