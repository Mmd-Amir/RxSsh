package app.rxssh.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.Stop
import androidx.compose.material.icons.outlined.StarBorder
import androidx.compose.material.icons.outlined.Warning
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import app.rxssh.core.Core
import app.rxssh.core.CoreException
import app.rxssh.core.JournalEvent
import app.rxssh.core.Rendered
import app.rxssh.core.SavedCommand
import app.rxssh.core.Server
import app.rxssh.core.ServiceUnit
import app.rxssh.core.TunnelProfile
import app.rxssh.core.TunnelStatus
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull

// ---------------------------------------------------------------- services (systemd)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ServicesTab(serverId: Long, modifier: Modifier = Modifier) {
    val rx = LocalRx.current
    val scope = rememberCoroutineScope()
    var available by remember { mutableStateOf<Boolean?>(null) }
    var units by remember { mutableStateOf<List<ServiceUnit>?>(null) }
    var busy by remember { mutableStateOf(false) }
    var filter by remember { mutableStateOf("") }
    var onlyActive by remember { mutableStateOf(false) }
    var open by remember { mutableStateOf<ServiceUnit?>(null) }

    fun load() {
        busy = true
        scope.launch {
            try {
                if (available == null) available = (Core.call("Services", "Available", serverId) as? JsonPrimitive)?.booleanOrNull ?: false
                if (available == true) units = Core.get<List<ServiceUnit>?>("Services", "List", serverId) ?: emptyList()
            } catch (e: Exception) { Toasts.error(e); if (available == null) available = false }
            busy = false
        }
    }
    LaunchedEffect(serverId) { load() }

    Column(modifier) {
        if (available == false) {
            EmptyState(I18n.t("svc.unavailable"), I18n.t("svc.unavailableHint")) {
                TextButton(onClick = { available = null; load() }) { Text(I18n.t("retry")) }
            }
        } else {
            Row(Modifier.fillMaxWidth().padding(horizontal = 10.dp, vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                OutlinedTextField(
                    value = filter, onValueChange = { filter = it }, singleLine = true,
                    placeholder = { Text(I18n.t("svc.filter")) }, modifier = Modifier.weight(1f),
                )
                Spacer(Modifier.width(8.dp))
                Pill(I18n.t("svc.running"), onlyActive) { onlyActive = !onlyActive }
            }
            if (busy) LinearProgressIndicator(Modifier.fillMaxWidth().height(2.dp), color = rx.ink, trackColor = rx.line)
            val list = (units ?: emptyList()).filter {
                (filter.isBlank() || it.name.contains(filter, true) || it.description.contains(filter, true)) && (!onlyActive || it.active == "active")
            }
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
                items(list, key = { it.name }) { u ->
                    Row(Modifier.fillMaxWidth().clickable { open = u }.padding(horizontal = 14.dp, vertical = 9.dp), verticalAlignment = Alignment.CenterVertically) {
                        Led(unitLed(u))
                        Spacer(Modifier.width(12.dp))
                        Column(Modifier.weight(1f)) {
                            Ltr(u.name, mono = true)
                            if (u.description.isNotBlank()) Ltr(u.description, color = rx.ink3)
                        }
                        Text("${u.active}/${u.sub}", style = MaterialTheme.typography.bodySmall, color = rx.ink3)
                    }
                    HorizontalDivider(color = rx.line)
                }
            }
        }
    }

    open?.let { u -> ServiceSheet(serverId, u, onDismiss = { open = null }, onChanged = { load() }) }
}

