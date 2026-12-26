import 'dart:io' show zlib,Directory,File;
import 'package:crypto/crypto.dart' show sha256;
import 'dart:convert' show base64Decode;
import 'dart:async' show Completer,StreamController,StreamIterator;
import 'package:flutter/foundation.dart' show compute;
import 'package:image/image.dart' as raster;
import 'dart:ffi';
import 'dart:ui' as ui;
import 'dart:typed_data';
import 'package:pigdesk/language.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:pigdesk/main.dart';
import 'package:pigdesk/pig_update.dart';
Uint8List _baselineSoftwareDecode(Uint8List packet)=>raster.decodePng(packet)!.getBytes(order:raster.ChannelOrder.rgba);
ui.Image _testSolid(int w,int h,int color){
  final recorder=ui.PictureRecorder();
  ui.Canvas(recorder).drawColor(ui.Color(color),ui.BlendMode.src);
  final picture=recorder.endRecording();
  try{return picture.toImageSync(w,h);}finally{picture.dispose();}
}
// The exact former packet extraction. In particular, this allocates a
// contiguous copy before calling moveNext, even if the next event happens
// to contain the complete field. No production session uses this reader.
class _CopyPacketBaseline{
 final StreamIterator<Uint8List> it;
 Uint8List chunk=Uint8List(0);
 int offset=0,copiedBytes=0,allocations=0;
 _CopyPacketBaseline(Stream<Uint8List> stream):it=StreamIterator(stream);
 Future<Uint8List> take(int n)async{
   if(n<=chunk.length-offset){
     final start=offset;offset+=n;
     return Uint8List.sublistView(chunk,start,offset);
   }
   final bytes=Uint8List(n);
   copiedBytes+=n;allocations++;
   int i=0;
   while(i<n){
     if(offset==chunk.length){if(!await it.moveNext())throw StateError('closed');chunk=it.current;offset=0;}
     final available=chunk.length-offset,size=n-i<available?n-i:available;
     bytes.setRange(i,i+size,chunk,offset);
     i+=size;offset+=size;
   }
   return bytes;
 }
 Future<RelayPacket> packet(void Function(int,int) validate,int Function() now)async{
   final header=ByteData.sublistView(await take(4)).getUint32(0);
   final kind=header>>24,length=header&0xffffff;
   validate(kind,length);
   final at=now(),payload=await take(length);
   return (kind:kind,data:payload,headerUs:at,receivedUs:now());
 }
 Future<void> close()=>it.cancel();
}
void main(){
 test('update races package bytes and cancels slow and failed sources',()async{
   final dir=await Directory.systemTemp.createTemp();
   addTearDown(()=>dir.delete(recursive:true));
   final file=File('${dir.path}/test.apk');
   final bytes=Uint8List(300000)..last=42;
   final slow=StreamController<List<int>>();
   var lost=false,opens=0;
   final progress=<double>[];
   await downloadFastestUpdate([
     ()=>UpdateSource(()async=>slow.stream,(){lost=true;if(!slow.isClosed)slow.close();}),

     ()=>UpdateSource(()async{
       opens++;
       return Stream.fromIterable([bytes.sublist(0,262144),bytes.sublist(262144)]);
     },(){}),
   ],file,bytes.length,sha256.convert(bytes).toString(),progress.add);
   expect(lost,isTrue);
   expect(opens,1);
   expect(progress.last,1);
   expect(await file.readAsBytes(),bytes);
 });
 test('update replaces failed partial or corrupt winner before install',()async{
   final dir=await Directory.systemTemp.createTemp();
   addTearDown(()=>dir.delete(recursive:true));
   final file=File('${dir.path}/test.zip');
   final bytes=Uint8List(300000)..last=11;
   for(final bad in [Uint8List(262144),Uint8List(300000),Uint8List(300001)]){
     int attempts=0;
     await downloadFastestUpdate([
       ()=>UpdateSource(()async=>Stream.value(bad),(){}),
       ()=>UpdateSource(()async{
         attempts++;
         await Future<void>.delayed(const Duration(milliseconds:25));
         return Stream.value(bytes);
       },(){}),
     ],file,bytes.length,sha256.convert(bytes).toString(),(_){});
     expect(attempts,bad.length>bytes.length?1:2);
     expect(await file.readAsBytes(),bytes);
   }
   await expectLater(downloadFastestUpdate([
     ()=>UpdateSource(()async=>Stream.value(Uint8List(bytes.length)),(){}),
   ],file,bytes.length,sha256.convert(bytes).toString(),(_){}),throwsStateError);
   expect(await file.exists(),isFalse);
 });

 test('update retries a failed race serially and accepts a slow stream',()async{
   final dir=await Directory.systemTemp.createTemp();
   addTearDown(()=>dir.delete(recursive:true));
   final file=File('${dir.path}/package');
   final bytes=Uint8List(100000)..last=42;
   final order=<int>[];
   Stream<List<int>> slow()async*{
     yield bytes.sublist(0,1);
     await Future<void>.delayed(const Duration(seconds:13));
     yield bytes.sublist(1);
   }
   await downloadFastestUpdate([
     for(int i=0;i<3;i++) ()=>UpdateSource(()async{
       order.add(i);
       if(order.length<4)throw StateError('offline');
       return slow();
     },(){}),
   ],file,bytes.length,sha256.convert(bytes).toString(),(_){});
   expect(order,[0,1,2,0]);
   expect(await file.readAsBytes(),bytes);
 });
 test('update switches after winner disconnects mid-transfer',()async{
   final dir=await Directory.systemTemp.createTemp();
   addTearDown(()=>dir.delete(recursive:true));
   final file=File('${dir.path}/package');
   final bytes=Uint8List(300000)..last=9;
   Stream<List<int>> broken()async*{
     yield bytes.sublist(0,80000);
     throw StateError('disconnect');
   }
   final events=<double>[];
   await downloadFastestUpdate([
     ()=>UpdateSource(()async=>broken(),(){}),
     ()=>UpdateSource(()async{
       await Future<void>.delayed(const Duration(milliseconds:50));
       return Stream.value(bytes);
     },(){}),
   ],file,bytes.length,sha256.convert(bytes).toString(),events.add);
   expect(events,contains(0.0));
   expect(await file.readAsBytes(),bytes);
 });

 test('update validates the exact offset, body length and complete asset size',(){
   expect(updateResponseStart(206,50,90,40,'bytes 50-89/90'),50);
   expect(updateResponseStart(206,50,90,-1,'bytes 50-89/90'),50);
   for(final range in [null,'bytes 49-88/90','bytes 50-89/91','bytes 50-90/90','bytes 50-89/*']){
     expect(updateResponseStart(206,50,90,40,range),isNull);
   }
   expect(updateResponseStart(206,50,90,41,'bytes 50-89/90'),isNull);
   expect(updateResponseStart(200,50,90,40,null),isNull);
   expect(updateResponseStart(200,50,90,90,null),0);
   expect(updateResponseStart(416,50,90,0,'bytes */90'),isNull);
 });

 test('update resumes across routes or safely replaces a partial download',()async{
   final dir=await Directory.systemTemp.createTemp();
   addTearDown(()=>dir.delete(recursive:true));
   final file=File('${dir.path}/package');
   final bytes=Uint8List(300000)..first=11..last=44;
   for(final mode in ['resume','ignore-range','damaged-prefix']){
     final prefix=bytes.sublist(0,180000);
     if(mode=='damaged-prefix')prefix.first=77;
     final offsets=<int>[];
     int transferred=0;
     await file.writeAsBytes([1,2,3]);
     await downloadFastestUpdate([
       ()=>UpdateSource.ranged((start)async{
         expect(start,0);
         transferred+=prefix.length;
         return (0,Stream<List<int>>.value(prefix));
       },(){}),
       ()=>UpdateSource.ranged((offset)async{
         if(offset==0&&offsets.isEmpty)throw StateError('initial API outage');
         offsets.add(offset);
         final start=mode=='ignore-range'?0:offset;
         final body=bytes.sublist(start);
         transferred+=body.length;
         return (start,Stream<List<int>>.value(body));
       },(){}),
     ],file,bytes.length,sha256.convert(bytes).toString(),(_){});
     expect(offsets,mode=='damaged-prefix'?[180000,0]:[180000]);
     expect(transferred,mode=='resume'?300000:mode=='ignore-range'?480000:600000);
     expect(await file.readAsBytes(),bytes);
   }
 });

 test('update deletes incomplete data when no replacement route works',()async{
   final dir=await Directory.systemTemp.createTemp();
   addTearDown(()=>dir.delete(recursive:true));
   final file=File('${dir.path}/package');
   final offsets=<int>[];
   await expectLater(downloadFastestUpdate([
     ()=>UpdateSource.ranged((offset)async{
       offsets.add(offset);
       if(offset!=0)throw StateError('offline');
       return (0,Stream<List<int>>.value([1,2]));
     },(){}),
   ],file,3,sha256.convert([1,2,3]).toString(),(_){ }),throwsStateError);
   expect(offsets,[0,2]);
   expect(await file.exists(),isFalse);
 });

 test('elapsed refresh timeout is not a decode, paint or lifecycle stall',(){
   bool stalled({bool complete=false,bool waiting=true,int us=18000000,bool foreground=true})=>
     relayReceiveStall(complete:complete,waiting:waiting,wireWaitUs:us,foreground:foreground);
   expect(stalled(),isTrue);
   expect(stalled(complete:true),isFalse);
   expect(stalled(waiting:false),isFalse);
   expect(stalled(us:16999999),isFalse);
   expect(stalled(foreground:false),isFalse);
 });
 test('four submitted relay misses trigger an idle route comparison',(){
   final watch=RelayTargetWatch();
   for(var i=0;i<3;i++){expect(watch.note(1000+i*100,30,56,65),isFalse);}
   expect(watch.note(1300,30,56,65),isTrue);
   for(var i=0;i<3;i++){expect(watch.note(2000+i*100,30,56,65),isFalse);}
   expect(watch.note(2400,10,40,100),isFalse); // local submission bottleneck
   expect(watch.note(2500,30,56,65),isFalse);
   expect(watch.note(2600,30,56,65),isFalse);
   expect(watch.note(30000,30,56,65),isFalse); // stale history gap
   expect(watch.note(30100,30,47,50),isFalse); // target met
   expect(watch.note(30200,30,56,65),isFalse);
   watch.reset();
   expect(watch.note(30300,30,56,65),isFalse);
 });
 test('one bounded read-ahead packet overlaps decoding without applying it',()async{
   final stream=StreamController<Uint8List>();
   final reader=RelayPacketReader(stream.stream);
   final arrived=Completer<void>();
   final stamps=<int>[];
   int now(){
     stamps.add(stamps.length+1);
     if(stamps.length==4)arrived.complete();
     return stamps.last;
   }
   void validate(int kind,int length){
     if(kind>21||length<1||length>16)throw const FormatException('packet bounds');
   }
   void emit(List<int> bytes)=>stream.add(Uint8List.fromList(bytes));
   try{
     emit([0,0,0,2,1,2]);
     final first=await reader.packet(validate,now);
     expect(first.kind,0);expect(first.data,[1,2]);
     expect((first.headerUs,first.receivedUs),(1,2));
     // The consumer is still decoding the first image. A discard marker
     // arriving during that wait may be read, but never applied early.
     reader.prefetch(validate,now);
     reader.prefetch(validate,now);
     emit([19,0]);emit([0,1]);emit([1]);
     emit([14,0,0,2,3,4]);
     await arrived.future.timeout(const Duration(seconds:2));
     await Future<void>.delayed(Duration.zero);
     expect(stamps,[1,2,3,4]); // not even a third header was consumed
     final second=await reader.packet(validate,now);
     expect(second.kind,19);expect(second.data,[1]);
     expect((second.headerUs,second.receivedUs),(3,4));
     expect(stamps,[1,2,3,4]); // original receive stamps, not repaint time
     final third=await reader.packet(validate,now);
     expect(third.kind,14);expect(third.data,[3,4]);
     expect((third.headerUs,third.receivedUs),(5,6));
   }finally{await reader.close();await stream.close();}
 });
 test('packet views survive chunk replacement; only truly fragmented bodies copy',()async{
   final stream=StreamController<Uint8List>();
   final reader=RelayPacketReader(stream.stream);
   int stamp=0;
   int now()=>++stamp;
   void validate(int kind,int length){
     if(kind>21||length<1||length>64)throw const FormatException('packet bounds');
   }
   try{
     // Authentication reads share the same refill path.
     stream.add(Uint8List(0));
     stream.add(Uint8List.fromList([1]));
     expect(await reader.take(1),[1]);
     // A body delivered in a single new chunk must not be copied, and
     // the following packet may share that chunk with the previous body.
     stream.add(Uint8List.fromList([20,0,0,3]));
     stream.add(Uint8List(0));
     final chunk=Uint8List.fromList([41,42,43,14,0,0,2,51,52]);
     stream.add(chunk);
     final first=await reader.packet(validate,now);
     expect((first.kind,first.headerUs,first.receivedUs),(20,1,2));
     expect(first.data,[41,42,43]);
     chunk[1]=99;expect(first.data[1],99);chunk[1]=42;
     reader.prefetch(validate,now);
     final second=await reader.packet(validate,now);
     expect((second.kind,second.headerUs,second.receivedUs),(14,3,4));
     expect(second.data,[51,52]);
     chunk[8]=98;expect(second.data[1],98);chunk[8]=52;
     // Two chunks really are needed for this body. Its owned copy must
     // remain independent of the test event buffers after both arrive.
     final prefix=Uint8List.fromList([20,0,0,4,61,62]);
     final suffix=Uint8List.fromList([63,64]);
     stream.add(prefix);stream.add(Uint8List(0));stream.add(suffix);
     final third=await reader.packet(validate,now);
     expect((third.kind,third.headerUs,third.receivedUs),(20,5,6));
     expect(third.data,[61,62,63,64]);
     prefix[4]=0;suffix[0]=0;
     expect(third.data,[61,62,63,64]);
     expect(first.data,[41,42,43]);expect(second.data,[51,52]);
   }finally{await reader.close();await stream.close();}
 });
 test('actual packet extraction with varied 1080p strip boundaries, no artificial delay',()async{
   // A mix of ~32 KiB full text frames, small input/probe tags and
   // independent bands. Chunk layouts alternate all-buffered, header
   // then body, header split, and arbitrary TCP-like splits. This is a
   // CPU/memory parser A/B, not an optical or actual public-link test.
   const kinds=[14,16,20,20,12,20,20,20,20];
   const sizes=[2,1,535,4300,1282,6774,6603,3290,9243];
   final chunks=<Uint8List>[],expected=<({int kind,Uint8List data})>[];
   for(int frame=0;frame<40;frame++){
     final batch=BytesBuilder(copy:false);
     for(int j=0;j<kinds.length;j++){
       final bytes=Uint8List(sizes[j]+4);
       ByteData.sublistView(bytes).setUint32(0,kinds[j]<<24|sizes[j]);
       for(int i=4;i<bytes.length;i++){bytes[i]=(frame*73+j*17+i*13)&255;}
       expected.add((kind:kinds[j],data:Uint8List.sublistView(bytes,4)));
       if(frame%4==0||frame%4==3){batch.add(bytes);}
       else if(frame%4==1){
         chunks.add(Uint8List.sublistView(bytes,0,4));
         chunks.add(Uint8List.sublistView(bytes,4));
       }else{
         chunks.add(Uint8List.sublistView(bytes,0,2));
         chunks.add(Uint8List.sublistView(bytes,2));
       }
     }
     if(frame%4==0){chunks.add(batch.takeBytes());}
     if(frame%4==3){
       final wire=batch.takeBytes();
       const steps=[1,11,257,4096,8192,333];
       int at=0,k=0;
       while(at<wire.length){
         final limit=at+steps[k++%steps.length],end=limit<wire.length?limit:wire.length;
         chunks.add(Uint8List.sublistView(wire,at,end));at=end;
       }
     }
   }
   void validate(int kind,int length){if(kind>21||length<1||length>32768)throw const FormatException('packet bounds');}
   Future<({int us,int bytes,int allocs,int payloadCopies,int payloadBytes})> sample(bool old,{bool exact=false})async{
     final stream=Stream<Uint8List>.fromIterable(chunks);
     final baseline=old?_CopyPacketBaseline(stream):null;
     final candidate=old?null:RelayPacketReader(stream);
     int tick=0,event=0,offset=0,payloadCopies=0,payloadBytes=0;
     int now()=>++tick;
     // Independently walk the same event boundaries. In the untimed
     // correctness pass we can detect an owned copy without exposing or
     // instrumenting production allocations: alter a source byte, check
     // its alias observable in the packet view, and restore immediately.
     (Uint8List?,int) span(int n){
       while(offset==chunks[event].length){event++;offset=0;}
       final start=chunks[event],at=offset;
       if(n<=start.length-at){offset+=n;return (start,at);}
       while(n>0){
         if(offset==chunks[event].length){event++;offset=0;}
         final available=chunks[event].length-offset,size=n<available?n:available;
         offset+=size;n-=size;
       }
       return (null,0);
     }
     final watch=Stopwatch()..start();
     for(final item in expected){
       final p=await (baseline!=null?baseline.packet(validate,now):candidate!.packet(validate,now));
       if(p.kind!=item.kind||p.data.length!=item.data.length||
           p.data.first!=item.data.first||p.data.last!=item.data.last||
           p.data[p.data.length~/2]!=item.data[item.data.length~/2]||p.receivedUs!=p.headerUs+1){
         throw StateError('packet changed');
       }
       if(exact){
         for(int n=0;n<p.data.length;n++){if(p.data[n]!=item.data[n])throw StateError('wire byte changed');}
         span(4);
         final (source,at)=span(p.data.length);
         bool alias=false;
         if(source!=null){
           final before=source[at];
           try{source[at]=before^255;alias=p.data.first==source[at];}
           finally{source[at]=before;}
           if(!old&&!alias)throw StateError('complete field was copied');
         }
         if(!alias){payloadCopies++;payloadBytes+=p.data.length;}
       }
     }
     watch.stop();
     if(baseline!=null){await baseline.close();}else{await candidate!.close();}
     return (us:watch.elapsedMicroseconds,bytes:baseline?.copiedBytes??0,allocs:baseline?.allocations??0,payloadCopies:payloadCopies,payloadBytes:payloadBytes);
   }
   final controls=await sample(true,exact:true);
   final views=await sample(false,exact:true);
   expect(views.payloadCopies,lessThan(controls.payloadCopies));
   expect(views.payloadBytes,lessThan(controls.payloadBytes));
   final old=<int>[],fresh=<int>[];
   for(int i=0;i<7;i++){
     if(i.isEven){old.add((await sample(true)).us);fresh.add((await sample(false)).us);}
     else{fresh.add((await sample(false)).us);old.add((await sample(true)).us);}
   }
   old.sort();fresh.sort();
   // The baseline's total copy allocation count includes headers.
   // Payload copying is directly verified by alias behavior in both modes.
   print('READCOPY163 actual parser packets=${expected.length} byteExact=true baselineTotalCopiedBytes=${controls.bytes} baselineTotalCopyAllocations=${controls.allocs} payloadCopies=${controls.payloadCopies}->${views.payloadCopies} payloadCopiedBytes=${controls.payloadBytes}->${views.payloadBytes} baselineUs=$old bufferedUs=$fresh medians=${old[3]}/${fresh[3]}');
 });
 test('prefetch validates before reading invalid body, cancellation is contained',()async{
   final stream=StreamController<Uint8List>();
   final reader=RelayPacketReader(stream.stream);
   final rejected=Completer<void>();
   int now()=>0;
   void validate(int kind,int length){
     if(length>16){rejected.complete();throw const FormatException('packet length');}
   }
   try{
     reader.prefetch(validate,now);
     // No body is supplied. The oversized header alone must reject.
     stream.add(Uint8List.fromList([20,0,1,0]));
     await rejected.future.timeout(const Duration(seconds:2));
     await expectLater(reader.packet(validate,now),throwsFormatException);
     reader.prefetch(validate,now);
     stream.add(Uint8List.fromList([20,0])); // interrupted partial header
     await Future<void>.delayed(Duration.zero);
     await reader.close();
     await expectLater(reader.packet(validate,now),throwsStateError);
   }finally{await reader.close();await stream.close();}
 });
 test('an already read packet is checked against current session capabilities',()async{
   final stream=StreamController<Uint8List>();
   final reader=RelayPacketReader(stream.stream);
   final complete=Completer<void>();
   bool allowed=true;int stamp=0;
   void validate(int kind,int length){if(!allowed)throw StateError('unsupported');}
   int now(){if(++stamp==2)complete.complete();return stamp;}
   try{
     reader.prefetch(validate,now);
     stream.add(Uint8List.fromList([20,0,0,1,255]));
     await complete.future.timeout(const Duration(seconds:2));
     allowed=false;
     await expectLater(reader.packet(validate,now),throwsStateError);
   }finally{await reader.close();await stream.close();}
 });
 test('read-ahead overlaps a pause-sensitive split stream with synthetic decode wait',()async{
   const splitDelay=Duration(milliseconds:8),decodeDelay=Duration(milliseconds:24);
   Stream<Uint8List> fragments()async*{
     yield Uint8List.fromList([0,0,0,2,1,2]);
     await Future<void>.delayed(splitDelay);
     yield Uint8List.fromList([12,0,0,4]);
     await Future<void>.delayed(splitDelay);
     yield Uint8List.fromList([3,4,5,6]);
   }
   final old=<int>[],fresh=<int>[];
   Future<void> sample(bool ahead,int round)async{
     final clock=Stopwatch()..start();
     final reader=RelayPacketReader(fragments());
     int now()=>clock.elapsedMicroseconds;
     void validate(int kind,int length){if(length<1||length>8)throw const FormatException('packet');}
     try{
       expect((await reader.packet(validate,now)).data,[1,2]);
       final start=now();
       if(ahead)reader.prefetch(validate,now);
       await Future<void>.delayed(decodeDelay);
       final second=await reader.packet(validate,now);
       final elapsed=now()-start;
       expect(second.kind,12);expect(second.data,[3,4,5,6]);
       if(round>0)(ahead?fresh:old).add(elapsed);
     }finally{await reader.close();}
   }
   for(int i=0;i<6;i++){
     if(i.isEven){await sample(false,i);await sample(true,i);}
     else{await sample(true,i);await sample(false,i);}
   }
   old.sort();fresh.sort();
   print('READAHEAD163 synthetic split stream + asynchronous decode (no socket or display) median: serial ${old[2]} us -> one-packet lookahead ${fresh[2]} us');
 });
 test('one software decoder worker retains exact pixels across valid and bad frames',()async{
   final data=base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAEklEQVR4nGNg157+5+8/BggFACzgB4HxukQ8AAAAAElFTkSuQmCC');
   final worker=SoftwareFrameDecoder();
   try{
     await worker.warm();
     final expected=[7,43,151,255,252,253,254,255,7,43,151,255,252,253,254,255];
     expect(await worker.decode(data),orderedEquals(expected));
     await expectLater(worker.decode(Uint8List(10)),throwsFormatException);
     expect(await worker.decode(data),orderedEquals(expected));
     expect(worker.starts,1);
   }finally{worker.close();}
   await expectLater(worker.decode(data),throwsStateError);
   worker.close();
 });
 test('persistent software decoder strip benchmark',()async{
   final source=raster.Image(width:320,height:96,numChannels:3);
   for(int y=0;y<96;y++){
     for(int x=0;x<320;x++){
       source.setPixelRgb(x,y,(x+y)&255,(x~/8*11)&255,(y*7)&255);
     }
   }
   final packet=raster.encodePng(source),expected=source.getBytes(order:raster.ChannelOrder.rgba);
   final worker=SoftwareFrameDecoder(),old=<int>[],fresh=<int>[];
   Future<void> sample(bool persistent,int round)async{
     final clock=Stopwatch()..start();
     final result=persistent?await worker.decode(packet):await compute(_baselineSoftwareDecode,packet);
     final elapsed=clock.elapsedMicroseconds;
     expect(result,orderedEquals(expected));
     if(round>0)(persistent?fresh:old).add(elapsed);
   }
   try{
     await worker.warm();
     for(int i=0;i<6;i++){
       if(i.isEven){await sample(false,i);await sample(true,i);}
       else{await sample(true,i);await sample(false,i);}
     }
     expect(worker.starts,1);
     old.sort();fresh.sort();
     print('SOFT163 synthetic PNG 320x96 median: per-call compute ${old[2]} us -> warmed worker ${fresh[2]} us');
   }finally{worker.close();}
 });
 test('atomic reused-band overlay preserves alpha, bounds and prior patches',()async{
   final base=_testSolid(16,16,0xff0000ff);
   final layers=DesktopLayers()..replace(base);
   int notifications=0;
   layers.addListener((){notifications++;});
   try{
     for(int i=0;i<20;i++){
       layers.stageBand(_testSolid(16,2,0xff00ff00),0,0,opaque:true);
       layers.commitBands(16,16,reuse:true);
       expect(identical(layers.base,base),isTrue);
       expect(layers.count,1);
     }
     layers.stageBand(_testSolid(16,2,0x00000000),0,0);
     layers.stageBand(_testSolid(16,2,0xffff0000),0,2,opaque:true);
     final before=layers.snapshot();
     try{expect((await before.toByteData())!.getUint8(2*16*4+2),255);}finally{before.dispose();}
     layers.commitBands(16,16,reuse:true);
     expect(notifications,21);
     final image=layers.snapshot();
     try{
       final raw=(await image.toByteData())!;
       expect(raw.getUint8(1),255);
       expect(raw.getUint8(2*16*4),255);
       expect(raw.getUint8(4*16*4+2),255);
     }finally{image.dispose();}
     // Alpha overlays cannot evict older pixels; their residency is
     // bounded by a full flattened refresh instead.
     for(int i=0;i<20;i++){
       layers.stageBand(_testSolid(16,2,0x00000000),0,0);
       layers.commitBands(16,16,reuse:true);
       expect(layers.count<12,isTrue);
     }
     final after=layers.snapshot();
     try{expect((await after.toByteData())!.getUint8(1),255);}finally{after.dispose();}
     layers.stageBand(_testSolid(16,2,0xff000000),1,0,opaque:true);
     expect(()=>layers.commitBands(16,16,reuse:true),throwsFormatException);
     expect(notifications,41);
   }finally{layers.dispose();}
 });
 test('sparse 1080p band commit benchmark, excludes raster and display',()async{
   const w=1920,h=1080;
   final old=<int>[],fresh=<int>[];
   Future<void> sample(bool flatten,int round)async{
     final base=_testSolid(w,h,0xff0000ff);
     final layers=DesktopLayers()..replace(base);
     try{
       // Predecoded narrow office changes with an unchanged desktop.
       layers.stageBand(_testSolid(128,144,0xff00ff00),80,144,opaque:true);
       layers.stageBand(_testSolid(96,144,0xffff0000),64,432,opaque:true);
       final clock=Stopwatch()..start();
       layers.commitBands(w,h,reuse:true,flatten:flatten);
       final elapsed=clock.elapsedMicroseconds;
       expect(identical(layers.base,base),!flatten);
       final frame=layers.snapshot();
       try{
         final pixels=(await frame.toByteData())!;
         expect(pixels.getUint8((144*w+80)*4+1),255);
         expect(pixels.getUint8((432*w+64)*4),255);
         expect(pixels.getUint8(2),255);
       }finally{frame.dispose();}
       if(round>0)(flatten?old:fresh).add(elapsed);
     }finally{layers.dispose();}
   }
   for(int i=0;i<6;i++){
     if(i.isEven){await sample(true,i);await sample(false,i);}
     else{await sample(false,i);await sample(true,i);}
   }
   old.sort();fresh.sort();
   print('OVERLAY163 synthetic sparse 1080p commit median: flatten ${old[2]} us -> atomic overlays ${fresh[2]} us');
 });
 test('fresh RGB strips share one image and preserve exact rows',()async{
   final frame=RelayRgbaFrame(16,12);
   try{
     void paint(int row,int height,int color){
       frame.append(row,height,(dst,size){
         final bytes=dst.asTypedList(size);
         for(int i=0;i<size;i+=4){
           bytes[i]=color;bytes[i+1]=11;bytes[i+2]=32;bytes[i+3]=255;
         }
       });
     }
     expect(()=>paint(2,2,1),throwsFormatException);
     paint(0,4,41);
     final prefix=await frame.image();
     expect(prefix.height,4);
     prefix.dispose();
     paint(4,2,89);
     expect(()=>paint(5,2,0),throwsFormatException);
     paint(6,6,130);
     expect(frame.rows,12);
     final image=await frame.image();
     try{
       expect(image.width,16);expect(image.height,12);
       final rgba=(await image.toByteData(format:ui.ImageByteFormat.rawRgba))!;
       for(var y=0;y<12;y++){
         for(var x=0;x<16;x++){
           final i=(y*16+x)*4;
           expect(rgba.getUint8(i),y<4?41:y<6?89:130);
           expect(rgba.getUint8(i+1),11);
           expect(rgba.getUint8(i+2),32);
           expect(rgba.getUint8(i+3),255);
         }
       }
     }finally{image.dispose();}
   }finally{frame.dispose();}
   expect(()=>frame.append(0,2,(_,__){}),throwsFormatException);
   frame.dispose();
 });
 test('mixed full frame fuses RGB runs at nonzero row without exposing partial pixels',()async{
   const w=16,h=12;
   expect(()=>RelayRgbaFrame(w,h,startRow:-1),throwsFormatException);
   expect(()=>RelayRgbaFrame(w,h,startRow:h-1),throwsFormatException);
   final layers=DesktopLayers()..replace(_testSolid(w,h,0xff0000ff));
   int notifications=0;
   layers.addListener(()=>notifications++);
   Future<void> run(int start,int first,int second)async{
     final frame=RelayRgbaFrame(w,h,startRow:start);
     try{
       void add(int y,int red){
         frame.append(y,2,(dst,size){
           final raw=dst.asTypedList(size);
           for(int i=0;i<size;i+=4){
             raw[i]=red;raw[i+1]=0;raw[i+2]=0;raw[i+3]=255;
           }
         });
       }
       expect(()=>add(start+2,first),throwsFormatException);
       add(start,first);add(start+2,second);
       final image=await frame.image();
       expect(frame.rows,start+4);expect(image.height,4);
       layers.stageBand(image,0,frame.startRow,opaque:true);
     }finally{frame.dispose();}
   }
   try{
     // The two independently decoded image bands model non-RGB codecs;
     // the second interrupts the first RGB run, not the whole frame.
     layers.stageBand(_testSolid(w,2,0xff0a0000),0,0);
     await run(2,20,30);
     layers.stageBand(_testSolid(w,2,0xff280000),0,6);
     await run(8,50,60);
     final before=layers.snapshot();
     try{
       final raw=(await before.toByteData(format:ui.ImageByteFormat.rawRgba))!;
       for(int i=0;i<raw.lengthInBytes;i+=4){expect(raw.getUint32(i),0x0000ffff);}
     }finally{before.dispose();}
     expect(notifications,0);
     layers.commitBands(w,h,reuse:false);
     expect(notifications,1);
     final after=layers.snapshot();
     try{
       final raw=(await after.toByteData(format:ui.ImageByteFormat.rawRgba))!;
       for(int y=0;y<h;y++){
         for(int x=0;x<w;x++){
           expect(raw.getUint32((y*w+x)*4),((y~/2+1)*10)<<24|255);
         }
       }
     }finally{after.dispose();}
     layers.stageBand(_testSolid(w,2,0xff000000),0,0);
     await run(2,70,80);
     layers.discardBands();
     expect(notifications,1);
   }finally{layers.dispose();}
 });
 test('mixed 1080p upload benchmark with a predecoded non-RGB lead',()async{
   const w=1920,h=1080,lead=48;
   const heights=[240,144,144,144,144,144,72];
   final old=<int>[],grouped=<int>[];
   Future<void> sample(bool fused,int round)async{
     final layers=DesktopLayers();
     RelayRgbaFrame? tail;
     try{
       // Both modes start at the identical predecoded image strip.
       layers.stageBand(_testSolid(w,lead,0xff112233),0,0);
       final clock=Stopwatch()..start();
       if(fused)tail=RelayRgbaFrame(w,h,startRow:lead);
       int y=lead,uploads=0;
       for(final bh in heights){
         final target=tail??RelayRgbaFrame(w,bh);
         try{
           target.append(fused?y:0,bh,(dst,size)=>dst.asTypedList(size).fillRange(0,size,255));
           if(!fused){layers.stageBand(await target.image(),0,y,opaque:true);uploads++;}
         }finally{if(!fused)target.dispose();}
         y+=bh;
       }
       if(fused){layers.stageBand(await tail!.image(),0,lead,opaque:true);uploads++;}
       layers.commitBands(w,h,reuse:false);
       final elapsed=clock.elapsedMicroseconds;
       expect(y,h);expect(uploads,fused?1:heights.length);
       final frame=layers.snapshot();
       try{
         final raw=(await frame.toByteData(format:ui.ImageByteFormat.rawRgba))!;
         expect(raw.getUint32((lead*w-1)*4),0x112233ff);
         expect(raw.getUint32(lead*w*4),0xffffffff);
         expect(raw.getUint32((w*h-1)*4),0xffffffff);
       }finally{frame.dispose();}
       if(round>0)(fused?grouped:old).add(elapsed);
     }finally{tail?.dispose();layers.dispose();}
   }
   for(int i=0;i<6;i++){
     if(i.isEven){await sample(false,i);await sample(true,i);}
     else{await sample(true,i);await sample(false,i);}
   }
   old.sort();grouped.sort();
   print('MIXED163 synthetic 1080p upload/composite, no network or display: tail uploads 7 -> 1, median ${old[2]} us -> ${grouped[2]} us');
 });
 test('RGBA upload benchmark for independent 1080p bands',()async{
   const w=1920,h=1080;
   const heights=[48,240,144,144,144,144,144,72];
   final old=<int>[],fresh=<int>[];
   Future<void> sample(bool combined,int round)async{
     final clock=Stopwatch()..start();
     RelayRgbaFrame? frame;
     final layers=DesktopLayers();
     try{
       if(combined)frame=RelayRgbaFrame(w,h);
       int y=0;
       for(final bh in heights){
         final target=frame??RelayRgbaFrame(w,bh);
         try{
           target.append(combined?y:0,bh,(dst,size){
             // Synthetic opaque RGBA, not a claim about actual decoding.
             dst.asTypedList(size).fillRange(0,size,255);
           });
           if(!combined)layers.stageBand(await target.image(),0,y);
         }finally{
           if(!combined)target.dispose();
         }
         y+=bh;
       }
       if(combined){layers.replace(await frame!.image());}
       else{layers.commitBands(w,h,reuse:false);}
       expect(layers.base?.width,w);expect(layers.base?.height,h);
       if(round>0)(combined?fresh:old).add(clock.elapsedMicroseconds);
     }finally{frame?.dispose();layers.dispose();}
   }
   for(int i=0;i<4;i++){
     if(i.isEven){await sample(false,i);await sample(true,i);}
     else{await sample(true,i);await sample(false,i);}
   }
   old.sort();fresh.sort();
   print('RGBA162 synthetic Flutter 1080p median: strips + composite ${old[1]} us -> one image ${fresh[1]} us');
 });
 test('compact band progress is timed and gated at 65 percent',(){
   expect(timedBandProgress(576,720,1080,20*1024,64000),(10<<8)|16);
   expect(timedBandProgress(720,864,1080,20*1024,64000),0);
   expect(timedBandProgress(576,720,1080,7*1024,64000),0);
   expect(timedBandProgress(576,720,1080,20*1024,240001),0);
   expect(timedBandProgress(576,0,1080,20*1024,64000),0);
 });

 test('only whole frames repaint, alpha preserves last committed pixels',()async{
   ui.Image solid(int h,int c){
     final r=ui.PictureRecorder();
     ui.Canvas(r).drawColor(ui.Color(c),ui.BlendMode.src);
     final pic=r.endRecording();
     try{return pic.toImageSync(16,h);}finally{pic.dispose();}
   }
   final layers=DesktopLayers()..replace(solid(16,0xff0000ff));
   int paints=0;
   layers.addListener((){paints++;});
   layers.stageBand(solid(8,0xffff0000),0,0);
   final before=layers.snapshot();
   expect((await before.toByteData())!.getUint8(2),255);
   before.dispose();
   expect(paints,0);
   layers.stageBand(solid(8,0),0,8);
   layers.commitBands(16,16,reuse:true);
   expect(paints,1);
   final after=layers.snapshot();
   final pixels=(await after.toByteData())!;
   expect(pixels.getUint8(0),255);
   expect(pixels.getUint8(8*16*4+2),255);
   after.dispose();
   layers.stageBand(solid(8,0xff000000),0,0);
   layers.discardBands();
   expect(paints,1);
   layers.dispose();
 });
 test('relay payloads are bounded, lossless and ordered',(){
   final input=Uint8List.fromList(List.generate(8192,(i)=>i%127));
   final data=Uint8List.fromList([12,0,32,0,...zlib.encode(input)]);
   final (kind,bytes)=unpackRelay(data);
   expect(kind,12);expect(bytes,orderedEquals(input));
   data[0]=13;expect(()=>unpackRelay(data),throwsFormatException);
   data[0]=12;data[2]=16;expect(()=>unpackRelay(data),throwsFormatException);
   expect(nextBandRow(0,0,1280,720,1280,96),96);
   expect(nextBandRow(0,0,1920,1080,1920,80),80);
   expect(nextBandRow(80,80,1920,1080,1920,208),288);
   expect(()=>nextBandRow(80,80,1920,1080,1920,80),throwsFormatException);
   expect(nextBandRow(0,0,1920,1080,1920,48),48);
   expect(nextBandRow(48,48,1920,1080,1920,240),288);
   expect(nextBandRow(0,0,1920,1080,1920,64),64);
   expect(()=>nextBandRow(0,0,1920,1080,1920,32),throwsFormatException);
   expect(nextBandRow(672,672,1280,720,1280,48),0);
   expect(()=>nextBandRow(96,192,1280,720,1280,96),throwsFormatException);
   expect(()=>nextBandRow(0,0,1280,720,1279,96),throwsFormatException);
 });
 test('full screen references require a complete matching layout',(){
   final marker=ByteData(4)..setUint16(0,96)..setUint16(2,96);
   expect(reusedBandRow(marker,96,1280,720,true),192);
   expect(()=>reusedBandRow(marker,96,1280,720,false),throwsFormatException);
   expect(()=>reusedBandRow(marker,0,1280,720,true),throwsFormatException);
   expect(()=>reusedBandRow(ByteData(2),96,1280,720,true),throwsFormatException);
   marker.setUint16(2,625);
   expect(()=>reusedBandRow(marker,96,1280,720,true),throwsFormatException);
 });
 test('late session probes retain their original timestamps',(){
   final probes=SessionProbes();
   final first=probes.start(0);
   probes.start(2000);probes.start(4000);probes.start(6000);
   expect(probes.finish(first,6207),6207);
   expect(probes.finish(first,6400),isNull);
   final stale=probes.start(7000);
   for(int i=0;i<32;i++){probes.start(8000+i);}
   expect(probes.finish(stale,9000),isNull);
 });
 test('only buffered complete JPEG can supersede a full frame',(){
   final packet=Uint8List.fromList([7,0,0,0,4,255,216,255,217]);
   expect(completeJpegAhead(packet,1),isTrue);
   for(final k in [1,2,3,4,5,6,7,8]){
     packet[1]=k;expect(completeJpegAhead(packet,1),isFalse);
   }
   packet[1]=0;
   for(int n=1;n<packet.length;n++){
     expect(completeJpegAhead(Uint8List.sublistView(packet,0,n),1),isFalse);
   }
   packet[8]=0;expect(completeJpegAhead(packet,1),isFalse);
 });
 test('encrypted lookup accepts only public update addresses',(){
   expect(updateHostAllowed('api.github.com'),isTrue);
   expect(updateHostAllowed('github.com.bad.example'),isFalse);
   final result=updateAddresses({'Status':0,'Answer':[for(final ip in ['10.2.3.4','100.70.5.2','127.0.0.1','169.254.5.6','192.168.2.5','140.82.113.3']){'type':1,'data':ip}]});
   expect(result.map((i)=>i.address),['140.82.113.3']);
   expect(updateAddresses({'Status':3}),isEmpty);
 });
 test('full bands stay bounded without halfway flattening',()async{
   ui.Image strip(int height,int color){
     final recorder=ui.PictureRecorder();
     ui.Canvas(recorder).drawColor(ui.Color(color),ui.BlendMode.src);
     final pic=recorder.endRecording();
     try{return pic.toImageSync(16,height);}finally{pic.dispose();}
   }
   final base=strip(16,0xff000000);
   final layers=DesktopLayers()..replace(base);
   for(int round=0;round<4;round++){
     for(int i=0;i<8;i++){
       layers.append(strip(2,0xff000000|((round*8+i)<<16)),0,i*2,band:true);
     }
     expect(layers.count,8);
     expect(identical(base,layers.base),isTrue);
     final frame=layers.snapshot();
     final bytes=(await frame.toByteData())!;
     for(int y=0;y<16;y++){
       expect(bytes.getUint8(y*16*4),round*8+y~/2);
     }
     frame.dispose();
   }
   layers.dispose();
 });
 test('partial frame preserves untouched pixels',()async{
   ui.Image solid(int n,int color){
     final r=ui.PictureRecorder();
     ui.Canvas(r).drawColor(ui.Color(color),ui.BlendMode.src);
     final pic=r.endRecording();
     final img=pic.toImageSync(n,n);pic.dispose();return img;
   }
   final base=solid(8,0xff0000ff),tile=solid(2,0xffff0000);
   final layers=DesktopLayers()..replace(base)..append(tile,6,6);
   layers.append(solid(2,0xffff0000),6,6);
   expect(layers.count,1);
   final image=layers.snapshot();
   final raw=(await image.toByteData())!;
   expect(raw.getUint8(2),255);
   expect(raw.getUint8((7*8+7)*4),255);
   image.dispose();
   for(int i=0;i<11;i++){layers.append(solid(1,0xff00ff00),i%8,i~/8);}
   expect(layers.count,0);
   final merged=layers.snapshot();
   final pixels=(await merged.toByteData())!;
   expect(pixels.getUint8(1),255);
   expect(pixels.getUint8((7*8+7)*4),255);
   expect(pixels.getUint8(5*8*4+2),255);
   expect(()=>layers.append(solid(2,0xff000000),7,7),throwsFormatException);
   merged.dispose();layers.dispose();
   final page=DesktopLayers()..replace(solid(65,0xff0000ff));
   final recorder=ui.PictureRecorder();
   final canvas=ui.Canvas(recorder);
   canvas.drawColor(const ui.Color(0xffff0000),ui.BlendMode.src);
   canvas.drawRect(const ui.Rect.fromLTWH(32,0,32,32),ui.Paint()..color=const ui.Color(0xff00ff00));
   final pic=recorder.endRecording();
   final atlas=pic.toImageSync(64,32);pic.dispose();
   expect(()=>page.applyAtlas(atlas,[0,9]),throwsFormatException);
   expect(()=>page.applyAtlas(atlas,[1,1]),throwsFormatException);
   page.applyAtlas(atlas,[0,8]);
   atlas.dispose();
   final snap=page.snapshot();
   final rgba=(await snap.toByteData())!;
   expect(rgba.getUint8(0),255);
   expect(rgba.getUint8((32*65+32)*4+2),255);
   expect(rgba.getUint8((64*65+64)*4+1),255);
   snap.dispose();
   expect(()=>page.applyAtlas(null,[],dy:-1,runs:[(0,1)]),throwsFormatException);
   expect(()=>page.applyAtlas(null,[],dy:-32,runs:[(5,2)]),throwsFormatException);
   page.applyAtlas(null,[],dy:-32,runs:[(3,3),(6,3)]);
   final moved=page.snapshot();
   final after=(await moved.toByteData())!;
   expect(after.getUint8(32*65*4),255);
   expect(after.getUint8(64*65*4+2),255);
   moved.dispose();page.dispose();
 });

 test('GitHub release page backup metadata is versioned and platform specific',(){
   final hash=List.filled(64,'a').join();
   final page='<code>PigDesk-Asset-v1 0.1.128 PigDesk.apk 1234 $hash -</code>';
   expect(pigLatest(pigFeed(page,'PigDesk.apk'),'PigDesk.apk'),'0.1.128');
   expect(pigFeed(page,'PigDesk-windows-x64.zip'),isEmpty);
   expect(pigFeed(page.replaceAll('1234','300000000'),'PigDesk.apk'),isEmpty);
   expect(pigFeed(page.replaceAll(hash,'bad'),'PigDesk.apk'),isEmpty);
 });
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
