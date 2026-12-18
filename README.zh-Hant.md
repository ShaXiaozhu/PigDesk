# PigDesk

[简体中文](README.md) · [繁體中文](README.zh-Hant.md) · [English](README.en.md)

透過 Android 手機或另一台 Windows 電腦，遠端操作你自己的 Windows 主螢幕。PigDesk 內建 Tailscale，無需另裝 VPN 用戶端，也不用在路由器開放連接埠。

[下載與更新紀錄](https://github.com/ShaXiaozhu/PigDesk/releases) · [建置狀態](https://github.com/ShaXiaozhu/PigDesk/actions/workflows/clients.yml)

| 平台 | 發佈檔案 | 用途 |
| --- | --- | --- |
| Windows x64 | `PigDesk-windows-x64.zip` | 控制其他電腦，或允許其他裝置連入 |
| Android arm64 | `PigDesk.apk` | 控制 Windows 電腦 |

## 第一次連線

1. 兩端下載相同版本。Windows 請完整解壓縮至獨立且可寫入的資料夾，執行 `pigdesk.exe`。Android 安裝 APK 時請依系統提示確認。
2. 兩端登入同一個個人 Tailscale 帳號。在被控電腦上開啟「我的裝置」，設定至少 10 個字元的獨立存取密碼，開啟「允許同帳號裝置連入」。
3. 在主控端選取「上線電腦」，點選目標，輸入存取密碼並選擇「儲存並連線」。手機也可掃描被控端顯示的配對 QR Code。
4. 點按、拖曳或使用捲動模式操作主螢幕。工具列可以傳送文字或特殊按鍵。中斷後可以從通訊錄重新連線。

## 語言與更新

點選首頁右上方的地球圖示，選擇跟隨系統、簡體中文、繁體中文或 English。選項儲存在本機，切換後立即生效。系統語言不在支援範圍時使用英文。

點選「檢查更新」即可下載，不需要 GitHub 權杖。Windows 驗證 Ed25519 簽章後替換檔案並重新啟動。Android 核對套件名稱、版本與簽章憑證後由系統確認安裝。

**從 0.1.118+1 升級** 請在兩端手動下載這次更新。舊版只辨識帶有建置尾碼的版本號，Android 也限定了舊檔名。Android 沿用簽章，可直接覆蓋安裝。Windows 請從系統匣結束舊版，再完整解壓縮新檔案。更早的測試版若發生簽章衝突，請先備份資料並確認可重新登入，再考慮解除安裝。解除安裝會清除本機資料。

## 裝置與隱私

- 僅同帳號個人裝置可申請連線。Tailscale 私人網路的存取原則須允許 TCP 32118。上線狀態只表示裝置已連上網路，對方仍需執行 PigDesk 並允許連入。
- 通訊錄可搜尋、新增備註、移除及還原裝置。移除會阻止該裝置存取本機，並清除已儲存的密碼。設定僅在本機生效。裝置遺失時，請從 Tailscale 管理端撤銷裝置並更換存取密碼。
- Windows 以 DPAPI、Android 以 Keystore 保護已儲存的登入資料。僅在可信任的裝置上儲存密碼。請勿分享網路狀態資料夾。
- 關閉 Windows 主視窗後仍在系統匣執行。按「立即停止」或關閉連入功能可停止分享。以滑鼠右鍵點選系統匣圖示即可結束程式。

## 功能限制

實驗版採用 PD2 協定、隨機挑戰驗證及本機回送通訊。僅支援主螢幕，JPEG 長邊最多 1280 像素，上限 18 FPS，同時最多兩個影格等待確認。直連或中繼路徑會影響延遲。暫不支援音訊、檔案傳輸、鎖定畫面登入、提升權限、安全桌面、系統服務或複雜快捷鍵。尚未經獨立安全稽核，請保留其他復原電腦的方法。

## 建置與發佈

GitHub Actions 使用 Flutter 3.29.3、Go 1.25.5 和 Python 3。Windows 需要 Visual Studio C++ 和 MinGW。Android 建置環境需要 Linux、JDK 17、Android SDK 35 及 NDK 27.2.12479018。依工作流程設定環境，指定 `VERSION` 和 `GITHUB_OUTPUT` 後執行 `python tools/build.py`。中間產物僅供測試。

正式儲存庫的 main 分支在兩端驗證通過後簽署並發佈預覽版。發佈時請同步更新 [RELEASE_NOTES.md](RELEASE_NOTES.md)，未更新時使用提交標題。限制主分支寫入權限，將 32 位元組的隨機種子以標準 Base64 存入 Actions 密鑰 `PIGDESK_SIGNING_SEED`，並離線備份。請勿提交私密金鑰、權杖、真實帳號或裝置狀態。
