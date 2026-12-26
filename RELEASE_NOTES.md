## 简体中文

- 自动选线会优先复测本次连接中整帧回传表现好的线路，并记住当时是只切换控制端，还是两端共用中继。历史记录只用于安排测试顺序。提前保留线路前，必须重新确认四个可比的整帧都在 50 ms 内完成客户端提交。
- 当两端共用同一个亚洲区域的中继、整帧提交耗时至少 80 ms，且两次测量中较短的首块等待也达到了较慢整帧耗时的 75% 时，客户端会优先让两端试用一个测速明显更快的候选节点。手动测试仍保留其他线路。
- 远程画面顶部含有重复颜色时，首块编码器会成组处理相同像素。整帧测速请求也会和显示设置一起发出。分辨率和画质设置保持不变。
- [托管 Windows 的 1080p 对照测试](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51922547387)中，编辑器首块编码中位数从 0.318 ms 降至 0.173 ms，窗口切换从 0.316 ms 降至 0.212 ms。传输字节和解码像素均一致。[公网中继测试](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51922605801)中各条线路的整帧耗时仍有明显差异。
- [跨机器测试](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51923135950)使用独立的 Windows 托管机和 Android 模拟器，经纽约、西雅图和香港中继发送 120 帧 1080p 合成画面。所有帧逐像素一致，六组请求到整帧解码的中位数在 87.6 至 392.9 ms 之间，均未达到 50 ms。
- 建议 Android 和 Windows 都通过「检查更新」升级。测试使用托管机和 Android 模拟器。中国移动手机控制中国电信电脑的操作到整帧实际显示耗时仍待真机验证，尚未确认达到 50 ms。

## English

- Automatic selection now retests promising full-frame routes from the current connection first. It remembers whether only the controller switched or both endpoints used the same relay. History only sets trial order. Keeping a route early still requires four fresh, comparable full frames each submitted by the client within 50 ms.
- When both endpoints use the same Asian relay region, full-frame submission takes at least 80 ms and even the faster of two first strips takes at least 75% of the slower full-frame time, both endpoints can try a substantially faster local probe candidate together first. Manual testing still covers other routes.
- The first-strip encoder groups identical pixels when colors repeat near the top of the desktop. Full-frame test requests now travel with display settings in one write. Resolution and quality settings are unchanged.
- In the [hosted Windows 1080p comparison](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51922547387), median first-strip encoding fell from 0.318 ms to 0.173 ms for the editor and from 0.316 ms to 0.212 ms for window switches. Encoded bytes and decoded pixels matched. Full-frame times still varied considerably across [public relay tests](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51922605801).
- In the [two-machine test](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51923135950), a hosted Windows machine sent 120 synthetic 1080p frames to an Android emulator on a separate machine through New York, Seattle and Hong Kong relays. All frames matched pixel for pixel. The six median request-to-full-decode times ranged from 87.6 to 392.9 ms, all above 50 ms.
- Update both Android and Windows using Check for updates. Tests used hosted machines and an Android emulator. The 50 ms target from input to a full frame on the physical display remains unverified for a China Mobile phone controlling a China Telecom PC.
