import 'package:flutter/material.dart';
import '../services/api_client.dart';
import '../widgets/rukuno_components.dart';

String _todayIso() {
  final n = DateTime.now();
  return '${n.year.toString().padLeft(4, '0')}-${n.month.toString().padLeft(2, '0')}-${n.day.toString().padLeft(2, '0')}';
}

class DashboardScreen extends StatefulWidget {
  final RukunoApiClient api;
  const DashboardScreen({super.key, required this.api});

  @override
  State<DashboardScreen> createState() => _DashboardScreenState();
}

class _DashboardScreenState extends State<DashboardScreen> {
  late Future<Map<String, dynamic>> _future;

  @override
  void initState() {
    super.initState();
    _future = widget.api.getAnalyticsOverview();
  }

  void _reload() => setState(() => _future = widget.api.getAnalyticsOverview());

  int _sumCounts(dynamic rows) {
    if (rows is! List) return 0;
    int total = 0;
    for (final r in rows) {
      if (r is Map && r['total'] is num) total += (r['total'] as num).toInt();
    }
    return total;
  }

  @override
  Widget build(BuildContext context) {
    return FutureBuilder<Map<String, dynamic>>(
      future: _future,
      builder: (ctx, snap) {
        if (snap.connectionState == ConnectionState.waiting) return const RukunoLoadingState();
        if (snap.hasError) return RukunoErrorState(message: snap.error.toString(), onRetry: _reload);
        final data = snap.data ?? {};
        final headcount = _sumCounts(data['headcount']);
        final attCount = _sumCounts(data['attendance']);
        final recCount = _sumCounts(data['recruitment']);
        final leaveCount = _sumCounts(data['leave']);
        final expCount = _sumCounts(data['expenses']);
        final trnCount = _sumCounts(data['training']);
        final payroll = (data['payroll'] as Map<String, dynamic>?) ?? {};
        final kpis = [
          RukunoKpiCard(label: 'Total Employees', value: '$headcount', icon: Icons.people_outline),
          RukunoKpiCard(label: 'Attendance Records', value: '$attCount', icon: Icons.access_time),
          RukunoKpiCard(label: 'Leave Requests', value: '$leaveCount', icon: Icons.event_available_outlined),
          RukunoKpiCard(label: 'Payroll Runs', value: '${payroll['total_runs'] ?? 0}', icon: Icons.payments_outlined),
          RukunoKpiCard(label: 'Active Applicants', value: '$recCount', icon: Icons.work_outline),
          RukunoKpiCard(label: 'Expense Claims', value: '$expCount', icon: Icons.receipt_long_outlined),
          RukunoKpiCard(label: 'Training', value: '$trnCount', icon: Icons.school_outlined),
        ];
        return LayoutBuilder(
          builder: (ctx, box) {
            final w = box.maxWidth;
            final cols = w >= 1000 ? 4 : (w >= 640 ? 3 : 2);
            final pad = w < 600 ? 16.0 : 20.0;
            const gap = 12.0;
            final cardW = (w - (pad * 2) - (gap * (cols - 1))) / cols;
            return ListView(
              padding: EdgeInsets.all(pad),
              children: [
                Row(
                  children: [
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            'Welcome, ${widget.api.session?.fullName ?? 'User'}',
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w700),
                          ),
                          const SizedBox(height: 2),
                          const Text(
                            'Rukuno HRIS Overview',
                            style: TextStyle(fontSize: 12, color: Color(0xFF64748B)),
                          ),
                        ],
                      ),
                    ),
                    const SizedBox(width: 8),
                    IconButton.outlined(
                      tooltip: 'Refresh',
                      onPressed: _reload,
                      icon: const Icon(Icons.refresh, size: 18),
                    ),
                  ],
                ),
                const SizedBox(height: 16),
                Wrap(
                  spacing: gap,
                  runSpacing: gap,
                  children: [
                    for (final card in kpis) SizedBox(width: cardW, child: card),
                  ],
                ),
              ],
            );
          },
        );
      },
    );
  }
}

