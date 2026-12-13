import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'language.dart';
import 'screens/login_screen.dart';
import 'screens/shell_screen.dart';
import 'services/api_client.dart';
import 'theme/rukuno_theme.dart';

void main() {
  runApp(RukunoApp(api: RukunoApiClient()));
}

class RukunoApp extends StatefulWidget {
  final RukunoApiClient api;
  const RukunoApp({super.key, required this.api});

  @override
  State<RukunoApp> createState() => _RukunoAppState();
}

class _RukunoAppState extends State<RukunoApp> {
  bool _ready = false;
  Locale? _locale;
  static const _languageKey = 'rukuno.language';

  @override
  void initState() {
    super.initState();
    _init();
  }

  Future<void> _init() async {
    await widget.api.restoreSession();
    try {
      final code = (await SharedPreferences.getInstance()).getString(
        _languageKey,
      );
      if (code != null && languages.containsKey(code)) _locale = Locale(code);
    } catch (_) {
      // Use the device locale when local storage is unavailable.
    }
    if (mounted) setState(() => _ready = true);
  }

  Future<void> _changeLanguage(String code) async {
    setState(() => _locale = Locale(code));
    try {
      await (await SharedPreferences.getInstance()).setString(
        _languageKey,
        code,
      );
    } catch (_) {
      // The selected language still works for this session.
    }
  }

  @override
  Widget build(BuildContext context) {
    final authed = widget.api.session != null;
    return MaterialApp(
      title: '${RukunoTheme.brandName} HRIS',
      locale: _locale,
      supportedLocales: languages.keys.map((code) => Locale(code)),
      localizationsDelegates: GlobalMaterialLocalizations.delegates,
      debugShowCheckedModeBanner: false,
      theme: RukunoTheme.light(),
      home: !_ready
          ? const Scaffold(body: Center(child: CircularProgressIndicator()))
          : authed
          ? ShellScreen(
              api: widget.api,
              onLanguage: _changeLanguage,
              onLoggedOut: () => setState(() {}),
            )
          : LoginScreen(
              api: widget.api,
              onLanguage: _changeLanguage,
              onAuthenticated: () => setState(() {}),
            ),
    );
  }
}
