package app.rxssh.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.FolderZip
import androidx.compose.material.icons.outlined.Pause
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.SwapHoriz
import androidx.compose.material.icons.outlined.Upload
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import app.rxssh.core.Core
import app.rxssh.core.TransferItem
import app.rxssh.core.TransferProgress
import kotlinx.coroutines.launch

/** Transfer queue (resumable uploads/downloads) and archive jobs. */
@Composable
fun TransfersTab(modifier: Modifier = Modifier) {
    val rx = LocalRx.current
    val items = remember { mutableStateMapOf<Long, TransferItem>() }

    suspend fun reload() {
        try {
            val list = Core.get<List<TransferItem>?>("Transfers", "List") ?: emptyList()
            items.clear()
            list.forEach { items[it.id] = it }
        } catch (e: Exception) { Toasts.error(e) }
    }
    LaunchedEffect(Unit) {
        reload()
        Core.events.collect { ev ->
            when (ev.name) {
                "transfer:update" -> runCatching { Core.decode<TransferItem>(ev.payload) }.getOrNull()?.let { items[it.id] = it }
                "transfer:progress" -> runCatching { Core.decode<List<TransferProgress>>(ev.payload) }.getOrNull()?.forEach { p ->
                    items[p.id]?.let { items[p.id] = it.copy(transferred = p.transferred, speed = p.speed, eta = p.eta, phase = p.phase, status = "running") }
                }
                "transfer:reload" -> launch { reload() }
            }
        }
    }

    val sorted = items.values.sortedByDescending { it.id }
    val jobs = ArchiveJobs.jobs
    LazyColumn(modifier, contentPadding = PaddingValues(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (jobs.isNotEmpty()) {
            item { Text(I18n.t("ar.jobs"), style = MaterialTheme.typography.labelLarge, color = rx.ink3, modifier = Modifier.padding(4.dp)) }
            items(jobs, key = { "job-" + it.id }) { j ->
                val p = ArchiveJobs.progress[j.id]
                Row(
                    Modifier.fillMaxWidth().background(rx.panel, RoundedCornerShape(14.dp)).hairline(rx.line).clickable { ArchiveJobs.open = j.id }.padding(12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(Icons.Outlined.FolderZip, null, tint = rx.ink2)
                    Spacer(Modifier.width(10.dp))
                    Column(Modifier.weight(1f)) {
                        Text(j.title, style = MaterialTheme.typography.bodyMedium, maxLines = 1)
                        Text(jobStatus(p), style = MaterialTheme.typography.bodySmall, color = if (p?.done == true && p.error != null && !p.cancelled) rx.danger else rx.ink3)
                        if (p != null && !p.done) {
                            val pct = p.percent
                            if (pct >= 0) {
                                LinearProgressIndicator(progress = { pct / 100f }, color = rx.ink, trackColor = rx.line, modifier = Modifier.fillMaxWidth().padding(top = 6.dp))
                            } else {
                                LinearProgressIndicator(color = rx.ink, trackColor = rx.line, modifier = Modifier.fillMaxWidth().padding(top = 6.dp))
                            }
                        }
                    }
                }
            }
        }
        if (sorted.isNotEmpty()) {
            item {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(I18n.t("tab.transfers"), style = MaterialTheme.typography.labelLarge, color = rx.ink3, modifier = Modifier.weight(1f).padding(4.dp))
                    TextButton(onClick = { Core.fire("Transfers", "ClearFinished") }) { Text(I18n.t("tr.clear")) }
                }
            }
        }
        items(sorted, key = { it.id }) { it -> TransferRow(it) }
        if (sorted.isEmpty() && jobs.isEmpty()) {
            item { EmptyState(I18n.t("tr.empty")) }
        }
    }
}

@Composable
private fun TransferRow(it: TransferItem) {
    val rx = LocalRx.current
    val name = it.dst.substringAfterLast('/').ifBlank { it.dst }
    val icon = when (it.direction) {
        "upload" -> Icons.Outlined.Upload
        "download" -> Icons.Outlined.Download
        else -> Icons.Outlined.SwapHoriz
    }
    val done = it.status == "completed"
    val pos = if (done) it.size else maxOf(it.transferred, it.confirmed)
    Column(Modifier.fillMaxWidth().background(rx.panel, RoundedCornerShape(14.dp)).hairline(rx.line).padding(start = 12.dp, top = 10.dp, bottom = 10.dp, end = 4.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(icon, null, tint = rx.ink2, modifier = Modifier.size(20.dp))
            Spacer(Modifier.width(10.dp))
            Column(Modifier.weight(1f)) {
                Ltr(name, color = rx.ink)
                val status = I18n.t("tr.status." + it.status).let { s -> if (s.startsWith("tr.status.")) it.status else s }
                val detail = buildString {
                    append(status)
                    if (!it.isDir && it.size > 0) append(" · ").append(bytes(pos)).append(" / ").append(bytes(it.size))
                    if (it.status == "running" && it.speed > 0) append(" · ").append(bytes(it.speed)).append("/s")
                    if (it.status == "running" && it.eta > 0) append(" · ").append(duration(it.eta))
                    if (done && it.direction == "download" && !it.isDir) append(" · ").append(I18n.t("tr.savedTo"))
                }
                Text(detail, style = MaterialTheme.typography.bodySmall, color = if (it.status == "failed") rx.danger else rx.ink3, maxLines = 2)
                if (it.status == "failed" && it.errorCode.isNotBlank()) {
                    Text(I18n.error(it.errorCode), style = MaterialTheme.typography.bodySmall, color = rx.danger)
                }
            }
            when (it.status) {
                "running", "queued", "waiting" -> IconButton(onClick = { Core.fire("Transfers", "Pause", it.id) }) { Icon(Icons.Outlined.Pause, I18n.t("tr.pause")) }
                "paused" -> IconButton(onClick = { Core.fire("Transfers", "Resume", it.id) }) { Icon(Icons.Outlined.PlayArrow, I18n.t("tr.resume")) }
                "failed" -> IconButton(onClick = { Core.fire("Transfers", "Retry", it.id) }) { Icon(Icons.Outlined.Refresh, I18n.t("retry")) }
            }
            if (it.status in setOf("running", "queued", "waiting", "paused", "failed")) {
                IconButton(onClick = { Core.fire("Transfers", "Cancel", it.id) }) { Icon(Icons.Outlined.Close, I18n.t("tr.cancel")) }
            } else {
                IconButton(onClick = { Core.fire("Transfers", "Remove", it.id) }) { Icon(Icons.Outlined.Delete, I18n.t("tr.remove"), tint = rx.ink3) }
            }
        }
        if (!it.isDir && it.size > 0 && !done && it.status != "cancelled") {
            LinearProgressIndicator(
                progress = { (pos.toFloat() / it.size).coerceIn(0f, 1f) },
                color = if (it.status == "failed") rx.danger else rx.ink,
                trackColor = rx.line,
                modifier = Modifier.fillMaxWidth().padding(top = 8.dp, end = 8.dp),
            )
        }
    }
}
