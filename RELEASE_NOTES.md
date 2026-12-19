## 简体中文

- 直连退回中继时，控制端会提前重试直连。Android 控制端会在连接期间检查可用网络地址的变化，切换 Wi‑Fi 与移动网络后可更早发起探测。
- 中继画面确认延迟过高时，被控端会提前检查路径。连续两次探测过慢或失败时，客户端会请求内置 Tailscale 重新发现网络，并限制重复请求频率。实际路径仍由 Tailscale 选择，能否恢复直连取决于两端网络。
- 低延迟自适应和画质设置保持不变。性能监控可显示路径探测返回的 DERP 区域代码。建议两端都升级至 0.1.151，以启用双向优化。

## English

- When a direct connection falls back to relay, the controller retries direct discovery sooner. During a connection, Android controllers check for changes in available network addresses to probe sooner after switching between Wi‑Fi and mobile data.
- The host checks the path sooner when relay frame acknowledgments are slow. After two consecutive slow or failed probes, the client requests network rediscovery from embedded Tailscale and limits repeated requests. Tailscale still selects the path, and direct connectivity depends on both networks.
- Adaptive low-latency and image quality settings are unchanged. The performance monitor can show the DERP region code returned by the path probe. Update both ends to 0.1.151 for improvements in both directions.
