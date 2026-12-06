package app.rxssh.ui

import android.annotation.SuppressLint
import android.content.ClipboardManager
import android.content.Context
import android.content.MutableContextWrapper
import android.os.Handler
import android.os.Looper
import android.view.ViewGroup
import android.webkit.JavascriptInterface
import android.webkit.WebView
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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import app.rxssh.KeepAliveService
import app.rxssh.core.Core
import app.rxssh.core.CoreException
import app.rxssh.core.Server
import app.rxssh.core.TermState
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import org.json.JSONObject
import java.util.UUID
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong

/**
 * One open terminal. It lives outside the screens (like a Termius tab): leaving
 * the server, going home or switching apps keeps the shell, its output and its
 * scrollback. Only the close button or "disconnect" ends it.
 */
class TermSession(val serverId: Long, val serverName: String, val number: Int, persist: String, dark: Boolean) {
    val id: String = "a" + UUID.randomUUID().toString().replace("-", "").take(12)
    var state by mutableStateOf(TermState(state = "connecting"))
    var ctrl by mutableStateOf(false)
    var alt by mutableStateOf(false)
    var fontSize by mutableIntStateOf(CoreSettings.int("terminal.fontSize", 13).coerceIn(8, 28))
        private set

    private val ctxWrapper = MutableContextWrapper(Core.app)
    internal val bridge = TermBridge(id, serverId, persist) { ctrl = false; alt = false; js("rxSetMods(false,false)") }

    @SuppressLint("SetJavaScriptEnabled")
    val web: WebView = WebView(ctxWrapper).apply {
        layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
        settings.javaScriptEnabled = true
        settings.domStorageEnabled = true
        settings.allowContentAccess = false
        settings.allowFileAccess = true // only the bundled file:///android_asset page
        setBackgroundColor(android.graphics.Color.TRANSPARENT)
        addJavascriptInterface(bridge, "RX")
        loadUrl("file:///android_asset/term/index.html?theme=${if (dark) "dark" else "light"}&size=$fontSize&sb=${CoreSettings.int("terminal.scrollback", 5000)}")
    }

    init {
        bridge.web = web
    }

    val title: String get() = I18n.t("term.tab", "n" to number)

    fun js(code: String) = web.evaluateJavascript(code, null)

    private var everConnected = false
    private val pending = StringBuilder()

    /**
     * Sends text as if typed (saved commands, extra keys). Text sent while a
     * new terminal is still opening waits for it; after that nothing is ever
     * queued, so a reconnect never runs anything on its own.
     */
    fun send(data: String) {
        if (everConnected) bridge.send(data) else pending.append(data)
    }

    fun paste(text: String) = js("rxPaste(${JSONObject.quote(text)})")

    fun setMods(c: Boolean, a: Boolean) {
        ctrl = c; alt = a
        js("rxSetMods($c,$a)")
    }

    fun changeFont(delta: Int) {
        fontSize = (fontSize + delta).coerceIn(8, 28)
        js("rxFontSize($fontSize)")
    }

    /** Puts the WebView into the screen that shows it now. */
    fun attach(ctx: Context): WebView {
        (web.parent as? ViewGroup)?.removeView(web)
        ctxWrapper.baseContext = ctx
        return web
    }

    /** Called when that screen goes away; the terminal keeps running. */
    fun detach() {
        (web.parent as? ViewGroup)?.removeView(web)
        ctxWrapper.baseContext = Core.app
    }

    internal fun onEvent(name: String, payload: String) {
        if (name.startsWith("term:data:")) {
            val b64 = runCatching { Core.decode<String>(payload) }.getOrNull() ?: return
            js("rxWrite('$b64')")
        } else {
            val st = runCatching { Core.decode<TermState>(payload) }.getOrNull() ?: return
            state = st
            if (st.state == "connected" && !everConnected) {
                everConnected = true
                if (pending.isNotEmpty()) {
                    bridge.send(pending.toString())
                    pending.setLength(0)
                }
            }
            if (st.state == "exited" || st.state == "failed") pending.setLength(0)
            if (st.state == "reconnecting" && st.attempt == 1) js("rxNote('── connection lost ──')")
            if (st.state == "connected" && st.reconnected) js("rxNote('── reconnected ──')")
        }
    }

