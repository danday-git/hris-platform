import 'package:intl/intl.dart';
import 'package:material_ui/material_ui.dart';

import '../language.dart';
import '../services/api_client.dart';
import '../widgets/record_form.dart';
import '../widgets/record_list.dart';
import '../widgets/rukuno_components.dart';

String _amount(BuildContext context, dynamic value) {
  final symbols = NumberFormat.decimalPattern(context.language).symbols;
  if (value == null) return context.tr('Unavailable');
  final parts = value.toString().split('.');
  final whole = parts.first.replaceAllMapped(
    RegExp(r'\d(?=(\d{3})+$)'),
    (m) => '${m[0]}${symbols.GROUP_SEP}',
  );
  return parts.length > 1 ? '$whole${symbols.DECIMAL_SEP}${parts.last}' : whole;
}

class PayrollScreen extends StatelessWidget {
  final RukunoApiClient api;
  const PayrollScreen({super.key, required this.api});

  @override
  Widget build(BuildContext context) {
    final can = api.session!.hasPermission;
    return ModuleTabs({
      if (api.session!.companyCan('payroll:read'))
        'Payroll runs': GenericListScreen(
          loader: api.listPayrollRuns,
          emptyTitle: 'No payroll runs yet',
          titleOf: (m) =>
              '${m['run_code']} · ${context.tr(readable(m['run_type']))}',
          subtitleOf: (m) =>
              '${context.tr('Net total')}: ${_amount(context, m['total_net'])}',
          actions: (m) => {
            if (can('payroll:write') &&
                ['draft', 'processing'].contains(m['status'])) ...{
              'Calculate': () => api.calculatePayrollRun(m['id']),
              if (m['status'] == 'processing')
                'Submit': () => api.submitPayrollRun(m['id']),
            },
            if (can('payroll:approve') && m['status'] == 'pending_approval')
              'Approve': () => api.approvePayrollRun(m['id']),
            if (can('payroll:finalize') && m['status'] == 'approved')
              'Finalize': () => api.finalizePayrollRun(m['id']),
          },
        ),
      'Salary slips': GenericListScreen(
        loader: api.listSalarySlips,
        emptyTitle: 'No salary slips',
        titleOf: (m) =>
            '${context.tr('Slip')} ${m['slip_number']} · ${m['currency']}',
        subtitleOf: (m) =>
            '${context.tr('Net')}: ${_amount(context, m['net_pay'])} · ${context.tr('Gross')}: ${_amount(context, m['gross_pay'])} · PPh 21: ${_amount(context, m['pph21_tax'])}',
      ),
      if (api.session!.companyCan('payroll:read'))
        'Periods': GenericListScreen(
          loader: api.listPayrollPeriods,
          emptyTitle: 'No payroll periods',
          titleOf: named,
          subtitleOf: (m) =>
              '${dates(context, m)} · ${context.tr('Pay date')}: ${context.displayDate(m['pay_date'])}',
          createLabel: 'New period',
          create: !can('payroll:write')
              ? null
              : (ctx) => showRecordForm(ctx, 'New payroll period', const [
                  codeField,
                  nameField,
                  ...dateRange,
                  RecordField('pay_date', 'Pay date', kind: FieldKind.date),
                ], api.createPayrollPeriod),
        ),
    });
  }
}

class RecruitmentScreen extends StatelessWidget {
  final RukunoApiClient api;
  const RecruitmentScreen({super.key, required this.api});

  @override
  Widget build(BuildContext context) => ModuleTabs({
    'Job openings': GenericListScreen(
      loader: api.listJobOpenings,
      emptyTitle: 'No job openings',
      titleOf: (m) => m['title'],
      subtitleOf: (m) => [
        '${context.tr('Headcount')}: ${m['headcount']}',
        m['description'],
      ].nonNulls.join(' · '),
    ),
    'Applicants': GenericListScreen(
      loader: api.listJobApplicants,
      emptyTitle: 'No applicants yet',
      titleOf: (m) => m['candidate_name'],
      subtitleOf: (m) => m['candidate_email'] ?? '',
      statusOf: (m) => m['stage'],
    ),
  });
}

class PerformanceScreen extends StatelessWidget {
  final RukunoApiClient api;
  const PerformanceScreen({super.key, required this.api});

