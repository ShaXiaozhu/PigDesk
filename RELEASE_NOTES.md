## 简体中文

- 当两端都绕到较远的中继，且连续两次测量发现首块等待占整帧耗时的大部分时，自动选线会优先让两端试用同一个亚洲节点，最多先试两个。只有连续四次可比的整帧提交都在 50 ms 内，才会提前保留符合切换条件的线路。手动测试仍会比较其他候选线路。
- 处理文档和编辑器等大面积同色背景时，编码器可以成组跳过重复的掩码写入。分辨率、画质设置和传输格式保持不变。
- 当变化集中在画面下方时，接收端可在解码到 80% 行数时补报一次进度。发送端确认传输顺畅且剩余数据足够少后，最多提前准备一帧。整帧仍需最终确认。
- [1080p 对照测试](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51916680711)中，托管 Windows 上编辑器整帧编码中位数从 8.84 ms 降到 6.41 ms，输出字节和解码像素一致。[同连接中继测试](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51917414726)显示首块等待仍受网络路径限制。
- 建议 Android 和 Windows 都通过「检查更新」升级。本次测试覆盖托管 Windows、Android 模拟器和托管环境的公网中继。中国移动手机控制中国电信电脑的操作到整帧实际显示耗时仍待真机验证，尚未确认达到 50 ms。

## English

- When both endpoints use distant relays and the first strip accounts for most of the frame time in two consecutive measurements, automatic selection tries up to two shared Asian relay regions first. It keeps an eligible path early only after four consecutive comparable full frames each reach client submission within 50 ms. Manual testing still compares other candidates.
- On documents and editors with large areas of one background color, the encoder skips redundant mask writes in groups. Resolution, quality settings and wire format are unchanged.
- When most changes are near the bottom, the viewer can send one more progress report at 80% of rows decoded. The sender can prepare at most one frame ahead after confirming healthy delivery and a short remaining transfer. Final acknowledgement is still required.
- In the [1080p comparison](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51916680711) on hosted Windows, median full-frame encoding time for the editor fell from 8.84 ms to 6.41 ms with identical encoded bytes and decoded pixels. [Same-connection relay tests](https://github.com/ShaXiaozhu/PigDesk/actions/runs/51917414726) show that the network path still limits first-strip latency.
- Update both Android and Windows using Check for updates. Tests cover hosted Windows, an Android emulator and public relays from hosted machines. The 50 ms target from input to a full frame on the physical display remains unverified for a China Mobile phone controlling a China Telecom PC.
