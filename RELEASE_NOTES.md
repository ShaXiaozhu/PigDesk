## 简体中文

- Android 和 Windows 下载更新时会在可用的 GitHub 发布链接、资源接口和 IPv4、IPv6 连接之间测速。先收到 256 KiB 的连接继续下载，其他连接关闭。下载中断或校验失败后自动换线重试，界面会显示测速和重试状态。
- v0.1.164 可通过「检查更新」安装本版。新下载机制从安装 v0.1.165 后的下一次更新开始生效。
- 当两端使用不同的远距离中继且整帧基线达到 500 ms 时，自动试线可提前比较有低延迟探测记录的亚洲中继。仍按双端实际整帧结果选路。试线期间更快响应新的测量请求。
- 对逐字节确认未变化的画面条带，直接复用原有标记，省去重复扫描。对满足条件的中继画面，在接收接近完成时补发一次带计时的进度，允许发送端提前准备下一帧。保留最终确认和拥塞限制。
- 本版保留画质与分辨率设置。国内跨运营商从操作到整帧显示 50 ms 的目标仍待真机验证。

## English

- Android and Windows test available GitHub release links, asset API requests and IPv4/IPv6 connections during update downloads. The first connection to receive 256 KiB continues downloading and the others close. The updater shows route testing and retries on another route after an interruption or failed verification.
- Use Check for Updates in v0.1.164 to install this build. The new downloader takes effect on the next update after v0.1.165 is installed.
- When the two endpoints use different distant relays and the full-frame baseline reaches 500 ms, automatic trials can test a low-latency Asian relay earlier. Actual full-frame results still determine route selection. New measurement requests are handled sooner during comparisons.
- Reuse the existing marker immediately after a byte-for-byte match on unchanged strips. Eligible relay frames send a timed progress update near completion so the sender can prepare one successor sooner, retaining final acknowledgements and congestion limits.
- Quality and resolution settings are preserved. The 50 ms input-to-full-frame display goal still awaits physical testing across Chinese carriers.