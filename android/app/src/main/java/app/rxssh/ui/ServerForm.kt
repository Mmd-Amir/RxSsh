package app.rxssh.ui

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.FileOpen
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import app.rxssh.core.Core
import app.rxssh.core.SecretInput
import app.rxssh.core.Server
import app.rxssh.core.io
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ServerForm(id: Long?, onDone: () -> Unit) {
    val rx = LocalRx.current
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var base by remember { mutableStateOf(Server()) }
    var name by remember { mutableStateOf("") }
    var host by remember { mutableStateOf("") }
    var port by remember { mutableStateOf("22") }
    var user by remember { mutableStateOf("root") }
    var auth by remember { mutableStateOf("password") }
    var password by remember { mutableStateOf("") }
    var key by remember { mutableStateOf("") }
    var passphrase by remember { mutableStateOf("") }
    var startDir by remember { mutableStateOf("") }
    var tmux by remember { mutableStateOf(false) }
    var advanced by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }

    LaunchedEffect(id) {
        if (id == null) return@LaunchedEffect
        try {
            val s = Core.get<Server>("Servers", "Get", id)
            base = s
            name = s.name; host = s.host; port = s.port.toString(); user = s.username
            auth = if (s.authMethod == "key" || (s.hasPrivateKey && !s.hasPassword)) "key" else "password"
            startDir = s.startupDir; tmux = s.persistSession == "tmux"
        } catch (e: Exception) { Toasts.error(e) }
    }

    val pickKey = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            try {
                key = io { ctx.contentResolver.openInputStream(uri)?.use { it.readBytes().decodeToString() } ?: "" }.take(64 * 1024)
            } catch (e: Exception) { Toasts.error(e) }
        }
    }

    fun save() {
        if (host.isBlank() || user.isBlank()) {
            Toasts.show(I18n.t("form.required"))
            return
        }
        busy = true
        scope.launch {
            try {
                val server = base.copy(
                    name = name.trim(),
                    host = host.trim(),
                    port = port.toIntOrNull()?.coerceIn(1, 65535) ?: 22,
                    username = user.trim(),
                    authMethod = if (auth == "key") "key" else "auto",
                    startupDir = startDir.trim(),
                    persistSession = if (tmux) "tmux" else "",
                )
                // Go's ServerInput embeds Server: one flat object plus the secrets.
                val fields = Core.encode(server).jsonObject.toMutableMap()
                fields["password"] = Core.encode(
                    when {
                        auth == "password" && password.isNotEmpty() -> SecretInput("set", password)
                        else -> SecretInput("keep")
                    },
                )
                fields["privateKey"] = Core.encode(if (auth == "key" && key.isNotBlank()) SecretInput("set", key.trim() + "\n") else SecretInput("keep"))
                fields["passphrase"] = Core.encode(if (auth == "key" && passphrase.isNotEmpty()) SecretInput("set", passphrase) else SecretInput("keep"))
                Core.call("Servers", "Save", JsonObject(fields))
                onDone()
            } catch (e: Exception) {
                Toasts.error(e)
            } finally {
                busy = false
            }
        }
    }

    Scaffold(
        containerColor = rx.ground,
        topBar = {
            TopAppBar(
                title = { Text(I18n.t(if (id == null) "form.newTitle" else "form.editTitle")) },
                navigationIcon = { IconButton(onClick = onDone) { Icon(Icons.AutoMirrored.Filled.ArrowBack, I18n.t("back")) } },
                actions = { TextButton(onClick = { save() }, enabled = !busy) { Text(I18n.t("save")) } },
                colors = TopAppBarDefaults.topAppBarColors(containerColor = rx.ground),
            )
        },
    ) { pad ->
        Column(
            Modifier.fillMaxSize().padding(pad).imePadding().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Field(name, { name = it }, I18n.t("form.name"))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Field(host, { host = it.trim() }, I18n.t("form.host"), Modifier.weight(1f), ltr = true, type = KeyboardType.Uri)
                Field(port, { port = it.filter(Char::isDigit).take(5) }, I18n.t("form.port"), Modifier.width(96.dp), ltr = true, type = KeyboardType.Number)
            }
            Field(user, { user = it.trim() }, I18n.t("form.user"), ltr = true)

            Text(I18n.t("form.auth"), style = MaterialTheme.typography.labelLarge, color = rx.ink2)
            SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
                listOf("password" to I18n.t("form.authPassword"), "key" to I18n.t("form.authKey")).forEachIndexed { i, (v, label) ->
                    SegmentedButton(
                        selected = auth == v,
                        onClick = { auth = v },
                        shape = SegmentedButtonDefaults.itemShape(i, 2),
                        colors = SegmentedButtonDefaults.colors(activeContainerColor = rx.ink, activeContentColor = rx.ground),
                    ) { Text(label) }
                }
            }
            if (auth == "password") {
                Field(
                    password, { password = it }, I18n.t("form.password"), ltr = true, secret = true,
                    hint = if (base.hasPassword) I18n.t("form.passwordSaved") else I18n.t("form.passwordHint"),
                )
            } else {
                OutlinedTextField(
                    value = key,
                    onValueChange = { key = it },
                    label = { Text(if (base.hasPrivateKey && key.isEmpty()) I18n.t("form.keySaved") else I18n.t("form.key")) },
                    modifier = Modifier.fillMaxWidth().height(150.dp),
                    textStyle = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace),
                )
                OutlinedButton(onClick = { pickKey.launch(arrayOf("*/*")) }, shape = RoundedCornerShape(50)) {
                    Icon(Icons.Outlined.FileOpen, null, modifier = Modifier.padding(end = 6.dp))
                    Text(I18n.t("form.keyFromFile"))
                }
                Field(passphrase, { passphrase = it }, I18n.t("form.passphrase"), ltr = true, secret = true)
            }

            TextButton(onClick = { advanced = !advanced }) { Text(I18n.t("form.advanced")) }
            if (advanced) {
                Field(startDir, { startDir = it }, I18n.t("form.startupDir"), ltr = true)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(I18n.t("form.tmux"), style = MaterialTheme.typography.bodyMedium)
                        Text(I18n.t("form.tmuxHelp"), style = MaterialTheme.typography.bodySmall, color = rx.ink3)
                    }
                    Spacer(Modifier.width(12.dp))
                    Switch(checked = tmux, onCheckedChange = { tmux = it })
                }
            }
            Spacer(Modifier.height(8.dp))
            Button(
                onClick = { save() },
                enabled = !busy,
                modifier = Modifier.fillMaxWidth().height(50.dp),
                shape = RoundedCornerShape(50),
                colors = ButtonDefaults.buttonColors(containerColor = rx.ink, contentColor = rx.ground),
            ) { Text(I18n.t("save")) }
            Spacer(Modifier.height(24.dp))
        }
    }
}

@Composable
private fun Field(
    value: String,
    onChange: (String) -> Unit,
    label: String,
    modifier: Modifier = Modifier.fillMaxWidth(),
    ltr: Boolean = false,
    secret: Boolean = false,
    type: KeyboardType = KeyboardType.Text,
    hint: String? = null,
) {
    OutlinedTextField(
        value = value,
        onValueChange = onChange,
        label = { Text(label) },
        singleLine = true,
        modifier = modifier,
        supportingText = hint?.let { { Text(it) } },
        visualTransformation = if (secret) PasswordVisualTransformation() else androidx.compose.ui.text.input.VisualTransformation.None,
        keyboardOptions = KeyboardOptions(keyboardType = if (secret) KeyboardType.Password else type, autoCorrectEnabled = false),
        textStyle = MaterialTheme.typography.bodyLarge.copy(
            textDirection = if (ltr) androidx.compose.ui.text.style.TextDirection.Ltr else androidx.compose.ui.text.style.TextDirection.Content,
        ),
        shape = RoundedCornerShape(12.dp),
    )
}
