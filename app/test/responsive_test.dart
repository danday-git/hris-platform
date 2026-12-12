import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:material_ui/material_ui.dart';
import 'package:rukuno_app/main.dart';
import 'package:rukuno_app/services/api_client.dart';
import 'package:rukuno_app/widgets/rukuno_components.dart';

http.Response response(Object? data) =>
    http.Response(jsonEncode({'data': data}), 200);

const longName =
    'Nusantara International Technology and Business Services Indonesia';
const overview = {
  'headcount': [
    {'status': 'active', 'total': 32},
    {'status': 'onboarding', 'total': 9},
  ],
  'attendance': [
    {'status': 'present', 'total': 119},
  ],
  'leave': [
    {'total_applications': 11},
  ],
  'payroll': {'total_runs': 21},
  'training': [
    {'total_enrollments': 18},
  ],
  'expenses': [
    {'total_claims': 34},
  ],
  'performance': [
    {'total': 27},
  ],
};

Future<http.Response> records(http.Request req) async {
  final path = req.url.path;
  if (path.endsWith('/reports/overview')) return response(overview);
  if (path.endsWith('/companies')) {
    return response([
      {
        'id': 'a',
        'name': longName,
        'code': 'NUS',
        'country_code': 'ID',
        'currency': 'IDR',
        'default_timezone': 'Asia/Jakarta',
      },
    ]);
  }
  if (path.endsWith('/employees')) {
    return response([
      {
        'first_name': longName,
        'work_email': 'long.email.address@company.local',
        'employee_number': 'EMP-001',
        'status': 'onboarding',
      },
    ]);
  }
  if (path.endsWith('/payroll/runs')) {
    return response([
      {
        'run_code': longName,
        'run_type': 'regular',
        'total_net': 12980000,
        'status': 'processing',
        'id': 'x',
      },
    ]);
  }
  if (path.endsWith('/approvals/inbox')) {
    return response([
      {
        'step_name': longName,
        'entity_type': 'attendance_correction',
        'entity_id': longName,
      },
    ]);
  }
  if (path.endsWith('/expenses/claims')) {
    return response([
      {
        'title': longName,
        'status': 'submitted',
        'claim_number': 'CL-25',
        'currency': 'IDR',
        'total_claimed_amount': 120000,
      },
    ]);
  }
  if (path.endsWith('/notifications')) {
    return response([
      {'title': longName, 'body': longName},
    ]);
  }
  return response([]);
}

RukunoApiClient client({
  List<String> permissions = const ['*'],
  MockClient? httpClient,
}) =>
    RukunoApiClient(
        enablePersistence: false,
        httpClient: httpClient ?? MockClient(records),
      )
      ..session = AuthSession(
        accessToken: 'token',
        refreshToken: 'refresh',
        userId: 'u',
        tenantId: 't',
        fullName: 'Rani Putri',
        email: 'test@example.org',
        permissions: permissions,
        companyId: 'a',
        companyIds: ['a'],
        employeeId: 'emp',
      );

Future<void> renderApp(
  WidgetTester tester,
  Size size,
  RukunoApiClient api,
) async {
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = size;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(RukunoApp(api: api));
  await tester.pumpAndSettle();
}

Future<void> tap(WidgetTester tester, Finder target) async {
  await tester.ensureVisible(target);
  await tester.pumpAndSettle();
  await tester.tap(target);
  await tester.pumpAndSettle();
}

