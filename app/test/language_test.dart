import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:rukuno_app/language.dart';
import 'package:rukuno_app/services/api_client.dart';
import 'package:rukuno_app/translations.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'responsive_test.dart' as fixture;

Future<void> selectLanguage(WidgetTester tester, String code) async {
  await fixture.tap(tester, find.byKey(const Key('language_menu')));
  await fixture.tap(
    tester,
    find.widgetWithText(CheckedPopupMenuItem<String>, languages[code]!),
  );
}

void main() {
  test('Catalogs cover the same messages and keep their placeholders', () {
    expect(
      translations.keys,
      unorderedEquals(languages.keys.where((code) => code != 'en')),
    );
    for (final catalog in translations.values) {
      expect(catalog.keys, unorderedEquals(translations.values.first.keys));
      for (final entry in catalog.entries) {
        expect(entry.value.trim(), isNotEmpty);
        expect(
          entry.value.contains('{value}'),
          entry.key.contains('{value}'),
          reason: entry.key,
        );
      }
    }
  });

  testWidgets(
    'Login keeps input when switching and restores the language on restart',
    (tester) async {
      final api = RukunoApiClient(enablePersistence: false);
      const size = Size(320, 720);
      await fixture.renderApp(tester, size, api);
      final email = find.byKey(const Key('email_field'));
      await tester.enterText(email, 'user@example.org');
      await selectLanguage(tester, 'id');
      expect(find.text('Masuk ke Rukuno'), findsOneWidget);
      expect(find.text('user@example.org'), findsOneWidget);
      await fixture.tap(tester, find.byKey(const Key('login_button')));
      expect(find.text('Minimal 6 karakter'), findsOneWidget);
      await selectLanguage(tester, 'ja');
      expect(find.text('6文字以上'), findsOneWidget);
      await tester.pumpWidget(const SizedBox());
      await fixture.renderApp(tester, size, api);
      expect(find.text('Rukuno にログイン'), findsOneWidget);
      await selectLanguage(tester, 'en');
      expect(find.text('Sign In to Rukuno'), findsOneWidget);
    },
  );

  testWidgets('Unknown preferences fall back to device language', (
    tester,
  ) async {
    SharedPreferences.setMockInitialValues({'rukuno.language': 'unknown'});
    tester.platformDispatcher.localesTestValue = const [Locale('es', 'MX')];
    addTearDown(tester.platformDispatcher.clearLocalesTestValue);
    await fixture.renderApp(tester, const Size(390, 844), fixture.client());
    expect(find.text('Estado del personal'), findsOneWidget);
  });

  for (final size in [const Size(320, 680), const Size(1200, 858)]) {
    testWidgets('Dashboard and module navigation follow language at $size', (
      tester,
    ) async {
      final api = fixture.client();
      await fixture.renderApp(tester, size, api);
      for (final code in ['es', 'ja', 'zh', 'id']) {
        await selectLanguage(tester, code);
        expect(
          find.text(translations[code]!['Hiring progress']!),
          findsOneWidget,
        );
        expect(find.text(translations[code]!['Time tracker']!), findsOneWidget);
        expect(find.text('Rani Putri'), findsOneWidget);
        expect(tester.takeException(), isNull);
      }
      await fixture.tap(tester, find.byTooltip('Buka menu'));
      await fixture.tap(
        tester,
        find.widgetWithText(ListTile, 'Absensi & layanan mandiri'),
      );
      expect(find.byKey(const Key('checkin_button')), findsOneWidget);
      expect(find.text('Absen masuk'), findsOneWidget);
      await selectLanguage(tester, 'es');
      expect(find.text('Registrar entrada'), findsOneWidget);
      expect(api.session?.companyId, 'a');
      await fixture.tap(tester, find.text('Turnos'));
      await fixture.tap(tester, find.text('Nuevo turno'));
      expect(find.text('Hora de inicio'), findsOneWidget);
      expect(find.text('Crear'), findsOneWidget);
    });
  }
}
