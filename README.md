# PigDesk

Android 控制 Windows 的远程桌面原型。在 RustDesk 的 Flutter 客户端内加载 Go 动态库，通过 tsnet 把远程桌面连接放进用户自己的 Tailscale 网络。无需单独启动 Tailscale 应用，也不接管系统默认路由。

**开发预览 · 尚无可安装版。** 当前提供网络库、RustDesk 源码补丁、测试和构建脚本。原生库可编译不等于完整客户端已通过真机测试。暂不适合无人值守或生产部署。

## 工作方式

1. 在两端定制客户端点网络图标，主动启用组网。在系统浏览器分别授权加入同一个 Tailscale 网络。首次使用需要账号授权，设备状态保存在应用支持目录下的 `pigdesk-network`，请勿上传或复制该目录。
2. 在 Windows 定制版的安全设置启用直接 IP 访问，保留端口 21118。补丁将这个监听限制在 IPv4 回环地址。**不要在未修改的原版上照做**。无需在路由器或云防火墙开放 21118 或 32118。
3. 核对手机显示的本机编号，在电脑上选择该手机。手机端核对并选择电脑，点击连接桌面。仍需 RustDesk 密码或人工确认。测试时请使用人工确认，不要为临时回环地址保存密码。
4. 关闭面板保留当前选择。选择“断开并取消选择”撤销通道。退出进程后需重新启用并选设备。若要移除组网身份，在 Tailscale 管理页撤销该设备。

两端需要网络访问策略允许手机访问电脑的私网 TCP 32118。桌面端只接受一个已选设备的稳定节点 ID，使用 WhoIs 校验对端，再连接固定的 127.0.0.1:21118。手机仅在回环地址开临时端口供本机 RustDesk 使用。回环监听不是进程级隔离，本机其他应用也可能尝试访问，务必保留桌面验证。

用户可以继续在原有 RustDesk 界面用 ID 连接。当前不会自动切换到自建中继。内置网络可能走直连或 Tailscale 中继，界面显示的是节点当前路径提示，不能替代实际画面延迟测试。桌面端看到的是回环来源，不能依赖来源 IP 区分手机。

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

沿用上游 [构建说明](https://github.com/rustdesk/rustdesk/blob/1.4.4/README.md) 编译修改后的源码。Android 仅以 arm64-v8a 为目标。Windows x64 构建完成后将 out/pigdesk.dll 放在主程序旁。请使用隔离测试设备，当前补丁没有完成独立应用包名、签名和升级迁移。不要覆盖现有客户端。

## 验收清单

- [ ] Windows 检查 21118 只监听 127.0.0.1。未批准的另一台设备不能建立桌面会话。
- [ ] Android 和 Windows 首次登录、重新打开、切换网络和撤销设备测试。撤销时活动连接应关闭。
- [ ] 固定电脑分辨率、画质与帧率，用手机移动数据和电脑固定宽带分别测试原始中继、内置直连、内置中继。各操作 20 次，在电脑和手机同框录像里统计电脑变化到手机显示的中位数和第 95 百分位数。单独记录点击到电脑变化时间，不用 FPS 代替延迟。
- [ ] 发布前检查应用签名、依赖安全更新、状态文件保护、开源许可与对应源代码交付。上游 RustDesk 使用 AGPL-3.0，Tailscale 及其依赖遵循各自许可。

尚未实现扫码配对、跨重启自动选机、自动回退到自建服务器、视频过期帧处理和签名安装包。
