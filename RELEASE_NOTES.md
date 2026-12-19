## 简体中文

- 在 JPEG 低延迟自适应模式下，对多色桌面尝试更紧凑的无损 PNG，保持所选分辨率和 JPEG 质量。节省的流量与实际画面有关。
- 两端升级后，如果连续整帧中的某个分块只有一小段宽度发生变化，可只回传该区域的无损图像。没有可靠参考帧时仍发送完整内容。
- 在远控设置中开启性能监控，选择“测试整帧回传”。两端需使用 0.1.148 或更高版本，开启低延迟自适应、使用 JPEG 并停止录像。测试通过当前连接请求一张完整画面，分别显示请求至首块到达、收齐和解码完成的耗时。结果仅在本机显示，不包含屏幕实际显示时间。

## English

- Adaptive low-latency JPEG mode tries denser lossless PNG compression for multicolor desktops while preserving the selected resolution and JPEG quality. Traffic savings vary with screen content.
- With both ends updated, a narrow change within a band of consecutive full frames can be sent as a lossless image of just that area. The host still sends complete content when a reliable reference is unavailable.
- Enable the performance monitor in session settings and choose “Test full-frame delivery”. Both ends need 0.1.148 or later. Use adaptive JPEG and stop recording. The test requests a complete frame over the current connection and reports time to the first band, final byte and completed decoding. Results stay on the local device and exclude physical display time.
