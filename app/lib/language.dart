import 'package:intl/intl.dart';
import 'package:material_ui/material_ui.dart';

import 'translations.dart';

const languages = {
  'en': 'English',
  'id': 'Bahasa Indonesia',
  'zh': '简体中文',
  'ja': '日本語',
  'es': 'Español',
};

extension RukunoLanguage on BuildContext {
  String get language => Localizations.localeOf(this).languageCode;

  String tr(String key, [Object? value]) {
    final text = translations[language]?[key] ?? key;
    return text.replaceAll('{value}', value?.toString() ?? '-');
  }

  String displayDate(String? raw) {
    if (raw == null) return tr('Not provided');
    final day = DateTime.tryParse(raw);
    return day == null ? raw : DateFormat.yMMMd(language).format(day);
  }
}

class LanguageMenu extends StatelessWidget {
  final ValueChanged<String> onSelected;
  const LanguageMenu(this.onSelected, {super.key});

  @override
  Widget build(BuildContext context) => PopupMenuButton<String>(
    key: const Key('language_menu'),
    tooltip: context.tr('Language'),
    icon: const Icon(Icons.language),
    onSelected: onSelected,
    itemBuilder: (_) => [
      for (final entry in languages.entries)
        CheckedPopupMenuItem(
          value: entry.key,
          checked: entry.key == context.language,
          child: Text(entry.value),
        ),
    ],
  );
}
