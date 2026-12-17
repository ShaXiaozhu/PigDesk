"""Pinned RustDesk integration for local PigDesk desktop streams."""
IO='src/client/io_loop.rs'
CONN='src/server/connection.rs'
ACTIVITY='flutter/android/app/src/main/kotlin/com/carriez/flutter_hbb/MainActivity.kt'

def once(s, before, after):
    if s.count(before)!=1: raise ValueError("Upstream drift: "+before)
    return s.replace(before,after)

def flow(name,s):
    if name=='src/client.rs':
        s=once(s,'let mut lr = LoginRequest {','''let mut lr = LoginRequest {
            video_ack_required: self.id.starts_with("127.0.0.1:"),''')
        s=once(s,'let view_only = self.get_toggle_option("view-only");','''// Initial profile for the private bridge. In-session controls still work.
        if self.id.starts_with("127.0.0.1:") {
            msg.image_quality = Default::default();
            msg.custom_image_quality = 14 << 8;
            msg.custom_fps = 20;
            *self.custom_fps.lock().unwrap() = Some(20);
        }
        let view_only = self.get_toggle_option("view-only");''')
    if name==IO:
        s=once(s,'Some(message::Union::VideoFrame(vf)) => {','''Some(message::Union::VideoFrame(vf)) => {
                    if self.handler.get_id().starts_with("127.0.0.1:") {
                        let mut misc = Misc::new();
                        misc.set_video_received(Default::default());
                        let mut ack = Message::new();
                        ack.set_misc(misc);
                        if peer.send(&ack).await.is_err() { return false; }
                    }''')
    if name==CONN:
        s=once(s,'video_ack_required: bool,','video_ack_required: bool,\n    pigdesk_flight: usize,')
        s=once(s,'video_ack_required: false,','video_ack_required: false,\n            pigdesk_flight: 0,')
        s=once(s,'if !conn.video_ack_required {','''// Grant at most three early fetches. The fourth waits for a receiver
                    // acknowledgement, subject to the upstream capture watchdog.
                    let window = conn.video_ack_required && conn.ip == "127.0.0.1";
                    if window && matches!(&value.union, Some(message::Union::VideoFrame(_))) {
                        conn.pigdesk_flight = conn.pigdesk_flight.saturating_add(1);
                    }
                    if !conn.video_ack_required || (window && conn.pigdesk_flight < 4) {''')
        s=once(s,'Some(misc::Union::VideoReceived(_)) => {','''Some(misc::Union::VideoReceived(_)) => {
                        if self.video_ack_required && self.ip == "127.0.0.1" {
                            let waiting = self.pigdesk_flight >= 4;
                            self.pigdesk_flight = self.pigdesk_flight.saturating_sub(1);
                            if !waiting { return true; }
                        }''')
    if name==ACTIVITY:
        s=once(s,'super.configureFlutterEngine(flutterEngine)','''super.configureFlutterEngine(flutterEngine)
        installPigVault(applicationContext, flutterEngine.dartExecutor.binaryMessenger)''')
    if name.endswith('/desktop/pages/desktop_home_page.dart'):
        s=once(s,'    super.initState();','''    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) resumePigDesk(context);
    });''')
    if name.endswith('/mobile/pages/home_page.dart'):
        s=once(s,'title: appTitle(),', "title: const Text('PigDesk'),")
        s=once(s,'    super.initState();','''    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) resumePigDesk(context);
    });''')
    return s

SETTINGS=['flutter/lib/desktop/pages/desktop_setting_page.dart','flutter/lib/mobile/pages/settings_page.dart']
def account(name,s):
    s=once(s,"import '../../common/widgets/login.dart';","import '../../pigdesk.dart';")
    if name==SETTINGS[0]:
        if s.count('  Widget accountAction() {')!=2: raise ValueError("account layout changed")
        for i in range(2):
            a=s.index('  Widget accountAction() {')
            b=s.index('\n  }',a)+4
            s=s[:a]+'  Widget accountAction() => const PigDeskButton();'+s[b:]
        s=once(s,'[accountAction(), useInfo()]','[accountAction()]')
    else:
        a=s.index('                title: Obx(() => Text(gFFI.userModel.userName.value.isEmpty')
        b=s.index('\n              ),',a)
        s=s[:a]+"""                title: const Text('Tailscale · 我的设备'),
                leading: const Icon(Icons.devices),
                onPressed: (context) { showPigDesk(context); },"""+s[b:]
    return s

TABS='flutter/lib/common/widgets/peer_tab_page.dart'
def tabs(s):
    left=s.index('    _TabEntry(\n        AddressBook(')
    right=s.index('  ];\n  RelativeRect?',left)
    if 'MyGroup(' not in s[left:right]: raise ValueError('missing device tab')
    s=s[:left]+"""    _TabEntry(const PigDeskDirectory(onlineOnly: false, key: ValueKey('pig-book'))),
    _TabEntry(const PigDeskDirectory(onlineOnly: true, key: ValueKey('pig-online'))),
"""+s[right:]
    s="import '../../pigdesk.dart';\n"+s
    return once(s,'                    if (stateGlobal.isPortrait.isTrue)\n                      ..._portraitRightActions(context)',"""                    if (model.currentTab == PeerTabIndex.ab.index ||
                        model.currentTab == PeerTabIndex.group.index)
                      const SizedBox.shrink()
                    else if (stateGlobal.isPortrait.isTrue)
                      ..._portraitRightActions(context)""")
