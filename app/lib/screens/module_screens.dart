import 'package:flutter/material.dart';
import '../services/api_client.dart';
import '../widgets/rukuno_components.dart';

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
        final payroll = (data['payroll'] as Map<String, dynamic>?) ?? {};
        return ListView(
          padding: const EdgeInsets.all(20),
          children: [
            Wrap(
              spacing: 12,
              runSpacing: 12,
              children: [
                SizedBox(width: 240, child: RukunoKpiCard(label: 'Total Employees', value: '$headcount', icon: Icons.people_outline)),
                SizedBox(width: 240, child: RukunoKpiCard(label: 'Attendance Records', value: '$attCount', icon: Icons.access_time)),
                SizedBox(width: 240, child: RukunoKpiCard(label: 'Active Applicants', value: '$recCount', icon: Icons.work_outline)),
                SizedBox(width: 240, child: RukunoKpiCard(label: 'Finalized Payroll Runs', value: '${payroll['total_runs'] ?? 0}', icon: Icons.payments_outlined)),
              ],
            ),
          ],
        );
      },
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

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.all(20),
      child: Column(
        children: [
          RukunoSearchBar(
            controller: _searchCtrl,
            hint: 'Search employees by name, email, or employee number',
            onSubmitted: (_) {
              _page = 1;
              _load();
            },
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
                  return const RukunoEmptyState(title: 'No employees found', subtitle: 'Try adjusting your search query or company context.');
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
                              title: Text(name.isEmpty ? (e['employee_number'] ?? 'Employee').toString() : name),
                              subtitle: Text('${e['employee_number'] ?? ''} | ${e['work_email'] ?? ''}'),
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
  late Future<List<dynamic>> _future;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _future = widget.api.listAttendance();
  }

  void _reload() => setState(() => _future = widget.api.listAttendance());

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

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.all(20),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Wrap(
            spacing: 12,
            runSpacing: 8,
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
          const SizedBox(height: 16),
          Expanded(
            child: FutureBuilder<List<dynamic>>(
              future: _future,
              builder: (ctx, snap) {
                if (snap.connectionState == ConnectionState.waiting) return const RukunoLoadingState();
                if (snap.hasError) return RukunoErrorState(message: snap.error.toString(), onRetry: _reload);
                final rows = snap.data ?? [];
                if (rows.isEmpty) {
                  return const RukunoEmptyState(title: 'No attendance records', subtitle: 'Use Check In above to record today.');
                }
                return ListView.separated(
                  itemCount: rows.length,
                  separatorBuilder: (_, _) => const SizedBox(height: 8),
                  itemBuilder: (_, i) {
                    final a = rows[i] as Map<String, dynamic>;
                    return Card(
                      child: ListTile(
                        title: Text('Date: ${a['work_date'] ?? '-'}'),
                        subtitle: Text('Late: ${a['late_minutes'] ?? 0}m | Overtime: ${a['overtime_minutes'] ?? 0}m'),
                        trailing: RukunoStatusBadge(status: (a['status'] ?? 'present').toString()),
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

class ApprovalInboxScreen extends StatefulWidget {
  final RukunoApiClient api;
  const ApprovalInboxScreen({super.key, required this.api});

  @override
  State<ApprovalInboxScreen> createState() => _ApprovalInboxScreenState();
}

class _ApprovalInboxScreenState extends State<ApprovalInboxScreen> {
  late Future<List<dynamic>> _future;

  @override
  void initState() {
    super.initState();
    _future = widget.api.listApprovalInbox();
  }

  void _reload() => setState(() => _future = widget.api.listApprovalInbox());

  Future<void> _decide(String id, bool approve) async {
    try {
      if (approve) {
        await widget.api.approveTask(id);
      } else {
        await widget.api.rejectTask(id);
      }
      if (mounted) {
        showRukunoToast(context, approve ? 'Request approved' : 'Request rejected');
        _reload();
      }
    } catch (e) {
      if (mounted) showRukunoToast(context, e.toString(), isError: true);
    }
  }

  @override
  Widget build(BuildContext context) {
    return FutureBuilder<List<dynamic>>(
      future: _future,
      builder: (ctx, snap) {
        if (snap.connectionState == ConnectionState.waiting) return const RukunoLoadingState();
        if (snap.hasError) return RukunoErrorState(message: snap.error.toString(), onRetry: _reload);
        final rows = snap.data ?? [];
        if (rows.isEmpty) {
          return const RukunoEmptyState(title: 'Approval inbox is clear', subtitle: 'No pending requests require your action.');
        }
        return ListView.separated(
          padding: const EdgeInsets.all(20),
          itemCount: rows.length,
          separatorBuilder: (_, _) => const SizedBox(height: 8),
          itemBuilder: (_, i) {
            final item = rows[i] as Map<String, dynamic>;
            final id = (item['id'] ?? '').toString();
            return Card(
              child: ListTile(
                title: Text('Approval #${id.length > 8 ? id.substring(0, 8) : id}'),
                subtitle: Text('Entity: ${item['entity_type'] ?? 'workflow'} | Step: ${item['step_order'] ?? 1}'),
                trailing: Wrap(
                  spacing: 8,
                  children: [
                    OutlinedButton(onPressed: () => _decide(id, false), child: const Text('Reject')),
                    FilledButton(onPressed: () => _decide(id, true), child: const Text('Approve')),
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

class GenericListScreen extends StatefulWidget {
  final Future<List<dynamic>> Function() loader;
  final String emptyTitle;
  final String Function(Map<String, dynamic>) titleOf;
  final String Function(Map<String, dynamic>) subtitleOf;
  final String Function(Map<String, dynamic>) statusOf;

  const GenericListScreen({
    super.key,
    required this.loader,
    required this.emptyTitle,
    required this.titleOf,
    required this.subtitleOf,
    required this.statusOf,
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
    return FutureBuilder<List<dynamic>>(
      future: _future,
      builder: (ctx, snap) {
        if (snap.connectionState == ConnectionState.waiting) return const RukunoLoadingState();
        if (snap.hasError) return RukunoErrorState(message: snap.error.toString(), onRetry: _reload);
        final rows = snap.data ?? [];
        if (rows.isEmpty) {
          return RukunoEmptyState(title: widget.emptyTitle, subtitle: 'Records created via Rukuno API will appear here.');
        }
        return ListView.separated(
          padding: const EdgeInsets.all(20),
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
    );
  }
}
