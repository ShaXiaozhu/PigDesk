## 简体中文

- 在 JPEG 低延迟自适应模式下，优先发送整帧的第一块，后续分块并行编码并按顺序发送。部分多色界面可使用更小的无损 PNG。分辨率和 JPEG 质量设置保持不变。
- 两端升级后，连续分块整帧中逐字节相同的区域可以复用，减少重复编码、传输和解码。缺少上一帧或布局改变时仍发送完整内容。等待确认期间，Windows 端会跳过无法立即发送的整帧预览编码。
- 性能监控新增上次分块整帧的接收时长与传输量。计时从读到首块包头开始，到读完最后一块结束，包含中间分块的处理等待，不包含首包到达前的网络等待。实际效果取决于网络、设备和画面内容。

## English

- Adaptive low-latency JPEG mode prioritizes the first band of a full frame, then encodes later bands in parallel and sends them in order. Some multicolor screens can use smaller lossless PNGs. Resolution and JPEG quality settings are unchanged.
- With both ends updated, consecutive banded frames can reuse byte-identical regions to avoid repeated encoding, transmission and decoding. Missing references or layout changes require a full refresh. Windows skips encoding speculative full frames that cannot be sent while waiting for acknowledgment.
- The performance monitor shows the last banded frame's receive duration and transfer size. Timing runs from reading the first band header to reading the final byte, including intermediate processing waits and excluding network delay before the first header. Results depend on the connection, devices and screen content.
