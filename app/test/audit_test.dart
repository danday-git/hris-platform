import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:material_ui/material_ui.dart';
import 'package:rukuno_app/screens/advanced_screens.dart';
import 'package:rukuno_app/screens/module_screens.dart';

import 'responsive_test.dart' as fixture;

void main() {
  test(
    'Only mandatory location retries with permission, never after cancellation',
    () async {
      final posts = <Map<String, dynamic>>[];
      final api = fixture.client(
        httpClient: MockClient((r) async {
          final body = jsonDecode(r.body) as Map<String, dynamic>;
          posts.add(body);
          if (r.url.path.endsWith('check-in') && body['latitude'] == null) {
            return http.Response('{"error":{"code":"OUTSIDE_GEOFENCE"}}', 422);
          }
          return fixture.response({});
        }),
      );
      expect(
        await api.punch(false, () async => fail('unexpected prompt')),
        isTrue,
      );
      expect(await api.punch(true, () async => null), isFalse);
      expect(posts, hasLength(2));
      expect(await api.punch(true, () async => (-6.2, 106.8)), isTrue);
      expect(posts, hasLength(4));
      expect(posts.take(3).every((b) => !b.containsKey('latitude')), isTrue);
      expect(posts.last, containsPair('employee_id', 'emp'));
      expect(posts.last['latitude'], -6.2);
      expect(posts.last['longitude'], 106.8);
    },
  );

  testWidgets('Attendance requires a linked employee for personal actions', (
    tester,
  ) async {
    final api = fixture.client()..session!.employeeId = null;
    await tester.pumpWidget(
      MaterialApp(
        localizationsDelegates: GlobalMaterialLocalizations.delegates,
        home: Scaffold(body: AttendanceEssScreen(api: api)),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('checkin_button')), findsNothing);
    expect(find.text('Check Out'), findsNothing);
    expect(find.text('Request correction'), findsNothing);
  });

  testWidgets('Correction retains the reason and submits one local check-in', (
    tester,
  ) async {
    Map<String, dynamic>? sent;
    final api = fixture.client(
      httpClient: MockClient((req) async {
        if (req.method == 'POST') {
          expect(req.url.path, '/api/v1/attendance/corrections');
          sent = jsonDecode(req.body);
          return fixture.response({});
        }
        return fixture.response([]);
      }),
    );
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: AttendanceEssScreen(api: api)),
      ),
    );
    await tester.pumpAndSettle();
    await fixture.tap(tester, find.text('Request correction'));
    final fields = find.byType(TextFormField);
    await fixture.tap(tester, fields.first);
    await fixture.tap(tester, find.text('OK'));
    final day = tester.widget<TextFormField>(fields.first).controller!.text;
    await tester.enterText(fields.last, 'Missing check-in');
    await fixture.tap(tester, find.text('Submit'));
    expect(sent, isNull);
    await fixture.tap(tester, fields.at(1));
    await fixture.tap(tester, find.text('OK'));
    await fixture.tap(tester, find.text('OK'));
    await fixture.tap(tester, find.text('Submit'));
    expect(sent, {
      'employee_id': 'emp',
      'work_date': day,
      'check_in_local': '$day 09:00',
      'reason': 'Missing check-in',
    });
  });

  for (final path in ['payroll/slips', 'attendance', 'leave/applications']) {
    testWidgets('$path reaches page two and returns', (tester) async {
      final pages = <int>[];
      final api = fixture.client(
        permissions: ['payroll:read', 'attendance:read', 'leave:read'],
        httpClient: MockClient((req) async {
          if (!req.url.path.endsWith(path)) return fixture.response([]);
          expect(req.url.queryParameters['per_page'], '20');
          final page = int.parse(req.url.queryParameters['page']!);
          pages.add(page);
          return fixture.response(
            List.generate(
              page == 1 ? 20 : 1,
              (i) => {
                'slip_number': '$page-$i',
                'work_date': '2026-01-0$page',
                'start_date': '2026-01-0$page',
                'end_date': '2026-01-0$page',
                'reason': 'request $page',
              },
            ),
          );
        }),
      );
      final screen = switch (path) {
        'payroll/slips' => PayrollScreen(api: api),
        'attendance' => AttendanceEssScreen(api: api),
        _ => LeaveScreen(api: api),
      };
      await tester.pumpWidget(
        MaterialApp(
          localizationsDelegates: GlobalMaterialLocalizations.delegates,
          home: Scaffold(body: screen),
        ),
      );
      await tester.pumpAndSettle();
      if (path == 'payroll/slips') {
        await fixture.tap(tester, find.text('Salary slips'));
      }
      await fixture.tap(tester, find.byTooltip('Next page'));
      expect(
        find.textContaining(switch (path) {
          'payroll/slips' => 'Slip 2-0',
          'attendance' => 'Jan 2, 2026',
          _ => 'request 2',
        }),
        findsOneWidget,
      );
      await fixture.tap(tester, find.byTooltip('Previous page'));
      expect(pages, [1, 2, 1]);
    });
  }

  testWidgets('Payroll form submits a typed period, run and THR flag', (
    tester,
  ) async {
    Map<String, dynamic>? sent;
    final api = fixture.client(
      httpClient: MockClient((r) async {
        if (r.url.path.endsWith('periods')) {
          return fixture.response([
            {'id': 'p', 'name': 'January', 'code': 'JAN'},
          ]);
        }
        if (r.method == 'POST') {
          expect(r.url.path, '/api/v1/payroll/runs');
          sent = jsonDecode(r.body);
          return fixture.response({});
        }
        return fixture.response([]);
      }),
    );
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: PayrollScreen(api: api)),
      ),
    );
    await tester.pumpAndSettle();
    await fixture.tap(tester, find.text('New payroll run'));
    final choices = find.byType(DropdownButtonFormField<String>);
    await fixture.tap(tester, choices.first);
    await fixture.tap(tester, find.text('January (JAN)').last);
    await tester.enterText(find.byType(TextFormField), 'RUN01');
    await fixture.tap(tester, choices.last);
    await fixture.tap(tester, find.text('Regular').last);
    await fixture.tap(tester, find.text('Include THR'));
    await fixture.tap(tester, find.text('Create'));
    expect(sent, {
      'payroll_period_id': 'p',
      'run_code': 'RUN01',
      'run_type': 'regular',
      'include_thr': true,
    });
  });

  testWidgets('Salary structure only submits priced components', (
    tester,
  ) async {
    Map<String, dynamic>? sent;
    final api = fixture.client(
      httpClient: MockClient((r) async {
        if (r.url.path.endsWith('components')) {
          return fixture.response([
            {
              'id': 'c',
              'name': 'Transport',
              'code': 'TR',
              'component_type': 'earning',
            },
            {
              'id': 'd',
              'name': 'Meal',
              'code': 'ML',
              'component_type': 'earning',
            },
          ]);
        }
        if (r.method == 'POST') {
          expect(r.url.path, '/api/v1/payroll/structures');
          sent = jsonDecode(r.body);
          return fixture.response({});
        }
        return fixture.response([]);
      }),
    );
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: PayrollScreen(api: api)),
      ),
    );
    await tester.pumpAndSettle();
    await fixture.tap(tester, find.text('Salary structures'));
    await fixture.tap(tester, find.text('New salary structure'));
    final fields = find.byType(TextFormField);
    await tester.enterText(fields.at(0), 'SAL');
    await tester.enterText(fields.at(1), 'Salary');
    await tester.enterText(fields.at(2), '75000,50');
    await fixture.tap(tester, find.text('Create'));
    expect(sent, {
      'code': 'SAL',
      'name': 'Salary',
      'components': [
        {
          'salary_component_id': 'c',
          'amount': 75000.5,
          'calculation_type': 'fixed',
        },
      ],
    });
  });

  testWidgets('Leave draft includes the selected document and half day', (
    tester,
  ) async {
    Map<String, dynamic>? sent;
    final api = fixture.client(
      httpClient: MockClient((r) async {
        if (r.url.path.endsWith('leave/types')) {
          return fixture.response([
            {
              'id': 't',
              'name': 'Medical',
              'allow_half_day': true,
              'requires_attachment': true,
            },
          ]);
        }
        if (r.url.path.endsWith('employees/emp/documents')) {
          return fixture.response([
            {'title': 'Medical note', 'storage_key': 'note'},
          ]);
        }
        if (r.method == 'POST') {
          expect(r.url.path, '/api/v1/leave/applications');
          sent = jsonDecode(r.body);
          return fixture.response({});
        }
        return fixture.response([]);
      }),
    );
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: LeaveScreen(api: api)),
      ),
    );
    await tester.pumpAndSettle();
    await fixture.tap(tester, find.text('Apply for leave'));
    final fields = find.byType(TextFormField);
    for (final index in [0, 1]) {
      await fixture.tap(tester, fields.at(index));
      await fixture.tap(tester, find.text('OK'));
    }
    for (final entry in [
      'Medical',
      'Afternoon',
      'Medical note',
    ].asMap().entries) {
      await fixture.tap(
        tester,
        find.byType(DropdownButtonFormField<String>).at(entry.key),
      );
      await fixture.tap(tester, find.text(entry.value).last);
    }
    await tester.enterText(fields.last, 'Appointment');
    await fixture.tap(tester, find.text('Save as draft'));
    await fixture.tap(tester, find.text('Save'));
    expect(sent, containsPair('save_as_draft', true));
    expect(sent, containsPair('is_half_day', true));
    expect(sent!['half_day_period'], 'afternoon');
    expect(sent!['attachment_key'], 'note');
    expect(sent!['employee_id'], 'emp');
    expect(sent!['start_date'], sent!['end_date']);
  });

  testWidgets('A personal claim keeps the expense details inside items', (
    tester,
  ) async {
    Map<String, dynamic>? sent;
    final api = fixture.client(
      permissions: ['expense:read', 'expense:write'],
      httpClient: MockClient((r) async {
        if (r.url.path.endsWith('expenses/categories')) {
          return fixture.response([
            {'id': 'travel', 'name': 'Travel', 'code': 'TR'},
          ]);
        }
        if (r.method == 'POST') {
          expect(r.url.path, '/api/v1/expenses/claims');
          sent = jsonDecode(r.body);
          return fixture.response({});
        }
        return fixture.response([]);
      }),
    );
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: ExpenseScreen(api: api)),
      ),
    );
    await tester.pumpAndSettle();
    await fixture.tap(tester, find.text('New claim'));
    final fields = find.byType(TextFormField);
    await tester.enterText(fields.at(0), 'CL-01');
    await tester.enterText(fields.at(1), 'Taxi');
    await fixture.tap(tester, find.byType(DropdownButtonFormField<String>));
    await fixture.tap(tester, find.text('Travel (TR)').last);
    await fixture.tap(tester, fields.at(2));
    await fixture.tap(tester, find.text('OK'));
    final date = tester.widget<TextFormField>(fields.at(2)).controller!.text;
    await tester.enterText(fields.at(3), 'Airport Taxi');
    await tester.enterText(fields.last, '50000');
    await fixture.tap(tester, find.text('Create'));
    expect(sent, {
      'employee_id': 'emp',
      'claim_number': 'CL-01',
      'title': 'Taxi',
      'items': [
        {
          'expense_category_id': 'travel',
          'merchant_name': 'Airport Taxi',
          'claimed_amount': 50000,
          'expense_date': date,
        },
      ],
    });
  });

  testWidgets('Training enrollment selects an employee from the directory', (
    tester,
  ) async {
    Map<String, dynamic>? sent;
    final api = fixture.client(
      httpClient: MockClient((r) async {
        if (r.url.path.endsWith('training/sessions')) {
          return fixture.response([
            {
              'id': 's',
              'session_code': 'S1',
              'title': 'Basics',
              'start_at': '2026-01-21T05:00:00Z',
              'status': 'scheduled',
            },
          ]);
        }
        if (r.url.path.endsWith('employees')) {
          return fixture.response([
            {'id': 'e', 'first_name': 'Danday', 'employee_number': 'E1'},
          ]);
        }
        if (r.method == 'POST') {
          expect(r.url.path, '/api/v1/training/enrollments');
          sent = jsonDecode(r.body);
          return fixture.response({});
        }
        return fixture.response([]);
      }),
    );
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: TrainingScreen(api: api)),
      ),
    );
    await tester.pumpAndSettle();
    await fixture.tap(tester, find.text('Sessions'));
    await fixture.tap(tester, find.text('Enroll'));
    await fixture.tap(tester, find.byType(TextFormField));
    await fixture.tap(tester, find.text('E1'));
    await fixture.tap(tester, find.widgetWithText(FilledButton, 'Enroll'));
    expect(sent, {'employee_id': 'e', 'training_session_id': 's'});
  });

  testWidgets('Recruitment stage change uses the selected applicant', (
    tester,
  ) async {
    Map<String, dynamic>? sent;
    final api = fixture.client(
      httpClient: MockClient((r) async {
        if (r.url.path.endsWith('recruitment/applicants')) {
          return fixture.response([
            {'id': 'a', 'candidate_name': 'Danday', 'stage': 'applied'},
          ]);
        }
        if (r.method == 'POST') {
          expect(r.url.path, '/api/v1/recruitment/applicants/a/stage');
          sent = jsonDecode(r.body);
          return fixture.response({});
        }
        return fixture.response([]);
      }),
    );
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: RecruitmentScreen(api: api)),
      ),
    );
    await tester.pumpAndSettle();
    await fixture.tap(tester, find.text('Applicants'));
    await fixture.tap(tester, find.text('Change stage'));
    await fixture.tap(tester, find.byType(DropdownButtonFormField<String>));
    await fixture.tap(tester, find.text('Screening').last);
    await fixture.tap(tester, find.text('Save'));
    expect(sent, {'stage': 'screening'});
  });

  testWidgets('Review corrections in the shift zone, not the browser zone', (
    tester,
  ) async {
    final api = fixture.client(
      httpClient: MockClient(
        (_) async => fixture.response([
          {
            'id': 'cor',
            'entity_type': 'attendance_correction',
            'request_start': '2026-12-15',
            'requested_check_in_at': '2026-12-15T02:00:00Z',
            'requested_check_out_at': '2026-12-15T10:00:00Z',
            'shift_timezone': 'Asia/Jakarta',
            'check_in_local': '2026-12-15 09:00',
            'check_out_local': '2026-12-15 17:00',
          },
        ]),
      ),
    );
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: ApprovalInboxScreen(api: api)),
      ),
    );
    await tester.pumpAndSettle();
    expect(
      find.textContaining('Check In: 2026-12-15 09:00 Asia/Jakarta'),
      findsOneWidget,
    );
    expect(
      find.textContaining('Check Out: 2026-12-15 17:00 Asia/Jakarta'),
      findsOneWidget,
    );
  });

  testWidgets('Delegation filters the applicant and posts a reason', (
    tester,
  ) async {
    Map<String, dynamic>? sent;
    final api = fixture.client(
      httpClient: MockClient((r) async {
        if (r.method == 'POST') {
          expect(r.url.path, '/api/v1/approvals/a/delegate');
          sent = jsonDecode(r.body);
          return fixture.response({});
        }
        if (r.url.path.endsWith('delegates')) {
          return fixture.response([
            {'id': 'e', 'full_name': 'Applicant'},
            {'id': 'm', 'full_name': 'Other manager'},
          ]);
        }
        return fixture.response(
          sent != null
              ? []
              : [
                  {
                    'id': 'a',
                    'entity_type': 'expense_claim',
                    'claim_amount': '50000',
                    'requester_user_id': 'e',
                  },
                ],
        );
      }),
    );
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: ApprovalInboxScreen(api: api)),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.textContaining('IDR 50000'), findsOneWidget);
    await fixture.tap(tester, find.text('Delegate'));
    await fixture.tap(tester, find.byType(DropdownButtonFormField<String>));
    expect(find.text('Applicant'), findsNothing);
    await fixture.tap(tester, find.text('Other manager').last);
    await tester.enterText(find.byType(TextFormField), 'On leave');
    await fixture.tap(tester, find.widgetWithText(FilledButton, 'Delegate'));
    expect(sent, {'delegate_user_id': 'm', 'reason': 'On leave'});
    expect(find.text('No pending approvals'), findsOneWidget);
  });
}
