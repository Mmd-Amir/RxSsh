package app.rxssh.ui

import android.Manifest
import android.os.Build
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import app.rxssh.core.Core
import app.rxssh.core.Downloads
import app.rxssh.core.HostKeyPrompt
import app.rxssh.core.PromptClosed
import app.rxssh.core.SecretPrompt
import app.rxssh.core.io
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

sealed interface Route {
    data object Servers : Route
    data class Edit(val id: Long?) : Route
    data class Session(val id: Long) : Route
    data object Settings : Route
    data class Editor(val serverId: Long, val path: String, val preview: Boolean) : Route
    data class Image(val serverId: Long, val path: String) : Route
}

@Composable
fun Root() {
    val ctx = LocalContext.current
    val rx = LocalRx.current
    var ready by remember { mutableStateOf(Core.isStarted) }
    var failed by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(Unit) {
        if (!ready) {
            val ok = io { Core.start() }
            if (ok) ready = true else failed = Core.startError ?: ""
        }
    }
    Surface(color = rx.ground, modifier = Modifier.fillMaxSize()) {
        when {
            failed != null -> StartupError(failed ?: "")
            !UiPrefs.onboarded -> Onboarding(onDone = { UiPrefs.setOnboarded(ctx, true) })
            !ready -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator(color = rx.ink) }
            else -> AppNav()
        }
    }
}

@Composable
private fun StartupError(msg: String) {
    EmptyState(I18n.t("start.failed"), msg)
}

@Composable
private fun AppNav() {
    val stack = remember { mutableStateListOf<Route>(Route.Servers) }
    val snack = remember { SnackbarHostState() }
    val ctx = LocalContext.current
    val push: (Route) -> Unit = { stack.add(it) }
    val pop: () -> Unit = { if (stack.size > 1) stack.removeAt(stack.lastIndex) }
    BackHandler(enabled = stack.size > 1) { pop() }

    // Android 13+: ask once for notification permission (download notices).
    val notifPerm = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {}
    LaunchedEffect(Unit) {
        if (Build.VERSION.SDK_INT >= 33) notifPerm.launch(Manifest.permission.POST_NOTIFICATIONS)
    }
    LaunchedEffect(Unit) {
        launch { Toasts.flow.collect { snack.showSnackbar(it) } }
        launch {
            Downloads.saved.collect {
                snack.showSnackbar(if (it.ok) I18n.t("files.saved", "path" to it.location) else I18n.t("files.savedKept"))
            }
        }
    }

    Box(Modifier.fillMaxSize()) {
        val top = stack.last()
        androidx.compose.runtime.key(top) {
            when (val r = top) {
                Route.Servers -> ServersScreen(
                    onOpen = { push(Route.Session(it)) },
                    onEdit = { push(Route.Edit(it)) },
                    onSettings = { push(Route.Settings) },
                )
                is Route.Edit -> ServerForm(r.id, onDone = pop)
                is Route.Session -> SessionScreen(
                    r.id,
                    onBack = pop,
                    onRoute = push,
                    onSwitch = { id ->
                        stack.removeAll { it is Route.Session && it.id == id }
                        stack[stack.lastIndex] = Route.Session(id)
                    },
                )
                Route.Settings -> SettingsScreen(onBack = pop, onIntro = { UiPrefs.setOnboarded(ctx, false) })
                is Route.Editor -> EditorScreen(r.serverId, r.path, r.preview, onBack = pop)
                is Route.Image -> ImageScreen(r.serverId, r.path, onBack = pop)
            }
        }
        ArchiveJobs.Collector()
        FileOps.Collector()
        Prompts()
        SnackbarHost(snack, Modifier.align(Alignment.BottomCenter).navigationBarsPadding().padding(bottom = 72.dp))
    }
}

