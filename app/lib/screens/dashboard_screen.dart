import 'dart:async';
import 'dart:math' as math;

import 'package:intl/intl.dart';
import 'package:material_ui/material_ui.dart';

import '../language.dart';
import '../services/api_client.dart';
import '../theme/rukuno_theme.dart';
import '../widgets/record_list.dart';
import '../widgets/rukuno_components.dart';
import 'module_screens.dart';

part 'work_week.dart';

const _navy = RukunoTheme.textPrimary;
const _blue = RukunoTheme.accent;
const _heading = TextStyle(fontSize: 16, fontWeight: FontWeight.w700);
const _gap = SizedBox(height: 14, width: 14);

class DashboardScreen extends StatefulWidget {
  final RukunoApiClient api;
  final ValueChanged<String> open;
  final String? company;
  const DashboardScreen({
    super.key,
    required this.api,
    required this.open,
    this.company,
  });

  @override
  State<DashboardScreen> createState() => _DashboardScreenState();
}

class _DashboardScreenState extends State<DashboardScreen> {
  late Future<Item> _future = _load();

  Future<Item> _load() async {
    final api = widget.api;
    final can = api.session!.companyCan;
    if (!can('reports:read')) return {};
    final details = <String, dynamic>{};
    Future<void> optional(String key, Future<List<dynamic>> request) async {
      try {
        details[key] = await request.timeout(const Duration(seconds: 10));
      } catch (error) {
        details['warning'] = userMessage(error);
      }
    }

    await Future.wait([
      api.getAnalyticsOverview().then((report) => details.addAll(report)),
      if (can('org:read')) optional('departments', api.listDepartments()),
      if (can('recruitment:read')) optional('openings', api.listJobOpenings()),
      if (can('employees:read'))
        optional('onboarding', api.listEmployees(status: 'onboarding')),
    ]);
    return details;
  }

  Future<void> _reload() async {
    setState(() => _future = _load());
    await _future.then<void>(
      (_) {},
      onError: (_) {},
    ); // Errors render in the builder.
  }

