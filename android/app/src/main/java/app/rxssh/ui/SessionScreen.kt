package app.rxssh.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.Bolt
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.Lan
import androidx.compose.material.icons.outlined.LinkOff
import androidx.compose.material.icons.outlined.Monitor
import androidx.compose.material.icons.outlined.MoreHoriz
import androidx.compose.material.icons.outlined.SettingsSuggest
import androidx.compose.material.icons.outlined.SwapHoriz
import androidx.compose.material.icons.outlined.SwapVert
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import app.rxssh.KeepAliveService
import app.rxssh.core.Core
import app.rxssh.core.Server

/** Last tab shown for each server, so coming back opens the same place. */
object SessionTabs {
    val map = mutableStateMapOf<Long, String>()
    /** Servers opened in this run (for the server switcher). */
    val names = mutableStateMapOf<Long, String>()
}

private val moreTabs = listOf("services", "commands", "tunnels")

private fun tabIcon(t: String): ImageVector = when (t) {
    "terminal" -> Icons.Outlined.Terminal
    "files" -> Icons.Outlined.Folder
    "monitor" -> Icons.Outlined.Monitor
    "transfers" -> Icons.Outlined.SwapVert
    "services" -> Icons.Outlined.SettingsSuggest
    "commands" -> Icons.Outlined.Bolt
    "tunnels" -> Icons.Outlined.Lan
    else -> Icons.Outlined.MoreHoriz
}

