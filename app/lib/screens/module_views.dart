import 'package:flutter/material.dart';
import '../services/api_client.dart';
import '../theme/peoplexio_theme.dart';

class PeopleView extends StatefulWidget {
  const PeopleView({super.key, required this.api});
  final ApiClient api;

  @override
  State<PeopleView> createState() => _PeopleViewState();
}

class _PeopleViewState extends State<PeopleView> {
  List<dynamic> _employees = [];
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    try {
      final list = await widget.api.getEmployees();
      setState(() {
        _employees = list;
        _loading = false;
      });
    } catch (_) {
      setState(() => _loading = false);
    }
  }

  Future<void> _showAddDialog() async {
    final first = TextEditingController();
    final last = TextEditingController();
    final email = TextEditingController();
    final salary = TextEditingController(text: '18000000');

    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Add Employee'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            TextField(controller: first, decoration: const InputDecoration(labelText: 'First Name')),
            TextField(controller: last, decoration: const InputDecoration(labelText: 'Last Name')),
            TextField(controller: email, decoration: const InputDecoration(labelText: 'Work Email')),
            TextField(
              controller: salary,
              keyboardType: TextInputType.number,
              decoration: const InputDecoration(labelText: 'Monthly Base Salary (IDR)'),
            ),
          ],
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Create')),
        ],
      ),
    );
    if (ok == true && first.text.isNotEmpty && email.text.isNotEmpty) {
      try {
        await widget.api.createEmployee({
          'first_name': first.text.trim(),
          'last_name': last.text.trim(),
          'work_email': email.text.trim(),
          'monthly_base_salary': double.tryParse(salary.text) ?? 15000000,
        });
        await _load();
      } catch (e) {
        if (mounted) {
          ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('$e')));
        }
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_loading) return const Center(child: CircularProgressIndicator());
    return Padding(
      padding: const EdgeInsets.all(24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Wrap(
            spacing: 12,
            runSpacing: 12,
            alignment: WrapAlignment.spaceBetween,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              const Text('People Directory', style: TextStyle(fontSize: 24, fontWeight: FontWeight.w700)),
              if (widget.api.isAdmin)
                FilledButton.icon(
                  onPressed: _showAddDialog,
                  icon: const Icon(Icons.person_add_alt_1),
                  label: const Text('Add Employee'),
                ),
            ],
          ),
          const SizedBox(height: 16),
          Expanded(
            child: ListView.separated(
              itemCount: _employees.length,
              separatorBuilder: (_, _) => const SizedBox(height: 10),
              itemBuilder: (_, i) {
                final e = _employees[i];
                final sal = ((e['monthly_base_salary'] as num?)?.toDouble() ?? 0) / 1000000;
                return _moduleCard(
                  child: Row(
                    children: [
                      CircleAvatar(
                        backgroundColor: PeoplexioColors.lavenderSoft,
                        child: Text('${e['first_name']}'.substring(0, 1),
                            style: const TextStyle(color: PeoplexioColors.deepIndigo, fontWeight: FontWeight.w700)),
                      ),
                      const SizedBox(width: 14),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text('${e['full_name']} (${e['employee_number']})',
                                style: const TextStyle(fontWeight: FontWeight.w700)),
                            Text('${e['designation_name']} • ${e['department_name']} • ${e['work_email']}',
                                style: const TextStyle(fontSize: 12.5, color: PeoplexioColors.textMuted)),
                          ],
                        ),
                      ),
                      Chip(label: Text('${e['status']}'.toUpperCase())),
                      if (sal > 0) ...[
                        const SizedBox(width: 12),
                        Text('Rp ${sal.toStringAsFixed(1)}jt',
                            style: const TextStyle(fontWeight: FontWeight.w700)),
                      ],
                    ],
                  ),
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}

class HiringView extends StatefulWidget {
  const HiringView({super.key, required this.api});
  final ApiClient api;

  @override
  State<HiringView> createState() => _HiringViewState();
}

class _HiringViewState extends State<HiringView> {
  List<dynamic> _openings = [];
  List<dynamic> _applicants = [];
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    try {
      final openings = await widget.api.getOpenings();
      List<dynamic> applicants = [];
      if (widget.api.isAdmin) {
        try {
          applicants = await widget.api.getApplicants();
        } catch (_) {}
      }
      setState(() {
        _openings = openings;
        _applicants = applicants;
        _loading = false;
      });
    } catch (_) {
      setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_loading) return const Center(child: CircularProgressIndicator());
    return SingleChildScrollView(
      padding: const EdgeInsets.all(24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Text('Recruitment & Hiring Pipeline', style: TextStyle(fontSize: 24, fontWeight: FontWeight.w700)),
          const SizedBox(height: 16),
          Wrap(
            spacing: 12,
            runSpacing: 12,
            children: _openings.map((o) {
              return SizedBox(
                width: 300,
                child: _moduleCard(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text('${o['title']}', style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 15)),
                      const SizedBox(height: 4),
                      Text('${o['department_name']} • Hired ${o['hired_count']}/${o['headcount']}',
                          style: const TextStyle(fontSize: 12.5, color: PeoplexioColors.textMuted)),
                    ],
                  ),
                ),
              );
            }).toList(),
          ),
          const SizedBox(height: 24),
          const Text('Active Candidates', style: TextStyle(fontSize: 18, fontWeight: FontWeight.w700)),
          const SizedBox(height: 12),
          ..._applicants.map((a) {
            return Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: _moduleCard(
                child: Row(
                  children: [
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text('${a['full_name']}', style: const TextStyle(fontWeight: FontWeight.w700)),
                          Text('${a['opening_title']} • ${a['email']}',
                              style: const TextStyle(fontSize: 12.5, color: PeoplexioColors.textMuted)),
                        ],
                      ),
                    ),
                    Chip(
                      backgroundColor: PeoplexioColors.lavenderSoft,
                      label: Text('${a['stage']}'.toUpperCase(),
                          style: const TextStyle(fontWeight: FontWeight.w700, color: PeoplexioColors.deepIndigo)),
                    ),
                  ],
                ),
              ),
            );
          }),
        ],
      ),
    );
  }
}

