package app.rxssh.ui

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.outlined.Bolt
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.StarBorder
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.OutlinedTextField
import androidx.compose.ui.text.input.KeyboardType
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import app.rxssh.core.SecretInput
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import app.rxssh.core.ConnStatus
import app.rxssh.core.Core
import app.rxssh.core.Server
import kotlinx.coroutines.launch

/** Connection state per server (terminal/browse lanes), fed by conn:status. */
object ConnStates {
    val map = mutableStateMapOf<Long, String>()
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ServersScreen(onOpen: (Long) -> Unit, onEdit: (Long?) -> Unit, onSettings: () -> Unit) {
    val rx = LocalRx.current
    val scope = rememberCoroutineScope()
    var servers by remember { mutableStateOf<List<Server>?>(null) }
    var deleting by remember { mutableStateOf<Server?>(null) }
    var query by remember { mutableStateOf("") }
    var favOnly by remember { mutableStateOf(false) }
    var quick by remember { mutableStateOf(false) }

    suspend fun reload() {
        servers = try { Core.get<List<Server>?>("Servers", "List") ?: emptyList() } catch (e: Exception) { Toasts.error(e); emptyList() }
    }
    LaunchedEffect(Unit) { reload() }
    LaunchedEffect(Unit) {
        Core.events.collect { ev ->
            if (ev.name == "conn:status") {
                val s = runCatching { Core.decode<ConnStatus>(ev.payload) }.getOrNull() ?: return@collect
                if (s.lane == "terminal" || s.lane == "browse") ConnStates.map[s.serverId] = s.state
            }
        }
    }

    Scaffold(
        containerColor = rx.ground,
        topBar = {
            TopAppBar(
                title = { Text("RX SSH", style = MaterialTheme.typography.titleLarge) },
                actions = {
                    IconButton(onClick = { quick = true }) { Icon(Icons.Outlined.Bolt, I18n.t("quick.title")) }
                    IconButton(onClick = onSettings) { Icon(Icons.Outlined.Settings, I18n.t("set.title")) }
                },
                colors = TopAppBarDefaults.topAppBarColors(containerColor = rx.ground),
            )
        },
        floatingActionButton = {
            ExtendedFloatingActionButton(
                onClick = { onEdit(null) },
                containerColor = rx.ink,
                contentColor = rx.ground,
                shape = RoundedCornerShape(50),
                icon = { Icon(Icons.Filled.Add, null) },
                text = { Text(I18n.t("servers.add")) },
            )
        },
    ) { pad ->
        val list = servers
        when {
            list == null -> Box(Modifier.fillMaxSize().padding(pad))
            list.isEmpty() -> Box(Modifier.fillMaxSize().padding(pad)) {
                EmptyState(I18n.t("servers.empty"), I18n.t("servers.emptyHint")) {
                    Button(
                        onClick = { onEdit(null) },
                        shape = RoundedCornerShape(50),
                        colors = ButtonDefaults.buttonColors(containerColor = rx.ink, contentColor = rx.ground),
                    ) { Text(I18n.t("servers.add")) }
                }
            }
            else -> {
                val shown = list.filter {
                    (!favOnly || it.favorite) && (query.isBlank() || it.name.contains(query, true) || it.host.contains(query, true) || it.username.contains(query, true))
                }.sortedWith(compareBy({ !it.favorite }, { it.sort }, { it.name.lowercase() }))
                val open = list.filter { Terms.forServer(it.id).isNotEmpty() }
                LazyColumn(
                    Modifier.fillMaxSize().padding(pad),
                    contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 96.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    if (open.isNotEmpty()) item(key = "open") {
                        Column(Modifier.fillMaxWidth().padding(bottom = 4.dp)) {
                            Text(I18n.t("servers.open"), style = MaterialTheme.typography.labelLarge, color = rx.ink3, modifier = Modifier.padding(bottom = 6.dp))
                            Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                open.forEach { s ->
                                    Row(
                                        Modifier.background(rx.panel2, RoundedCornerShape(50)).hairline(rx.line, 50)
                                            .clickable { onOpen(s.id) }.padding(horizontal = 14.dp, vertical = 9.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        Led(ConnStates.map[s.id] ?: "idle")
                                        Spacer(Modifier.width(8.dp))
                                        Text(s.name.ifBlank { s.host }, style = MaterialTheme.typography.labelLarge)
                                        Spacer(Modifier.width(6.dp))
                                        Text(I18n.t("session.terms", "n" to Terms.forServer(s.id).size), style = MaterialTheme.typography.bodySmall, color = rx.ink3)
                                    }
                                }
                            }
                        }
                    }
                    item(key = "search") {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            OutlinedTextField(
                                value = query, onValueChange = { query = it }, singleLine = true,
                                leadingIcon = { Icon(Icons.Outlined.Search, null, tint = rx.ink3) },
                                placeholder = { Text(I18n.t("servers.search")) },
                                shape = RoundedCornerShape(50),
                                modifier = Modifier.weight(1f),
                            )
                            Spacer(Modifier.width(8.dp))
                            IconButton(onClick = { favOnly = !favOnly }) {
                                Icon(if (favOnly) Icons.Filled.Star else Icons.Outlined.StarBorder, I18n.t("servers.favorites"), tint = if (favOnly) rx.warn else rx.ink3)
                            }
                        }
                    }
                    if (shown.isEmpty()) item(key = "none") {
                        Text(I18n.t("servers.noMatch"), color = rx.ink3, modifier = Modifier.padding(16.dp))
                    }
                    items(shown, key = { it.id }) { s ->
                        ServerCard(
                            s,
                            state = ConnStates.map[s.id] ?: "idle",
                            terms = Terms.forServer(s.id).size,
                            onOpen = { onOpen(s.id) },
                            onEdit = { onEdit(s.id) },
                            onFavorite = {
                                scope.launch {
                                    try { Core.call("Servers", "SetFavorite", s.id, !s.favorite); reload() } catch (e: Exception) { Toasts.error(e) }
                                }
                            },
                            onDuplicate = {
                                scope.launch {
                                    try {
                                        Core.call("Servers", "Duplicate", s.id, I18n.t("servers.copySuffix"))
                                        reload()
                                    } catch (e: Exception) { Toasts.error(e) }
                                }
                            },
                            onDelete = { deleting = s },
                        )
                    }
                }
            }
        }
    }

