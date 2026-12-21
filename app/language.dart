import 'dart:io';
import 'dart:ui' show PlatformDispatcher;
import 'dart:ffi';
import 'package:ffi/ffi.dart';
import 'package:flutter/material.dart';
import 'package:path_provider/path_provider.dart';

enum Language {
  hans(Locale.fromSubtags(languageCode:'zh',scriptCode:'Hans'), '简体中文'),
  hant(Locale.fromSubtags(languageCode:'zh',scriptCode:'Hant'), '繁體中文'),
  en(Locale('en'), 'English');
  const Language(this.locale,this.label);
  final Locale locale;
  final String label;
}
Language resolveLanguage(List<Locale> locales) {
  for (final l in locales) {
    if(l.languageCode=='en')return Language.en;
    if(l.languageCode!='zh')continue;
    if(l.scriptCode=='Hans')return Language.hans;
    if(l.scriptCode=='Hant'||const {'HK','TW','MO'}.contains(l.countryCode))return Language.hant;
    return Language.hans;
  }
  return Language.en;
}

Language currentLang=Language.hans;
final selection=ValueNotifier<String>('system');
void syncLanguage(){
  final id=selection.value;
  currentLang=id=='system'?resolveLanguage(PlatformDispatcher.instance.locales):Language.values.byName(id);
  if(Platform.isWindows){
    final name='PIGDESK_UI_LANG'.toNativeUtf16(), value=currentLang.name.toNativeUtf16();
    try{
      DynamicLibrary.open('kernel32.dll').lookupFunction<
        Int32 Function(Pointer<Utf16>,Pointer<Utf16>),int Function(Pointer<Utf16>,Pointer<Utf16>)>(
        'SetEnvironmentVariableW')(name,value);
    }finally{malloc.free(name);malloc.free(value);}
  }
}

Future<File> languageFile()async=>File('${(await getApplicationSupportDirectory()).path}/language.txt');
Future<void> loadLanguage()async{
  try{
    final id=(await (await languageFile()).readAsString()).trim();
    if(Language.values.any((l)=>l.name==id)) selection.value=id;
  }catch(_){}
  syncLanguage();
}
class LanguageMenu extends StatelessWidget{
  const LanguageMenu({super.key});
  @override Widget build(BuildContext context)=>PopupMenuButton<String>(
    icon:const Icon(Icons.language),tooltip:Msg.language.text,
    onSelected:(id)async{
      selection.value=id;
      syncLanguage();
      try{
        final file=await languageFile();
        await file.parent.create(recursive:true);
        await file.writeAsString(id,flush:true);
      }catch(_){
        if(context.mounted)ScaffoldMessenger.of(context).showSnackBar(SnackBar(content:Text(Msg.saveError.text)));
      }
    },
    itemBuilder:(_)=>[
      CheckedPopupMenuItem(value:'system',checked:selection.value=='system',child:Text(Msg.system.text)),
      for(final l in Language.values)CheckedPopupMenuItem(value:l.name,checked:selection.value==l.name,child:Text(l.label)),
    ]);
}

