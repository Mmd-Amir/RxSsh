package app.rxssh.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Slider
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.rxssh.core.ArchivePreview
import app.rxssh.core.ArchiveProgress
import app.rxssh.core.ArchiveTools
import app.rxssh.core.CompressRequest
import app.rxssh.core.Core
import app.rxssh.core.CoreException
import app.rxssh.core.ExtractRequest
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull

/** Archive format key as the core names it ("tar.gz", "zip", ...), or "". */
fun archiveFormat(name: String): String {
    val n = name.lowercase()
    return when {
        n.endsWith(".tar.gz") -> "tar.gz"
        n.endsWith(".tgz") -> "tgz"
        n.endsWith(".tar.bz2") || n.endsWith(".tbz2") || n.endsWith(".tbz") -> "tar.bz2"
        n.endsWith(".tar.xz") || n.endsWith(".txz") -> "tar.xz"
        n.endsWith(".tar") -> "tar"
        n.endsWith(".zip") -> "zip"
        n.endsWith(".gz") -> "gz"
        n.endsWith(".7z") -> "7z"
        n.endsWith(".rar") -> "rar"
        else -> ""
    }
}

data class JobInfo(val id: String, val serverId: Long, val title: String)

/**
 * Running and finished archive jobs, fed by "archive:progress". Jobs keep
 * running on the server when their window is hidden; the transfers tab lists
 * them so the window can be reopened.
 */
object ArchiveJobs {
    val jobs = mutableStateListOf<JobInfo>()
    val progress = mutableStateMapOf<String, ArchiveProgress>()
    val logs = mutableStateMapOf<String, List<String>>()
    var open by mutableStateOf<String?>(null)

    fun start(info: JobInfo) {
        if (jobs.none { it.id == info.id }) jobs.add(0, info)
        // (Map.putIfAbsent needs Android 7; minSdk is 5.0.)
        if (!progress.containsKey(info.id)) progress[info.id] = ArchiveProgress(jobId = info.id, phase = "checking")
        open = info.id
    }

    fun apply(ev: ArchiveProgress) {
        val prev = progress[ev.jobId]
        // Log-line events carry no percentage/current file: keep the last ones.
        val keep = !ev.done && ev.phase == "running" && ev.percent < 0
        progress[ev.jobId] = ev.copy(
            percent = if (keep && prev != null && prev.percent >= 0) prev.percent else ev.percent,
            current = ev.current ?: if (keep) prev?.current else null,
            currentPct = ev.currentPct ?: if (keep) prev?.currentPct else null,
        )
        val l = logs[ev.jobId] ?: emptyList()
        when {
            ev.output != null -> logs[ev.jobId] = ev.output.lines()
            ev.line != null -> logs[ev.jobId] = (l + ev.line).takeLast(200)
        }
    }

    /** Collects job events for the whole app (call once, from the root). */
    @Composable
    fun Collector() {
        LaunchedEffect(Unit) {
            Core.events.collect { ev ->
                if (ev.name == "archive:progress") {
                    runCatching { Core.decode<ArchiveProgress>(ev.payload) }.getOrNull()?.let { apply(it) }
                }
            }
        }
        val id = open
        if (id != null) {
            val info = jobs.firstOrNull { it.id == id }
            if (info != null) JobDialog(info) { open = null }
        }
    }
}

fun errorFromWire(raw: String?): String = if (raw.isNullOrBlank()) "" else CoreException(raw).let { I18n.error(it.code, it.params) }

