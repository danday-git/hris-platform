import 'dart:async';
import 'dart:math' as math;
import 'package:flutter/material.dart';
import '../services/api_client.dart';
import '../theme/peoplexio_theme.dart';

class DashboardView extends StatefulWidget {
  const DashboardView({super.key, required this.api, required this.onNavigate});
  final ApiClient api;
  final ValueChanged<int> onNavigate;

  @override
  State<DashboardView> createState() => _DashboardViewState();
}

class _DashboardViewState extends State<DashboardView> {
  Map<String, dynamic>? _summary;
  Map<String, dynamic>? _today;
  bool _loading = true;
  String? _error;
  bool _devicesExpanded = true;
  bool _pensionExpanded = false;
  bool _compExpanded = false;
  bool _benefitsExpanded = false;
  Timer? _ticker;
  int _liveSeconds = 2 * 3600 + 35 * 60; // default visual 02:35 when not checked in yet

  @override
  void initState() {
    super.initState();
    _load();
    _ticker = Timer.periodic(const Duration(seconds: 1), (_) {
      if (_today?['checked_in'] == true && mounted) {
        setState(() => _liveSeconds++);
      }
    });
  }

  @override
  void dispose() {
    _ticker?.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final results = await Future.wait([
        widget.api.getDashboardSummary(),
        widget.api.getAttendanceToday(),
      ]);
      final today = results[1];
      final workedMins = (today['worked_minutes'] as num?)?.toInt() ?? 0;
      setState(() {
        _summary = results[0];
        _today = today;
        if (today['checked_in'] == true ||
            today['check_in_at'] != null ||
            today['check_out_at'] != null ||
            workedMins > 0) {
          _liveSeconds = workedMins * 60;
        }
        _loading = false;
      });
    } catch (e) {
      setState(() {
        _error = e.toString();
        _loading = false;
      });
    }
  }

  Future<void> _handleCheckIn() async {
    try {
      await widget.api.checkIn();
      await _load();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Checked in — Time tracker active')),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('$e')));
      }
    }
  }

  Future<void> _handleCheckOut() async {
    try {
      await widget.api.checkOut();
      await _load();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Checked out — Work hours recorded')),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('$e')));
      }
    }
  }

  Future<void> _toggleTask(String id) async {
    try {
      await widget.api.toggleOnboardingTask(id);
      await _load();
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('$e')));
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_loading) {
      return const Center(child: CircularProgressIndicator());
    }
    if (_error != null) {
      return Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text('Failed to load dashboard: $_error'),
            const SizedBox(height: 12),
            FilledButton(onPressed: _load, child: const Text('Retry')),
          ],
        ),
      );
    }

    final counters = Map<String, dynamic>.from(_summary?['counters'] ?? {});
    final kpis = Map<String, dynamic>.from(_summary?['kpis'] ?? {});
    final profile = Map<String, dynamic>.from(_summary?['profile'] ?? {});
    final hiring = Map<String, dynamic>.from(_summary?['hiring_progress'] ?? {});
    final onboarding = Map<String, dynamic>.from(_summary?['onboarding'] ?? {});
    final devices = List<dynamic>.from(_summary?['devices'] ?? []);
    final events = List<dynamic>.from(_summary?['calendar_events'] ?? []);

    return RefreshIndicator(
      onRefresh: _load,
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(24, 10, 24, 32),
        child: LayoutBuilder(
          builder: (context, constraints) {
            final isWide = constraints.maxWidth >= 1080;
            final isMedium = constraints.maxWidth >= 720;

            return Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                _buildWelcomeHeader(counters, kpis, isMedium),
                const SizedBox(height: 22),
                if (isWide)
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Expanded(
                        flex: 3,
                        child: Column(
                          children: [
                            _buildProfileCard(profile),
                            const SizedBox(height: 18),
                            _buildAccordionCard(devices, profile),
                          ],
                        ),
                      ),
                      const SizedBox(width: 18),
                      Expanded(
                        flex: 6,
                        child: Column(
                          children: [
                            Row(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Expanded(child: _buildHiringProgressCard(hiring)),
                                const SizedBox(width: 18),
                                Expanded(child: _buildTimeTrackerCard()),
                              ],
                            ),
                            const SizedBox(height: 18),
                            _buildWeeklyCalendarCard(events),
                          ],
                        ),
                      ),
                      const SizedBox(width: 18),
                      Expanded(
                        flex: 3,
                        child: Column(
                          children: [
                            _buildOnboardingProgressCard(onboarding),
                            const SizedBox(height: 18),
                            _buildOnboardingTaskDarkCard(onboarding),
                          ],
                        ),
                      ),
                    ],
                  )
                else
                  Column(
                    children: [
                      _buildProfileCard(profile),
                      const SizedBox(height: 16),
                      if (isMedium)
                        Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Expanded(child: _buildHiringProgressCard(hiring)),
                            const SizedBox(width: 16),
                            Expanded(child: _buildTimeTrackerCard()),
                          ],
                        )
                      else ...[
                        _buildTimeTrackerCard(),
                        const SizedBox(height: 16),
                        _buildHiringProgressCard(hiring),
                      ],
                      const SizedBox(height: 16),
                      _buildOnboardingProgressCard(onboarding),
                      const SizedBox(height: 16),
                      _buildOnboardingTaskDarkCard(onboarding),
                      const SizedBox(height: 16),
                      _buildWeeklyCalendarCard(events),
                      const SizedBox(height: 16),
                      _buildAccordionCard(devices, profile),
                    ],
                  ),
              ],
            );
          },
        ),
      ),
    );
  }

  Widget _buildWelcomeHeader(
    Map<String, dynamic> counters,
    Map<String, dynamic> kpis,
    bool isMedium,
  ) {
    final kpiRow = Wrap(
      spacing: 14,
      runSpacing: 12,
      crossAxisAlignment: WrapCrossAlignment.end,
      children: [
        _kpiPill('Interviews', '${kpis['interviews_pct'] ?? 18}%',
            PeoplexioColors.deepIndigo, Colors.white, width: 88),
        _kpiPill('Hired', '${kpis['hired_pct'] ?? 24}%',
            PeoplexioColors.violet, Colors.white, width: 98),
        _kpiPill('Project time', '${kpis['project_time_pct'] ?? 65}%',
            const Color(0xFFEEEBF6), PeoplexioColors.textPrimary, width: 175),
        _kpiPill('Output', '${kpis['output_pct'] ?? 12}%',
            Colors.transparent, PeoplexioColors.textPrimary,
            width: 72, outlined: true),
      ],
    );

    final statCounters = Wrap(
      spacing: 28,
      runSpacing: 12,
      children: [
        _bigCounter(Icons.people_outline, '${counters['employees'] ?? 0}', 'Employees',
            () => widget.onNavigate(1)),
        _bigCounter(Icons.work_outline, '${counters['openings'] ?? 0}', 'Openings',
            () => widget.onNavigate(2)),
        _bigCounter(Icons.apartment_outlined, '${counters['departments'] ?? 0}',
            'Departments', () => widget.onNavigate(1)),
      ],
    );

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        RichText(
          text: const TextSpan(
            style: TextStyle(
              fontSize: 34,
              fontWeight: FontWeight.w700,
              color: PeoplexioColors.textPrimary,
              letterSpacing: -0.7,
            ),
            children: [
              TextSpan(text: 'Welcome in, '),
              TextSpan(
                text: 'Rukuno',
                style: TextStyle(color: PeoplexioColors.navActive),
              ),
            ],
          ),
        ),
        const SizedBox(height: 4),
        const Text(
          'Harmony in Every Workplace. Bringing people, processes, and workplaces together.',
          style: TextStyle(fontSize: 13, color: PeoplexioColors.textMuted),
        ),
        const SizedBox(height: 16),
        if (isMedium)
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Flexible(child: kpiRow),
              const SizedBox(width: 16),
              statCounters,
            ],
          )
        else ...[
          statCounters,
          const SizedBox(height: 16),
          kpiRow,
        ],
      ],
    );
  }

  Widget _kpiPill(
    String label,
    String value,
    Color bg,
    Color fg, {
    required double width,
    bool outlined = false,
  }) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(label,
            style: const TextStyle(
                fontSize: 12,
                fontWeight: FontWeight.w500,
                color: PeoplexioColors.textMuted)),
        const SizedBox(height: 6),
        Container(
          width: width,
          height: 36,
          padding: const EdgeInsets.symmetric(horizontal: 14),
          alignment: Alignment.centerLeft,
          decoration: BoxDecoration(
            color: bg,
            borderRadius: BorderRadius.circular(20),
            border: outlined
                ? Border.all(color: const Color(0xFFD5CFE6))
                : null,
          ),
          child: Text(value,
              style: TextStyle(
                  color: fg, fontWeight: FontWeight.w700, fontSize: 13)),
        ),
      ],
    );
  }

  Widget _bigCounter(
      IconData icon, String value, String label, VoidCallback onTap) {
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(16),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Container(
                  padding: const EdgeInsets.all(7),
                  decoration: BoxDecoration(
                    color: PeoplexioColors.lavenderSoft,
                    borderRadius: BorderRadius.circular(10),
                  ),
                  child: Icon(icon, size: 16, color: PeoplexioColors.navActive),
                ),
                const SizedBox(width: 10),
                Text(value,
                    style: const TextStyle(
                        fontSize: 32,
                        fontWeight: FontWeight.w700,
                        color: PeoplexioColors.textPrimary)),
              ],
            ),
            const SizedBox(height: 2),
            Padding(
              padding: const EdgeInsets.only(left: 4),
              child: Text(label,
                  style: const TextStyle(
                      fontSize: 12.5, color: PeoplexioColors.textMuted)),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildProfileCard(Map<String, dynamic> profile) {
    final name = (profile['full_name'] as String?) ?? 'Ananya Sharma';
    final role = (profile['designation'] as String?) ?? 'Senior HR Manager';
    final salary = (profile['monthly_salary'] as num?)?.toDouble() ?? 28500000;
    final salaryM = (salary / 1000000).toStringAsFixed(1);

    return Container(
      height: 255,
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(24),
        gradient: const LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [Color(0xFFE6DFFE), Color(0xFFC2B2F7), Color(0xFF6B59A9)],
        ),
        boxShadow: [
          BoxShadow(
            color: PeoplexioColors.violet.withValues(alpha: 0.12),
            blurRadius: 20,
            offset: const Offset(0, 8),
          ),
        ],
      ),
      child: Stack(
        children: [
          Center(
            child: Padding(
              padding: const EdgeInsets.only(bottom: 36),
              child: CircleAvatar(
                radius: 56,
                backgroundColor: Colors.white.withValues(alpha: 0.35),
                child: CircleAvatar(
                  radius: 50,
                  backgroundColor: PeoplexioColors.deepIndigo,
                  child: Text(
                    name.split(' ').map((e) => e.isNotEmpty ? e[0] : '').take(2).join(),
                    style: const TextStyle(
                        fontSize: 32,
                        fontWeight: FontWeight.w700,
                        color: Colors.white),
                  ),
                ),
              ),
            ),
          ),
          Positioned(
            left: 16,
            right: 16,
            bottom: 16,
            child: Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(name,
                          style: const TextStyle(
                              color: Colors.white,
                              fontSize: 18,
                              fontWeight: FontWeight.w700)),
                      Text(role,
                          style: TextStyle(
                              color: Colors.white.withValues(alpha: 0.85),
                              fontSize: 12.5)),
                    ],
                  ),
                ),
                Container(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                  decoration: BoxDecoration(
                    color: Colors.white.withValues(alpha: 0.22),
                    borderRadius: BorderRadius.circular(18),
                    border: Border.all(
                        color: Colors.white.withValues(alpha: 0.35)),
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.end,
                    children: [
                      Text('Rp ${salaryM}jt',
                          style: const TextStyle(
                              color: Colors.white,
                              fontWeight: FontWeight.w700,
                              fontSize: 13.5)),
                      Text('Monthly Salary',
                          style: TextStyle(
                              color: Colors.white.withValues(alpha: 0.85),
                              fontSize: 10.5)),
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

  Widget _buildAccordionCard(
      List<dynamic> devices, Map<String, dynamic> profile) {
    return _card(
      child: Column(
        children: [
          _accordionRow(
            'Pension contributions',
            _pensionExpanded,
            () => setState(() => _pensionExpanded = !_pensionExpanded),
            const Text('BPJS TK JHT 2% + JP 1% (capped Rp 10.04jt)',
                style: TextStyle(fontSize: 12.5, color: PeoplexioColors.textMuted)),
          ),
          const Divider(height: 20, color: PeoplexioColors.border),
          _accordionRow(
            'Devices',
            _devicesExpanded,
            () => setState(() => _devicesExpanded = !_devicesExpanded),
            devices.isEmpty
                ? const Text('No devices assigned',
                    style: TextStyle(fontSize: 12.5, color: PeoplexioColors.textMuted))
                : Column(
                    children: devices.map((d) {
                      return Row(
                        children: [
                          Container(
                            width: 44,
                            height: 36,
                            decoration: BoxDecoration(
                              color: PeoplexioColors.lavenderSoft,
                              borderRadius: BorderRadius.circular(10),
                            ),
                            child: const Icon(Icons.laptop_mac,
                                color: PeoplexioColors.deepIndigo, size: 22),
                          ),
                          const SizedBox(width: 12),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text('${d['device_name']}',
                                    style: const TextStyle(
                                        fontWeight: FontWeight.w600, fontSize: 13.5)),
                                Text('${d['model_version']}',
                                    style: const TextStyle(
                                        fontSize: 12,
                                        color: PeoplexioColors.textMuted)),
                              ],
                            ),
                          ),
                          IconButton(
                            icon: const Icon(Icons.more_vert, size: 18),
                            onPressed: () => widget.onNavigate(3),
                          ),
                        ],
                      );
                    }).toList(),
                  ),
          ),
          const Divider(height: 20, color: PeoplexioColors.border),
          _accordionRow(
            'Compensation Summary',
            _compExpanded,
            () => setState(() => _compExpanded = !_compExpanded),
            const Text('PPh 21 TER + BPJS Kesehatan + THR Prorated',
                style: TextStyle(fontSize: 12.5, color: PeoplexioColors.textMuted)),
          ),
          const Divider(height: 20, color: PeoplexioColors.border),
          _accordionRow(
            'Employee Benefits',
            _benefitsExpanded,
            () => setState(() => _benefitsExpanded = !_benefitsExpanded),
            const Text('12d Annual Leave, 14d Sick Leave, Health Insurance',
                style: TextStyle(fontSize: 12.5, color: PeoplexioColors.textMuted)),
          ),
        ],
      ),
    );
  }

  Widget _accordionRow(
      String title, bool expanded, VoidCallback onTap, Widget body) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        InkWell(
          onTap: onTap,
          child: Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text(title,
                  style: const TextStyle(
                      fontWeight: FontWeight.w600, fontSize: 14)),
              Icon(expanded ? Icons.keyboard_arrow_up : Icons.keyboard_arrow_down,
                  color: PeoplexioColors.textMuted),
            ],
          ),
        ),
        if (expanded) ...[
          const SizedBox(height: 12),
          body,
        ],
      ],
    );
  }

  Widget _buildHiringProgressCard(Map<String, dynamic> hiring) {
    final hires = hiring['hires_this_month'] ?? 24;
    final growth = hiring['growth_pct'] ?? 20;
    final daily = List<num>.from(hiring['daily'] ?? [14, 21, 27, 21, 29, 24, 33]);
    const labels = ['S', 'M', 'T', 'W', 'T', 'F', 'S'];

    return _card(
      height: 270,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              const Text('Hiring Progress',
                  style: TextStyle(fontSize: 16, fontWeight: FontWeight.w700)),
              IconButton(
                icon: const Icon(Icons.north_east, size: 18),
                onPressed: () => widget.onNavigate(2),
                tooltip: 'Open Hiring',
              ),
            ],
          ),
          Row(
            crossAxisAlignment: CrossAxisAlignment.baseline,
            textBaseline: TextBaseline.alphabetic,
            children: [
              Text('$hires',
                  style: const TextStyle(
                      fontSize: 30, fontWeight: FontWeight.w700)),
              const SizedBox(width: 8),
              const Text('Hires this month',
                  style: TextStyle(fontSize: 12.5, color: PeoplexioColors.textMuted)),
            ],
          ),
          const SizedBox(height: 4),
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text('↑ $growth% vs last month',
                  style: const TextStyle(
                      fontSize: 12,
                      color: PeoplexioColors.violet,
                      fontWeight: FontWeight.w600)),
              Container(
                padding:
                    const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                decoration: BoxDecoration(
                  color: PeoplexioColors.violet,
                  borderRadius: BorderRadius.circular(12),
                ),
                child: Text('$hires Hires',
                    style: const TextStyle(
                        color: Colors.white,
                        fontSize: 11,
                        fontWeight: FontWeight.w600)),
              ),
            ],
          ),
          const Spacer(),
          SizedBox(
            height: 110,
            child: Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              crossAxisAlignment: CrossAxisAlignment.end,
              children: List.generate(daily.length, (i) {
                final h = (daily[i].toDouble() / 35.0).clamp(0.15, 1.0) * 84;
                final isPeak = i == daily.length - 1;
                return Column(
                  mainAxisAlignment: MainAxisAlignment.end,
                  children: [
                    Container(
                      width: 10,
                      height: h,
                      decoration: BoxDecoration(
                        borderRadius: BorderRadius.circular(8),
                        color: isPeak
                            ? PeoplexioColors.violet
                            : PeoplexioColors.navActive.withValues(alpha: 0.78),
                      ),
                    ),
                    const SizedBox(height: 6),
                    Text(labels[i % labels.length],
                        style: const TextStyle(
                            fontSize: 11, color: PeoplexioColors.textMuted)),
                  ],
                );
              }),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildTimeTrackerCard() {
    final checkedIn = _today?['checked_in'] == true;
    final hrs = (_liveSeconds ~/ 3600).toString().padLeft(2, '0');
    final mins = ((_liveSeconds % 3600) ~/ 60).toString().padLeft(2, '0');
    final progress = (_liveSeconds / (8 * 3600)).clamp(0.12, 1.0);

    return _card(
      height: 270,
      child: Column(
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              const Text('Time tracker',
                  style: TextStyle(fontSize: 16, fontWeight: FontWeight.w700)),
              IconButton(
                icon: const Icon(Icons.north_east, size: 18),
                onPressed: () => widget.onNavigate(4),
                tooltip: 'Attendance & Leave',
              ),
            ],
          ),
          Expanded(
            child: Center(
              child: CustomPaint(
                painter: _TimeRingPainter(progress: progress),
                child: SizedBox(
                  width: 132,
                  height: 132,
                  child: Column(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      Text('$hrs:$mins',
                          style: const TextStyle(
                              fontSize: 26,
                              fontWeight: FontWeight.w700,
                              letterSpacing: -0.5)),
                      Text(checkedIn ? 'Working' : 'Work Time',
                          style: const TextStyle(
                              fontSize: 12, color: PeoplexioColors.textMuted)),
                    ],
                  ),
                ),
              ),
            ),
          ),
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Row(
                children: [
                  _circleBtn(
                    Icons.play_arrow_rounded,
                    active: checkedIn,
                    tooltip: 'Check In',
                    onTap: _handleCheckIn,
                  ),
                  const SizedBox(width: 8),
                  _circleBtn(
                    Icons.pause_rounded,
                    active: false,
                    tooltip: 'Check Out',
                    onTap: _handleCheckOut,
                  ),
                ],
              ),
              _circleBtn(
                Icons.alarm_rounded,
                dark: true,
                tooltip: 'Shift: 09:00 - 18:00 WIB',
                onTap: _load,
              ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _circleBtn(IconData icon,
      {bool active = false,
      bool dark = false,
      required String tooltip,
      required VoidCallback onTap}) {
    return Tooltip(
      message: tooltip,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(20),
        child: Container(
          width: 36,
          height: 36,
          decoration: BoxDecoration(
            shape: BoxShape.circle,
            color: dark
                ? PeoplexioColors.deepIndigo
                : active
                    ? PeoplexioColors.violet
                    : PeoplexioColors.canvasTop,
          ),
          child: Icon(icon,
              size: 18,
              color: (dark || active)
                  ? Colors.white
                  : PeoplexioColors.textPrimary),
        ),
      ),
    );
  }

  Widget _buildWeeklyCalendarCard(List<dynamic> events) {
    final now = DateTime.now();
    const days = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
    final monday = now.subtract(Duration(days: now.weekday - 1));

    return _card(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              const Text('< Prev',
                  style: TextStyle(fontSize: 12, color: PeoplexioColors.textMuted)),
              Text('${_monthName(now.month)} ${now.year}',
                  style: const TextStyle(
                      fontSize: 15, fontWeight: FontWeight.w700)),
              const Text('Next >',
                  style: TextStyle(fontSize: 12, color: PeoplexioColors.textMuted)),
            ],
          ),
          const SizedBox(height: 14),
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceAround,
            children: List.generate(days.length, (i) {
              final d = monday.add(Duration(days: i));
              final isToday = d.day == now.day;
              return Container(
                padding:
                    const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                decoration: BoxDecoration(
                  color: isToday ? PeoplexioColors.violet : Colors.transparent,
                  borderRadius: BorderRadius.circular(14),
                ),
                child: Column(
                  children: [
                    Text(days[i],
                        style: TextStyle(
                            fontSize: 12,
                            color: isToday
                                ? Colors.white.withValues(alpha: 0.9)
                                : PeoplexioColors.textMuted)),
                    const SizedBox(height: 4),
                    Text('${d.day}',
                        style: TextStyle(
                            fontSize: 13,
                            fontWeight: FontWeight.w700,
                            color: isToday
                                ? Colors.white
                                : PeoplexioColors.textPrimary)),
                  ],
                ),
              );
            }),
          ),
          const SizedBox(height: 16),
          ...events.take(3).map((ev) {
            final isCream = ev['accent_tone'] == 'cream';
            return Container(
              margin: const EdgeInsets.only(bottom: 10),
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
              decoration: BoxDecoration(
                color: isCream
                    ? PeoplexioColors.creamSoft
                    : PeoplexioColors.lavenderSoft,
                borderRadius: BorderRadius.circular(16),
              ),
              child: Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text('${ev['title']}',
                            style: const TextStyle(
                                fontWeight: FontWeight.w700, fontSize: 13.5)),
                        const SizedBox(height: 2),
                        Text('${ev['subtitle']}',
                            style: const TextStyle(
                                fontSize: 12,
                                color: PeoplexioColors.textMuted)),
                      ],
                    ),
                  ),
                  Container(
                    padding:
                        const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                    decoration: BoxDecoration(
                      color: Colors.white.withValues(alpha: 0.7),
                      borderRadius: BorderRadius.circular(12),
                    ),
                    child: Text('${ev['event_type']}'.toUpperCase(),
                        style: const TextStyle(
                            fontSize: 10,
                            fontWeight: FontWeight.w700,
                            color: PeoplexioColors.deepIndigo)),
                  ),
                ],
              ),
            );
          }),
        ],
      ),
    );
  }

  Widget _buildOnboardingProgressCard(Map<String, dynamic> onboarding) {
    final pct = (onboarding['percent'] as num?)?.toInt() ?? 0;
    return _card(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              const Text('Onboarding',
                  style: TextStyle(fontSize: 16, fontWeight: FontWeight.w700)),
              Text('$pct%',
                  style: const TextStyle(
                      fontSize: 22, fontWeight: FontWeight.w700)),
            ],
          ),
          const SizedBox(height: 14),
          Row(
            children: [
              Expanded(
                flex: math.max(pct, 25),
                child: Container(
                  height: 36,
                  padding: const EdgeInsets.symmetric(horizontal: 12),
                  alignment: Alignment.centerLeft,
                  decoration: BoxDecoration(
                    color: PeoplexioColors.violet,
                    borderRadius: BorderRadius.circular(12),
                  ),
                  child: const Text('Task',
                      style: TextStyle(
                          color: Colors.white,
                          fontSize: 12,
                          fontWeight: FontWeight.w600)),
                ),
              ),
              const SizedBox(width: 4),
              Expanded(
                flex: 25,
                child: Container(
                  height: 36,
                  decoration: BoxDecoration(
                    color: PeoplexioColors.deepIndigo,
                    borderRadius: BorderRadius.circular(12),
                  ),
                ),
              ),
              const SizedBox(width: 4),
              Expanded(
                flex: 15,
                child: Container(
                  height: 36,
                  decoration: BoxDecoration(
                    color: const Color(0xFFD5D2E0),
                    borderRadius: BorderRadius.circular(12),
                  ),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _buildOnboardingTaskDarkCard(Map<String, dynamic> onboarding) {
    final completed = onboarding['completed'] ?? 0;
    final total = onboarding['total'] ?? 0;
    final tasks = List<dynamic>.from(onboarding['tasks'] ?? []);

    return Container(
      padding: const EdgeInsets.all(20),
      decoration: BoxDecoration(
        color: PeoplexioColors.deepIndigo,
        borderRadius: BorderRadius.circular(24),
        boxShadow: [
          BoxShadow(
            color: PeoplexioColors.deepIndigo.withValues(alpha: 0.18),
            blurRadius: 18,
            offset: const Offset(0, 8),
          ),
        ],
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              const Text('Onboarding Task',
                  style: TextStyle(
                      color: Colors.white,
                      fontSize: 16,
                      fontWeight: FontWeight.w700)),
              Text('$completed/$total',
                  style: const TextStyle(
                      color: Colors.white,
                      fontSize: 18,
                      fontWeight: FontWeight.w700)),
            ],
          ),
          const SizedBox(height: 16),
          ...tasks.map((t) {
            final done = t['is_completed'] == true;
            return InkWell(
              onTap: () => _toggleTask('${t['id']}'),
              borderRadius: BorderRadius.circular(14),
              child: Padding(
                padding: const EdgeInsets.symmetric(vertical: 9),
                child: Row(
                  children: [
                    Container(
                      width: 34,
                      height: 34,
                      decoration: BoxDecoration(
                        color: Colors.white.withValues(alpha: 0.12),
                        shape: BoxShape.circle,
                      ),
                      child: const Icon(Icons.task_alt_rounded,
                          color: Colors.white, size: 17),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text('${t['title']}',
                              style: TextStyle(
                                color: Colors.white,
                                fontWeight: FontWeight.w600,
                                fontSize: 13.5,
                                decoration: done
                                    ? TextDecoration.lineThrough
                                    : TextDecoration.none,
                              )),
                          Text('${t['category']}',
                              style: TextStyle(
                                  color: Colors.white.withValues(alpha: 0.6),
                                  fontSize: 11.5)),
                        ],
                      ),
                    ),
                    Icon(
                      done
                          ? Icons.check_circle_rounded
                          : Icons.radio_button_unchecked_rounded,
                      color: done
                          ? PeoplexioColors.violetLight
                          : Colors.white.withValues(alpha: 0.45),
                      size: 22,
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

  Widget _card({required Widget child, double? height}) {
    return Container(
      height: height,
      width: double.infinity,
      padding: const EdgeInsets.all(20),
      decoration: BoxDecoration(
        color: PeoplexioColors.surface,
        borderRadius: BorderRadius.circular(24),
        border: Border.all(color: PeoplexioColors.border),
        boxShadow: [
          BoxShadow(
            color: PeoplexioColors.deepIndigo.withValues(alpha: 0.04),
            blurRadius: 16,
            offset: const Offset(0, 6),
          ),
        ],
      ),
      child: child,
    );
  }

  String _monthName(int m) {
    const names = [
      '', 'January', 'February', 'March', 'April', 'May', 'June',
      'July', 'August', 'September', 'October', 'November', 'December'
    ];
    return names[m.clamp(1, 12)];
  }
}

class _TimeRingPainter extends CustomPainter {
  _TimeRingPainter({required this.progress});
  final double progress;

  @override
  void paint(Canvas canvas, Size size) {
    final center = Offset(size.width / 2, size.height / 2);
    final radius = size.width / 2 - 8;

    // Dotted track
    final dotPaint = Paint()
      ..color = const Color(0xFFDAD5EC)
      ..strokeWidth = 2.5
      ..strokeCap = StrokeCap.round;
    const ticks = 44;
    for (int i = 0; i < ticks; i++) {
      final a = (i / ticks) * 2 * math.pi - math.pi / 2;
      final p1 = Offset(center.dx + (radius - 3) * math.cos(a),
          center.dy + (radius - 3) * math.sin(a));
      final p2 = Offset(center.dx + (radius + 2) * math.cos(a),
          center.dy + (radius + 2) * math.sin(a));
      canvas.drawLine(p1, p2, dotPaint);
    }

    // Active violet arc
    final arcPaint = Paint()
      ..color = PeoplexioColors.violet
      ..style = PaintingStyle.stroke
      ..strokeWidth = 8
      ..strokeCap = StrokeCap.round;
    canvas.drawArc(
      Rect.fromCircle(center: center, radius: radius),
      -math.pi / 2,
      2 * math.pi * progress,
      false,
      arcPaint,
    );
  }

  @override
  bool shouldRepaint(covariant _TimeRingPainter old) => old.progress != progress;
}
