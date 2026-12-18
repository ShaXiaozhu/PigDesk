## 简体中文

- 两端升级后，控制端会把画面设置与认证响应一起发出，减少连接时先传默认画面、再切换到所选分辨率的等待。仍须通过验证才能接收桌面。
- 开启低延迟自适应后，较大的 JPEG 首帧及中继或慢连接上的大幅整屏更新可分段显示。每段沿用所选分辨率和 JPEG 质量，整帧只需一次确认。首屏未到达的区域会暂时显示为黑色。
- 对可压缩的分段和局部更新，额外的无损压缩至少节省 6% 时才采用。录像和 H.264 继续使用原传输方式。实际延迟取决于网络。

## English

- With both ends updated, the controller sends display settings alongside the authentication response to avoid waiting for a default image before switching to the requested resolution. Desktop access still requires verification.
- Adaptive low latency can display large first JPEG frames and large full-screen updates on relayed or slow links in bands. Each band keeps the selected resolution and JPEG quality, with one acknowledgment per frame. Areas of the first frame still in transit appear black.
- Bands and partial updates use additional lossless compression only when it saves at least 6%. Recording and H.264 keep their existing transport. Actual latency depends on the network.
