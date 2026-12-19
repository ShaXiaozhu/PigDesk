## 简体中文

- 改进中继下网页、文档等整屏切换的回传。两端支持时，对适合的画面分块无损编码底色和其余像素，紧凑的分块可直接发送。保留所选分辨率和 JPEG 质量，照片和视频等内容的收益可能较小。
- 自动选路现在也会考虑点击等操作发出后到整帧收齐的等待。即使关闭性能监控，匹配到耗时至少 800 毫秒的中继整帧也会安排空闲复测。手动指定线路时不会自动切换。
- 空闲复测交替尝试近期整帧表现较好的线路和未测地区。首帧已经无法胜出的候选可提前结束测试，切换仍需两次可比整帧并考虑耗时波动。测试会使用额外流量。
- 建议两端均升级至 0.1.155，启用低延迟自适应，使用软件解码并暂停录屏。实际延迟受网络和中继路径影响，本版尚未在中国移动手机与中国电信电脑之间完成真机验证。

## English

- Full-screen changes in pages and documents can use lossless encoding for the background and remaining pixels of suitable strips over relay when both devices support it. Compact strips can be sent immediately. The selected resolution and JPEG quality are preserved. Photos and videos may benefit less.
- Automatic routing now includes the wait from an input such as a click to receipt of its complete frame. A matched full frame taking at least 800 ms over relay schedules an idle check even with the performance overlay off. Manual route selections remain in effect.
- Idle checks alternate between routes with good recent full-frame results and untested regions. A candidate can stop early if its first sample already rules out a win. Switching still requires two comparable full frames and accounts for jitter. Tests use extra data.
- Update both devices to 0.1.155, enable adaptive low latency, use software decoding and pause recording. Delay depends on the network and relay path. This build has not been verified on a physical China Mobile phone controlling a China Telecom PC.
