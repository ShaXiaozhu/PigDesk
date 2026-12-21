## 简体中文

- 【候选版，未发布】本轮目标为实际操作到控制端整帧显示不超过 50ms。发布前必须完成相同画质的实体手机与电脑测试，任何实验室诊断结果不能代替实际显示验收。
- 优化输入后的采集唤醒、传输信用处理和低延迟线路的排队限制。保留自定义帧率、最新帧与有效参考之间的约束。
- 消除未实际发送的整屏预览在传输信用恢复后额外占用的自动采集周期；按下及拖动可触发已协商的过时画面撤销，并保留输入关联标签及 ACK 边界。
- 优化无损 RGB 区块的解码内存复用及直接读取色彩平面，保持分辨率和质量设置，兼容已有数据格式。
- 比较独立回传线路和双端共享的中继线路，直连恢复时清除自动中继偏好。尝试可逐像素验证的原生 Windows GPU 采集，验证失败时保留 GDI。
- 自动选路优先确认整帧绘制提交时间稳定不超过 50ms 的线路；避免仅因首块权重而淘汰满足目标的候选线路，仍需多帧确认，并在同一区域的不同模式与历史记录中保留此优势。该指标不等同于物理显示延迟。
- 自动扫描先覆盖不同中继区域，再补测配对模式；有已确认基线或实际刷新超时时，先为各候选提供筛选窗口，剩余预算内完整复测尚未确认的线路；短窗口超时不计为失败成绩，避免无响应节点耗尽预算。手动测试和初始基线保留完整等待。
- 真实整帧刷新超时后仍可测试其他授权线路：仅在两端路径、分辨率和质量保持一致时，连续4次完整刷新不超过250ms才保留恢复线路；优先满足50ms提交目标，不将超时换算成延迟数值。普通无效、后台、解码/绘制等待及取消结果不会触发自动恢复。对连续4次存在明显接收前阶段耗时的超目标完整画面提交安排原有空闲选路，不增加画质降级。
- 输入关联和诊断标记与首个图像数据包合并写入，保持原协议字节、顺序及信用。
- 同一条带复用画面分类和精确调色板扫描结果，保持编码候选、参数及输出字节一致；控制端异步解码和上传期间至多预读一个网络包，仍按序验证、解码、提交和确认，不提前显示局部画面。
- 尝试直接映射 Windows DXGI 的系统内存画面，减少多余复制；使用运行时 SIMD 选择加速保持像素一致的 BGRA 转换，并细化 GPU 采集不满足安全校验时的诊断。保留严格校验及 GDI 回退。
- 混合编码整帧的连续新鲜无损 RGB 条带合并上传，减少重复纹理上传次数，保持原始像素、分辨率和完整画面提交。
- 复用软件解码线程并限制稀疏更新的整屏合成次数，改进实际绘制提交的计时。提交计时不是物理显示时间。
- 已编码的非条带画面与前置光标、布局和关联标签合并写入，保持独立光标、条带首包和消息顺序；接收器直接读取完整网络缓冲区，只有跨块时才复制。
- 未验证成功的 DXGI 路径采用有界探测退避，GDI 采集正常运行，已验证 GPU 路径不受影响；差异检测先精确比较完整前缀和后缀，保持原始像素和变化边界。
- 持续超过 50ms 且低于 350ms 的有效 DERP 往返延迟可触发有界周期性直连探测，沿用共享冷却，不扰动健康低延迟路由和对等 UDP 中继；往返延迟不等于画面显示延迟。
- 最近测过且节点地图完全一致时，自动选路可复用同会话内的 HTTPS 排序，提前开始整帧比较。线路仍由整帧结果决定。过期线路任务无法修改新会话的选路状态。
- 已编码条带先写入网络，再保存可供复用的原始像素和编码结果，减少发送首块前的内存复制。
- 增加同画面多次试验、独立端点诊断和完整显示验收记录；要求候选包的外部校验值，并提供独立 OS 窗口的整帧验收画面。不降低画质，不使用 Oracle VPS，不产生未经授权的费用。

