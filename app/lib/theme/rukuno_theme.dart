import 'package:material_ui/material_ui.dart';

import '../language.dart';

class RukunoTheme {
  static const String brandName = 'Rukuno';
  static const String tagline = 'Harmony in Every Workplace.';
  static const String subtitle =
      'Bringing people, processes, and workplaces together.';

  static const Color primary = Color(0xFF0B5BCC);
  static const Color accent = Color(0xFF126BE0);
  static const Color tint = Color(0xFFE5F1FF);
  static const Color surface = Color(0xFFF4F8FD);
  static const Color card = Colors.white;
  static const Color border = Color(0xFFDAE6F3);
  static const Color textPrimary = Color(0xFF0D2C50);
  static const Color textMuted = Color(0xFF506881);

  static ThemeData light() {
    final base = ThemeData(
      useMaterial3: true,
      fontFamily: 'Plus Jakarta Sans',
      colorScheme: ColorScheme.fromSeed(
        seedColor: primary,
        primary: primary,
        secondary: accent,
        tertiary: const Color(0xFF087F8C),
        primaryContainer: tint,
        onPrimaryContainer: textPrimary,
        tertiaryContainer: const Color(0xFFDDF7FA),
        onTertiaryContainer: textPrimary,
        surface: card,
        surfaceContainer: surface,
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
          side: const BorderSide(color: Color(0xFFB4CDE8)),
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
          borderSide: const BorderSide(color: Color(0xFFB6CCE3)),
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
              Text(
                context.tr(RukunoTheme.tagline),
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
