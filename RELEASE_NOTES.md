## 简体中文

- 在低延迟自适应中继会话中，已有多个小块更新等待确认时，点击、滚动和键盘操作可提前触发一次小范围画面回传。检测到队列增长或更新过大时仍等待确认。分辨率和 JPEG 质量不变。
- 两端升级后，在 JPEG 模式打开性能监控，可查看最近最多 64 个有效样本的输入至下一帧提交时间（P50、P95 和样本数）。检测到路径切换时重新统计。连续输入以采集前最后一次为准，结果不代表应用处理完成或屏幕已实际显示。
- 实际速度仍取决于两端网络、设备和中继路线。建议控制端和被控端同时升级。

## English

- In adaptive low-latency relay sessions, clicks, scrolling and keyboard input can trigger a small screen update while earlier patches await acknowledgment. The host still waits when queues grow or the update is too large. Resolution and JPEG quality are unchanged.
- After updating both ends, enable the performance monitor in JPEG mode to see input-to-next-frame submission times for up to 64 recent valid samples (P50, P95 and count). Statistics reset on detected route changes. Only the last input before capture is measured. This does not confirm application completion or physical display.
- Performance still depends on both networks, devices and relay routing. Update both the controller and the host.
