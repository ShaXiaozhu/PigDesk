#!/usr/bin/env bash
# Compile and exercise the dialog separately from the RustDesk native engine.
set -euo pipefail
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/lib" "$tmp/test"
cp overlay/pigdesk.dart overlay/pig_update.dart "$tmp/lib/"
cd "$tmp"
cat >pubspec.yaml <<'YAML'
name: pigdesk_check
environment:
  sdk: '>=3.4.0 <4.0.0'
dependencies:
  flutter:
    sdk: flutter
  ffi: ^2.1.0
  qr_flutter: ^4.1.0
  qr_code_scanner: ^1.0.0
  url_launcher: ^6.3.1
  path_provider: ^2.1.1
  crypto: ^3.0.3
dev_dependencies:
  flutter_test:
    sdk: flutter
YAML
echo 'void connect(Object context, String id, {bool forceRelay = false, String? password}) {}' >lib/common.dart
cat >>lib/pigdesk.dart <<'DART'
Widget testDialog() => const _Devices();
List<dynamic> testRows(List peers,int tab,String text,bool deleted) => _rows(peers,tab,text,deleted);
Map<String,dynamic>? fixture;

DART
sed -i 's/info = _bridge?.read() ?? {}/info = fixture ?? _bridge?.read() ?? {}/;s/if (_bridge == null || signedOut)/if ((_bridge == null \&\& fixture == null) || signedOut)/' lib/pigdesk.dart
cat >test/dialog_test.dart <<'DART'
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:pigdesk_check/pigdesk.dart';
import 'package:pigdesk_check/pig_update.dart';
void main() {
  test("private download host restrictions", () {
    expect(pigAssetHost(Uri.parse("https://release-assets.githubusercontent.com/a")),isTrue);
    for (final url in ["https://release-assets.githubusercontent.com.evil.test/a", "http://objects.githubusercontent.com/a","https://bad@objects.githubusercontent.com/a"]) {
      expect(pigAssetHost(Uri.parse(url)), isFalse);
    }
  });
  test('project update ignores draft, unrelated tag and wrong platform', () {
    Map release(String tag, String name, {bool draft = false}) => {
      'tag_name':tag,'draft':draft,
      'assets':[{'name':name,'state':'uploaded','size':3}]
    };
    final data = [
      release('pigdesk-v0.1.12+1','a',draft:true),
      release('pigdesk-v0.1.11+1','w'),
      release('pigdesk-v0.1.9+4','a'),
      release('pigdesk-v0.1.10+2','a'),
      release('pigdesk-v0.1.10+1','a'),
      release('v1.5.5','a')
    ];
    expect(pigLatest(data,'a'),'0.1.10+2');
    expect(pigLatest(data,'w'),'0.1.11+1');
    expect(pigLatest(data,'x'),isNull);
  });
  final nodes = [
    {'ID':'unique-A','OS':'windows','Name':'pigdesk-pc','Online':true,'Alias':'家里电脑'},
    {'ID':'unique-B','OS':'windows','Name':'pigdesk-pc','Online':false,'Alias':'办公室'},
    {'ID':'unique-C','OS':'android','Name':'pigdesk-phone','Online':true},
    {'ID':'unique-D','OS':'windows','Name':'pigdesk-old','Online':true,'Removed':true},
  ];
  test('account book filtering, aliases and restoration',(){
    expect(testRows(nodes,1,'',false).length,2);
    expect(testRows(nodes,2,'',false).single['ID'],'unique-A');
    expect(testRows(nodes,0,'办公',false).single['ID'],'unique-B');
    expect(testRows(nodes,1,'',true).single['ID'],'unique-D');
  });
  testWidgets('signed in tabs and menu on narrow screens',(tester) async {
    fixture={'State':'Running','Account':'test','Peers':nodes,'Self':'mine'};
    addTearDown((){fixture=null;});
    for(final online in [false,true]) {
      await tester.pumpWidget(MaterialApp(home:Scaffold(body:SizedBox(width:325,child:PigDeskDirectory(onlineOnly:online,key:ValueKey(online))))));
      await tester.pump();
      expect(find.text('使用 Tailscale 登录'),findsNothing);
      expect(find.text('家里电脑'),findsOneWidget);
      expect(find.text('办公室'),online?findsNothing:findsOneWidget);
      expect(find.textContaining('unique-'),findsNothing);
      await tester.tap(find.byTooltip('管理设备').first);
      await tester.pumpAndSettle();
      expect(find.text('编辑备注'),findsOneWidget);
      expect(find.text('删除设备'),findsOneWidget);
      await tester.tap(find.text('编辑备注'));
      await tester.pumpAndSettle();
      expect(find.text('备注名'),findsOneWidget);
      await tester.tap(find.text('取消'));
      await tester.pumpAndSettle();
      await tester.pumpWidget(const SizedBox());
    }
  });
  test('scanned identifiers must refer to a visible device', () {
    final peers = [{'ID':'node1'}];
    expect(matchDevice('pigdesk:v1:node1', peers), 'node1');
    for (final code in ['pigdesk:v1:other','https://example.org','127.0.0.1:22','pigdesk:v1:node1/path',null]) {
      expect(matchDevice(code, peers), isNull);
    }
  });
  testWidgets('network requires opt-in', (tester) async {
    await tester.pumpWidget(MaterialApp(home: Scaffold(body: testDialog())));
    expect(find.text('使用 Tailscale 登录'), findsOneWidget);
    expect(find.text('连接桌面'), findsNothing);
    await tester.pumpWidget(const SizedBox());
  });
}
DART
flutter pub get
flutter test
