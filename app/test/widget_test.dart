import 'package:flutter_test/flutter_test.dart';
import 'package:peoplexio_hris/main.dart';

void main() {
  testWidgets('Peoplexio app renders brand header', (WidgetTester tester) async {
    await tester.pumpWidget(const PeoplexioApp());
    expect(find.text('Peoplexio'), findsOneWidget);
  });
}