/** Host-key and password prompts raised by the core while connecting. */
@Composable
private fun Prompts() {
    val queue = remember { mutableStateListOf<Any>() }
    LaunchedEffect(Unit) {
        Core.events.collect { ev ->
            when (ev.name) {
                "prompt:hostkey" -> runCatching { Core.decode<HostKeyPrompt>(ev.payload) }.getOrNull()?.let { queue.add(it) }
                "prompt:secret" -> runCatching { Core.decode<SecretPrompt>(ev.payload) }.getOrNull()?.let { queue.add(it) }
                "prompt:closed" -> {
                    val id = runCatching { Core.decode<PromptClosed>(ev.payload).id }.getOrDefault("")
                    queue.removeAll { (it is HostKeyPrompt && it.id == id) || (it is SecretPrompt && it.id == id) }
                }
            }
        }
    }
    val first = queue.firstOrNull() ?: return
    val answer: (String, String) -> Unit = { id, payload ->
        Core.fire("App", "ResolvePrompt", id, payload)
        queue.removeAt(0)
    }
    when (first) {
        is HostKeyPrompt -> HostKeyDialog(first, answer)
        is SecretPrompt -> SecretDialog(first, answer)
    }
}

@Composable
private fun HostKeyDialog(p: HostKeyPrompt, answer: (String, String) -> Unit) {
    val rx = LocalRx.current
    val reply: (Boolean, Boolean) -> Unit = { accept, save ->
        answer(p.id, buildJsonObject { put("accept", accept); put("save", save) }.toString())
    }
    AlertDialog(
        onDismissRequest = { answer(p.id, "") },
        title = { Text(I18n.t("pr.hostTitle")) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                if (p.otherKnown) Text(I18n.t("pr.hostChanged"), color = rx.danger, style = MaterialTheme.typography.bodyMedium)
                Text(I18n.t("pr.hostBody", "host" to "${p.host}:${p.port}"), style = MaterialTheme.typography.bodyMedium)
                Ltr(p.keyType, mono = true, color = rx.ink3)
                Ltr(p.fingerprint, mono = true, maxLines = 3)
            }
        },
        confirmButton = { TextButton(onClick = { reply(true, true) }) { Text(I18n.t("pr.trust")) } },
        dismissButton = {
            Row {
                TextButton(onClick = { reply(true, false) }) { Text(I18n.t("pr.once")) }
                TextButton(onClick = { answer(p.id, "") }) { Text(I18n.t("cancel")) }
            }
        },
    )
}

@Composable
private fun SecretDialog(p: SecretPrompt, answer: (String, String) -> Unit) {
    val questions = if (p.kind == "keyboard" && !p.questions.isNullOrEmpty()) p.questions else listOf(
        if (p.kind == "passphrase") I18n.t("pr.passphrase") else I18n.t("pr.password", "user" to p.user, "host" to p.host),
    )
    val values = remember(p.id) { mutableStateListOf(*Array(questions.size) { "" }) }
    var save by remember(p.id) { mutableStateOf(true) }
    AlertDialog(
        onDismissRequest = { answer(p.id, "") },
        title = { Text(I18n.t("pr.secretTitle")) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                if (p.instruction.isNotBlank()) Text(p.instruction, style = MaterialTheme.typography.bodySmall)
                questions.forEachIndexed { i, q ->
                    val echo = p.echo?.getOrNull(i) ?: false
                    OutlinedTextField(
                        value = values[i],
                        onValueChange = { values[i] = it },
                        label = { Text(q) },
                        singleLine = true,
                        visualTransformation = if (echo) VisualTransformation.None else PasswordVisualTransformation(),
                        keyboardOptions = KeyboardOptions(keyboardType = if (echo) KeyboardType.Text else KeyboardType.Password),
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                if (p.kind != "keyboard") {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(checked = save, onCheckedChange = { save = it })
                        Text(I18n.t("pr.remember"))
                    }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = {
                val payload = buildJsonObject {
                    put("answers", JsonArray(values.map { JsonPrimitive(it) }))
                    put("save", save && p.kind != "keyboard")
                }
                answer(p.id, payload.toString())
            }) { Text(I18n.t("ok")) }
        },
        dismissButton = { TextButton(onClick = { answer(p.id, "") }) { Text(I18n.t("cancel")) } },
    )
}
