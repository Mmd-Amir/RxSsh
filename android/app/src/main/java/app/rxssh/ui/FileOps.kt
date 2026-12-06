package app.rxssh.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import app.rxssh.core.Core
import app.rxssh.core.FileOpProgress
import app.rxssh.core.FileOpRequest
import kotlinx.coroutines.delay
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull

/**
 * Background delete / copy / move / permission changes (Files.StartOp).
 *
 * One still running after [SHOW_AFTER_MS] gets a progress window ("12 of 38
 * items", the item being worked on, stop); quick ones never flash a window.
 * The window can be closed: the operation keeps going and its result arrives
 * as a message. Open file lists reload when [doneCount] changes.
 */
object FileOps {
    private const val SHOW_AFTER_MS = 600L

    private data class Meta(val okKey: String, val title: String)

    private val progress = mutableStateMapOf<String, FileOpProgress>()
    private val metas = HashMap<String, Meta>()
    private val reported = LinkedHashSet<String>()
    private val stopping = mutableStateMapOf<String, Boolean>()
    private var visible by mutableStateOf<String?>(null)

    /** Grows by one each time an operation ends. */
    var doneCount by mutableIntStateOf(0)
        private set

    /**
     * Starts an operation; returns false when it could not start (the error
     * is shown). okKey is the success message ({n} = items done).
     */
    suspend fun start(req: FileOpRequest, okKey: String, title: String): Boolean {
        val id = try {
            (Core.call("Files", "StartOp", Core.encode(req)) as JsonPrimitive).contentOrNull ?: return false
        } catch (e: Exception) {
            Toasts.error(e)
            return false
        }
        metas[id] = Meta(okKey, title)
        finish(id) // it may already have ended
        if (id !in reported) {
            delay(SHOW_AFTER_MS)
            if (id !in reported) visible = id
        }
        return true
    }

    private fun apply(ev: FileOpProgress) {
        progress[ev.id] = ev
        if (ev.finished) finish(ev.id)
    }

    /** Reports the result once both the final event and the meta are known. */
    private fun finish(id: String) {
        val p = progress[id] ?: return
        val meta = metas[id] ?: return
        if (!p.finished || id in reported) return
        reported.add(id)
        doneCount++
        if (visible == id) visible = null
        stopping.remove(id)
        when {
            p.failed > 0 -> {
                val first = p.errors.firstOrNull()
                val why = first?.let { errorFromWire(it.error).ifBlank { it.error } } ?: ""
                Toasts.show(I18n.t("fop.partial", "n" to p.failed, "total" to p.done) + if (why.isNotBlank()) " $why" else "")
            }
            p.cancelled -> Toasts.show(I18n.t("fop.stopped", "done" to p.done, "total" to p.total))
            p.done > 0 -> Toasts.show(I18n.t(meta.okKey, "n" to p.done))
        }
        // Forget old operations.
        while (reported.size > 50) {
            val old = reported.first()
            reported.remove(old)
            progress.remove(old)
            metas.remove(old)
        }
    }

    /** Collects operation events for the whole app and shows the window (call once, from the root). */
    @Composable
    fun Collector() {
        LaunchedEffect(Unit) {
            Core.events.collect { ev ->
                if (ev.name == "fileop:progress") {
                    runCatching { Core.decode<FileOpProgress>(ev.payload) }.getOrNull()?.let { apply(it) }
                }
            }
        }
        val id = visible ?: return
        val meta = metas[id] ?: return
        OpDialog(id, meta.title, progress[id]) { visible = null }
    }

    @Composable
    private fun OpDialog(id: String, title: String, p: FileOpProgress?, onHide: () -> Unit) {
        val rx = LocalRx.current
        val isStopping = stopping[id] == true
        val total = p?.total ?: 0
        val done = p?.done ?: 0
        AlertDialog(
            onDismissRequest = onHide,
            title = { Text(title, maxLines = 2) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text(
                        if (isStopping) I18n.t("fop.stopping") else I18n.t("fop.progress", "done" to done, "total" to total),
                        style = MaterialTheme.typography.bodyMedium,
                        color = rx.ink2,
                    )
                    val barColor = if ((p?.failed ?: 0) > 0) rx.warn else rx.ink
                    // One big folder has no item count to move the bar.
                    if (total > 1) {
                        LinearProgressIndicator(progress = { done.toFloat() / total }, color = barColor, trackColor = rx.line, modifier = Modifier.fillMaxWidth())
                    } else {
                        LinearProgressIndicator(color = barColor, trackColor = rx.line, modifier = Modifier.fillMaxWidth())
                    }
                    val current = p?.current
                    if (!current.isNullOrBlank()) {
                        Row(Modifier.fillMaxWidth().hairline(rx.line, 10).padding(10.dp), verticalAlignment = Alignment.CenterVertically) {
                            Text(I18n.t("fop.current"), style = MaterialTheme.typography.labelSmall, color = rx.ink3)
                            Spacer(Modifier.width(6.dp))
                            Ltr(current, mono = true, modifier = Modifier.weight(1f))
                        }
                    }
                    if ((p?.failed ?: 0) > 0) {
                        Text(I18n.t("fop.failed", "n" to (p?.failed ?: 0)), style = MaterialTheme.typography.bodySmall, color = rx.warn)
                    }
                    Text(
                        if (isStopping) I18n.t("fop.stopNote") else I18n.t("fop.background"),
                        style = MaterialTheme.typography.bodySmall,
                        color = rx.ink3,
                    )
                }
            },
            confirmButton = { TextButton(onClick = onHide) { Text(I18n.t("ar.hide")) } },
            dismissButton = {
                TextButton(
                    enabled = !isStopping,
                    onClick = {
                        stopping[id] = true
                        Core.fire("Files", "CancelOp", id)
                    },
                ) { Text(if (isStopping) I18n.t("fop.stopping") else I18n.t("fop.stop"), color = rx.danger) }
            },
        )
    }
}
