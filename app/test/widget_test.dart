import 'dart:convert';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:rukuno_app/main.dart';
import 'package:rukuno_app/services/api_client.dart';

void main() {
  testWidgets('Rukuno Login -> Dashboard -> ESS Check-In & Company Header flow', (tester) async {
    int overviewCalls = 0;
    String? seenCompanyHeader;
    bool checkedIn = false;

    final mockHttp = MockClient((req) async {
      seenCompanyHeader = req.headers['X-Company-ID'];
      if (req.url.path == '/api/v1/auth/login') {
        return http.Response(
          jsonEncode({
            'success': true,
            'data': {
              'access_token': 'tok-1',
              'refresh_token': 'ref-1',
              'user': {
                'id': 'u1',
                'tenant_id': 't1',
                'full_name': 'Ayu Admin',
                'email': 'ayu@rukuno.io',
                'default_company_id': 'comp-1',
                'employee_id': 'emp-1',
              },
              'permissions': ['*'],
            },
          }),
          200,
        );
      }
      if (req.url.path == '/api/v1/companies') {
        return http.Response(
          jsonEncode({
            'success': true,
            'data': [
              {'id': 'comp-1', 'code': 'RKN', 'name': 'PT Rukuno Nusantara'}
            ],
          }),
          200,
        );
      }
      if (req.url.path == '/api/v1/reports/overview') {
        overviewCalls++;
        if (overviewCalls == 1 && req.headers['Authorization'] == 'Bearer tok-1') {
          return http.Response(
            jsonEncode({'success': false, 'error': {'code': 'UNAUTHORIZED', 'message': 'expired'}}),
            401,
          );
        }
        return http.Response(
          jsonEncode({
            'success': true,
            'data': {
              'headcount': [{'status': 'active', 'total': 42}],
              'attendance': [{'status': 'present', 'total': 39}],
              'recruitment': [{'stage': 'interview', 'total': 5}],
              'payroll': {'total_runs': 3},
            },
          }),
          200,
        );
      }
      if (req.url.path == '/api/v1/auth/refresh') {
        return http.Response(
          jsonEncode({
            'success': true,
            'data': {'access_token': 'tok-2', 'refresh_token': 'ref-2'},
          }),
          200,
        );
      }
      if (req.url.path == '/api/v1/attendance' && req.method == 'GET') {
        return http.Response(jsonEncode({'success': true, 'data': []}), 200);
      }
      if (req.url.path == '/api/v1/attendance/check-in' && req.method == 'POST') {
        expect(jsonDecode(req.body)['employee_id'], 'emp-1');
        checkedIn = true;
        return http.Response(jsonEncode({'success': true, 'data': {'status': 'ok'}}), 201);
      }
      return http.Response(jsonEncode({'success': true, 'data': []}), 200);
    });

    final api = RukunoApiClient(
      baseUrl: 'http://test.local',
      httpClient: mockHttp,
      enablePersistence: false,
    );
    tester.view.physicalSize = const Size(1280, 800);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);

    await tester.pumpWidget(RukunoApp(api: api));
    await tester.pumpAndSettle();
    expect(find.text('Rukuno'), findsOneWidget);
    expect(find.text('Harmony in Every Workplace.'), findsOneWidget);

    await tester.enterText(find.byKey(const Key('email_field')), 'ayu@rukuno.io');
    await tester.enterText(find.byKey(const Key('password_field')), 'Secret123!');
    await tester.tap(find.byKey(const Key('login_button')));
    await tester.pumpAndSettle();

    // Token refresh succeeded transparently and Dashboard loaded real KPIs
    expect(api.session?.accessToken, 'tok-2');
    expect(seenCompanyHeader, 'comp-1');
    expect(find.text('42'), findsOneWidget);

    // Navigate to Attendance & ESS and tap Check In
    await tester.tap(find.widgetWithText(TextButton, 'Attendance').first);
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('checkin_button')));
    await tester.pumpAndSettle();
    expect(checkedIn, isTrue);
  });
}
