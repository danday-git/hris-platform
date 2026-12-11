import 'package:flutter/material.dart';
import '../services/api_client.dart';
import '../theme/rukuno_theme.dart';
import '../widgets/rukuno_components.dart';
import 'module_screens.dart';

class _NavItem {
  final String label;
  final IconData icon;
  final String permission;
  final Widget Function(RukunoApiClient api) builder;

  const _NavItem({
    required this.label,
    required this.icon,
    required this.permission,
    required this.builder,
  });
}

class ShellScreen extends StatefulWidget {
  final RukunoApiClient api;
  final VoidCallback onLoggedOut;

  const ShellScreen({super.key, required this.api, required this.onLoggedOut});

  @override
  State<ShellScreen> createState() => _ShellScreenState();
}

class _ShellScreenState extends State<ShellScreen> {
  int _index = 0;
  List<Map<String, dynamic>> _companies = [];

  late final List<_NavItem> _allItems = [
    _NavItem(
      label: 'Dashboard',
      icon: Icons.dashboard_outlined,
      permission: 'reports:read',
      builder: (api) => DashboardScreen(api: api),
    ),
    _NavItem(
      label: 'Employees',
      icon: Icons.people_outline,
      permission: 'employees:read',
      builder: (api) => EmployeesScreen(api: api),
    ),
    _NavItem(
      label: 'Attendance & ESS',
      icon: Icons.access_time,
      permission: 'attendance:read',
      builder: (api) => AttendanceEssScreen(api: api),
    ),
    _NavItem(
      label: 'Leave',
      icon: Icons.event_available_outlined,
      permission: 'leave:read',
      builder: (api) => GenericListScreen(
        loader: api.listLeaveApplications,
        emptyTitle: 'No leave applications',
        titleOf: (m) => '${m['start_date'] ?? ''} to ${m['end_date'] ?? ''}',
        subtitleOf: (m) => 'Days: ${m['total_days'] ?? 0} | ${m['reason'] ?? ''}',
        statusOf: (m) => (m['status'] ?? 'pending').toString(),
      ),
    ),
    _NavItem(
      label: 'Approvals',
      icon: Icons.task_alt_outlined,
      permission: 'workflow:approve',
      builder: (api) => ApprovalInboxScreen(api: api),
    ),
    _NavItem(
      label: 'Payroll & Slips',
      icon: Icons.payments_outlined,
      permission: 'payroll:read',
      builder: (api) => GenericListScreen(
        loader: api.listSalarySlips,
        emptyTitle: 'No salary slips',
        titleOf: (m) => 'Slip ${m['slip_number'] ?? m['id'] ?? ''}',
        subtitleOf: (m) => 'Net Pay: ${m['net_pay'] ?? 0} | Gross: ${m['gross_pay'] ?? 0}',
        statusOf: (m) => (m['status'] ?? 'draft').toString(),
      ),
    ),
    _NavItem(
      label: 'Recruitment',
      icon: Icons.work_outline,
      permission: 'recruitment:read',
      builder: (api) => GenericListScreen(
        loader: api.listJobOpenings,
        emptyTitle: 'No job openings',
        titleOf: (m) => (m['title'] ?? 'Opening').toString(),
        subtitleOf: (m) => 'Headcount: ${m['headcount'] ?? 1}',
        statusOf: (m) => (m['status'] ?? 'open').toString(),
      ),
    ),
    _NavItem(
      label: 'Expenses',
      icon: Icons.receipt_long_outlined,
      permission: 'expense:read',
      builder: (api) => GenericListScreen(
        loader: api.listExpenseClaims,
        emptyTitle: 'No expense claims',
        titleOf: (m) => '${m['claim_number'] ?? ''} ${m['title'] ?? ''}'.trim(),
        subtitleOf: (m) => 'Claimed: ${m['total_claimed_amount'] ?? 0}',
        statusOf: (m) => (m['status'] ?? 'draft').toString(),
      ),
    ),
    _NavItem(
      label: 'Training',
      icon: Icons.school_outlined,
      permission: 'training:read',
      builder: (api) => GenericListScreen(
        loader: api.listTrainingPrograms,
        emptyTitle: 'No training programs',
        titleOf: (m) => (m['title'] ?? 'Program').toString(),
        subtitleOf: (m) => 'Duration: ${m['duration_hours'] ?? 0}h',
        statusOf: (m) => (m['is_active'] == true) ? 'active' : 'closed',
      ),
    ),
    _NavItem(
      label: 'Notifications',
      icon: Icons.notifications_outlined,
      permission: 'notifications:read',
      builder: (api) => GenericListScreen(
        loader: api.listNotifications,
        emptyTitle: 'No notifications',
        titleOf: (m) => (m['title'] ?? 'Notification').toString(),
        subtitleOf: (m) => (m['body'] ?? '').toString(),
        statusOf: (m) => (m['status'] ?? 'sent').toString(),
      ),
    ),
  ];

