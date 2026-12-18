import 'package:pigdesk/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main(){
 testWidgets('touch, right click, wheel, pinch and session menu', (tester)async{
   await tester.pumpWidget(MaterialApp(home:fixture()));
   const a=Offset(320,300),b=Offset(420,300);
   await tester.tapAt(a);
   expect(sentOps,[2,3]);
   sentOps.clear();
   final p=await tester.startGesture(a,pointer:11);
   final q=await tester.startGesture(b,pointer:12);
   await q.up();await p.up();
   expect(sentOps,[4]);
   sentOps.clear();
   final u=await tester.startGesture(a,pointer:13);
   final v=await tester.startGesture(b,pointer:14);
   await u.moveBy(const Offset(0,10));await v.moveBy(const Offset(0,10));
   await u.up();await v.up();
   expect(sentOps,contains(5));
   expect(sentOps, isNot(contains(2)));
   sentOps.clear();
   final m=await tester.startGesture(a,pointer:15);
   final n=await tester.startGesture(b,pointer:16);
   await n.moveBy(const Offset(90,0));await n.up();await m.up();
   await tester.pump();
   expect(sentOps,isEmpty);
   expect(tester.widget<InteractiveViewer>(find.byType(InteractiveViewer)).transformationController!.value.getMaxScaleOnAxis(),greaterThan(1));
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
