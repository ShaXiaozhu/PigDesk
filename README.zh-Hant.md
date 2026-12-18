<img src="branding/PigDesk.png" width="88" height="88" alt="PigDesk">

# PigDesk

[简体中文](README.md) · [繁體中文](README.zh-Hant.md) · [English](README.en.md)

透過 Android 手機或另一台 Windows 電腦，遠端操作你自己的 Windows 主螢幕。PigDesk 內建 Tailscale，無需另裝 VPN 用戶端，也不用在路由器開放連接埠。

[下載與更新紀錄](https://github.com/ShaXiaozhu/PigDesk/releases)

| 平台 | 發佈檔案 | 用途 |
| --- | --- | --- |
| Windows x64 | `PigDesk-windows-x64.zip` | 控制其他電腦，或允許其他裝置連入 |
| Android arm64 | `PigDesk.apk` | 控制 Windows 電腦 |

## 第一次連線

1. 兩端下載相同版本。Windows 請完整解壓縮至獨立且可寫入的資料夾，執行 `pigdesk.exe`。Android 安裝 APK 時請依系統提示確認。
2. 兩端登入同一個 Tailscale 個人帳號。全新安裝的 Windows 端允許該帳號下的其他個人裝置查看及控制桌面。請只在可信任的裝置上登入。
3. 在手機或另一台電腦的「上線電腦」中選擇目標，按「連線」。也可以使用手機掃描電腦「我的裝置」中的 QR Code。若對方已加設密碼，首次連線時輸入並儲存。
4. 點按、拖曳或使用捲動模式操作主螢幕。工具列可以傳送文字或特殊按鍵。中斷後可以從通訊錄重新連線。

## 遠端設定

連線後點選頂部的調節圖示。建議兩端都升級到最新版。舊版電腦端僅提供固定畫質。

- **操作**　直接觸控可點選和拖曳。觸控板模式下滑動移動指標，輕點左擊，長按右擊，雙指捲動。「僅觀看」會停用本次連線的鍵盤和滑鼠輸入。
- **縮放**　開啟「縮放與平移」後雙指縮放並拖曳畫面。關閉後可在放大的畫面繼續操作。「重設檢視」可恢復原始比例。
- **畫質**　省流量、平衡、高畫質、流暢四檔的長邊與影格率上限依序為 960 / 15、1280 / 18、1920 / 24、1280 / 30。實際影格率受網路及裝置效能影響。
- **解碼與監控**　預設使用 Flutter 影像解碼，也可改為軟體 JPEG 解碼。效能監控顯示解析度、影格率、接收速率、解碼時間及連線往返時間。
- **音訊**　在遠端電腦「我的裝置」開啟「允許分享本機系統音訊」，再於遠端設定開啟「播放遠端音訊」。僅分享系統播放的聲音，預設關閉，結束程式後須重新授權。

## 語言與更新

點選首頁右上方的地球圖示，選擇跟隨系統、簡體中文、繁體中文或 English。選項儲存在本機，切換後立即生效。系統語言不在支援範圍時使用英文。

點選「檢查更新」即可下載，不需要 GitHub 權杖。Windows 驗證 Ed25519 簽章後替換檔案並重新啟動。Android 核對套件名稱、版本與簽章憑證後由系統確認安裝。

**從 0.1.118 升級** 請在兩端手動下載這次更新。舊版只辨識帶有建置尾碼的版本號，Android 也限定了舊檔名。Android 沿用簽章，可直接覆蓋安裝。Windows 請從系統匣結束舊版，再完整解壓縮新檔案。更早的測試版若發生簽章衝突，請先備份資料並確認可重新登入，再考慮解除安裝。解除安裝會清除本機資料。

## 裝置與隱私

- 僅同帳號個人裝置可申請連線。上線狀態只表示裝置已連上網路，對方仍需執行 PigDesk 並允許連入。
- 通訊錄可搜尋、新增備註、移除及還原裝置。移除會阻止該裝置存取本機，並清除已儲存的密碼。設定僅在本機生效。裝置遺失時，請從 Tailscale 管理端撤銷裝置並更換存取密碼。
- Windows 以 DPAPI、Android 以 Keystore 保護已儲存的登入資料。僅在可信任的裝置上儲存密碼。請勿分享網路狀態資料夾。
- 關閉 Windows 主視窗後仍在系統匣執行。按「立即停止」或關閉連入功能可停止分享。以滑鼠右鍵點選系統匣圖示即可結束程式。

## 功能限制

僅支援主螢幕。暫不支援麥克風、檔案傳輸、鎖定畫面登入、提升權限、安全桌面、系統服務或複雜快捷鍵。尚未經獨立安全稽核，請保留其他復原電腦的方法。

## 常見問題

**電腦已上線卻無法連線？** 請確認兩端使用同一版本，且電腦允許同帳號裝置連入。舊版未設定密碼的電腦升級後會維持暫停。原有密碼仍有效。

**如何限制存取？** 在「我的裝置」中加設密碼或暫停連入。關閉視窗後仍可連線，若要結束程式請使用系統匣選單。

## 參考專案與致謝

- [RustDesk](https://github.com/rustdesk/rustdesk) 是早期版本的開發基礎，也提供了遠端桌面操作設計的參考。目前版本已獨立實作桌面傳輸，不使用 RustDesk 連線服務。
- [Tailscale](https://github.com/tailscale/tailscale) 的 [tsnet](https://pkg.go.dev/tailscale.com/tsnet) 提供內建私人網路、裝置探索與帳號身分驗證。
- [Flutter](https://github.com/flutter/flutter) 用於 Windows 和 Android 介面，[Go](https://github.com/golang/go) 用於網路連線與桌面傳輸。
- [qr_flutter](https://pub.dev/packages/qr_flutter) 產生裝置 QR Code，[mobile_scanner](https://pub.dev/packages/mobile_scanner) 提供手機掃碼功能。
- [malgo](https://github.com/gen2brain/malgo) 用於 Windows 系統音訊擷取及播放，[image](https://pub.dev/packages/image) 提供備用 JPEG 解碼。
