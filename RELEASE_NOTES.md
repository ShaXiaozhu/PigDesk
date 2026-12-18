## 简体中文

- 两端升级并开启低延迟自适应后，JPEG 局部刷新可单独传送普通箭头的位置。桌面内容不变时，移动箭头无需重发背景。特殊光标、录像和 H.264 仍使用原方式。
- 慢连接上，回包稳定的小块更新可在字节限制内连续发送。大图仍受限，减少旧画面积压。
- 修复慢回包被下一次探测覆盖、会话往返可能一直显示「—」的问题。普通箭头单独更新不计入桌面 FPS。
- 本版包含后台直连路径探测和分散变化区域打包。底层网络不允许直连时仍会使用中继。

## English

- With both ends updated and adaptive low latency enabled, JPEG patch mode can send standard arrow positions separately without retransmitting a static background. Special cursors, recording and H.264 keep their previous behavior.
- Small updates with steady acknowledgments can overlap within a byte budget on slow links. Large pending frames still limit queuing.
- Late replies now retain their original timestamps so session round trips can be reported beyond the next probe. Standalone arrow movement does not count toward desktop FPS.
- Includes background direct-path probing and sparse tile packing. Relay remains available when the network prevents direct connections.
