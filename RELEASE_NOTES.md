## 简体中文

- 自动选路和手动测试现在可请求两端共同试用各自中继地图允许的全部官方区域。软件按区域择优，实际节点由网络决定。直连仍优先。
- 在自动模式下点“测试线路”，可比较当前会话的整帧回传。前两次都在 50 毫秒内的线路追加两次测试，四次都达标才显示“4/4 ≤ 50 ms”。计时从发出请求到整帧解码就绪，不含屏幕实际刷新。快速线路缩短连续测试间隔，慢线路和大画面保留较长间隔。
- 中继空闲时更早采集点击后的画面。首块保持快速编码，后续适合无损 RGB 的画面块加强压缩。切回最近页面时，两端可复用内容完全一致的独立画面块，减少重复编码和解码。缓存仅在当前会话内使用，测速强制获取新画面。分辨率和 JPEG 质量不变。
- 建议两端都升级至 0.1.159，使用低延迟自适应、软件解码和自动选路，测速时暂停录屏并保持画面稳定。线路、带宽与设备影响结果，无法保证 50 毫秒。中国大陆、香港、台湾出口以及移动手机控制电信电脑的实体设备组合尚未验证。

## English

- Automatic routing and manual tests can now request coordinated trials across all official regions allowed by both relay maps. PigDesk selects a region. The network determines the actual endpoint. Direct connections remain preferred.
- In automatic mode, tap Test routes to compare full frames in the current session. Routes with two samples at or below 50 ms get two more tests. Only four successful samples within the target earn “4/4 ≤ 50 ms”. Timing runs from request to complete frame decode, excluding physical display refresh. Fast routes can repeat tests sooner, with longer intervals for slow routes and large frames.
- Idle relays capture click responses earlier. The first strip keeps fast encoding and later eligible RGB strips use denser lossless compression. Returning to a recent page can reuse identical independent strips on both devices to avoid repeated encoding and decoding. Caches stay in the session. Tests force fresh frames. Resolution and JPEG quality are unchanged.
- Update both devices to 0.1.159, use adaptive low latency, software decoding and automatic routes, pause recording and keep the screen stable during tests. Routing, bandwidth and hardware affect results. A 50 ms response is not guaranteed. Mainland China, Hong Kong and Taiwan egress and a physical China Mobile phone controlling a China Telecom PC remain unverified.
