## 简体中文

- 缩放或平移远程桌面时，鼠标箭头和触摸圆环保持固定大小，点击位置跟随远程画面。
- 会话往返和中继探测均显示高延迟时，提前安排空闲试线。在符合条件的慢速线路上优先试一条双端共用的中继，按整帧实测结果选路。
- 长时间卡顿后，连续收到稳定的大包确认时逐级恢复发送额度，保留原有分辨率和画质设置。
- Android 和 Windows 旧版可通过「检查更新」下载安装。双端构建、指针缩放和中继回归测试已通过。国内跨运营商真机操作到整帧显示 50 ms 的目标仍待验证。

## English

- Keep the cursor and touch ring at a fixed size while zooming or panning the remote desktop. Clicks stay aligned with the remote image.
- Schedule idle route testing sooner when both session and relay probes show high latency. On eligible slow paths, try a shared relay earlier and select routes using measured full frames.
- Gradually restore the send window after a long stall when acknowledgements for substantial frames stabilize. Resolution and image quality settings are preserved.
- Older Android and Windows clients can install this test release through Check for Updates. Both builds, cursor zoom tests and relay regression tests passed. The 50 ms input-to-full-frame display goal still awaits physical cross-carrier testing in China.
