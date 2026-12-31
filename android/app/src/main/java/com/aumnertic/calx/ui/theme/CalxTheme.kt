package com.aumnertic.calx.ui.theme

import android.app.Activity
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import androidx.core.view.WindowCompat
import com.aumnertic.calx.data.ThemeMode

@Immutable
data class CalxPalette(
    val isDark: Boolean,
    val paper: Color,
    val page: Color,
    val inset: Color,
    val hover: Color,
    val elevated: Color,
    val title: Color,
    val ink: Color,
    val body: Color,
    val muted: Color,
    val dim: Color,
    val edge: Color,
    val border: Color,
    val accent: Color,
    val strong: Color,
    val accentInk: Color,
    val work: Color,
    val rest: Color,
    val over: Color,
    val wall: Color,
    val due: Color,
    val sleep: Color,
    val sleepBg: Color,
    val dangerSoft: Color,
    val warnSoft: Color,
    val workSoft: Color,
    val restSoft: Color,
    val wallSoft: Color,
)

val CalxDarkPalette = CalxPalette(
    isDark = true,
    paper = Color(0xFF171716),
    page = Color(0xFF1B1B19),
    inset = Color(0xFF21201F),
    hover = Color(0xFF252423),
    elevated = Color(0xFF232220),
    title = Color(0xFFE5E2D7),
    ink = Color(0xFFD9D7CD),
    body = Color(0xFFC1BFB3),
    muted = Color(0xFF92918B),
    dim = Color(0xFF73726E),
    edge = Color(0xFF2C2C2A),
    border = Color(0xFF343330),
    accent = Color(0xFFA19EC2),
    strong = Color(0xFFB2AED1),
    accentInk = Color(0xFF161614),
    work = Color(0xFF90A89B),
    rest = Color(0xFFDDB685),
    over = Color(0xFFBF97A4),
    wall = Color(0xFFA9ABB9),
    due = Color(0xFFBD9976),
    sleep = Color(0xFF7B84B8),
    sleepBg = Color(0x267B84B8),
    dangerSoft = Color(0x24BF97A4),
    warnSoft = Color(0x24BD9976),
    workSoft = Color(0x2490A89B),
    restSoft = Color(0x24DDB685),
    wallSoft = Color(0x22A9ABB9),
)

val CalxLightPalette = CalxPalette(
    isDark = false,
    paper = Color(0xFFF7F6F1),
    page = Color(0xFFF1F0E9),
    inset = Color(0xFFEBE9DF),
    hover = Color(0xFFE5E3D9),
    elevated = Color(0xFFFCFBF8),
    title = Color(0xFF23241F),
    ink = Color(0xFF292923),
    body = Color(0xFF484A41),
    muted = Color(0xFF696B60),
    dim = Color(0xFF6E7064),
    edge = Color(0xFFE2E0D6),
    border = Color(0xFFD5D3C7),
    accent = Color(0xFF696289),
    strong = Color(0xFF574E80),
    accentInk = Color(0xFFFFFEFA),
    work = Color(0xFF366E60),
    rest = Color(0xFF975419),
    over = Color(0xFF914D60),
    wall = Color(0xFF52647E),
    due = Color(0xFF955223),
    sleep = Color(0xFF586299),
    sleepBg = Color(0x1E586299),
    dangerSoft = Color(0x1E914D60),
    warnSoft = Color(0x1E955223),
    workSoft = Color(0x1A366E60),
    restSoft = Color(0x1A975419),
    wallSoft = Color(0x1A52647E),
)

val LocalCalxPalette = staticCompositionLocalOf { CalxDarkPalette }

object CalxTheme {
    val palette: CalxPalette
        @Composable get() = LocalCalxPalette.current
}

val HeroClockStyle = TextStyle(
    fontFamily = FontFamily.SansSerif,
    fontWeight = FontWeight.ExtraLight,
    fontSize = 62.sp,
    lineHeight = 68.sp,
    letterSpacing = (-1.5).sp,
    fontFeatureSettings = "tnum",
)

val TabularLabelStyle = TextStyle(
    fontFamily = FontFamily.SansSerif,
    fontWeight = FontWeight.Medium,
    fontSize = 12.sp,
    lineHeight = 16.sp,
    fontFeatureSettings = "tnum",
)

private val CalxTypography = Typography(
    displayLarge = HeroClockStyle,
    headlineMedium = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Medium,
        fontSize = 22.sp,
        lineHeight = 30.sp,
        letterSpacing = (-0.3).sp,
    ),
    titleLarge = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.SemiBold,
        fontSize = 18.sp,
        lineHeight = 25.sp,
    ),
    titleMedium = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Medium,
        fontSize = 15.sp,
        lineHeight = 22.sp,
    ),
    bodyLarge = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Normal,
        fontSize = 14.sp,
        lineHeight = 21.sp,
    ),
    bodyMedium = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Normal,
        fontSize = 13.sp,
        lineHeight = 19.sp,
    ),
    bodySmall = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Normal,
        fontSize = 12.sp,
        lineHeight = 17.sp,
    ),
    labelMedium = TabularLabelStyle,
    labelSmall = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Medium,
        fontSize = 11.sp,
        lineHeight = 15.sp,
        fontFeatureSettings = "tnum",
    ),
)

@Composable
fun CalxTheme(
    themeMode: ThemeMode = ThemeMode.SYSTEM,
    content: @Composable () -> Unit,
) {
    val isDark = when (themeMode) {
        ThemeMode.SYSTEM -> isSystemInDarkTheme()
        ThemeMode.DARK -> true
        ThemeMode.LIGHT -> false
    }
    val palette = if (isDark) CalxDarkPalette else CalxLightPalette

    val colorScheme = if (isDark) {
        darkColorScheme(
            primary = palette.accent,
            onPrimary = palette.accentInk,
            secondary = palette.work,
            onSecondary = palette.paper,
            tertiary = palette.rest,
            background = palette.paper,
            onBackground = palette.ink,
            surface = palette.page,
            onSurface = palette.ink,
            surfaceVariant = palette.inset,
            onSurfaceVariant = palette.muted,
            outline = palette.border,
            outlineVariant = palette.edge,
            error = palette.over,
            onError = palette.paper,
        )
    } else {
        lightColorScheme(
            primary = palette.accent,
            onPrimary = palette.accentInk,
            secondary = palette.work,
            onSecondary = palette.accentInk,
            tertiary = palette.rest,
            background = palette.paper,
            onBackground = palette.ink,
            surface = palette.page,
            onSurface = palette.ink,
            surfaceVariant = palette.inset,
            onSurfaceVariant = palette.muted,
            outline = palette.border,
            outlineVariant = palette.edge,
            error = palette.over,
            onError = palette.accentInk,
        )
    }

    val view = LocalView.current
    if (!view.isInEditMode) {
        SideEffect {
            val window = (view.context as? Activity)?.window ?: return@SideEffect
            val insets = WindowCompat.getInsetsController(window, view)
            insets.isAppearanceLightStatusBars = !isDark
            insets.isAppearanceLightNavigationBars = !isDark
        }
    }

    CompositionLocalProvider(LocalCalxPalette provides palette) {
        MaterialTheme(
            colorScheme = colorScheme,
            typography = CalxTypography,
            content = content,
        )
    }
}
