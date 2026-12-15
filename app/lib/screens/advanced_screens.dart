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

RecordField _choice(String key, String label, List<String> values) =>
    RecordField(
      key,
      label,
      choices: {for (final value in values) value: readable(value)},
    );
RecordField _number(String key, String label, {bool optional = false}) =>
    RecordField(key, label, kind: FieldKind.decimal, optional: optional);
RecordField _employee(RukunoApiClient api) =>
    RecordField('employee_id', 'Employee', employees: api.listEmployees);
RecordField _lookup(String key, String label, List<dynamic> records) {
  final items = <String, String>{
    for (final row in records)
      if (row['is_active'] != false) row['id']: named(row),
  };
  if (items.isEmpty) {
    throw ApiException(400, 'EMPTY', 'No options available: $label');
  }
  return RecordField(key, label, choices: items);
}

const _schedule = [
  RecordField('start_at', 'Start time', kind: FieldKind.timestamp),
  RecordField('end_at', 'End time', kind: FieldKind.timestamp),
];
const _effective = RecordField(
  'effective_from',
  'Effective from',
  kind: FieldKind.date,
);
const _regulation = RecordField('regulation_ref', 'Regulation reference');

class PayrollScreen extends StatelessWidget {
  final RukunoApiClient api;
  const PayrollScreen({super.key, required this.api});

  Future<bool> _run(BuildContext ctx) async {
    final periods = await api.listPayrollPeriods();
    if (!ctx.mounted) return false;
    return showRecordForm(ctx, 'New payroll run', [
      _lookup('payroll_period_id', 'Period', periods),
      const RecordField('run_code', 'Run code', minLength: 2),
      _choice('run_type', 'Type', [
        'regular',
        'thr',
        'off_cycle',
        'final_settlement',
      ]),
      const RecordField('include_thr', 'Include THR', kind: FieldKind.flag),
    ], api.createPayrollRun);
  }

  Future<bool> _structure(BuildContext ctx) async {
    final components = await api.records('payroll/components');
    if (!ctx.mounted) return false;
    return showRecordForm(
      ctx,
      'New salary structure',
      [
        codeField,
        nameField,
        for (final c in components)
          _number(c['id'], "${named(c)} · IDR", optional: true),
      ],
      (data) => api.post('payroll/structures', {
        'code': data['code'],
        'name': data['name'],
        'components': [
          for (final c in components)
            if (data.containsKey(c['id']))
              {
                'salary_component_id': c['id'],
                'amount': data[c['id']],
                'calculation_type': 'fixed',
              },
        ],
      }),
    );
  }

  Future<bool> _assignment(BuildContext ctx) async {
    final structures = await api.records('payroll/structures');
    if (!ctx.mounted) return false;
    return showRecordForm(ctx, 'New assignment', [
      _employee(api),
      _lookup('salary_structure_id', 'Salary structure', structures),
      _number('base_salary', 'Base salary (IDR)'),
      _choice('tax_method', 'Tax method', ['gross', 'gross_up', 'net']),
      _effective,
      const RecordField(
        'effective_to',
        'Effective to',
        kind: FieldKind.date,
        optional: true,
      ),
    ], (data) => api.post('payroll/assignments', data));
  }

  Future<bool> _adjustment(BuildContext ctx) async {
    final periods = await api.listPayrollPeriods();
    final components = await api.records('payroll/components');
    if (!ctx.mounted) return false;
    return showRecordForm(ctx, 'New adjustment', [
      _employee(api),
      _lookup('payroll_period_id', 'Period', periods),
      _lookup('salary_component_id', 'Component', components),
      _choice('adjustment_type', 'Type', [
        'bonus',
        'retro_pay',
        'reimbursement',
        'deduction',
        'correction',
      ]),
      _number('amount', 'Amount (IDR)'),
      const RecordField('reason', 'Reason', minLength: 3),
    ], (data) => api.post('payroll/adjustments', data));
  }

