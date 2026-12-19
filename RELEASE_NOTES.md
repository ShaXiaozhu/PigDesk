## 简体中文

- 远程滚动网页和文档时，复用已移动的画面，对新露出的文字和分散变化的小块尝试无损 RGB 编码。保留原分辨率和 JPEG 质量，复杂内容仍可使用原编码。
- 高延迟中继上，连续收到稳定回包后可提前发送更多小更新，减少等待上一批画面的停顿。在途数据量受限，出现排队时收紧发送。
- 双端协同试测扩展到东京、新加坡、洛杉矶和西雅图。长延迟时自动比较更多方向的线路，仍需两次可比整帧显示明显改善才自动切换。可用节点取决于两端的 Tailscale 中继地图，本版没有新建服务器。
- 建议两端升级至 0.1.158，启用低延迟自适应、自动选路和软件解码，测速时暂停录屏。公网效果随运营商和时段变化，中国移动手机控制中国电信电脑的真机体验尚未验证。

## English

- When scrolling pages and documents, PigDesk reuses shifted pixels and tries lossless RGB encoding for newly exposed text and scattered changes. Resolution and JPEG quality stay unchanged. Complex content can still use the original codec.
- On high-latency relays, stable acknowledgments allow more small updates to be sent without waiting for the previous batch. In-flight bytes are limited and the sender backs off when queues grow.
- Coordinated route trials now include Tokyo, Singapore, Los Angeles and Seattle. On slow paths, automatic selection compares more regions and still requires a clear improvement across two comparable full frames before switching. Availability depends on both devices’ Tailscale relay maps. No new servers were deployed.
- Update both ends to 0.1.158, enable adaptive low latency, automatic routes and software decoding, and pause recording during tests. Public network performance varies by carrier and time. A physical China Mobile phone controlling a China Telecom PC has not been verified with this build.