class DevicesView extends StatefulWidget {
  const DevicesView({super.key, required this.api});
  final ApiClient api;

  @override
  State<DevicesView> createState() => _DevicesViewState();
}

class _DevicesViewState extends State<DevicesView> {
  List<dynamic> _devices = [];
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    widget.api.getDevices().then((v) {
      if (mounted) setState(() { _devices = v; _loading = false; });
    });
  }

  @override
  Widget build(BuildContext context) {
    if (_loading) return const Center(child: CircularProgressIndicator());
    return Padding(
      padding: const EdgeInsets.all(24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Text('Company Devices & Assets', style: TextStyle(fontSize: 24, fontWeight: FontWeight.w700)),
          const SizedBox(height: 16),
          Expanded(
            child: ListView.separated(
              itemCount: _devices.length,
              separatorBuilder: (_, _) => const SizedBox(height: 10),
              itemBuilder: (_, i) {
                final d = _devices[i];
                return _moduleCard(
                  child: Row(
                    children: [
                      const Icon(Icons.laptop_mac, size: 28, color: PeoplexioColors.deepIndigo),
                      const SizedBox(width: 14),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text('${d['device_name']} (${d['model_version']})',
                                style: const TextStyle(fontWeight: FontWeight.w700)),
                            Text('Assigned to ${d['assigned_to']} • SN: ${d['serial_number']}',
                                style: const TextStyle(fontSize: 12.5, color: PeoplexioColors.textMuted)),
                          ],
                        ),
                      ),
                      Chip(label: Text('${d['status']}'.toUpperCase())),
                    ],
                  ),
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}

class LeaveView extends StatefulWidget {
  const LeaveView({super.key, required this.api});
  final ApiClient api;

  @override
  State<LeaveView> createState() => _LeaveViewState();
}

class _LeaveViewState extends State<LeaveView> {
  List<dynamic> _balances = [];
  List<dynamic> _apps = [];
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    try {
      final res = await Future.wait([
        widget.api.getLeaveBalances(),
        widget.api.getLeaveApplications(),
      ]);
      setState(() {
        _balances = res[0];
        _apps = res[1];
        _loading = false;
      });
    } catch (_) {
      setState(() => _loading = false);
    }
  }

  Future<void> _applyLeave() async {
    if (_balances.isEmpty) return;
    final reason = TextEditingController();
    final selectedType = _balances.first['leave_type_id'];
    final today = DateTime.now().toIso8601String().substring(0, 10);

    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Apply Annual Leave (1 Day)'),
        content: TextField(
          controller: reason,
          decoration: const InputDecoration(labelText: 'Reason'),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Submit')),
        ],
      ),
    );
    if (ok == true && reason.text.isNotEmpty) {
      await widget.api.createLeaveApplication({
        'leave_type_id': selectedType,
        'start_date': today,
        'end_date': today,
        'reason': reason.text.trim(),
      });
      await _load();
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_loading) return const Center(child: CircularProgressIndicator());
    return SingleChildScrollView(
      padding: const EdgeInsets.all(24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Wrap(
            spacing: 12,
            runSpacing: 12,
            alignment: WrapAlignment.spaceBetween,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              const Text('Leave Management (Ledger)', style: TextStyle(fontSize: 24, fontWeight: FontWeight.w700)),
              FilledButton.icon(
                onPressed: _applyLeave,
                icon: const Icon(Icons.event_available),
                label: const Text('Apply Leave'),
              ),
            ],
          ),
          const SizedBox(height: 16),
          Wrap(
            spacing: 12,
            runSpacing: 12,
            children: _balances.map((b) {
              return SizedBox(
                width: 220,
                child: _moduleCard(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text('${b['name']}', style: const TextStyle(color: PeoplexioColors.textMuted)),
                      const SizedBox(height: 6),
                      Text('${b['balance_days']} days',
                          style: const TextStyle(fontSize: 24, fontWeight: FontWeight.w700, color: PeoplexioColors.violet)),
                    ],
                  ),
                ),
              );
            }).toList(),
          ),
          const SizedBox(height: 24),
          const Text('Leave Applications', style: TextStyle(fontSize: 18, fontWeight: FontWeight.w700)),
          const SizedBox(height: 12),
          if (_apps.isEmpty)
            const Text('No leave applications yet.', style: TextStyle(color: PeoplexioColors.textMuted)),
          ..._apps.map((a) {
            return Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: _moduleCard(
                child: Row(
                  children: [
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text('${a['employee_name']} - ${a['leave_type_name']} (${a['total_days']}d)',
                              style: const TextStyle(fontWeight: FontWeight.w700)),
                          Text('${a['start_date']} to ${a['end_date']} • ${a['reason']}',
                              style: const TextStyle(fontSize: 12.5, color: PeoplexioColors.textMuted)),
                        ],
                      ),
                    ),
                    if (a['status'] == 'submitted' && widget.api.isAdmin) ...[
                      TextButton(
                        onPressed: () async {
                          try {
                            await widget.api.approveLeave('${a['id']}');
                            await _load();
                          } catch (e) {
                            if (mounted) {
                              ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('$e')));
                            }
                          }
                        },
                        child: const Text('Approve'),
                      ),
                      TextButton(
                        onPressed: () async {
                          try {
                            await widget.api.rejectLeave('${a['id']}');
                            await _load();
                          } catch (e) {
                            if (mounted) {
                              ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('$e')));
                            }
                          }
                        },
                        child: const Text('Reject'),
                      ),
                    ] else
                      Chip(label: Text('${a['status']}'.toUpperCase())),
                  ],
                ),
              ),
            );
          }),
        ],
      ),
    );
  }
}

