## 简体中文

- 连接经中继建立或从直连退回中继时，两端会更早重试直连。连续收到中继响应后，客户端会尝试刷新网络地址，同时保留当前会话。能否直连仍取决于两端网络。
- 整屏刷新时，首块继续快速发送。后续符合条件的文字和界面区域会将红、绿、蓝三个通道分开做无损压缩，减少传输量。分辨率和 JPEG 质量保持不变。旧版设备继续使用原格式。
- “测试整帧回传”分别显示从请求到首块、收齐、解码和提交绘制的耗时。选路也计入提交绘制前的等待。测速期间切换线路或画面在提交前被替换时，该样本作废。提交绘制不含实体屏幕刷新时间。
- 建议手机和电脑都升级到 0.1.160，启用低延迟自适应、软件解码和自动选路，测速时暂停录屏。本版没有新增中国大陆中继。尚未完成中国移动手机控制中国电信电脑的真机验证，无法保证操作到显示在 50 毫秒内。

## English

- Both devices retry direct connections sooner when a session starts on a relay or falls back from a direct path. After consecutive relay replies, the client tries to refresh network addresses while keeping the session open. Direct connectivity still depends on both networks.
- Full refreshes keep the fast first strip. Eligible later strips of text and interface graphics use separate red, green and blue channels for lossless compression to reduce traffic. Resolution and JPEG quality are unchanged. Older peers keep the previous format.
- Test full-frame delivery now shows elapsed time from request to first strip, final byte, decode and frame submission. Route selection includes the wait for submission. A route change or replacement of the image before submission invalidates the sample. Submission excludes physical display refresh.
- Update both devices to 0.1.160, enable adaptive low latency, software decoding and automatic routing, and pause recording during tests. This build adds no mainland China relay. A physical China Mobile phone controlling a China Telecom PC remains unverified. Input-to-display latency under 50 ms cannot be guaranteed.