    internal fun destroy() {
        Core.fire("Terminal", "Close", id)
        detach()
        web.removeJavascriptInterface("RX")
        web.destroy()
    }
}

/** All open terminals, for every server. */
object Terms {
    val list = mutableStateListOf<TermSession>()
    /** The terminal shown for each server. */
    val selected = mutableStateMapOf<Long, String>()
    private val autoOpened = mutableSetOf<Long>()
    private val main = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var listening = false

    private fun listen() {
        if (listening) return
        listening = true
        main.launch {
            Core.events.collect { ev ->
                if (!ev.name.startsWith("term:")) return@collect
                val id = ev.name.substringAfterLast(':')
                list.firstOrNull { it.id == id }?.onEvent(ev.name, ev.payload)
            }
        }
    }

    fun forServer(serverId: Long): List<TermSession> = list.filter { it.serverId == serverId }

    fun current(serverId: Long): TermSession? {
        val mine = forServer(serverId)
        return mine.firstOrNull { it.id == selected[serverId] } ?: mine.lastOrNull()
    }

    fun open(server: Server, dark: Boolean): TermSession {
        listen()
        val n = (forServer(server.id).maxOfOrNull { it.number } ?: 0) + 1
        val s = TermSession(server.id, server.name.ifBlank { server.host }, n, server.persistSession, dark)
        list.add(s)
        selected[server.id] = s.id
        autoOpened.add(server.id)
        KeepAliveService.hold(Core.app)
        return s
    }

    /** Opens the first terminal of a server once; later the user decides. */
    fun ensureOne(server: Server, dark: Boolean) {
        if (server.id in autoOpened || forServer(server.id).isNotEmpty()) return
        open(server, dark)
    }

    fun close(s: TermSession) {
        if (!list.remove(s)) return
        s.destroy()
        KeepAliveService.release(Core.app)
        if (selected[s.serverId] == s.id) {
            val next = forServer(s.serverId).lastOrNull()
            if (next != null) selected[s.serverId] = next.id else selected.remove(s.serverId)
        }
    }

    fun closeServer(serverId: Long) {
        forServer(serverId).forEach { close(it) }
        autoOpened.remove(serverId)
    }
}