@Composable
fun ExtractDialog(serverId: Long, path: String, onDismiss: () -> Unit) {
    val rx = LocalRx.current
    val scope = rememberCoroutineScope()
    val name = path.substringAfterLast('/')
    val fmt = archiveFormat(name)
    var mode by remember { mutableStateOf("folder") }
    var overwrite by remember { mutableStateOf(false) }
    var tools by remember { mutableStateOf<ArchiveTools?>(null) }
    var preview by remember { mutableStateOf<ArchivePreview?>(null) }
    var listErr by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    LaunchedEffect(path) {
        try { tools = Core.get("Archive", "Tools", serverId, false) } catch (e: Exception) { listErr = errorText(e) }
        if (fmt == "gz") {
            preview = ArchivePreview(entries = emptyList())
        } else {
            try { preview = Core.get("Archive", "List", serverId, path) } catch (e: Exception) { listErr = errorText(e) }
        }
    }
    val supported = tools?.extract?.contains(fmt) == true
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(I18n.t("ar.extractTitle")) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Ltr(path, mono = true, color = rx.ink3)
                if (tools != null && !supported) Text(I18n.t("ar.toolMissing", "format" to fmt), color = rx.warn, style = MaterialTheme.typography.bodySmall)
                listOf("folder" to I18n.t("ar.modeFolder"), "here" to I18n.t("ar.modeHere")).forEach { (v, label) ->
                    Row(Modifier.fillMaxWidth().clickable { mode = v }, verticalAlignment = Alignment.CenterVertically) {
                        RadioButton(selected = mode == v, onClick = { mode = v })
                        Text(label, style = MaterialTheme.typography.bodyMedium)
                    }
                }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(I18n.t("ar.overwrite"), style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
                    Switch(checked = overwrite, onCheckedChange = { overwrite = it })
                }
                Text(I18n.t("ar.contents"), style = MaterialTheme.typography.labelMedium, color = rx.ink3)
                Box(Modifier.fillMaxWidth().heightIn(max = 180.dp).hairline(rx.line, 10)) {
                    val p = preview
                    when {
                        listErr != null -> Text(listErr ?: "", color = rx.danger, style = MaterialTheme.typography.bodySmall, modifier = Modifier.padding(10.dp))
                        p == null -> LinearProgressIndicator(Modifier.fillMaxWidth().padding(12.dp), color = rx.ink)
                        p.entries.isNullOrEmpty() -> Text(I18n.t("ar.singleFile"), style = MaterialTheme.typography.bodySmall, color = rx.ink3, modifier = Modifier.padding(10.dp))
                        else -> LazyColumn(Modifier.padding(vertical = 4.dp)) {
                            items(p.entries ?: emptyList()) { e ->
                                Row(Modifier.fillMaxWidth().padding(horizontal = 10.dp, vertical = 3.dp), verticalAlignment = Alignment.CenterVertically) {
                                    Icon(if (e.isDir) Icons.Outlined.Folder else Icons.Outlined.Description, null, tint = rx.ink3, modifier = Modifier.size(14.dp))
                                    Spacer(Modifier.width(6.dp))
                                    Ltr(e.name, mono = true, modifier = Modifier.weight(1f))
                                    if (!e.isDir) Text(bytes(e.size), style = MaterialTheme.typography.labelSmall, color = rx.ink3)
                                }
                            }
                        }
                    }
                }
                preview?.takeIf { it.count > 0 }?.let { p ->
                    Text(
                        when {
                            p.truncated -> I18n.t("ar.entriesFirst", "n" to p.count)
                            p.sizeKnown -> I18n.t("ar.entriesSize", "n" to p.count, "size" to bytes(p.size))
                            else -> I18n.t("ar.entries", "n" to p.count)
                        },
                        style = MaterialTheme.typography.labelSmall, color = rx.ink3,
                    )
                }
                Text(I18n.t("ar.note"), style = MaterialTheme.typography.bodySmall, color = rx.ink3)
            }
        },
        confirmButton = {
            TextButton(
                enabled = supported && listErr == null && !busy,
                onClick = {
                    busy = true
                    scope.launch {
                        try {
                            val id = (Core.call("Archive", "Extract", Core.encode(ExtractRequest(serverId, path, "", mode, overwrite))) as JsonPrimitive).contentOrNull ?: ""
                            ArchiveJobs.start(JobInfo(id, serverId, I18n.t("files.extract") + " · " + name))
                            onDismiss()
                        } catch (e: Exception) {
                            Toasts.error(e)
                            busy = false
                        }
                    }
                },
            ) { Text(I18n.t("files.extract")) }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(I18n.t("cancel")) } },
    )
}