private fun unitLed(u: ServiceUnit) = when (u.active) {
    "active" -> "connected"
    "failed" -> "failed"
    "activating", "deactivating", "reloading" -> "connecting"
    else -> "idle"
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ServiceSheet(serverId: Long, u: ServiceUnit, onDismiss: () -> Unit, onChanged: () -> Unit) {
    val rx = LocalRx.current
    val scope = rememberCoroutineScope()
    var status by remember { mutableStateOf<String?>(null) }
    val logs = remember { mutableStateListOf<String>() }
    var followId by remember { mutableStateOf<String?>(null) }
    var running by remember { mutableStateOf<String?>(null) }
    var sudoFor by remember { mutableStateOf<String?>(null) }
    val logState = rememberLazyListState()

    fun loadStatus() {
        scope.launch {
            status = try { (Core.call("Services", "Status", serverId, u.name) as JsonPrimitive).contentOrNull } catch (e: Exception) { errorText(e) }
        }
    }
    LaunchedEffect(u.name) {
        loadStatus()
        try {
            val t = (Core.call("Services", "Logs", serverId, u.name, 200) as JsonPrimitive).contentOrNull ?: ""
            logs.clear(); logs.addAll(t.lines())
        } catch (_: Exception) {}
    }
    LaunchedEffect(followId) {
        val id = followId ?: return@LaunchedEffect
        Core.events.collect { ev ->
            if (ev.name == "journal:$id") {
                val j = runCatching { Core.decode<JournalEvent>(ev.payload) }.getOrNull() ?: return@collect
                j.lines?.let { logs.addAll(it); while (logs.size > 2000) logs.removeAt(0) }
                if (j.done) {
                    followId = null
                    if (j.error.isNotBlank()) Toasts.show(errorFromWire(j.error))
                }
            }
        }
    }
    LaunchedEffect(logs.size) { if (logs.isNotEmpty()) logState.scrollToItem(logs.lastIndex) }
    DisposableEffect(Unit) { onDispose { followId?.let { Core.fire("Services", "StopFollow", it) } } }

    fun act(action: String, sudo: String) {
        running = action
        scope.launch {
            try {
                val out = (Core.call("Services", "Action", serverId, u.name, action, sudo) as JsonPrimitive).contentOrNull ?: ""
                Toasts.show(out.ifBlank { I18n.t("svc.done") })
                loadStatus(); onChanged()
            } catch (e: CoreException) {
                if (e.code == "sudo_required") sudoFor = action else Toasts.error(e)
            } catch (e: Exception) { Toasts.error(e) }
            running = null
        }
    }

    ModalBottomSheet(onDismissRequest = onDismiss, containerColor = rx.panel, sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)) {
        Column(Modifier.navigationBarsPadding().padding(horizontal = 16.dp).padding(bottom = 12.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Led(unitLed(u)); Spacer(Modifier.width(10.dp)); Ltr(u.name, mono = true, modifier = Modifier.weight(1f))
            }
            Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                listOf("start", "stop", "restart", "reload", "enable", "disable").forEach { a ->
                    OutlinedButton(onClick = { act(a, "") }, enabled = running == null, contentPadding = PaddingValues(horizontal = 12.dp)) {
                        if (running == a) CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 2.dp, color = rx.ink) else Text(I18n.t("svc.$a"))
                    }
                }
            }
            Text(I18n.t("svc.status"), style = MaterialTheme.typography.labelLarge, color = rx.ink3)
            Box(Modifier.fillMaxWidth().heightIn(max = 160.dp).background(rx.panel2, RoundedCornerShape(10.dp)).padding(8.dp).verticalScroll(rememberScrollState())) {
                Ltr(status ?: I18n.t("loading"), mono = true, maxLines = 400)
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(I18n.t("svc.logs"), style = MaterialTheme.typography.labelLarge, color = rx.ink3, modifier = Modifier.weight(1f))
                TextButton(onClick = {
                    val id = followId
                    if (id != null) { Core.fire("Services", "StopFollow", id); followId = null }
                    else scope.launch {
                        try { followId = (Core.call("Services", "Follow", serverId, u.name) as JsonPrimitive).contentOrNull } catch (e: Exception) { Toasts.error(e) }
                    }
                }) { Text(if (followId != null) I18n.t("svc.stopFollow") else I18n.t("svc.follow")) }
            }
            LazyColumn(Modifier.fillMaxWidth().height(260.dp).background(rx.panel2, RoundedCornerShape(10.dp)).padding(8.dp), state = logState) {
                items(logs.size) { i -> Ltr(logs[i], mono = true, maxLines = 6) }
            }
        }
    }

    sudoFor?.let { action ->
        var pw by remember { mutableStateOf("") }
        AlertDialog(
            onDismissRequest = { sudoFor = null },
            title = { Text(I18n.t("svc.sudoTitle")) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(I18n.t("svc.sudoBody"), style = MaterialTheme.typography.bodySmall)
                    OutlinedTextField(
                        value = pw, onValueChange = { pw = it }, singleLine = true,
                        visualTransformation = PasswordVisualTransformation(),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            },
            confirmButton = { TextButton(enabled = pw.isNotEmpty(), onClick = { val p = pw; sudoFor = null; act(action, p) }) { Text(I18n.t("ok")) } },
            dismissButton = { TextButton(onClick = { sudoFor = null }) { Text(I18n.t("cancel")) } },
        )
    }
}

// ---------------------------------------------------------------- saved commands

