package app.rxssh.ui

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.FolderZip
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.SignalCellularAlt
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch

private data class Page(val icon: ImageVector, val title: String, val body: String)

/** First-run introduction: a few short pages with Skip / Next. */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun Onboarding(onDone: () -> Unit) {
    val rx = LocalRx.current
    val ctx = LocalContext.current
    val pages = listOf(
        Page(Icons.Outlined.Terminal, I18n.t("ob.1.title"), I18n.t("ob.1.body")),
        Page(Icons.Outlined.SignalCellularAlt, I18n.t("ob.2.title"), I18n.t("ob.2.body")),
        Page(Icons.Outlined.FolderZip, I18n.t("ob.3.title"), I18n.t("ob.3.body")),
        Page(Icons.Outlined.Lock, I18n.t("ob.4.title"), I18n.t("ob.4.body")),
    )
    val pager = rememberPagerState { pages.size }
    val scope = rememberCoroutineScope()
    val last = pager.currentPage == pages.lastIndex

    Column(Modifier.fillMaxSize().safeDrawingPadding().padding(horizontal = 24.dp, vertical = 12.dp)) {
        // Language first, so the rest of the intro is readable.
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            LangPill("فارسی", I18n.lang == "fa") { I18n.set(ctx, "fa") }
            Spacer(Modifier.width(8.dp))
            LangPill("English", I18n.lang == "en") { I18n.set(ctx, "en") }
            Spacer(Modifier.weight(1f))
            if (!last) TextButton(onClick = onDone) { Text(I18n.t("ob.skip"), color = rx.ink3) }
        }
        HorizontalPager(state = pager, modifier = Modifier.weight(1f)) { i ->
            val p = pages[i]
            Column(
                Modifier.fillMaxSize().padding(horizontal = 8.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center,
            ) {
                Box(
                    Modifier.size(132.dp).background(rx.panel, CircleShape).hairline(rx.line, 66),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(p.icon, contentDescription = null, tint = rx.ink, modifier = Modifier.size(54.dp))
                }
                Spacer(Modifier.height(36.dp))
                Text(p.title, style = MaterialTheme.typography.headlineSmall, textAlign = TextAlign.Center)
                Spacer(Modifier.height(14.dp))
                Text(p.body, style = MaterialTheme.typography.bodyLarge, color = rx.ink2, textAlign = TextAlign.Center)
            }
        }
        Row(Modifier.fillMaxWidth().padding(vertical = 18.dp), horizontalArrangement = Arrangement.Center) {
            repeat(pages.size) { i ->
                val active = i == pager.currentPage
                val w by animateDpAsState(if (active) 22.dp else 7.dp, label = "dot")
                val c by animateColorAsState(if (active) rx.ink else rx.line, label = "dotc")
                Box(Modifier.padding(horizontal = 3.dp).height(7.dp).width(w).background(c, RoundedCornerShape(50)))
            }
        }
        Button(
            onClick = { if (last) onDone() else scope.launch { pager.animateScrollToPage(pager.currentPage + 1) } },
            modifier = Modifier.fillMaxWidth().height(52.dp),
            shape = RoundedCornerShape(50),
            colors = ButtonDefaults.buttonColors(containerColor = rx.ink, contentColor = rx.ground),
        ) {
            Text(if (last) I18n.t("ob.start") else I18n.t("ob.next"), style = MaterialTheme.typography.titleMedium)
        }
    }
}

@Composable
private fun LangPill(label: String, active: Boolean, onClick: () -> Unit) {
    val rx = LocalRx.current
    TextButton(
        onClick = onClick,
        shape = RoundedCornerShape(50),
        colors = ButtonDefaults.textButtonColors(
            containerColor = if (active) rx.ink else rx.panel,
            contentColor = if (active) rx.ground else rx.ink2,
        ),
    ) { Text(label, style = MaterialTheme.typography.labelLarge) }
}