String statusText(dynamic state)=>switch(state){
  'NeedsLogin'=>Msg.loginRequired.text,
  'NeedsMachineAuth'=>Msg.authorization.text,
  'NoState'||'Starting'||null||''=>Msg.starting.text,
  'Start failed'=>Msg.startError.text,
  'Local API failed'=>Msg.localError.text,
  'Status unavailable'=>Msg.unknownStatus.text,
  'Listen failed'=>Msg.listenError.text,
  'Stopped'=>Msg.stopped.text,
  _=>state.toString(),
};
String sessionText(String line){
  final fields=line.split('|');
  if(fields.length!=4)return line;
  final direction=fields[1]=='in'?Msg.incoming.text:Msg.outgoing.text;
  final reason=fields[2]=='end'?Msg.ended.text:fields[2]=='io'?Msg.interrupted.text:Msg.osError.fmt(fields[2]);
  return [fields.first,direction,reason,Msg.bytes.fmt(fields.last)].join(' · ');
}
enum Msg {
  linesTitle('中继线路','中繼線路','Relay routes'),
  linesAuto('自动择优','自動擇優','Automatic'),
  linesManual('手动首选','手動首選','Manual preference'),
  lineHome('本机中继节点','本機中繼節點','Local home relay'),
  linesFetch('获取线路','取得線路','Get routes'),
  linesTest('测试线路','測試線路','Test routes'),
  lineTimeout('未测通','未測通','Unavailable'),
  linesFailed('当前连接暂时无法接受操作，请等待线路刷新。','目前連線暫時無法接受操作，請等候線路重新整理。','Route control is not ready. Wait for the connection to refresh.'),
  lineMapError('未取得可用中继列表，请检查网络连接。','未取得可用中繼清單，請檢查網路連線。','No usable relay map. Check your network.'),
  lineSwitchError('节点偏好设置失败，请检查当前接收节点。','節點偏好設定失敗，請檢查目前接收節點。','Could not set relay preference. Check the current home relay.'),
  noHttps('本机 HTTPS 探测未测通，仍可手动选择已列出的地区。','本機 HTTPS 探測未測通，仍可手動選取已列出的地區。','No local HTTPS replies. Listed regions can still be selected manually.'),
  firstBand('首块','首塊','First band'),
  frameScore('整帧','整幀','Full frame'),
  frameCompare('正在比较实际整帧。手动测试最多 4 分钟，会消耗流量。操作远端即可停止比较。','正在比較實際整幀。手動測試最多 4 分鐘，會消耗流量。操作遠端即可停止比較。','Testing actual frames. Manual tests use data and take up to four minutes. Interact with the remote desktop to stop.'),
  noFrame('无法取得可比整帧。请确认两端已升级，开启低延迟自适应，使用软件解码并停止录屏。','無法取得可比整幀。請確認兩端已升級，開啟低延遲自適應，使用軟體解碼並停止錄影。','No comparable full frame. Update both apps, enable low-latency adaptive mode, use software decoding and stop recording.'),
  noSwitch('未确认候选节点切换或未取得可比整帧，已请求恢复原首选。','未確認候選節點切換或未取得可比整幀，已要求恢復原首選。','No confirmed switch or comparable frames. Requested the previous preference.'),
  frameCompared('首块和整帧均显示2 或 4 次中最慢的一次，Δ 为整帧差值。综合整帧、首块及波动排序，整帧明显改善才切换。','首塊和整幀均顯示2 或 4 次中最慢的一次，Δ 為整幀差值。綜合整幀、首塊及波動排序，整幀明顯改善才切換。','First band and full frame show the slowest of two or four trials. Δ is the full-frame gap. Ranking considers both times and jitter. Switching requires a clear full-frame improvement.'),
  frameRecovered('原线路已实际整帧超时；已选用相同画面设置下连续4次完整刷新均不超过250ms的替代线路。此为恢复测试，不等于50ms显示验收。','原線路已實際整幀超時；已選用相同畫面設定下連續4次完整刷新均不超過250ms的替代線路。此為恢復測試，不等於50ms顯示驗收。','The original full refresh timed out. Retained an alternate with four complete refreshes within 250ms at the same picture settings. Recovery is not 50ms display acceptance.'),
  frameStalled('原线路整帧超时；未确认可靠替代线路，已请求恢复原首选。','原線路整幀超時；未確認可靠替代線路，已要求恢復原首選。','The original full refresh timed out. No verified alternate; requested the previous preference.'),
  linesHint('HTTPS 只测本机到节点。自动模式比较实际整帧，直连优先。选择地区可指定接收首选，两端地图中的官方区域及受支持的大陆和台湾地区可请求对端同步试用。实际路径可能不同。','HTTPS 只測本機到節點。自動模式比較實際整幀，直連優先。選擇地區可指定接收首選，兩端地圖中的官方區域及支援的大陸和台灣地區可請求對端同步試用。實際路徑可能不同。','HTTPS measures the local leg. Automatic mode compares complete frames and favors direct connections. Select a preferred receiving region. Official regions on both maps and supported Taiwan and mainland China regions can request a matching peer trial. Actual paths may differ.'),


