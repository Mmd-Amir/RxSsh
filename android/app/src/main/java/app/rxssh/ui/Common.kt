package app.rxssh.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextDirection
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import app.rxssh.core.CoreException
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import java.text.DateFormat
import java.util.Date
import kotlin.math.ln
import kotlin.math.pow

/** App-wide short messages (shown as a snackbar by the root screen). */
object Toasts {
    private val _flow = MutableSharedFlow<String>(extraBufferCapacity = 16, onBufferOverflow = BufferOverflow.DROP_OLDEST)
    val flow: SharedFlow<String> = _flow
    fun show(msg: String) {
        _flow.tryEmit(msg)
    }

    fun error(e: Throwable) {
        if (e is CoreException && e.code == "cancelled") return
        show(errorText(e))
    }
}

fun errorText(e: Throwable): String = when (e) {
    is CoreException -> I18n.error(e.code, e.params)
    else -> e.message ?: I18n.t("err.internal")
}

fun bytes(n: Long): String {
    if (n < 1024) return I18n.num("$n B")
    val exp = (ln(n.toDouble()) / ln(1024.0)).toInt().coerceAtMost(5)
    val v = n / 1024.0.pow(exp)
    return I18n.num(String.format(java.util.Locale.US, "%.1f %sB", v, "KMGTPE"[exp - 1]))
}

fun dateTime(unix: Long): String =
    if (unix <= 0) "" else I18n.num(DateFormat.getDateTimeInstance(DateFormat.SHORT, DateFormat.SHORT).format(Date(unix * 1000)))

fun duration(sec: Long): String {
    if (sec < 0) return ""
    val h = sec / 3600
    val m = (sec % 3600) / 60
    val s = sec % 60
    return I18n.num(if (h > 0) "%d:%02d:%02d".format(h, m, s) else "%d:%02d".format(m, s))
}

/** Status dot, like the LED board of the desktop app. */
@Composable
fun Led(state: String, modifier: Modifier = Modifier) {
    val rx = LocalRx.current
    val c = when (state) {
        "connected", "ok" -> rx.ok
        "connecting", "reconnecting", "waiting" -> rx.warn
        "lost", "failed", "error" -> rx.danger
        else -> rx.ink3
    }
    Box(modifier.size(8.dp).background(c, CircleShape))
}

/** Text that is always shown left-to-right (paths, hosts, commands). */
@Composable
fun Ltr(text: String, modifier: Modifier = Modifier, mono: Boolean = false, color: Color = Color.Unspecified, maxLines: Int = 1) {
    CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
        Text(
            text,
            modifier = modifier,
            color = color,
            maxLines = maxLines,
            softWrap = maxLines > 1,
            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
            style = MaterialTheme.typography.bodyMedium.copy(
                fontFamily = if (mono) FontFamily.Monospace else Vazir,
                textDirection = TextDirection.Ltr,
            ),
        )
    }
}

@Composable
fun EmptyState(title: String, hint: String? = null, action: (@Composable () -> Unit)? = null) {
    val rx = LocalRx.current
    Column(
        Modifier.fillMaxSize().padding(32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        DotMark(Modifier.padding(bottom = 18.dp))
        Text(title, style = MaterialTheme.typography.titleMedium, textAlign = TextAlign.Center)
        if (hint != null) {
            Text(hint, style = MaterialTheme.typography.bodyMedium, color = rx.ink3, textAlign = TextAlign.Center, modifier = Modifier.padding(top = 6.dp))
        }
        if (action != null) Box(Modifier.padding(top = 18.dp)) { action() }
    }
}

/** Small dot-matrix mark used on empty screens. */
@Composable
fun DotMark(modifier: Modifier = Modifier) {
    val rx = LocalRx.current
    Column(modifier, verticalArrangement = Arrangement.spacedBy(5.dp)) {
        val rows = listOf("10101", "01010", "10101")
        rows.forEachIndexed { r, row ->
            androidx.compose.foundation.layout.Row(horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                row.forEachIndexed { i, ch ->
                    val lit = ch == '1'
                    val color = when {
                        r == 2 && i == 4 -> rx.danger
                        lit -> rx.ink
                        else -> rx.line
                    }
                    Box(Modifier.size(6.dp).background(color, CircleShape))
                }
            }
        }
    }
}

/** Thin outlined container (the desktop app's hairline panels). */
fun Modifier.hairline(color: Color, radius: Int = 14): Modifier =
    this.border(1.dp, color, androidx.compose.foundation.shape.RoundedCornerShape(radius.dp))
