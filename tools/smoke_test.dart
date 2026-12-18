import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:pigdesk/main.dart';
import 'package:pigdesk/pig_update.dart';
void main(){
 testWidgets('offline home and directory', (tester)async{
  await tester.pumpWidget(const MaterialApp(home:Home()));
  expect(find.text('使用 Tailscale 登录'),findsOneWidget);
  await tester.tap(find.text('地址簿'));
  await tester.pumpAndSettle();
  expect(find.text('管理全部设备'),findsNothing);
  await tester.pumpWidget(const SizedBox());
 });
 test('device and release restrictions',(){
  expect(matchDevice('pigdesk:v1:test',[{'ID':'test'}]),'test');
  expect(matchDevice('pigdesk:v1:other',[{'ID':'test'}]),isNull);
  expect(pigAssetHost(Uri.parse('https://release-assets.githubusercontent.com.evil.test')),isFalse);
  expect(pigAssetHost(Uri.parse('https://release-assets.githubusercontent.com/a')),isTrue);
  expect(pigLatest([{'tag_name':'pigdesk-v0.1.23+1','draft':true,'assets':[]}],'x'),isNull);
 });
}
