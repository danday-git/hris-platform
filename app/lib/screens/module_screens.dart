import 'package:file_picker/file_picker.dart';
import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:geolocator/geolocator.dart';
import 'package:material_ui/material_ui.dart';

import '../language.dart';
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
        subtitleOf: (m) => m['cost_center'] == null
            ? ''
            : '${context.tr('Cost center')}: ${m['cost_center']}',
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

void showEmployeeProfile(
  BuildContext context,
  Item m,
  AuthSession session, {
  RukunoApiClient? api,
}) {
  final history = api?.getEmployeeHistory(m['id']);
  final fields = {
    'Employee number': m['employee_number'],
    'Work email': m['work_email'],
    'Hire date': context.displayDate(m['hire_date']),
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
              Text(
                context.tr(entry.key),
                style: Theme.of(context).textTheme.labelMedium,
              ),
              Text(
                entry.value?.toString() ?? context.tr('Not provided'),
                style: const TextStyle(fontSize: 16),
              ),
            ],
            if (history != null)
              FutureBuilder<Item>(
                future: history,
                builder: (ctx, snapshot) {
                  if (snapshot.hasError) {
                    return Text(context.tr('Could not load records'));
                  }
                  if (!snapshot.hasData) return const LinearProgressIndicator();
                  final bundle = snapshot.data!;
                  final events = <Item>[
                    ...?bundle['employment_histories']?.cast<Item>(),
                    ...?bundle['status_histories']?.cast<Item>(),
                    ...?bundle['transfers']?.cast<Item>(),
                  ];
                  String date(Item row) =>
                      row['effective_from'] ?? row['effective_date'] ?? '';
                  events.sort((a, b) => date(b).compareTo(date(a)));
                  return Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      const Divider(),
                      Text(
                        context.tr('Employment history'),
                        style: Theme.of(ctx).textTheme.titleMedium,
                      ),
                      if (events.isEmpty) Text(context.tr('Not provided')),
                      for (final event in events)
                        ListTile(
                          contentPadding: EdgeInsets.zero,
                          title: Text(
                            context.tr(
                              readable(
                                event['change_type'] ??
                                    event['to_status'] ??
                                    event['status'] ??
                                    '',
                              ),
                            ),
                          ),
                          subtitle: Text(
                            [
                              context.displayDate(date(event)),
                              event['remarks'] ?? event['reason'],
                            ].whereType<String>().join(' · '),
                          ),
                        ),
                    ],
                  );
                },
              ),
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.pop(ctx),
          child: Text(context.tr('Close')),
        ),
        if (api != null &&
            (session.employeeId == m['id'] ||
                session.companyCan('employees:pii:read')))
          TextButton.icon(
            icon: const Icon(Icons.folder_outlined),
            label: Text(context.tr('Documents')),
            onPressed: () => Navigator.of(ctx).push(
              MaterialPageRoute<void>(
                builder: (context) => Scaffold(
                  appBar: AppBar(title: Text(context.tr('Documents'))),
                  body: EmployeeDocuments(api: api, employeeId: m['id']),
                ),
              ),
            ),
          ),
      ],
    ),
  );
}

class EmployeeDocuments extends StatelessWidget {
  final RukunoApiClient api;
  final String employeeId;
  const EmployeeDocuments({
    super.key,
    required this.api,
    required this.employeeId,
  });
  String get path => '/api/v1/employees/$employeeId/documents';

  Future<bool> _upload(BuildContext context) async {
    final pick = await FilePicker.platform.pickFiles(
      type: FileType.custom,
      allowedExtensions: ['pdf', 'png', 'jpg', 'jpeg'],
      withData: true,
    );
    if (!context.mounted || pick == null) return false;
    final file = pick.files.single;
    if (file.bytes == null || file.size > 10 * 1024 * 1024) {
      showRukunoToast(context, 'PDF, JPG, PNG (max 10 MiB)', isError: true);
      return false;
    }
    return showRecordForm(
      context,
      'Upload',
      [
        RecordField('title', 'Title', initial: file.name, minLength: 2),
        const RecordField(
          'document_type',
          'Type',
          choices: {
            'contract': 'Contract',
            'ktp': 'KTP',
            'npwp': 'NPWP',
            'bpjs_kes': 'BPJS Kesehatan',
            'bpjs_tk': 'BPJS Ketenagakerjaan',
            'diploma': 'Diploma',
            'certificate': 'Certificate',
            'other': 'Other',
          },
        ),
        const RecordField(
          'expires_at',
          'Expiry date',
          kind: FieldKind.date,
          optional: true,
        ),
      ],
      (body) =>
          api.request('POST', '$path/upload', body: body, file: file.bytes),
      submit: 'Upload',
    );
  }

