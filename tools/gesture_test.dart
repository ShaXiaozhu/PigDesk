import 'dart:ui' as ui;
import 'dart:typed_data' show Uint8List;
import 'dart:convert' show base64Decode;
import 'package:pigdesk/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

void main(){
 testWidgets('active relay scan requests hints on the first 100 ms tick',(tester)async{
   tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
   addTearDown((){fixtureRoute=null;sentOps.clear();writeSizes.clear();tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);});
   final screen=fixture();
   await tester.pumpWidget(MaterialApp(home:screen));
   final dynamic state=tester.state(find.byWidget(screen));
   state.reuseSupported=true;state.adaptive=true;state.config.hardware=false;
   final scan=<String,dynamic>{'Route':'Relay','LineBusy':true,'LineNotice':'scan'};
   writeSizes.clear();sentOps.clear();
   state.lineTick(scan);
   expect(state.trialPoll.isActive,isTrue);
   fixtureRoute={...scan,'RouteSurvey':172};
   await tester.pump(const Duration(milliseconds:99));
   expect(writeSizes,isEmpty);
   await tester.pump(const Duration(milliseconds:1));
   expect(writeSizes,[5]);
   await tester.pump(const Duration(milliseconds:100));
   expect(writeSizes,[5]);
   fixtureRoute={'Route':'Relay','Comparing':true};
   await tester.pump(const Duration(milliseconds:100));
   expect(state.trialPoll.isActive,isTrue);
   fixtureRoute={'Route':'Relay'};
   await tester.pump(const Duration(milliseconds:100));
   expect(state.trialPoll,isNull);
   for(final invalid in [{'ManualLine':1},{'PeerRelayed':true},{'Route':'Direct'}]){
     state.lineTick(scan);state.lineTick({...scan,...invalid});
     expect(state.trialPoll,isNull);
   }
   state.lineTick(scan);
   tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
   expect(state.trialPoll,isNull);
   state.lineTick(scan);
   expect(state.trialPoll,isNull);
   await tester.pumpWidget(const SizedBox());
 });
 testWidgets('only painted tagged single-packet changes trigger idle relay checks',(tester)async{
   tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
   addTearDown((){fixtureRoute=null;sentOps.clear();writeSizes.clear();});
   final screen=fixture();
   await tester.pumpWidget(MaterialApp(home:screen));
   final dynamic state=tester.state(find.byWidget(screen));
   state.monitor=false;state.reuseSupported=true;state.adaptive=true;state.config.hardware=false;
   final relay=<String,dynamic>{'Route':'Relay','HomeDERP':'hkg','PeerHomeDERP':'tok'};
   fixtureRoute=relay;state.samplePath=state.pathKey(relay);
   void submit(int tag,{int ms=70,bool paint=true,bool reverse=false,bool known=true}){
     final int now=state.clock.elapsedMilliseconds;
     final int prior=state.layers.revision;
     if(known)state.inputTimes[tag]=now-ms;
     state.frameTag=tag;
     if(paint)state.picture=state.picture.clone();
     final RelayPacket packet=(kind:9,data:Uint8List(8),headerUs:(now+(reverse?1:-2))*1000,receivedUs:now*1000);
     state.present(Stopwatch()..start(),priorRevision:prior,credited:true,packet:packet);
   }
   submit(1,ms:650,paint:false);
   await tester.pump();
   submit(2,ms:650);fixtureRoute={'Route':'Direct'};
   await tester.pump();fixtureRoute=relay;
   submit(3,ms:650,reverse:true);await tester.pump();
   state.probeStart=0;submit(4,ms:650);state.probeStart=-1;
   await tester.pump();
   state.inputTimes[5]=state.clock.elapsedMilliseconds-900;
   submit(6);await tester.pump();
   submit(5,known:false);await tester.pump();
   submit(6,known:false);await tester.pump();
   submit(7);await tester.pump();
   submit(8);await tester.pump();
   expect(state.pendingRouteUntil,0);
   submit(9);await tester.pump();
   expect(state.pendingRouteUntil,greaterThan(0));
   expect(state.feedbackMs,isEmpty);
   state.monitor=true;submit(10);await tester.pump();
   expect(state.feedbackMs.length,1);
   expect(state.fullTimings,isEmpty);
   await tester.pumpWidget(const SizedBox());
 });
 testWidgets('only one bounded survey on a foreground relay scan',(tester)async{
   tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
   final screen=fixture();
   await tester.pumpWidget(MaterialApp(home:screen));
   final dynamic state=tester.state(find.byWidget(screen));
   state.monitor=false;state.reuseSupported=true;state.adaptive=true;state.config.hardware=false;
   writeSizes.clear();sentOps.clear();
   final relay=<String,dynamic>{'Route':'Relay','RouteSurvey':0x145};
   state.lineTick({...relay,'ManualLine':9});
   state.lineTick({...relay,'Route':'Direct'});
   state.lineTick({...relay,'PeerRelayed':true});
   state.lineTick({...relay,'RouteSurvey':65536});
   expect(writeSizes,isEmpty);
   state.lineTick(relay);state.lineTick(relay);
   expect(writeSizes,[5]);expect(sentOps,[12]);expect(state.lastSurvey,0x145);
   state.lineTick({...relay,'RouteSurvey':0x146});
   expect(writeSizes,[5,5]);
   await tester.pumpWidget(const SizedBox());
   sentOps.clear();writeSizes.clear();
 });
 test('bottom-heavy compact updates report only fresh, bounded progress',(){
   final first=timedBandProgress(576,720,1080,14336,40000);
   expect(first,(7<<8)|10);
   expect(compactTailProgress(720,864,1080,24576,80000,first>>8),(12<<8)|20);
   expect(compactTailProgress(720,864,1080,16384,80000,7),0);
   expect(compactTailProgress(720,864,1080,24576,120001,7),0);
   expect(compactTailProgress(720,864,1080,24576,0,7),0);
   expect(compactTailProgress(720,864,1080,49152,80000,7),0);
   expect(compactTailProgress(864,1008,1080,28672,88000,7),0);
   expect(compactTailProgress(720,0,1080,32028,88000,7),0);
 });
 test('late progress crosses 80 percent once with bounded measured time',(){
   expect(timedBandProgress(720,864,1080,196608,144000),(96<<8)|36);
   expect(timedBandProgress(864,1008,1080,215040,150000),0);
   expect(timedBandProgress(720,864,1080,196608,160001),0);
   expect(timedBandProgress(720,864,1080,48000,80000),0);
 });
 testWidgets('pointer size and hotspots survive viewer zoom and pan',(tester)async{
   await tester.pumpWidget(MaterialApp(home:fixture()));
   final dynamic remote=tester.state(find.byType(fixture().runtimeType));
   remote.arrow.value=const Offset(.5,.5);
   remote.pointerPreview.value=const Offset(.5,.5);
   final viewer=find.byType(InteractiveViewer);
   final view=tester.widget<InteractiveViewer>(viewer).transformationController!;
   final center=tester.getCenter(viewer)-tester.getTopLeft(viewer);
   for(final scale in [1.0,2.5,5.0,1.0]){
     final shift=scale==1?Offset.zero:const Offset(23,-18);
     final delta=center*(1-scale)+shift;
     view.value=Matrix4.identity()..translate(delta.dx,delta.dy)..scale(scale);
     await tester.pump();
     void check(String key,Offset hotspot,Offset extent){
       final RenderBox box=tester.renderObject(find.byKey(ValueKey(key)));
       final origin=box.localToGlobal(Offset.zero);
       expect(box.localToGlobal(hotspot),offsetMoreOrLessEquals(tester.getCenter(viewer)+shift));
       expect(box.localToGlobal(extent)-origin,offsetMoreOrLessEquals(extent));
     }
     check('remote-arrow',const Offset(1,1),const Offset(16,22));
     check('touch-ring',const Offset(8,8),const Offset(16,16));
   }
   await tester.pumpWidget(const SizedBox.shrink());
 });
 test('adaptive probe intervals back off for large or slow frames',(){
   expect(relayTrialPause(48,58683),1000);
   expect(relayTrialPause(450,58683),1800);
   expect(relayTrialPause(1001,58683),4000);
   expect(relayTrialPause(30,300000),4000);
   expect(relayTrialPause(0,0),4000);
   expect(relayTrialPause(675,32028,first:610),1000);
   expect(relayTrialPause(675,32028,first:525),1200);
   expect(relayTrialPause(675,32028,first:524),2700);
   expect(relayTrialPause(675,32028,first:700),2700);
   expect(relayTrialPause(675,160000,first:610),2700);
   expect(relayTrialPause(1900,32028,first:1800),4000);
 });
 testWidgets('cached pixels survive release and expire on slot replacement',(tester)async{
   final cache=RelayStrips();
   final packet=Uint8List(130)..[0]=2..[1]=20;
   cache.read(packet);
   final recorder=ui.PictureRecorder();
   ui.Canvas(recorder).drawColor(const Color(0xff123456),ui.BlendMode.src);
   final picture=recorder.endRecording();
   final image=picture.toImageSync(40,20);
   picture.dispose();
   cache.remember(2,image);
   image.dispose();
   final clone=cache.restore(2)!;
   cache.read(packet);
   expect(cache.restore(2),isNull);
   expect(clone.width,40);
   cache.dispose();clone.dispose();
 });
 testWidgets('reject malformed lossless tile dimensions before native decode',(tester)async{
   final screen=fixture();
   await tester.pumpWidget(MaterialApp(home:screen));
   final dynamic state=tester.state(find.byWidget(screen));
   state.reuseSupported=true;
   final packet=Uint8List(12)..[3]=32..[5]=32;
   await expectLater(state.decodeInk(packet,64,32,atlas:true),throwsFormatException);
   packet[1]=16;
   await expectLater(state.decodeInk(packet,32,32,atlas:true),throwsFormatException);
   packet[1]=0;
   state.reuseSupported=false;
   await expectLater(state.decodeInk(packet,32,32,atlas:true),throwsFormatException);
   await tester.pumpWidget(const SizedBox());
 });

 test('revisit restores exact bytes and rejects invalid references',(){
   final cache=RelayStrips();
   final ref=Uint8List.fromList([7]);
   expect(()=>cache.read(ref),throwsFormatException);
   final packet=Uint8List(130)..[0]=7..[1]=20..[129]=55;
   cache.read(packet);
   packet[129]=9;
   final (kind,data)=cache.read(ref);
   expect(kind,20);expect(data.last,55);
   expect(()=>cache.read(Uint8List.fromList([24])),throwsFormatException);
   packet[1]=19;
   expect(()=>cache.read(packet),throwsFormatException);
 });
 testWidgets('Windows composition, commit and hardware shortcuts', (tester)async{
   windowsInputTest=true;
   addTearDown((){windowsInputTest=false;sentOps.clear();writeSizes.clear();});
   final screen=fixture();
   await tester.pumpWidget(MaterialApp(home:screen));
   await tester.pumpAndSettle();
   final dynamic state=tester.state(find.byWidget(screen));
   expect(state.imeFocus.hasFocus,isTrue);
   sentOps.clear();inputUnits.clear();
   await tester.sendKeyEvent(LogicalKeyboardKey.keyN,character:'n');
   tester.testTextInput.updateEditingValue(const TextEditingValue(text:'\u200bni',
     selection:TextSelection.collapsed(offset:3),composing:TextRange(start:1,end:3)));
   await tester.pump();expect(sentOps,isEmpty);
   const phrase='你好A🙂';
   tester.testTextInput.updateEditingValue(const TextEditingValue(text:'\u200b$phrase',selection:TextSelection.collapsed(offset:6)));
   await tester.pump();
   expect(inputUnits,phrase.codeUnits);
   await tester.sendKeyEvent(LogicalKeyboardKey.backspace);
   await tester.sendKeyDownEvent(LogicalKeyboardKey.controlLeft);
   await tester.sendKeyEvent(LogicalKeyboardKey.keyC);
   await tester.sendKeyUpEvent(LogicalKeyboardKey.controlLeft);
   expect(sentOps,[6,6,6,6,6,7,13]);
   await tester.pumpWidget(const SizedBox());
 });
 test('one bounded progress report before the real ACK',(){
   expect(timedBandProgress(288,432,1080,86016,119999),(42<<8)|30);
   expect(timedBandProgress(432,576,1080,86016,120000),0);
   expect(timedBandProgress(288,432,1080,86016,240001),0);
   expect(bandProgress(576,720,1080,113000),55);
   expect(bandProgress(720,864,1080,180000),0);
   expect(bandProgress(432,0,1080,113000),0);
   expect(bandProgress(576,720,1080,1000),0);
   expect(bandProgress(576,720,1080,500000),0);
 });
 testWidgets('route frame request works without overlay and rejects stale tickets',(tester)async{
   tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
   final screen=fixture();
   await tester.pumpWidget(MaterialApp(home:screen));
   final dynamic state=tester.state(find.byWidget(screen));
   state.monitor=false;state.reuseSupported=true;state.adaptive=true;state.config.hardware=false;
   writeSizes.clear();sentOps.clear();
   state.lineTick(<String,dynamic>{'FrameTicket':3,'Route':'Relay'});
   expect(writeSizes,[70]);
   expect(sentOps,[11,...List.filled(11,12),10,12]);
   expect(state.lineTicket,3);
   expect(state.probeStart,greaterThanOrEqualTo(0));
   final id=state.probeId;
   state.lineTick(<String,dynamic>{'FrameTicket':3,'Route':'Relay'});
   expect(state.probeId,id);
   state.lineTick(<String,dynamic>{'FrameTicket':0,'Route':'Direct'});
   expect(state.lineTicket,0);
   expect(state.probeStart,-1);
   await tester.pumpWidget(const SizedBox());
   sentOps.clear();writeSizes.clear();
 });
 testWidgets('route probe cancels on actual lifecycle transition and resumes only in foreground',(tester)async{
   tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
   addTearDown(()=>tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed));
   final screen=fixture();
   await tester.pumpWidget(MaterialApp(home:screen));
   final dynamic state=tester.state(find.byWidget(screen));
   state.monitor=false;state.reuseSupported=true;state.adaptive=true;state.config.hardware=false;
   state.config.width=640;state.config.height=360;
   state.lineTick(<String,dynamic>{'FrameTicket':5,'Route':'Relay'});
   expect(state.lineTicket,5);expect(state.probeStart,greaterThanOrEqualTo(0));
   expect(state.probeTimeout.isActive,isTrue);
   for(int i=0;i<3;i++){
     expect(state.targetWatch.note(1000+i*100,30,56,65),isFalse);
   }
   // Notify the binding rather than invoking the state callback directly;
   // this also checks that the fixture keeps the real observer registered.
   tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
   expect(state.lineTicket,0);expect(state.probeStart,-1);
   expect(state.probeTimeout.isActive,isFalse);
   expect(state.targetWatch.note(1300,30,56,65),isFalse); // old watch reset
   state.probeNext=0; // isolate the foreground check from ordinary cooldown
   state.lineTick(<String,dynamic>{'FrameTicket':6,'Route':'Relay'});
   expect(state.lineTicket,0);expect(state.probeStart,-1);
   tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
   state.lineTick(<String,dynamic>{'FrameTicket':6,'Route':'Relay'});
   expect(state.lineTicket,6);expect(state.probeStart,greaterThanOrEqualTo(0));
   state.lineTick(<String,dynamic>{'FrameTicket':0,'Route':'Direct'});
   expect(state.probeStart,-1);expect(state.probeTimeout.isActive,isFalse);
   await tester.pumpWidget(const SizedBox());
   sentOps.clear();writeSizes.clear();
 });
 testWidgets('full frame test is bounded and cannot run twice', (tester)async{
   tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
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

 testWidgets('slow first reply schedules an idle comparison with monitor off', (tester)async{
   final screen=fixture();
   await tester.pumpWidget(MaterialApp(home:screen));
   final dynamic state=tester.state(find.byWidget(screen));
   state.monitor=false;
   state.ready=true;
   state.reuseSupported=true;
   state.adaptive=true;
   state.config.hardware=false;
   state.samplePath='Relay tok';
   final int now=state.clock.elapsedMilliseconds;
   for(final id in [18,19]){
     state.inputTimes[id]=now-380;
     state.frameTag=id;
     state.frameSubmitted(priorRevision:state.layers.revision,firstMs:now-40,receivedMs:now);
     expect(state.pendingRouteUntil>now,id==19);
   }
   state.pendingRouteUntil=0;
   state.inputTimes[20]=now-2400;
   state.frameTag=20;
   state.frameSubmitted(priorRevision:state.layers.revision,firstMs:now-12,receivedMs:now,series:'Relay');
   expect(state.pendingRouteUntil,greaterThan(now));
   expect(state.feedbackMs,isEmpty);
   state.lineTick(<String,dynamic>{'Route':'Direct'});
   expect(state.pendingRouteUntil,0);
   await tester.pumpWidget(const SizedBox());
 });

 testWidgets('feedback requires a newly painted matching frame and stable path', (tester)async{
   tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
   final screen=fixture();
   await tester.pumpWidget(MaterialApp(home:screen));
   final dynamic state=tester.state(find.byWidget(screen));
   int nextFrame(){
     final int prior=state.layers.revision;
     state.picture=state.picture.clone();
     return prior;
   }
   state.monitor=true;
   state.samplePath=state.pathKey(null);
   state.inputTimes[7]=state.clock.elapsedMilliseconds;
   state.frameTag=8;
   state.frameSubmitted(priorRevision:nextFrame());
   await tester.pump();
   expect(state.feedbackMs,isEmpty);
   state.frameTag=7;
   state.frameSubmitted(priorRevision:nextFrame());
   state.routeEpoch++;
   await tester.pump();
   expect(state.feedbackMs,isEmpty);
   state.inputTimes[9]=state.clock.elapsedMilliseconds;
   state.frameTag=9;
   state.frameSubmitted(priorRevision:nextFrame());
   await tester.pump();
   expect(state.feedbackMs.length,1);
   expect(state.fullTimings,isEmpty);
   final int now=state.clock.elapsedMilliseconds;
   state.inputTimes[10]=now-400;
   state.frameTag=10;
   state.frameSubmitted(priorRevision:nextFrame(),firstMs:now-200,receivedMs:now-20,series:'Relay');
   await tester.pump();
   expect(state.fullTimingsLabel(),contains('200 / 200 · 380 / 380'));
   state.inputTimes[11]=now;
   state.frameTag=11;
   state.frameSubmitted(priorRevision:nextFrame(),firstMs:now,receivedMs:now,series:'Direct');
   await tester.pump();
   expect(state.fullTimings.length,1);
   expect(state.fullTimingsLabel(),contains('Direct'));
   // A cursor or other unrelated frame callback cannot credit a desktop
   // revision that was never submitted to the painter.
   state.inputTimes[12]=now;
   state.frameTag=12;
   state.frameSubmitted(priorRevision:state.layers.revision);
   await tester.pump();
   expect(state.missedPaints,1);
   state.inputTimes[13]=now;
   state.frameTag=13;
   state.frameSubmitted(priorRevision:nextFrame());
   // Supersede this revision before the next vsync.
   nextFrame();
   await tester.pump();
   expect(state.missedPaints,2);
   expect(state.feedbackMs.length,3);
   state.inputTimes[14]=now-13000;
   state.frameTag=14;
   state.frameSubmitted(priorRevision:nextFrame());
   await tester.pump();
   expect(state.feedbackMs.length,4);
   expect(state.feedbackMs.last,greaterThanOrEqualTo(13000));
   // Pause after commit but before paint. Do not credit that submission.
   state.inputTimes[15]=state.clock.elapsedMilliseconds;
   state.frameTag=15;
   state.frameSubmitted(priorRevision:nextFrame());
   tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
   await tester.pump();
   expect(state.feedbackMs.length,4);
   tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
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
