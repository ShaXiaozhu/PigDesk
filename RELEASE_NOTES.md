## 简体中文

- 中继路径探测达到 300 毫秒时，即使当前地区远在欧洲，自动选路也会优先尝试可用的香港等区域线路。自动预扫描上限缩短至 2.4 秒，手动测试仍保留完整扫描。操作打断未取得有效结果的自动比较后，可更早重试。
- 两端升级后，选择或试测支持的区域时，控制端可以请求被控端同时试用。被控端只接受本机当前中继地图允许的区域，保留本机正在进行的选路，会话结束或请求过期后撤销临时偏好。实际路径由网络决定，自动切换仍要求两次可比整帧显示明显改善。
- 切回刚看过的网页或窗口时，完全相同的独立画面块可复用会话内的编码数据。缓存仅保存在内存中，整帧测速不使用缓存。不改变分辨率和 JPEG 质量，首次打开或内容变化时仍需传输新数据。
- 现有香港中继可供试用。本版没有新增大陆或台湾服务器，不会自动使用陌生第三方中继。建议两端升级到 0.1.157，开启低延迟自适应和自动选路，使用软件解码，测速时暂停录屏。中国移动手机控制中国电信电脑的新版真机延迟尚未验证。

## English

- At a relay probe time of 300 ms or more, automatic selection prioritizes available regional routes such as Hong Kong even when the current region is in Europe. The automatic prescan is capped at 2.4 seconds on these paths. Manual tests retain the full scan. Interrupted automatic comparisons without valid results can retry sooner.
- When both devices are updated, selecting or testing a supported region can request a matching trial on the host. The host checks its own relay map, respects local route selection and releases the temporary preference when the request expires or the session ends. Actual routing depends on the network. Automatic switching still requires a clear improvement across two comparable full frames.
- Returning to a recent window or page can reuse byte-identical independent screen strips in session memory. Full-frame tests bypass the cache. Resolution and JPEG quality are unchanged. New content still requires transmission.
- Existing Hong Kong relays are eligible. This release adds no mainland China or Taiwan servers and does not automatically use unknown third-party relays. Update both devices to 0.1.157, enable adaptive low latency and automatic routes, use software decoding and pause recording for tests. Latency on a physical China Mobile phone controlling a China Telecom PC remains unverified for this build.
