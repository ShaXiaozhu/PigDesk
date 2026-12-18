## 简体中文

- 开启「低延迟自适应」后，检测到中继时，JPEG 局部刷新先将回传画面长边限制在 960 像素以内，减少启动时的大图排队。
- 即使两帧相隔数秒，电脑端也会根据画面确认耗时调整清晰度。严重卡顿时长边可临时降到 640 像素，文字可能变模糊。大图尚未确认时减少后续画面积压。
- 桌面短暂停顿后保持当前档位，确认传输稳定后逐级提高清晰度。若更看重小字清晰度，可关闭「低延迟自适应」。
- 建议控制端和被控端一起升级。此策略不改变电脑屏幕分辨率、录像或 H.264 的回传尺寸。

## English

- With Adaptive low latency enabled, JPEG patch mode starts with a 960-pixel long-edge cap when a relay is detected to reduce early queuing.
- The host now responds to slow frame acknowledgments even when updates are seconds apart. During severe stalls, the long edge may temporarily drop to 640 pixels and text may look softer. Large pending images limit further queuing.
- Short desktop pauses no longer reset this limit. Detail returns in steps after sustained recovery. Turn off Adaptive low latency if fine text matters more.
- Update both ends. This policy leaves the physical display resolution, recording dimensions and H.264 stream dimensions unchanged.
