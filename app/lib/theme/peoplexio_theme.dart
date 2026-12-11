import 'package:flutter/material.dart';

class PeoplexioColors {
  static const canvasTop = Color(0xFFF4F1FC);
  static const canvasBottom = Color(0xFFFDF8F1);
  static const surface = Color(0xFFFFFFFF);
  static const border = Color(0xFFECE8F6);

  static const deepIndigo = Color(0xFF211C4E);
  static const navActive = Color(0xFF4D349A);
  static const violet = Color(0xFF7B5CFA);
  static const violetLight = Color(0xFF9C84FF);
  static const lavenderSoft = Color(0xFFECE7FE);
  static const lavenderCard = Color(0xFFDAD1FA);
  static const creamSoft = Color(0xFFFDF2D6);

  static const textPrimary = Color(0xFF17142B);
  static const textMuted = Color(0xFF6F6B88);
  static const success = Color(0xFF22A06B);
  static const warning = Color(0xFFD97706);
}

ThemeData buildPeoplexioTheme() {
  return ThemeData(
    useMaterial3: true,
    scaffoldBackgroundColor: PeoplexioColors.canvasTop,
    colorScheme: ColorScheme.fromSeed(
      seedColor: PeoplexioColors.violet,
      primary: PeoplexioColors.violet,
      secondary: PeoplexioColors.deepIndigo,
      surface: PeoplexioColors.surface,
    ),
    textTheme: const TextTheme(
      headlineLarge: TextStyle(
        fontSize: 32,
        fontWeight: FontWeight.w700,
        color: PeoplexioColors.textPrimary,
        letterSpacing: -0.6,
      ),
      titleLarge: TextStyle(
        fontSize: 18,
        fontWeight: FontWeight.w700,
        color: PeoplexioColors.textPrimary,
      ),
      titleMedium: TextStyle(
        fontSize: 15,
        fontWeight: FontWeight.w600,
        color: PeoplexioColors.textPrimary,
      ),
      bodyMedium: TextStyle(
        fontSize: 13.5,
        color: PeoplexioColors.textPrimary,
      ),
      bodySmall: TextStyle(
        fontSize: 12,
        color: PeoplexioColors.textMuted,
      ),
    ),
  );
}
