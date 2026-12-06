package app.rxssh.core

import android.Manifest
import android.content.ContentValues
import android.content.pm.PackageManager
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.webkit.MimeTypeMap
import androidx.core.content.ContextCompat
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.launch
import java.io.File

/** A finished download that was (or could not be) copied to the public Downloads folder. */
data class SavedDownload(val name: String, val location: String, val ok: Boolean)

/**
 * Downloads go first into the app's private folder (so the core can resume
 * them byte-exactly after a dropped connection). When one completes it is
 * moved to the phone's public "Download/RX SSH" folder, keeping sub-folders.
 * Temporary copies made for uploads are removed once the upload ends.
 */
object Downloads {
    const val PUBLIC_DIR = "RX SSH"

    private val _saved = MutableSharedFlow<SavedDownload>(extraBufferCapacity = 64, onBufferOverflow = BufferOverflow.DROP_OLDEST)
    val saved: SharedFlow<SavedDownload> = _saved

    internal fun watch() {
        Core.scope.launch {
            Core.events.collect { ev ->
                if (ev.name != "transfer:done") return@collect
                val d = try { Core.decode<TransferDone>(ev.payload) } catch (_: Exception) { return@collect }
                val it = d.item
                when {
                    it.direction == "download" && d.kind == "completed" && !it.isDir -> export(File(it.dst))
                    it.direction == "upload" && d.kind in setOf("completed", "cancelled", "skipped") -> cleanupUpload(File(it.src))
                }
            }
        }
    }

    /** Sub-folder of the download below the private downloads folder ("" at the top). */
    private fun relativeDir(f: File): String {
        val base = Core.downloadsDir.absolutePath.trimEnd('/')
        val parent = f.parentFile?.absolutePath ?: return ""
        return if (parent.startsWith("$base/")) parent.removePrefix("$base/") else ""
    }

    private fun mime(name: String): String {
        val ext = name.substringAfterLast('.', "").lowercase()
        return MimeTypeMap.getSingleton().getMimeTypeFromExtension(ext) ?: "application/octet-stream"
    }

    private fun export(src: File) {
        if (!src.isFile || !src.absolutePath.startsWith(Core.downloadsDir.absolutePath)) return
        val rel = relativeDir(src)
        val publicRel = Environment.DIRECTORY_DOWNLOADS + "/" + PUBLIC_DIR + (if (rel.isNotEmpty()) "/$rel" else "")
        val ok = try {
            if (Build.VERSION.SDK_INT >= 29) {
                val values = ContentValues().apply {
                    put(MediaStore.MediaColumns.DISPLAY_NAME, src.name)
                    put(MediaStore.MediaColumns.MIME_TYPE, mime(src.name))
                    put(MediaStore.MediaColumns.RELATIVE_PATH, "$publicRel/")
                    put(MediaStore.MediaColumns.IS_PENDING, 1)
                }
                val resolver = Core.app.contentResolver
                val uri = resolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values) ?: error("insert failed")
                resolver.openOutputStream(uri)?.use { out -> src.inputStream().use { it.copyTo(out, 1 shl 16) } } ?: error("open failed")
                values.clear()
                values.put(MediaStore.MediaColumns.IS_PENDING, 0)
                resolver.update(uri, values, null, null)
                true
            } else {
                val granted = ContextCompat.checkSelfPermission(Core.app, Manifest.permission.WRITE_EXTERNAL_STORAGE) == PackageManager.PERMISSION_GRANTED
                if (!granted) error("storage permission missing")
                @Suppress("DEPRECATION")
                val dir = File(Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS), PUBLIC_DIR + (if (rel.isNotEmpty()) "/$rel" else ""))
                dir.mkdirs()
                var target = File(dir, src.name)
                var n = 1
                while (target.exists()) {
                    target = File(dir, src.nameWithoutExtension + " ($n)" + (if (src.extension.isNotEmpty()) "." + src.extension else ""))
                    n++
                }
                src.copyTo(target)
                true
            }
        } catch (_: Exception) {
            false
        }
        if (ok) src.delete()
        _saved.tryEmit(SavedDownload(src.name, if (ok) "$publicRel/${src.name}" else src.absolutePath, ok))
        Notifications.downloadDone(src.name, ok)
    }

    private fun cleanupUpload(src: File) {
        val base = Core.uploadsDir.absolutePath
        if (!src.absolutePath.startsWith(base)) return
        src.delete()
        // remove the now-empty per-batch folder
        var dir = src.parentFile
        while (dir != null && dir.absolutePath != base && dir.absolutePath.startsWith(base)) {
            if (dir.list()?.isEmpty() != true) break
            dir.delete()
            dir = dir.parentFile
        }
    }
}
