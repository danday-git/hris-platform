import 'package:material_ui/material_ui.dart';

import '../services/api_client.dart';
import '../widgets/record_form.dart';
import '../widgets/record_list.dart';
import '../widgets/rukuno_components.dart';

class OrganizationScreen extends StatelessWidget {
  final RukunoApiClient api;
  const OrganizationScreen({super.key, required this.api});

  @override
  Widget build(BuildContext context) {
    final write = api.session!.hasPermission('org:write');
    return ModuleTabs({
      'Companies': GenericListScreen(
        loader: api.listCompanies,
        emptyTitle: 'No companies',
        titleOf: named,
        subtitleOf: (m) =>
            '${m['country_code']} · ${m['currency']} · ${m['default_timezone']}',
        statusOf: active,
      ),
      'Branches': GenericListScreen(
        loader: api.listBranches,
        emptyTitle: 'No branches',
        titleOf: named,
        subtitleOf: (m) => [m['city'], m['timezone']].nonNulls.join(' · '),
        statusOf: active,
        createLabel: 'New branch',
        create: !write
            ? null
            : (ctx) => showRecordForm(
                ctx,
                'New branch',
                const [
                  codeField,
                  nameField,
                  RecordField('city', 'City', optional: true),
                ],
                (data) => api.createBranch({
                  ...data,
                  'country_code': 'ID',
                  'timezone': 'Asia/Jakarta',
                }),
              ),
      ),
      'Departments': GenericListScreen(
        loader: api.listDepartments,
        emptyTitle: 'No departments',
        titleOf: named,
        subtitleOf: (m) =>
            m['cost_center'] == null ? '' : 'Cost center: ${m['cost_center']}',
        statusOf: active,
        createLabel: 'New department',
        create: !write
            ? null
            : (ctx) => showRecordForm(ctx, 'New department', const [
                codeField,
                nameField,
              ], api.createDepartment),
      ),
      'Designations': GenericListScreen(
        loader: api.listDesignations,
        emptyTitle: 'No designations',
        titleOf: named,
        subtitleOf: (m) => m['description'] ?? '',
        statusOf: active,
        createLabel: 'New designation',
        create: !write
            ? null
            : (ctx) => showRecordForm(ctx, 'New designation', const [
                codeField,
                nameField,
              ], api.createDesignation),
      ),
    });
  }
}

String employeeName(Item m) =>
    '${m['first_name'] ?? ''} ${m['last_name'] ?? ''}'.trim();

void showEmployeeProfile(BuildContext context, Item m, AuthSession session) {
  final fields = {
    'Employee number': m['employee_number'],
    'Work email': m['work_email'],
    'Hire date': m['hire_date'],
    'PTKP': m['ptkp_status'],
    if (session.hasPermission('employees:pii:read')) ...{
      'NIK': m['national_id_nik'],
      'NPWP': m['tax_id_npwp'],
    },
  };
  showDialog<void>(
    context: context,
    builder: (ctx) => AlertDialog(
      scrollable: true,
      title: Text(employeeName(m)),
      content: SizedBox(
        width: 400,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            RukunoStatusBadge(status: m['status'] ?? ''),
            for (final entry in fields.entries) ...[
              const SizedBox(height: 14),
              Text(entry.key, style: Theme.of(context).textTheme.labelMedium),
              Text(
                entry.value?.toString() ?? 'Not provided',
                style: const TextStyle(fontSize: 16),
              ),
            ],
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.pop(ctx),
          child: const Text('Close'),
        ),
      ],
    ),
  );
}

class EmployeesScreen extends StatelessWidget {
  final RukunoApiClient api;
  const EmployeesScreen({super.key, required this.api});

  @override
  Widget build(BuildContext context) => GenericListScreen(
    directory: api.listEmployees,
    emptyTitle: 'No employees found',
    titleOf: employeeName,
    subtitleOf: (m) => '${m['employee_number']} · ${m['work_email']}',
    details: (ctx, row) => showEmployeeProfile(ctx, row, api.session!),
    createLabel: 'New employee',
    create: !api.session!.hasPermission('employees:write')
        ? null
        : (ctx) => showRecordForm(ctx, 'New employee', [
            const RecordField(
              'employee_number',
              'Employee number',
              minLength: 2,
            ),
            const RecordField('first_name', 'First name'),
            const RecordField('last_name', 'Last name', optional: true),
            const RecordField(
              'work_email',
              'Work email',
              kind: FieldKind.email,
            ),
            RecordField(
              'hire_date',
              'Hire date',
              kind: FieldKind.date,
              initial: isoDate(DateTime.now()),
            ),
            RecordField(
              'ptkp_status',
              'PTKP status',
              initial: 'TK/0',
              choices: {
                for (final prefix in ['TK', 'K', 'K/I'])
                  for (var i = 0; i <= 3; i++) '$prefix/$i': '$prefix/$i',
              },
            ),
          ], api.createEmployee),
  );
}

class AttendanceEssScreen extends StatelessWidget {
  final RukunoApiClient api;
  const AttendanceEssScreen({super.key, required this.api});

