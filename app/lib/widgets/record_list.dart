import 'package:material_ui/material_ui.dart';

import '../language.dart';
import '../theme/rukuno_theme.dart';
import 'rukuno_components.dart';

typedef Item = Map<String, dynamic>;
typedef RowAction = Future<dynamic> Function();

String named(Item m) => '${m['name']} (${m['code']})';
String active(Item m) => m['is_active'] == false ? 'inactive' : 'active';
String dates(BuildContext context, Item m) =>
    '${context.displayDate(m['start_date'])} - ${context.displayDate(m['end_date'])}';

class ModuleTabs extends StatelessWidget {
  final Map<String, Widget> tabs;
  const ModuleTabs(this.tabs, {super.key});
  @override
  Widget build(BuildContext context) {
    if (tabs.length == 1) return tabs.values.first;
    return DefaultTabController(
      length: tabs.length,
      child: Column(
        children: [
          Material(
            color: Colors.white,
            child: TabBar(
              isScrollable: true,
              tabAlignment: TabAlignment.start,
              tabs: [for (final text in tabs.keys) Tab(text: context.tr(text))],
            ),
          ),
          Expanded(child: TabBarView(children: tabs.values.toList())),
        ],
      ),
    );
  }
}

class GenericListScreen extends StatefulWidget {
  final Future<List<dynamic>> Function()? loader;
  final Future<List<dynamic>> Function(int page)? paged;
  final Future<List<dynamic>> Function({String query, int page})? directory;
  final String emptyTitle;
  final String Function(Item) titleOf;
  final String Function(Item) subtitleOf;
  final String Function(Item)? statusOf;
  final String? createLabel;
  final Future<bool> Function(BuildContext)? create;
  final Map<String, RowAction> Function(Item)? actions;
  final Map<String, Future<bool> Function()> Function(Item)? forms;
  final void Function(BuildContext, Item)? details;
  final Future<bool> Function(BuildContext, Item)? edit;
  final Map<String, RowAction> punches;

  const GenericListScreen({
    super.key,
    this.loader,
    this.paged,
    this.directory,
    required this.emptyTitle,
    required this.titleOf,
    required this.subtitleOf,
    this.statusOf,
    this.createLabel,
    this.create,
    this.actions,
    this.forms,
    this.details,
    this.edit,
    this.punches = const {},
  }) : assert(
         (loader != null ? 1 : 0) +
                 (paged != null ? 1 : 0) +
                 (directory != null ? 1 : 0) ==
             1,
       );

  @override
  State<GenericListScreen> createState() => _GenericListScreenState();
}

class _GenericListScreenState extends State<GenericListScreen> {
  final _search = TextEditingController();
  final _scroll = ScrollController();
  String _query = '';
  int _page = 1;
  bool _busy = false;
  late Future<List<dynamic>> _future = _load();

  Future<List<dynamic>> _load() =>
      widget.directory?.call(query: _query, page: _page) ??
      widget.paged?.call(_page) ??
      widget.loader!();

  Future<void> _reload({int? page}) async {
    if (_scroll.hasClients) _scroll.jumpTo(0);
    setState(() {
      if (page != null) _page = page;
      _future = _load();
    });
    await _future.then<void>((_) {}, onError: (_) {});
  }

  @override
  void dispose() {
    _search.dispose();
    _scroll.dispose();
    super.dispose();
  }