## English

- [Candidate, not released] The goal is at most 50 ms from actual input to full-frame display on the controller. Physical phone and PC tests at the same image quality are required before publication. Laboratory diagnostics do not substitute for physical display acceptance.
- Improve capture wakeup after input, transport credit handling and queue limits on low-latency paths. Preserve custom frame rates and valid reference-frame constraints.
- Remove the extra automatic capture interval charged to an unsent full-screen preview after transport credit recovers; presses and drags can trigger negotiated stale-frame cancellation while preserving input correlation tags and ACK boundaries.
- Reuse lossless RGB decoding memory and read color planes directly, retaining resolution, quality settings and compatibility with existing data formats.
- Compare independent return paths and shared relay paths, and clear automatic relay preferences after direct recovery. Attempt pixel-verified native Windows GPU capture with GDI fallback on failed verification.
- Prefer confirmed routes that consistently complete full-frame client submission within 50 ms; avoid rejecting target candidates solely because of first-strip weighting, while still requiring multiple-frame confirmation, and retain this advantage across modes and history. This metric is not physical-display latency.
- Automatic scans cover distinct relay regions before optional paired-mode trials. With a confirmed baseline or actual full-refresh timeout, first give each candidate a screening window, then retest unconfirmed routes with the remaining budget; a locally shortened timeout is not a failed measurement. Manual tests and initial baseline measurements retain the full wait.
- An actual full-refresh timeout can unlock tests of other authorized paths. Retain a recovery route only after four complete refreshes within 250ms at the same verified route/profile settings; prioritize the 50ms submission target without turning a timeout into a latency number. Invalid, backgrounded, locally decoding/painting, or cancelled results do not trigger recovery. Four consecutive over-target complete submissions with a meaningful pre-receive portion schedule the existing idle route comparison, without lowering quality.
- Coalesce input-correlation and diagnostic markers with the first image packet, preserving protocol bytes, order and credit.
- Reuse picture classification and exact palette scans within each strip, preserving codec candidates, parameters and output bytes. Pre-read at most one packet during asynchronous controller decode/upload, retaining ordered validation, decoding, submission and acknowledgement without displaying partial frames early.
- Attempt direct mapping of Windows DXGI system-memory desktop images to reduce extra copies; accelerate pixel-exact BGRA conversion with runtime SIMD selection and improve diagnostics when GPU capture does not satisfy safety checks. Keep strict validation and GDI fallback.
- Combine consecutive fresh lossless RGB strips in mixed-codec full frames into fewer texture uploads, retaining original pixels, resolution and complete-frame submission.
- Reuse the software decoder worker and limit full-screen compositions for sparse updates. Improve paint-submission timing, which is not physical display timing.
- Batch already-encoded non-banded images with preceding cursor, layout and correlation markers while preserving independent cursor updates, band first-packet handling and message order. Read contiguous receive buffers directly; copy only fragmented fields.
- Pace probes of unverified DXGI paths with bounded backoff while continuing GDI capture; verified GPU paths are unaffected. Compare complete unchanged prefixes and suffixes during damage scanning while preserving original pixels and exact damage bounds.
- Sustained valid DERP RTT above 50ms and below 350ms permits bounded periodic direct discovery under the existing shared cooldown; healthy low-latency routes and peer UDP relays are not subjected to periodic retries. RTT is not physical-display latency.
- Begin full-frame route comparison sooner by reusing recent HTTPS ordering within the same session when the relay map is unchanged. Full-frame results still determine the route. Expired path workers cannot modify route selection in a new session.
- Write encoded strips before copying their original pixels and encoded data into the reuse cache, reducing memory copying before the first strip is sent.
- Add repeated same-scene trials, independent endpoint diagnostics and full-display acceptance records; require externally supplied candidate package digests and provide full-frame fixtures in distinct OS windows. No image-quality reduction, Oracle VPS usage or unauthorized charges.
