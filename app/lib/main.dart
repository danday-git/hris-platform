import 'package:material_ui/material_ui.dart';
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

  @override
  void initState() {
    super.initState();
    _init();
  }

  Future<void> _init() async {
    await widget.api.restoreSession();
    if (mounted) setState(() => _ready = true);
  }

  @override
  Widget build(BuildContext context) {
    final authed = widget.api.session != null;
    return MaterialApp(
      title: '${RukunoTheme.brandName} HRIS',
      debugShowCheckedModeBanner: false,
      theme: RukunoTheme.light(),
      home: !_ready
          ? const Scaffold(body: Center(child: CircularProgressIndicator()))
          : authed
              ? ShellScreen(api: widget.api, onLoggedOut: () => setState(() {}))
              : LoginScreen(api: widget.api, onAuthenticated: () => setState(() {})),
    );
  }
}
