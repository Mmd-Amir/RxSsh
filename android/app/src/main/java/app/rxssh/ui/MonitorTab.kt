package app.rxssh.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import app.rxssh.core.Core
import app.rxssh.core.Process
import app.rxssh.core.Snapshot
import kotlinx.coroutines.launch
import java.util.Locale

/** Live server health (CPU, memory, disks, network) and the process list. */
@Composable
fun MonitorTab(serverId: Long, modifier: Modifier = Modifier) {
    val rx = LocalRx.current
    val scope = rememberCoroutineScope()
    var snap by remember { mutableStateOf<Snapshot?>(null) }
    var view by remember { mutableStateOf("overview") } // overview | processes
    var procs by remember { mutableStateOf<List<Process>?>(null) }
    var procBusy by remember { mutableStateOf(false) }
    var filter by remember { mutableStateOf("") }
    var killing by remember { mutableStateOf<Process?>(null) }

    DisposableEffect(serverId) {
        Core.fire("Monitor", "Start", serverId)
        onDispose { Core.fire("Monitor", "Stop", serverId) }
    }
    LaunchedEffect(serverId) {
        try { snap = Core.get<Snapshot?>("Monitor", "Last", serverId) ?: snap } catch (_: Exception) {}
        Core.events.collect { ev ->
            if (ev.name == "monitor:$serverId") {
                val s = runCatching { Core.decode<Snapshot>(ev.payload) }.getOrNull() ?: return@collect
                snap = if (s.paused && snap != null) snap!!.copy(paused = true) else s
            }
        }
    }
    fun loadProcs() {
        procBusy = true
        scope.launch {
            procs = try { Core.get<List<Process>?>("Monitor", "Processes", serverId) ?: emptyList() } catch (e: Exception) { Toasts.error(e); procs }
            procBusy = false
        }
    }

    Column(modifier) {
        Row(Modifier.fillMaxWidth().background(rx.panel).padding(horizontal = 8.dp, vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
            Pill(I18n.t("mon.overview"), view == "overview") { view = "overview" }
            Spacer(Modifier.width(6.dp))
            Pill(I18n.t("mon.processes"), view == "processes") { view = "processes"; if (procs == null) loadProcs() }
            Spacer(Modifier.weight(1f))
            if (view == "processes") IconButton(onClick = { loadProcs() }) { Icon(Icons.Outlined.Refresh, I18n.t("files.refresh")) }
        }
        if (view == "overview") {
            val s = snap
            if (s == null || s.at == 0L) {
                Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    if (s?.error?.isNotBlank() == true) EmptyState(errorFromWire(s.error).ifBlank { s.error }) else CircularProgressIndicator(color = rx.ink)
                }
            } else {
                LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(14.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    if (s.paused) item { Note(I18n.t("mon.paused"), rx.warn) }
                    if (s.error.isNotBlank()) item { Note(errorFromWire(s.error).ifBlank { s.error }, rx.danger) }
                    item {
                        Card {
                            Text(s.info.hostname.ifBlank { "—" }, style = MaterialTheme.typography.titleMedium)
                            Ltr(listOf(s.info.os, s.info.kernel, s.info.arch).filter { it.isNotBlank() }.joinToString(" · "), color = rx.ink3, maxLines = 2)
                            if (s.info.cpuModel.isNotBlank()) Ltr("${s.info.cpuModel} × ${s.info.cores}", color = rx.ink3, maxLines = 2)
                            Text(I18n.t("mon.uptime", "t" to uptime(s.uptime)), style = MaterialTheme.typography.bodySmall, color = rx.ink2)
                        }
                    }
                    item {
                        Card {
                            Meter(I18n.t("mon.cpu"), s.cpu / 100.0, I18n.num(String.format(Locale.US, "%.0f%%", s.cpu)))
                            val load = s.load ?: emptyList()
                            if (load.size == 3) {
                                Text(
                                    I18n.t("mon.load") + "  " + I18n.num(load.joinToString("  ") { String.format(Locale.US, "%.2f", it) }),
                                    style = MaterialTheme.typography.bodySmall, color = rx.ink3,
                                )
                            }
                            Spacer(Modifier.height(6.dp))
                            Meter(I18n.t("mon.memory"), frac(s.memUsed, s.memTotal), "${bytes(s.memUsed)} / ${bytes(s.memTotal)}")
                            if (s.swapTotal > 0) {
                                Spacer(Modifier.height(6.dp))
                                Meter(I18n.t("mon.swap"), frac(s.swapUsed, s.swapTotal), "${bytes(s.swapUsed)} / ${bytes(s.swapTotal)}")
                            }
                        }
                    }
                    item {
                        Card {
                            Text(I18n.t("mon.network"), style = MaterialTheme.typography.labelLarge, color = rx.ink3)
                            Row {
                                Text("↓ " + bytes(s.netRx) + "/s", Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
                                Text("↑ " + bytes(s.netTx) + "/s", Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
                            }
                        }
                    }
                    val disks = s.disks ?: emptyList()
                    if (disks.isNotEmpty()) item {
                        Card {
                            Text(I18n.t("mon.disks"), style = MaterialTheme.typography.labelLarge, color = rx.ink3)
                            disks.forEach { d ->
                                Spacer(Modifier.height(4.dp))
                                Meter(d.mount, frac(d.used, d.total), "${bytes(d.used)} / ${bytes(d.total)}", mono = true)
                            }
                        }
                    }
                }
            }
        } else {
            Column(Modifier.fillMaxSize()) {
                OutlinedTextField(
                    value = filter, onValueChange = { filter = it }, singleLine = true,
                    placeholder = { Text(I18n.t("mon.filter")) },
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 10.dp, vertical = 6.dp),
                )
                if (procBusy) LinearProgressIndicator(Modifier.fillMaxWidth().height(2.dp), color = rx.ink, trackColor = rx.line)
                val list = (procs ?: emptyList()).filter {
                    filter.isBlank() || it.command.contains(filter, true) || it.args.contains(filter, true) || it.user.contains(filter, true) || it.pid.toString() == filter.trim()
                }.sortedByDescending { it.cpu }
                LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
                    items(list, key = { it.pid }) { p ->
                        Row(Modifier.fillMaxWidth().clickable { killing = p }.padding(horizontal = 14.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                            Column(Modifier.weight(1f)) {
                                Ltr(p.command, mono = true)
                                Ltr("${p.pid} · ${p.user} · ${p.elapsed}", color = rx.ink3)
                            }
                            Column(horizontalAlignment = Alignment.End) {
                                Text(I18n.num(String.format(Locale.US, "%.1f%%", p.cpu)), style = MaterialTheme.typography.labelLarge)
                                Text(bytes(p.rss), style = MaterialTheme.typography.bodySmall, color = rx.ink3)
                            }
                        }
                        HorizontalDivider(color = rx.line)
                    }
                }
            }
        }
    }

    killing?.let { p ->
        AlertDialog(
            onDismissRequest = { killing = null },
            title = { Text(I18n.t("mon.killTitle", "pid" to p.pid)) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Ltr(p.args.ifBlank { p.command }, mono = true, maxLines = 6)
                    Text(I18n.t("mon.killBody"), style = MaterialTheme.typography.bodySmall, color = rx.ink3)
                }
            },
            confirmButton = {
                Row {
                    TextButton(onClick = {
                        killing = null
                        scope.launch { try { Core.call("Monitor", "Kill", serverId, p.pid, "TERM"); loadProcs() } catch (e: Exception) { Toasts.error(e) } }
                    }) { Text(I18n.t("mon.term")) }
                    TextButton(onClick = {
                        killing = null
                        scope.launch { try { Core.call("Monitor", "Kill", serverId, p.pid, "KILL"); loadProcs() } catch (e: Exception) { Toasts.error(e) } }
                    }) { Text(I18n.t("mon.kill"), color = rx.danger) }
                }
            },
            dismissButton = { TextButton(onClick = { killing = null }) { Text(I18n.t("cancel")) } },
        )
    }
}

