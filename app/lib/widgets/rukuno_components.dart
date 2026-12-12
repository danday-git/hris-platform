import 'package:flutter/material.dart';
import '../theme/rukuno_theme.dart';

class RukunoStatusBadge extends StatelessWidget {
  final String status;
  const RukunoStatusBadge({super.key, required this.status});

  Color _colorFor(String s) {
    switch (s.toLowerCase()) {
      case 'active':
      case 'approved':
      case 'finalized':
      case 'present':
      case 'completed':
      case 'reimbursed':
      case 'hired':
        return const Color(0xFF15803D);
      case 'pending':
      case 'pending_approval':
      case 'submitted':
      case 'draft':
      case 'processing':
      case 'onboarding':
        return const Color(0xFFB45309);
      case 'rejected':
      case 'cancelled':
      case 'absent':
      case 'terminated':
        return const Color(0xFFB91C1C);
      default:
        return RukunoTheme.primary;
    }
  }

  @override
  Widget build(BuildContext context) {
    final c = _colorFor(status);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      decoration: BoxDecoration(
        color: c.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(
        status.replaceAll('_', ' ').toUpperCase(),
        style: TextStyle(color: c, fontSize: 11, fontWeight: FontWeight.w600),
      ),
    );
  }
}

class RukunoKpiCard extends StatelessWidget {
  final String label;
  final String value;
  final IconData icon;
  final String? helper;

  const RukunoKpiCard({
    super.key,
    required this.label,
    required this.value,
    required this.icon,
    this.helper,
  });

  @override
  Widget build(BuildContext context) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(icon, size: 18, color: RukunoTheme.accent),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    label,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(fontSize: 12, color: RukunoTheme.textMuted, fontWeight: FontWeight.w500),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 10),
            Text(
              value,
              style: const TextStyle(fontSize: 24, fontWeight: FontWeight.w700, color: RukunoTheme.textPrimary),
            ),
            if (helper != null) ...[
              const SizedBox(height: 4),
              Text(helper!, style: const TextStyle(fontSize: 12, color: RukunoTheme.textMuted)),
            ],
          ],
        ),
      ),
    );
  }
}

class RukunoLoadingState extends StatelessWidget {
  final String message;
  const RukunoLoadingState({super.key, this.message = 'Loading data...'});

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(32),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const CircularProgressIndicator(),
            const SizedBox(height: 12),
            Text(message, style: const TextStyle(color: RukunoTheme.textMuted)),
          ],
        ),
      ),
    );
  }
}

class RukunoEmptyState extends StatelessWidget {
  final String title;
  final String subtitle;
  const RukunoEmptyState({super.key, required this.title, this.subtitle = ''});

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(32),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const Icon(Icons.inbox_outlined, size: 42, color: RukunoTheme.textMuted),
            const SizedBox(height: 10),
            Text(title, style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w600)),
            const SizedBox(height: 4),
            Text(subtitle, textAlign: TextAlign.center, style: const TextStyle(color: RukunoTheme.textMuted)),
          ],
        ),
      ),
    );
  }
}

class RukunoErrorState extends StatelessWidget {
  final String message;
  final VoidCallback onRetry;
  const RukunoErrorState({super.key, required this.message, required this.onRetry});

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const Icon(Icons.error_outline, size: 40, color: Color(0xFFB91C1C)),
            const SizedBox(height: 8),
            Text(message, textAlign: TextAlign.center),
            const SizedBox(height: 12),
            FilledButton.icon(onPressed: onRetry, icon: const Icon(Icons.refresh), label: const Text('Retry')),
          ],
        ),
      ),
    );
  }
}

class RukunoSearchBar extends StatelessWidget {
  final TextEditingController controller;
  final String hint;
  final ValueChanged<String> onSubmitted;

  const RukunoSearchBar({
    super.key,
    required this.controller,
    required this.hint,
    required this.onSubmitted,
  });

  @override
  Widget build(BuildContext context) {
    return TextField(
      controller: controller,
      onSubmitted: onSubmitted,
      decoration: InputDecoration(
        hintText: hint,
        prefixIcon: const Icon(Icons.search),
        suffixIcon: IconButton(
          icon: const Icon(Icons.arrow_forward),
          onPressed: () => onSubmitted(controller.text),
        ),
      ),
    );
  }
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
  Widget build(BuildContext context) {
    return Row(
      mainAxisAlignment: MainAxisAlignment.end,
      children: [
        Text('Page $page', style: const TextStyle(color: RukunoTheme.textMuted)),
        const SizedBox(width: 12),
        OutlinedButton(
          onPressed: page > 1 ? () => onPageChanged(page - 1) : null,
          child: const Text('Previous'),
        ),
        const SizedBox(width: 8),
        OutlinedButton(
          onPressed: hasMore ? () => onPageChanged(page + 1) : null,
          child: const Text('Next'),
        ),
      ],
    );
  }
}

Future<bool> showRukunoConfirmDialog(
  BuildContext context, {
  required String title,
  required String message,
  String confirmLabel = 'Confirm',
}) async {
  final res = await showDialog<bool>(
    context: context,
    builder: (ctx) => AlertDialog(
      title: Text(title),
      content: Text(message),
      actions: [
        TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
        FilledButton(onPressed: () => Navigator.pop(ctx, true), child: Text(confirmLabel)),
      ],
    ),
  );
  return res ?? false;
}

void showRukunoToast(BuildContext context, String message, {bool isError = false}) {
  ScaffoldMessenger.of(context).showSnackBar(
    SnackBar(
      content: Text(message),
      backgroundColor: isError ? const Color(0xFFB91C1C) : RukunoTheme.primary,
    ),
  );
}