  @override
  Widget build(BuildContext context) => FutureBuilder(
    future: _future,
    builder: (context, snap) {
      if (snap.hasError) {
        return RukunoEmptyState(
          title: 'Could not load dashboard',
          subtitle: context.tr(userMessage(snap.error!)),
          onRetry: _reload,
        );
      }
      if (!snap.hasData) return const RukunoLoadingState();
      final data = snap.data!;
      final session = widget.api.session!;
      final can = session.hasPermission;
      final showReports = session.companyCan('reports:read');
      final name = session.fullName.trim();
      List<Item> rows(String key) => (data[key] as List? ?? []).cast<Item>();
      int count(String key, [String field = 'total']) =>
          rows(key)
              .fold(0, (sum, row) => sum + (row[field] as num? ?? 0).toInt());
      final staff = count('headcount');
      final jobs = rows('openings');
      final newPeople = rows('onboarding')
          .where((e) => e['status'] == 'onboarding')
          .take(4)
          .toList();
      final year = DateTime.now().toUtc().year;
      VoidCallback? link(String permission, String target) =>
          can(permission) ? () => widget.open(target) : null;
      final counters = [
        RukunoKpiCard(
          label: 'Employees',
          value: '$staff',
          icon: Icons.people_outline,
          color: RukunoTheme.primary,
          onTap: link('employees:read', 'Employees'),
        ),
        if (data.containsKey('openings'))
          RukunoKpiCard(
            label: 'Openings',
            value: jobs.length == 50 ? '50+' : '${jobs.length}',
            icon: Icons.work_outline,
            color: RukunoTheme.primary,
            onTap: () => widget.open('Recruitment'),
          ),
        if (data.containsKey('departments'))
          RukunoKpiCard(
            label: 'Departments',
            value: '${rows('departments').length}',
            icon: Icons.account_tree_outlined,
            color: RukunoTheme.primary,
            onTap: () => widget.open('Organization'),
          ),
      ];
      final metrics = [
        (
          context.tr('Applications'),
          count('recruitment'),
          _navy,
          link('recruitment:read', 'Recruitment'),
        ),
        (
          context.tr('Reviews'),
          count('performance'),
          _blue,
          link('performance:read', 'Performance'),
        ),
        (
          '${context.tr('Attendance')} $year',
          count('attendance'),
          RukunoTheme.tint,
          link('attendance:read', 'Attendance & ESS'),
        ),
        (
          '${context.tr('Leave')} $year',
          count('leave', 'total_applications'),
          Colors.transparent,
          link('leave:read', 'Leave'),
        ),
      ];
      final insights = [
        (
          context.tr('Finalized runs'),
          data['payroll']?['total_runs'] ?? 0,
          Icons.payments_outlined,
          link('payroll:read', 'Payroll & Slips'),
        ),
        (
          context.tr('Expense claims'),
          count('expenses', 'total_claims'),
          Icons.receipt_long_outlined,
          link('expense:read', 'Expenses'),
        ),
        (
          context.tr('Training enrollments'),
          count('training', 'total_enrollments'),
          Icons.school_outlined,
          link('training:read', 'Training'),
        ),
        (
          '${context.tr('Late minutes')} $year',
          count('attendance', 'total_late_minutes'),
          Icons.schedule,
          link('attendance:read', 'Attendance & ESS'),
        ),
      ];
      final profile = DecoratedBox(
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(24),
          image: const DecorationImage(
            image: AssetImage('assets/workspace.jpg'),
            fit: BoxFit.cover,
            alignment: Alignment(0, -.45),
          ),
        ),
        child: Container(
          constraints: const BoxConstraints(minHeight: 222),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(24),
            gradient: const LinearGradient(
              begin: Alignment.topCenter,
              end: Alignment.bottomCenter,
              colors: [Colors.transparent, Color(0xF4062549)],
              stops: [.4, 1],
            ),
          ),
          alignment: Alignment.bottomLeft,
          padding: const EdgeInsets.all(18),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                name.isEmpty ? session.email : name,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  color: Colors.white,
                  fontSize: 20,
                  fontWeight: FontWeight.w700,
                ),
              ),
              if (widget.company != null || name.isNotEmpty)
                Text(
                  widget.company ?? session.email,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(color: Colors.white, fontSize: 12),
                ),
            ],
          ),
        ),
      );
      final summary = _Panel(
        padding: 8,
        child: Column(
          children: [
            for (final (label, value, icon, action) in insights)
              ListTile(
                onTap: action,
                minTileHeight: 57,
                contentPadding: const EdgeInsets.symmetric(horizontal: 10),
                leading: Icon(icon, size: 19, color: RukunoTheme.primary),
                minLeadingWidth: 20,
                horizontalTitleGap: 10,
                title: Text(
                  label,
                  style: const TextStyle(
                    fontWeight: FontWeight.w600,
                    fontSize: 13,
                  ),
                ),
                trailing: Text('$value', style: _heading),
              ),
          ],
        ),
      );
      final status = staff == 0 ? null : _Status(rows('headcount'), staff);
      final shortcuts = [
        if (can('approval:act')) ('Approvals', Icons.task_alt),
        if (can('attendance:read')) ('Attendance & ESS', Icons.schedule),
        if (can('leave:read')) ('Leave', Icons.event_available_outlined),
        ('Notifications', Icons.notifications_outlined),
      ];
      final side = _Panel(
        dark: true,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _Title(
              newPeople.isEmpty
                  ? context.tr('Quick access')
                  : context.tr('Onboarding'),
              dark: true,
              action: newPeople.isEmpty ? null : () => widget.open('Employees'),
            ),
            for (final person in newPeople)
              _DarkLink(
                title: employeeName(person),
                subtitle: person['hire_date'] == null
                    ? person['employee_number']
                    : context.tr(
                        'Joined {value}',
                        context.displayDate(person['hire_date']),
                      ),
                icon: Icons.person_outline,
                onTap: () => showEmployeeProfile(context, person, session),
              ),
            if (newPeople.isEmpty)
              for (final (target, icon) in shortcuts)
                _DarkLink(
                  title: context.tr(target),
                  icon: icon,
                  onTap: () => widget.open(target),
                ),
            if (newPeople.isNotEmpty && can('approval:act'))
              _DarkLink(
                title: context.tr('Approval inbox'),
                icon: Icons.task_alt,
                onTap: () => widget.open('Approvals'),
              ),
          ],
        ),
      );
      final hiring = rows('recruitment').isEmpty && jobs.isEmpty
          ? null
          : _Hiring(
              rows('recruitment'),
              jobs,
              link('recruitment:read', 'Recruitment'),
            );
      final personal =
          can('attendance:read') && session.employeeId?.isNotEmpty == true;
      return LayoutBuilder(
        builder: (context, box) {
          final width = box.maxWidth;
          final small = width < 650;
          final largeText = MediaQuery.textScalerOf(context).scale(14) > 17;
          final desktop = width >= 1060 && !largeText;
          final kpis = Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [for (final c in counters) Expanded(child: c)],
          );
          final perLine = small || largeText ? 2 : 4;
          final pills = Column(
            children: [
              for (int i = 0; i < metrics.length; i += perLine)
                Row(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    for (final (label, value, color, action)
                        in metrics.skip(i).take(perLine))
                      Expanded(
                        flex: perLine == 4 && color == RukunoTheme.tint ? 2 : 1,
                        child: Padding(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 5,
                            vertical: 4,
                          ),
                          child: InkWell(
                            onTap: action,
                            borderRadius: BorderRadius.circular(15),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  label,
                                  style: const TextStyle(
                                    fontSize: 12,
                                    fontWeight: FontWeight.w600,
                                  ),
                                ),
                                const SizedBox(height: 8),
                                Container(
                                  width: double.infinity,
                                  padding: const EdgeInsets.symmetric(
                                    horizontal: 15,
                                    vertical: 7,
                                  ),
                                  decoration: BoxDecoration(
                                    color: color,
                                    borderRadius: BorderRadius.circular(18),
                                    border: color == Colors.transparent
                                        ? Border.all(
                                            color: const Color(0xFFACC6DF),
                                          )
                                        : null,
                                  ),
                                  child: Text(
                                    '$value',
                                    style: TextStyle(
                                      fontWeight: FontWeight.w700,
                                      color: color == _navy || color == _blue
                                          ? Colors.white
                                          : _navy,
                                    ),
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ),
                      ),
                  ],
                ),
            ],
          );
          final middle = personal
              ? _WorkWeek(
                  api: widget.api,
                  employeeId: session.employeeId!,
                  onOpen: () => widget.open('Attendance & ESS'),
                  alongside: hiring,
                  stacked: small || largeText,
                  key: ObjectKey(_future),
                )
              : hiring;
          Widget stack(List<Widget?> items) => Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            spacing: 14,
            children: items.nonNulls.toList(),
          );
          return RefreshIndicator(
            onRefresh: _reload,
            child: ListView(
              physics: const AlwaysScrollableScrollPhysics(),
              padding: EdgeInsets.fromLTRB(
                small ? 16 : 26,
                small ? 10 : 18,
                small ? 16 : 26,
                26,
              ),
              children: [
                Row(
                  children: [
                    Expanded(
                      child: Text.rich(
                        TextSpan(
                          children: [
                            TextSpan(text: context.tr('Welcome in, ')),
                            TextSpan(
                              text: name.isEmpty
                                  ? 'Rukuno'
                                  : name.split(' ').first,
                              style: const TextStyle(color: Color(0xFF0A54AE)),
                            ),
                          ],
                        ),
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: small ? 26 : 40,
                          letterSpacing: -1.2,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ),
                    IconButton(
                      tooltip: context.tr('Refresh dashboard'),
                      onPressed: _reload,
                      icon: const Icon(Icons.refresh, size: 20),
                    ),
                  ],
                ),
                const SizedBox(height: 12),
                if (!showReports && (small || largeText))
                  stack([middle, side])
                else if (!showReports)
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Expanded(flex: 2, child: stack([profile, side])),
                      _gap,
                      if (middle != null) Expanded(flex: 3, child: middle),
                    ],
                  )
                else ...[
                  if (desktop)
                    Row(
                      children: [
                        Expanded(flex: 6, child: pills),
                        const Spacer(),
                        Expanded(flex: 4, child: kpis),
                      ],
                    )
                  else ...[
                    kpis,
                    const SizedBox(height: 8),
                    pills,
                  ],
                  if (data['warning'] != null)
                    Text(
                      "${context.tr('Some panels could not load.')} ${context.tr(data['warning'])}",
                    ),
                  const SizedBox(height: 18),
                  if (desktop)
                    Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Expanded(
                          child: stack([
                            SizedBox(height: 266, child: profile),
                            summary,
                          ]),
                        ),
                        if (middle != null) ...[
                          _gap,
                          Expanded(flex: personal ? 2 : 1, child: middle),
                        ],
                        _gap,
                        Expanded(child: stack([status, side])),
                      ],
                    )
                  else if (!small && !largeText)
                    stack([
                      Row(
                        children: [
                          Expanded(child: profile),
                          _gap,
                          Expanded(child: summary),
                        ],
                      ),
                      middle,
                      Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          if (status != null) ...[
                            Expanded(child: status),
                            _gap,
                          ],
                          Expanded(child: side),
                        ],
                      ),
                    ])
                  else
                    stack([profile, middle, status, side, summary]),
                ],
              ],
            ),
          );
        },
      );
    },
  );
}

