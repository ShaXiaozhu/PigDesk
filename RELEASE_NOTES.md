## 简体中文

- 远控画面按整帧提交。新画面还没收齐时保留上一帧，减少从上往下逐条刷新的现象。中继突然变慢时限制大帧排队。点击、滚动和输入可让 Windows 被控端在安全的分块边界停止发送过时的画面，恢复上一帧参考并重新采集。
- 对分散的小变化，尝试用无损透明图层只传变化像素。仅在数据量明显更小时使用，独立整帧测速不使用此优化。原有画质和分辨率设置保持不变。
- 自动模式在空闲时最多比较 6 条候选线路，限时 100 秒。自动模式下手动点击「测试线路」会按顺序尝试更多地区，整帧比较最多 4 分钟。按两次可比整帧中较慢的一次加上两次差值的一半排序。操作远端可停止比较，已完成的有效结果仍可参与选择。测试会使用额外流量，不能保证所有地区都能切换或完成测速。
- 建议两端升级到 0.1.154，使用低延迟自适应和软件解码，测速时停止录屏。实际延迟仍受两端网络、带宽和中继路径影响。

## English

- Remote desktops now present complete frames, retaining the last image while the next arrives to reduce top-to-bottom repainting. Large frames are gated when a relay stalls. Clicks, scrolling and typing can interrupt stale updates on a Windows host at safe strip boundaries, restore the previous reference and trigger a fresh capture.
- For scattered edits, PigDesk tries a lossless transparent overlay containing only changed pixels. It is used only for substantial byte savings and excluded from independent full-frame tests. Quality and resolution settings are unchanged.
- Automatic mode can compare up to six candidates while idle within 100 seconds. Tap Test routes in automatic mode to try additional regions sequentially within a four-minute frame comparison budget. Ranking uses the slower of two comparable frames plus half their time difference. Remote interaction stops comparison and completed valid results remain eligible. Testing uses extra data. Switching to or measuring every region is not guaranteed.
- Update both devices to 0.1.154, use low-latency adaptive mode and software decoding, and stop recording for tests. Actual delay still depends on both networks, bandwidth and relay routing.
