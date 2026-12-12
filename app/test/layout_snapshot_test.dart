import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:rukuno_app/main.dart';

import 'responsive_test.dart' as fixture;

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(() async {
    await (FontLoader(
      'Plus Jakarta Sans',
    )..addFont(rootBundle.load('assets/fonts/PlusJakartaSans.ttf'))).load();
    await (FontLoader(
      'MaterialIcons',
    )..addFont(rootBundle.load('fonts/MaterialIcons-Regular.otf'))).load();
  });
  for (final size in [
    const Size(1200, 858),
    const Size(390, 844),
    const Size(900, 900),
  ]) {
    testWidgets('Render $size', (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = size;
      addTearDown(t.view.reset);
      final key = GlobalKey();
      await t.pumpWidget(
        RepaintBoundary(
          key: key,
          child: RukunoApp(api: fixture.client()),
        ),
      );
      await t.pumpAndSettle();
      await t.runAsync(() async {
        await precacheImage(
          const AssetImage('assets/workspace.jpg'),
          t.element(find.byType(Scaffold).first),
        );
      });
      await t.pumpAndSettle();
      final hiring = t.getCenter(find.text('Hiring progress'));
      final tracker = t.getCenter(find.text('Time tracker'));
      final onboarding = t.getCenter(find.text('Onboarding'));
      if (size.width < 650) {
        expect(hiring.dy, lessThan(tracker.dy));
        expect(tracker.dy, lessThan(onboarding.dy));
      } else {
        expect(hiring.dx, lessThan(tracker.dx));
        if (size.width >= 1100) {
          expect(tracker.dx, lessThan(onboarding.dx));
        } else {
          expect(tracker.dy, lessThan(onboarding.dy));
        }
      }
      const directory = String.fromEnvironment('SNAPSHOT_DIR');
      if (directory.isEmpty) return;
      await t.runAsync(() async {
        final image =
            await (key.currentContext!.findRenderObject()
                    as RenderRepaintBoundary)
                .toImage();
        final bytes = await image.toByteData(format: ui.ImageByteFormat.png);
        File('$directory/rukuno-${size.width.toInt()}.png')
            .writeAsBytesSync(bytes!.buffer.asUint8List());
        image.dispose();
      });
    });
  }
}
