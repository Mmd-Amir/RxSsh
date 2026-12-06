package app.rxssh.ui

import android.annotation.SuppressLint
import android.graphics.Typeface
import android.text.Editable
import android.text.InputType
import android.text.TextWatcher
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.webkit.WebView
import android.widget.EditText
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Code
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.KeyboardArrowUp
import androidx.compose.material.icons.outlined.Language
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material.icons.outlined.Save
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.automirrored.outlined.WrapText
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.TextDecrease
import androidx.compose.material.icons.outlined.TextIncrease
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import app.rxssh.core.Core
import app.rxssh.core.CoreException
import app.rxssh.core.EditorDocument
import app.rxssh.core.SaveRequest
import app.rxssh.core.SaveResult
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull

/**
 * Built-in text editor for remote files: saves straight to the server, keeps a
 * backup if enabled in settings, and never overwrites a file that someone else
 * changed meanwhile without asking. HTML files can be previewed side by side.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun EditorScreen(serverId: Long, path: String, startPreview: Boolean, onBack: () -> Unit) {
    val rx = LocalRx.current
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val name = path.substringAfterLast('/')
    val html = isHtml(name)

    var doc by remember { mutableStateOf<EditorDocument?>(null) }
    var loadError by remember { mutableStateOf<CoreException?>(null) }
    var dirty by remember { mutableStateOf(false) }
    var saving by remember { mutableStateOf(false) }
    var mode by remember { mutableStateOf(if (html && startPreview) "preview" else "code") } // code | preview
    var previewHtml by remember { mutableStateOf("") }
    var wrap by remember { mutableStateOf(CoreSettings.bool("editor.wordWrap", false)) }
    var fontSize by remember { mutableIntStateOf(CoreSettings.int("editor.fontSize", 13).coerceIn(9, 26)) }
    var menu by remember { mutableStateOf(false) }
    var conflict by remember { mutableStateOf<CoreException?>(null) }
    var confirmLeave by remember { mutableStateOf(false) }
    var finding by remember { mutableStateOf(false) }
    var findText by remember { mutableStateOf("") }

    val edit = remember {
        EditText(ctx).apply {
            typeface = Typeface.MONOSPACE
            gravity = Gravity.TOP or Gravity.START
            textDirection = View.TEXT_DIRECTION_LTR
            layoutDirection = View.LAYOUT_DIRECTION_LTR
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_MULTI_LINE or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
            setBackgroundColor(android.graphics.Color.TRANSPARENT)
            setPadding(24, 16, 24, 200)
            isVerticalScrollBarEnabled = true
        }
    }
    val watcher = remember {
        object : TextWatcher {
            var muted = false
            override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) {}
            override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) {}
            override fun afterTextChanged(s: Editable?) {
                if (!muted) dirty = true
            }
        }
    }
    DisposableEffect(Unit) {
        edit.addTextChangedListener(watcher)
        onDispose { edit.removeTextChangedListener(watcher) }
    }
    fun setText(t: String) {
        watcher.muted = true
        edit.setText(t)
        watcher.muted = false
        dirty = false
    }
    fun currentText(): String {
        val t = edit.text.toString()
        return if (doc?.eol == "crlf") t.replace("\n", "\r\n") else t
    }

    fun open(force: Boolean) {
        doc = null
        loadError = null
        scope.launch {
            try {
                val d = Core.get<EditorDocument>("Editor", "Open", serverId, path, force)
                setText(d.content.replace("\r\n", "\n"))
                if (d.readOnly) edit.keyListener = null
                doc = d
                previewHtml = d.content
            } catch (e: CoreException) {
                loadError = e
            } catch (e: Exception) {
                Toasts.error(e); onBack()
            }
        }
    }
    LaunchedEffect(path) {
        if (CoreSettings.doc == null) CoreSettings.load()
        wrap = CoreSettings.bool("editor.wordWrap", false)
        fontSize = CoreSettings.int("editor.fontSize", 13).coerceIn(9, 26)
        open(false)
    }
    LaunchedEffect(wrap) { edit.setHorizontallyScrolling(!wrap) }
    LaunchedEffect(fontSize) { edit.setTextSize(TypedValue.COMPLEX_UNIT_SP, fontSize.toFloat()) }
    LaunchedEffect(rx.dark) {
        edit.setTextColor(rx.ink.toArgb())
        edit.highlightColor = rx.line.toArgb()
    }

    fun save(force: Boolean, then: (() -> Unit)? = null) {
        val d = doc ?: return
        if (d.readOnly) return
        saving = true
        val text = currentText()
        scope.launch {
            try {
                val req = SaveRequest(
                    serverId = serverId, path = d.path, content = text, baseHash = d.hash, baseMtime = d.modTime,
                    force = force, backup = CoreSettings.bool("editor.backupOnSave", false), bom = d.bom,
                )
                val r = Core.get<SaveResult>("Editor", "Save", Core.encode(req))
                doc = d.copy(hash = r.hash, modTime = r.modTime, size = r.size, content = text)
                dirty = false
                previewHtml = text
                Toasts.show(I18n.t("ed.saved"))
                then?.invoke()
            } catch (e: CoreException) {
                if (e.code == "conflict") conflict = e else Toasts.error(e)
            } catch (e: Exception) {
                Toasts.error(e)
            } finally {
                saving = false
            }
        }
    }
    fun leave() { if (dirty) confirmLeave = true else onBack() }
    BackHandler { leave() }

    fun find(forward: Boolean) {
        if (findText.isEmpty()) return
        val t = edit.text.toString()
        val from = if (forward) edit.selectionEnd else (edit.selectionStart - 1).coerceAtLeast(0)
        var i = if (forward) t.indexOf(findText, from, ignoreCase = true) else t.lastIndexOf(findText, from, ignoreCase = true)
        if (i < 0) i = if (forward) t.indexOf(findText, 0, ignoreCase = true) else t.lastIndexOf(findText, ignoreCase = true)
        if (i < 0) { Toasts.show(I18n.t("search.none")); return }
        edit.requestFocus()
        edit.setSelection(i, i + findText.length)
    }

    Scaffold(
        containerColor = rx.ground,
        topBar = {
            TopAppBar(
                navigationIcon = { IconButton(onClick = { leave() }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, I18n.t("back")) } },
                title = {
                    Column {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Ltr(name, color = rx.ink, modifier = Modifier.weight(1f, fill = false))
                            if (dirty) { Spacer(Modifier.width(6.dp)); Led("connecting") }
                        }
                        val d = doc
                        if (d != null) {
                            Text(
                                listOfNotNull(
                                    d.language.ifBlank { null },
                                    d.eol.uppercase(),
                                    "UTF-8" + if (d.bom) " BOM" else "",
                                    bytes(d.size),
                                    if (d.readOnly) I18n.t("ed.readOnly") else null,
                                ).joinToString("  ·  "),
                                style = MaterialTheme.typography.bodySmall, color = rx.ink3, maxLines = 1,
                            )
                        }
                    }
                },
                actions = {
                    if (html && doc != null) {
                        IconButton(onClick = {
                            if (mode == "code") { previewHtml = edit.text.toString(); mode = "preview" } else mode = "code"
                        }) { Icon(if (mode == "code") Icons.Outlined.Language else Icons.Outlined.Code, I18n.t(if (mode == "code") "ed.preview" else "ed.code")) }
                    }
                    if (doc?.readOnly == false) {
                        if (saving) CircularProgressIndicator(Modifier.size(22.dp), strokeWidth = 2.dp, color = rx.ink)
                        else IconButton(onClick = { save(false) }, enabled = dirty) { Icon(Icons.Outlined.Save, I18n.t("save")) }
                    }
                    Box {
                        IconButton(onClick = { menu = true }) { Icon(Icons.Outlined.MoreVert, null) }
                        DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                            DropdownMenuItem(text = { Text(I18n.t("ed.find")) }, leadingIcon = { Icon(Icons.Outlined.Search, null) }, onClick = { menu = false; finding = true; mode = "code" })
                            DropdownMenuItem(
                                text = { Text(I18n.t("ed.wrap")) },
                                leadingIcon = { Icon(Icons.AutoMirrored.Outlined.WrapText, null, tint = if (wrap) rx.ok else rx.ink2) },
                                onClick = { menu = false; wrap = !wrap },
                            )
                            DropdownMenuItem(text = { Text(I18n.t("ed.bigger")) }, leadingIcon = { Icon(Icons.Outlined.TextIncrease, null) }, onClick = { fontSize = (fontSize + 1).coerceAtMost(26) })
                            DropdownMenuItem(text = { Text(I18n.t("ed.smaller")) }, leadingIcon = { Icon(Icons.Outlined.TextDecrease, null) }, onClick = { fontSize = (fontSize - 1).coerceAtLeast(9) })
                            DropdownMenuItem(text = { Text(I18n.t("ed.reload")) }, leadingIcon = { Icon(Icons.Outlined.Refresh, null) }, onClick = { menu = false; open(false) })
                        }
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(containerColor = rx.ground),
            )
        },
    ) { pad ->
        Column(Modifier.fillMaxSize().padding(pad).consumeWindowInsets(pad).imePadding()) {
            if (finding && mode == "code") {
                Row(Modifier.fillMaxWidth().background(rx.panel).padding(horizontal = 8.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    OutlinedTextField(
                        value = findText, onValueChange = { findText = it }, singleLine = true,
                        placeholder = { Text(I18n.t("ed.find")) },
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search, autoCorrectEnabled = false),
                        keyboardActions = KeyboardActions(onSearch = { find(true) }),
                        modifier = Modifier.weight(1f).height(52.dp),
                    )
                    IconButton(onClick = { find(false) }) { Icon(Icons.Outlined.KeyboardArrowUp, null) }
                    IconButton(onClick = { find(true) }) { Icon(Icons.Outlined.KeyboardArrowDown, null) }
                    IconButton(onClick = { finding = false }) { Icon(Icons.Outlined.Close, I18n.t("close")) }
                }
            }
            Box(Modifier.weight(1f).fillMaxWidth()) {
                val err = loadError
                when {
                    err != null -> {
                        val msg = when (err.code) {
                            "too_large" -> I18n.t("ed.tooLarge", "size" to bytes(err.params["size"]?.toLongOrNull() ?: 0))
                            "binary_file" -> I18n.t("ed.binary")
                            else -> I18n.error(err.code, err.params)
                        }
                        EmptyState(msg, null) {
                            Row {
                                if (err.code == "too_large") TextButton(onClick = { open(true) }) { Text(I18n.t("ed.openAnyway")) }
                                else if (err.code != "binary_file") TextButton(onClick = { open(false) }) { Text(I18n.t("retry")) }
                                TextButton(onClick = onBack) { Text(I18n.t("back")) }
                            }
                        }
                    }
                    doc == null -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator(color = rx.ink) }
                    mode == "preview" -> HtmlPreview(previewHtml, Modifier.fillMaxSize())
                    else -> AndroidView(factory = { (edit.parent as? android.view.ViewGroup)?.removeView(edit); edit }, modifier = Modifier.fillMaxSize())
                }
            }
        }
    }

    conflict?.let {
        AlertDialog(
            onDismissRequest = { conflict = null },
            title = { Text(I18n.t("ed.conflictTitle")) },
            text = { Text(I18n.t("ed.conflictBody")) },
            confirmButton = {
                TextButton(onClick = { conflict = null; save(true) }) { Text(I18n.t("ed.overwrite"), color = rx.danger) }
            },
            dismissButton = {
                Row {
                    TextButton(onClick = { conflict = null; open(false) }) { Text(I18n.t("ed.loadTheirs")) }
                    TextButton(onClick = { conflict = null }) { Text(I18n.t("cancel")) }
                }
            },
        )
    }
    if (confirmLeave) {
        AlertDialog(
            onDismissRequest = { confirmLeave = false },
            title = { Text(I18n.t("ed.unsavedTitle")) },
            text = { Text(I18n.t("ed.unsavedBody")) },
            confirmButton = { TextButton(onClick = { confirmLeave = false; save(false) { onBack() } }) { Text(I18n.t("save")) } },
            dismissButton = {
                Row {
                    TextButton(onClick = { confirmLeave = false; onBack() }) { Text(I18n.t("ed.discard"), color = rx.danger) }
                    TextButton(onClick = { confirmLeave = false }) { Text(I18n.t("cancel")) }
                }
            },
        )
    }
}

/** HTML preview: no access to files or the app; scripts run only inside the page. */
@SuppressLint("SetJavaScriptEnabled")
@Composable
fun HtmlPreview(html: String, modifier: Modifier = Modifier) {
    AndroidView(
        factory = { c ->
            WebView(c).apply {
                settings.javaScriptEnabled = true
                settings.allowFileAccess = false
                settings.allowContentAccess = false
                settings.builtInZoomControls = true
                settings.displayZoomControls = false
                settings.useWideViewPort = true
                settings.loadWithOverviewMode = true
            }
        },
        update = { it.loadDataWithBaseURL("about:blank", html, "text/html", "utf-8", null) },
        onRelease = { it.destroy() },
        modifier = modifier,
    )
}