/** Saved commands (snippets) with {{variables}}, run in this server's terminal. */
@Composable
fun CommandsTab(server: Server, onRanInTerminal: () -> Unit, modifier: Modifier = Modifier) {
    val rx = LocalRx.current
    val scope = rememberCoroutineScope()
    var list by remember { mutableStateOf<List<SavedCommand>?>(null) }
    var filter by remember { mutableStateOf("") }
    var editing by remember { mutableStateOf<SavedCommand?>(null) }
    var running by remember { mutableStateOf<SavedCommand?>(null) }
    var deleting by remember { mutableStateOf<SavedCommand?>(null) }

    suspend fun reload() {
        list = try { Core.get<List<SavedCommand>?>("Commands", "List") ?: emptyList() } catch (e: Exception) { Toasts.error(e); emptyList() }
    }
    LaunchedEffect(Unit) { reload() }

    Box(modifier) {
        Column(Modifier.fillMaxSize()) {
            OutlinedTextField(
                value = filter, onValueChange = { filter = it }, singleLine = true,
                placeholder = { Text(I18n.t("cmd.filter")) },
                modifier = Modifier.fillMaxWidth().padding(horizontal = 10.dp, vertical = 6.dp),
            )
            val shownCmds = (list ?: emptyList()).filter {
                filter.isBlank() || it.name.contains(filter, true) || it.body.contains(filter, true) || it.description.contains(filter, true)
            }.sortedWith(compareBy({ !it.pinned }, { !it.favorite }, { it.name.lowercase() }))
            if (list != null && shownCmds.isEmpty()) {
                EmptyState(I18n.t("cmd.empty"), I18n.t("cmd.emptyHint"))
            } else {
                LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(start = 12.dp, end = 12.dp, bottom = 96.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    items(shownCmds, key = { it.id }) { c ->
                        Column(
                            Modifier.fillMaxWidth().background(rx.panel, RoundedCornerShape(14.dp)).hairline(rx.line, 14)
                                .clickable { running = c }.padding(start = 14.dp, end = 4.dp, top = 8.dp, bottom = 8.dp),
                        ) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(c.name, style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f))
                                if (!c.dangerous.isNullOrEmpty()) Icon(Icons.Outlined.Warning, null, tint = rx.warn, modifier = Modifier.size(18.dp))
                                IconButton(onClick = {
                                    scope.launch { try { Core.call("Commands", "SetFlags", c.id, !c.favorite, c.pinned); reload() } catch (e: Exception) { Toasts.error(e) } }
                                }) { Icon(if (c.favorite) Icons.Filled.Star else Icons.Outlined.StarBorder, null, tint = if (c.favorite) rx.warn else rx.ink3) }
                                IconButton(onClick = { editing = c }) { Icon(Icons.Outlined.Edit, I18n.t("edit"), tint = rx.ink3) }
                                IconButton(onClick = { deleting = c }) { Icon(Icons.Outlined.Delete, I18n.t("delete"), tint = rx.ink3) }
                            }
                            Ltr(c.body, mono = true, color = rx.ink2, maxLines = 3)
                            if (c.description.isNotBlank()) Text(c.description, style = MaterialTheme.typography.bodySmall, color = rx.ink3)
                        }
                    }
                }
            }
        }
        FloatingActionButton(
            onClick = { editing = SavedCommand() },
            containerColor = rx.ink, contentColor = rx.ground, shape = RoundedCornerShape(50),
            modifier = Modifier.align(Alignment.BottomEnd).padding(18.dp),
        ) { Icon(Icons.Filled.Add, I18n.t("cmd.add")) }
    }

    editing?.let { c ->
        CommandEditor(c, onDismiss = { editing = null }) { saved ->
            editing = null
            scope.launch { try { Core.call("Commands", "Save", Core.encode(saved)); reload() } catch (e: Exception) { Toasts.error(e) } }
        }
    }
    deleting?.let { c ->
        AlertDialog(
            onDismissRequest = { deleting = null },
            title = { Text(I18n.t("cmd.deleteTitle")) },
            text = { Text(I18n.t("cmd.deleteBody", "name" to c.name)) },
            confirmButton = {
                TextButton(onClick = {
                    deleting = null
                    scope.launch { try { Core.call("Commands", "Delete", c.id); reload() } catch (e: Exception) { Toasts.error(e) } }
                }) { Text(I18n.t("delete"), color = rx.danger) }
            },
            dismissButton = { TextButton(onClick = { deleting = null }) { Text(I18n.t("cancel")) } },
        )
    }
    running?.let { c ->
        RunCommandDialog(server, c, onDismiss = { running = null }) {
            running = null
            scope.launch { reload() }
            onRanInTerminal()
        }
    }
}

