import 'package:material_ui/material_ui.dart';

class RukunoTheme {
  static const String brandName = 'Rukuno';
  static const String tagline = 'Harmony in Every Workplace.';
  static const String subtitle =
      'Bringing people, processes, and workplaces together.';

  static const Color primary = Color(0xFF5539C6);
  static const Color accent = Color(0xFF7C5CFC);
  static const Color tint = Color(0xFFEEEAFE);
  static const Color surface = Color(0xFFF8F7FC);
  static const Color card = Colors.white;
  static const Color border = Color(0xFFE6E4F0);
  static const Color textPrimary = Color(0xFF1F1B4D);
  static const Color textMuted = Color(0xFF64627A);

  static ThemeData light() {
    final base = ThemeData(
      useMaterial3: true,
      fontFamily: 'Plus Jakarta Sans',
      colorScheme: ColorScheme.fromSeed(
        seedColor: primary,
        primary: primary,
        secondary: accent,
        surface: card,
        onSurface: textPrimary,
        onSurfaceVariant: textMuted,
        secondaryContainer: tint,
        onSecondaryContainer: primary,
        outlineVariant: border,
      ),
      scaffoldBackgroundColor: surface,
    );
    final shape = RoundedRectangleBorder(
      borderRadius: BorderRadius.circular(14),
    );
    return base.copyWith(
      filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
          shape: shape,
          minimumSize: const Size(64, 46),
        ),
      ),
      outlinedButtonTheme: OutlinedButtonThemeData(
        style: OutlinedButton.styleFrom(
          shape: shape,
          minimumSize: const Size(64, 46),
          side: const BorderSide(color: Color(0xFFC9C3E3)),
        ),
      ),
      tabBarTheme: const TabBarThemeData(
        labelColor: primary,
        unselectedLabelColor: textMuted,
        labelStyle: TextStyle(fontSize: 14, fontWeight: FontWeight.w600),
      ),
      navigationBarTheme: const NavigationBarThemeData(
        backgroundColor: card,
        indicatorColor: tint,
        elevation: 0,
        labelTextStyle: WidgetStatePropertyAll(
          TextStyle(fontSize: 12, fontWeight: FontWeight.w600),
        ),
      ),
      dialogTheme: const DialogThemeData(
        backgroundColor: card,
        insetPadding: EdgeInsets.symmetric(horizontal: 16, vertical: 12),
      ),
      appBarTheme: AppBarTheme(
        backgroundColor: card,
        foregroundColor: textPrimary,
        elevation: 0,
        scrolledUnderElevation: 0,
        centerTitle: false,
        titleTextStyle: base.textTheme.titleLarge!.copyWith(
          color: textPrimary,
          fontSize: 19,
          fontWeight: FontWeight.w700,
        ),
        surfaceTintColor: Colors.transparent,
      ),
      cardTheme: CardThemeData(
        color: card,
        elevation: 0,
        margin: EdgeInsets.zero,
        clipBehavior: Clip.antiAlias,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(20),
          side: const BorderSide(color: border),
        ),
      ),
      inputDecorationTheme: InputDecorationTheme(
        filled: true,
        fillColor: Colors.white,
        contentPadding: const EdgeInsets.symmetric(
          horizontal: 14,
          vertical: 12,
        ),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(14),
          borderSide: const BorderSide(color: border),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(14),
          borderSide: const BorderSide(color: Color(0xFFCAC6DA)),
        ),
      ),
    );
  }
}

class RukunoBrand extends StatelessWidget {
  final bool showTagline;
  const RukunoBrand({super.key, this.showTagline = false});

  @override
  Widget build(BuildContext context) => Row(
    children: [
      Container(
        height: 38,
        width: 38,
        decoration: BoxDecoration(
          gradient: const LinearGradient(
            colors: [RukunoTheme.accent, RukunoTheme.primary],
            end: Alignment.bottomRight,
          ),
          borderRadius: BorderRadius.circular(13),
        ),
        alignment: Alignment.center,
        child: const Text(
          'R',
          style: TextStyle(
            color: Colors.white,
            fontWeight: FontWeight.w900,
            fontSize: 25,
          ),
        ),
      ),
      const SizedBox(width: 10),
      Flexible(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text(
              RukunoTheme.brandName,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                height: 1.15,
                color: RukunoTheme.textPrimary,
                letterSpacing: -0.8,
                fontSize: 25,
                fontWeight: FontWeight.w800,
              ),
            ),
            if (showTagline)
              const Text(
                RukunoTheme.tagline,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(fontSize: 10, fontWeight: FontWeight.w600),
              ),
          ],
        ),
      ),
    ],
  );
}
