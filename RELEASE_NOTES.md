## 简体中文

- 修复了关闭性能监控后，打字、点击或滚动引起的小范围画面更新可能漏掉慢线路复测的问题。只有能对应到输入、已实际绘制且线路未变的单包更新才参与判断。局部更新不会计入整帧成绩。
- 前台自动选线时，控制端每 100 ms 查看一次双端测速请求，原先可能要等到下一次 500 ms 心跳。首选中继的整帧表现不佳时，会提前试另一条两端合计往返时间较短的线路。要提前保留快线路，仍需四个可比的整帧都在 50 ms 内提交。
- [两版源码对照测试](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51936815122)中，同一组模拟延迟下，选到相同备选线路所需的试切从 6 次减少到 2 次，整帧请求从 12 次减少到 8 次。模拟第 4 帧变慢时，两版都会拒绝该线路。
- Windows 编码器会合并处理内容完全一致的相邻扫描行。托管 Windows 上交替运行两版，每个场景各测四轮，每轮 100 帧。各轮整帧编码和写入内存的中位数取中位值，编辑器从 5.62 降至 5.32 ms，窗口切换从 8.54 降至 7.80 ms。1080p 测试输出逐字节相同，未改变分辨率或画质设置。
- [公网测试](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51936502008)中，Android 模拟器单端测速偏向洛杉矶，结合 Windows 的实测后优先试纽约。新版请求到整帧解码的中位数分别为 95.1 和 61.2 ms。两地的差距反映本轮网络路径，无法据此推算版本提速。
- [滚动与切窗复测](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51936989541)中，纽约首块解码稍快，但备选西雅图的整帧解码中位数更短，分别为 90.9 和 87.0 ms。两轮公网对照合计 480 帧，交替使用新旧编码路径，全部逐像素一致，均超过 50 ms。
- 建议 Android 和 Windows 都通过「检查更新」升级后再连接。公网测试使用两台独立托管主机上的 Windows 和 Android 模拟器，只测到整帧解码。尚未完成中国移动手机与中国电信电脑的真机验证，无法确认操作到实体屏幕完整显示已达到 50 ms 目标。

## English

- Fixed missed relay checks when typing, clicking or scrolling produces a small screen change with the performance overlay off. A single-packet change counts only after a matching input, a confirmed paint and an unchanged route. Partial updates stay out of full-frame results.
- During a foreground automatic scan, the viewer now checks for the two-end survey request every 100 ms. It previously could wait for the next 500 ms heartbeat. If the first relay underperforms, the viewer tries another relay with a short combined round trip sooner. Keeping a fast route early still requires four comparable full frames submitted within 50 ms each.
- In a [comparison of both source versions](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51936815122) with identical simulated delays, finding the same fallback took 2 trial switches instead of 6 and 8 full-frame requests instead of 12. Both versions rejected the route when its fourth frame was slow.
- Windows now processes identical adjacent scanlines together. Both versions alternated on one hosted Windows machine for four rounds of 100 frames per scene. Taking the median of the round medians, full-frame encoding and writing to memory fell from 5.62 to 5.32 ms for the editor and from 8.54 to 7.80 ms for switching windows. The 1080p output was byte-identical. Resolution and quality settings are unchanged.
- In the [public relay test](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51936502008), the Android emulator alone favored Los Angeles. Including Windows measurements prioritized New York. Median request-to-full-decode times with the new encoder were 95.1 and 61.2 ms respectively. The difference reflects the routes measured in this test and cannot establish a version-to-version speedup.
- In the [scroll and window transition test](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51936989541), New York decoded the first block slightly sooner, but the Seattle fallback finished the full frame sooner. Median full decode was 90.9 ms for New York and 87.0 ms for Seattle. Across the two public comparisons, all 480 frames alternating between both encoding paths matched pixel for pixel. All exceeded 50 ms.
- Use Check for updates on both Android and Windows before reconnecting. The public tests used Windows and an Android emulator on separate hosted machines and ended at full decode. Physical testing between a China Mobile phone and a China Telecom PC is still pending. The 50 ms input-to-full-display target remains unverified.
