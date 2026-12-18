import 'dart:typed_data';
import 'package:pigdesk/language.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:pigdesk/main.dart';
import 'package:pigdesk/pig_update.dart';
void main(){
 test('MJPEG index alignment',(){
   final clip=makeClip([Uint8List(7),Uint8List(8)],640,480,100);
   final data=ByteData.sublistView(clip);
   expect(data.getUint32(4,Endian.little),clip.length-8);
   expect(String.fromCharCodes(clip.sublist(256,260)),'idx1');
   expect(data.getUint32(288,Endian.little),20);
 });
 test("custom profile bounds",(){expect(validProfile(3840,2160,60),isTrue);expect(validProfile(2160,3840,1),isTrue);expect(validProfile(8192,200,10),isFalse);expect(validProfile(3840,3840,30),isFalse);expect(validProfile(1280,720,61),isFalse);});
 testWidgets('offline home and directory', (tester)async{
  await tester.pumpWidget(const MaterialApp(home:Home()));
  expect(find.text('使用 Tailscale 登录'),findsOneWidget);
  await tester.tap(find.text('地址簿'));
  await tester.pumpAndSettle();
  expect(find.text('管理全部设备'),findsNothing);
  await tester.pumpWidget(const SizedBox());
 });
 test('language fallback and complete placeholders',(){
   expect(resolveLanguage([const Locale('zh','TW')]),Language.hant);
   expect(resolveLanguage([const Locale('zh','HK')]),Language.hant);
   expect(resolveLanguage([const Locale('zh','CN')]),Language.hans);
   expect(resolveLanguage([const Locale('fr')]),Language.en);
   for(final m in Msg.values){
     final fields=RegExp(r'\{[0-9]+\}');
     for(final value in [m.hant,m.en]){
       expect(value.trim(),isNotEmpty);
       expect(fields.allMatches(value).map((x)=>x[0]),fields.allMatches(m.hans).map((x)=>x[0]));
     }
   }
 });
 testWidgets('switch live without restarting', (tester) async {
   await tester.pumpWidget(const PigApp());
   await tester.pumpAndSettle();
   await tester.tap(find.byIcon(Icons.language));
   await tester.pumpAndSettle();
   await tester.tap(find.text('English'));
   await tester.pumpAndSettle();
   expect(find.text('Sign in with Tailscale'),findsOneWidget);
   await tester.tap(find.byIcon(Icons.language));
   await tester.pumpAndSettle();
   await tester.tap(find.text('繁體中文'));
   await tester.pumpAndSettle();
   expect(find.text('使用 Tailscale 登入'),findsOneWidget);
   await tester.pumpWidget(const SizedBox());
   selection.value='system';
   currentLang=Language.hans;
 });
 test('device and release restrictions',(){
  expect(pigOrder('0.1.119')!,greaterThan(pigOrder('0.1.118+1')!));
  expect(pigOrder('0.1.119beta'),isNull);
  expect(pigLatest([{'tag_name':'pigdesk-v0.1.119','draft':false,
    'assets':[{'name':'PigDesk.apk','size':80,'state':'uploaded'}]}],'PigDesk.apk'),'0.1.119');
  expect(matchDevice('pigdesk:v1:test',[{'ID':'test'}]),'test');
  expect(matchDevice('pigdesk:v1:other',[{'ID':'test'}]),isNull);
  expect(pigAssetHost(Uri.parse('https://release-assets.githubusercontent.com.evil.test')),isFalse);
  expect(pigAssetHost(Uri.parse('https://release-assets.githubusercontent.com/a')),isTrue);
  expect(pigLatest([{'tag_name':'pigdesk-v0.1.23+1','draft':true,'assets':[]}],'x'),isNull);
 });
}