/**
 * One server: terminals, files, monitor, transfers, and (under "More")
 * services, saved commands and tunnels. Only the visible tab is composed;
 * terminals and the folder state live outside, so nothing restarts.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SessionScreen(serverId: Long, onBack: () -> Unit, onRoute: (Route) -> Unit, onSwitch: (Long) -> Unit) {
    val rx = LocalRx.current
    val ctx = LocalContext.current
    var server by remember { mutableStateOf<Server?>(null) }
    val tab = SessionTabs.map[serverId] ?: "terminal"
    fun select(t: String) { SessionTabs.map[serverId] = t }
    var more by remember { mutableStateOf(false) }
    var switcher by remember { mutableStateOf(false) }
    var confirmDisconnect by remember { mutableStateOf(false) }

    LaunchedEffect(serverId) {
        server = try { Core.get<Server>("Servers", "Get", serverId) } catch (e: Exception) { Toasts.error(e); null }
        server?.let { SessionTabs.names[serverId] = it.name.ifBlank { it.host } }
        if (CoreSettings.doc == null) CoreSettings.load()
    }
    DisposableEffect(serverId) {
        KeepAliveService.hold(ctx)
        onDispose { KeepAliveService.release(ctx) }
    }
    val s = server
    val others = SessionTabs.names.keys.filter { it != serverId && (Terms.forServer(it).isNotEmpty() || ConnStates.map[it] == "connected") }

    Scaffold(
        containerColor = rx.ground,
        topBar = {
            TopAppBar(
                navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, I18n.t("back")) } },
                title = {
                    Column {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Led(ConnStates.map[serverId] ?: "idle")
                            Spacer(Modifier.width(8.dp))
                            Text(s?.name?.ifBlank { s.host } ?: "", style = MaterialTheme.typography.titleMedium, maxLines = 1)
                        }
                        if (s != null) Ltr("${s.username}@${s.host}", mono = true, color = rx.ink3)
                    }
                },
                actions = {
                    if (others.isNotEmpty()) {
                        Box {
                            IconButton(onClick = { switcher = true }) { Icon(Icons.Outlined.SwapHoriz, I18n.t("session.switch")) }
                            DropdownMenu(expanded = switcher, onDismissRequest = { switcher = false }) {
                                others.forEach { id ->
                                    DropdownMenuItem(
                                        text = { Text(SessionTabs.names[id] ?: id.toString()) },
                                        leadingIcon = { Led(ConnStates.map[id] ?: "idle") },
                                        trailingIcon = {
                                            val n = Terms.forServer(id).size
                                            if (n > 0) Text(I18n.t("session.terms", "n" to n), style = MaterialTheme.typography.bodySmall, color = rx.ink3)
                                        },
                                        onClick = { switcher = false; onSwitch(id) },
                                    )
                                }
                            }
                        }
                    }
                    IconButton(onClick = { confirmDisconnect = true }) { Icon(Icons.Outlined.LinkOff, I18n.t("session.disconnect")) }
                },
                colors = TopAppBarDefaults.topAppBarColors(containerColor = rx.ground),
            )
        },
        bottomBar = {
            NavigationBar(containerColor = rx.panel) {
                val colors = NavigationBarItemDefaults.colors(
                    selectedIconColor = rx.ground, indicatorColor = rx.ink,
                    selectedTextColor = rx.ink, unselectedIconColor = rx.ink3, unselectedTextColor = rx.ink3,
                )
                listOf("terminal", "files", "monitor", "transfers").forEach { t ->
                    NavigationBarItem(
                        selected = tab == t, onClick = { select(t) },
                        icon = { Icon(tabIcon(t), null) }, label = { Text(I18n.t("tab.$t"), maxLines = 1) }, colors = colors,
                    )
                }
                NavigationBarItem(
                    selected = tab in moreTabs, onClick = { more = true },
                    icon = { Icon(if (tab in moreTabs) tabIcon(tab) else Icons.Outlined.MoreHoriz, null) },
                    label = { Text(if (tab in moreTabs) I18n.t("tab.$tab") else I18n.t("tab.more"), maxLines = 1) },
                    colors = colors,
                )
            }
        },
    ) { pad ->
        Box(Modifier.fillMaxSize().padding(pad).consumeWindowInsets(pad).imePadding()) {
            if (s != null) {
                val fill = Modifier.fillMaxSize()
                when (tab) {
                    "terminal" -> TerminalTab(s, fill)
                    "files" -> FilesTab(
                        serverId, s.startupDir,
                        onOpenFile = { p, preview -> onRoute(Route.Editor(serverId, p, preview)) },
                        onOpenImage = { p -> onRoute(Route.Image(serverId, p)) },
                        modifier = fill,
                    )
                    "monitor" -> MonitorTab(serverId, fill)
                    "transfers" -> TransfersTab(fill)
                    "services" -> ServicesTab(serverId, fill)
                    "commands" -> CommandsTab(s, onRanInTerminal = { select("terminal") }, modifier = fill)
                    "tunnels" -> TunnelsTab(serverId, fill)
                }
            }
        }
    }

    if (more) {
        ModalBottomSheet(onDismissRequest = { more = false }, containerColor = rx.panel) {
            Column(Modifier.navigationBarsPadding().padding(bottom = 12.dp)) {
                moreTabs.forEach { t ->
                    Row(
                        Modifier.fillMaxWidth().clickable { more = false; select(t) }.padding(horizontal = 20.dp, vertical = 14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(tabIcon(t), null, tint = if (tab == t) rx.ink else rx.ink2, modifier = Modifier.size(22.dp))
                        Spacer(Modifier.width(16.dp))
                        Column {
                            Text(I18n.t("tab.$t"), style = MaterialTheme.typography.bodyLarge)
                            Text(I18n.t("tab.$t.hint"), style = MaterialTheme.typography.bodySmall, color = rx.ink3)
                        }
                    }
                }
            }
        }
    }
    if (confirmDisconnect) {
        AlertDialog(
            onDismissRequest = { confirmDisconnect = false },
            title = { Text(I18n.t("session.disconnect")) },
            text = { Text(I18n.t("session.disconnectBody", "n" to Terms.forServer(serverId).size)) },
            confirmButton = {
                TextButton(onClick = {
                    confirmDisconnect = false
                    Terms.closeServer(serverId)
                    FileModels.drop(serverId)
                    SessionTabs.map.remove(serverId)
                    SessionTabs.names.remove(serverId)
                    Core.fire("Servers", "Disconnect", serverId)
                    onBack()
                }) { Text(I18n.t("session.disconnect"), color = rx.danger) }
            },
            dismissButton = { TextButton(onClick = { confirmDisconnect = false }) { Text(I18n.t("cancel")) } },
        )
    }
}
