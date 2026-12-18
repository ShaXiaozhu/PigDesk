## 简体中文

- 修复 Android 点击空白处误弹键盘和重复点击输入框时键盘重新弹出的问题。两端都需升级才能自动识别输入框。无法确认时可用键盘按钮手动打开。
- 更新 Windows 被控端后，中继或回包变慢时仍保留所选分辨率和 JPEG 质量。链路带宽不足时，大范围画面变化仍可能延迟。
- 两端更新并开启低延迟自适应后，JPEG 局部刷新可在一张大图等待确认时追加一次小更新。空闲保活不占用画面发送名额，局部数据收齐就确认，仍按顺序绘制。
- 滚动文档时复用与上一帧逐像素匹配的区域，只编码其余变化。无法可靠匹配时回退到常规刷新。录像和 H.264 不使用滚动复用。
- 已验证的远控会话会从两端尝试探测直连路径。网络限制直连时仍可使用中继。

## English

- Fix unwanted Android keyboard popups on blank areas and repeated reopening when tapping an active field. Update both ends for automatic field detection. Use the keyboard button if a field is not recognized.
- Updated Windows hosts preserve the selected resolution and JPEG quality on relayed or slow connections. Large screen changes can still take time on limited bandwidth.
- Update both ends and enable adaptive low latency to let JPEG patch mode send one small update while a large frame awaits acknowledgment. Idle keepalives no longer consume video credits. Patches are acknowledged on receipt and drawn in order.
- Document scrolling reuses pixel-matched regions of the preceding frame and encodes the remaining changes. Uncertain matches fall back to regular updates. Recording and H.264 do not use scroll reuse.
- Verified remote sessions probe for direct paths from both ends. Relay remains available when the network prevents a direct connection.
