## 简体中文

- 修复「测试线路」长时间没有反馈、部分节点失败后难以判断结果的问题。获取目录后逐项显示测速结果，HTTPS 扫描最多约 6.5 秒。未完成的项目显示为横线，已测通的结果保留。地区旁的 × 数字表示目录中的可用候选节点数。
- 线路来自内置网络的官方中继目录，增加同地区备用节点探测，支持同时尝试系统域名解析和目录提供的 IPv4、IPv6 地址。直连仍优先，手动首选仍可用。
- 中继自动模式下，点击「测试线路」或检测到持续缓慢时，先用本机 HTTPS 往返筛选，再对当前线路及最多两条候选线路分别请求两次整帧。以从请求到解码就绪较慢的一次比较，至少快 25 毫秒且改善 10% 才更换首选。整帧比较另需时间和流量，可点击地区手动接管。
- 两端建议升级至 0.1.153。整帧比较需要低延迟自适应、软件解码且未录屏，无需开启性能监控。保持画质和分辨率设置。实际节点及跨运营商延迟取决于网络条件。

## English

- Fixed long waits without feedback in Test routes and clarified partial failures. Results now appear progressively after map retrieval. The HTTPS scan takes up to about 6.5 seconds. Unfinished entries show a dash and successful results remain available. × shows the number of eligible nodes in a region.
- Routes come from the embedded network's official relay map. PigDesk checks alternate nodes in each region and can try system DNS alongside advertised IPv4 and IPv6 addresses. Direct paths still take priority and manual preference remains available.
- In automatic relay mode, Test routes or persistent slowness triggers local HTTPS shortlisting, then two full frames on the current route and up to two alternatives each. The slower request-to-decode time must improve by at least 25 ms and 10% to change preference. Frame comparisons take extra time and data. Tap a region to take manual control.
- Update both devices to 0.1.153. Frame comparisons require low-latency adaptive mode, software decoding and no recording. The monitor can stay off. Quality and resolution settings are unchanged. Actual relay choice and cross-carrier latency depend on network conditions.