class OrganizationScreen extends StatefulWidget {
  final RukunoApiClient api;
  const OrganizationScreen({super.key, required this.api});

  @override
  State<OrganizationScreen> createState() => _OrganizationScreenState();
}

class _OrganizationScreenState extends State<OrganizationScreen> {
  int _refreshTick = 0;

  void _reload() => setState(() => _refreshTick++);

  Future<void> _showCreateDialog(String kind) async {
    final codeCtrl = TextEditingController();
    final nameCtrl = TextEditingController();
    final extraCtrl = TextEditingController();
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text('New $kind'),
        content: SizedBox(
          width: 380,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              TextField(controller: codeCtrl, decoration: const InputDecoration(labelText: 'Code (e.g. JKT, ENG)')),
              const SizedBox(height: 12),
              TextField(controller: nameCtrl, decoration: const InputDecoration(labelText: 'Name')),
              if (kind == 'Branch') ...[
                const SizedBox(height: 12),
                TextField(controller: extraCtrl, decoration: const InputDecoration(labelText: 'City (optional)')),
              ],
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
      if (kind == 'Branch') {
        await widget.api.createBranch({
          'code': codeCtrl.text.trim(),
          'name': nameCtrl.text.trim(),
          if (extraCtrl.text.trim().isNotEmpty) 'city': extraCtrl.text.trim(),
          'country_code': 'ID',
          'timezone': 'Asia/Jakarta',
        });
      } else if (kind == 'Department') {
        await widget.api.createDepartment({'code': codeCtrl.text.trim(), 'name': nameCtrl.text.trim()});
      } else {
        await widget.api.createDesignation({'code': codeCtrl.text.trim(), 'name': nameCtrl.text.trim()});
      }
      if (mounted) {
        showRukunoToast(context, '$kind created');
        _reload();
      }
    } catch (e) {
      if (mounted) showRukunoToast(context, e.toString(), isError: true);
    }
  }

