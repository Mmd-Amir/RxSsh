package app.rxssh.ui

import android.content.Context
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.sp
import app.rxssh.R

/** Design tokens of the "departure board" look shared with the Windows app. */
data class RxColors(
    val ground: Color,
    val panel: Color,
    val panel2: Color,
    val line: Color,
    val ink: Color,
    val ink2: Color,
    val ink3: Color,
    val ok: Color,
    val warn: Color,
    val danger: Color,
    val dark: Boolean,
)

val DarkRx = RxColors(
    ground = Color(0xFF0F0F0F), panel = Color(0xFF171717), panel2 = Color(0xFF1F1F1F), line = Color(0xFF2E2E2E),
    ink = Color(0xFFF4F4F4), ink2 = Color(0xFFC4C4C4), ink3 = Color(0xFF8A8A8A),
    ok = Color(0xFF30D158), warn = Color(0xFFFFD60A), danger = Color(0xFFFF453A), dark = true,
)

val LightRx = RxColors(
    ground = Color(0xFFFAFAF9), panel = Color(0xFFFFFFFF), panel2 = Color(0xFFF2F2F0), line = Color(0xFFE2E2DF),
    ink = Color(0xFF111111), ink2 = Color(0xFF3D3D3D), ink3 = Color(0xFF7A7A7A),
    ok = Color(0xFF1E9E45), warn = Color(0xFFB98900), danger = Color(0xFFD93025), dark = false,
)

val LocalRx = staticCompositionLocalOf { DarkRx }

val Vazir = FontFamily(
    Font(R.font.vazirmatn_regular, FontWeight.Normal),
    Font(R.font.vazirmatn_medium, FontWeight.Medium),
    Font(R.font.vazirmatn_bold, FontWeight.Bold),
)

object UiPrefs {
    /** dark | light | system */
    var theme by mutableStateOf("dark")
        private set
    var onboarded by mutableStateOf(false)
        private set

    fun load(ctx: Context) {
        val p = ctx.getSharedPreferences("ui", Context.MODE_PRIVATE)
        theme = p.getString("theme", "dark") ?: "dark"
        onboarded = p.getBoolean("onboarded", false)
    }

    fun setTheme(ctx: Context, v: String) {
        theme = v
        ctx.getSharedPreferences("ui", Context.MODE_PRIVATE).edit().putString("theme", v).apply()
    }

    fun setOnboarded(ctx: Context, v: Boolean) {
        onboarded = v
        ctx.getSharedPreferences("ui", Context.MODE_PRIVATE).edit().putBoolean("onboarded", v).apply()
    }
}

@Composable
fun RxTheme(content: @Composable () -> Unit) {
    val dark = when (UiPrefs.theme) {
        "light" -> false
        "system" -> isSystemInDarkTheme()
        else -> true
    }
    val c = if (dark) DarkRx else LightRx
    val scheme = if (dark) {
        darkColorScheme(
            primary = c.ink, onPrimary = c.ground, secondary = c.ink2, onSecondary = c.ground,
            background = c.ground, onBackground = c.ink, surface = c.panel, onSurface = c.ink,
            surfaceVariant = c.panel2, onSurfaceVariant = c.ink2, outline = c.line, outlineVariant = c.line,
            error = c.danger, onError = Color.White, surfaceContainer = c.panel, surfaceContainerHigh = c.panel2,
            surfaceContainerHighest = c.panel2, surfaceContainerLow = c.panel, primaryContainer = c.panel2, onPrimaryContainer = c.ink,
        )
    } else {
        lightColorScheme(
            primary = c.ink, onPrimary = c.ground, secondary = c.ink2, onSecondary = c.ground,
            background = c.ground, onBackground = c.ink, surface = c.panel, onSurface = c.ink,
            surfaceVariant = c.panel2, onSurfaceVariant = c.ink2, outline = c.line, outlineVariant = c.line,
            error = c.danger, onError = Color.White, surfaceContainer = c.panel, surfaceContainerHigh = c.panel2,
            surfaceContainerHighest = c.panel2, surfaceContainerLow = c.panel, primaryContainer = c.panel2, onPrimaryContainer = c.ink,
        )
    }
    val base = TextStyle(fontFamily = Vazir)
    val type = Typography(
        displaySmall = base.copy(fontSize = 30.sp, fontWeight = FontWeight.Bold, lineHeight = 40.sp),
        headlineSmall = base.copy(fontSize = 22.sp, fontWeight = FontWeight.Bold, lineHeight = 32.sp),
        titleLarge = base.copy(fontSize = 19.sp, fontWeight = FontWeight.Bold, lineHeight = 28.sp),
        titleMedium = base.copy(fontSize = 16.sp, fontWeight = FontWeight.Medium, lineHeight = 24.sp),
        titleSmall = base.copy(fontSize = 14.sp, fontWeight = FontWeight.Medium, lineHeight = 20.sp),
        bodyLarge = base.copy(fontSize = 15.sp, lineHeight = 25.sp),
        bodyMedium = base.copy(fontSize = 14.sp, lineHeight = 22.sp),
        bodySmall = base.copy(fontSize = 12.sp, lineHeight = 19.sp),
        labelLarge = base.copy(fontSize = 14.sp, fontWeight = FontWeight.Medium),
        labelMedium = base.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
        labelSmall = base.copy(fontSize = 11.sp, fontWeight = FontWeight.Medium),
    )
    CompositionLocalProvider(
        LocalRx provides c,
        LocalLayoutDirection provides if (I18n.rtl) LayoutDirection.Rtl else LayoutDirection.Ltr,
    ) {
        MaterialTheme(colorScheme = scheme, typography = type, content = content)
    }
}