  @override
  Widget build(BuildContext context) {
    final can = api.session!.companyCan;
    final write = can('payroll:write');
    return ModuleTabs({
      if (api.session!.companyCan('payroll:read'))
        'Payroll runs': GenericListScreen(
          loader: api.listPayrollRuns,
          createLabel: 'New payroll run',
          create: write ? _run : null,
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
        paged: (page) => api.records('payroll/slips', page),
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
      if (can('payroll:read')) ...{
        'Components': GenericListScreen(
          loader: () => api.records('payroll/components'),
          emptyTitle: 'No components',
          titleOf: named,
          subtitleOf: (m) => readable(m['component_type']),
          createLabel: 'New component',
          create: !write
              ? null
              : (ctx) => showRecordForm(ctx, 'New component', [
                  codeField,
                  nameField,
                  _choice('component_type', 'Type', [
                    'earning',
                    'deduction',
                    'employer_contribution',
                  ]),
                  const RecordField(
                    'is_taxable',
                    'Taxable',
                    kind: FieldKind.flag,
                  ),
                  const RecordField(
                    'is_fixed_for_thr',
                    'THR base',
                    kind: FieldKind.flag,
                  ),
                  const RecordField(
                    'is_bpjs_base',
                    'BPJS base',
                    kind: FieldKind.flag,
                  ),
                ], (data) => api.post('payroll/components', data)),
        ),
        'Salary structures': GenericListScreen(
          loader: () => api.records('payroll/structures'),
          emptyTitle: 'No salary structures',
          titleOf: named,
          subtitleOf: (_) => 'IDR',
          createLabel: 'New salary structure',
          create: write ? _structure : null,
        ),
        'Assignments': GenericListScreen(
          paged: (p) => api.records('payroll/assignments', p),
          emptyTitle: 'No assignments',
          titleOf: (m) =>
              "${m['employee_number']} · ${m['first_name']} · ${m['name']}",
          subtitleOf: (m) =>
              "${context.displayDate(m['effective_from'])} · IDR ${_amount(context, m['base_salary'])}",
          createLabel: 'New assignment',
          create: write ? _assignment : null,
        ),
        'PPh 21 TER': GenericListScreen(
          paged: (p) => api.records('payroll/tax-configs', p),
          emptyTitle: 'No tax rules',
          titleOf: (m) => "TER ${m['ter_category']} · ${m['rate_percent']}%",
          subtitleOf: (m) =>
              "${context.displayDate(m['effective_from'])} · ${_amount(context, m['min_income'])} - ${m['max_income'] == null ? '∞' : _amount(context, m['max_income'])}",
          createLabel: 'New tax rule',
          create: !write
              ? null
              : (ctx) => showRecordForm(
                  ctx,
                  'PPh 21 TER',
                  [
                    _choice('ter_category', 'TER', ['A', 'B', 'C']),
                    _number('min_income', 'Minimum income'),
                    _number('max_income', 'Maximum income', optional: true),
                    _number('rate_percent', 'Rate (%)'),
                    _effective,
                    _regulation,
                  ],
                  (data) => api.post('payroll/tax-configs', {
                    ...data,
                    'scheme': 'pph21_ter',
                  }),
                ),
        ),
        'BPJS': GenericListScreen(
          paged: (p) => api.records('payroll/bpjs-configs', p),
          emptyTitle: 'No BPJS rules',
          titleOf: (m) =>
              "${m['program_code']} · ${context.displayDate(m['effective_from'])}",
          subtitleOf: (m) =>
              "${context.tr('Employee')}: ${m['employee_rate_percent']}% · ${context.tr('Employer')}: ${m['employer_rate_percent']}%",
          createLabel: 'New BPJS rule',
          create: !write
              ? null
              : (ctx) => showRecordForm(ctx, 'BPJS', [
                  _choice('program_code', 'Program', [
                    'bpjs_kes',
                    'jht',
                    'jp',
                    'jkm',
                    'jkk_very_low',
                    'jkk_low',
                    'jkk_medium',
                    'jkk_high',
                    'jkk_very_high',
                  ]),
                  _number('employer_rate_percent', 'Employer (%)'),
                  _number('employee_rate_percent', 'Employee (%)'),
                  _number('wage_cap_amount', 'Wage cap (IDR)', optional: true),
                  _effective,
                  _regulation,
                ], (data) => api.post('payroll/bpjs-configs', data)),
        ),
        'Adjustments': GenericListScreen(
          paged: (p) => api.records('payroll/adjustments', p),
          emptyTitle: 'No adjustments',
          titleOf: (m) =>
              "${m['employee_number']} · ${m['first_name']} · ${m['code']}",
          subtitleOf: (m) =>
              "${readable(m['adjustment_type'])} · IDR ${_amount(context, m['amount'])}",
          createLabel: 'New adjustment',
          create: write ? _adjustment : null,
        ),
      },
    });
  }
}

class RecruitmentScreen extends StatelessWidget {
  final RukunoApiClient api;
  const RecruitmentScreen({super.key, required this.api});
  bool get write => api.session!.companyCan('recruitment:write');

