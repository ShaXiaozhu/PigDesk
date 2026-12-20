## 简体中文

- 【候选版，未发布】本轮目标为实际操作到控制端整帧显示不超过 50ms。发布前必须完成相同画质的实体手机与电脑测试，任何实验室诊断结果不能代替实际显示验收。
- 优化输入后的采集唤醒、传输信用处理和低延迟线路的排队限制。保留自定义帧率、最新帧与有效参考之间的约束。
- 优化无损 RGB 区块的解码内存复用及直接读取色彩平面，保持分辨率和质量设置，兼容已有数据格式。
- 比较独立回传线路和双端共享的中继线路，直连恢复时清除自动中继偏好。尝试可逐像素验证的原生 Windows GPU 采集，验证失败时保留 GDI。
- 复用软件解码线程并限制稀疏更新的整屏合成次数，改进实际绘制提交的计时。提交计时不是物理显示时间。
- 增加同画面多次试验、独立端点诊断和完整显示验收记录；不降低画质，不使用 Oracle VPS，不产生未经授权的费用。

## English

- [Candidate, not released] The goal is at most 50 ms from actual input to full-frame display on the controller. Physical phone and PC tests at the same image quality are required before publication. Laboratory diagnostics do not substitute for physical display acceptance.
- Improve capture wakeup after input, transport credit handling and queue limits on low-latency paths. Preserve custom frame rates and valid reference-frame constraints.
- Reuse lossless RGB decoding memory and read color planes directly, retaining resolution, quality settings and compatibility with existing data formats.
- Compare independent return paths and shared relay paths, and clear automatic relay preferences after direct recovery. Attempt pixel-verified native Windows GPU capture with GDI fallback on failed verification.
- Reuse the software decoder worker and limit full-screen compositions for sparse updates. Improve paint-submission timing, which is not physical display timing.
- Add repeated same-scene trials, independent endpoint diagnostics and full-display acceptance records. No image-quality reduction, Oracle VPS usage or unauthorized charges.
