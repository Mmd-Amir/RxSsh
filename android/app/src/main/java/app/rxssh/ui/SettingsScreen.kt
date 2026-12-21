package app.rxssh.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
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
import androidx.compose.ui.unit.dp
import app.rxssh.BuildConfig
import app.rxssh.core.Core
import kotlinx.coroutines.launch
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsScreen(onBack: () -> Unit, onIntro: () -> Unit) {
    val rx = LocalRx.current
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var weak by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        CoreSettings.load()
        weak = CoreSettings.bool("network.weakMode")
    }

    Scaffold(
        containerColor = rx.ground,
        topBar = {
            TopAppBar(
                title = { Text(I18n.t("set.title")) },
                navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, I18n.t("back")) } },
                colors = TopAppBarDefaults.topAppBarColors(containerColor = rx.ground),
            )
        },
    ) { pad ->
        Column(
            Modifier.fillMaxSize().padding(pad).verticalScroll(rememberScrollState()).padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(20.dp),
        ) {
            Section(I18n.t("set.language")) {
                Segments(listOf("fa" to "فارسی", "en" to "English"), I18n.lang) { I18n.set(ctx, it) }
            }
            Section(I18n.t("set.theme")) {
                Segments(
                    listOf("dark" to I18n.t("set.themeDark"), "light" to I18n.t("set.themeLight"), "system" to I18n.t("set.themeSystem")),
                    UiPrefs.theme,
                ) { UiPrefs.setTheme(ctx, it) }
            }
            Section(I18n.t("cloud.title")) { CloudSettings() }
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(I18n.t("set.weak"), style = MaterialTheme.typography.titleSmall)
                    Text(I18n.t("set.weakHelp"), style = MaterialTheme.typography.bodySmall, color = rx.ink3)
                }
                Spacer(Modifier.width(12.dp))
                Switch(checked = weak, onCheckedChange = { v ->
                    weak = v
                    scope.launch {
                        try { Core.call("App", "SetWeakMode", v) } catch (e: Exception) { weak = !v; Toasts.error(e) }
                    }
                })
            }
            if (CoreSettings.doc != null) {
                Section(I18n.t("set.transfers")) {
                    Stepper(I18n.t("set.maxConcurrent"), "transfer.maxConcurrent", 1, 8)
                    Choice(I18n.t("set.conflict"), "transfer.conflictPolicy", listOf("rename", "overwrite", "skip"))
                    Toggle(I18n.t("set.verify"), "transfer.verifySha256")
                    Toggle(I18n.t("set.autoResume"), "transfer.autoResumeOnStart")
                    Toggle(I18n.t("set.termPriority"), "transfer.terminalPriority", I18n.t("set.termPriorityHelp"))
                    LimitRow(I18n.t("set.uploadLimit"), "transfer.uploadMode", "transfer.uploadLimitKB")
                    LimitRow(I18n.t("set.downloadLimit"), "transfer.downloadMode", "transfer.downloadLimitKB")
                }
                Section(I18n.t("set.network")) {
                    Toggle(I18n.t("set.autoReconnect"), "network.autoReconnect")
                    Toggle(I18n.t("set.adaptiveWeak"), "network.adaptiveWeak", I18n.t("set.adaptiveWeakHelp"))
                    Stepper(I18n.t("set.keepAlive"), "network.keepAliveSec", 5, 120, step = 5, unit = I18n.t("unit.sec"))
                    Stepper(I18n.t("set.connectTimeout"), "network.connectTimeoutSec", 5, 120, step = 5, unit = I18n.t("unit.sec"))
                }
                Section(I18n.t("set.terminal")) {
                    Stepper(I18n.t("set.scrollback"), "terminal.scrollback", 1000, 100000, step = 1000)
                    Toggle(I18n.t("set.pasteWarn"), "terminal.multilinePasteWarn")
                }
                Section(I18n.t("set.editor")) {
                    Toggle(I18n.t("set.wordWrap"), "editor.wordWrap")
                    Toggle(I18n.t("set.backup"), "editor.backupOnSave", I18n.t("set.backupHelp"))
                    Stepper(I18n.t("set.editorFont"), "editor.fontSize", 9, 26)
                    Stepper(I18n.t("set.maxFile"), "editor.maxFileMB", 1, 50, unit = "MB")
                }
                Section(I18n.t("set.monitor")) {
                    Stepper(I18n.t("set.monInterval"), "monitor.intervalSec", 1, 60, unit = I18n.t("unit.sec"))
                    Toggle(I18n.t("set.monPause"), "monitor.pauseInWeak")
                }
                Section(I18n.t("set.security")) {
                    Toggle(I18n.t("set.confirmDelete"), "security.confirmDelete")
                    Toggle(I18n.t("set.confirmDestructive"), "security.confirmDestructive")
                }
                OutlinedButton(onClick = { scope.launch { CoreSettings.reset(); weak = CoreSettings.bool("network.weakMode") } }, modifier = Modifier.fillMaxWidth()) {
                    Text(I18n.t("set.reset"))
                }
            }
            OutlinedButton(onClick = onIntro, modifier = Modifier.fillMaxWidth()) { Text(I18n.t("set.intro")) }
            Section(I18n.t("set.about")) {
                Text("RX SSH", style = MaterialTheme.typography.titleMedium)
                Text(I18n.t("set.version", "v" to BuildConfig.VERSION_NAME), style = MaterialTheme.typography.bodySmall, color = rx.ink3)
            }
        }
    }
}

