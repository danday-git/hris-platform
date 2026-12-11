import 'package:flutter/material.dart';
import 'screens/dashboard_view.dart';
import 'screens/module_views.dart';
import 'services/api_client.dart';
import 'theme/peoplexio_theme.dart';

void main() {
  runApp(const PeoplexioApp());
}

class PeoplexioApp extends StatelessWidget {
  const PeoplexioApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Rukuno — Harmony in Every Workplace.',
      debugShowCheckedModeBanner: false,
      theme: buildPeoplexioTheme(),
      home: const PeoplexioShell(),
    );
  }
}

class PeoplexioShell extends StatefulWidget {
  const PeoplexioShell({super.key});

  @override
  State<PeoplexioShell> createState() => _PeoplexioShellState();
}

class _PeoplexioShellState extends State<PeoplexioShell> {
  final ApiClient _api = ApiClient();
  int _selectedIndex = 0;
  int _authEpoch = 0;
  bool _bootstrapping = true;
  String? _authError;

  static const _navItems = [
    (label: 'Dashboard', icon: Icons.dashboard_rounded),
    (label: 'People', icon: Icons.people_alt_outlined),
    (label: 'Hiring', icon: Icons.work_outline_rounded),
    (label: 'Devices', icon: Icons.laptop_mac_rounded),
    (label: 'Leave', icon: Icons.event_available_rounded),
    (label: 'Salary', icon: Icons.payments_outlined),
  ];

  @override
  void initState() {
    super.initState();
    _autoLoginDemo();
  }

  Future<void> _autoLoginDemo() async {
    setState(() {
      _bootstrapping = true;
      _authError = null;
    });
    try {
      await _api.login('admin@rukuno.io', 'admin123');
      setState(() => _bootstrapping = false);
    } catch (e) {
      setState(() {
        _authError = e.toString();
        _bootstrapping = false;
      });
    }
  }

