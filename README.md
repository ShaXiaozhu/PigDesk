# PigDesk

支持 Android 控制 Windows 及两台 Windows 电脑互控的远程桌面原型。在 RustDesk 的 Flutter 客户端内加载 Go 动态库，通过 tsnet 把远程桌面连接放进用户自己的 Tailscale 网络。无需单独启动 Tailscale 应用，也不接管系统默认路由。

**开发预览 · 仅供测试。** 提供网络库、RustDesk 源码补丁、扫码界面和完整客户端构建流程。尚未完成跨网真机测试。暂不适合无人值守或生产部署。

## 地址簿和可访问的设备

Windows 和 Android 首页的地址簿显示同账号 Windows 电脑，在线优先。「可访问的设备」只显示 Tailscale 标记为在线的 Windows 电脑。在线状态无法保证远程桌面可用，点击连接时还会检查 PigDesk 的私网通道。「我的设备」将手机等节点折叠在「其他设备」中。

- 在设备右边点「⋮」可以编辑备注、查看原名、IP 和设备编号。备注留空恢复原名。搜索支持备注、名称、IP 及编号。
- 备注和删除记录按本机身份及远端设备编号保存在本机，三个入口共用。不同客户端不会同步。重装生成新节点时按新设备处理。
- 「删除设备」确认后会在本机移除该设备、清除对应快捷登录并断开相关 PigDesk 私网连接。对方也不能再通过本机的 PigDesk 私网通道连接。原生数字 ID、其他客户端和 Tailscale 账号中的设备不受影响。
- 从「我的设备 → 已删除」可恢复仍在同账号网络中的设备，密码需重新保存。若要从整个网络移除旧节点，请通过「设备详情」进入 Tailscale 管理控制台，核对 IP 后执行移除。

## 使用 Tailscale 账号连接

1. 在 Windows 首页点「Tailscale · 我的设备」，在 Android 首页点「设备」，或从设置的账号入口进入。点「使用 Tailscale 登录」并在系统浏览器授权。首次登录后，打开应用时会尝试恢复组网。请勿复制应用支持目录下的 `pigdesk-network`。
2. 在每台被控 Windows 电脑的定制版安全设置中启用「允许 IP 直接访问」，端口用 21118，配置固定密码并选择允许密码验证的审批模式。确认 21118 只监听 127.0.0.1。请勿在原版上启用，也无需在路由器或云防火墙开放 21118 或 32118。
3. 保持被控电脑上的 PigDesk 运行、登录，并打开「接收同账号设备连接」。默认开启。无需逐台点击允许或切换控制方向。仅允许正常有效的同账号个人设备，排除共享和标签设备。两端必须在同一私网且访问策略允许私网 TCP 32118。设备列表来自 Tailscale，普通 Tailscale 节点也可能显示，远控需对应电脑运行本版 PigDesk。手机仅可控制电脑。
4. 在主控设备点选电脑，核对名称和编号，首次输入该电脑固定密码并点「保存并连接」。也可选「手动验证」跳过保存。密码提交时即保存，如输错，请通过「管理密码」修改或清除。每台主控设备独立保存各台电脑的密码。Windows 使用当前用户的 DPAPI，Android 使用 Keystore 保护密钥。只在可信设备保存，解锁本机的人可能直接访问你的电脑。请勿在临时回环地址的原版弹窗勾选记住密码。
5. 手机可选一台启动后自动连接的电脑。切回前台不会强制建立新会话。暂停接收会断开本机的私网入站连接，不影响发往其他电脑的通道。退出 Tailscale 账号会清除本机快捷登录。设备遗失时在 Tailscale 管理页撤销设备，并更改涉及的固定密码。
6. 设备列表和私网通道替换了原设置页的账号登录流程，保留原版数字 ID 入口。原版 ID 和手动选择的中继回退独立于同账号校验。回退时不会自动携带 PigDesk 保存的密码。私网握手只验证通道，桌面仍由电脑验证。