class _Panel extends StatelessWidget {
  final Widget child;
  final bool dark;
  final double padding;
  const _Panel({required this.child, this.dark = false, this.padding = 18});
  @override
  Widget build(BuildContext context) => Material(
    borderRadius: BorderRadius.circular(24),
    color: dark ? const Color(0xFF0D345F) : Colors.white,
    child: Padding(padding: EdgeInsets.all(padding), child: child),
  );
}

class _Title extends StatelessWidget {
  final String title;
  final VoidCallback? action;
  final bool dark;
  const _Title(this.title, {this.action, this.dark = false});
  @override
  Widget build(BuildContext context) => Row(
    children: [
      Expanded(
        child: Text(
          title,
          style: _heading.copyWith(color: dark ? Colors.white : _navy),
        ),
      ),
      if (action != null)
        IconButton(
          tooltip: context.tr('Open {value}', title),
          onPressed: action,
          icon: Icon(
            Icons.north_east,
            color: dark ? Colors.white : _navy,
            size: 18,
          ),
        ),
    ],
  );
}

class _DarkLink extends StatelessWidget {
  final String title;
  final String? subtitle;
  final IconData icon;
  final VoidCallback onTap;
  const _DarkLink({
    required this.title,
    this.subtitle,
    required this.icon,
    required this.onTap,
  });
  @override
  Widget build(BuildContext context) => ListTile(
    contentPadding: EdgeInsets.zero,
    onTap: onTap,
    minTileHeight: 68,
    horizontalTitleGap: 12,
    leading: CircleAvatar(
      backgroundColor: Colors.white,
      radius: 17,
      child: Icon(icon, size: 18, color: _navy),
    ),
    title: Text(
      title,
      maxLines: 2,
      overflow: TextOverflow.ellipsis,
      style: const TextStyle(
        color: Colors.white,
        fontSize: 13,
        fontWeight: FontWeight.w600,
      ),
    ),
    subtitle: subtitle == null
        ? null
        : Text(
            subtitle!,
            style: const TextStyle(color: Color(0xFFD7EBFF), fontSize: 11),
          ),
    trailing: const Icon(
      Icons.chevron_right,
      color: Color(0xFF89C9FF),
      size: 18,
    ),
  );
}

