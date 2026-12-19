## 简体中文

- 低延迟自适应 JPEG 模式下，带渐变的桌面分块可使用无损 PNG 横向差分压缩。保持所选分辨率和 JPEG 质量，实际节省的流量取决于画面内容。
- 两端升级至 0.1.149 后，手机解码超过一半画面时可回报进度。中继传输稳定且剩余数据量受控时，电脑可提前采集下一帧。检测到拥塞或进度过慢时仍等待完整确认。
- 开启性能监控后，在远控设置里可查看最近最多 64 个匹配输入的分块帧耗时，分别统计输入至首块到达、收齐和提交的中位数及 P95。数据仅保留在当前会话，排除手动整帧测试，不包含屏幕实际显示时间。

## English

- Adaptive low-latency JPEG mode can use lossless PNG horizontal prediction for desktop bands with gradients. Selected resolution and JPEG quality stay unchanged. Traffic savings depend on screen content.
- With both ends on 0.1.149, the phone can report progress after decoding more than half a frame. On stable relay links with limited outstanding data, the computer can capture the next frame early. It still waits for full acknowledgment when congestion is detected or progress is slow.
- Enable the performance monitor and open session settings for median and P95 times from input to first band, final byte and frame submission for up to 64 recent input-matched banded frames. Samples stay in the current session and exclude manual full-frame tests and physical display time.