  @override
  Widget build(BuildContext context) {
    final can = api.session!.hasPermission;
    return ModuleTabs({
      'Records': GenericListScreen(
        loader: api.listAttendance,
        emptyTitle: 'No attendance records yet',
        punches: {
          if (can('attendance:write')) ...{
            'Check In': () => api.checkIn(),
            'Check Out': () => api.checkOut(),
          },
        },
        titleOf: (m) => m['work_date'] ?? 'Attendance',
        subtitleOf: (m) =>
            'Worked: ${m['worked_minutes']} min · Late: ${m['late_minutes']} min · Overtime: ${m['overtime_minutes']} min',
      ),
      if (can('shifts:read'))
        'Shifts': GenericListScreen(
          loader: api.listShifts,
          emptyTitle: 'No shifts configured',
          titleOf: named,
          subtitleOf: (m) =>
              '${m['start_time']} to ${m['end_time']} · ${m['timezone']} · Grace: ${m['grace_late_minutes']} min',
          statusOf: (m) => m['is_overnight'] == true ? 'overnight' : 'regular',
          createLabel: 'New shift',
          create: !can('shifts:write')
              ? null
              : (ctx) => showRecordForm(ctx, 'New shift', const [
                  codeField,
                  nameField,
                  RecordField(
                    'start_time',
                    'Start time',
                    kind: FieldKind.time,
                    initial: '09:00',
                  ),
                  RecordField(
                    'end_time',
                    'End time',
                    kind: FieldKind.time,
                    initial: '17:00',
                  ),
                  RecordField(
                    'break_duration_minutes',
                    'Break (minutes)',
                    kind: FieldKind.minutes,
                    initial: '60',
                  ),
                  RecordField(
                    'grace_late_minutes',
                    'Late grace (minutes)',
                    kind: FieldKind.minutes,
                    initial: '15',
                  ),
                  RecordField(
                    'grace_early_out_minutes',
                    'Early exit grace (minutes)',
                    kind: FieldKind.minutes,
                    initial: '0',
                  ),
                  RecordField('timezone', 'Time zone', initial: 'Asia/Jakarta'),
                ], api.createShift),
        ),
    });
  }
}

class LeaveScreen extends StatelessWidget {
  final RukunoApiClient api;
  const LeaveScreen({super.key, required this.api});

  Future<bool> _apply(BuildContext context) async {
    final id = api.session!.employeeId;
    if (id == null || id.isEmpty) {
      showRukunoToast(
        context,
        'Ask HR to link your employee profile to this company.',
        isError: true,
      );
      return false;
    }
    final types = await api.listLeaveTypes();
    if (!context.mounted) return false;
    final choices = {
      for (final t in types)
        if (t['is_active'] != false) '${t['id']}': '${t['name'] ?? t['code']}',
    };
    if (choices.isEmpty) {
      showRukunoToast(
        context,
        'No leave types available. Please contact HR.',
        isError: true,
      );
      return false;
    }
    return showRecordForm(
      context,
      'Apply for leave',
      [
        RecordField('leave_type_id', 'Leave type', choices: choices),
        ...dateRange,
        const RecordField('reason', 'Reason', minLength: 3),
      ],
      (data) => api.createLeaveApplication({...data, 'employee_id': id}),
      submit: 'Submit',
    );
  }

  @override
  Widget build(BuildContext context) => ModuleTabs({
    'Applications': GenericListScreen(
      loader: api.listLeaveApplications,
      emptyTitle: 'No leave applications',
      titleOf: dates,
      subtitleOf: (m) => '${m['total_days']} days · ${m['reason'] ?? ''}',
      createLabel: 'Apply for leave',
      create: api.session!.hasPermission('leave:write') ? _apply : null,
    ),
    'Balances': GenericListScreen(
      loader: api.listLeaveBalances,
      emptyTitle: 'No leave balances',
      titleOf: (m) =>
          '${m['period_year']} · ${m['available_days']} days available',
      subtitleOf: (m) =>
          'Allocated: ${m['allocated_days']} · Used: ${m['used_days']} · Pending: ${m['pending_days']}',
    ),
    'Leave types': GenericListScreen(
      loader: api.listLeaveTypes,
      emptyTitle: 'No leave types',
      titleOf: named,
      subtitleOf: (m) =>
          '${m['is_paid'] == true ? 'Paid' : 'Unpaid'} · ${m['allow_half_day'] == true ? 'Half days allowed' : 'Full days only'}',
      statusOf: active,
    ),
  });
}

class ApprovalInboxScreen extends StatelessWidget {
  final RukunoApiClient api;
  const ApprovalInboxScreen({super.key, required this.api});

  @override
  Widget build(BuildContext context) => ModuleTabs({
    'Pending inbox': GenericListScreen(
      loader: api.listApprovalInbox,
      emptyTitle: 'No pending approvals',
      titleOf: (m) =>
          '${readable(m['entity_type'] ?? 'Request')} · ${m['step_name'] ?? 'Approval'}',
      subtitleOf: (m) => 'Request #${m['entity_id']}',
      statusOf: (m) => m['decision'] ?? 'pending',
      actions: (m) => {
        'Reject': () => api.rejectTask(m['id']),
        'Approve': () => api.approveTask(m['id']),
      },
    ),
    if (api.session!.hasPermission('workflow:read'))
      'Workflows': GenericListScreen(
        loader: api.listWorkflows,
        emptyTitle: 'No workflows configured',
        titleOf: named,
        subtitleOf: (m) => readable(m['entity_type'] ?? ''),
        statusOf: active,
      ),
  });
}

class NotificationsScreen extends StatelessWidget {
  final RukunoApiClient api;
  const NotificationsScreen({super.key, required this.api});

  @override
  Widget build(BuildContext context) => GenericListScreen(
    loader: api.listNotifications,
    emptyTitle: 'No notifications',
    titleOf: (m) => m['title'] ?? 'Notification',
    subtitleOf: (m) => m['body'] ?? '',
    statusOf: (m) => m['read_at'] == null ? 'unread' : 'read',
    actions: (m) => {
      if (m['read_at'] == null)
        'Mark as read': () => api.markNotificationRead(m['id']),
    },
  );
}
