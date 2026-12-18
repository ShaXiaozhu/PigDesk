## 简体中文

- 连接已核验的电脑时，PigDesk 会在后台探测直连路径。尚未直连时逐步降低重试频率，保留可用的中继连接。能否直连取决于两端网络。
- 性能监控新增「路径探测」，显示独立小包的往返时间。「会话往返」仍反映远控会话内的响应。两者都不代表点击到画面上屏的完整耗时。
- JPEG 模式下，光标、文字等分散变化可以打包成一张小图发送，无需重传中间的大块静止区域。大面积变化时沿用原来的刷新方式。
- 建议两端同步升级以启用分块打包。旧客户端、录像和 H.264 会话继续使用原有画面格式。

## English

- PigDesk now probes for direct paths in the background when connecting to a verified computer. Retries slow down if a direct path is unavailable, and the relay remains usable. Connectivity depends on both networks.
- The performance overlay now shows the round trip of a separate small path probe alongside session response time. Neither measures the full delay from input to display.
- In JPEG mode, scattered cursor and text changes can travel in one small image without retransmitting the unchanged area between them. Larger changes use the existing refresh method.
- Update both ends to enable tile packing. Older clients, recording and H.264 sessions retain their existing frame format.