**版本要求** 两端须使用同版 PigDesk。PD1 私网握手与早期纯 TCP 转发原型不兼容。界面所示握手时间包含建连开销，无法等同于画面延迟。Android 远程桌面模式下，当解码队列还有至少三项时，仍解码参考帧，但减少旧画面的渲染，持续积压时每 100 毫秒允许一次绘制。私网桌面会话以 20 FPS、较低画质启动，可在会话里调整。接收端确认画面包后，发送端再继续取帧，目标为最多 4 帧在途，保留原有超时处理。中继路径、带宽和丢包仍会影响实际效果。

内置网络可能走直连或 Tailscale 中继，界面显示的是节点当前路径提示，不能替代实际画面延迟测试。桌面端看到的是回环来源，不能依赖来源 IP 区分手机。

## 客户端构建

[客户端流水线](https://github.com/ShaXiaozhu/PigDesk/actions/workflows/clients.yml) 使用独立工作目录检出指定上游代码、应用补丁、生成 Flutter/Rust 绑定并构建 Android arm64 和 Windows x64。主分支的自动构建将测试包保存至[私有 Release 草稿](https://github.com/ShaXiaozhu/PigDesk/releases)，不公开发布。手动运行可选择平台及是否保存。草稿创建早于编译完成，请检查对应任务的上传步骤是否成功。可用 PowerShell 的 `Get-FileHash -Algorithm SHA256 文件名` 核对上传日志中的 hash。Windows 目标是便携 ZIP，需完整解压，不能只取 EXE。APK 用临时调试密钥，不能作为正式更新包。Android 使用独立应用 ID `io.github.shaxiaozhu.pigdesk.directory`，Windows 尚未隔离所有 RustDesk 配置和服务，建议在独立测试环境验证。

## 构建和验证

测试基线为 [RustDesk 1.4.4](https://github.com/rustdesk/rustdesk/tree/7d06de00fb29fcc2cfc93a722a1fe506923b1f74) 和 [tsnet](https://github.com/tailscale/tailscale/tree/v1.90.6/tsnet)。这里维护差异，不复制整个上游仓库。

Linux 构建机需要 Go 1.25、Python 3、GCC、MinGW-w64、Android NDK 和 Flutter 3.24.5。设置 ANDROID_NDK_HOME 指向 NDK 根目录。首次构建需联网获取模块。尚未提交完整依赖锁文件。

```bash
bash ci.sh
bash overlay/test-flutter.sh
bash build-native.sh windows-amd64
bash build-native.sh android-arm64
```

- `ci.sh` 执行 Go 竞态检查与测试、静态检查、Linux 共享库编译、上游文件补丁检查和 C 接口冒烟测试。
- Flutter 测试使用替代的 connect 函数，仅检查独立对话框。完整项目还需 RustDesk 的 Rust、Flutter 桥接代码和各平台工具链。
- [GitHub Actions](https://github.com/ShaXiaozhu/PigDesk/actions/workflows/build.yml) 默认只验证。手动运行勾选 export_libraries 可尝试保存动态库一天，受账户存储额度限制。动态库不能作为安装包使用。

### 组装开发源码

在 PigDesk 根目录执行以下命令，先完成上面的原生构建。只向独立干净的上游工作树应用一次补丁。

```bash
set -e
git clone --branch 1.4.4 --depth 1 --recursive https://github.com/rustdesk/rustdesk.git ../rustdesk-pigdesk
test "$(git -C ../rustdesk-pigdesk rev-parse HEAD)" = 7d06de00fb29fcc2cfc93a722a1fe506923b1f74
python3 overlay/apply.py ../rustdesk-pigdesk
install -Dm755 out/libpigdesk.so ../rustdesk-pigdesk/flutter/android/app/src/main/jniLibs/arm64-v8a/libpigdesk.so
```

沿用上游 [构建说明](https://github.com/rustdesk/rustdesk/blob/1.4.4/README.md) 编译修改后的源码。Android 仅以 arm64-v8a 为目标。Windows x64 通过 package_windows.py 读取 Cargo 报告的实际 DLL 位置并校验 ZIP，手动组装时将 out/pigdesk.dll 放在主程序旁。请使用隔离测试设备，当前补丁没有完成正式签名和升级迁移。不要覆盖现有客户端。

## 验收清单

- [ ] Windows 检查 21118 只监听 127.0.0.1。同网其他账号不能使用 PigDesk 私网通道，同账号两台电脑均能发起及接收连接。
- [ ] Android 和 Windows 首次登录、重新打开、切换网络和撤销设备测试。撤销时活动连接应关闭。
- [ ] 固定电脑分辨率、画质与帧率，用手机移动数据和电脑固定宽带分别测试原始中继、内置直连、内置中继。各操作 20 次，在电脑和手机同框录像里统计电脑变化到手机显示的中位数和第 95 百分位数。单独记录点击到电脑变化时间，不用 FPS 代替延迟。
- [ ] 发布前检查应用签名、依赖安全更新、状态文件保护、开源许可与对应源代码交付。上游 RustDesk 使用 AGPL-3.0，Tailscale 及其依赖遵循各自许可。

尚未实现无人值守自动授权、会话中无缝切换、正式签名和升级迁移。

### PigDesk 版本与更新

Windows 文件属性、Android 应用版本、关于页及发布标签共用客户端工作流的版本号 `0.1.构建序号+尝试次数`。远程桌面协议保留其原有版本以维持兼容。检查更新仅查询本仓库最近 100 条发布记录，按平台匹配完整上传的安装包，跳过草稿，包含已发布的预览版。不会自动执行下载文件。

当前仓库为私有，匿名 API 无法比较私有版本。请在「关于 → 检查更新」打开项目发布页，使用有权限的 GitHub 账号查看。浏览器登录状态不会传给客户端。测试草稿只能由有权限的用户查看。临时签名的 Android 包无法保证覆盖安装。

可在「检查更新 → 私有更新设置」中选择配置仅限本仓库、Contents 只读的 GitHub 细粒度令牌以比较已发布版本。令牌只传给 api.github.com，不跟随重定向。应用会验证接口能否读取，权限范围由用户在 GitHub 控制。Android 使用 Keystore、Windows 使用 DPAPI 加密保存。清除本机令牌或退出 PigDesk 账号会清除本机副本。未设置时可直接打开浏览器查看，不影响 Tailscale 远控。

## CircleCI 自动归档

主分支的 Android 和 Windows 作业分别生成二进制及 SHA-256 文件。版本沿用第 11 条流水线对应 0.1.17+1 的编号规则，流水线序号加 6，重试同一流水线不增加版本号。

两个平台均成功后，独立的 upload-draft 作业将两个文件写入 ShaXiaozhu/PigDesk 私有 Releases 草稿。脚本会复核仓库可见性、提交、草稿状态、文件大小和 GitHub 返回的 SHA-256，不公开发布，不删除或替换冲突附件。失败时在原工作流中选择 Rerun failed jobs，仅重试失败的任务。工作区过期或重编译导致文件变化时，使用新的流水线版本。

仅 upload-draft 使用 pigdesk-release 上下文。限制为 PigDesk 项目、main 分支、禁用 SSH 调试与 API 触发。GitHub 细粒度令牌只选择本仓库，授予 Contents 读写，保存在上下文变量 PIGDESK_RELEASE_TOKEN 中。令牌到期前在 GitHub 轮换并更新 CircleCI，切勿将值放入仓库、聊天、构建日志或客户端。该权限也能改写仓库内容，必须限制主分支及流水线配置的修改权限。私有草稿不会出现在客户端正式版本更新检查中。
