## 简体中文

- 低延迟自适应模式下，电脑发送整屏 JPEG 分块时可提前编码下一块，减少慢连接上的分块间等待。最多提前处理一块，保持发送顺序。
- 支持无损 PNG 的两端可对文字和纯色区域使用精确索引色，减少部分中继画面的传输量。超过 256 色时保留原编码选择。分辨率和 JPEG 质量不变，H.264 沿用原流程。
- 建议两端同时升级。实际响应仍受中继路线、带宽和设备性能影响。

## English

- In adaptive low-latency mode, the host can encode the next full-screen JPEG band while sending the current one, reducing gaps on slow links. It prepares at most one band ahead and preserves delivery order.
- When both ends support lossless PNG, text and flat areas can use exact indexed colors to reduce data on some relayed screens. Regions with more than 256 colors retain the previous encoding choices. Resolution, JPEG quality and H.264 behavior remain unchanged.
- Update both ends for best results. Relay routing, bandwidth and device performance still affect response times.