  @override
  Widget build(BuildContext context) {
    return DefaultTabController(
      length: 4,
      child: Column(
        children: [
          const TabBar(
            isScrollable: true,
            tabAlignment: TabAlignment.start,
            tabs: [
              Tab(text: 'Companies'),
              Tab(text: 'Branches'),
              Tab(text: 'Departments'),
              Tab(text: 'Designations'),
            ],
          ),
          Expanded(
            child: TabBarView(
              children: [
                GenericListScreen(
                  key: ValueKey('comp-$_refreshTick'),
                  loader: widget.api.listCompanies,
                  emptyTitle: 'No companies',
                  titleOf: (m) => '${m['name'] ?? ''} (${m['code'] ?? ''})',
                  subtitleOf: (m) => 'Currency: ${m['currency_code'] ?? 'IDR'} | Country: ${m['country_code'] ?? 'ID'}',
                  statusOf: (m) => (m['is_active'] == false) ? 'inactive' : 'active',
                ),
                GenericListScreen(
                  key: ValueKey('br-$_refreshTick'),
                  loader: widget.api.listBranches,
                  emptyTitle: 'No branches',
                  titleOf: (m) => '${m['name'] ?? ''} (${m['code'] ?? ''})',
                  subtitleOf: (m) => '${m['city'] ?? 'Jakarta'} | ${m['timezone'] ?? 'Asia/Jakarta'}',
                  statusOf: (m) => (m['is_active'] == false) ? 'inactive' : 'active',
                  headerAction: FilledButton.icon(
                    onPressed: () => _showCreateDialog('Branch'),
                    icon: const Icon(Icons.add, size: 18),
                    label: const Text('New Branch'),
                  ),
                ),
                GenericListScreen(
                  key: ValueKey('dept-$_refreshTick'),
                  loader: widget.api.listDepartments,
                  emptyTitle: 'No departments',
                  titleOf: (m) => '${m['name'] ?? ''} (${m['code'] ?? ''})',
                  subtitleOf: (m) => 'Cost Center: ${m['cost_center'] ?? '-'}',
                  statusOf: (m) => (m['is_active'] == false) ? 'inactive' : 'active',
                  headerAction: FilledButton.icon(
                    onPressed: () => _showCreateDialog('Department'),
                    icon: const Icon(Icons.add, size: 18),
                    label: const Text('New Department'),
                  ),
                ),
                GenericListScreen(
                  key: ValueKey('desig-$_refreshTick'),
                  loader: widget.api.listDesignations,
                  emptyTitle: 'No designations',
                  titleOf: (m) => '${m['name'] ?? ''} (${m['code'] ?? ''})',
                  subtitleOf: (m) => 'ID: ${m['id'] ?? ''}',
                  statusOf: (m) => (m['is_active'] == false) ? 'inactive' : 'active',
                  headerAction: FilledButton.icon(
                    onPressed: () => _showCreateDialog('Designation'),
                    icon: const Icon(Icons.add, size: 18),
                    label: const Text('New Designation'),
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

class EmployeesScreen extends StatefulWidget {
  final RukunoApiClient api;
  const EmployeesScreen({super.key, required this.api});

  @override
  State<EmployeesScreen> createState() => _EmployeesScreenState();
}

class _EmployeesScreenState extends State<EmployeesScreen> {
  final _searchCtrl = TextEditingController();
  int _page = 1;
  late Future<List<dynamic>> _future;

  @override
  void initState() {
    super.initState();
    _future = widget.api.listEmployees(page: _page);
  }

  void _load() => setState(() => _future = widget.api.listEmployees(query: _searchCtrl.text.trim(), page: _page));

  Future<void> _createEmployeeDialog() async {
    final numCtrl = TextEditingController(text: 'EMP-${DateTime.now().millisecondsSinceEpoch % 10000}');
    final firstCtrl = TextEditingController();
    final lastCtrl = TextEditingController();
    final emailCtrl = TextEditingController();
    final hireCtrl = TextEditingController(text: _todayIso());
    String ptkp = 'TK/0';

    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDlg) => AlertDialog(
          title: const Text('Add New Employee'),
          content: SizedBox(
            width: 420,
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  TextField(controller: numCtrl, decoration: const InputDecoration(labelText: 'Employee Number')),
                  const SizedBox(height: 10),
                  TextField(controller: firstCtrl, decoration: const InputDecoration(labelText: 'First Name')),
                  const SizedBox(height: 10),
                  TextField(controller: lastCtrl, decoration: const InputDecoration(labelText: 'Last Name')),
                  const SizedBox(height: 10),
                  TextField(controller: emailCtrl, decoration: const InputDecoration(labelText: 'Work Email')),
                  const SizedBox(height: 10),
                  TextField(controller: hireCtrl, decoration: const InputDecoration(labelText: 'Hire Date (YYYY-MM-DD)')),
                  const SizedBox(height: 10),
                  DropdownButtonFormField<String>(
                    initialValue: ptkp,
                    decoration: const InputDecoration(labelText: 'PTKP Status'),
                    items: const ['TK/0', 'TK/1', 'K/0', 'K/1', 'K/2', 'K/3']
                        .map((e) => DropdownMenuItem(value: e, child: Text(e)))
                        .toList(),
                    onChanged: (v) => setDlg(() => ptkp = v ?? 'TK/0'),
                  ),
                ],
              ),
            ),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
            FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Create')),
          ],
        ),
      ),
    );
    if (ok != true) return;
    try {
      await widget.api.createEmployee({
        'employee_number': numCtrl.text.trim(),
        'first_name': firstCtrl.text.trim(),
        'last_name': lastCtrl.text.trim(),
        'work_email': emailCtrl.text.trim(),
        'hire_date': hireCtrl.text.trim(),
        'ptkp_status': ptkp,
      });
      if (mounted) {
        showRukunoToast(context, 'Employee created');
        _load();
      }
    } catch (e) {
      if (mounted) showRukunoToast(context, e.toString(), isError: true);
    }
  }

  void _showEmployeeDetail(Map<String, dynamic> e) {
    final name = '${e['first_name'] ?? ''} ${e['last_name'] ?? ''}'.trim();
    showDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(name.isEmpty ? 'Employee Profile' : name),
        content: SizedBox(
          width: 420,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text('Employee Number: ${e['employee_number'] ?? '-'}'),
              Text('Email: ${e['work_email'] ?? '-'}'),
              Text('Status: ${e['status'] ?? '-'}'),
              Text('Hire Date: ${e['hire_date'] ?? '-'}'),
              Text('PTKP: ${e['ptkp_status'] ?? '-'}'),
              Text('NIK: ${e['national_id_nik'] ?? 'Masked'}'),
              Text('NPWP: ${e['tax_id_npwp'] ?? 'Masked'}'),
            ],
          ),
        ),
        actions: [TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Close'))],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.all(20),
      child: Column(
        children: [
          Row(
            children: [
              Expanded(
                child: RukunoSearchBar(
                  controller: _searchCtrl,
                  hint: 'Search employees by name, email, or employee number',
                  onSubmitted: (_) {
                    _page = 1;
                    _load();
                  },
                ),
              ),
              const SizedBox(width: 12),
              if (widget.api.session?.hasPermission('employees:write') == true)
                FilledButton.icon(
                  onPressed: _createEmployeeDialog,
                  icon: const Icon(Icons.person_add_outlined, size: 18),
                  label: const Text('New Employee'),
                ),
            ],
          ),
          const SizedBox(height: 16),
          Expanded(
            child: FutureBuilder<List<dynamic>>(
              future: _future,
              builder: (ctx, snap) {
                if (snap.connectionState == ConnectionState.waiting) return const RukunoLoadingState();
                if (snap.hasError) return RukunoErrorState(message: snap.error.toString(), onRetry: _load);
                final rows = snap.data ?? [];
                if (rows.isEmpty) {
                  return const RukunoEmptyState(title: 'No employees found', subtitle: 'Try adjusting your search query or add a new employee.');
                }
                return Column(
                  children: [
                    Expanded(
                      child: ListView.separated(
                        itemCount: rows.length,
                        separatorBuilder: (_, _) => const SizedBox(height: 8),
                        itemBuilder: (_, i) {
                          final e = rows[i] as Map<String, dynamic>;
                          final name = '${e['first_name'] ?? ''} ${e['last_name'] ?? ''}'.trim();
                          return Card(
                            child: ListTile(
                              onTap: () => _showEmployeeDetail(e),
                              title: Text(name.isEmpty ? (e['employee_number'] ?? 'Employee').toString() : name),
                              subtitle: Text('${e['employee_number'] ?? ''} | ${e['work_email'] ?? ''} | PTKP: ${e['ptkp_status'] ?? '-'}'),
                              trailing: RukunoStatusBadge(status: (e['status'] ?? 'active').toString()),
                            ),
                          );
                        },
                      ),
                    ),
                    const SizedBox(height: 8),
                    RukunoPaginationBar(
                      page: _page,
                      hasMore: rows.length >= 20,
                      onPageChanged: (p) {
                        _page = p;
                        _load();
                      },
                    ),
                  ],
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}

class AttendanceEssScreen extends StatefulWidget {
  final RukunoApiClient api;
  const AttendanceEssScreen({super.key, required this.api});

  @override
  State<AttendanceEssScreen> createState() => _AttendanceEssScreenState();
}

class _AttendanceEssScreenState extends State<AttendanceEssScreen> {
  bool _busy = false;
  late Future<List<dynamic>> _future;
  late Future<List<dynamic>> _shiftsFuture;

  @override
  void initState() {
    super.initState();
    _future = widget.api.listAttendance();
    _shiftsFuture = widget.api.listShifts();
  }

  void _reload() => setState(() {
        _future = widget.api.listAttendance();
        _shiftsFuture = widget.api.listShifts();
      });

  Future<void> _punch(bool isIn) async {
    setState(() => _busy = true);
    try {
      if (isIn) {
        await widget.api.checkIn();
      } else {
        await widget.api.checkOut();
      }
      if (mounted) {
        showRukunoToast(context, isIn ? 'Checked in successfully' : 'Checked out successfully');
        _reload();
      }
    } catch (e) {
      if (mounted) showRukunoToast(context, e.toString(), isError: true);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _createShiftDialog() async {
    final codeCtrl = TextEditingController(text: 'REG-09');
    final nameCtrl = TextEditingController(text: 'Regular Morning Shift');
    final startCtrl = TextEditingController(text: '09:00');
    final endCtrl = TextEditingController(text: '17:00');
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('New Shift'),
        content: SizedBox(
          width: 380,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              TextField(controller: codeCtrl, decoration: const InputDecoration(labelText: 'Code')),
              const SizedBox(height: 10),
              TextField(controller: nameCtrl, decoration: const InputDecoration(labelText: 'Shift Name')),
              const SizedBox(height: 10),
              TextField(controller: startCtrl, decoration: const InputDecoration(labelText: 'Start Time (HH:MM)')),
              const SizedBox(height: 10),
              TextField(controller: endCtrl, decoration: const InputDecoration(labelText: 'End Time (HH:MM)')),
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
      await widget.api.createShift({
        'code': codeCtrl.text.trim(),
        'name': nameCtrl.text.trim(),
        'start_time': startCtrl.text.trim(),
        'end_time': endCtrl.text.trim(),
        'break_duration_minutes': 60,
        'grace_late_minutes': 15,
        'grace_early_out_minutes': 0,
        'timezone': 'Asia/Jakarta',
      });
      if (mounted) {
        showRukunoToast(context, 'Shift created');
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
          const TabBar(tabs: [Tab(text: 'Attendance & ESS'), Tab(text: 'Shifts')]),
          Expanded(
            child: TabBarView(
              children: [
                Padding(
                  padding: const EdgeInsets.all(20),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Card(
                        child: Padding(
                          padding: const EdgeInsets.all(16),
                          child: Wrap(
                            spacing: 12,
                            runSpacing: 12,
                            alignment: WrapAlignment.spaceBetween,
                            crossAxisAlignment: WrapCrossAlignment.center,
                            children: [
                              const Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text('Employee Self-Service Attendance', style: TextStyle(fontWeight: FontWeight.w700, fontSize: 16)),
                                  Text('Record live check-in or check-out directly to Rukuno backend.'),
                                ],
                              ),
                              Wrap(
                                spacing: 10,
                                children: [
                                  FilledButton.icon(
                                    key: const Key('checkin_button'),
                                    onPressed: _busy ? null : () => _punch(true),
                                    icon: const Icon(Icons.login),
                                    label: const Text('Check In'),
                                  ),
                                  OutlinedButton.icon(
                                    key: const Key('checkout_button'),
                                    onPressed: _busy ? null : () => _punch(false),
                                    icon: const Icon(Icons.logout),
                                    label: const Text('Check Out'),
                                  ),
                                ],
                              ),
                            ],
                          ),
                        ),
                      ),
                      const SizedBox(height: 16),
                      Expanded(
                        child: FutureBuilder<List<dynamic>>(
                          future: _future,
                          builder: (ctx, snap) {
                            if (snap.connectionState == ConnectionState.waiting) return const RukunoLoadingState();
                            if (snap.hasError) return RukunoErrorState(message: snap.error.toString(), onRetry: _reload);
                            final rows = snap.data ?? [];
                            if (rows.isEmpty) return const RukunoEmptyState(title: 'No attendance records yet');
                            return ListView.separated(
                              itemCount: rows.length,
                              separatorBuilder: (_, _) => const SizedBox(height: 8),
                              itemBuilder: (_, i) {
                                final r = rows[i] as Map<String, dynamic>;
                                return Card(
                                  child: ListTile(
                                    title: Text('Date: ${r['work_date'] ?? r['attendance_date'] ?? '-'}'),
                                    subtitle: Text('Late: ${r['late_minutes'] ?? 0}m | Overtime: ${r['overtime_minutes'] ?? 0}m'),
                                    trailing: RukunoStatusBadge(status: (r['status'] ?? 'present').toString()),
                                  ),
                                );
                              },
                            );
                          },
                        ),
                      ),
                    ],
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.all(20),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Align(
                        alignment: Alignment.centerRight,
                        child: FilledButton.icon(
                          onPressed: _createShiftDialog,
                          icon: const Icon(Icons.add, size: 18),
                          label: const Text('New Shift'),
                        ),
                      ),
                      const SizedBox(height: 12),
                      Expanded(
                        child: FutureBuilder<List<dynamic>>(
                          future: _shiftsFuture,
                          builder: (ctx, snap) {
                            if (snap.connectionState == ConnectionState.waiting) return const RukunoLoadingState();
                            if (snap.hasError) return RukunoErrorState(message: snap.error.toString(), onRetry: _reload);
                            final rows = snap.data ?? [];
                            if (rows.isEmpty) return const RukunoEmptyState(title: 'No shifts configured');
                            return ListView.separated(
                              itemCount: rows.length,
                              separatorBuilder: (_, _) => const SizedBox(height: 8),
                              itemBuilder: (_, i) {
                                final s = rows[i] as Map<String, dynamic>;
                                return Card(
                                  child: ListTile(
                                    title: Text('${s['name'] ?? ''} (${s['code'] ?? ''})'),
                                    subtitle: Text('Timezone: ${s['timezone'] ?? 'Asia/Jakarta'} | Grace Late: ${s['grace_late_minutes'] ?? 0}m'),
                                    trailing: RukunoStatusBadge(status: (s['is_overnight'] == true) ? 'overnight' : 'regular'),
                                  ),
                                );
                              },
                            );
                          },
                        ),
                      ),
                    ],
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

class LeaveScreen extends StatefulWidget {
  final RukunoApiClient api;
  const LeaveScreen({super.key, required this.api});

  @override
  State<LeaveScreen> createState() => _LeaveScreenState();
}

class _LeaveScreenState extends State<LeaveScreen> {
  int _tick = 0;
  void _reload() => setState(() => _tick++);

  Future<void> _applyLeaveDialog() async {
    final empId = widget.api.session?.employeeId;
    if (empId == null || empId.isEmpty) {
      showRukunoToast(context, 'User account is not linked to an employee profile.', isError: true);
      return;
    }
    List<dynamic> types = [];
    try {
      types = await widget.api.listLeaveTypes();
    } catch (e) {
      if (mounted) showRukunoToast(context, e.toString(), isError: true);
      return;
    }
    if (types.isEmpty) {
      if (mounted) showRukunoToast(context, 'No leave types available.', isError: true);
      return;
    }
    String selectedType = (types.first as Map<String, dynamic>)['id'].toString();
    final startCtrl = TextEditingController(text: _todayIso());
    final endCtrl = TextEditingController(text: _todayIso());
    final reasonCtrl = TextEditingController();

    if (!mounted) return;
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDlg) => AlertDialog(
          title: const Text('Apply for Leave'),
          content: SizedBox(
            width: 400,
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                DropdownButtonFormField<String>(
                  initialValue: selectedType,
                  decoration: const InputDecoration(labelText: 'Leave Type'),
                  items: types
                      .map((t) => DropdownMenuItem(
                            value: (t as Map<String, dynamic>)['id'].toString(),
                            child: Text((t['name'] ?? t['code'] ?? 'Leave').toString()),
                          ))
                      .toList(),
                  onChanged: (v) => setDlg(() => selectedType = v ?? selectedType),
                ),
                const SizedBox(height: 10),
                TextField(controller: startCtrl, decoration: const InputDecoration(labelText: 'Start Date (YYYY-MM-DD)')),
                const SizedBox(height: 10),
                TextField(controller: endCtrl, decoration: const InputDecoration(labelText: 'End Date (YYYY-MM-DD)')),
                const SizedBox(height: 10),
                TextField(controller: reasonCtrl, decoration: const InputDecoration(labelText: 'Reason')),
              ],
            ),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
            FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Submit')),
          ],
        ),
      ),
    );
    if (ok != true) return;
    try {
      await widget.api.createLeaveApplication({
        'employee_id': empId,
        'leave_type_id': selectedType,
        'start_date': startCtrl.text.trim(),
        'end_date': endCtrl.text.trim(),
        'reason': reasonCtrl.text.trim().isEmpty ? 'Personal leave' : reasonCtrl.text.trim(),
      });
      if (mounted) {
        showRukunoToast(context, 'Leave application submitted');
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
          const TabBar(tabs: [Tab(text: 'Applications'), Tab(text: 'Balances'), Tab(text: 'Leave Types')]),
          Expanded(
            child: TabBarView(
              children: [
                GenericListScreen(
                  key: ValueKey('la-$_tick'),
                  loader: widget.api.listLeaveApplications,
                  emptyTitle: 'No leave applications',
                  titleOf: (m) => '${m['start_date'] ?? ''} to ${m['end_date'] ?? ''}',
                  subtitleOf: (m) => 'Days: ${m['total_days'] ?? 0} | ${m['reason'] ?? ''}',
                  statusOf: (m) => (m['status'] ?? 'pending').toString(),
                  headerAction: FilledButton.icon(
                    onPressed: _applyLeaveDialog,
                    icon: const Icon(Icons.add, size: 18),
                    label: const Text('Apply Leave'),
                  ),
                ),
                GenericListScreen(
                  key: ValueKey('lb-$_tick'),
                  loader: widget.api.listLeaveBalances,
                  emptyTitle: 'No leave balances',
                  titleOf: (m) => 'Year ${m['year'] ?? '-'} | Available: ${m['available_days'] ?? 0} days',
                  subtitleOf: (m) => 'Allocated: ${m['allocated_days'] ?? 0} | Used: ${m['used_days'] ?? 0} | Pending: ${m['pending_days'] ?? 0}',
                  statusOf: (_) => 'active',
                ),
                GenericListScreen(
                  key: ValueKey('lt-$_tick'),
                  loader: widget.api.listLeaveTypes,
                  emptyTitle: 'No leave types',
                  titleOf: (m) => '${m['name'] ?? ''} (${m['code'] ?? ''})',
                  subtitleOf: (m) => 'Paid: ${m['is_paid'] == true ? 'Yes' : 'No'} | Half-day: ${m['allow_half_day'] == true ? 'Yes' : 'No'}',
                  statusOf: (m) => (m['is_active'] == false) ? 'inactive' : 'active',
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class ApprovalInboxScreen extends StatefulWidget {
  final RukunoApiClient api;
  const ApprovalInboxScreen({super.key, required this.api});

  @override
  State<ApprovalInboxScreen> createState() => _ApprovalInboxScreenState();
}

class _ApprovalInboxScreenState extends State<ApprovalInboxScreen> {
  late Future<List<dynamic>> _future;
  late Future<List<dynamic>> _wfFuture;

  @override
  void initState() {
    super.initState();
    _future = widget.api.listApprovalInbox();
    _wfFuture = widget.api.listWorkflows();
  }

  void _reload() => setState(() {
        _future = widget.api.listApprovalInbox();
        _wfFuture = widget.api.listWorkflows();
      });

  Future<void> _act(String id, bool approve) async {
    try {
      if (approve) {
        await widget.api.approveTask(id);
      } else {
        await widget.api.rejectTask(id);
      }
      if (mounted) {
        showRukunoToast(context, approve ? 'Approval submitted' : 'Rejection submitted');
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
          const TabBar(tabs: [Tab(text: 'Pending Inbox'), Tab(text: 'Workflow Definitions')]),
          Expanded(
            child: TabBarView(
              children: [
                FutureBuilder<List<dynamic>>(
                  future: _future,
                  builder: (ctx, snap) {
                    if (snap.connectionState == ConnectionState.waiting) return const RukunoLoadingState();
                    if (snap.hasError) return RukunoErrorState(message: snap.error.toString(), onRetry: _reload);
                    final rows = snap.data ?? [];
                    if (rows.isEmpty) {
                      return const RukunoEmptyState(title: 'Approval inbox is clear', subtitle: 'No pending tasks assigned to you.');
                    }
                    return ListView.separated(
                      padding: const EdgeInsets.all(20),
                      itemCount: rows.length,
                      separatorBuilder: (_, _) => const SizedBox(height: 8),
                      itemBuilder: (_, i) {
                        final t = rows[i] as Map<String, dynamic>;
                        final id = (t['id'] ?? '').toString();
                        return Card(
                          child: ListTile(
                            title: Text('${t['entity_type'] ?? 'Request'} #${t['entity_id'] ?? id}'),
                            subtitle: Text('Step: ${t['step_name'] ?? 'Approval'} | Status: ${t['status'] ?? 'pending'}'),
                            trailing: Wrap(
                              spacing: 8,
                              children: [
                                OutlinedButton(onPressed: () => _act(id, false), child: const Text('Reject')),
                                FilledButton(onPressed: () => _act(id, true), child: const Text('Approve')),
                              ],
                            ),
                          ),
                        );
                      },
                    );
                  },
                ),
                FutureBuilder<List<dynamic>>(
                  future: _wfFuture,
                  builder: (ctx, snap) {
                    if (snap.connectionState == ConnectionState.waiting) return const RukunoLoadingState();
                    if (snap.hasError) return RukunoErrorState(message: snap.error.toString(), onRetry: _reload);
                    final rows = snap.data ?? [];
                    if (rows.isEmpty) return const RukunoEmptyState(title: 'No workflows configured');
                    return ListView.separated(
                      padding: const EdgeInsets.all(20),
                      itemCount: rows.length,
                      separatorBuilder: (_, _) => const SizedBox(height: 8),
                      itemBuilder: (_, i) {
                        final w = rows[i] as Map<String, dynamic>;
                        return Card(
                          child: ListTile(
                            title: Text('${w['name'] ?? ''} (${w['code'] ?? ''})'),
                            subtitle: Text('Process: ${w['process_type'] ?? '-'}'),
                            trailing: RukunoStatusBadge(status: (w['is_active'] == false) ? 'inactive' : 'active'),
                          ),
                        );
                      },
                    );
                  },
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class GenericListScreen extends StatefulWidget {
  final Future<List<dynamic>> Function() loader;
  final String emptyTitle;
  final String Function(Map<String, dynamic>) titleOf;
  final String Function(Map<String, dynamic>) subtitleOf;
  final String Function(Map<String, dynamic>) statusOf;
  final Widget? headerAction;

  const GenericListScreen({
    super.key,
    required this.loader,
    required this.emptyTitle,
    required this.titleOf,
    required this.subtitleOf,
    required this.statusOf,
    this.headerAction,
  });

  @override
  State<GenericListScreen> createState() => _GenericListScreenState();
}

class _GenericListScreenState extends State<GenericListScreen> {
  late Future<List<dynamic>> _future;

  @override
  void initState() {
    super.initState();
    _future = widget.loader();
  }

  void _reload() => setState(() => _future = widget.loader());

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.all(20),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (widget.headerAction != null) ...[
            Align(alignment: Alignment.centerRight, child: widget.headerAction!),
            const SizedBox(height: 12),
          ],
          Expanded(
            child: FutureBuilder<List<dynamic>>(
              future: _future,
              builder: (ctx, snap) {
                if (snap.connectionState == ConnectionState.waiting) return const RukunoLoadingState();
                if (snap.hasError) return RukunoErrorState(message: snap.error.toString(), onRetry: _reload);
                final rows = snap.data ?? [];
                if (rows.isEmpty) return RukunoEmptyState(title: widget.emptyTitle);
                return ListView.separated(
                  itemCount: rows.length,
                  separatorBuilder: (_, _) => const SizedBox(height: 8),
                  itemBuilder: (_, i) {
                    final m = rows[i] as Map<String, dynamic>;
                    return Card(
                      child: ListTile(
                        title: Text(widget.titleOf(m)),
                        subtitle: Text(widget.subtitleOf(m)),
                        trailing: RukunoStatusBadge(status: widget.statusOf(m)),
                      ),
                    );
                  },
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}