class SalaryView extends StatefulWidget {
  const SalaryView({super.key, required this.api});
  final ApiClient api;

  @override
  State<SalaryView> createState() => _SalaryViewState();
}

class _SalaryViewState extends State<SalaryView> {
  List<dynamic> _slips = [];
  bool _loading = true;
  bool _running = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    try {
      final list = await widget.api.getSalarySlips();
      setState(() {
        _slips = list;
        _loading = false;
      });
    } catch (_) {
      setState(() => _loading = false);
    }
  }

  Future<void> _runPayroll(bool includeThr) async {
    setState(() => _running = true);
    try {
      await widget.api.processPayroll(includeThr: includeThr);
      await _load();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(includeThr ? 'Payroll + THR processed!' : 'Monthly Indonesia Payroll processed!')),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('$e')));
      }
    } finally {
      if (mounted) setState(() => _running = false);
    }
  }

  String _idr(num v) => 'Rp ${(v / 1000000).toStringAsFixed(2)}jt';

  @override
  Widget build(BuildContext context) {
    if (_loading) return const Center(child: CircularProgressIndicator());
    return Padding(
      padding: const EdgeInsets.all(24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Wrap(
            spacing: 12,
            runSpacing: 12,
            alignment: WrapAlignment.spaceBetween,
            children: [
              const Text('Indonesia Payroll (PPh 21 TER + BPJS + THR)',
                  style: TextStyle(fontSize: 22, fontWeight: FontWeight.w700)),
              if (widget.api.isAdmin)
                Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    FilledButton.icon(
                      onPressed: _running ? null : () => _runPayroll(false),
                      icon: const Icon(Icons.payments_outlined),
                      label: const Text('Run Monthly Payroll'),
                    ),
                    const SizedBox(width: 8),
                    OutlinedButton.icon(
                      onPressed: _running ? null : () => _runPayroll(true),
                      icon: const Icon(Icons.card_giftcard),
                      label: const Text('Run + THR'),
                    ),
                  ],
                ),
            ],
          ),
          const SizedBox(height: 16),
          Expanded(
            child: ListView.separated(
              itemCount: _slips.length,
              separatorBuilder: (_, _) => const SizedBox(height: 10),
              itemBuilder: (_, i) {
                final s = _slips[i];
                return _moduleCard(
                  child: Wrap(
                    spacing: 20,
                    runSpacing: 8,
                    alignment: WrapAlignment.spaceBetween,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text('${s['employee_name']} (${s['period_year']}-${s['period_month']})',
                              style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 15)),
                          Text(
                            'Base ${_idr(s['base_salary'])} • THR ${_idr(s['thr_amount'])} • BPJS Kes ${_idr(s['bpjs_kes_employee'])} • BPJS TK ${_idr(s['bpjs_tk_employee'])} • PPh 21 ${_idr(s['pph21_tax'])}',
                            style: const TextStyle(fontSize: 12, color: PeoplexioColors.textMuted),
                          ),
                        ],
                      ),
                      Text('Net ${_idr(s['net_pay'])}',
                          style: const TextStyle(
                              fontSize: 16,
                              fontWeight: FontWeight.w700,
                              color: PeoplexioColors.success)),
                    ],
                  ),
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}

Widget _moduleCard({required Widget child}) {
  return Container(
    width: double.infinity,
    padding: const EdgeInsets.all(16),
    decoration: BoxDecoration(
      color: PeoplexioColors.surface,
      borderRadius: BorderRadius.circular(20),
      border: Border.all(color: PeoplexioColors.border),
    ),
    child: child,
  );
}