  @override
  Widget build(BuildContext context) => GenericListScreen(
    loader: api.listPerformanceCycles,
    emptyTitle: 'No performance cycles',
    titleOf: named,
    subtitleOf: (m) => dates(context, m),
    createLabel: 'New cycle',
    create: !api.session!.hasPermission('performance:write')
        ? null
        : (ctx) => showRecordForm(
            ctx,
            'New performance cycle',
            const [codeField, nameField, ...dateRange],
            (data) => api.createPerformanceCycle({
              'Code': data['code'],
              'Name': data['name'],
              'StartDate': data['start_date'],
              'EndDate': data['end_date'],
            }),
          ),
  );
}

class ExpenseScreen extends StatelessWidget {
  final RukunoApiClient api;
  const ExpenseScreen({super.key, required this.api});

  @override
  Widget build(BuildContext context) {
    final can = api.session!.hasPermission;
    return GenericListScreen(
      loader: api.listExpenseClaims,
      emptyTitle: 'No expense claims',
      titleOf: (m) => '${m['claim_number']} · ${m['title']}',
      subtitleOf: (m) =>
          '${context.tr('Claimed')}: ${m['currency']} ${_amount(context, m['total_claimed_amount'])}',
      actions: (m) => {
        if (can('expense:write') && m['status'] == 'draft')
          'Submit': () => api.submitExpenseClaim(m['id']),
        if (can('expense:approve') && m['status'] == 'submitted')
          'Approve': () => api.approveExpenseClaim(m['id']),
        if (can('expense:approve') && m['status'] == 'approved')
          'Reimburse': () => api.reimburseExpenseClaim(m['id']),
      },
    );
  }
}

class DocumentsScreen extends StatelessWidget {
  final RukunoApiClient api;
  const DocumentsScreen({super.key, required this.api});

  @override
  Widget build(BuildContext context) => ModuleTabs({
    'Categories': GenericListScreen(
      loader: api.listDocumentCategories,
      emptyTitle: 'No document categories',
      titleOf: named,
      subtitleOf: (m) =>
          '${context.tr(readable(m['access_policy']))} · ${context.tr('Reminder: {value} days before expiry', m['reminder_days_before'])}',
      createLabel: 'New category',
      create: !api.session!.hasPermission('documents:write')
          ? null
          : (ctx) => showRecordForm(ctx, 'New document category', const [
              codeField,
              nameField,
              RecordField(
                'access_policy',
                'Access policy',
                choices: {
                  'hr_only': 'HR only',
                  'manager_and_hr': 'Manager and HR',
                  'employee_self': 'Employee self-service',
                },
              ),
              RecordField(
                'reminder_days_before',
                'Reminder (days before expiry)',
                kind: FieldKind.minutes,
                initial: '30',
              ),
            ], api.createDocumentCategory),
    ),
    'Expiring documents': GenericListScreen(
      loader: api.listExpiringDocuments,
      emptyTitle: 'No documents expiring within 90 days',
      titleOf: (m) =>
          m['title'] ?? m['document_type'] ?? context.tr('Document'),
      subtitleOf: (m) =>
          '${context.tr('Expires')}: ${context.displayDate(m['expires_at'])}',
      statusOf: (_) => 'expiring',
    ),
  });
}

class TrainingScreen extends StatelessWidget {
  final RukunoApiClient api;
  const TrainingScreen({super.key, required this.api});

  @override
  Widget build(BuildContext context) => GenericListScreen(
    loader: api.listTrainingPrograms,
    emptyTitle: 'No training programs',
    titleOf: (m) => '${m['title']} (${m['code']})',
    subtitleOf: (m) => [
      m['provider'],
      context.tr('{value} hours', m['duration_hours']),
    ].nonNulls.join(' · '),
    statusOf: active,
    createLabel: 'New program',
    create: !api.session!.hasPermission('training:write')
        ? null
        : (ctx) => showRecordForm(
            ctx,
            'New training program',
            const [
              codeField,
              RecordField('title', 'Program title'),
              RecordField('provider', 'Provider', optional: true),
              RecordField(
                'duration_hours',
                'Duration (hours)',
                kind: FieldKind.hours,
              ),
            ],
            (data) => api.createTrainingProgram({
              ...data,
              'category': 'professional',
              'is_mandatory': false,
            }),
          ),
  );
}
