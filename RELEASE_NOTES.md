## 简体中文

- 在自动帧率下，点击后的首次采集若画面尚未变化、采集开销较小且没有积压，会提前再检查一次 Windows 桌面，同时保留原定的重绘检查。
- 加快无损首块和局部画面的解码。自动试线会提前结束已无法胜出的候选测试，减少重复整帧传输。手动试线和快速线路的四帧确认规则保持不变。
- Android 和 Windows 更新下载中断后，换线时可在同一次更新中从断点继续。服务器不支持续传时重新下载，完整性校验通过后才允许安装。新策略在装好本版后生效。
- Android 安装包只保留完整支持的 ARM64 原生库，减少包体积并避免系统误选其他架构。建议双端一同升级。国内移动手机控制电信电脑的触控到整帧显示仍待真机验证。

## English

- With automatic frame pacing, a quick, unchanged capture after a click can trigger an earlier Windows desktop check when the queue is empty. The original repaint check stays in place.
- Faster lossless decoding for first strips and partial screen updates. Automatic relay trials stop early when a candidate can no longer win. Manual comparisons and four-frame confirmation for fast routes are unchanged.
- Android and Windows can resume an interrupted transfer across routes within the same update. Unsupported ranges fall back to a full download. Installation still requires integrity checks. This applies to updates after installing this version.
- Android now packages native libraries only for the fully supported ARM64 architecture to reduce size and prevent incorrect runtime selection. Update both devices. Touch-to-display latency over China Mobile and China Telecom still needs physical device testing.