  scanCode("扫描电脑上的 PigDesk 二维码", "掃描電腦上的 PigDesk QR Code", "Scan the PigDesk QR code on your PC"),
  myDevices("Tailscale · 我的设备", "Tailscale · 我的裝置", "Tailscale · My devices"),
  devices("设备", "裝置", "Devices"),
  unnamed("未命名设备", "未命名裝置", "Unnamed device"),
  camera("未获得相机权限，请从列表选择电脑。", "無相機權限，請從清單選取電腦。", "Camera access unavailable. Choose a computer from the list."),
  invalidQR("二维码无效，或设备不在当前私网中。", "QR Code 無效，或裝置不在目前的私人網路中。", "Invalid QR code or device outside this network."),
  firstLogin("首次连接 · {0}", "首次連線 · {0}", "First connection · {0}"),
  editLogin("管理密码 · {0}", "管理密碼 · {0}", "Manage password · {0}"),
  connectingTo("正在连接 {0}", "正在連線至 {0}", "Connecting to {0}"),
  trusted("固定密码仅加密保存在本机。请在可信设备上使用。", "固定密碼只會加密儲存在本機。請在可信任的裝置上使用。", "The password is encrypted and stored only on this device. Use a trusted device."),
  password("这台电脑的固定访问密码", "這台電腦的固定存取密碼", "Access password for this computer"),
  autoConnect("打开应用时自动连接此电脑", "開啟應用程式時自動連線至此電腦", "Connect to this PC at startup"),
  forget("清除密码", "清除密碼", "Forget password"),
  cancel("取消", "取消", "Cancel"),
  saveConnect("保存并连接", "儲存並連線", "Save and connect"),
  updatePassword("更新密码", "更新密碼", "Update password"),
  saved("已保存。如提示密码错误，请在设备旁修改。", "已儲存。如密碼錯誤，請從裝置選單修改。", "Saved. If the password is incorrect, edit it in the device menu."),
  forgot("已清除该电脑密码", "已清除此電腦的密碼", "Password removed"),
  vaultError("本机密钥库操作失败，可清除后重试。", "本機金鑰庫操作失敗，請清除密碼後重試。", "Could not access secure storage. Clear the saved password and try again."),
  clearError("本机数据清除失败，请检查应用存储。", "無法清除本機資料，請檢查應用程式儲存空間。", "Could not clear local data. Check app storage."),
  changed("无法读取密码或连接已变化，请重新选择设备。", "無法讀取密碼或連線已變更，請重新選取裝置。", "Password unavailable or connection changed. Select the device again."),
  timeout("等待电脑上线超时，请手动选择。", "等待電腦上線逾時，請手動選取。", "Timed out waiting for the PC. Select it manually."),
  handshakeError("私网已连接，但未收到电脑的桌面握手。请检查被控端是否启用接收、是否已从设备列表移除此设备，以及双方版本是否匹配。", "私人網路已連線，但未收到桌面回應。請確認對方允許連入、未移除此裝置，且雙方版本相容。", "No desktop response over the private network. Check that the host accepts connections, has not removed this device and runs a compatible version."),
  noReply("请确认两端版本一致、登录同一账号且对方允许接收。", "請確認兩端版本一致、登入同一帳號且對方允許連入。", "Check both devices run the same version, use the same account and the PC accepts connections."),
  startError("启动失败，请检查应用文件及存储权限。", "啟動失敗，請檢查應用程式檔案及儲存權限。", "Could not start. Check app files and storage permissions."),
  listChanged("设备列表已变化，请重新选择。", "裝置清單已變更，請重新選取。", "Device list changed. Select again."),
  rename("编辑备注", "編輯備註", "Edit nickname"),
  confirmRemove("从本机删除设备？", "從本機移除裝置？", "Remove from this device?"),
  details("设备详情", "裝置詳細資料", "Device details"),
  confirmRestore("恢复设备？", "還原裝置？", "Restore device?"),
  alias("备注名", "備註名稱", "Nickname"),
  aliasHint("例如：书房电脑，留空恢复原名", "例如書房電腦，留空還原原名", "E.g. Office PC. Clear to use the original name."),
  deviceId("设备编号  {0}", "裝置編號  {0}", "Device ID  {0}"),
  tailscaleAdmin("在 Tailscale 管理设备", "在 Tailscale 管理裝置", "Manage in Tailscale"),
  removeHint("将断开该设备、清除本机保存的密码和自动连接，并阻止它通过本机 PigDesk 私网通道连接。可在“已删除”中恢复。其他客户端和 Tailscale 账号中的设备不受影响。", "將中斷連線、清除本機儲存的密碼與自動連線設定，並阻止此裝置透過本機 PigDesk 連入。可在「已移除」中還原。其他用戶端和 Tailscale 帳號不受影響。", "Disconnect this device, clear its saved password and automatic connection, and block access to this client. Restore it under Removed. Other clients and your Tailscale account are unaffected."),
  restoreHint("重新显示该设备并恢复同账号私网访问。已删除的密码不会恢复。", "重新顯示此裝置並恢復同帳號存取。已刪除的密碼不會還原。", "Show the device again and restore same-account access. Saved passwords cannot be recovered."),
  close("关闭", "關閉", "Close"),
  save("保存", "儲存", "Save"),
  remove("删除", "移除", "Remove"),
  restore("恢复", "還原", "Restore"),
  eraseError("设备已移除，但清除密码失败。请在退出登录时清除全部快捷密码。", "已移除裝置，但無法清除密碼。請登出並清除所有已儲存的密碼。", "Device removed, but its password could not be cleared. Sign out to clear all saved passwords."),
  renamed("备注已保存", "備註已儲存", "Nickname saved"),
  deleted("已从本机删除", "已從本機移除", "Removed locally"),
  restored("设备已恢复", "裝置已還原", "Device restored"),
  failed("未能完成操作，请检查设备状态和本机存储后重试。", "操作失敗，請檢查裝置狀態和本機儲存空間後重試。", "Check the device and local storage, then try again."),
  connecting("连接中", "連線中", "Connecting"),
  connect("连接", "連線", "Connect"),
  manage("管理设备", "管理裝置", "Manage device"),
  credentials("管理密码", "管理密碼", "Manage password"),
  deleteDevice("删除设备", "移除裝置", "Remove device"),
  direct("直连", "直連", "Direct"),
  relay("中继", "中繼", "Relay"),
  pending("待确认", "待確認", "Pending"),
  accessible("可访问的设备", "可存取的裝置", "Accessible devices"),
  addressBook("地址簿", "通訊錄", "Address book"),
  sharing("正在共享本机桌面", "正在分享本機桌面", "Sharing your desktop"),
  stop("立即停止", "立即停止", "Stop now"),
  lastSession("最近接收记录 · {0}", "最近連入紀錄 · {0}", "Last incoming session · {0}"),
  intro("登录 Tailscale 后，选择同账号下的在线电脑即可连接。", "登入 Tailscale 後，選取同帳號的上線電腦即可連線。", "Sign in to Tailscale and choose an online PC on your account."),
  windowsIntro("首次登录后，同一 Tailscale 账号下的个人设备可查看和控制这台电脑，关闭窗口后仍可连接。可随时暂停接收或加设访问密码。", "首次登入後，同一 Tailscale 帳號下的個人裝置可查看並控制此電腦，關閉視窗後仍可連線。可隨時暫停連入或加設密碼。", "Signing in for the first time lets your other personal Tailscale devices view and control this PC, even with the window closed. Pause access or add a password at any time."),
  starting("正在启动…", "正在啟動…", "Starting…"),
  login("使用 Tailscale 登录", "使用 Tailscale 登入", "Sign in with Tailscale"),
  leaving("正在退出…", "正在登出…", "Signing out…"),
  signedIn("已登录 · {0}", "已登入 · {0}", "Signed in · {0}"),
  status("状态 · {0}", "狀態 · {0}", "Status · {0}"),
  logoutError("退出失败，已暂停接收，请重试退出。", "登出失敗，已暫停連入，請重試登出。", "Sign-out failed. Incoming connections paused. Try signing out again."),
  retry("重试", "重試", "Retry"),
  browserError("无法打开授权页，请检查默认浏览器。", "無法開啟授權頁，請檢查預設瀏覽器。", "Cannot open the authorization page. Check your default browser."),
  browserLogin("在浏览器中登录 Tailscale", "在瀏覽器中登入 Tailscale", "Sign in with Tailscale in browser"),
  protected("本机访问密码已设置", "已設定本機存取密碼", "Access password set"),
  needPassword("已使用同账号验证，可选加设密码", "使用同帳號驗證，可另外設定密碼", "Verified by Tailscale account. Extra password optional."),
  setPassword("设置密码", "設定密碼", "Set password"),
  accept("接收同账号设备连接", "允許同帳號裝置連入", "Allow devices on my account to connect"),
  paused("已暂停", "已暫停", "Paused"),

