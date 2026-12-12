import 'package:material_ui/material_ui.dart';

import '../services/api_client.dart';
import '../theme/rukuno_theme.dart';
import '../widgets/rukuno_components.dart';
import 'advanced_screens.dart';
import 'dashboard_screen.dart';
import 'module_screens.dart';

class ShellScreen extends StatefulWidget {
  final RukunoApiClient api;
  final VoidCallback onLoggedOut;
  const ShellScreen({super.key, required this.api, required this.onLoggedOut});

  @override
  State<ShellScreen> createState() => _ShellScreenState();
}

class _ShellScreenState extends State<ShellScreen> {
  final _scaffold = GlobalKey<ScaffoldState>();
  String? _selected;
  Map<String, String> _companies = {};
  bool _switching = false;

  @override
  void initState() {
    super.initState();
    _loadCompanies();
  }

  Future<void> _loadCompanies() async {
    final session = widget.api.session!;
    if (!session.hasPermission('org:read')) return;
    try {
      final rows = await widget.api.listCompanies();
      if (!mounted || widget.api.session != session) return;
      setState(() {
        _companies = {
          for (final row in rows)
            if (session.companyIds.isEmpty ||
                session.companyIds.contains(row['id']))
              row['id'].toString(): row['name'].toString(),
        };
      });
      if (session.companyId == null && _companies.isNotEmpty) {
        await _switch(_companies.keys.first);
      }
    } catch (e) {
      if (mounted) showRukunoToast(context, userMessage(e), isError: true);
    }
  }

  Future<void> _switch(String id) async {
    if (_switching || id == widget.api.session?.companyId) return;
    _scaffold.currentState?.closeDrawer();
    setState(() => _switching = true);
    try {
      await widget.api.loadProfile(id);
      if (mounted) _selected = null;
    } catch (e) {
      if (mounted) showRukunoToast(context, userMessage(e), isError: true);
    } finally {
      if (mounted) setState(() => _switching = false);
    }
  }

  Future<void> _logout() async {
    if (!await showRukunoConfirmDialog(
          context,
          title: 'Sign out?',
          message: 'This ends your Rukuno session on this device.',
          confirmLabel: 'Sign out',
        ) ||
        !mounted) {
      return;
    }
    setState(() => _switching = true);
    await widget.api.logout();
    if (mounted) widget.onLoggedOut();
  }

  void _open(String label) {
    _scaffold.currentState?.closeDrawer();
    FocusManager.instance.primaryFocus?.unfocus();
    setState(() => _selected = label);
  }

