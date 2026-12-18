## 简体中文

- Android 检查更新同时尝试 GitHub API 和发布页，复用正在进行的检查。若系统 DNS 失败，可手动选择加密 DNS 直连重试或打开官方发布页。
- 性能监控默认透明。首页设置可保存背景开关、八种颜色和文字、背景各自的不透明度。会话设置支持临时调整与预览。
- 连接等待期间每 80 毫秒检查一次就绪状态。触屏按下和拖动时本地显示位置提示，合并密集的非拖动指针移动。往返时间只取同一探测的首次回包。
- Windows 端减少静止桌面重复帧，给下一次 JPEG 局部变化留出传输空间。建议两端同步升级。

## English

- Check the API and releases page concurrently. Retry directly via encrypted DNS on request, or open the official releases page.
- Transparent monitor by default, with eight background colors, separate opacity sliders and live preview. Save defaults at home or adjust for one session.
- Poll readiness every 80 ms during connection, preview touch-down and dragging locally, coalesce unpressed pointer motion and ignore duplicate timing replies.
- Reduce idle JPEG repeat packets in partial-frame sessions. Update both clients for all improvements.
