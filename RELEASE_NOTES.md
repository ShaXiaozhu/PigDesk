## 简体中文

- 选中电脑后立即通知网络服务准备连接，首秒每 24 毫秒检查一次进度，随后恢复到 80 毫秒。
- 轻点、双击、文字提交和画质设置各自合并写入，保持按键顺序。拖动轨迹继续逐点发送。
- Windows 端在 JPEG 局部刷新模式下，桌面静止时收到输入可提前采集。连续小块更新最多允许 4 块等待确认，整帧和大块更新仍受两帧窗口限制。建议两端同步升级。

## English

- Wake the network service on computer selection. Check readiness every 24 ms for the first second, then every 80 ms.
- Send each tap, double tap, text commit or settings change in a single ordered write. Keep individual drag events.
- On Windows, input can trigger earlier capture on an idle desktop in JPEG patch mode. Allow up to four small patches in flight, returning to the two-frame limit after a larger update. Update both clients for all changes.
