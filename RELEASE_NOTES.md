## 简体中文

- 中继连接中，前面只有少量小补丁等待确认且未检测到拥塞时，点击可以提前触发一次整屏回传。已有整屏在途或链路严重积压时保留发送限制。自动帧率下，操作可提前唤醒采集。
- 对适合的中继整帧缩短首块，让屏幕顶部的数据先发出，仍在收齐后整帧显示。保留所选分辨率和 JPEG 质量。
- 线路面板新增首块耗时。自动择优综合两次首块和整帧的耗时与波动，只有整帧明显改善才切换。连续两次匹配输入的首块等待达到 300 毫秒时，可在空闲期重新比较。测速会使用额外流量。
- 亚洲线路比较会优先试用部分附近地区。支持从当前网络的中继地图识别香港、台湾和中国大陆的受管区域线路。默认地图本次检测到香港节点，未发现台湾或大陆节点。本版未部署新服务器。
- 建议两端升级到 0.1.156，启用低延迟自适应、软件解码和自动线路，测速时暂停录屏。实际延迟受公网路由、带宽和运营商影响，尚未在中国移动实体手机与中国电信电脑之间完成验证。

## English

- On relay connections, a click can trigger one full-screen update while a small amount of patch data awaits acknowledgement if no congestion is detected. Existing full screens in flight and serious backlogs retain their safeguards. Input can wake capture earlier at automatic frame rates.
- Eligible relay frames send a shorter first strip. The desktop still presents the complete frame together. Selected resolution and JPEG quality are preserved.
- The route panel now shows first-strip time. Automatic selection weighs first-strip and full-frame delays and variation across two samples. Switching requires a clear full-frame improvement. Two successive matched inputs with at least 300 ms to the first strip can schedule an idle comparison. Testing uses extra data.
- Asian route comparisons prioritize selected nearby regions. PigDesk can recognize managed Hong Kong, Taiwan and mainland China regions supplied by the current network's relay map. Our default map check found Hong Kong nodes and no Taiwan or mainland China nodes. No new servers were deployed.
- Update both devices to 0.1.156, enable adaptive low latency, software decoding and automatic routes, and pause recording during tests. Public routing, bandwidth and carriers affect actual latency. Testing on a physical China Mobile phone controlling a China Telecom PC remains outstanding.
