import 'package:flutter/material.dart';
import '../services/api_client.dart';
import '../theme/rukuno_theme.dart';
import '../widgets/rukuno_components.dart';
import 'advanced_screens.dart';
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
      label: 'Organization',
      icon: Icons.apartment_outlined,
      permission: 'org:read',
      builder: (api) => OrganizationScreen(api: api),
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
      builder: (api) => LeaveScreen(api: api),
    ),
    _NavItem(
      label: 'Approvals',
      icon: Icons.task_alt_outlined,
      permission: 'approval:act',
      builder: (api) => ApprovalInboxScreen(api: api),
    ),
    _NavItem(
      label: 'Payroll & Slips',
      icon: Icons.payments_outlined,
      permission: 'payroll:read',
      builder: (api) => PayrollScreen(api: api),
    ),
    _NavItem(
      label: 'Recruitment',
      icon: Icons.work_outline,
      permission: 'recruitment:read',
      builder: (api) => RecruitmentScreen(api: api),
    ),
    _NavItem(
      label: 'Performance',
      icon: Icons.trending_up_outlined,
      permission: 'performance:read',
      builder: (api) => PerformanceScreen(api: api),
    ),
    _NavItem(
      label: 'Expenses',
      icon: Icons.receipt_long_outlined,
      permission: 'expense:read',
      builder: (api) => ExpenseScreen(api: api),
    ),
    _NavItem(
      label: 'Documents',
      icon: Icons.folder_outlined,
      permission: 'documents:read',
      builder: (api) => DocumentsScreen(api: api),
    ),
    _NavItem(
      label: 'Training',
      icon: Icons.school_outlined,
      permission: 'training:read',
      builder: (api) => TrainingScreen(api: api),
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
    return filtered.isEmpty ? [_allItems[3]] : filtered;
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
          widget.api.saveSession();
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

    final companySwitcher = _companies.isEmpty
        ? null
        : DropdownButtonHideUnderline(
            child: DropdownButton<String>(
              isExpanded: !isWide,
              value: _companies.any((c) => c['id']?.toString() == widget.api.session?.companyId)
                  ? widget.api.session?.companyId
                  : _companies.first['id']?.toString(),
              items: _companies
                  .map((c) => DropdownMenuItem<String>(
                        value: c['id']?.toString(),
                        child: Text(
                          (c['name'] ?? c['code'] ?? 'Company').toString(),
                          overflow: TextOverflow.ellipsis,
                        ),
                      ))
                  .toList(),
              onChanged: (v) {
                setState(() => widget.api.session?.companyId = v);
                widget.api.saveSession();
              },
            ),
          );

    final navList = ListView(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 20, 16, 12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text(RukunoTheme.brandName, style: TextStyle(fontSize: 20, fontWeight: FontWeight.w800, color: RukunoTheme.primary)),
              const Text(RukunoTheme.tagline, style: TextStyle(fontSize: 11, color: RukunoTheme.accent)),
              if (!isWide && companySwitcher != null) ...[
                const SizedBox(height: 12),
                Container(
                  padding: const EdgeInsets.symmetric(horizontal: 10),
                  decoration: BoxDecoration(
                    color: RukunoTheme.surface,
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(color: RukunoTheme.border),
                  ),
                  child: companySwitcher,
                ),
              ],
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

    final quickMobileLabels = ['Dashboard', 'Employees', 'Attendance & ESS', 'Leave', 'Approvals'];
    final mobileNavIndices = <int>[];
    for (final lbl in quickMobileLabels) {
      final idx = items.indexWhere((e) => e.label == lbl);
      if (idx >= 0) mobileNavIndices.add(idx);
    }
    final mobileBarSelected = mobileNavIndices.indexOf(safeIdx);

    return Scaffold(
      drawer: isWide ? null : Drawer(child: SafeArea(child: navList)),
      appBar: AppBar(
        title: Text(
          isWide ? 'Rukuno / ${current.label}' : current.label,
          overflow: TextOverflow.ellipsis,
          style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
        ),
        actions: [
          if (isWide && companySwitcher != null) companySwitcher,
          const SizedBox(width: 4),
          IconButton(
            tooltip: 'Sign Out',
            icon: const Icon(Icons.logout),
            onPressed: _logout,
          ),
        ],
      ),
      bottomNavigationBar: (!isWide && mobileNavIndices.length >= 2)
          ? NavigationBar(
              selectedIndex: mobileBarSelected >= 0 ? mobileBarSelected : 0,
              labelBehavior: NavigationDestinationLabelBehavior.alwaysShow,
              onDestinationSelected: (pos) => setState(() => _index = mobileNavIndices[pos]),
              destinations: [
                for (final idx in mobileNavIndices)
                  NavigationDestination(
                    icon: Icon(items[idx].icon),
                    label: items[idx].label == 'Attendance & ESS' ? 'Attendance' : items[idx].label,
                  ),
              ],
            )
          : null,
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