  List<_NavItem> get _visibleItems {
    final s = widget.api.session;
    if (s == null) return [];
    final filtered = _allItems.where((i) => s.hasPermission(i.permission)).toList();
    return filtered.isEmpty ? [_allItems[2]] : filtered;
  }

  @override
  void initState() {
    super.initState();
    _loadCompanies();
  }

  Future<void> _loadCompanies() async {
    try {
      final rows = await widget.api.listCompanies();
      if (!mounted) return;
      setState(() {
        _companies = rows.whereType<Map<String, dynamic>>().toList();
        if (widget.api.session?.companyId == null && _companies.isNotEmpty) {
          widget.api.session?.companyId = _companies.first['id']?.toString();
        }
      });
    } catch (_) {}
  }

  Future<void> _logout() async {
    final ok = await showRukunoConfirmDialog(
      context,
      title: 'Sign Out',
      message: 'Are you sure you want to end your Rukuno session?',
      confirmLabel: 'Sign Out',
    );
    if (!ok) return;
    await widget.api.logout();
    if (mounted) widget.onLoggedOut();
  }

  @override
  Widget build(BuildContext context) {
    final items = _visibleItems;
    final safeIdx = _index >= items.length ? 0 : _index;
    final current = items[safeIdx];
    final isWide = MediaQuery.of(context).size.width >= 900;

    final navList = ListView(
      children: [
        const Padding(
          padding: EdgeInsets.fromLTRB(16, 20, 16, 12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(RukunoTheme.brandName, style: TextStyle(fontSize: 20, fontWeight: FontWeight.w800, color: RukunoTheme.primary)),
              Text(RukunoTheme.tagline, style: TextStyle(fontSize: 11, color: RukunoTheme.accent)),
            ],
          ),
        ),
        const Divider(height: 1),
        for (int i = 0; i < items.length; i++)
          ListTile(
            leading: Icon(items[i].icon, color: i == safeIdx ? RukunoTheme.primary : RukunoTheme.textMuted),
            title: Text(items[i].label, style: TextStyle(fontWeight: i == safeIdx ? FontWeight.w700 : FontWeight.w500)),
            selected: i == safeIdx,
            onTap: () {
              setState(() => _index = i);
              if (!isWide) Navigator.pop(context);
            },
          ),
      ],
    );

    return Scaffold(
      drawer: isWide ? null : Drawer(child: navList),
      appBar: AppBar(
        title: Text('Rukuno / ${current.label}', style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w600)),
        actions: [
          if (_companies.isNotEmpty)
            DropdownButtonHideUnderline(
              child: DropdownButton<String>(
                value: widget.api.session?.companyId,
                items: _companies
                    .map((c) => DropdownMenuItem<String>(
                          value: c['id']?.toString(),
                          child: Text((c['name'] ?? c['code'] ?? 'Company').toString()),
                        ))
                    .toList(),
                onChanged: (v) => setState(() => widget.api.session?.companyId = v),
              ),
            ),
          const SizedBox(width: 8),
          IconButton(
            tooltip: 'Sign Out',
            icon: const Icon(Icons.logout),
            onPressed: _logout,
          ),
        ],
      ),
      body: Row(
        children: [
          if (isWide)
            Container(
              width: 240,
              decoration: const BoxDecoration(
                border: Border(right: BorderSide(color: RukunoTheme.border)),
              ),
              child: Material(color: Colors.white, child: navList),
            ),
          Expanded(
            child: KeyedSubtree(
              key: ValueKey('${current.label}-${widget.api.session?.companyId}'),
              child: current.builder(widget.api),
            ),
          ),
        ],
      ),
    );
  }
}
