import 'dart:convert' show base64Decode;
import 'package:pigdesk/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main(){
 test('one bounded progress report before the real ACK',(){
   expect(bandProgress(576,720,1080,113000),55);
   expect(bandProgress(720,864,1080,180000),0);
   expect(bandProgress(432,0,1080,113000),0);
   expect(bandProgress(576,720,1080,1000),0);
   expect(bandProgress(576,720,1080,500000),0);
 });
 testWidgets('full frame test is bounded and cannot run twice', (tester)async{
   final screen=fixture();
   await tester.pumpWidget(MaterialApp(home:screen));
   final dynamic state=tester.state(find.byWidget(screen));
   state.monitor=true;
   state.adaptive=true;
   state.config.hardware=false;
   expect(state.canMeasure,isFalse);
   state.reuseSupported=true;
   expect(state.canMeasure,isTrue);
   state.requestFull();
   expect(state.canMeasure,isFalse);
   final id=state.probeId;
   state.requestFull();
   expect(state.probeId,id);
   await tester.pump(const Duration(seconds:21));
   expect(state.probeStart,-1);
   expect(state.measuring,isFalse);
   await tester.pumpWidget(const SizedBox());
   sentOps.clear();writeSizes.clear();
 });

 testWidgets('feedback requires a matching frame and stable path', (tester)async{
   final screen=fixture();
   await tester.pumpWidget(MaterialApp(home:screen));
   final dynamic state=tester.state(find.byWidget(screen));
   state.monitor=true;
   state.inputTimes[7]=state.clock.elapsedMilliseconds;
   state.frameTag=8;
   state.frameSubmitted();
   await tester.pump();
   expect(state.feedbackMs,isEmpty);
   state.frameTag=7;
   state.frameSubmitted();
   state.routeEpoch++;
   await tester.pump();
   expect(state.feedbackMs,isEmpty);
   state.inputTimes[9]=state.clock.elapsedMilliseconds;
   state.frameTag=9;
   state.frameSubmitted();
   await tester.pump();
   expect(state.feedbackMs.length,1);
   state.feedbackMs.clear();
   state.feedbackMs.addAll(List<int>.generate(20,(i)=>i+1));
   expect(state.feedbackLabel(),contains('P50 11 / P95 19 ms'));
   await tester.pumpWidget(const SizedBox());
   sentOps.clear();writeSizes.clear();
 });
 test('software relay decoder preserves lossless RGB pixels',(){
   final pixels=decodeFixture(base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAEklEQVR4nGNg157+5+8/BggFACzgB4HxukQ8AAAAAElFTkSuQmCC'));
   expect(pixels,orderedEquals([7,43,151,255,252,253,254,255,7,43,151,255,252,253,254,255]));
 });
 test('invalid and valid preferences',(){
   final clean=checkPrefs({'mode':9,'tap':-1,'wheel':999,'pinch':false,'hold':3,'fps':120,'width':900,'height':600});
   expect(clean['mode'],0);expect(clean['tap'],0);expect(clean['wheel'],10);expect(clean['hold'],3);
   expect(clean['pinch'],1);expect(clean['fps'],0);
   expect(checkPrefs({'width':1280,'height':720,'fps':45})['fps'],45);
   expect(checkPrefs(clean),clean);
   expect(monitorBackground(clean),Colors.transparent);
   final style=checkPrefs({'panel':1,'rgb':0x123456,'bgAlpha':50,'textAlpha':80});
   expect(monitorBackground(style),const Color(0x80123456));
   expect(monitorStyle(style).color, const Color(0xccffffff));
   expect(checkPrefs({'bgAlpha':-1,'textAlpha':101,'rgb':0x1000000})['textAlpha'],100);
   expect(checkPrefs(style),style);
 });
 testWidgets('custom gestures fit a narrow display', (tester)async{
   await tester.binding.setSurfaceSize(const Size(320,560));
   addTearDown(()=>tester.binding.setSurfaceSize(null));
   await tester.pumpWidget(MaterialApp(home:prefsFixture()));
   expect(find.byType(SwitchListTile),findsWidgets);
   expect(tester.takeException(),isNull);
 });
 testWidgets('direct IME waits for composition and sends committed text once', (tester)async{
   sentOps.clear();
   await tester.pumpWidget(MaterialApp(home:fixture()));
   expect(tester.getCenter(find.byIcon(Icons.screen_rotation)).dx,greaterThan(tester.getCenter(find.byIcon(Icons.tune)).dx));
   await tester.tap(find.byIcon(Icons.keyboard));await tester.pump();
   expect(find.byType(AlertDialog),findsNothing);
   expect(tester.testTextInput.isVisible,isTrue);
   tester.testTextInput.updateEditingValue(const TextEditingValue(text:'\u200bni',
     selection:TextSelection.collapsed(offset:3),composing:TextRange(start:1,end:3)));
   await tester.pump();expect(sentOps,isEmpty);
   tester.testTextInput.updateEditingValue(const TextEditingValue(text:'\u200b你',selection:TextSelection.collapsed(offset:2)));
   await tester.pump();expect(sentOps,[6]);
   tester.testTextInput.updateEditingValue(const TextEditingValue(text:'',selection:TextSelection.collapsed(offset:0)));
   await tester.pump();expect(sentOps,[6,7]);
   await tester.pumpWidget(const SizedBox());sentOps.clear();
 });
 testWidgets('point-verified taps keep a single composing IME', (tester)async{
   tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
   final screen=fixture();
   await tester.pumpWidget(MaterialApp(home:screen));
   await tester.pump();
   final dynamic state=tester.state(find.byWidget(screen));
   void reply(int result){
     state.askedAt=state.clock.elapsedMilliseconds;
     state.applyEditReply(state.focusId,result);
   }
   reply(1);await tester.pump();
   expect(tester.testTextInput.isVisible,isFalse);
   reply(3);await tester.pumpAndSettle();
   expect(state.imeFocus.hasFocus,isTrue);
   expect(tester.testTextInput.isVisible,isTrue);
   const composing=TextEditingValue(text:'\u200bni',selection:TextSelection.collapsed(offset:3),
      composing:TextRange(start:1,end:3));
   tester.testTextInput.updateEditingValue(composing);
   await tester.pump();
   tester.testTextInput.log.clear();
   for(int i=0;i<3;i++){
     await tester.tapAt(const Offset(320,300));await tester.pump();
     reply(3);await tester.pump();
   }
   expect(tester.testTextInput.isVisible,isTrue);
   expect(state.ime.value,composing);
   expect(tester.testTextInput.log.where((call)=>const ['TextInput.hide','TextInput.show','TextInput.clearClient'].contains(call.method)),isEmpty);
   final int old=state.focusId;
   reply(2);await tester.pumpAndSettle();
   expect(tester.testTextInput.isVisible,isFalse);
   state.askedAt=state.clock.elapsedMilliseconds;
   state.applyEditReply(old,3);await tester.pump();
   expect(tester.testTextInput.isVisible,isFalse);
   await tester.pumpWidget(const SizedBox());sentOps.clear();writeSizes.clear();
 });
 testWidgets('touch, right click, wheel, pinch and session menu', (tester)async{
   await tester.pumpWidget(MaterialApp(home:fixture()));
   const a=Offset(320,300),b=Offset(420,300);
   writeSizes.clear();
   await tester.tapAt(a);
   expect(sentOps,[2,3]);
   expect(writeSizes,[10]);
   sentOps.clear();
   final p=await tester.startGesture(a,pointer:11);
   final q=await tester.startGesture(b,pointer:12);
   await q.up();await p.up();
   expect(sentOps,[4]);
   sentOps.clear();
   final u=await tester.startGesture(a,pointer:13);
   final v=await tester.startGesture(b,pointer:14);
   await u.moveBy(const Offset(0,10));await v.moveBy(const Offset(0,10));
   await u.moveBy(const Offset(-35,18));await v.moveBy(const Offset(28,19));
   await u.up();await v.up();
   await tester.pump();
   expect(wheelOps.first,greaterThan(0));
   expect(tester.widget<InteractiveViewer>(find.byType(InteractiveViewer)).transformationController!.value.getMaxScaleOnAxis(),1);
   wheelOps.clear();
   final r=await tester.startGesture(a,pointer:21);
   final s=await tester.startGesture(b,pointer:22);
   await r.moveBy(const Offset(0,-15));await s.moveBy(const Offset(0,-15));
   await s.up();await r.up();
   expect(wheelOps.first,lessThan(0));
   expect(sentOps,contains(5));
   expect(sentOps, isNot(contains(2)));
   sentOps.clear();
   final m=await tester.startGesture(a,pointer:15);
   final n=await tester.startGesture(b,pointer:16);
   await n.moveBy(const Offset(90,0));await n.up();await m.up();
   await tester.pump();
   expect(sentOps,isEmpty);
   expect(tester.widget<InteractiveViewer>(find.byType(InteractiveViewer)).transformationController!.value.getMaxScaleOnAxis(),greaterThan(1));
   final view=tester.widget<InteractiveViewer>(find.byType(InteractiveViewer)).transformationController!;
   final before=view.value.getTranslation().x;
   await tester.dragFrom(a,const Offset(80,0));await tester.pump();
   expect(view.value.getTranslation().x,greaterThan(before));
   expect(sentOps,isEmpty);
   await tester.tapAt(a);
   expect(sentOps,[2,3]);
   await tester.tap(find.byIcon(Icons.tune));await tester.pumpAndSettle();
   expect(find.text('切换显示器'),findsOneWidget);
   expect(find.text('硬件解码'),findsOneWidget);
   await tester.tap(find.text('仅观看'));await tester.pump();
   await tester.tap(find.byIcon(Icons.close));await tester.pumpAndSettle();
   sentOps.clear();
   await tester.tapAt(a);
   expect(sentOps,isEmpty);
   await tester.pumpWidget(const SizedBox());
 });
}