  @override
  Widget build(BuildContext context) {
    final api = widget.api;
    final session = api.session;
    if (session == null || _switching) {
      return const Scaffold(body: RukunoLoadingState());
    }
    final can = session.hasPermission;
    final pages = {
      if (can('reports:read'))
        'Dashboard': (
          Icons.grid_view_rounded,
          DashboardScreen(api: api, open: _open),
        ),
      if (can('attendance:read'))
        'Attendance & ESS': (
          Icons.schedule_outlined,
          AttendanceEssScreen(api: api),
        ),
      if (can('leave:read'))
        'Leave': (Icons.event_available_outlined, LeaveScreen(api: api)),
      if (can('approval:act'))
        'Approvals': (Icons.task_alt, ApprovalInboxScreen(api: api)),
      if (can('org:read'))
        'Organization': (
          Icons.account_tree_outlined,
          OrganizationScreen(api: api),
        ),
      if (can('employees:read'))
        'Employees': (Icons.people_outline, EmployeesScreen(api: api)),
      if (can('recruitment:read'))
        'Recruitment': (Icons.work_outline, RecruitmentScreen(api: api)),
      if (can('performance:read'))
        'Performance': (Icons.trending_up, PerformanceScreen(api: api)),
      if (can('training:read'))
        'Training': (Icons.school_outlined, TrainingScreen(api: api)),
      if (can('payroll:read'))
        'Payroll & Slips': (Icons.payments_outlined, PayrollScreen(api: api)),
      if (can('expense:read'))
        'Expenses': (Icons.receipt_long_outlined, ExpenseScreen(api: api)),
      if (can('documents:read'))
        'Documents': (Icons.folder_outlined, DocumentsScreen(api: api)),
      'Notifications': (
        Icons.notifications_outlined,
        NotificationsScreen(api: api),
      ),
    };
    final current = pages.containsKey(_selected)
        ? _selected!
        : pages.keys.first;
    final width = MediaQuery.sizeOf(context).width;
    final wide = width >= 900;
    final compact =
        width < 370 || MediaQuery.textScalerOf(context).scale(12) > 14;
    final quick = {
      'Dashboard': 'Home',
      'Attendance & ESS': 'Time',
      'Leave': 'Leave',
      if (!compact) 'Approvals': 'Inbox',
    }..removeWhere((key, _) => !pages.containsKey(key));
    final more = quick.length < pages.length;
    final companyIds = session.companyIds.isEmpty
        ? _companies.keys
        : session.companyIds;
    String companyName(String id) =>
        _companies[id] ?? 'Company ${id.split('-').first}';
    final company = companyIds.isEmpty
        ? const SizedBox.shrink()
        : Row(
            children: [
              const Icon(Icons.domain, size: 19, color: RukunoTheme.textMuted),
              const SizedBox(width: 8),
              Flexible(
                child: DropdownButtonHideUnderline(
                  child: DropdownButton<String>(
                    isExpanded: true,
                    value: companyIds.contains(session.companyId)
                        ? session.companyId
                        : null,
                    hint: const Text('Select company'),
                    style: Theme.of(context).textTheme.bodyMedium,
                    items: [
                      for (final id in companyIds)
                        DropdownMenuItem(
                          value: id,
                          child: Tooltip(
                            message: companyName(id),
                            child: Text(
                              companyName(id),
                              style: const TextStyle(
                                color: RukunoTheme.textMuted,
                              ),
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                        ),
                    ],
                    icon: companyIds.length == 1
                        ? const SizedBox.shrink()
                        : const Icon(Icons.expand_more),
                    onChanged: companyIds.length == 1
                        ? null
                        : (id) {
                            if (id != null) _switch(id);
                          },
                  ),
                ),
              ),
            ],
          );
    final sidebar = Material(
      color: Colors.white,
      child: SafeArea(
        child: ListView(
          padding: const EdgeInsets.fromLTRB(14, 16, 14, 24),
          children: [
            const Padding(
              padding: EdgeInsets.only(left: 10, bottom: 14),
              child: RukunoBrand(),
            ),
            if (!wide)
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 10),
                child: company,
              ),
            for (final group in const {
              'Workspace': [
                'Dashboard',
                'Attendance & ESS',
                'Leave',
                'Approvals',
                'Notifications',
              ],
              'People': [
                'Organization',
                'Employees',
                'Recruitment',
                'Performance',
                'Training',
              ],
              'Administration': ['Payroll & Slips', 'Expenses', 'Documents'],
            }.entries)
              if (group.value.any(pages.containsKey)) ...[
                Padding(
                  padding: const EdgeInsets.fromLTRB(14, 16, 0, 6),
                  child: Text(
                    group.key.toUpperCase(),
                    style: const TextStyle(
                      color: RukunoTheme.textMuted,
                      fontSize: 11,
                      letterSpacing: 1.4,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
                for (final label in group.value)
                  if (pages.containsKey(label))
                    ListTile(
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(14),
                      ),
                      selected: current == label,
                      selectedTileColor: RukunoTheme.tint,
                      contentPadding: const EdgeInsets.symmetric(
                        horizontal: 14,
                      ),
                      minTileHeight: 48,
                      minLeadingWidth: 22,
                      horizontalTitleGap: 12,
                      leading: Icon(pages[label]!.$1, size: 21),
                      title: Text(
                        label,
                        style: TextStyle(
                          fontSize: 14,
                          fontWeight: current == label
                              ? FontWeight.w700
                              : FontWeight.w500,
                        ),
                      ),
                      onTap: () => _open(label),
                    ),
              ],
          ],
        ),
      ),
    );
    final name = session.fullName.trim();
    return Scaffold(
      key: _scaffold,
      drawer: wide ? null : Drawer(child: sidebar),
      body: Row(
        children: [
          if (wide) ...[
            SizedBox(width: 240, child: sidebar),
            const VerticalDivider(width: 1),
          ],
          Expanded(
            key: const ValueKey('content'),
            child: Column(
              children: [
                AppBar(
                  automaticallyImplyLeading: false,
                  toolbarHeight: wide ? 70 : 58,
                  leading: wide
                      ? null
                      : IconButton(
                          tooltip: 'Open menu',
                          icon: const Icon(Icons.menu_rounded),
                          onPressed: () => _scaffold.currentState?.openDrawer(),
                        ),
                  titleSpacing: wide ? 28 : 0,
                  title: Text(
                    !wide && current == 'Attendance & ESS'
                        ? 'Attendance'
                        : current,
                    overflow: TextOverflow.ellipsis,
                  ),
                  actions: [
                    if (wide) SizedBox(width: 264, child: company),
                    IconButton(
                      tooltip: 'Notifications',
                      icon: Icon(pages['Notifications']!.$1),
                      onPressed: () => _open('Notifications'),
                    ),
                    PopupMenuButton<String>(
                      tooltip: 'Account menu',
                      onSelected: (_) => _logout(),
                      itemBuilder: (_) => [
                        PopupMenuItem(
                          enabled: false,
                          child: Text(name.isEmpty ? session.email : name),
                        ),
                        const PopupMenuDivider(),
                        const PopupMenuItem(
                          value: 'logout',
                          child: Text('Sign out'),
                        ),
                      ],
                      child: Padding(
                        padding: const EdgeInsets.all(8),
                        child: CircleAvatar(
                          backgroundColor: RukunoTheme.tint,
                          radius: 17,
                          child: Text(
                            name.isEmpty
                                ? 'R'
                                : name.characters.first.toUpperCase(),
                          ),
                        ),
                      ),
                    ),
                    SizedBox(width: wide ? 20 : 6),
                  ],
                ),
                Expanded(
                  child: SafeArea(
                    top: false,
                    child: Align(
                      alignment: Alignment.topCenter,
                      child: ConstrainedBox(
                        constraints: const BoxConstraints(maxWidth: 1280),
                        child: KeyedSubtree(
                          key: ValueKey((session.companyId, current)),
                          child: pages[current]!.$2,
                        ),
                      ),
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
      bottomNavigationBar: wide || quick.isEmpty
          ? null
          : NavigationBar(
              height: 68,
              selectedIndex: quick.containsKey(current)
                  ? quick.keys.toList().indexOf(current)
                  : quick.length,
              onDestinationSelected: (i) {
                if (i == quick.length) {
                  _scaffold.currentState?.openDrawer();
                } else {
                  _open(quick.keys.elementAt(i));
                }
              },
              destinations: [
                for (final entry in quick.entries)
                  NavigationDestination(
                    icon: Icon(pages[entry.key]!.$1),
                    label: entry.value,
                  ),
                if (more)
                  const NavigationDestination(
                    icon: Icon(Icons.more_horiz),
                    label: 'More',
                  ),
              ],
            ),
    );
  }
}
