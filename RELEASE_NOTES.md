## 简体中文

- 优化低延迟自适应 JPEG 模式下的整帧编码。多核电脑可以并行处理前两个分块，多色文字区域在无损压缩结果足够小时跳过重复编码。保持所选分辨率和 JPEG 质量。
- 两端升级至 0.1.150 后，电脑可根据手机接收及解码进度，在部分高往返延迟的中继连接上提前采集下一帧。检测到积压或反馈过慢时仍等待完整确认。
- 两端升级后，小范围更新或滚动后的整帧刷新可复用未受影响且像素未变的分块。受影响的分块重新发送，手动整帧测试仍传输完整画面。
- 控制端减少接收整帧时的中途画面合成。实际延迟仍取决于网络和设备。

## English

- Adaptive low-latency JPEG mode can encode the first two bands in parallel on multicore computers and skip redundant encoding when multicolor text compresses well without loss. Selected resolution and JPEG quality stay unchanged.
- With both ends on 0.1.150, the computer can use phone receive and decode progress to capture the next frame earlier on some high-RTT relay paths. It still waits for full acknowledgment when queues grow or feedback is too slow.
- With both ends updated, a refresh after a patch or scroll can reuse unaffected bands with unchanged pixels. Touched bands are resent. Manual full-frame tests still transmit the complete image.
- The controller reduces intermediate compositing during full-frame delivery. Actual latency still depends on the network and devices.
