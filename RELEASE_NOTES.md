## 简体中文

- 两端升级并开启低延迟自适应后，JPEG 模式会为文字和大面积纯色区域尝试无损 PNG。回包持续稳定且足够快时会停止额外编码。整屏分段只有在比原传输方式至少节省 6% 时才切换。所选分辨率和 JPEG 质量保持不变，录像和 H.264 沿用原流程。
- 中继或慢连接上，连续的小块更新可以更早发出。检测到队列增长时会收紧发送窗口，避免旧画面积压。
- 等待画面确认时仍可回传普通箭头位置、输入框检测结果和会话探测回复。同一连接上已经排队的数据和网络往返仍会影响响应时间。

## English

- With both ends updated and adaptive low latency enabled, JPEG mode tries lossless PNG for text and large flat areas. The host stops the extra encoding after sustained fast acknowledgments. Full-screen bands switch only when they save at least 6% over the previous transport. The selected resolution and JPEG quality stay unchanged. Recording and H.264 retain their existing behavior.
- Small bursts of patches can be sent sooner on relayed or slow connections. The sender tightens its window when the queue grows to limit stale updates.
- Standard arrow positions, text-field detection results and session probes can now be returned while waiting for video acknowledgments. Data already queued on the same connection and network round trips still affect response time.