@Composable
private fun CommandEditor(c: SavedCommand, onDismiss: () -> Unit, onSave: (SavedCommand) -> Unit) {
    var name by remember { mutableStateOf(c.name) }
    var body by remember { mutableStateOf(c.body) }
    var desc by remember { mutableStateOf(c.description) }
    var confirm by remember { mutableStateOf(c.confirm) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(I18n.t(if (c.id == 0L) "cmd.add" else "cmd.edit")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(value = name, onValueChange = { name = it }, singleLine = true, label = { Text(I18n.t("files.name")) }, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(
                    value = body, onValueChange = { body = it }, label = { Text(I18n.t("cmd.body")) }, minLines = 3,
                    textStyle = MaterialTheme.typography.bodyMedium.copy(fontFamily = FontFamily.Monospace),
                    keyboardOptions = KeyboardOptions(autoCorrectEnabled = false, keyboardType = KeyboardType.Ascii),
                    modifier = Modifier.fillMaxWidth(),
                )
                Text(I18n.t("cmd.varsHint"), style = MaterialTheme.typography.bodySmall, color = LocalRx.current.ink3)
                OutlinedTextField(value = desc, onValueChange = { desc = it }, label = { Text(I18n.t("cmd.description")) }, modifier = Modifier.fillMaxWidth())
                Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.clickable { confirm = !confirm }) {
                    Checkbox(checked = confirm, onCheckedChange = { confirm = it })
                    Text(I18n.t("cmd.confirm"), style = MaterialTheme.typography.bodyMedium)
                }
            }
        },
        confirmButton = {
            TextButton(enabled = name.isNotBlank() && body.isNotBlank(), onClick = {
                onSave(c.copy(name = name.trim(), body = body, description = desc.trim(), confirm = confirm))
            }) { Text(I18n.t("save")) }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(I18n.t("cancel")) } },
    )
}

/** Fills {{variables}}, shows the final text with any destructive warnings, then sends it to the terminal. */
@Composable
private fun RunCommandDialog(server: Server, c: SavedCommand, onDismiss: () -> Unit, onDone: () -> Unit) {
    val rx = LocalRx.current
    val scope = rememberCoroutineScope()
    val vars = c.variables ?: emptyList()
    val values = remember { mutableStateMapOf<String, String>().apply { vars.forEach { put(it.name, it.default) } } }
    var rendered by remember { mutableStateOf<Rendered?>(null) }
    LaunchedEffect(values.toMap()) {
        rendered = try { Core.get<Rendered>("Commands", "Render", c.body, values.toMap()) } catch (_: Exception) { Rendered(c.body) }
    }
    fun send(execute: Boolean) {
        val r = rendered ?: return
        val term = Terms.current(server.id) ?: Terms.open(server, rx.dark)
        term.send(if (execute) r.text.trimEnd('\n') + "\r" else r.text)
        scope.launch { try { Core.call("Commands", "RecordRun", c.id, server.id, server.name.ifBlank { server.host }, r.text, execute) } catch (_: Exception) {} }
        onDone()
    }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(c.name) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                vars.forEach { v ->
                    OutlinedTextField(
                        value = values[v.name] ?: "", onValueChange = { values[v.name] = it }, singleLine = true,
                        label = { Ltr(v.name, mono = true) }, modifier = Modifier.fillMaxWidth(),
                    )
                }
                Box(Modifier.fillMaxWidth().background(rx.panel2, RoundedCornerShape(10.dp)).padding(10.dp)) {
                    Ltr(rendered?.text ?: c.body, mono = true, maxLines = 20)
                }
                val danger = rendered?.dangerous ?: emptyList()
                if (danger.isNotEmpty()) {
                    Note(I18n.t("cmd.dangerous") + "\n" + danger.joinToString("\n"), rx.danger)
                } else if (c.confirm) {
                    Text(I18n.t("cmd.confirmRun"), style = MaterialTheme.typography.bodySmall, color = rx.ink3)
                }
                if (Terms.current(server.id) == null) Text(I18n.t("cmd.newTerminal"), style = MaterialTheme.typography.bodySmall, color = rx.ink3)
            }
        },
        confirmButton = {
            Row {
                TextButton(onClick = { send(false) }) { Text(I18n.t("cmd.insert")) }
                TextButton(onClick = { send(true) }) {
                    Text(I18n.t("cmd.run"), color = if (rendered?.dangerous.isNullOrEmpty()) rx.ink else rx.danger)
                }
            }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(I18n.t("cancel")) } },
    )
}