@Composable
private fun Section(title: String, content: @Composable () -> Unit) {
    val rx = LocalRx.current
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(title, style = MaterialTheme.typography.labelLarge, color = rx.ink3)
        content()
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Segments(options: List<Pair<String, String>>, value: String, onChange: (String) -> Unit) {
    val rx = LocalRx.current
    SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
        options.forEachIndexed { i, (v, label) ->
            SegmentedButton(
                selected = value == v,
                onClick = { onChange(v) },
                shape = SegmentedButtonDefaults.itemShape(i, options.size),
                colors = SegmentedButtonDefaults.colors(activeContainerColor = rx.ink, activeContentColor = rx.ground),
            ) { Text(label) }
        }
    }
}

@Composable
private fun Toggle(label: String, path: String, help: String? = null) {
    val rx = LocalRx.current
    val scope = rememberCoroutineScope()
    val v = CoreSettings.bool(path)
    Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth().padding(vertical = 2.dp)) {
        Column(Modifier.weight(1f)) {
            Text(label, style = MaterialTheme.typography.bodyMedium)
            if (help != null) Text(help, style = MaterialTheme.typography.bodySmall, color = rx.ink3)
        }
        Spacer(Modifier.width(12.dp))
        Switch(checked = v, onCheckedChange = { scope.launch { CoreSettings.set(path, it) } })
    }
}

@Composable
private fun Stepper(label: String, path: String, min: Int, max: Int, step: Int = 1, unit: String = "") {
    val rx = LocalRx.current
    val scope = rememberCoroutineScope()
    val v = CoreSettings.int(path, min)
    Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
        Text(label, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
        androidx.compose.material3.IconButton(onClick = { scope.launch { CoreSettings.set(path, (v - step).coerceIn(min, max)) } }, enabled = v > min) {
            Text("−", style = MaterialTheme.typography.titleMedium)
        }
        Text(I18n.num("$v") + if (unit.isNotEmpty()) " $unit" else "", style = MaterialTheme.typography.labelLarge, color = rx.ink)
        androidx.compose.material3.IconButton(onClick = { scope.launch { CoreSettings.set(path, (v + step).coerceIn(min, max)) } }, enabled = v < max) {
            Text("+", style = MaterialTheme.typography.titleMedium)
        }
    }
}

@Composable
private fun Choice(label: String, path: String, options: List<String>) {
    val scope = rememberCoroutineScope()
    val v = CoreSettings.str(path)
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(label, style = MaterialTheme.typography.bodyMedium)
        Segments(options.map { it to I18n.t("set.opt.$it") }, v) { scope.launch { CoreSettings.set(path, it) } }
    }
}

/** Bandwidth limit: unlimited, or a fixed KB/s value. */
@Composable
private fun LimitRow(label: String, modePath: String, kbPath: String) {
    val scope = rememberCoroutineScope()
    val mode = CoreSettings.str(modePath, "unlimited")
    val kb = CoreSettings.int(kbPath, 0)
    var text by remember(kb) { mutableStateOf(if (kb > 0) kb.toString() else "") }
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(label, style = MaterialTheme.typography.bodyMedium)
        Segments(listOf("unlimited" to I18n.t("set.opt.unlimited"), "fixed" to I18n.t("set.opt.fixed"), "smart" to I18n.t("set.opt.smart")), mode) {
            scope.launch { CoreSettings.set(modePath, it) }
        }
        if (mode == "fixed") {
            androidx.compose.material3.OutlinedTextField(
                value = text,
                onValueChange = { t ->
                    text = t.filter(Char::isDigit).take(7)
                    text.toIntOrNull()?.let { n -> if (n > 0) scope.launch { CoreSettings.set(kbPath, n) } }
                },
                singleLine = true,
                label = { Text("KB/s") },
                keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = androidx.compose.ui.text.input.KeyboardType.Number),
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}
