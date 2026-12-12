import 'package:flutter/material.dart';
import '../services/api_client.dart';
import '../widgets/rukuno_components.dart';
import 'module_screens.dart';

class PayrollScreen extends StatefulWidget {
  final RukunoApiClient api;
  const PayrollScreen({super.key, required this.api});

  @override
  State<PayrollScreen> createState() => _PayrollScreenState();
}

class _PayrollScreenState extends State<PayrollScreen> {
  int _tick = 0;
  void _reload() => setState(() => _tick++);

  Future<void> _createPeriodDialog() async {
    final codeCtrl = TextEditingController(text: '2026-12');
    final nameCtrl = TextEditingController(text: 'December 2026');
    final startCtrl = TextEditingController(text: '2026-12-01');
    final endCtrl = TextEditingController(text: '2026-12-31');
    final payCtrl = TextEditingController(text: '2026-12-28');
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('New Payroll Period'),
        content: SizedBox(
          width: 380,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              TextField(controller: codeCtrl, decoration: const InputDecoration(labelText: 'Code (e.g. 2026-12)')),
              const SizedBox(height: 10),
              TextField(controller: nameCtrl, decoration: const InputDecoration(labelText: 'Name')),
              const SizedBox(height: 10),
              TextField(controller: startCtrl, decoration: const InputDecoration(labelText: 'Start Date (YYYY-MM-DD)')),
              const SizedBox(height: 10),
              TextField(controller: endCtrl, decoration: const InputDecoration(labelText: 'End Date (YYYY-MM-DD)')),
              const SizedBox(height: 10),
              TextField(controller: payCtrl, decoration: const InputDecoration(labelText: 'Pay Date (YYYY-MM-DD)')),
            ],
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Create')),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await widget.api.createPayrollPeriod({
        'code': codeCtrl.text.trim(),
        'name': nameCtrl.text.trim(),
        'start_date': startCtrl.text.trim(),
        'end_date': endCtrl.text.trim(),
        'pay_date': payCtrl.text.trim(),
      });
      if (mounted) {
        showRukunoToast(context, 'Payroll period created');
        _reload();
      }
    } catch (e) {
      if (mounted) showRukunoToast(context, e.toString(), isError: true);
    }
  }

  Future<void> _runAction(String id, String action) async {
    try {
      if (action == 'calculate') await widget.api.calculatePayrollRun(id);
      if (action == 'submit') await widget.api.submitPayrollRun(id);
      if (action == 'approve') await widget.api.approvePayrollRun(id);
      if (action == 'finalize') await widget.api.finalizePayrollRun(id);
      if (mounted) {
        showRukunoToast(context, 'Payroll run $action completed');
        _reload();
      }
    } catch (e) {
      if (mounted) showRukunoToast(context, e.toString(), isError: true);
    }
  }

  @override
  Widget build(BuildContext context) {
    return DefaultTabController(
      length: 3,
      child: Column(
        children: [
          const TabBar(tabs: [Tab(text: 'Payroll Runs'), Tab(text: 'Salary Slips'), Tab(text: 'Periods')]),
          Expanded(
            child: TabBarView(
              children: [
                FutureBuilder<List<dynamic>>(
                  key: ValueKey('prun-$_tick'),
                  future: widget.api.listPayrollRuns(),
                  builder: (ctx, snap) {
                    if (snap.connectionState == ConnectionState.waiting) return const RukunoLoadingState();
                    if (snap.hasError) return RukunoErrorState(message: snap.error.toString(), onRetry: _reload);
                    final rows = snap.data ?? [];
                    if (rows.isEmpty) return const RukunoEmptyState(title: 'No payroll runs yet');
                    return ListView.separated(
                      padding: const EdgeInsets.all(20),
                      itemCount: rows.length,
                      separatorBuilder: (_, _) => const SizedBox(height: 8),
                      itemBuilder: (_, i) {
                        final r = rows[i] as Map<String, dynamic>;
                        final id = (r['id'] ?? '').toString();
                        final status = (r['status'] ?? 'draft').toString();
                        return Card(
                          child: ListTile(
                            title: Text('${r['run_code'] ?? id} (${r['run_type'] ?? 'regular'})'),
                            subtitle: Text('Net Total: ${r['total_net_pay'] ?? 0} | Employees: ${r['employee_count'] ?? 0}'),
                            trailing: Wrap(
                              spacing: 6,
                              crossAxisAlignment: WrapCrossAlignment.center,
                              children: [
                                RukunoStatusBadge(status: status),
                                if (status == 'draft' || status == 'calculated')
                                  OutlinedButton(onPressed: () => _runAction(id, 'calculate'), child: const Text('Calculate')),
                                if (status == 'calculated')
                                  FilledButton(onPressed: () => _runAction(id, 'submit'), child: const Text('Submit')),
                                if (status == 'submitted')
                                  FilledButton(onPressed: () => _runAction(id, 'approve'), child: const Text('Approve')),
                                if (status == 'approved')
                                  FilledButton(onPressed: () => _runAction(id, 'finalize'), child: const Text('Finalize')),
                              ],
                            ),
                          ),
                        );
                      },
                    );
                  },
                ),
                GenericListScreen(
                  key: ValueKey('pslip-$_tick'),
                  loader: widget.api.listSalarySlips,
                  emptyTitle: 'No salary slips',
                  titleOf: (m) => 'Slip ${m['slip_number'] ?? m['id'] ?? ''}',
                  subtitleOf: (m) => 'Net: ${m['net_pay'] ?? 0} | Gross: ${m['gross_pay'] ?? 0} | PPh21: ${m['pph21_amount'] ?? 0}',
                  statusOf: (m) => (m['status'] ?? 'draft').toString(),
                ),
                GenericListScreen(
                  key: ValueKey('pper-$_tick'),
                  loader: widget.api.listPayrollPeriods,
                  emptyTitle: 'No payroll periods',
                  titleOf: (m) => '${m['name'] ?? ''} (${m['code'] ?? ''})',
                  subtitleOf: (m) => '${m['start_date'] ?? ''} to ${m['end_date'] ?? ''} | Pay: ${m['pay_date'] ?? ''}',
                  statusOf: (m) => (m['status'] ?? 'open').toString(),
                  headerAction: FilledButton.icon(
                    onPressed: _createPeriodDialog,
                    icon: const Icon(Icons.add, size: 18),
                    label: const Text('New Period'),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class RecruitmentScreen extends StatelessWidget {
  final RukunoApiClient api;
  const RecruitmentScreen({super.key, required this.api});

  @override
  Widget build(BuildContext context) {
    return DefaultTabController(
      length: 2,
      child: Column(
        children: [
          const TabBar(tabs: [Tab(text: 'Job Openings'), Tab(text: 'Applicants')]),
          Expanded(
            child: TabBarView(
              children: [
                GenericListScreen(
                  loader: api.listJobOpenings,
                  emptyTitle: 'No job openings',
                  titleOf: (m) => (m['title'] ?? 'Opening').toString(),
                  subtitleOf: (m) => 'Headcount: ${m['headcount'] ?? 1} | ${m['description'] ?? ''}',
                  statusOf: (m) => (m['status'] ?? 'open').toString(),
                ),
                GenericListScreen(
                  loader: api.listJobApplicants,
                  emptyTitle: 'No applicants yet',
                  titleOf: (m) => '${m['full_name'] ?? m['candidate_name'] ?? 'Applicant'}',
                  subtitleOf: (m) => 'Stage: ${m['current_stage'] ?? 'applied'} | Email: ${m['email'] ?? '-'}',
                  statusOf: (m) => (m['status'] ?? 'active').toString(),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class PerformanceScreen extends StatefulWidget {
  final RukunoApiClient api;
  const PerformanceScreen({super.key, required this.api});

  @override
  State<PerformanceScreen> createState() => _PerformanceScreenState();
}

class _PerformanceScreenState extends State<PerformanceScreen> {
  int _tick = 0;
  void _reload() => setState(() => _tick++);

  Future<void> _createCycleDialog() async {
    final codeCtrl = TextEditingController(text: '2026-Q4');
    final nameCtrl = TextEditingController(text: 'Q4 2026 Performance Review');
    final startCtrl = TextEditingController(text: '2026-10-01');
    final endCtrl = TextEditingController(text: '2026-12-31');
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('New Performance Cycle'),
        content: SizedBox(
          width: 380,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              TextField(controller: codeCtrl, decoration: const InputDecoration(labelText: 'Code')),
              const SizedBox(height: 10),
              TextField(controller: nameCtrl, decoration: const InputDecoration(labelText: 'Cycle Name')),
              const SizedBox(height: 10),
              TextField(controller: startCtrl, decoration: const InputDecoration(labelText: 'Start Date (YYYY-MM-DD)')),
              const SizedBox(height: 10),
              TextField(controller: endCtrl, decoration: const InputDecoration(labelText: 'End Date (YYYY-MM-DD)')),
            ],
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Create')),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await widget.api.createPerformanceCycle({
        'Code': codeCtrl.text.trim(),
        'Name': nameCtrl.text.trim(),
        'StartDate': startCtrl.text.trim(),
        'EndDate': endCtrl.text.trim(),
      });
      if (mounted) {
        showRukunoToast(context, 'Performance cycle created');
        _reload();
      }
    } catch (e) {
      if (mounted) showRukunoToast(context, e.toString(), isError: true);
    }
  }

  @override
  Widget build(BuildContext context) {
    return GenericListScreen(
      key: ValueKey('perf-$_tick'),
      loader: widget.api.listPerformanceCycles,
      emptyTitle: 'No performance cycles',
      titleOf: (m) => '${m['name'] ?? ''} (${m['code'] ?? ''})',
      subtitleOf: (m) => '${m['start_date'] ?? ''} to ${m['end_date'] ?? ''}',
      statusOf: (m) => (m['status'] ?? 'active').toString(),
      headerAction: FilledButton.icon(
        onPressed: _createCycleDialog,
        icon: const Icon(Icons.add, size: 18),
        label: const Text('New Cycle'),
      ),
    );
  }
}

class ExpenseScreen extends StatefulWidget {
  final RukunoApiClient api;
  const ExpenseScreen({super.key, required this.api});

  @override
  State<ExpenseScreen> createState() => _ExpenseScreenState();
}

class _ExpenseScreenState extends State<ExpenseScreen> {
  int _tick = 0;
  void _reload() => setState(() => _tick++);

  Future<void> _act(String id, String action) async {
    try {
      if (action == 'submit') await widget.api.submitExpenseClaim(id);
      if (action == 'approve') await widget.api.approveExpenseClaim(id);
      if (action == 'reimburse') await widget.api.reimburseExpenseClaim(id);
      if (mounted) {
        showRukunoToast(context, 'Expense claim ${action}d');
        _reload();
      }
    } catch (e) {
      if (mounted) showRukunoToast(context, e.toString(), isError: true);
    }
  }

  @override
  Widget build(BuildContext context) {
    return FutureBuilder<List<dynamic>>(
      key: ValueKey('exp-$_tick'),
      future: widget.api.listExpenseClaims(),
      builder: (ctx, snap) {
        if (snap.connectionState == ConnectionState.waiting) return const RukunoLoadingState();
        if (snap.hasError) return RukunoErrorState(message: snap.error.toString(), onRetry: _reload);
        final rows = snap.data ?? [];
        if (rows.isEmpty) return const RukunoEmptyState(title: 'No expense claims');
        return ListView.separated(
          padding: const EdgeInsets.all(20),
          itemCount: rows.length,
          separatorBuilder: (_, _) => const SizedBox(height: 8),
          itemBuilder: (_, i) {
            final m = rows[i] as Map<String, dynamic>;
            final id = (m['id'] ?? '').toString();
            final status = (m['status'] ?? 'draft').toString();
            return Card(
              child: ListTile(
                title: Text('${m['claim_number'] ?? ''} ${m['title'] ?? ''}'.trim()),
                subtitle: Text('Claimed: IDR ${m['total_claimed_amount'] ?? 0}'),
                trailing: Wrap(
                  spacing: 6,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    RukunoStatusBadge(status: status),
                    if (status == 'draft') OutlinedButton(onPressed: () => _act(id, 'submit'), child: const Text('Submit')),
                    if (status == 'submitted') FilledButton(onPressed: () => _act(id, 'approve'), child: const Text('Approve')),
                    if (status == 'approved') FilledButton(onPressed: () => _act(id, 'reimburse'), child: const Text('Reimburse')),
                  ],
                ),
              ),
            );
          },
        );
      },
    );
  }
}

class DocumentsScreen extends StatefulWidget {
  final RukunoApiClient api;
  const DocumentsScreen({super.key, required this.api});

  @override
  State<DocumentsScreen> createState() => _DocumentsScreenState();
}

class _DocumentsScreenState extends State<DocumentsScreen> {
  int _tick = 0;
  void _reload() => setState(() => _tick++);

  Future<void> _createCategoryDialog() async {
    final codeCtrl = TextEditingController();
    final nameCtrl = TextEditingController();
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('New Document Category'),
        content: SizedBox(
          width: 360,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              TextField(controller: codeCtrl, decoration: const InputDecoration(labelText: 'Code (e.g. CONTRACT)')),
              const SizedBox(height: 10),
              TextField(controller: nameCtrl, decoration: const InputDecoration(labelText: 'Category Name')),
            ],
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Create')),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await widget.api.createDocumentCategory({
        'code': codeCtrl.text.trim(),
        'name': nameCtrl.text.trim(),
        'access_policy': 'hr_and_owner',
        'reminder_days_before': 30,
      });
      if (mounted) {
        showRukunoToast(context, 'Document category created');
        _reload();
      }
    } catch (e) {
      if (mounted) showRukunoToast(context, e.toString(), isError: true);
    }
  }

  @override
  Widget build(BuildContext context) {
    return DefaultTabController(
      length: 2,
      child: Column(
        children: [
          const TabBar(tabs: [Tab(text: 'Categories'), Tab(text: 'Expiring Documents')]),
          Expanded(
            child: TabBarView(
              children: [
                GenericListScreen(
                  key: ValueKey('dcat-$_tick'),
                  loader: widget.api.listDocumentCategories,
                  emptyTitle: 'No document categories',
                  titleOf: (m) => '${m['name'] ?? ''} (${m['code'] ?? ''})',
                  subtitleOf: (m) => 'Policy: ${m['access_policy'] ?? 'hr_and_owner'} | Reminder: ${m['reminder_days_before'] ?? 30}d',
                  statusOf: (_) => 'active',
                  headerAction: FilledButton.icon(
                    onPressed: _createCategoryDialog,
                    icon: const Icon(Icons.add, size: 18),
                    label: const Text('New Category'),
                  ),
                ),
                GenericListScreen(
                  key: ValueKey('dexp-$_tick'),
                  loader: () => widget.api.listExpiringDocuments(days: 90),
                  emptyTitle: 'No documents expiring within 90 days',
                  titleOf: (m) => (m['title'] ?? m['document_type'] ?? 'Document').toString(),
                  subtitleOf: (m) => 'Expires: ${m['expires_at'] ?? '-'}',
                  statusOf: (_) => 'expiring',
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class TrainingScreen extends StatefulWidget {
  final RukunoApiClient api;
  const TrainingScreen({super.key, required this.api});

  @override
  State<TrainingScreen> createState() => _TrainingScreenState();
}

class _TrainingScreenState extends State<TrainingScreen> {
  int _tick = 0;
  void _reload() => setState(() => _tick++);

  Future<void> _createProgramDialog() async {
    final codeCtrl = TextEditingController();
    final titleCtrl = TextEditingController();
    final providerCtrl = TextEditingController(text: 'Rukuno Academy');
    final hoursCtrl = TextEditingController(text: '8');
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('New Training Program'),
        content: SizedBox(
          width: 380,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              TextField(controller: codeCtrl, decoration: const InputDecoration(labelText: 'Code (e.g. SEC-101)')),
              const SizedBox(height: 10),
              TextField(controller: titleCtrl, decoration: const InputDecoration(labelText: 'Program Title')),
              const SizedBox(height: 10),
              TextField(controller: providerCtrl, decoration: const InputDecoration(labelText: 'Provider')),
              const SizedBox(height: 10),
              TextField(controller: hoursCtrl, decoration: const InputDecoration(labelText: 'Duration (hours)')),
            ],
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Create')),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await widget.api.createTrainingProgram({
        'code': codeCtrl.text.trim(),
        'title': titleCtrl.text.trim(),
        'category': 'professional',
        'provider': providerCtrl.text.trim(),
        'duration_hours': double.tryParse(hoursCtrl.text.trim()) ?? 8.0,
        'is_mandatory': false,
      });
      if (mounted) {
        showRukunoToast(context, 'Training program created');
        _reload();
      }
    } catch (e) {
      if (mounted) showRukunoToast(context, e.toString(), isError: true);
    }
  }

  @override
  Widget build(BuildContext context) {
    return GenericListScreen(
      key: ValueKey('trn-$_tick'),
      loader: widget.api.listTrainingPrograms,
      emptyTitle: 'No training programs',
      titleOf: (m) => '${m['title'] ?? 'Program'} (${m['code'] ?? ''})',
      subtitleOf: (m) => 'Provider: ${m['provider'] ?? '-'} | Duration: ${m['duration_hours'] ?? 0}h',
      statusOf: (m) => (m['is_active'] == false) ? 'closed' : 'active',
      headerAction: FilledButton.icon(
        onPressed: _createProgramDialog,
        icon: const Icon(Icons.add, size: 18),
        label: const Text('New Program'),
      ),
    );
  }
}
