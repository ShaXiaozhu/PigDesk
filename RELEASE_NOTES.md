## 简体中文

- 滚动网页、拖动窗口时，开启「低延迟自适应」可根据回包速度调整 JPEG 和 H.264 的发送节奏。网络跟得上时最多允许 6 帧等待确认，出现积压时收紧。
- JPEG 局部刷新遇到持续拥堵时可临时降低传输分辨率，画面静止后恢复。不会改变电脑的屏幕分辨率，录像和 H.264 保持原有尺寸。
- 客户端已收到下一张完整 JPEG 时，可跳过过时整帧的解码。录像、局部更新和 H.264 参考帧保留原有顺序。
- 性能监控新增直连或中继状态。两端升级后还能查看电脑端采集编码和等待回包的峰值耗时，便于排查卡顿。

## English

- Adaptive low latency adjusts JPEG and H.264 delivery during scrolling and window dragging. Up to six frames can await acknowledgment when the link keeps up. The limit drops when frames start queuing.
- During sustained congestion, JPEG patch mode can temporarily reduce stream resolution and restore it when the desktop settles. The physical display, recordings and H.264 keep their original dimensions.
- Skip decoding a superseded JPEG when the next full JPEG is already buffered. Preserve recording order, incremental updates and H.264 references.
- The performance overlay shows direct or relayed connections. Update both clients to see peak host capture and encoding time and peak acknowledgment wait.
