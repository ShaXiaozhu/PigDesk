## 简体中文

- 修复检查更新时旧缓存抢先返回、导致客户端漏报新版的问题。查询失败后会自动重试。
- Android 和 Windows 按实际安装包数据选择下载线路，同时最多试两条。弱网下允许连续 45 秒等待数据，慢速线路仍有机会完成下载。
- 下载中断、文件不全或 SHA-256 不符时自动切换线路，从头下载并重新校验。并行尝试失败后会逐条尝试备用线路，全部失败可从更新窗口打开官方发布页。
- 这次升级仍由旧版下载器执行。若旧版反复失败，请从本页下载。Windows 用户请先退出 PigDesk，将 ZIP 完整解压到新目录后启动。Android 用户可直接使用 APK 覆盖安装。新版下载策略从安装本版后的下次更新起生效。

## English

- A stale response reporting no update no longer masks a newer release from the other source. Failed lookups retry automatically.
- Android and Windows select a route using real package data with at most two concurrent transfers. Slow connections can now wait 45 seconds between chunks.
- Interrupted, incomplete or SHA-256 mismatched transfers switch routes, restart and verify again. Serial fallback follows failed parallel attempts. The official releases page is available if all attempts fail.
- Your current updater handles this upgrade. If it keeps failing, download here. On Windows, close PigDesk, extract the entire ZIP into a new folder and launch it. On Android, install the APK over the existing app. The new downloader takes effect for subsequent updates.
