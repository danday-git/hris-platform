part of 'dashboard_screen.dart';

class _WorkWeek extends StatefulWidget {
  final RukunoApiClient api;
  final String employeeId;
  final VoidCallback onOpen;
  final Widget? alongside;
  final bool stacked;
  const _WorkWeek({
    super.key,
    required this.api,
    required this.employeeId,
    required this.onOpen,
    required this.alongside,
    required this.stacked,
  });

  @override
  State<_WorkWeek> createState() => _WorkWeekState();
}

class _WorkWeekState extends State<_WorkWeek> {
  DateTime selected = DateUtils.dateOnly(DateTime.now());
  DateTime get monday =>
      DateUtils.addDaysToDate(selected, 1 - selected.weekday);
  String date(DateTime d) => d.toIso8601String().split('T').first;
  late Future<List<dynamic>> week = _load();

  Future<List<dynamic>> _load() => widget.api.listAttendance(
    employeeId: widget.employeeId,
    from: date(monday),
    to: date(DateUtils.addDaysToDate(monday, 6)),
  );

  void _select(DateTime day) {
    final previous = monday;
    setState(() {
      selected = day;
      if (monday != previous) week = _load();
    });
  }

  @override
  Widget build(BuildContext context) => FutureBuilder(
    future: week,
    builder: (context, snap) {
      final loading = snap.connectionState == ConnectionState.waiting;
      final records = {
        if (!loading)
          for (final row in snap.data ?? [])
            if (row['employee_id'] == widget.employeeId) row['work_date']: row,
      };
      final record = records[date(selected)];
      final first = DateTime.tryParse(record?['first_check_in_at'] ?? '')
          ?.toLocal();
      final last = DateTime.tryParse(record?['last_check_out_at'] ?? '')
          ?.toLocal();
      final locale = MaterialLocalizations.of(context);
      final days = List.generate(7, (i) => DateUtils.addDaysToDate(monday, i));
      Widget event(String title, DateTime time, Color color) => Padding(
        padding: const EdgeInsets.only(top: 8),
        child: Row(
          children: [
            Text(
              locale.formatTimeOfDay(
                TimeOfDay.fromDateTime(time),
                alwaysUse24HourFormat: true,
              ),
              style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 12),
            ),
            const SizedBox(width: 16),
            Expanded(
              child: Container(
                decoration: BoxDecoration(
                  color: color,
                  borderRadius: BorderRadius.circular(12),
                ),
                padding: const EdgeInsets.symmetric(
                  vertical: 12,
                  horizontal: 14,
                ),
                child: Text(
                  title,
                  style: const TextStyle(fontWeight: FontWeight.w600),
                ),
              ),
            ),
          ],
        ),
      );
      final clock = _TimeCard(
        start: first,
        end: last,
        worked: record?['worked_minutes'],
        selected: selected,
        onOpen: widget.onOpen,
      );
      final top = [
        widget.alongside,
        if (!loading && !snap.hasError) clock,
      ].nonNulls.toList();
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: 14,
        children: [
          if (!widget.stacked && top.length == 2)
            Row(
              spacing: 14,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [for (final item in top) Expanded(child: item)],
            )
          else
            ...top,
          _Panel(
            child: Column(
              children: [
                Row(
                  children: [
                    IconButton(
                      tooltip: 'Previous week',
                      onPressed: () =>
                          _select(DateUtils.addDaysToDate(selected, -7)),
                      icon: const Icon(Icons.chevron_left),
                    ),
                    Expanded(
                      child: TextButton(
                        onPressed: () =>
                            _select(DateUtils.dateOnly(DateTime.now())),
                        child: Tooltip(
                          message: 'Return to today',
                          child: Text(
                            locale.formatMonthYear(selected),
                            textAlign: TextAlign.center,
                            style: _heading.copyWith(color: _indigo),
                          ),
                        ),
                      ),
                    ),
                    IconButton(
                      tooltip: 'Next week',
                      onPressed: () =>
                          _select(DateUtils.addDaysToDate(selected, 7)),
                      icon: const Icon(Icons.chevron_right),
                    ),
                  ],
                ),
                Row(
                  children: [
                    for (final day in days)
                      Expanded(
                        child: Semantics(
                          selected: day == selected,
                          label: locale.formatFullDate(day),
                          button: true,
                          child: InkWell(
                            borderRadius: BorderRadius.circular(14),
                            onTap: () => _select(day),
                            child: Container(
                              padding: const EdgeInsets.symmetric(vertical: 8),
                              decoration: BoxDecoration(
                                color: day == selected
                                    ? _violet
                                    : Colors.transparent,
                                borderRadius: BorderRadius.circular(14),
                              ),
                              child: Column(
                                children: [
                                  Text(
                                    const [
                                      'Mon',
                                      'Tue',
                                      'Wed',
                                      'Thu',
                                      'Fri',
                                      'Sat',
                                      'Sun',
                                    ][day.weekday - 1],
                                    style: TextStyle(
                                      fontSize: 11,
                                      color: day == selected
                                          ? Colors.white
                                          : RukunoTheme.textMuted,
                                    ),
                                  ),
                                  Text(
                                    '${day.day}',
                                    style: TextStyle(
                                      fontWeight: FontWeight.w700,
                                      color: day == selected
                                          ? Colors.white
                                          : _indigo,
                                    ),
                                  ),
                                  Container(
                                    height: 4,
                                    width: 4,
                                    decoration: BoxDecoration(
                                      shape: BoxShape.circle,
                                      color: records.containsKey(date(day))
                                          ? (day == selected
                                                ? Colors.white
                                                : _violet)
                                          : Colors.transparent,
                                    ),
                                  ),
                                ],
                              ),
                            ),
                          ),
                        ),
                      ),
                  ],
                ),
                const SizedBox(height: 4),
                if (loading)
                  const LinearProgressIndicator()
                else if (snap.hasError)
                  TextButton(
                    onPressed: () => setState(() => week = _load()),
                    child: Text('${userMessage(snap.error!)} Retry'),
                  )
                else if (first == null && last == null)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 24),
                    child: Text(
                      record == null
                          ? 'No attendance recorded for this day.'
                          : readable(record['status'] ?? ''),
                    ),
                  )
                else ...[
                  if (first != null) event('Check-in', first, RukunoTheme.tint),
                  if (last != null)
                    event('Check-out', last, const Color(0xFFFFF3D6)),
                ],
              ],
            ),
          ),
        ],
      );
    },
  );
}

