import 'package:material_ui/material_ui.dart';

import '../language.dart';
import '../services/api_client.dart';
import '../theme/rukuno_theme.dart';

String userMessage(Object error) {
  if (error is ApiException) {
    if (error.statusCode == 401) {
      return 'Your session has expired. Sign out and sign in again.';
    }
    if (error.statusCode == 403) {
      return 'You don’t have access to this action in this company.';
    }
    if (error.statusCode == 429) {
      return 'Too many requests. Please wait a moment and try again.';
    }
    if (error.statusCode < 500) return error.message;
    return 'The service is unavailable. Try again in a moment.';
  }
  return 'Could not connect to Rukuno. Check your connection and try again.';
}

String readable(String value) {
  final text = value.trim().replaceAll('_', ' ');
  return text.isEmpty ? '' : '${text[0].toUpperCase()}${text.substring(1)}';
}

class RukunoStatusBadge extends StatelessWidget {
  final String status;
  const RukunoStatusBadge({super.key, required this.status});

  @override
  Widget build(BuildContext context) {
    final color = switch (status.toLowerCase()) {
      'active' ||
      'approved' ||
      'finalized' ||
      'present' ||
      'completed' ||
      'reimbursed' ||
      'hired' ||
      'open' => const Color(0xFF11654C),
      'pending' ||
      'pending_approval' ||
      'submitted' ||
      'draft' ||
      'processing' ||
      'onboarding' ||
      'expiring' => const Color(0xFF924506),
      'rejected' ||
      'cancelled' ||
      'absent' ||
      'terminated' => const Color(0xFFAD2435),
      _ => RukunoTheme.primary,
    };
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
      decoration: BoxDecoration(
        color: color.withValues(alpha: .09),
        borderRadius: BorderRadius.circular(20),
      ),
      child: Text(
        context.tr(readable(status)),
        style: TextStyle(
          color: color,
          fontSize: 12,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}

class RukunoKpiCard extends StatelessWidget {
  final String label;
  final String value;
  final IconData icon;
  final Color color;
  final VoidCallback? onTap;

  const RukunoKpiCard({
    super.key,
    required this.label,
    required this.value,
    required this.icon,
    required this.color,
    this.onTap,
  });

  @override
  Widget build(BuildContext context) => Material(
    type: MaterialType.transparency,
    child: InkWell(
      borderRadius: BorderRadius.circular(14),
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 4),
        child: Column(
          children: [
            FittedBox(
              fit: BoxFit.scaleDown,
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Container(
                    decoration: BoxDecoration(
                      color: color.withValues(alpha: .11),
                      borderRadius: BorderRadius.circular(12),
                    ),
                    padding: const EdgeInsets.all(7),
                    child: Icon(icon, size: 20, color: color),
                  ),
                  const SizedBox(width: 10),
                  Text(
                    value,
                    style: TextStyle(
                      fontWeight: FontWeight.w600,
                      fontSize: MediaQuery.sizeOf(context).width < 600
                          ? 26
                          : 36,
                      height: 1.1,
                      fontFeatures: [FontFeature.tabularFigures()],
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(height: 4),
            Text(
              context.tr(label),
              textAlign: TextAlign.center,
              style: TextStyle(
                color: RukunoTheme.textPrimary,
                fontWeight: FontWeight.w600,
                fontSize: MediaQuery.sizeOf(context).width < 410 ? 11 : 13,
              ),
            ),
          ],
        ),
      ),
    ),
  );
}

class RukunoLoadingState extends StatelessWidget {
  const RukunoLoadingState({super.key});
  @override
  Widget build(BuildContext context) => Center(
    child: CircularProgressIndicator(
      semanticsLabel: context.tr('Loading records'),
    ),
  );
}

class RukunoEmptyState extends StatelessWidget {
  final String title;
  final String subtitle;
  final VoidCallback? onRetry;
  const RukunoEmptyState({
    super.key,
    required this.title,
    this.subtitle = '',
    this.onRetry,
  });

  @override
  Widget build(BuildContext context) => Center(
    child: SingleChildScrollView(
      padding: const EdgeInsets.all(24),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          CircleAvatar(
            radius: 28,
            backgroundColor: RukunoTheme.tint,
            child: Icon(
              onRetry == null ? Icons.inbox_outlined : Icons.cloud_off_outlined,
              color: RukunoTheme.primary,
              size: 28,
            ),
          ),
          const SizedBox(height: 14),
          Text(
            context.tr(title),
            textAlign: TextAlign.center,
            style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w600),
          ),
          if (subtitle.isNotEmpty) ...[
            const SizedBox(height: 6),
            Text(
              subtitle,
              textAlign: TextAlign.center,
              style: const TextStyle(color: RukunoTheme.textMuted),
            ),
          ],
          if (onRetry != null) ...[
            const SizedBox(height: 16),
            FilledButton.icon(
              onPressed: onRetry,
              icon: const Icon(Icons.refresh),
              label: Text(context.tr('Try again')),
            ),
          ],
        ],
      ),
    ),
  );
}

class RukunoSearchBar extends StatelessWidget {
  final TextEditingController controller;
  final ValueChanged<String> onSubmitted;
  const RukunoSearchBar({
    super.key,
    required this.controller,
    required this.onSubmitted,
  });

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: controller,
    builder: (context, value, _) => TextField(
      controller: controller,
      textInputAction: TextInputAction.search,
      onSubmitted: onSubmitted,
      decoration: InputDecoration(
        labelText: context.tr('Search employees'),
        hintText: context.tr('Name, email or number'),
        prefixIcon: IconButton(
          tooltip: context.tr('Search'),
          icon: const Icon(Icons.search),
          onPressed: () => onSubmitted(controller.text),
        ),
        suffixIcon: value.text.isEmpty
            ? null
            : IconButton(
                tooltip: context.tr('Clear search'),
                icon: const Icon(Icons.close),
                onPressed: () {
                  controller.clear();
                  onSubmitted('');
                },
              ),
      ),
    ),
  );
}

class RukunoPaginationBar extends StatelessWidget {
  final int page;
  final bool hasMore;
  final ValueChanged<int> onPageChanged;
  const RukunoPaginationBar({
    super.key,
    required this.page,
    required this.hasMore,
    required this.onPageChanged,
  });
  @override
  Widget build(BuildContext context) => Row(
    mainAxisAlignment: MainAxisAlignment.center,
    children: [
      IconButton(
        tooltip: context.tr('Previous page'),
        onPressed: page > 1 ? () => onPageChanged(page - 1) : null,
        icon: const Icon(Icons.chevron_left),
      ),
      Text(context.tr('Page {value}', page)),
      IconButton(
        tooltip: context.tr('Next page'),
        onPressed: hasMore ? () => onPageChanged(page + 1) : null,
        icon: const Icon(Icons.chevron_right),
      ),
    ],
  );
}

Future<bool> showRukunoConfirmDialog(
  BuildContext context, {
  required String title,
  required String message,
  String confirmLabel = 'Confirm',
}) async =>
    await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        scrollable: true,
        title: Text(title),
        content: Text(message),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: Text(context.tr('Cancel')),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, true),
            child: Text(context.tr(confirmLabel)),
          ),
        ],
      ),
    ) ??
    false;

void showRukunoToast(
  BuildContext context,
  String message, {
  bool isError = false,
}) {
  ScaffoldMessenger.of(context)
    ..hideCurrentSnackBar()
    ..showSnackBar(
      SnackBar(
        behavior: SnackBarBehavior.floating,
        content: Text(message),
        backgroundColor: isError
            ? const Color(0xFFAD2435)
            : RukunoTheme.textPrimary,
      ),
    );
}
