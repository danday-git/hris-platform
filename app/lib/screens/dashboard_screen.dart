import 'package:material_ui/material_ui.dart';

import '../services/api_client.dart';
import '../theme/rukuno_theme.dart';
import '../widgets/rukuno_components.dart';

class DashboardScreen extends StatefulWidget {
  final RukunoApiClient api;
  final ValueChanged<String> open;
  const DashboardScreen({super.key, required this.api, required this.open});

  @override
  State<DashboardScreen> createState() => _DashboardScreenState();
}

class _DashboardScreenState extends State<DashboardScreen> {
  late Future<Map<String, dynamic>> _future = widget.api.getAnalyticsOverview();

  Future<void> _reload() async {
    setState(() => _future = widget.api.getAnalyticsOverview());
    await _future.then<void>(
      (_) {},
      onError: (_) {},
    ); // FutureBuilder displays errors.
  }

  @override
  Widget build(BuildContext context) => FutureBuilder(
    future: _future,
    builder: (context, snap) {
      if (snap.hasError) {
        return RukunoEmptyState(
          title: 'Could not load dashboard',
          subtitle: userMessage(snap.error!),
          onRetry: _reload,
        );
      }
      if (!snap.hasData) return const RukunoLoadingState();
      final data = snap.data!;
      final session = widget.api.session!;
      final name = session.fullName.trim().split(' ').first;
      final year = DateTime.now().toUtc().year;
      List rows(String key) => data[key] as List? ?? [];
      int count(String key, [String field = 'total']) => rows(key)
          .fold<int>(0, (sum, row) => sum + (row[field] as num? ?? 0).toInt());
      const teal = Color(0xFF137660);
      const orange = Color(0xFFAD560E);
      const blue = Color(0xFF3060BA);
      final stats = [
        (
          'Total employees',
          count('headcount'),
          Icons.people_outline,
          RukunoTheme.primary,
          'employees:read',
          'Employees',
        ),
        (
          'Attendance $year',
          count('attendance'),
          Icons.schedule,
          teal,
          'attendance:read',
          'Attendance & ESS',
        ),
        (
          'Leave requests $year',
          count('leave', 'total_applications'),
          Icons.event_available_outlined,
          orange,
          'leave:read',
          'Leave',
        ),
        (
          'Finalized runs',
          data['payroll']?['total_runs'] ?? 0,
          Icons.payments_outlined,
          blue,
          'payroll:read',
          'Payroll & Slips',
        ),
        (
          'Applications',
          count('recruitment'),
          Icons.work_outline,
          blue,
          'recruitment:read',
          'Recruitment',
        ),
        (
          'Performance reviews',
          count('performance'),
          Icons.trending_up,
          RukunoTheme.primary,
          'performance:read',
          'Performance',
        ),
        (
          'Expense claims',
          count('expenses', 'total_claims'),
          Icons.receipt_long_outlined,
          teal,
          'expense:read',
          'Expenses',
        ),
        (
          'Training enrollments',
          count('training', 'total_enrollments'),
          Icons.school_outlined,
          orange,
          'training:read',
          'Training',
        ),
      ];
      final shortcuts = [
        if (session.hasPermission('attendance:read'))
          ('Attendance', Icons.schedule, 'Attendance & ESS'),
        if (session.hasPermission('leave:read'))
          ('Leave', Icons.event_available_outlined, 'Leave'),
        if (session.hasPermission('approval:act'))
          ('Approvals', Icons.task_alt_outlined, 'Approvals'),
        ('Notifications', Icons.notifications_outlined, 'Notifications'),
      ];
      final people = Card(
        child: Padding(
          padding: const EdgeInsets.all(20),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text(
                'Employee status',
                style: TextStyle(fontWeight: FontWeight.w700, fontSize: 18),
              ),
              if (count('headcount') == 0)
                const Padding(
                  padding: EdgeInsets.only(top: 16),
                  child: Text('No employees yet.'),
                )
              else
                for (final item in rows('headcount')) ...[
                  const SizedBox(height: 16),
                  Row(
                    children: [
                      Expanded(
                        child: Text(readable(item['status'] ?? 'Other')),
                      ),
                      Text(
                        '${item['total']} people',
                        style: const TextStyle(color: RukunoTheme.textMuted),
                      ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  LinearProgressIndicator(
                    value: item['total'] / count('headcount'),
                    color: RukunoTheme.accent,
                    backgroundColor: RukunoTheme.tint,
                    minHeight: 10,
                    borderRadius: BorderRadius.circular(6),
                  ),
                ],
            ],
          ),
        ),
      );
      final links = Card(
        color: RukunoTheme.textPrimary,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(20)),
        child: Padding(
          padding: const EdgeInsets.all(20),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text(
                'Quick access',
                style: TextStyle(
                  color: Colors.white,
                  fontWeight: FontWeight.w700,
                  fontSize: 18,
                ),
              ),
              const SizedBox(height: 12),
              for (var i = 0; i < shortcuts.length; i += 2)
                Row(
                  children: [
                    for (final (label, icon, target)
                        in shortcuts.skip(i).take(2))
                      Expanded(
                        child: Padding(
                          padding: const EdgeInsets.all(3),
                          child: FilledButton.icon(
                            style: FilledButton.styleFrom(
                              backgroundColor: const Color(0xFF3D376D),
                              foregroundColor: Colors.white,
                              padding: const EdgeInsets.symmetric(
                                horizontal: 8,
                                vertical: 10,
                              ),
                            ),
                            onPressed: () => widget.open(target),
                            icon: Icon(icon, size: 18),
                            label: Text(label),
                          ),
                        ),
                      ),
                  ],
                ),
            ],
          ),
        ),
      );
      return LayoutBuilder(
        builder: (context, box) {
          final pad = box.maxWidth < 600 ? 16.0 : 28.0;
          final columns = box.maxWidth >= 700 ? 4 : 2;
          const gap = 12.0;
          final cardWidth =
              (box.maxWidth - pad * 2 - gap * (columns - 1)) / columns;
          Widget grid(int start) => Column(
            children: [
              for (var i = start; i < start + 4; i += columns)
                Padding(
                  padding: const EdgeInsets.only(bottom: gap),
                  child: IntrinsicHeight(
                    child: Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        for (final (
                              label,
                              value,
                              icon,
                              color,
                              permission,
                              target,
                            )
                            in stats.skip(i).take(columns))
                          SizedBox(
                            width: cardWidth,
                            child: RukunoKpiCard(
                              label: label,
                              value: '$value',
                              icon: icon,
                              color: color,
                              onTap: session.hasPermission(permission)
                                  ? () => widget.open(target)
                                  : null,
                            ),
                          ),
                      ],
                    ),
                  ),
                ),
            ],
          );
          return RefreshIndicator(
            onRefresh: _reload,
            child: ListView(
              physics: const AlwaysScrollableScrollPhysics(),
              padding: EdgeInsets.all(pad),
              children: [
                Row(
                  children: [
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            'Welcome${name.isEmpty ? '' : ', $name'}',
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              fontSize: columns == 4 ? 32 : 24,
                              letterSpacing: -.7,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                          Text(
                            MaterialLocalizations.of(context)
                                .formatFullDate(DateTime.now()),
                            style: const TextStyle(
                              color: RukunoTheme.textMuted,
                            ),
                          ),
                        ],
                      ),
                    ),
                    IconButton.outlined(
                      tooltip: 'Refresh dashboard',
                      onPressed: _reload,
                      icon: const Icon(Icons.refresh),
                    ),
                  ],
                ),
                const SizedBox(height: 20),
                grid(0),
                if (box.maxWidth >= 680)
                  IntrinsicHeight(
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Expanded(child: people),
                        const SizedBox(width: gap),
                        Expanded(child: links),
                      ],
                    ),
                  )
                else ...[
                  links,
                  const SizedBox(height: gap),
                  people,
                ],
                const SizedBox(height: 24),
                const Text(
                  'More insights',
                  style: TextStyle(fontSize: 18, fontWeight: FontWeight.w700),
                ),
                const SizedBox(height: 12),
                grid(4),
              ],
            ),
          );
        },
      );
    },
  );
}