  @override
  Widget build(BuildContext context) => GenericListScreen(
    loader: () async => (await api.request('GET', path)) as List<dynamic>,
    emptyTitle: 'No documents',
    titleOf: (m) => m['title'],
    subtitleOf: (m) => [
      readable(m['document_type']),
      if (m['expires_at'] != null) context.displayDate(m['expires_at']),
    ].join(' · '),
    createLabel: 'Upload',
    create: api.session!.companyCan('employees:write') ? _upload : null,
    actions: (m) => {
      if ('${m['storage_key']}'.startsWith(
        '${api.session!.tenantId}/${api.session!.companyId}/$employeeId/',
      ))
        'Download': () async {
          final bytes = await api.request(
            'GET',
            "$path/${m['id']}",
            download: true,
          );
          final ext = switch (m['mime_type']) {
            'application/pdf' => 'pdf',
            'image/png' => 'png',
            _ => 'jpg',
          };
          await FilePicker.platform.saveFile(
            fileName: 'document-${m['id']}.$ext',
            bytes: bytes,
          );
        },
    },
  );
}

class EmployeesScreen extends StatelessWidget {
  final RukunoApiClient api;
  final bool personal;
  const EmployeesScreen({super.key, required this.api, this.personal = false});

  @override
  Widget build(BuildContext context) => GenericListScreen(
    directory: personal ? null : api.listEmployees,
    loader: personal
        ? () async => [
            await api.request(
              'GET',
              '/api/v1/employees/${api.session!.employeeId}',
            ),
          ]
        : null,
    emptyTitle: 'No employees found',
    titleOf: employeeName,
    subtitleOf: (m) => '${m['employee_number']} · ${m['work_email']}',
    details: (ctx, row) =>
        showEmployeeProfile(ctx, row, api.session!, api: api),
    edit: personal || !api.session!.companyCan('employees:write')
        ? null
        : (ctx, row) => showRecordForm(
            ctx,
            'Edit',
            [
              RecordField(
                'first_name',
                'First name',
                initial: row['first_name'] ?? '',
              ),
              RecordField(
                'last_name',
                'Last name',
                initial: row['last_name'] ?? '',
                optional: true,
              ),
            ],
            (data) => api.updateEmployee(row['id'], data),
            submit: 'Save',
          ),
    createLabel: 'New employee',
    create: personal || !api.session!.companyCan('employees:write')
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

  Future<(double, double)?> _locate(BuildContext context) async {
    if (!context.mounted ||
        !await showRukunoConfirmDialog(
          context,
          title: context.tr('Work location required'),
          message: context.tr(
            'Send your current location for this attendance record?',
          ),
          confirmLabel: 'Continue',
        )) {
      return null;
    }
    try {
      if (!kIsWeb &&
          await Geolocator.checkPermission() == LocationPermission.denied) {
        await Geolocator.requestPermission();
      }
      final pos = await Geolocator.getCurrentPosition(
        locationSettings: const LocationSettings(
          timeLimit: Duration(seconds: 25),
        ),
      );
      return (pos.latitude, pos.longitude);
    } catch (_) {
      throw ApiException(
        422,
        'LOCATION',
        'Allow location access and try again.',
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final can = api.session!.hasPermission;
    return ModuleTabs({
      'Records': GenericListScreen(
        paged: (page) => api.records('attendance', page),
        emptyTitle: 'No attendance records yet',
        createLabel: 'Request correction',
        create: !can('attendance:write') || api.session!.employeeId == null
            ? null
            : (ctx) => showRecordForm(
                ctx,
                'Request correction',
                const [
                  RecordField('work_date', 'Work date', kind: FieldKind.date),
                  RecordField(
                    'check_in_local',
                    'Check In',
                    kind: FieldKind.shiftTimestamp,
                    optional: true,
                  ),
                  RecordField(
                    'check_out_local',
                    'Check Out',
                    kind: FieldKind.shiftTimestamp,
                    optional: true,
                  ),
                  RecordField('reason', 'Reason', minLength: 3),
                ],
                (data) {
                  if (data['check_in_local'] == null &&
                      data['check_out_local'] == null) {
                    throw ApiException(
                      400,
                      'TIME',
                      'Enter a check-in or check-out time',
                    );
                  }
                  return api.post('attendance/corrections', {
                    ...data,
                    'employee_id': api.session!.employeeId,
                  });
                },
                submit: 'Submit',
              ),
        punches: {
          if (can('attendance:write') && api.session!.employeeId != null) ...{
            'Check In': () => api.punch(true, () => _locate(context)),
            'Check Out': () => api.punch(false, () => _locate(context)),
          },
        },
        titleOf: (m) => m['work_date'] == null
            ? context.tr('Attendance')
            : context.displayDate(m['work_date']),
        subtitleOf: (m) => [
          for (final (label, key) in const [
            ('Check In', 'check_in_local'),
            ('Check Out', 'check_out_local'),
          ])
            if ((m[key] ?? '') != '')
              '${context.tr(label)}: ${m[key].toString().split(' ').last}',
          if (m['shift_timezone'] != null) m['shift_timezone'],
          for (final (label, field) in const [
            ('Worked', 'worked_minutes'),
            ('Late', 'late_minutes'),
            ('Overtime', 'overtime_minutes'),
          ])
            '${context.tr(label)}: ${context.tr('{value} min', m[field])}',
        ].join(' · '),
      ),
      if (can('shifts:read'))
        'Shifts': GenericListScreen(
          loader: api.listShifts,
          emptyTitle: 'No shifts configured',
          titleOf: named,
          subtitleOf: (m) =>
              '${m['start_hm'] ?? m['start_time']} - ${m['end_hm'] ?? m['end_time']} · ${m['timezone']} · ${context.tr('Grace')}: ${context.tr('{value} min', m['grace_late_minutes'])}',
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
        context.tr('Ask HR to link your employee profile to this company.'),
        isError: true,
      );
      return false;
    }
    final types = await api.listLeaveTypes();
    final documents =
        api.session!.hasPermission('employees:read') &&
            types.any((t) => t['requires_attachment'] == true)
        ? await api.records('employees/$id/documents')
        : [];
    if (!context.mounted) return false;
    final choices = {
      for (final t in types)
        if (t['is_active'] != false) '${t['id']}': '${t['name'] ?? t['code']}',
    };
    if (choices.isEmpty) {
      showRukunoToast(
        context,
        context.tr('No leave types available. Please contact HR.'),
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
        if (types.any((t) => t['allow_half_day'] == true))
          const RecordField(
            'half_day_period',
            'Half day',
            optional: true,
            choices: {'morning': 'Morning', 'afternoon': 'Afternoon'},
          ),
        if (documents.isNotEmpty)
          RecordField(
            'attachment_key',
            'Supporting document',
            optional: true,
            choices: {
              for (final doc in documents)
                if (doc['storage_key'] != null)
                  doc['storage_key']: doc['title'],
            },
          )
        else
          const RecordField(
            'attachment_key',
            'Document key from HR',
            optional: true,
          ),
        const RecordField('reason', 'Reason', minLength: 3),
        const RecordField(
          'save_as_draft',
          'Save as draft',
          kind: FieldKind.flag,
        ),
      ],
      (data) => api.createLeaveApplication({
        ...data,
        'is_half_day': data.containsKey('half_day_period'),
        'employee_id': id,
      }),
      submit: 'Save',
    );
  }

  @override
  Widget build(BuildContext context) => ModuleTabs({
    (context.language == 'en'
        ? 'Applications'
        : 'Leave applications'): GenericListScreen(
      paged: (page) => api.records('leave/applications', page),
      emptyTitle: 'No leave applications',
      titleOf: (m) => dates(context, m),
      subtitleOf: (m) =>
          '${context.tr('{value} days', m['total_days'])} · ${m['reason'] ?? ''}',
      createLabel: 'Apply for leave',
      create: api.session!.hasPermission('leave:write') ? _apply : null,
      actions: (m) => {
        if (api.session!.hasPermission('leave:write') &&
            m['status'] == 'draft' &&
            (api.session!.companyCan('leave:write') ||
                m['employee_id'] == api.session!.employeeId))
          'Submit': () => api.submitLeaveApplication(m['id']),
        if (api.session!.hasPermission('leave:approve') &&
            m['status'] == 'submitted' &&
            m['workflow_instance_id'] == null &&
            m['employee_id'] != api.session!.employeeId)
          'Approve': () => api.approveLeaveApplication(m['id']),
        if (api.session!.hasPermission('leave:write') &&
            m['workflow_instance_id'] == null &&
            ['draft', 'submitted'].contains(m['status']) &&
            (api.session!.companyCan('leave:write') ||
                m['employee_id'] == api.session!.employeeId))
          'Cancel': () => api.cancelLeaveApplication(m['id']),
      },
    ),
    'Balances': GenericListScreen(
      loader: api.listLeaveBalances,
      emptyTitle: 'No leave balances',
      titleOf: (m) =>
          '${m['period_year']} · ${context.tr('{value} days available', m['available_days'])}',
      subtitleOf: (m) =>
          '${context.tr('Allocated')}: ${m['allocated_days']} · ${context.tr('Used')}: ${m['used_days']} · ${context.tr('Pending')}: ${m['pending_days']}',
    ),
    'Leave types': GenericListScreen(
      loader: api.listLeaveTypes,
      emptyTitle: 'No leave types',
      titleOf: named,
      subtitleOf: (m) =>
          '${m['is_paid'] == true ? context.tr('Paid') : context.tr('Unpaid')} · ${m['allow_half_day'] == true ? context.tr('Half days allowed') : context.tr('Full days only')}',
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
          '${context.tr(readable(m['entity_type'] ?? 'Request'))} · ${m['step_name'] ?? context.tr('Approval')}',
      subtitleOf: (m) => [
        if (m['requester_name'] != null) m['requester_name'],
        for (final key in ['request_start', 'request_end'])
          if ((m[key] ?? '') != '') context.displayDate(m[key]),
        for (final (label, local, instant) in const [
          ('Check In', 'check_in_local', 'requested_check_in_at'),
          ('Check Out', 'check_out_local', 'requested_check_out_at'),
        ])
          if ((m[local] ?? '') != '')
            '${context.tr(label)}: ${m[local]} ${m['shift_timezone']}'
          else if (m[instant] != null)
            '${context.tr(label)}: ${DateTime.parse(m[instant]).toUtc().toString().substring(0, 16)} UTC',
        if ((m['claim_amount'] ?? '') != '') 'IDR ${m['claim_amount']}',
        if ((m['request_reason'] ?? '') != '') m['request_reason'],
        if ((m['request_start'] ?? '') == '')
          '${context.tr('Request')} #${m['entity_id']}',
      ].join(' · '),
      forms: (m) => {
        'Delegate': () async {
          final rows = await api.records('approvals/delegates');
          if (!context.mounted) return false;
          final choices = <String, String>{
            for (final row in rows)
              if (row['id'] != m['requester_user_id'])
                row['id']: row['full_name'],
          };
          if (choices.isEmpty) {
            throw ApiException(400, 'DELEGATE', 'No other approvers available');
          }
          return showRecordForm(
            context,
            'Delegate',
            [
              RecordField('delegate_user_id', 'Approver', choices: choices),
              const RecordField('reason', 'Reason', minLength: 3),
            ],
            (data) => api.post("approvals/${m['id']}/delegate", data),
            submit: 'Delegate',
          );
        },
      },
      statusOf: (m) => m['decision'] ?? 'pending',
      actions: (m) => {
        'Reject': () => api.rejectTask(m['id']),
        'Approve': () => api.approveTask(m['id']),
      },
    ),
    if (api.session!.companyCan('workflow:read'))
      'Workflows': GenericListScreen(
        loader: api.listWorkflows,
        emptyTitle: 'No workflows configured',
        titleOf: named,
        subtitleOf: (m) => context.tr(readable(m['entity_type'] ?? '')),
        statusOf: active,
      ),
  });
}

class NotificationsScreen extends StatelessWidget {
  final RukunoApiClient api;
  const NotificationsScreen({super.key, required this.api});

  @override
  Widget build(BuildContext context) => GenericListScreen(
    paged: (page) => api.records('notifications', page),
    emptyTitle: 'No notifications',
    titleOf: (m) => m['title'] ?? context.tr('Notification'),
    subtitleOf: (m) => m['body'] ?? '',
    statusOf: (m) => m['read_at'] == null ? 'unread' : 'read',
    actions: (m) => {
      if (m['read_at'] == null)
        'Mark as read': () => api.markNotificationRead(m['id']),
    },
  );
}