@Composable
fun CompressDialog(serverId: Long, dir: String, paths: List<String>, onDismiss: () -> Unit) {
    val rx = LocalRx.current
    val scope = rememberCoroutineScope()
    val base = if (paths.size == 1) paths[0].substringAfterLast('/') else dir.trimEnd('/').substringAfterLast('/').ifBlank { "archive" }
    var name by remember { mutableStateOf(base) }
    var format by remember { mutableStateOf("") }
    var level by remember { mutableFloatStateOf(6f) }
    var formats by remember { mutableStateOf<List<String>>(emptyList()) }
    var busy by remember { mutableStateOf(false) }
    LaunchedEffect(serverId) {
        try {
            val t = Core.get<ArchiveTools>("Archive", "Tools", serverId, false)
            formats = (t.create ?: emptyList()).filter { it != "tgz" && (it != "gz" || paths.size == 1) }
            format = when {
                "zip" in formats -> "zip"
                "tar.gz" in formats -> "tar.gz"
                else -> formats.firstOrNull() ?: ""
            }
        } catch (e: Exception) { Toasts.error(e) }
    }
    val output = dir.trimEnd('/') + "/" + name.trim() + "." + format
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(I18n.t("ar.compressTitle")) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                OutlinedTextField(value = name, onValueChange = { name = it.replace("/", "") }, label = { Text(I18n.t("files.name")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                Text(I18n.t("ar.format"), style = MaterialTheme.typography.labelMedium, color = rx.ink3)
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.fillMaxWidth()) {
                    formats.take(5).forEach { f ->
                        FilterChip(selected = format == f, onClick = { format = f }, label = { Text(f.uppercase(), fontSize = 12.sp) })
                    }
                }
                Text(I18n.t("ar.level", "n" to level.toInt()), style = MaterialTheme.typography.labelMedium, color = rx.ink3)
                Slider(value = level, onValueChange = { level = it }, valueRange = 1f..9f, steps = 7)
                Text(I18n.t("ar.output"), style = MaterialTheme.typography.labelMedium, color = rx.ink3)
                Ltr(output, mono = true, maxLines = 2)
            }
        },
        confirmButton = {
            TextButton(
                enabled = format.isNotEmpty() && name.isNotBlank() && !busy,
                onClick = {
                    busy = true
                    scope.launch {
                        try {
                            val req = CompressRequest(serverId, paths, output, format, level.toInt())
                            val id = (Core.call("Archive", "Compress", Core.encode(req)) as JsonPrimitive).contentOrNull ?: ""
                            ArchiveJobs.start(JobInfo(id, serverId, I18n.t("files.compress") + " · " + output.substringAfterLast('/')))
                            onDismiss()
                        } catch (e: Exception) {
                            Toasts.error(e)
                            busy = false
                        }
                    }
                },
            ) { Text(I18n.t("files.compress")) }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(I18n.t("cancel")) } },
    )
}

/** Status line for a job's current phase. */
fun jobStatus(p: ArchiveProgress?): String = when {
    p == null -> I18n.t("ar.running")
    p.done && p.error != null && !p.cancelled -> I18n.t("ar.failed")
    p.done && p.cancelled -> I18n.t("ar.cancelled")
    p.done -> I18n.t("ar.done")
    p.phase == "checking" -> if ((p.checked ?: 0) > 0) I18n.t("ar.checkingN", "n" to (p.checked ?: 0)) else I18n.t("ar.checking")
    p.phase == "finishing" -> I18n.t("ar.finishing")
    p.phase == "reconnecting" -> I18n.t("ar.reconnecting")
    p.phase == "retrying" -> I18n.t("ar.retrying")
    p.percent >= 0 -> I18n.t("ar.runningPct", "n" to p.percent)
    else -> I18n.t("ar.running")
}