  Future<void> _showLoginDialog() async {
    final email = TextEditingController(text: 'admin@rukuno.io');
    final pass = TextEditingController(text: 'admin123');
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Sign in to Rukuno'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            TextField(controller: email, decoration: const InputDecoration(labelText: 'Email')),
            TextField(
              controller: pass,
              obscureText: true,
              decoration: const InputDecoration(labelText: 'Password'),
            ),
          ],
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Login')),
        ],
      ),
    );
    if (ok == true) {
      try {
        await _api.login(email.text.trim(), pass.text);
        setState(() {
          _authError = null;
          _authEpoch++;
          _selectedIndex = 0;
        });
      } catch (e) {
        if (mounted) {
          ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('$e')));
        }
      }
    }
  }

  Widget _buildBody() {
    if (_bootstrapping) {
      return const Center(child: CircularProgressIndicator());
    }
    if (!_api.isAuthenticated) {
      return Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const Text('Unable to connect to HRIS API', style: TextStyle(fontSize: 18, fontWeight: FontWeight.w700)),
            if (_authError != null) ...[
              const SizedBox(height: 8),
              Text(_authError!, style: const TextStyle(color: PeoplexioColors.textMuted)),
            ],
            const SizedBox(height: 16),
            FilledButton(onPressed: _autoLoginDemo, child: const Text('Retry Demo Login')),
          ],
        ),
      );
    }
    Widget page;
    switch (_selectedIndex) {
      case 0:
        page = DashboardView(
          api: _api,
          onNavigate: (idx) => setState(() => _selectedIndex = idx),
        );
      case 1:
        page = PeopleView(api: _api);
      case 2:
        page = HiringView(api: _api);
      case 3:
        page = DevicesView(api: _api);
      case 4:
        page = LeaveView(api: _api);
      case 5:
        page = SalaryView(api: _api);
      default:
        page = DashboardView(
          api: _api,
          onNavigate: (idx) => setState(() => _selectedIndex = idx),
        );
    }
    return KeyedSubtree(key: ValueKey(_authEpoch), child: page);
  }

  @override
  Widget build(BuildContext context) {
    final width = MediaQuery.sizeOf(context).width;
    final isDesktop = width >= 900;

    return Container(
      decoration: const BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [PeoplexioColors.canvasTop, PeoplexioColors.canvasBottom],
        ),
      ),
      child: Scaffold(
        backgroundColor: Colors.transparent,
        bottomNavigationBar: isDesktop
            ? null
            : NavigationBar(
                selectedIndex: _selectedIndex,
                onDestinationSelected: (i) => setState(() => _selectedIndex = i),
                destinations: _navItems
                    .map((n) => NavigationDestination(icon: Icon(n.icon), label: n.label))
                    .toList(),
              ),
        body: SafeArea(
          child: Column(
            children: [
              _buildTopBar(isDesktop),
              Expanded(child: _buildBody()),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildTopBar(bool isDesktop) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(24, 14, 24, 8),
      child: Row(
        children: [
          // Brand Logo
          Row(
            children: [
              Container(
                width: 36,
                height: 36,
                decoration: BoxDecoration(
                  gradient: const LinearGradient(
                    colors: [PeoplexioColors.violet, PeoplexioColors.navActive],
                  ),
                  borderRadius: BorderRadius.circular(11),
                ),
                alignment: Alignment.center,
                child: const Text('R',
                    style: TextStyle(
                        color: Colors.white,
                        fontSize: 20,
                        fontWeight: FontWeight.w800)),
              ),
              const SizedBox(width: 10),
              const Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('Rukuno',
                      style: TextStyle(
                          fontSize: 17,
                          fontWeight: FontWeight.w800,
                          color: PeoplexioColors.textPrimary)),
                  Text('Harmony in Every Workplace.',
                      style: TextStyle(
                          fontSize: 10.5, color: PeoplexioColors.textMuted)),
                ],
              ),
            ],
          ),
          const Spacer(),
          // Pill Navigation Bar (Desktop / Tablet)
          if (isDesktop)
            Container(
              padding: const EdgeInsets.all(5),
              decoration: BoxDecoration(
                color: PeoplexioColors.surface,
                borderRadius: BorderRadius.circular(32),
                border: Border.all(color: PeoplexioColors.border),
              ),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: List.generate(_navItems.length, (i) {
                  final item = _navItems[i];
                  final active = _selectedIndex == i;
                  return InkWell(
                    onTap: () => setState(() => _selectedIndex = i),
                    borderRadius: BorderRadius.circular(24),
                    child: Container(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 14, vertical: 8),
                      decoration: BoxDecoration(
                        color: active
                            ? PeoplexioColors.navActive
                            : Colors.transparent,
                        borderRadius: BorderRadius.circular(24),
                      ),
                      child: Row(
                        children: [
                          Icon(item.icon,
                              size: 16,
                              color: active
                                  ? Colors.white
                                  : PeoplexioColors.textMuted),
                          const SizedBox(width: 6),
                          Text(item.label,
                              style: TextStyle(
                                fontSize: 13,
                                fontWeight:
                                    active ? FontWeight.w600 : FontWeight.w500,
                                color: active
                                    ? Colors.white
                                    : PeoplexioColors.textPrimary,
                              )),
                        ],
                      ),
                    ),
                  );
                }),
              ),
            ),
          const Spacer(),
          // Utility buttons
          Row(
            children: [
              if (isDesktop)
                Container(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                  decoration: BoxDecoration(
                    color: PeoplexioColors.surface,
                    borderRadius: BorderRadius.circular(24),
                    border: Border.all(color: PeoplexioColors.border),
                  ),
                  child: const Row(
                    children: [
                      Icon(Icons.settings_outlined, size: 16),
                      SizedBox(width: 6),
                      Text('Settings',
                          style: TextStyle(
                              fontSize: 12.5, fontWeight: FontWeight.w600)),
                    ],
                  ),
                ),
              const SizedBox(width: 8),
              IconButton(
                onPressed: _showLoginDialog,
                tooltip: 'Switch User / Login',
                style: IconButton.styleFrom(
                  backgroundColor: PeoplexioColors.surface,
                ),
                icon: const Icon(Icons.person_outline_rounded, size: 20),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