// ---------------------------------------------------------------- tunnels (port forwarding)

@Composable
fun TunnelsTab(serverId: Long, modifier: Modifier = Modifier) {
    val rx = LocalRx.current
    val scope = rememberCoroutineScope()
    var list by remember { mutableStateOf<List<TunnelProfile>?>(null) }
    val status = remember { mutableStateMapOf<Long, TunnelStatus>() }
    var editing by remember { mutableStateOf<TunnelProfile?>(null) }
    var deleting by remember { mutableStateOf<TunnelProfile?>(null) }

    suspend fun reload() {
        list = try { (Core.get<List<TunnelProfile>?>("Tunnels", "List") ?: emptyList()).filter { it.serverId == serverId } } catch (e: Exception) { Toasts.error(e); emptyList() }
        try { Core.get<List<TunnelStatus>?>("Tunnels", "Statuses")?.forEach { status[it.id] = it } } catch (_: Exception) {}
    }
    LaunchedEffect(serverId) {
        reload()
        Core.events.collect { ev ->
            if (ev.name == "tunnel:status") runCatching { Core.decode<TunnelStatus>(ev.payload) }.getOrNull()?.let { status[it.id] = it }
        }
    }

    Box(modifier) {
        val l = list
        if (l != null && l.isEmpty()) {
            EmptyState(I18n.t("tun.empty"), I18n.t("tun.emptyHint"))
        } else {
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(start = 12.dp, end = 12.dp, top = 10.dp, bottom = 96.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                items(l ?: emptyList(), key = { it.id }) { t ->
                    val st = status[t.id] ?: TunnelStatus(id = t.id)
                    val on = st.state in setOf("running", "starting", "reconnecting")
                    Column(Modifier.fillMaxWidth().background(rx.panel, RoundedCornerShape(14.dp)).hairline(rx.line, 14).padding(start = 14.dp, end = 4.dp, top = 8.dp, bottom = 8.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Led(when (st.state) { "running" -> "connected"; "starting", "reconnecting" -> "connecting"; "error" -> "failed"; else -> "idle" })
                            Spacer(Modifier.width(10.dp))
                            Column(Modifier.weight(1f)) {
                                Text(t.name.ifBlank { I18n.t("tun.${t.kind}") }, style = MaterialTheme.typography.titleSmall)
                                Ltr(tunnelLine(t), mono = true, color = rx.ink3)
                            }
                            IconButton(onClick = {
                                scope.launch {
                                    try { if (on) Core.call("Tunnels", "Stop", t.id) else Core.call("Tunnels", "Start", t.id) } catch (e: Exception) { Toasts.error(e) }
                                    try { Core.get<List<TunnelStatus>?>("Tunnels", "Statuses")?.forEach { status[it.id] = it } } catch (_: Exception) {}
                                }
                            }) { Icon(if (on) Icons.Outlined.Stop else Icons.Outlined.PlayArrow, null, tint = if (on) rx.danger else rx.ok) }
                            IconButton(onClick = { editing = t }) { Icon(Icons.Outlined.Edit, I18n.t("edit"), tint = rx.ink3) }
                            IconButton(onClick = { deleting = t }) { Icon(Icons.Outlined.Delete, I18n.t("delete"), tint = rx.ink3) }
                        }
                        val extra = buildList {
                            add(I18n.t("tun.state.${st.state}"))
                            if (on) add(I18n.t("tun.conns", "n" to st.connections) + " · ↓" + bytes(st.bytesIn) + " ↑" + bytes(st.bytesOut))
                        }.joinToString(" · ")
                        Text(extra, style = MaterialTheme.typography.bodySmall, color = rx.ink3)
                        if (st.error.isNotBlank()) Text(errorFromWire(st.error).ifBlank { st.error }, style = MaterialTheme.typography.bodySmall, color = rx.danger)
                    }
                }
            }
        }
        FloatingActionButton(
            onClick = { editing = TunnelProfile(serverId = serverId) },
            containerColor = rx.ink, contentColor = rx.ground, shape = RoundedCornerShape(50),
            modifier = Modifier.align(Alignment.BottomEnd).padding(18.dp),
        ) { Icon(Icons.Filled.Add, I18n.t("tun.add")) }
    }

    editing?.let { t ->
        TunnelEditor(t, onDismiss = { editing = null }) { saved ->
            editing = null
            scope.launch { try { Core.call("Tunnels", "Save", Core.encode(saved)); reload() } catch (e: Exception) { Toasts.error(e) } }
        }
    }
    deleting?.let { t ->
        AlertDialog(
            onDismissRequest = { deleting = null },
            title = { Text(I18n.t("tun.deleteTitle")) },
            text = { Text(I18n.t("tun.deleteBody", "name" to t.name.ifBlank { tunnelLine(t) })) },
            confirmButton = {
                TextButton(onClick = {
                    deleting = null
                    scope.launch { try { Core.call("Tunnels", "Stop", t.id); Core.call("Tunnels", "Delete", t.id); reload() } catch (e: Exception) { Toasts.error(e) } }
                }) { Text(I18n.t("delete"), color = rx.danger) }
            },
            dismissButton = { TextButton(onClick = { deleting = null }) { Text(I18n.t("cancel")) } },
        )
    }
}