  onlyTailscale("仅通过 Tailscale 接收", "僅允許透過 Tailscale 連入", "Tailscale connections only"),
  waiting("正在准备接收连接", "正在準備接收連線", "Preparing for connections"),
  hideCode("收起二维码", "收起 QR Code", "Hide QR code"),
  showCode("显示配对二维码", "顯示配對 QR Code", "Show pairing QR code"),
  scan("扫码连接", "掃碼連線", "Scan to connect"),
  resuming("正在恢复连接 · 取消", "正在恢復連線 · 取消", "Reconnecting · Cancel"),
  search("搜索备注、名称或 IP", "搜尋備註、名稱或 IP", "Search by nickname, name or IP"),
  removed("已删除", "已移除", "Removed"),
  noMatch("没有匹配的设备", "沒有符合的裝置", "No matching devices"),
  noRemoved("暂无已删除设备", "尚無已移除的裝置", "No removed devices"),
  noOnline("暂无在线电脑，请确认对方已登录 Tailscale。", "沒有上線的電腦，請確認對方已登入 Tailscale。", "No PCs online. Check that the other PC is signed in to Tailscale."),
  noDevices("暂无设备", "尚無裝置", "No devices"),
  others("其他设备（{0}）", "其他裝置（{0}）", "Other devices ({0})"),
  all("管理全部设备", "管理所有裝置", "Manage all devices"),
  route("路径 · {0}", "路徑 · {0}", "Route · {0}"),
  handshake("桌面握手 {0} ms", "桌面交握 {0} 毫秒", "Desktop handshake · {0} ms"),
  disconnect("断开当前连接", "中斷目前連線", "Disconnect"),
  logout("退出登录并清除本机快捷密码", "登出並清除本機已儲存的密碼", "Sign out and clear saved passwords"),
  updates("检查更新 · {0}", "檢查更新 · {0}", "Check for updates · {0}"),
  computers("在线电脑", "上線電腦", "Online PCs"),
  footer("PigDesk {0}  ·  检查更新", "PigDesk {0}  ·  檢查更新", "PigDesk {0}  ·  Check for updates"),
  localPassword("设置本机访问密码", "設定本機存取密碼", "Set local access password"),
  passwordHint("至少 10 个字符，请使用独立密码", "至少 10 個字元，請使用獨立密碼", "Use a unique password of at least 10 characters"),
  passwordChanged("访问密码已更新，原有入站会话已断开", "存取密碼已更新，原有連入工作階段已中斷", "Password changed. Incoming sessions disconnected."),
  saveError("保存失败，请检查本机存储", "儲存失敗，請檢查本機儲存空間", "Could not save. Check local storage."),
  verifying("正在验证设备…", "正在驗證裝置…", "Verifying device…"),
  refused("密码错误或电脑正在被控制，请返回管理密码。", "密碼錯誤或電腦正受控制，請返回管理密碼。", "Incorrect password or PC already in use. Go back to manage the password."),
  disconnected("连接已断开，请返回设备列表重连。", "連線已中斷，請返回裝置清單重新連線。", "Disconnected. Return to the device list to reconnect."),
  networkError("连接失败，请检查两端版本、接收状态和网络。", "連線失敗，請檢查雙方版本、連入設定和網路。", "Connection failed. Check both versions, incoming permissions and network."),
  sendText("发送文字", "傳送文字", "Send text"),
  send("发送", "傳送", "Send"),
  scroll("切换滚动模式", "切換捲動模式", "Toggle scrolling"),
  input("输入文字", "輸入文字", "Type text"),
  backspace("退格", "退格", "Backspace"),
  enter("回车", "換行", "Enter"),
  noRelease("暂时没有适用的版本。", "目前沒有適用的版本。", "No compatible release available."),
  upToDate("当前已是最新版本。", "目前已是最新版本。", "You’re up to date."),
  unsigned("版本缺少校验信息，已停止更新。", "缺少驗證資訊，已停止更新。", "Update stopped because verification data is missing."),
  available("发现新版 {0} · {1} MB", "發現新版本 {0} · {1} MB", "Version {0} available · {1} MB"),
  altDns("使用加密 DNS 重试","使用加密 DNS 重試","Retry with encrypted DNS"),
  dnsHelp("仅本次更新直连（不使用系统代理），向 Cloudflare 查询 GitHub 域名，不更改系统 DNS。","僅本次更新直連（不使用系統代理），向 Cloudflare 查詢 GitHub 網域，不變更系統 DNS。","For this update only, connect directly without a proxy and ask Cloudflare to resolve GitHub domains. System DNS stays unchanged."),
  adaptive("低延迟自适应","低延遲自適應","Adaptive low latency"),
  adaptiveHint("新版被控端按回包速度调整在途帧数，保持所选分辨率和 JPEG 质量。","新版被控端依回覆速度調整傳送中的畫面數，保留所選解析度與 JPEG 品質。","Updated hosts adapt in-flight frames while preserving the selected resolution and JPEG quality."),
  updateTimeout("连接 GitHub 超时，请稍后重试。","連線 GitHub 逾時，請稍後重試。","GitHub timed out. Try again later."),
  updateTls("无法验证 GitHub 的安全连接，请检查设备时间和证书。","無法驗證 GitHub 的安全連線，請檢查裝置時間和憑證。","GitHub TLS verification failed. Check the device clock and certificates."),
  updateData("无法解析版本信息，请稍后重试。","無法解析版本資訊，請稍後重試。","Invalid release information. Try again later."),
  updateTransport("GitHub 连接中断，请重试。","GitHub 連線中斷，請重試。","GitHub connection interrupted. Retry."),
  updateHost("连接 {0} 失败，备用查询也未成功。","連線 {0} 失敗，備用查詢也未成功。","Could not reach {0}. The alternate check also failed."),
  rateLimit("GitHub 请求次数已达上限，请稍后重试。", "GitHub 請求次數已達上限，請稍後重試。", "GitHub rate limit reached. Try again later."),
  checkError("检查失败，请检查网络。", "檢查失敗，請檢查網路。", "Unable to check for updates. Check your network."),
  selectingDownload("正在测速并选择下载线路…", "正在測速並選擇下載線路…", "Testing download routes…"),
  retryDownload("下载中断或校验失败，正在切换线路…", "下載中斷或驗證失敗，正在切換線路…", "Download interrupted or verification failed. Switching routes…"),
  preparing("正在准备更新…", "正在準備更新…", "Preparing update…"),
  downloading("正在下载 {0}%", "正在下載 {0}%", "Downloading {0}%"),
  validating("正在验证安装包…", "正在驗證安裝套件…", "Verifying package…"),
  confirm("请在系统窗口确认安装。", "請在系統視窗確認安裝。", "Confirm installation in the system dialog."),
  permission("请允许安装此来源的应用，返回后点「继续安装」。", "請允許此來源安裝應用程式，返回後點選「繼續安裝」。", "Allow installs from this source, then return and select Continue installation."),
  updateStorage("无法写入安装包，请检查磁盘空间和权限。","無法寫入安裝包，請檢查磁碟空間和權限。","Cannot save update. Check free space and permissions."),
  updateHash("安装包校验不符，已阻止安装。","安裝包校驗不符，已阻止安裝。","Package checksum mismatch. Installation blocked."),
  downloadError("下载或校验失败，请检查网络后重试。", "下載或驗證失敗，請檢查網路後重試。", "Download or verification failed. Check your network and try again."),
  installError("安装失败，请检查签名、磁盘空间和安装权限。", "安裝失敗，請檢查簽章、磁碟空間及安裝權限。", "Installation failed. Check the signature, disk space and permissions."),
  checkTitle("PigDesk · 检查更新", "PigDesk · 檢查更新", "PigDesk · Updates"),
  current("当前版本 {0}", "目前版本 {0}", "Current version {0}"),
  checkFailed("检查失败", "檢查失敗", "Check failed"),
  restartHint("请先结束远控会话。更新后将重启 PigDesk。", "請先結束遠端工作階段。更新後將重新啟動 PigDesk。", "End remote sessions first. PigDesk will restart after updating."),
  installHint("下载完成后需确认系统安装提示。", "下載完成後需確認系統安裝提示。", "Confirm installation after the download finishes."),
  again("重新检查", "重新檢查", "Check again"),
  resume("继续安装", "繼續安裝", "Continue installation"),
  restart("更新并重启", "更新並重新啟動", "Update and restart"),
  download("下载并安装", "下載並安裝", "Download and install"),
  language('语言','語言','Language'),
  system('跟随系统','跟隨系統','System default'),
  online('在线','上線','Online'),
  offline('离线','離線','Offline'),
  loginRequired('等待登录','等待登入','Waiting for sign-in'),
  authorization('等待设备授权','等待裝置授權','Waiting for device approval'),
  localError('本机网络接口启动失败','本機網路介面啟動失敗','Local network interface failed'),
  unknownStatus('暂时无法读取状态','暫時無法讀取狀態','Status unavailable'),
  listenError('无法监听本机端口','無法監聽本機連接埠','Cannot open local port'),
  stopped('已停止','已停止','Stopped'),
  incoming('主控端到桌面','主控端到桌面','Controller → Desktop'),
  outgoing('桌面到主控端','桌面到主控端','Desktop → Controller'),
  ended('已结束','已結束','Ended'),
  interrupted('传输中断','傳輸中斷','Interrupted'),
  osError('系统错误 {0}','系統錯誤 {0}','System error {0}'),
  sessionSettings("远控设置", "遠端設定", "Session settings"),
  operation("操控方式", "操作方式", "Controls"),
  directTouch("直接触控", "直接觸控", "Direct touch"),
  trackpad("触控板", "觸控板", "Trackpad"),
  watchOnly("仅观看", "僅觀看", "View only"),
  trackHelp("滑动移动指针，轻点左击，长按右击，双指滚动", "滑動移動指標，輕點左擊，長按右擊，雙指捲動", "Slide to move, tap to click, hold for right-click, scroll with two fingers"),
  quality("画质与帧率", "畫質與影格率", "Quality and frame rate"),
  economy("省流", "省流量", "Economy"),
  balanced("均衡", "平衡", "Balanced"),
  sharp("高清", "高畫質", "High quality"),
  smooth("流畅", "流暢", "Smooth"),
  decoding("图像解码", "影像解碼", "Image decoder"),
  engine("系统默认", "系統預設", "Default engine"),
  software("软件解码", "軟體解碼", "Software"),
  hostSound("允许共享本机系统声音", "允許分享本機系統音訊", "Allow sharing system audio"),
  audioScope("仅本次运行有效，不采集麦克风", "僅本次執行有效，不擷取麥克風", "Until app exit. Microphone excluded."),
  listen("播放远端声音", "播放遠端音訊", "Play remote audio"),
  soundDisabled("请在被控电脑的「我的设备」中允许共享系统声音", "請在遠端電腦的「我的裝置」中允許分享系統音訊", "Allow system audio in My devices on the remote PC"),
  soundError("音频设备不可用，请检查后重试", "音訊裝置無法使用，請檢查後重試", "Audio unavailable. Check the playback device and retry."),
  soundReady("系统声音已接通", "系統音訊已接通", "System audio connected"),
  monitorBg("显示数据背景","顯示資料背景","Show monitor background"),
  bgColor("背景颜色","背景顏色","Background color"),
  bgAlpha("背景不透明度","背景不透明度","Background opacity"),
  textAlpha("文字不透明度","文字不透明度","Text opacity"),
  releasesPage("打开官方发布页","開啟官方發佈頁","Open releases"),
  monitoring("性能监控", "效能監控", "Performance monitor"),
  submitTime("解码提交", "解碼提交", "Decoder submission"),
  frameTime("解码耗时", "解碼耗時", "Decode time"),
  capturePeak("采集编码峰值","擷取編碼峰值","Peak capture + encode"),
  measureFull("测试整帧回传","測試整幀回傳","Test full-frame delivery"),
  probeHelp("需两端升级至 0.1.148 或更高，开启低延迟自适应并使用 JPEG，暂停录像。测试会请求当前整帧。","需兩端升級至 0.1.148 或更新，開啟低延遲自適應並使用 JPEG，暫停錄影。測試會請求目前整幀。","Update both ends to 0.1.148 or later, use adaptive JPEG and stop recording. This requests one full frame."),
  probeWait("正在等待整帧…","正在等待整幀…","Waiting for a full frame…"),
  probeFail("未完成，请检查版本、路径或连接后重试","未完成，請檢查版本、路徑或連線後重試","Incomplete. Check versions, route and connection."),
  probeStages("请求至首块 / 收齐 / 解码 / 提交绘制","請求至首塊 / 收齊 / 解碼 / 提交繪製","Request to first band / received / decoded / submitted"),
  bandSpan("上次整帧首包至收齐","上次整幀首包至收齊","Last frame header to final byte"),
  inputStages("输入至分块帧首块到达、收齐、提交（仅匹配输入的帧）","輸入至分塊幀首塊到達、收齊、提交（僅匹配輸入的幀）","Input to first band, final byte and frame submission (matched inputs only)"),
  inputFrame("匹配输入至画面绘制提交（非实际屏幕显示）","匹配輸入至畫面繪製提交（非實際螢幕顯示）","Matched input to paint submission (not panel display)"),
  frameMissed("匹配帧未绘制或已被替换","匹配幀未繪製或已被替換","Matched frames not painted or superseded"),
  gatePeak("等回包峰值","等回覆峰值","Peak ACK wait"),
  pathProbe("路径探测","路徑探測","Path probe"),
  roundTrip("会话往返", "工作階段往返", "Session round trip"),
  oldHost("等待电脑响应，请确认被控端也已升级", "等待電腦回應，請確認遠端也已更新", "Waiting for the PC. Check that it is updated."),
  zoomPan("缩放与平移", "縮放與平移", "Zoom and pan"),
  restoreView("重置视图", "重設檢視", "Reset view"),
  rightClick("下次点击为右键", "下次點擊為右鍵", "Right-click next"),
  toolbar("会话工具", "工作階段工具", "Session tools"),
  fallbackDecoder("软件解码失败，已切回默认解码", "軟體解碼失敗，已切回預設解碼", "Software decoding failed. Restored the default decoder."),
  displayChoice("切换显示器", "切換顯示器", "Switch display"),
  customSize("自定义回传分辨率与帧率", "自訂串流解析度與影格率", "Custom stream size and frame rate"),
  sizeHelp("按屏幕比例适配，最大 3840 × 2160，1–60 FPS", "依螢幕比例縮放，最高 3840 × 2160，1–60 FPS", "Fits the screen aspect ratio, up to 3840 × 2160, 1–60 FPS"),
  accel("硬件解码", "硬體解碼", "Hardware"),
  noHardware("H.264 硬解不可用，已恢复 JPEG", "H.264 硬解無法使用，已恢復 JPEG", "Hardware H.264 unavailable. Restored JPEG."),
  pointerSpeed("指针速度", "指標速度", "Pointer speed"),
  hidePointer("隐藏远端光标", "隱藏遠端游標", "Hide remote cursor"),
  exitFull("退出全屏","退出全螢幕","Exit fullscreen"),
  immersive("全屏模式", "全螢幕模式", "Fullscreen"),
  pasteText("粘贴本机文本", "貼上本機文字", "Paste local text"),
  gestureHint("双指轻点右击，双指滑动滚动，捏合缩放。触控板轻点两次并按住可拖动。", "雙指輕點右擊，雙指滑動捲動，捏合縮放。觸控板點兩下並按住可拖曳。", "Two-finger tap to right-click, swipe to scroll or pinch to zoom. Double-tap and hold to drag on the trackpad."),
  chatFiles("会话聊天与文件", "對話與檔案", "Chat and files"),
  fileSaved("文件已保存", "檔案已儲存", "File saved"),
  fileLimit("每个文件最大 4 MB，部分类型以 .bin 保存", "單檔上限 4 MB，部分類型以 .bin 儲存", "Up to 4 MB per file. Some types save as .bin"),
  exchangeError("发送失败，请检查连接和文件大小", "傳送失敗，請檢查連線與檔案大小", "Could not send. Check the connection and file size."),
  snapshot("截图", "螢幕截圖", "Screenshot"),
  finishClip("停止并保存", "停止並儲存", "Stop and save"),
  startClip("录制短片", "錄製短片", "Record clip"),
  clipLimits("截图与无声录像仅适用于 JPEG。录像最长 2 分钟或 32 MB，离开会话前请停止保存。", "截圖及無聲錄影僅適用於 JPEG。最長 2 分鐘或 32 MB，離開前請停止儲存。", "JPEG only. Silent clips up to 2 min or 32 MB. Stop and save before leaving."),
  edgePan("鼠标靠近边缘时平移","滑鼠靠近邊緣時平移","Pan near viewport edges"),
  scaleView("画面缩放","畫面縮放","Zoom"),
  verifyLocal("核验官方版本", "核驗官方版本", "Verify installation"),
  licenseSummary("个人和单位内部自用免费。转售、收费代装、换标商业分发及收费远控服务需另行授权。", "個人及單位內部自用免費。轉售、收費代裝、換標商業散布及收費遠端服務需另行授權。", "Free for personal and internal use. Resale, paid installation, commercial rebranding and paid remote services require permission."),
  terms("授权条款", "授權條款", "License terms"),
  verifyOffline("暂时无法核验，请检查网络或稍后重试。", "暫時無法核驗，請檢查網路或稍後重試。", "Could not verify. Check the connection and retry."),
  officialMatch("已核验的文件与官方发布版本一致。", "已核驗的檔案符合官方發佈版本。", "Checked files match the official release."),
  verifyFailed("文件与官方版本不符，请从官方仓库重新下载。", "檔案與官方版本不符，請從官方儲存庫重新下載。", "Files differ from the official release. Download again from the official repository."),
  preferences("设置","設定","Settings"),
  defaultsHint("保存后用于新连接，当前会话仅应用手势设置。","儲存後用於新連線，目前連線僅套用手勢設定。","Defaults apply to new sessions. Gesture changes also apply now."),
  gestureSettings("自定义手势","自訂手勢","Customize gestures"),
  singleTap("单指轻点","單指輕點","Tap"),
  holdTap("长按","長按","Long press"),
  pairTap("双指轻点","雙指輕點","Two-finger tap"),
  leftButton("左键","左鍵","Left click"),
  rightButton("右键","右鍵","Right click"),
  doubleButton("双击","雙擊","Double click"),
  noAction("无操作","無操作","No action"),
  zoomSwipe("放大后单指拖动画面","放大後單指拖曳畫面","Pan with one finger when zoomed"),
  pairPan("双指滑动平移画面","雙指滑動平移畫面","Pan with two fingers"),
  wheelReverse("反转双指滚动方向","反轉雙指捲動方向","Reverse two-finger scrolling"),
  wheelSpeed("滚动速度","捲動速度","Scroll speed"),
  pinchZoom("捏合缩放","捏合縮放","Pinch to zoom"),
  imeAuto("点击输入框自动弹出键盘","點擊輸入框自動彈出鍵盤","Show keyboard for text fields"),
  imeHint("需新版 Windows 端支持。未识别时可点键盘按钮。","需新版 Windows 端支援。未辨識時可點鍵盤按鈕。","Requires an updated Windows host. Use the keyboard button for undetected fields."),
  landscapeMode("横屏全屏","橫向全螢幕","Landscape fullscreen"),
  factoryDefaults("恢复默认设置","還原預設值","Reset defaults"),
  panHelp("放大后单指滑动可查看边缘，按住再滑动可拖动物体。","放大後單指滑動可查看邊緣，按住再滑動可拖曳物件。","When zoomed, swipe to pan or hold then slide to drag an object."),
  bytes('{0} 字节','{0} 位元組','{0} bytes');

  final String hans,hant,en;
  const Msg(this.hans,this.hant,this.en);
  String get text=>switch(currentLang){
    Language.hans=>hans,Language.hant=>hant,Language.en=>en,
  };
  String fmt(Object? a,[Object? b])=>text.replaceAllMapped(RegExp(r'\{([01])\}'),
    (m)=>(m[1]=='0'?a:b)?.toString()??'');
}