/** Full-screen image preview (PNG, JPG, GIF, WebP, SVG…) with pinch zoom. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ImageScreen(serverId: Long, path: String, onBack: () -> Unit) {
    val rx = LocalRx.current
    var dataUrl by remember { mutableStateOf<String?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(path) {
        try {
            dataUrl = (Core.call("Editor", "Preview", serverId, path) as JsonPrimitive).contentOrNull
        } catch (e: Exception) {
            error = errorText(e)
        }
    }
    BackHandler { onBack() }
    Scaffold(
        containerColor = rx.ground,
        topBar = {
            TopAppBar(
                navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, I18n.t("back")) } },
                title = { Ltr(path.substringAfterLast('/'), color = rx.ink) },
                colors = TopAppBarDefaults.topAppBarColors(containerColor = rx.ground),
            )
        },
    ) { pad ->
        Box(Modifier.fillMaxSize().padding(pad), contentAlignment = Alignment.Center) {
            val url = dataUrl
            when {
                error != null -> EmptyState(error ?: "")
                url == null -> CircularProgressIndicator(color = rx.ink)
                else -> {
                    val bg = if (rx.dark) "#0f0f0f" else "#fafaf9"
                    HtmlPreview(
                        "<html><head><meta name='viewport' content='width=device-width,initial-scale=1,maximum-scale=8'></head>" +
                            "<body style='margin:0;background:$bg;display:flex;align-items:center;justify-content:center;min-height:100vh'>" +
                            "<img src=\"$url\" style='max-width:100%;max-height:100vh;object-fit:contain'></body></html>",
                        Modifier.fillMaxSize(),
                    )
                }
            }
        }
    }
}
