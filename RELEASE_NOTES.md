## 简体中文

- 修复 Windows 控制电脑时，输入法选词后文字可能只停留在本地窗口的问题。远控画面获得焦点后发送确认的文字，组词中的拼音保留在本地。退格、方向键和常用快捷键单独处理。
- 在「会话设置 → 中继线路」中获取、测试和选择线路，也可恢复自动择优。手动首选只对本次连接的本机接收节点生效，直连优先，实际节点可能不同。测速显示本机到节点的 HTTPS 往返，完整画面请用性能监控测量。
- 中继持续缓慢时自动比较候选节点，尝试明显更快的线路，并用设备间探测复核效果。改善不足时撤销自动首选。保持原有画质和分辨率设置，实际延迟取决于两端网络。建议两端升级至 0.1.152。

## English

- Fixed committed IME text sometimes staying in the local window when controlling a PC from Windows. With the remote desktop focused, only committed text is forwarded. Composition stays local. Backspace, arrow keys and common shortcuts are handled separately.
- Open Session settings → Relay routes to get, test or select a route, or return to Automatic. Manual preference applies to the local receiving relay for this connection. Direct paths take priority and the actual relay may differ. Tests show local HTTPS round trips to each relay. Use performance monitoring for full frames.
- On persistently slow relay paths, PigDesk compares candidates, tries a substantially faster route and checks peer probes before keeping the automatic preference. Quality and resolution settings are unchanged. Actual latency depends on both networks. Update both devices to 0.1.152.