/** Terminal tab of a server: its open terminals as tabs, plus a "+" for another. */
@Composable
fun TerminalTab(server: Server, modifier: Modifier = Modifier) {
    val ctx = LocalContext.current
    val rx = LocalRx.current
    LaunchedEffect(server.id) { Terms.ensureOne(server, rx.dark) }
    val sessions = Terms.forServer(server.id)
    val cur = Terms.current(server.id)
    var pasteText by remember { mutableStateOf<String?>(null) }
    var confirmClose by remember { mutableStateOf<TermSession?>(null) }

    Column(modifier.background(if (rx.dark) DarkRx.ground else LightRx.ground)) {
        // Terminal tabs
        Row(
            Modifier.fillMaxWidth().background(rx.panel).padding(horizontal = 6.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Row(Modifier.weight(1f).horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                sessions.forEach { s ->
                    val active = s.id == cur?.id
                    Row(
                        Modifier
                            .height(32.dp)
                            .background(if (active) rx.panel2 else rx.panel, RoundedCornerShape(10.dp))
                            .hairline(if (active) rx.ink3 else rx.line, 10)
                            .clickable { Terms.selected[server.id] = s.id }
                            .padding(start = 10.dp, end = 2.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Led(if (s.state.state == "connected") "connected" else if (s.state.state in setOf("connecting", "reconnecting")) "connecting" else "failed")
                        Spacer(Modifier.width(6.dp))
                        Text(s.title, style = MaterialTheme.typography.labelMedium, color = if (active) rx.ink else rx.ink2)
                        IconButton(onClick = { confirmClose = s }, modifier = Modifier.size(28.dp)) {
                            Icon(Icons.Outlined.Close, I18n.t("term.close"), tint = rx.ink3, modifier = Modifier.size(15.dp))
                        }
                    }
                }
            }
            IconButton(onClick = { Terms.open(server, rx.dark) }, modifier = Modifier.size(36.dp)) {
                Icon(Icons.Filled.Add, I18n.t("term.new"), tint = rx.ink)
            }
        }

        if (cur == null) {
            Box(Modifier.weight(1f).fillMaxWidth()) {
                EmptyState(I18n.t("term.none"), I18n.t("term.noneHint")) {
                    Button(
                        onClick = { Terms.open(server, rx.dark) },
                        shape = RoundedCornerShape(50),
                        colors = ButtonDefaults.buttonColors(containerColor = rx.ink, contentColor = rx.ground),
                    ) { Text(I18n.t("term.new")) }
                }
            }
        } else {
            TerminalBody(cur) { pasteText = it }
        }
    }

    pasteText?.let { text ->
        AlertDialog(
            onDismissRequest = { pasteText = null },
            title = { Text(I18n.t("term.pasteTitle")) },
            text = { Text(I18n.t("term.pasteBody", "n" to text.trimEnd().lines().size)) },
            confirmButton = {
                TextButton(onClick = {
                    pasteText = null
                    cur?.paste(text)
                }) { Text(I18n.t("term.paste")) }
            },
            dismissButton = { TextButton(onClick = { pasteText = null }) { Text(I18n.t("cancel")) } },
        )
    }
    confirmClose?.let { s ->
        AlertDialog(
            onDismissRequest = { confirmClose = null },
            title = { Text(I18n.t("term.closeTitle")) },
            text = { Text(I18n.t("term.closeBody", "name" to s.title)) },
            confirmButton = {
                TextButton(onClick = { confirmClose = null; Terms.close(s) }) { Text(I18n.t("term.close"), color = rx.danger) }
            },
            dismissButton = { TextButton(onClick = { confirmClose = null }) { Text(I18n.t("cancel")) } },
        )
    }
}

@Composable
private fun TerminalBody(cur: TermSession, onMultiPaste: (String) -> Unit) {
    val ctx = LocalContext.current
    val rx = LocalRx.current
    Column(Modifier.fillMaxSize()) {
        Box(Modifier.weight(1f).fillMaxWidth()) {
            key(cur.id) {
                AndroidView(
                    factory = { c -> cur.attach(c) },
                    onRelease = { cur.detach() },
                    modifier = Modifier.fillMaxSize(),
                )
                LaunchedEffect(Unit) { cur.js("rxFocus()") }
            }
            if (cur.state.state != "connected") StateBanner(cur.state) { Core.fire("Terminal", "Reconnect", cur.id) }
        }
        // Extra keys the soft keyboard lacks.
        Row(
            Modifier.fillMaxWidth().background(rx.panel).horizontalScroll(rememberScrollState()).padding(horizontal = 6.dp, vertical = 5.dp),
            horizontalArrangement = Arrangement.spacedBy(5.dp),
        ) {
            Key("Esc") { cur.send("\u001b") }
            Key("Tab") { cur.send("\t") }
            Key("Ctrl", active = cur.ctrl) { cur.setMods(!cur.ctrl, cur.alt) }
            Key("Alt", active = cur.alt) { cur.setMods(cur.ctrl, !cur.alt) }
            Key("←") { cur.send("\u001b[D") }
            Key("↑") { cur.send("\u001b[A") }
            Key("↓") { cur.send("\u001b[B") }
            Key("→") { cur.send("\u001b[C") }
            Key("|") { cur.send("|") }
            Key("/") { cur.send("/") }
            Key("-") { cur.send("-") }
            Key("~") { cur.send("~") }
            Key("Home") { cur.send("\u001b[H") }
            Key("End") { cur.send("\u001b[F") }
            Key("PgUp") { cur.send("\u001b[5~") }
            Key("PgDn") { cur.send("\u001b[6~") }
            Key("^C") { cur.send("\u0003") }
            Key("^D") { cur.send("\u0004") }
            Key("^Z") { cur.send("\u001a") }
            Key(I18n.t("term.paste")) {
                val cm = ctx.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                val text = cm.primaryClip?.takeIf { it.itemCount > 0 }?.getItemAt(0)?.coerceToText(ctx)?.toString().orEmpty()
                if (text.isNotEmpty()) {
                    if (text.trimEnd().contains('\n')) onMultiPaste(text) else cur.paste(text)
                }
            }
            Key("A−") { cur.changeFont(-1) }
            Key("A+") { cur.changeFont(+1) }
        }
    }
}

@Composable
private fun Key(label: String, active: Boolean = false, onClick: () -> Unit) {
    val rx = LocalRx.current
    TextButton(
        onClick = onClick,
        shape = RoundedCornerShape(8.dp),
        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 0.dp),
        modifier = Modifier.height(34.dp),
        colors = ButtonDefaults.textButtonColors(
            containerColor = if (active) rx.ink else rx.panel2,
            contentColor = if (active) rx.ground else rx.ink,
        ),
    ) { Text(label, style = MaterialTheme.typography.labelLarge) }
}

@Composable
private fun StateBanner(st: TermState, onReconnect: () -> Unit) {
    val rx = LocalRx.current
    val text = when (st.state) {
        "connecting" -> I18n.t("term.connecting")
        "reconnecting" -> I18n.t("term.reconnecting", "n" to st.attempt)
        "failed" -> I18n.t("term.failed")
        "exited" -> I18n.t("term.exited")
        else -> I18n.t("term.disconnected")
    }
    Row(
        Modifier.fillMaxWidth().padding(10.dp).background(rx.panel, RoundedCornerShape(12.dp)).hairline(rx.line, 12).padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Led(if (st.state == "connecting" || st.state == "reconnecting") "connecting" else if (st.state == "failed") "failed" else "idle")
        Spacer(Modifier.width(10.dp))
        Column(Modifier.weight(1f)) {
            Text(text, style = MaterialTheme.typography.bodyMedium)
            if (st.error.isNotBlank() && st.state != "connecting") {
                val err = runCatching { CoreException(st.error) }.getOrNull()
                Text(err?.let { I18n.error(it.code, it.params) } ?: st.error, style = MaterialTheme.typography.bodySmall, color = rx.ink3)
            }
        }
        if (st.state in setOf("reconnecting", "disconnected", "failed", "exited")) {
            Button(
                onClick = onReconnect,
                shape = RoundedCornerShape(50),
                colors = ButtonDefaults.buttonColors(containerColor = rx.ink, contentColor = rx.ground),
                contentPadding = PaddingValues(horizontal = 14.dp),
                modifier = Modifier.height(34.dp),
            ) { Text(I18n.t("term.reconnect"), style = MaterialTheme.typography.labelLarge) }
        }
    }
}

/** JavaScript ⇄ core bridge for one terminal session. */
internal class TermBridge(
    private val termId: String,
    private val serverId: Long,
    private val persist: String,
    private val onModsUsed: () -> Unit,
) {
    var web: WebView? = null
    private val seq = AtomicLong(0)
    private val opened = AtomicBoolean(false)
    private val pendingAck = AtomicLong(0)
    private val main = Handler(Looper.getMainLooper())
    private val flushAck = Runnable {
        val n = pendingAck.getAndSet(0)
        if (n > 0) Core.fire("Terminal", "Ack", termId, n)
    }

    fun send(data: String) {
        Core.fire("Terminal", "Write", termId, seq.getAndIncrement(), data)
    }

    @JavascriptInterface
    fun input(data: String) = send(data)

    @JavascriptInterface
    fun ack(n: Int) {
        if (pendingAck.getAndAdd(n.toLong()) == 0L) main.postDelayed(flushAck, 40)
    }

    @JavascriptInterface
    fun ready(cols: Int, rows: Int) {
        if (!opened.compareAndSet(false, true)) return resize(cols, rows)
        val opts = buildJsonObject {
            put("cols", cols); put("rows", rows); put("persist", persist); put("cwd", ""); put("termType", "xterm-256color")
        }
        Core.scope.launch {
            try {
                Core.callBlocking("Terminal", "Open", termId, serverId, opts)
            } catch (e: Exception) {
                val msg = JSONObject.quote(errorText(e))
                main.post { web?.evaluateJavascript("rxNote($msg)", null) }
            }
        }
    }

    @JavascriptInterface
    fun resize(cols: Int, rows: Int) {
        if (opened.get()) Core.fire("Terminal", "Resize", termId, cols, rows)
    }

    @JavascriptInterface
    fun modsUsed() {
        main.post { onModsUsed() }
    }
}