  Future<bool> _position(BuildContext ctx, [Item? applicant]) async {
    final departments = await api.listDepartments();
    final designations = await api.listDesignations();
    if (!ctx.mounted) return false;
    final prefix = applicant == null ? '' : 'offered_';
    return showRecordForm(
      ctx,
      applicant == null ? 'New opening' : 'New offer',
      [
        _lookup('${prefix}department_id', 'Department', departments),
        _lookup('${prefix}designation_id', 'Designation', designations),
        if (applicant == null) ...const [
          RecordField('title', 'Title'),
          RecordField(
            'headcount',
            'Headcount',
            kind: FieldKind.minutes,
            initial: '1',
          ),
          RecordField('description', 'Description', optional: true),
        ] else ...[
          const RecordField('offer_number', 'Offer number'),
          _number('offered_base_salary', 'Base salary (IDR)'),
          const RecordField(
            'proposed_join_date',
            'Join date',
            kind: FieldKind.date,
          ),
        ],
      ],
      (data) => applicant == null
          ? api.createJobOpening(data)
          : api.post('recruitment/offers', {
              ...data,
              'job_applicant_id': applicant['id'],
            }),
    );
  }

  @override
  Widget build(BuildContext context) => ModuleTabs({
    'Job openings': GenericListScreen(
      paged: (p) => api.records('recruitment/openings', p),
      createLabel: 'New opening',
      create: write ? _position : null,
      forms: (m) => {
        if (write && m['status'] == 'open')
          'New applicant': () => showRecordForm(
            context,
            'New applicant',
            const [
              RecordField('full_name', 'Full name'),
              RecordField('email', 'Email', kind: FieldKind.email),
            ],
            (data) => api.post('recruitment/applicants', {
              ...data,
              'job_opening_id': m['id'],
            }),
          ),
      },
      emptyTitle: 'No job openings',
      titleOf: (m) => m['title'],
      subtitleOf: (m) => [
        '${context.tr('Headcount')}: ${m['headcount']}',
        m['description'],
      ].nonNulls.join(' · '),
    ),
    'Applicants': GenericListScreen(
      paged: (p) => api.records('recruitment/applicants', p),
      emptyTitle: 'No applicants yet',
      titleOf: (m) => m['candidate_name'],
      subtitleOf: (m) => m['candidate_email'] ?? '',
      statusOf: (m) => m['stage'],
      forms: (m) => {
        if (write &&
            !['hired', 'withdrawn', 'rejected'].contains(m['stage'])) ...{
          'Change stage': () => showRecordForm(
            context,
            'Change stage',
            [
              _choice('stage', 'Stage', [
                'screening',
                'interview',
                'technical',
                'offer',
                'rejected',
                'withdrawn',
              ]),
            ],
            (data) => api.post("recruitment/applicants/${m['id']}/stage", data),
            submit: 'Save',
          ),
          'Schedule interview': () => showRecordForm(
            context,
            'Schedule interview',
            [
              const RecordField(
                'round_number',
                'Round',
                initial: '1',
                kind: FieldKind.minutes,
              ),
              _choice('interview_type', 'Type', [
                'hr_screen',
                'technical',
                'panel',
                'cultural',
                'final',
              ]),
              ..._schedule,
              const RecordField('location_or_link', 'Location or link'),
            ],
            (data) => api.post('recruitment/interviews', {
              'job_applicant_id': m['id'],
              'scheduled_start_at': data.remove('start_at'),
              'scheduled_end_at': data.remove('end_at'),
              ...data,
            }),
          ),
          'New offer': () => _position(context, m),
        },
      },
    ),
    'Offers': GenericListScreen(
      paged: (p) => api.records('recruitment/offers', p),
      emptyTitle: 'No offers',
      titleOf: (m) => "${m['offer_number']} · ${m['full_name']}",
      subtitleOf: (m) => context.displayDate(m['proposed_join_date']),
      forms: (m) => {
        if (write &&
            m['converted_employee_id'] == null &&
            ['sent', 'accepted'].contains(m['status']))
          'Accept and hire': () => showRecordForm(
            context,
            'Accept and hire',
            const [
              RecordField('employee_number', 'Employee number', minLength: 2),
            ],
            (data) => api.post("recruitment/offers/${m['id']}/convert", data),
            submit: 'Accept and hire',
          ),
      },
    ),
  });
}

class PerformanceScreen extends StatelessWidget {
  final RukunoApiClient api;
  const PerformanceScreen({super.key, required this.api});

