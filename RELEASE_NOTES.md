## 简体中文

- Android 检查更新优先使用系统网络，保留 GitHub API 和发布页两条查询路径。失败时分别显示原因，并可选择仅本次使用 Cloudflare 加密 DNS 重试。
- 手机远控页顶部设置按钮右侧新增横屏全屏快捷键，轻点和触控板移动时立即显示本地位置提示。
- 双端更新后，JPEG 远控可只传变化区域，局部刷新后定期用整帧同步。大范围变化、录像和旧版连接仍使用整帧。
- 增加低延迟自适应，持续拥堵时降低 JPEG 编码画质，传输恢复后逐步提升。可在首页设置或会话设置中关闭。

## English

- Android checks for updates through the system network first and retains GitHub API and release page fallbacks. Each failure shows its own cause. An optional encrypted DNS retry uses Cloudflare for this update only.
- Added a landscape fullscreen shortcut beside session settings on Android and immediate local feedback for taps and trackpad movement.
- Updated JPEG sessions send small changed regions with periodic full refreshes. Large changes, recording and older clients retain full frames.
- Adaptive low latency reduces JPEG quality during sustained congestion and restores it gradually. It can be turned off in home or session settings.