class _TimeCard extends StatefulWidget {
  final DateTime? start, end;
  final DateTime selected;
  final int? worked;
  final VoidCallback onOpen;
  const _TimeCard({
    required this.start,
    required this.end,
    required this.worked,
    required this.selected,
    required this.onOpen,
  });

  @override
  State<_TimeCard> createState() => _TimeCardState();
}

class _TimeCardState extends State<_TimeCard> {
  late final Timer timer;
  @override
  void initState() {
    super.initState();
    timer = Timer.periodic(const Duration(minutes: 1), (_) => setState(() {}));
  }

  @override
  void dispose() {
    timer.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final now = DateTime.now();
    final today = DateUtils.isSameDay(widget.selected, now);
    final running = today && widget.start != null && widget.end == null;
    final minutes = running
        ? math.max(0, now.difference(widget.start!).inMinutes)
        : widget.worked;
    final showClock = today && minutes == null;
    final value = showClock ? now.hour * 60 + now.minute : minutes;
    String two(int n) => n.toString().padLeft(2, '0');
    return _Panel(
      child: Column(
        children: [
          _Title('Time tracker', action: widget.onOpen),
          const SizedBox(height: 8),
          Stack(
            alignment: Alignment.center,
            children: [
              SizedBox.square(
                dimension: 126,
                child: CircularProgressIndicator(
                  value: ((value ?? 0) % 60) / 60,
                  strokeCap: StrokeCap.round,
                  strokeWidth: 8,
                  backgroundColor: RukunoTheme.tint,
                  color: _violet,
                  semanticsLabel: 'Minutes into the hour',
                ),
              ),
              SizedBox(
                width: 116,
                child: FittedBox(
                  fit: BoxFit.scaleDown,
                  child: Column(
                    children: [
                      if (value != null)
                        Text(
                          '${two(value ~/ 60)}:${two(value % 60)}',
                          style: const TextStyle(
                            fontWeight: FontWeight.w600,
                            fontSize: 28,
                            fontFeatures: [FontFeature.tabularFigures()],
                          ),
                        ),
                      Text(
                        showClock
                            ? 'Local time'
                            : running
                            ? 'Since check-in'
                            : minutes == null
                            ? 'No record'
                            : 'Worked',
                        style: const TextStyle(fontSize: 12),
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ),
          TextButton.icon(
            onPressed: widget.onOpen,
            icon: const Icon(Icons.timer_outlined, size: 18),
            label: const Text('Attendance'),
          ),
        ],
      ),
    );
  }
}