    if (quick) {
        QuickConnectDialog(onDismiss = { quick = false }) { srv ->
            quick = false
            scope.launch {
                try {
                    val fields = Core.encode(srv).jsonObject.toMutableMap()
                    fields["password"] = Core.encode(SecretInput("keep"))
                    fields["privateKey"] = Core.encode(SecretInput("keep"))
                    fields["passphrase"] = Core.encode(SecretInput("keep"))
                    val saved = Core.call("Servers", "Save", JsonObject(fields)).jsonObject
                    reload()
                    saved["id"]?.jsonPrimitive?.long?.let { onOpen(it) }
                } catch (e: Exception) { Toasts.error(e) }
            }
        }
    }

    deleting?.let { s ->
        AlertDialog(
            onDismissRequest = { deleting = null },
            title = { Text(I18n.t("servers.deleteTitle")) },
            text = { Text(I18n.t("servers.deleteBody", "name" to s.name.ifBlank { s.host })) },
            confirmButton = {
                TextButton(onClick = {
                    deleting = null
                    scope.launch {
                        try {
                            Core.call("Servers", "Delete", s.id)
                            reload()
                        } catch (e: Exception) { Toasts.error(e) }
                    }
                }) { Text(I18n.t("delete"), color = rx.danger) }
            },
            dismissButton = { TextButton(onClick = { deleting = null }) { Text(I18n.t("cancel")) } },
        )
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun ServerCard(s: Server, state: String, terms: Int, onOpen: () -> Unit, onEdit: () -> Unit, onFavorite: () -> Unit, onDuplicate: () -> Unit, onDelete: () -> Unit) {
    val rx = LocalRx.current
    var menu by remember { mutableStateOf(false) }
    Row(
        Modifier
            .fillMaxWidth()
            .background(rx.panel, RoundedCornerShape(16.dp))
            .hairline(rx.line, 16)
            .combinedClickable(onClick = onOpen, onLongClick = { menu = true })
            .padding(start = 16.dp, end = 4.dp, top = 12.dp, bottom = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(40.dp).background(rx.panel2, RoundedCornerShape(12.dp)), contentAlignment = Alignment.Center) {
            Icon(Icons.Outlined.Terminal, null, tint = rx.ink2, modifier = Modifier.size(20.dp))
        }
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Led(state)
                Spacer(Modifier.width(8.dp))
                Text(s.name.ifBlank { s.host }, style = MaterialTheme.typography.titleMedium, maxLines = 1, modifier = Modifier.weight(1f, fill = false))
                if (s.favorite) {
                    Spacer(Modifier.width(6.dp))
                    Icon(Icons.Filled.Star, null, tint = rx.warn, modifier = Modifier.size(14.dp))
                }
            }
            Ltr("${s.username}@${s.host}:${s.port}", mono = true, color = rx.ink3)
            if (terms > 0) Text(I18n.t("session.terms", "n" to terms), style = MaterialTheme.typography.bodySmall, color = rx.ok)
        }
        Box {
            IconButton(onClick = { menu = true }) { Icon(Icons.Outlined.MoreVert, null, tint = rx.ink3) }
            DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                DropdownMenuItem(text = { Text(I18n.t("edit")) }, leadingIcon = { Icon(Icons.Outlined.Edit, null) }, onClick = { menu = false; onEdit() })
                DropdownMenuItem(
                    text = { Text(I18n.t(if (s.favorite) "servers.unfavorite" else "servers.favorite")) },
                    leadingIcon = { Icon(if (s.favorite) Icons.Outlined.StarBorder else Icons.Filled.Star, null) },
                    onClick = { menu = false; onFavorite() },
                )
                DropdownMenuItem(text = { Text(I18n.t("servers.duplicate")) }, leadingIcon = { Icon(Icons.Outlined.ContentCopy, null) }, onClick = { menu = false; onDuplicate() })
                DropdownMenuItem(
                    text = { Text(I18n.t("delete"), color = rx.danger) },
                    leadingIcon = { Icon(Icons.Outlined.Delete, null, tint = rx.danger) },
                    onClick = { menu = false; onDelete() },
                )
            }
        }
    }
}

/** "user@host:port" → a saved server, then connect (the password is asked on connect). */
@Composable
private fun QuickConnectDialog(onDismiss: () -> Unit, onGo: (Server) -> Unit) {
    var text by remember { mutableStateOf("") }
    val m = Regex("^([^@\\s]+)@([^:\\s]+)(?::(\\d{1,5}))?$").matchEntire(text.trim())
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(I18n.t("quick.title")) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(I18n.t("quick.hint"), style = MaterialTheme.typography.bodySmall, color = LocalRx.current.ink3)
                androidx.compose.runtime.CompositionLocalProvider(androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr) {
                    OutlinedTextField(
                        value = text, onValueChange = { text = it }, singleLine = true,
                        placeholder = { Text("root@203.0.113.10:22") },
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, autoCorrectEnabled = false),
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            }
        },
        confirmButton = {
            TextButton(enabled = m != null, onClick = {
                val g = m!!.groupValues
                val port = g[3].toIntOrNull()?.coerceIn(1, 65535) ?: 22
                onGo(Server(name = g[2], host = g[2], port = port, username = g[1], authMethod = "auto"))
            }) { Text(I18n.t("quick.connect")) }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(I18n.t("cancel")) } },
    )
}