  @override
  Widget build(BuildContext context) {
    final write = api.session!.companyCan('performance:write');
    return ModuleTabs({
      'Cycles': GenericListScreen(
        paged: (p) => api.records('performance/cycles', p),
        emptyTitle: 'No performance cycles',
        titleOf: named,
        subtitleOf: (m) => dates(context, m),
        createLabel: 'New cycle',
        forms: (m) => {
          if (write && m['status'] != 'closed') ...{
            'New goal': () => showRecordForm(
              context,
              'New goal',
              [
                _employee(api),
                const RecordField('title', 'Title'),
                _number('weight_percent', 'Weight (%)'),
                const RecordField('target_value', 'Target'),
              ],
              (data) => api.post('performance/goals', {
                ...data,
                'performance_cycle_id': m['id'],
              }),
            ),
            'New review': () => showRecordForm(
              context,
              'New review',
              [
                _employee(api),
                RecordField(
                  'reviewer_employee_id',
                  'Reviewer',
                  employees: api.listEmployees,
                ),
              ],
              (data) => api.post('performance/reviews', {
                ...data,
                'performance_cycle_id': m['id'],
              }),
            ),
          },
        },
        create: !write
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
      ),
      'Reviews': GenericListScreen(
        paged: (p) => api.records('performance/reviews', p),
        emptyTitle: 'No reviews',
        titleOf: (m) => "${m['employee_number']} · ${m['first_name']}",
        subtitleOf: (m) => [m['name'], m['final_score']].nonNulls.join(' · '),
        forms: (m) => {
          if (write && m['status'] != 'completed')
            'Complete': () => showRecordForm(
              context,
              'Complete',
              [
                _number('final_score', 'Final score'),
                const RecordField('summary', 'Summary'),
              ],
              (data) =>
                  api.post("performance/reviews/${m['id']}/complete", data),
              submit: 'Complete',
            ),
        },
      ),
    });
  }
}

class ExpenseScreen extends StatelessWidget {
  final RukunoApiClient api;
  const ExpenseScreen({super.key, required this.api});

  Future<bool> _claim(BuildContext ctx) async {
    final id = api.session!.employeeId;
    final categories = await api.listExpenseCategories();
    if (!ctx.mounted) return false;
    return showRecordForm(
      ctx,
      'New claim',
      [
        if (id == null) _employee(api),
        const RecordField('claim_number', 'Claim number'),
        const RecordField('title', 'Title'),
        _lookup('expense_category_id', 'Category', categories),
        const RecordField('expense_date', 'Expense date', kind: FieldKind.date),
        const RecordField('merchant_name', 'Merchant'),
        const RecordField('description', 'Description', optional: true),
        _number('claimed_amount', 'Amount (IDR)'),
      ],
      (data) => api.createExpenseClaim({
        'employee_id': id ?? data.remove('employee_id'),
        'claim_number': data.remove('claim_number'),
        'title': data.remove('title'),
        'items': [data],
      }),
    );
  }