@Composable
private fun JobDialog(info: JobInfo, onHide: () -> Unit) {
    val rx = LocalRx.current
    val p = ArchiveJobs.progress[info.id]
    val lines = ArchiveJobs.logs[info.id] ?: emptyList()
    var stopping by remember(info.id) { mutableStateOf(false) }
    val done = p?.done == true
    val listState = rememberLazyListState()
    LaunchedEffect(lines.size) { if (lines.isNotEmpty()) listState.scrollToItem(lines.lastIndex) }

    AlertDialog(
        onDismissRequest = onHide,
        title = { Text(info.title, maxLines = 2) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(jobStatus(p), style = MaterialTheme.typography.bodyMedium, color = if (done && p?.error != null && p.cancelled.not()) rx.danger else rx.ink2)
                val pct = p?.percent ?: -1
                val barColor = when {
                    done && p?.error != null -> rx.danger
                    done -> rx.ok
                    p?.phase == "reconnecting" -> rx.warn
                    else -> rx.ink
                }
                if (pct >= 0 || done) {
                    LinearProgressIndicator(progress = { if (done) 1f else pct / 100f }, color = barColor, trackColor = rx.line, modifier = Modifier.fillMaxWidth())
                } else {
                    LinearProgressIndicator(color = barColor, trackColor = rx.line, modifier = Modifier.fillMaxWidth())
                }
                if (!done && p?.phase == "running" && !p.current.isNullOrBlank()) {
                    Column(Modifier.fillMaxWidth().hairline(rx.line, 10).padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text(I18n.t("ar.currentFile"), style = MaterialTheme.typography.labelSmall, color = rx.ink3)
                            Spacer(Modifier.width(6.dp))
                            Ltr(p.current ?: "", mono = true, modifier = Modifier.weight(1f))
                            val cp = p.currentPct ?: -1
                            if (cp >= 0) Text(I18n.num("$cp%"), style = MaterialTheme.typography.labelSmall)
                        }
                        val cp = p.currentPct ?: -1
                        if (cp >= 0) LinearProgressIndicator(progress = { cp / 100f }, color = rx.ink2, trackColor = rx.line, modifier = Modifier.fillMaxWidth())
                    }
                }
                if (done && p?.error != null && !p.cancelled) Text(errorFromWire(p.error), color = rx.danger, style = MaterialTheme.typography.bodySmall)
                if (done && (p?.cancelled == true || p?.error != null) && p?.cleaned == true) {
                    Text(I18n.t("ar.cleaned"), style = MaterialTheme.typography.bodySmall, color = rx.ink2)
                }
                if (!done) Text(I18n.t("ar.background"), style = MaterialTheme.typography.bodySmall, color = rx.ink3)
                if (lines.isNotEmpty()) {
                    LazyColumn(
                        state = listState,
                        modifier = Modifier.fillMaxWidth().heightIn(max = 150.dp).background(rx.panel2, RoundedCornerShape(10.dp)).padding(8.dp),
                    ) {
                        items(lines) { l ->
                            Text(l, fontFamily = FontFamily.Monospace, fontSize = 11.sp, color = rx.ink2, maxLines = 2)
                        }
                    }
                }
            }
        },
        confirmButton = {
            if (done) {
                TextButton(onClick = onHide) { Text(I18n.t("close")) }
            } else {
                TextButton(onClick = onHide) { Text(I18n.t("ar.hide")) }
            }
        },
        dismissButton = {
            if (!done) {
                TextButton(
                    enabled = !stopping,
                    onClick = {
                        stopping = true
                        Core.fire("Archive", "Cancel", info.id)
                    },
                ) { Text(if (stopping) I18n.t("ar.stopping") else I18n.t("cancel"), color = rx.danger) }
            }
        },
    )
}