private fun frac(a: Long, b: Long): Double = if (b <= 0) 0.0 else a.toDouble() / b

private fun uptime(sec: Long): String {
    val d = sec / 86400
    val h = (sec % 86400) / 3600
    val m = (sec % 3600) / 60
    return I18n.num(if (d > 0) I18n.t("mon.dhm", "d" to d, "h" to h, "m" to m) else I18n.t("mon.hm", "h" to h, "m" to m))
}

@Composable
fun Pill(label: String, active: Boolean, onClick: () -> Unit) {
    val rx = LocalRx.current
    Box(
        Modifier.background(if (active) rx.ink else rx.panel2, RoundedCornerShape(50)).clickable(onClick = onClick).padding(horizontal = 14.dp, vertical = 7.dp),
    ) { Text(label, style = MaterialTheme.typography.labelMedium, color = if (active) rx.ground else rx.ink2) }
}

@Composable
fun Card(content: @Composable () -> Unit) {
    val rx = LocalRx.current
    Column(
        Modifier.fillMaxWidth().background(rx.panel, RoundedCornerShape(16.dp)).hairline(rx.line, 16).padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) { content() }
}

@Composable
fun Note(text: String, color: Color) {
    val rx = LocalRx.current
    Row(Modifier.fillMaxWidth().background(rx.panel, RoundedCornerShape(12.dp)).hairline(color, 12).padding(12.dp)) {
        Text(text, style = MaterialTheme.typography.bodySmall, color = rx.ink2)
    }
}

@Composable
private fun Meter(label: String, value: Double, detail: String, mono: Boolean = false) {
    val rx = LocalRx.current
    val v = value.coerceIn(0.0, 1.0).toFloat()
    val c = when {
        v >= 0.9f -> rx.danger
        v >= 0.75f -> rx.warn
        else -> rx.ok
    }
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.weight(1f)) { if (mono) Ltr(label, mono = true) else Text(label, style = MaterialTheme.typography.bodyMedium) }
            Text(detail, style = MaterialTheme.typography.bodySmall, color = rx.ink3)
        }
        LinearProgressIndicator(progress = { v }, modifier = Modifier.fillMaxWidth().height(6.dp), color = c, trackColor = rx.line, drawStopIndicator = {})
    }
}