class _Status extends StatelessWidget {
  final List<Item> rows;
  final int total;
  const _Status(this.rows, this.total);
  @override
  Widget build(BuildContext context) {
    final sorted = rows.toList()
      ..sort((a, b) => b['total'].compareTo(a['total']));
    const colors = [_blue, _navy, Color(0xFF087F8C), Color(0xFF52799B)];
    return _Panel(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(context.tr('Employee status'), style: _heading),
          const SizedBox(height: 20),
          Row(
            children: [
              for (final (i, row) in sorted.indexed)
                Expanded(
                  flex: row['total'],
                  child: Container(
                    height: 34,
                    decoration: BoxDecoration(
                      color: colors[i % colors.length],
                      borderRadius: BorderRadius.circular(10),
                    ),
                  ),
                ),
            ],
          ),
          const SizedBox(height: 12),
          Wrap(
            spacing: 14,
            runSpacing: 6,
            children: [
              for (final (i, row) in sorted.indexed)
                Text(
                  '${context.tr(readable(row['status']))} ${(row['total'] * 100 / total).round()}%',
                  style: TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w700,
                    color: i == 0
                        ? RukunoTheme.primary
                        : colors[i % colors.length],
                  ),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _Hiring extends StatelessWidget {
  final List<Item> stages;
  final List<Item> jobs;
  final VoidCallback? action;
  const _Hiring(this.stages, this.jobs, this.action);
  @override
  Widget build(BuildContext context) {
    final counts = {
      for (final row in stages) row['stage']: row['total'] as int,
    };
    final bars = {
      if (jobs.isNotEmpty && jobs.length < 50) 'Jobs': jobs.length,
      'Applied': counts['applied'] ?? 0,
      'Review':
          (counts['screening'] ?? 0) +
          (counts['interview'] ?? 0) +
          (counts['technical'] ?? 0),
      'Offer': counts['offer'] ?? 0,
      'Hired': counts['hired'] ?? 0,
    };
    final max = math.max(1, bars.values.reduce(math.max));
    return _Panel(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _Title(context.tr('Hiring progress'), action: action),
          Text(
            context.tr('{value} hired', bars['Hired']),
            style: const TextStyle(fontSize: 25, fontWeight: FontWeight.w600),
          ),
          Text(
            context.tr(
              '{value} applications',
              counts.values.fold<int>(0, (a, b) => a + b),
            ),
            style: const TextStyle(color: RukunoTheme.textMuted, fontSize: 12),
          ),
          const SizedBox(height: 12),
          Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              for (final e in bars.entries)
                Expanded(
                  child: Column(
                    children: [
                      Text(
                        '${e.value}',
                        style: const TextStyle(
                          color: RukunoTheme.primary,
                          fontWeight: FontWeight.w700,
                          fontSize: 12,
                        ),
                      ),
                      const SizedBox(height: 4),
                      Container(
                        height: 72 * e.value / max + 2,
                        width: 10,
                        decoration: BoxDecoration(
                          borderRadius: BorderRadius.circular(10),
                          color: e.value == 0 ? RukunoTheme.tint : _blue,
                        ),
                      ),
                      const SizedBox(height: 7),
                      FittedBox(
                        fit: BoxFit.scaleDown,
                        child: Text(
                          context.tr(e.key),
                          style: const TextStyle(
                            fontSize: 11,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
            ],
          ),
        ],
      ),
    );
  }
}