private fun tunnelLine(t: TunnelProfile): String = when (t.kind) {
    "dynamic" -> "SOCKS ${t.bindHost}:${t.bindPort}"
    "remote" -> "server:${t.bindPort} → ${t.targetHost}:${t.targetPort}"
    else -> "${t.bindHost}:${t.bindPort} → ${t.targetHost}:${t.targetPort}"
}

@Composable
private fun TunnelEditor(t: TunnelProfile, onDismiss: () -> Unit, onSave: (TunnelProfile) -> Unit) {
    val rx = LocalRx.current
    var name by remember { mutableStateOf(t.name) }
    var kind by remember { mutableStateOf(t.kind) }
    var bindHost by remember { mutableStateOf(t.bindHost) }
    var bindPort by remember { mutableStateOf(if (t.bindPort > 0) t.bindPort.toString() else "") }
    var targetHost by remember { mutableStateOf(t.targetHost) }
    var targetPort by remember { mutableStateOf(if (t.targetPort > 0) t.targetPort.toString() else "") }
    var autoStart by remember { mutableStateOf(t.autoStart) }
    var autoReconnect by remember { mutableStateOf(t.autoReconnect) }
    val bp = bindPort.toIntOrNull() ?: 0
    val tp = targetPort.toIntOrNull() ?: 0
    val valid = bp in 1..65535 && (kind == "dynamic" || (tp in 1..65535 && targetHost.isNotBlank()))
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(I18n.t(if (t.id == 0L) "tun.add" else "tun.edit")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(value = name, onValueChange = { name = it }, singleLine = true, label = { Text(I18n.t("files.name")) }, modifier = Modifier.fillMaxWidth())
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf("local", "remote", "dynamic").forEach { k -> Pill(I18n.t("tun.$k"), kind == k) { kind = k } }
                }
                Text(I18n.t("tun.help.$kind"), style = MaterialTheme.typography.bodySmall, color = rx.ink3)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(value = bindHost, onValueChange = { bindHost = it.trim() }, singleLine = true, label = { Text(I18n.t("tun.bindHost")) }, modifier = Modifier.weight(1.6f))
                    OutlinedTextField(
                        value = bindPort, onValueChange = { bindPort = it.filter(Char::isDigit).take(5) }, singleLine = true,
                        label = { Text(I18n.t("form.port")) }, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f),
                    )
                }
                if (kind != "dynamic") {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(value = targetHost, onValueChange = { targetHost = it.trim() }, singleLine = true, label = { Text(I18n.t("tun.targetHost")) }, modifier = Modifier.weight(1.6f))
                        OutlinedTextField(
                            value = targetPort, onValueChange = { targetPort = it.filter(Char::isDigit).take(5) }, singleLine = true,
                            label = { Text(I18n.t("form.port")) }, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f),
                        )
                    }
                }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(I18n.t("tun.autoStart"), Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
                    Switch(checked = autoStart, onCheckedChange = { autoStart = it })
                }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(I18n.t("tun.autoReconnect"), Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
                    Switch(checked = autoReconnect, onCheckedChange = { autoReconnect = it })
                }
            }
        },
        confirmButton = {
            TextButton(enabled = valid, onClick = {
                onSave(t.copy(name = name.trim(), kind = kind, bindHost = bindHost.ifBlank { "127.0.0.1" }, bindPort = bp, targetHost = targetHost, targetPort = tp, autoStart = autoStart, autoReconnect = autoReconnect))
            }) { Text(I18n.t("save")) }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(I18n.t("cancel")) } },
    )
}
