from flow import once

PAGE='flutter/lib/desktop/pages/connection_page.dart'
MAIN='flutter/windows/runner/main.cpp'
WINDOW='flutter/windows/runner/flutter_window.cpp'
INPUTS=[PAGE,MAIN,WINDOW]

def desktop(root, changes, here, home, manifest):
    def read(name):
        return (root/name).read_text(encoding='utf8')
    changes[root/MAIN]=once(read(MAIN),'  window.SetQuitOnClose(true);','''  extern bool pigMainWindow;
  pigMainWindow = !is_cm_page && !is_install_page;
  window.SetQuitOnClose(true);''')
    win=once(read(WINDOW),'#include "win32_desktop.h"','#include "win32_desktop.h"\n'+(here/'tray.inc').read_text(encoding='utf8'))
    anchor='  // Give Flutter, including plugins, an opportunity to handle window messages.'
    changes[root/WINDOW]=once(win,anchor,'  if (PigTray(hwnd, message, wparam, lparam)) return 0;\n'+anchor)
    s=once(changes[root/home],'''        buildLeftPane(context),
        if (!isIncomingOnly) const VerticalDivider(width: 1),''','''        if (isIncomingOnly) buildLeftPane(context),''')
    changes[root/home]=once(s,'Expanded(child: ConnectionPage())','''Expanded(child: ConnectionPage(
        desktopCard: bind.isOutgoingOnly() ? null : ChangeNotifierProvider.value(
          value: gFFI.serverModel,
          child: Container(
            constraints: const BoxConstraints(minHeight: 186),
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(13),
              border: Border.all(color: Theme.of(context).colorScheme.background)),
            child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Padding(padding: const EdgeInsets.fromLTRB(20, 22, 20, 10),
                  child: Text(translate("Your Desktop"), style: Theme.of(context).textTheme.titleLarge)),
                buildPresetPasswordWarning(),
                buildIDBoard(context),
                buildPasswordBoard(context),
                Obx(() => buildHelpCards(stateGlobal.updateUrl.value)),
                buildPluginEntry(),
              ]),
          ),
        ),
      ))''')
    page=once(read(PAGE),'const ConnectionPage({Key? key})','final Widget? desktopCard;\n  const ConnectionPage({Key? key, this.desktopCard})')
    page=once(page,'width: 320 + 20 * 2,','width: 320 + 20 * 2,\n      constraints: const BoxConstraints(minHeight: 186),')
    page=once(page,'child: Column(\n          children: [\n            Row(', 'child: LayoutBuilder(builder: (context, area) => Column(\n          children: [\n            Row(')
    page=once(page,').paddingOnly(left: 12.0)),', ')).paddingOnly(left: 12.0)),')
    changes[root/PAGE]=once(page,'''            Row(
              children: [
                Flexible(child: _buildRemoteIDTextField(context)),
              ],
            ).marginOnly(top: 22),''','''            ConstrainedBox(constraints: BoxConstraints(maxHeight: area.maxHeight * .64), child: SingleChildScrollView(
              child: LayoutBuilder(builder: (context, box) {
                final remote = _buildRemoteIDTextField(context);
                final local = widget.desktopCard;
                if (local == null) return Align(alignment: Alignment.topLeft, child: remote);
                if (box.maxWidth < 640) {
                  return Column(crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [remote, const SizedBox(height: 12), local]);
                }
                return Align(alignment: Alignment.topLeft, child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 1216),
                  child: Row(crossAxisAlignment: CrossAxisAlignment.start,
                    children: [Expanded(child: remote), const SizedBox(width: 16), Expanded(child: local)])));
              }),
            )).marginOnly(top: 12, right: 12),''')
    p=root/manifest
    s=once(changes[p],'    <queries>', '    <uses-permission android:name="android.permission.REQUEST_INSTALL_PACKAGES" />\n    <queries>')
    changes[p]=once(s,'    </application>','''        <provider android:name=".PigUpdateProvider" android:authorities="${applicationId}.pigupdates"
            android:exported="false" android:grantUriPermissions="true">
            <meta-data android:name="android.support.FILE_PROVIDER_PATHS" android:resource="@xml/pig_updates" />
        </provider>
    </application>'''.replace('".PigUpdateProvider"', '"com.carriez.flutter_hbb.PigUpdateProvider"'))
    changes[p.parent/'res/xml/pig_updates.xml']='''<paths xmlns:android="http://schemas.android.com/apk/res/android">
    <cache-path name="updates" path="pig-updates/" />
</paths>'''