  Future<void> _perform(
    String label,
    RowAction action, {
    String? record,
    bool form = false,
  }) async {
    if (_busy) return;
    setState(() => _busy = true);
    try {
      if (record != null && label != 'Mark as read' && label != 'Download') {
        final ok = await showRukunoConfirmDialog(
          context,
          title: context.tr('{value}?', context.tr(label)),
          confirmLabel: label,
          message: label == 'Finalize'
              ? '$record\n${context.tr('Finalized payroll cannot be edited.')}'
              : record,
        );
        if (!mounted || !ok) return;
      }
      final result = await action();
      if (!mounted || result == false || (form && result != true)) return;
      showRukunoToast(
        context,
        form
            ? context.tr('Saved successfully')
            : context.tr('{value} successful', context.tr(label)),
      );
      await _reload();
    } catch (e) {
      if (mounted) {
        showRukunoToast(context, context.tr(userMessage(e)), isError: true);
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Widget _record(Item row) {
    final title = widget.titleOf(row);
    final subtitle = widget.subtitleOf(row);
    final status =
        widget.statusOf?.call(row) ?? row['status']?.toString() ?? '';
    final actions = widget.actions?.call(row) ?? {};
    final forms = widget.forms?.call(row) ?? {};
    final info = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          title,
          style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 16),
        ),
        if (subtitle.isNotEmpty) ...[
          const SizedBox(height: 5),
          Text(
            subtitle,
            style: const TextStyle(
              color: RukunoTheme.textMuted,
              height: 1.5,
              fontSize: 13,
            ),
          ),
        ],
      ],
    );
    final controls = Wrap(
      spacing: 8,
      runSpacing: 6,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        if (status.isNotEmpty) RukunoStatusBadge(status: status),
        if (widget.edit != null)
          OutlinedButton.icon(
            icon: const Icon(Icons.edit_outlined),
            label: Text(context.tr('Edit')),
            onPressed: _busy
                ? null
                : () => _perform(
                    'Edit',
                    () => widget.edit!(context, row),
                    form: true,
                  ),
          ),
        for (final entry in forms.entries)
          OutlinedButton(
            onPressed: _busy
                ? null
                : () => _perform(entry.key, entry.value, form: true),
            child: Text(context.tr(entry.key)),
          ),
        for (final entry in actions.entries)
          OutlinedButton(
            onPressed: _busy
                ? null
                : () => _perform(
                    entry.key,
                    entry.value,
                    record: '$title\n$subtitle',
                  ),
            child: Text(context.tr(entry.key)),
          ),
        if (widget.details != null)
          const Icon(Icons.chevron_right, color: RukunoTheme.textMuted),
      ],
    );
    return Card(
      child: InkWell(
        onTap: widget.details == null
            ? null
            : () => widget.details!(context, row),
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: LayoutBuilder(
            builder: (context, box) {
              if (box.maxWidth < 480 ||
                  ((actions.isNotEmpty || forms.isNotEmpty) &&
                      box.maxWidth < 740)) {
                return Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    info,
                    if (status.isNotEmpty ||
                        actions.isNotEmpty ||
                        forms.isNotEmpty ||
                        widget.edit != null) ...[
                      const SizedBox(height: 10),
                      controls,
                    ],
                  ],
                );
              }
              return Row(
                children: [
                  Expanded(child: info),
                  const SizedBox(width: 12),
                  ConstrainedBox(
                    constraints: BoxConstraints(maxWidth: box.maxWidth * .55),
                    child: controls,
                  ),
                ],
              );
            },
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final compact = MediaQuery.sizeOf(context).width < 620;
    final pad = compact ? 16.0 : 24.0;
    final tools = Wrap(
      alignment: WrapAlignment.end,
      spacing: 8,
      runSpacing: 8,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        if (widget.create != null)
          FilledButton.icon(
            icon: const Icon(Icons.add),
            label: Text(context.tr(widget.createLabel!)),
            onPressed: _busy
                ? null
                : () => _perform(
                    widget.createLabel!,
                    () => widget.create!(context),
                    form: true,
                  ),
          ),
        for (final entry in widget.punches.entries)
          if (entry.key == 'Check In')
            FilledButton.icon(
              key: const Key('checkin_button'),
              icon: const Icon(Icons.login),
              label: Text(context.tr(entry.key)),
              onPressed: _busy ? null : () => _perform(entry.key, entry.value),
            )
          else
            OutlinedButton.icon(
              key: const Key('checkout_button'),
              icon: const Icon(Icons.logout),
              label: Text(context.tr(entry.key)),
              onPressed: _busy ? null : () => _perform(entry.key, entry.value),
            ),
        IconButton(
          tooltip: context.tr('Refresh'),
          onPressed: _busy ? null : _reload,
          icon: const Icon(Icons.refresh),
        ),
      ],
    );
    final search = RukunoSearchBar(
      controller: _search,
      onSubmitted: (value) {
        _query = value.trim();
        _reload(page: 1);
      },
    );
    final header = widget.directory == null
        ? Align(alignment: Alignment.centerRight, child: tools)
        : compact
        ? Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [search, const SizedBox(height: 10), tools],
          )
        : Row(
            children: [
              Expanded(child: search),
              const SizedBox(width: 16),
              Flexible(child: tools),
            ],
          );
    return FutureBuilder(
      future: _future,
      builder: (context, snap) {
        final rows = snap.data ?? [];
        final waiting = snap.connectionState == ConnectionState.waiting;
        return RefreshIndicator(
          onRefresh: _reload,
          child: CustomScrollView(
            controller: _scroll,
            physics: const AlwaysScrollableScrollPhysics(),
            slivers: [
              SliverPadding(
                padding: EdgeInsets.fromLTRB(pad, 12, pad, 12),
                sliver: SliverToBoxAdapter(child: header),
              ),
              if (_busy && ModalRoute.isCurrentOf(context) == true)
                const SliverToBoxAdapter(child: LinearProgressIndicator()),
              if ((widget.directory != null || widget.paged != null) &&
                  (_page > 1 || rows.length >= 20))
                SliverToBoxAdapter(
                  child: RukunoPaginationBar(
                    page: _page,
                    hasMore: rows.length >= 20,
                    onPageChanged: (p) => _reload(page: p),
                  ),
                ),
              if (waiting || snap.hasError || rows.isEmpty)
                SliverFillRemaining(
                  hasScrollBody: false,
                  child: waiting
                      ? const RukunoLoadingState()
                      : snap.hasError
                      ? RukunoEmptyState(
                          title: 'Could not load records',
                          subtitle: context.tr(userMessage(snap.error!)),
                          onRetry: _reload,
                        )
                      : RukunoEmptyState(
                          title: widget.emptyTitle,
                          subtitle: _query.isNotEmpty
                              ? context.tr(
                                  'Try another name, email or employee number.',
                                )
                              : widget.create != null
                              ? context.tr(
                                  'Select {value} to get started.',
                                  context.tr(widget.createLabel!),
                                )
                              : context.tr(
                                  'Pull down or select Refresh to check for updates.',
                                ),
                        ),
                )
              else
                SliverPadding(
                  padding: EdgeInsets.fromLTRB(pad, 0, pad, pad),
                  sliver: SliverList.separated(
                    itemCount: rows.length,
                    itemBuilder: (_, i) => _record(rows[i]),
                    separatorBuilder: (_, _) => const SizedBox(height: 10),
                  ),
                ),
            ],
          ),
        );
      },
    );
  }
}