  @override
  Widget build(BuildContext context) {
    final can = api.session!.hasPermission;
    return ModuleTabs({
      'Claims': GenericListScreen(
        paged: (p) => api.records('expenses/claims', p),
        createLabel: 'New claim',
        create:
            can('expense:write') &&
                (api.session!.employeeId != null ||
                    api.session!.companyCan('expense:write'))
            ? _claim
            : null,
        emptyTitle: 'No expense claims',
        titleOf: (m) => '${m['claim_number']} · ${m['title']}',
        subtitleOf: (m) =>
            '${context.tr('Claimed')}: ${m['currency']} ${_amount(context, m['total_claimed_amount'])}',
        actions: (m) => {
          if (can('expense:write') && m['status'] == 'draft')
            'Submit': () => api.submitExpenseClaim(m['id']),
          if (can('expense:approve') &&
              m['status'] == 'submitted' &&
              m['workflow_instance_id'] == null &&
              m['employee_id'] != api.session!.employeeId)
            'Approve': () => api.approveExpenseClaim(m['id']),
        },
        forms: (m) => {
          if (can('expense:approve') && m['status'] == 'approved')
            'Reimburse': () => showRecordForm(
              context,
              'Reimburse',
              [
                _choice('payment_method', 'Payment method', [
                  'bank_transfer',
                  'payroll',
                  'cash',
                ]),
                const RecordField('payment_reference', 'Payment reference'),
              ],
              (data) => api.post("expenses/claims/${m['id']}/reimburse", data),
              submit: 'Reimburse',
            ),
        },
      ),
      if (api.session!.companyCan('expense:write'))
        'Categories': GenericListScreen(
          loader: api.listExpenseCategories,
          emptyTitle: 'No categories',
          titleOf: named,
          subtitleOf: (m) => m['max_amount_limit'] == null
              ? ''
              : "IDR ${_amount(context, m['max_amount_limit'])}",
          createLabel: 'New category',
          create: (ctx) => showRecordForm(ctx, 'New category', [
            codeField,
            nameField,
            _number('max_amount_limit', 'Limit (IDR)', optional: true),
          ], (data) => api.post('expenses/categories', data)),
        ),
    });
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
  Widget build(BuildContext context) {
    final write = api.session!.companyCan('training:write');
    return ModuleTabs({
      'Programs': GenericListScreen(
        paged: (p) => api.records('training/programs', p),
        emptyTitle: 'No training programs',
        titleOf: (m) => '${m['title']} (${m['code']})',
        subtitleOf: (m) => [
          m['provider'],
          context.tr('{value} hours', m['duration_hours']),
        ].nonNulls.join(' · '),
        statusOf: active,
        createLabel: 'New program',
        forms: (m) => {
          if (write && m['is_active'] != false)
            'New session': () => showRecordForm(
              context,
              'New session',
              const [
                RecordField('session_code', 'Session code'),
                RecordField('instructor', 'Instructor'),
                RecordField('location', 'Location'),
                ..._schedule,
                RecordField(
                  'capacity',
                  'Capacity',
                  kind: FieldKind.minutes,
                  initial: '30',
                ),
              ],
              (data) => api.post('training/sessions', {
                ...data,
                'training_program_id': m['id'],
              }),
            ),
        },
        create: !write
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
      ),
      'Sessions': GenericListScreen(
        paged: (p) => api.records('training/sessions', p),
        emptyTitle: 'No sessions',
        titleOf: (m) => "${m['session_code']} · ${m['title']}",
        subtitleOf: (m) =>
            DateTime.parse(m['start_at']).toLocal().toString().substring(0, 16),
        forms: (m) => {
          if (write && ['scheduled', 'in_progress'].contains(m['status']))
            'Enroll': () => showRecordForm(
              context,
              'Enroll',
              [_employee(api)],
              (data) => api.post('training/enrollments', {
                ...data,
                'training_session_id': m['id'],
              }),
              submit: 'Enroll',
            ),
        },
      ),
      'Enrollments': GenericListScreen(
        paged: (p) => api.records('training/enrollments', p),
        emptyTitle: 'No enrollments',
        titleOf: (m) => "${m['employee_number']} · ${m['first_name']}",
        subtitleOf: (m) => [m['session_code'], m['score']].nonNulls.join(' · '),
        forms: (m) => {
          if (write && ['enrolled', 'attended'].contains(m['status']))
            'Complete': () => showRecordForm(
              context,
              'Complete',
              [_number('score', 'Final score', optional: true)],
              (data) => api.post("training/enrollments/${m['id']}/complete", {
                ...data,
                'status': 'completed',
              }),
              submit: 'Complete',
            ),
        },
      ),
    });
  }
}
