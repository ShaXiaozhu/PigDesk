## 简体中文

- 两端升级后，中继整屏刷新可将首块从 96 行缩至 80 行，后续无损 RGB 块按列排列背景和颜色变化标记，减少文字界面的传输量。分辨率和 JPEG 质量不变，旧版设备继续使用原格式。
- 低负载、无积压的中继会话收到单次点击时，可提前采集画面。连续三次匹配操作的整帧首块等待达到 120 毫秒，或一次收齐用时达到 500 毫秒时，会在空闲后尝试重新选路。仍按两端整帧表现选路，保留手动选择。
- Android 更频繁地检查网络变化。Wi-Fi 和移动网络切换后，直连地址刷新不再受原网络一分钟冷却的限制。网络连续变化时仍限制刷新频率。
- 建议两端升级到 0.1.161，使用低延迟自适应、软件解码和自动选路，测速前暂停录屏。本版没有新增中国大陆中继。国内公网探针无法验证移动手机控制电信电脑的实际显示延迟，不能保证在 50 毫秒内完成。

## English

- With both devices updated, eligible full refreshes over a relay can send 80 rows in the first strip instead of 96. Later lossless RGB strips group background and color-change markers by column to reduce traffic on text screens. Resolution and JPEG quality are unchanged. Older devices keep the previous format.
- On a lightly loaded relay with an empty queue, an isolated click can trigger earlier capture. Three consecutive input-matched full frames with first-strip waits of at least 120 ms, or one taking at least 500 ms to arrive, can trigger an idle route check. Selection still compares full frames across both devices and respects manual choices.
- Android checks network changes more frequently. Switching between Wi-Fi and mobile data can refresh direct connection addresses during the previous network’s one-minute cooldown. Repeated changes remain rate-limited.
- Update both devices to 0.1.161, use adaptive low latency, software decoding and automatic routing, and pause recording before testing. This build adds no mainland China relay. Public network probes cannot verify actual input-to-display latency for a China Mobile phone controlling a China Telecom PC. A 50 ms response is not guaranteed.
