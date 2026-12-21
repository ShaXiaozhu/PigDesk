## 简体中文

- 优化远程桌面无损编码。首块和后续分块遇到连续 8 个相同像素时可一起处理，保持分辨率、画质设置和传输格式不变。
- 中继试线时，如果小帧的等待主要发生在首块到达前，收齐后会更早开始下一次测量。大帧和回传拖慢的样本仍保留原有间隔。
- 自动试线连续四次测得当前线路整帧提交均在 50 毫秒以内时，保留当前线路。手动测试仍可比较其他节点。
- 建议 Android 和 Windows 同时更新。此次托管环境公开中继测试中，80 次整帧解码均超过 50 毫秒。公开中继测试测到整帧解码完成。中国移动手机控制电信电脑的触控到真机整帧显示仍待验证，尚未确认达到 50 毫秒目标。

## English

- Lossless encoding now handles runs of eight identical pixels together on both the first and subsequent strips. Resolution, quality settings and wire format are unchanged.
- Relay trials can start the next measurement sooner when most of a small frame's delay precedes the first block. Large frames and slow transfers retain conservative spacing.
- Automatic trials keep the current route when all four complete frame submissions take 50 ms or less. Manual comparisons remain available.
- Update both Android and Windows. All 80 hosted public relay samples took over 50 ms to decode the full frame from request. Public relay tests end at full decode. The 50 ms touch-to-display target remains unverified on physical devices over China Mobile and China Telecom.
