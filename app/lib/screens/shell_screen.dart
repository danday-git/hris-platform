import 'package:material_ui/material_ui.dart';

import '../language.dart';
import '../services/api_client.dart';
import '../theme/rukuno_theme.dart';
import '../widgets/rukuno_components.dart';
import 'advanced_screens.dart';
import 'dashboard_screen.dart';
import 'module_screens.dart';

class ShellScreen extends StatefulWidget {
  final RukunoApiClient api;
  final ValueChanged<String> onLanguage;
  final VoidCallback onLoggedOut;
  const ShellScreen({
    super.key,
    required this.api,
    required this.onLanguage,
    required this.onLoggedOut,
  });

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
      if (mounted) {
        showRukunoToast(context, context.tr(userMessage(e)), isError: true);
      }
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
      if (mounted) {
        showRukunoToast(context, context.tr(userMessage(e)), isError: true);
      }
    } finally {
      if (mounted) setState(() => _switching = false);
    }
  }

  Future<void> _logout() async {
    if (!await showRukunoConfirmDialog(
          context,
          title: context.tr('Sign out?'),
          message: context.tr('This ends your Rukuno session on this device.'),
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
      if (session.companyCan('reports:read') ||
          (can('attendance:read') && session.employeeId?.isNotEmpty == true))
        'Dashboard': (
          Icons.grid_view_rounded,
          DashboardScreen(
            api: api,
            open: _open,
            company: _companies[session.companyId] ?? session.companyName,
          ),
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
      if (session.companyCan('org:read'))
        'Organization': (
          Icons.account_tree_outlined,
          OrganizationScreen(api: api),
        ),
      if (can('employees:read') &&
          !session.companyCan('employees:read') &&
          session.employeeId != null)
        'My profile': (
          Icons.person_outline,
          EmployeesScreen(api: api, personal: true),
        ),
      if (session.companyCan('employees:read'))
        'Employees': (Icons.people_outline, EmployeesScreen(api: api)),
      if (session.companyCan('recruitment:read'))
        'Recruitment': (Icons.work_outline, RecruitmentScreen(api: api)),
      if (session.companyCan('performance:read'))
        'Performance': (Icons.trending_up, PerformanceScreen(api: api)),
      if (session.companyCan('training:read'))
        'Training': (Icons.school_outlined, TrainingScreen(api: api)),
      if (can('payroll:read') &&
          !session.companyCan('payroll:read') &&
          session.employeeId != null)
        'My payslips': (Icons.receipt_outlined, PayrollScreen(api: api)),
      if (session.companyCan('payroll:read'))
        'Payroll & Slips': (Icons.payments_outlined, PayrollScreen(api: api)),
      if (can('expense:read'))
        'Expenses': (Icons.receipt_long_outlined, ExpenseScreen(api: api)),
      if (session.companyCan('documents:read'))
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
    final wide =
        width >= 900 && MediaQuery.textScalerOf(context).scale(14) <= 20;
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
        _companies[id] ??
        (id == session.companyId ? session.companyName : null) ??
        context.tr('Company {value}', id.split('-').first);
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
                    hint: Text(context.tr('Select company')),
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
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 10),
              child: company,
            ),
            for (final group in const {
              'Workspace': [
                'Dashboard',
                'My profile',
                'My payslips',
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
                    context.tr(group.key).toUpperCase(),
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
                        context.tr(label),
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
    void menu() => _scaffold.currentState?.openDrawer();
    final actions = [
      LanguageMenu(widget.onLanguage),
      if (wide && companyIds.isNotEmpty)
        PopupMenuButton<String>(
          tooltip: session.companyId == null
              ? context.tr('Select company')
              : companyName(session.companyId!),
          icon: const Icon(Icons.domain_outlined),
          onSelected: _switch,
          itemBuilder: (_) => [
            for (final id in companyIds)
              CheckedPopupMenuItem(
                value: id,
                checked: id == session.companyId,
                child: Text(companyName(id)),
              ),
          ],
        ),
      IconButton(
        tooltip: context.tr('Notifications'),
        icon: Icon(pages['Notifications']!.$1),
        onPressed: () => _open('Notifications'),
      ),
      PopupMenuButton<String>(
        tooltip: context.tr('Account menu'),
        onSelected: (_) => _logout(),
        itemBuilder: (_) => [
          PopupMenuItem(
            enabled: false,
            child: Text(name.isEmpty ? session.email : name),
          ),
          const PopupMenuDivider(),
          PopupMenuItem(value: 'logout', child: Text(context.tr('Sign out'))),
        ],
        child: Padding(
          padding: const EdgeInsets.all(8),
          child: CircleAvatar(
            backgroundColor: RukunoTheme.tint,
            radius: 17,
            child: Text(
              name.isEmpty ? 'R' : name.characters.first.toUpperCase(),
            ),
          ),
        ),
      ),
    ];
    final home = current == 'Dashboard';
    return Scaffold(
      key: _scaffold,
      drawer: Drawer(child: sidebar),
      backgroundColor: const Color(0xFFDCEBF9),
      body: SafeArea(
        child: Padding(
          padding: EdgeInsets.all(wide ? 16 : 0),
          child: DecoratedBox(
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(wide ? 30 : 0),
              boxShadow: wide
                  ? const [
                      BoxShadow(
                        color: Color(0x17092B51),
                        blurRadius: 18,
                        offset: Offset(0, 5),
                      ),
                    ]
                  : null,
              gradient: const LinearGradient(
                begin: Alignment.topLeft,
                end: Alignment.bottomRight,
                colors: [
                  Color(0xFFE8F3FF),
                  RukunoTheme.surface,
                  Color(0xFFEFF9FF),
                ],
              ),
            ),
            child: ClipRRect(
              borderRadius: BorderRadius.circular(wide ? 30 : 0),
              child: Center(
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 1480),
                  child: Column(
                    children: [
                      if (wide)
                        Padding(
                          padding: const EdgeInsets.fromLTRB(26, 18, 22, 14),
                          child: Row(
                            children: [
                              const SizedBox(
                                width: 214,
                                child: RukunoBrand(showTagline: true),
                              ),
                              Expanded(
                                child: _TopNavigation(
                                  pages.keys,
                                  current,
                                  _open,
                                  menu,
                                ),
                              ),
                              const SizedBox(width: 12),
                              Material(
                                color: Colors.white70,
                                borderRadius: BorderRadius.circular(40),
                                child: Row(children: actions),
                              ),
                            ],
                          ),
                        )
                      else
                        AppBar(
                          primary: false,
                          backgroundColor: Colors.transparent,
                          leading: IconButton(
                            tooltip: context.tr('Open menu'),
                            icon: const Icon(Icons.menu_rounded),
                            onPressed: menu,
                          ),
                          titleSpacing: 0,
                          title: home
                              ? const RukunoBrand()
                              : Text(
                                  current == 'Attendance & ESS'
                                      ? context.tr('Attendance')
                                      : context.tr(current),
                                  overflow: TextOverflow.ellipsis,
                                ),
                          actions: actions,
                        ),
                      if (wide && !home)
                        Padding(
                          padding: const EdgeInsets.fromLTRB(26, 6, 26, 18),
                          child: Align(
                            alignment: Alignment.centerLeft,
                            child: Text(
                              context.tr(current),
                              key: const Key('module-title'),
                              style: Theme.of(context).textTheme.headlineSmall!
                                  .copyWith(fontWeight: FontWeight.w700),
                            ),
                          ),
                        ),
                      Expanded(
                        key: ValueKey((session.companyId, current)),
                        child: pages[current]!.$2,
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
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
                    label: context.tr(entry.value),
                  ),
                if (more)
                  NavigationDestination(
                    icon: Icon(Icons.more_horiz),
                    label: context.tr('More'),
                  ),
              ],
            ),
    );
  }
}

class _TopNavigation extends StatelessWidget {
  final Iterable<String> pages;
  final String current;
  final ValueChanged<String> open;
  final VoidCallback menu;
  const _TopNavigation(this.pages, this.current, this.open, this.menu);

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    builder: (context, box) {
      final style = Theme.of(context).textTheme.labelLarge!
          .copyWith(fontWeight: FontWeight.w700, fontSize: 13);
      double pillWidth(String label) {
        final painter = TextPainter(
          text: TextSpan(text: context.tr(label), style: style),
          textDirection: Directionality.of(context),
          textScaler: MediaQuery.textScalerOf(context),
        )..layout();
        final width = painter.width.ceilToDouble() + 30;
        painter.dispose();
        return width;
      }

      var remaining = box.maxWidth - 8 - pillWidth('More');
      final links = <MapEntry<String, String>>[];
      for (final link in const {
        'Dashboard': 'Dashboard',
        'My profile': 'My profile',
        'My payslips': 'My payslips',
        'Employees': 'People',
        'Recruitment': 'Hiring',
        'Attendance & ESS': 'Attendance',
        'Leave': 'Leave',
        'Payroll & Slips': 'Payroll',
        'Performance': 'Reviews',
      }.entries) {
        if (!pages.contains(link.key)) continue;
        remaining -= pillWidth(link.value);
        if (remaining < 0) break;
        links.add(link);
      }
      Widget pill(String label, bool active, VoidCallback action) => TextButton(
        style: TextButton.styleFrom(
          backgroundColor: active ? RukunoTheme.primary : Colors.transparent,
          foregroundColor: active ? Colors.white : RukunoTheme.textPrimary,
          minimumSize: const Size(0, 44),
          padding: const EdgeInsets.symmetric(horizontal: 14),
          textStyle: style,
          shape: const StadiumBorder(),
        ),
        onPressed: action,
        child: Text(context.tr(label)),
      );
      return Align(
        alignment: Alignment.centerRight,
        child: Material(
          color: Colors.white,
          shape: const StadiumBorder(),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                for (final link in links)
                  pill(link.value, link.key == current, () => open(link.key)),
                Tooltip(
                  message: context.tr('Open menu'),
                  child: pill(
                    'More',
                    !links.any((e) => e.key == current),
                    menu,
                  ),
                ),
              ],
            ),
          ),
        ),
      );
    },
  );
}
