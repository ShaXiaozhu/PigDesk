#!/usr/bin/env bash
# Compile and exercise the dialog separately from the RustDesk native engine.
set -euo pipefail
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/lib" "$tmp/test"
cp overlay/pigdesk.dart "$tmp/lib/"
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
dev_dependencies:
  flutter_test:
    sdk: flutter
YAML
echo 'void connect(Object context, String id, {bool forceRelay = false, String? password}) {}' >lib/common.dart
cat >>lib/pigdesk.dart <<'DART'
Widget testDialog() => const _Devices();
DART
cat >test/dialog_test.dart <<'DART'
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:pigdesk_check/pigdesk.dart';
void main() {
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
