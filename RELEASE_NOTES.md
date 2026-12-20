## 简体中文

- 优先保留已经建立的同一 Tailscale 网络 UDP 对等中继（Peer Relay），避免自动 DERP 选路干扰，并继续探测直连。直连退回中继时更快刷新地址；比较 DERP 线路时确认两端已知的中继区域。获得网络管理员授权的自定义区域也可以参与选路。
- 符合条件的整屏刷新可把首块从 80 行缩至 48 行，并无损压缩后续背景和颜色变化标记中的重复列。分辨率和 JPEG 质量保持不变，旧版设备使用原格式。
- 连续的独立 RGB 块可以直接解码到一张完整 RGBA 画面，减少图像转换与合成。收到大部分紧凑整帧、且链路未积压时，允许一次受限回传重叠，减少等待最终确认的时间。
- 建议两端升级到 0.1.162，使用低延迟自适应、软件解码和自动选路。本版支持利用已经授权的国内 UDP 对等中继，但未新增实际部署的中国大陆中继服务器。移动手机控制电信电脑的国内实体设备测试仍未完成，无法保证操作到显示在 50 毫秒以内。

## English

- Preserve an established same-tailnet UDP Peer Relay to avoid disrupting it with automatic DERP selection while continuing direct discovery. Refresh addresses sooner after direct-path fallback and confirm the known relay regions at both ends during DERP trials. Custom regions approved by the network administrator can also participate in routing.
- Eligible full refreshes can reduce the first strip from 80 to 48 rows and losslessly compress repeated columns in later background and color-change masks. Resolution and JPEG quality are unchanged. Older devices keep the previous format.
- Consecutive independent RGB strips can decode directly into one complete RGBA image to reduce image conversions and compositing. A compact full frame with most data delivered and no growing queue can allow one bounded overlapping transfer to reduce final acknowledgement waits.
- Update both devices to 0.1.162 and use adaptive low latency, software decoding and automatic routing. This build supports already-authorized mainland UDP peer relays but does not add a newly deployed mainland relay server. Physical testing of a China Mobile phone controlling a China Telecom PC remains incomplete. Input-to-display latency within 50 ms is not guaranteed.