void main() {
  for (final size in [
    const Size(320, 640),
    const Size(390, 844),
    const Size(768, 1024),
    const Size(1280, 800),
  ]) {
    testWidgets('Dashboard and all module layouts at $size', (tester) async {
      await renderApp(tester, size, client());
      final mobile = size.width < 900;
      expect(find.text('41'), findsOneWidget);
      expect(find.text('11'), findsOneWidget);
      final cards = find.byType(RukunoKpiCard);
      expect(
        tester.getTopLeft(cards.at(0)).dy,
        tester.getTopLeft(cards.at(1)).dy,
      );
      if (size.width < 600) {
        await tester.drag(find.byType(ListView), const Offset(0, -1200));
        await tester.pumpAndSettle();
      }
      expect(find.text('34'), findsOneWidget);
      expect(find.text('18'), findsOneWidget);
      expect(find.text('27'), findsOneWidget);
      expect(tester.takeException(), isNull);
      for (final entry in const {
        'Employees': <String>[],
        'Attendance & ESS': ['Shifts'],
        'Leave': ['Balances', 'Leave types'],
        'Approvals': ['Workflows'],
        'Organization': ['Branches', 'Departments', 'Designations'],
        'Recruitment': ['Applicants'],
        'Performance': <String>[],
        'Payroll & Slips': ['Salary slips', 'Periods'],
        'Expenses': <String>[],
        'Training': <String>[],
        'Documents': ['Expiring documents'],
        'Notifications': <String>[],
      }.entries) {
        if (mobile) await tap(tester, find.byTooltip('Open menu'));
        final item = find.widgetWithText(ListTile, entry.key);
        if (item.evaluate().isEmpty && mobile) {
          await tester.drag(
            find.descendant(
              of: find.byType(Drawer),
              matching: find.byType(ListView),
            ),
            const Offset(0, -450),
          );
          await tester.pumpAndSettle();
        }
        await tap(tester, item);
        final title = mobile && entry.key == 'Attendance & ESS'
            ? 'Attendance'
            : entry.key;
        expect(find.widgetWithText(AppBar, title), findsOneWidget);
        expect(tester.takeException(), isNull, reason: entry.key);
        if (entry.key == 'Employees' && mobile) {
          final nav = tester.widget<NavigationBar>(find.byType(NavigationBar));
          expect(nav.selectedIndex, nav.destinations.length - 1);
        }
        if (entry.key == 'Payroll & Slips') {
          expect(find.text('Net total: 12,980,000'), findsOneWidget);
          expect(find.text('Submit'), findsOneWidget);
        }
        for (final tab in entry.value) {
          await tap(tester, find.widgetWithText(Tab, tab));
          expect(tester.takeException(), isNull, reason: tab);
        }
      }
    });
  }

  testWidgets(
    'Permission-aware navigation remains on the selected page when resized',
    (tester) async {
      await renderApp(
        tester,
        const Size(390, 844),
        client(permissions: ['leave:read', 'attendance:read']),
      );
      expect(find.byKey(const Key('checkin_button')), findsNothing);
      expect(find.text('Shifts'), findsNothing);
      await tap(tester, find.text('Leave'));
      tester.view.physicalSize = const Size(950, 700);
      await tester.pumpAndSettle();
      expect(find.text('Applications'), findsOneWidget);
      expect(find.text('Apply for leave'), findsNothing);
      expect(find.text('Payroll & Slips'), findsNothing);
      expect(find.byType(NavigationBar), findsNothing);
    },
  );

  testWidgets(
    'Small form validates, retains values on server error and retries',
    (tester) async {
      var posts = 0;
      final api = client(
        permissions: ['employees:read', 'employees:write'],
        httpClient: MockClient((req) async {
          if (req.method == 'POST') {
            posts++;
            if (posts == 1) {
              return http.Response(
                '{"error":{"message":"Employee number already exists"}}',
                409,
              );
            }
            return response({});
          }
          return response([]);
        }),
      );
      await renderApp(tester, const Size(320, 568), api);
      await tap(tester, find.text('New employee'));
      await tap(tester, find.text('Create'));
      expect(find.text('Required'), findsWidgets);
      expect(posts, 0);
      final fields = find.descendant(
        of: find.byType(AlertDialog),
        matching: find.byType(TextFormField),
      );
      await tester.enterText(fields.at(0), 'R01');
      await tester.enterText(fields.at(1), 'Dewi');
      await tester.enterText(fields.at(3), 'dewi@example.org');
      await tap(tester, find.text('Create'));
      expect(find.text('Employee number already exists'), findsOneWidget);
      expect(find.text('Dewi'), findsOneWidget);
      await tester.enterText(fields.at(0), 'R02');
      await tap(tester, find.text('Create'));
      expect(posts, 2);
      expect(find.byType(AlertDialog), findsNothing);
    },
  );

  testWidgets('Approval requires confirmation and refreshes on success', (
    tester,
  ) async {
    var submitted = false;
    final api = client(
      permissions: ['approval:act'],
      httpClient: MockClient((req) async {
        if (req.method == 'POST') submitted = true;
        return response(
          submitted
              ? []
              : [
                  {'id': 'act', 'entity_type': 'leave', 'entity_id': 'ref'},
                ],
        );
      }),
    );
    await renderApp(tester, const Size(320, 640), api);
    await tap(tester, find.text('Approve'));
    await tap(tester, find.text('Cancel'));
    expect(submitted, isFalse);
    await tap(tester, find.text('Approve'));
    await tap(tester, find.widgetWithText(FilledButton, 'Approve'));
    expect(submitted, isTrue);
    expect(find.text('No pending approvals'), findsOneWidget);
  });

  test(
    'Profile resolves scoped permissions without assuming wildcard access',
    () async {
      final api = RukunoApiClient(
        enablePersistence: false,
        httpClient: MockClient((req) async {
          if (req.url.path.endsWith('/login')) {
            return response({
              'access_token': 'access',
              'refresh_token': 'refresh',
            });
          }
          return response({
            'id': 'u',
            'company_ids': ['a', 'b'],
            'employee': {'id': 'employee', 'company_id': 'a'},
            'permissions': req.headers['X-Company-ID'] == 'a'
                ? ['employees:read']
                : [],
          });
        }),
      );
      final first = await api.login(
        tenantSlug: 'test',
        email: 'test@example.org',
        password: 'example',
      );
      expect(first.permissions, ['employees:read']);
      expect(first.employeeId, 'employee');
      final second = await api.loadProfile('b');
      expect(second.hasPermission('employees:read'), isFalse);
      expect(second.employeeId, isNull);
    },
  );
}
