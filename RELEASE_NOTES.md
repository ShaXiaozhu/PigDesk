## 简体中文

### 0.1.121 · 全新图标
- 启用白底、青蓝到紫色渐变的猪耳显示器图标。Windows 程序、任务栏、托盘、Android 桌面和双端主页统一使用新标识。
- 新增多尺寸图标，并在打包时检查双端主页图标是否完整。

### 0.1.120 · 登录即可连接
- 新安装的 Windows 端默认允许同一 Tailscale 个人账号下的设备连接。登录时自动打开授权页，随后即可选择在线电脑。
- 支持随时暂停接收、立即停止远控或加设访问密码。升级保留原有密码和暂停设置，旧版未设密码的电脑升级后需手动开启接收。
- 加强本机连接校验，更新远控协议。请将两端都升级到相同版本。

### 0.1.119 · 多语言与更新
- Windows 和 Android 支持简体中文、繁体中文和 English。默认跟随系统，手动切换立即生效并保存。设备管理、连接状态、远控工具栏、更新提示和托盘菜单均已适配。
- Android 安装包统一命名为 `PigDesk.apk`，应用 ID 与签名保持不变。版本号改为三段数字。0.1.118 及更早版本需要手动下载一次，新版支持应用内检查更新。
- 三语 README 补充了常见问题、参考项目与致谢。发布说明集中展示更新内容。

## English

### 0.1.121 · New identity
- The new blue-to-purple monitor icon appears on the Windows app, taskbar and tray, the Android launcher and both home screens.
- Added multiple icon sizes and build checks for the bundled home screen artwork.

### 0.1.120 · Connect after sign-in
- Fresh Windows installations accept connections from personal devices on the same Tailscale account by default. Sign-in opens the authorization page automatically. Select an online PC to connect.
- Pause access, stop a session or add a password at any time. Upgrades preserve existing passwords and paused settings. Previously unprotected PCs stay paused until you enable access.
- Strengthened local connection verification and updated the desktop protocol. Upgrade both devices to the same version.

### 0.1.119 · Languages and updates
- Windows and Android support Simplified Chinese, Traditional Chinese and English. The interface follows the system or remembers your selection. Device management, connection status, remote controls, update prompts and the tray menu are localized.
- The Android download is now `PigDesk.apk`. Its application ID and signing identity are unchanged. Versions now have three numbers. Clients on 0.1.118 or earlier require a one-time manual download before using in-app updates.
- All three README translations include troubleshooting and project credits. Release notes now focus on changes.
