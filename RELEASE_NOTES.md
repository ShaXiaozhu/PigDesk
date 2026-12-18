## 简体中文

- Windows 复用桌面采集缓冲区，原尺寸采集直接复制，优化像素转换和 H.264 低延迟编码。小画面包的包头和数据一次写出。
- JPEG 局部刷新直接绘制变化区域，减少整屏合成与工具栏重建。截图保留全部局部变化。
- Android H.264 改用异步硬解回调，解码完成即可送显。监控中的「解码提交」表示送入解码器所用时间。Windows 硬解减少一次整帧复制。
- 建议两端一起升级。实际体验受设备性能、网络往返时间和可用带宽影响。

## English

- Reuse Windows capture buffers, speed up pixel conversion and tune H.264 for low latency. Combine small video packets and headers into one write.
- Paint JPEG regions directly, avoiding repeated full-screen composition and toolbar rebuilds. Preserve regions in screenshots.
- Android submits decoded frames to the surface asynchronously. Decoder submission measures input time. Windows skips an extra full-frame copy in hardware decode.
- Update both clients. Performance depends on device speed, round-trip time and available bandwidth.
