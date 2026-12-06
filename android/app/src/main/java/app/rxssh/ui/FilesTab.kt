package app.rxssh.ui

import android.Manifest
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.provider.OpenableColumns
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.outlined.DriveFileMove
import androidx.compose.material.icons.automirrored.outlined.NoteAdd
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.outlined.Archive
import androidx.compose.material.icons.outlined.Bookmark
import androidx.compose.material.icons.outlined.BookmarkAdd
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.ContentCut
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.CreateNewFolder
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.DriveFileRenameOutline
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.FolderZip
import androidx.compose.material.icons.outlined.Home
import androidx.compose.material.icons.outlined.Image
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Language
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.SelectAll
import androidx.compose.material.icons.outlined.Unarchive
import androidx.compose.material.icons.outlined.Upload
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import app.rxssh.core.Bookmark
import app.rxssh.core.Core
import app.rxssh.core.EnqueueOptions
import app.rxssh.core.EnqueueResult
import app.rxssh.core.FileProperties
import app.rxssh.core.ItemResult
import app.rxssh.core.Listing
import app.rxssh.core.RemoteEntry
import app.rxssh.core.SearchHit
import app.rxssh.core.io
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull
import java.io.File
import java.util.UUID

private val imageExt = setOf("png", "jpg", "jpeg", "gif", "webp", "bmp", "svg", "ico")

fun extOf(name: String) = name.substringAfterLast('.', "").lowercase()
fun isImage(name: String) = extOf(name) in imageExt
fun isHtml(name: String) = extOf(name) in setOf("html", "htm", "xhtml")

private fun iconFor(name: String, isDir: Boolean): ImageVector = when {
    isDir -> Icons.Outlined.Folder
    archiveFormat(name).isNotEmpty() -> Icons.Outlined.FolderZip
    isImage(name) -> Icons.Outlined.Image
    else -> Icons.Outlined.Description
}

fun parentOf(p: String): String = if (p == "/" || !p.contains('/')) "/" else p.substringBeforeLast('/').ifEmpty { "/" }
fun joinPath(dir: String, name: String): String = if (dir.endsWith("/")) dir + name else "$dir/$name"

/** Folder state per server; kept while the app runs, so switching tabs or screens keeps the place. */
class FilesModel(val serverId: Long) {
    var path by mutableStateOf("")
    var listing by mutableStateOf<Listing?>(null)
    var hidden by mutableStateOf(false)
    var error by mutableStateOf<String?>(null)
    var loading by mutableStateOf(false)
    val back = mutableStateListOf<String>()
}

object FileModels {
    private val m = HashMap<Long, FilesModel>()
    fun of(serverId: Long) = m.getOrPut(serverId) { FilesModel(serverId) }
    fun drop(serverId: Long) = m.remove(serverId)
}

/** Copy/cut clipboard (server-side copy and move within one server). */
object FileClipboard {
    var serverId by mutableStateOf(0L)
    var paths by mutableStateOf<List<String>>(emptyList())
    var cut by mutableStateOf(false)
    fun set(server: Long, p: List<String>, isCut: Boolean) {
        serverId = server; paths = p; cut = isCut
    }
    fun clear() {
        paths = emptyList()
    }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
fun FilesTab(
    serverId: Long,
    startDir: String,
    onOpenFile: (path: String, preview: Boolean) -> Unit,
    onOpenImage: (path: String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val rx = LocalRx.current
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val m = remember(serverId) { FileModels.of(serverId) }
    val selected = remember { mutableStateListOf<String>() }
    var sheet by remember { mutableStateOf<RemoteEntry?>(null) }
    var menu by remember { mutableStateOf(false) }
    var editingPath by remember { mutableStateOf(false) }
    var renaming by remember { mutableStateOf<RemoteEntry?>(null) }
    var newFolder by remember { mutableStateOf(false) }
    var newFile by remember { mutableStateOf(false) }
    var deleting by remember { mutableStateOf<List<String>?>(null) }
    var extracting by remember { mutableStateOf<String?>(null) }
    var compressing by remember { mutableStateOf<List<String>?>(null) }
    var chmodding by remember { mutableStateOf<List<RemoteEntry>?>(null) }
    var props by remember { mutableStateOf<String?>(null) }
    var searching by remember { mutableStateOf(false) }
    var bookmarks by remember { mutableStateOf(false) }
    var pendingDownload by remember { mutableStateOf<List<String>?>(null) }

    fun load(target: String, push: Boolean = true) {
        m.loading = true
        val from = m.path
        scope.launch {
            try {
                val l = Core.get<Listing>("Files", "List", serverId, target, m.hidden)
                if (push && from.isNotEmpty() && from != l.path) {
                    m.back.add(from)
                    if (m.back.size > 50) m.back.removeAt(0)
                }
                m.listing = l
                m.path = l.path
                m.error = null
                selected.clear()
            } catch (e: Exception) {
                if (m.listing == null) m.error = errorText(e) else Toasts.error(e)
            } finally {
                m.loading = false
            }
        }
    }
    fun refresh() = load(m.path.ifEmpty { "/" }, push = false)
    fun goHome() {
        scope.launch {
            try { load((Core.call("Files", "Home", serverId) as JsonPrimitive).contentOrNull ?: "/") } catch (e: Exception) { Toasts.error(e) }
        }
    }

    LaunchedEffect(serverId) {
        if (m.path.isNotEmpty()) {
            if (m.listing == null) refresh()
            return@LaunchedEffect
        }
        try {
            val home = (Core.call("Files", "Home", serverId) as JsonPrimitive).contentOrNull ?: "/"
            load(if (startDir.startsWith("/")) startDir else home, push = false)
        } catch (e: Exception) {
            m.error = errorText(e)
        }
    }
    // Refresh when an archive job finishes.
    LaunchedEffect(Unit) {
        var last = ArchiveJobs.progress.values.count { it.done }
        snapshotFlow { ArchiveJobs.progress.values.count { it.done } }.collect {
            if (it != last && m.path.isNotEmpty()) refresh()
            last = it
        }
    }
    BackHandler(enabled = selected.isNotEmpty()) { selected.clear() }
    BackHandler(enabled = selected.isEmpty() && m.back.isNotEmpty() && !editingPath) {
        load(m.back.removeAt(m.back.lastIndex), push = false)
    }

    val enqueueOpts = Core.encode(EnqueueOptions(conflict = "rename"))

    fun startDownload(paths: List<String>) {
        scope.launch {
            try {
                val r = Core.get<EnqueueResult>("Transfers", "Download", serverId, paths, Core.downloadsDir.absolutePath, enqueueOpts)
                Toasts.show(I18n.t("files.queuedDownload", "n" to r.files))
            } catch (e: Exception) { Toasts.error(e) }
        }
    }
    val storagePerm = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {
        pendingDownload?.let { startDownload(it) }
        pendingDownload = null
    }
    fun download(paths: List<String>) {
        // Android 9 and older need the storage permission to save into Downloads.
        if (Build.VERSION.SDK_INT < 29 &&
            ContextCompat.checkSelfPermission(ctx, Manifest.permission.WRITE_EXTERNAL_STORAGE) != PackageManager.PERMISSION_GRANTED
        ) {
            pendingDownload = paths
            storagePerm.launch(Manifest.permission.WRITE_EXTERNAL_STORAGE)
        } else {
            startDownload(paths)
        }
    }

    fun paste() {
        val clip = FileClipboard.paths
        if (clip.isEmpty()) return
        val method = if (FileClipboard.cut) "Move" else "Copy"
        val dest = m.path
        m.loading = true
        scope.launch {
            try {
                val res = Core.get<List<ItemResult>?>("Files", method, serverId, clip, dest, "rename") ?: emptyList()
                val failed = res.filter { !it.ok }
                if (failed.isNotEmpty()) Toasts.show(I18n.t("files.someFailed", "n" to failed.size) + " " + errorFromWire(failed.first().error))
                else Toasts.show(I18n.t(if (FileClipboard.cut) "files.moved" else "files.copiedN", "n" to res.size))
                if (FileClipboard.cut) FileClipboard.clear()
            } catch (e: Exception) { Toasts.error(e) }
            m.loading = false
            refresh()
        }
    }

    val pickUpload = rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { uris ->
        if (uris.isEmpty()) return@rememberLauncherForActivityResult
        val dest = m.path
        scope.launch {
            Toasts.show(I18n.t("files.preparing"))
            try {
                // The core uploads from real files (resumable), so copy each
                // picked document into a per-batch folder in app storage.
                val local = io { copyForUpload(ctx, uris) }
                val r = Core.get<EnqueueResult>("Transfers", "Upload", serverId, local, dest, enqueueOpts)
                Toasts.show(I18n.t("files.queuedUpload", "n" to r.files))
            } catch (e: Exception) { Toasts.error(e) }
        }
    }

    val entries = m.listing?.entries ?: emptyList()
    val clipHere = FileClipboard.paths.isNotEmpty() && FileClipboard.serverId == serverId

    Box(modifier) {
        Column(Modifier.fillMaxSize()) {
            // Path bar
            if (selected.isEmpty()) {
                if (editingPath) {
                    PathEditor(serverId, m.path, m.hidden, onGo = { editingPath = false; load(it) }, onCancel = { editingPath = false })
                } else {
                    Row(
                        Modifier.fillMaxWidth().background(rx.panel).padding(horizontal = 2.dp, vertical = 2.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        IconButton(onClick = { load(parentOf(m.path)) }, enabled = m.path != "/" && m.path.isNotEmpty()) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, I18n.t("files.up"))
                        }
                        Box(
                            Modifier.weight(1f).height(40.dp).background(rx.panel2, RoundedCornerShape(10.dp))
                                .clickable { editingPath = true }.padding(horizontal = 10.dp),
                            contentAlignment = Alignment.CenterStart,
                        ) {
                            CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                                Box(Modifier.horizontalScroll(rememberScrollState(), reverseScrolling = true)) {
                                    Ltr(m.path.ifEmpty { "…" }, mono = true, color = rx.ink2)
                                }
                            }
                        }
                        IconButton(onClick = { searching = true }) { Icon(Icons.Outlined.Search, I18n.t("files.search")) }
                        Box {
                            IconButton(onClick = { menu = true }) { Icon(Icons.Outlined.MoreVert, null) }
                            DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                                MenuItem(Icons.Outlined.Home, I18n.t("files.home")) { menu = false; goHome() }
                                MenuItem(Icons.Outlined.Refresh, I18n.t("files.refresh")) { menu = false; refresh() }
                                MenuItem(Icons.Outlined.CreateNewFolder, I18n.t("files.newFolder")) { menu = false; newFolder = true }
                                MenuItem(Icons.AutoMirrored.Outlined.NoteAdd, I18n.t("files.newFile")) { menu = false; newFile = true }
                                MenuItem(Icons.Outlined.Bookmark, I18n.t("files.bookmarks")) { menu = false; bookmarks = true }
                                MenuItem(Icons.Outlined.BookmarkAdd, I18n.t("files.bookmarkHere")) {
                                    menu = false
                                    scope.launch {
                                        try {
                                            Core.call("Files", "AddBookmark", serverId, m.path, m.path.substringAfterLast('/').ifEmpty { "/" })
                                            Toasts.show(I18n.t("files.bookmarked"))
                                        } catch (e: Exception) { Toasts.error(e) }
                                    }
                                }
                                MenuItem(if (m.hidden) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility, I18n.t(if (m.hidden) "files.hideHidden" else "files.showHidden")) {
                                    menu = false; m.hidden = !m.hidden; refresh()
                                }
                                MenuItem(Icons.Outlined.ContentCopy, I18n.t("files.copyPath")) {
                                    menu = false; copyText(ctx, m.path)
                                }
                            }
                        }
                    }
                }
            } else {
                Row(
                    Modifier.fillMaxWidth().background(rx.panel).padding(horizontal = 2.dp, vertical = 2.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    IconButton(onClick = { selected.clear() }) { Icon(Icons.Outlined.Close, I18n.t("cancel")) }
                    Text(I18n.t("files.selected", "n" to selected.size), style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f))
                    IconButton(onClick = { selected.clear(); selected.addAll(entries.map { it.path }) }) { Icon(Icons.Outlined.SelectAll, I18n.t("files.selectAll")) }
                    IconButton(onClick = { download(selected.toList()) }) { Icon(Icons.Outlined.Download, I18n.t("files.download")) }
                    var more by remember { mutableStateOf(false) }
                    Box {
                        IconButton(onClick = { more = true }) { Icon(Icons.Outlined.MoreVert, null) }
                        DropdownMenu(expanded = more, onDismissRequest = { more = false }) {
                            MenuItem(Icons.Outlined.ContentCopy, I18n.t("files.copy")) {
                                more = false; FileClipboard.set(serverId, selected.toList(), false); selected.clear()
                            }
                            MenuItem(Icons.Outlined.ContentCut, I18n.t("files.cut")) {
                                more = false; FileClipboard.set(serverId, selected.toList(), true); selected.clear()
                            }
                            MenuItem(Icons.Outlined.Archive, I18n.t("files.compress")) { more = false; compressing = selected.toList() }
                            MenuItem(Icons.Outlined.Lock, I18n.t("files.permissions")) {
                                more = false; chmodding = entries.filter { it.path in selected }
                            }
                            MenuItem(Icons.Outlined.Delete, I18n.t("delete"), danger = true) { more = false; deleting = selected.toList() }
                        }
                    }
                }
            }
            if (m.loading) LinearProgressIndicator(Modifier.fillMaxWidth().height(2.dp), color = rx.ink, trackColor = rx.line)

            // Copy/cut clipboard bar
            if (clipHere && selected.isEmpty()) {
                Row(
                    Modifier.fillMaxWidth().background(rx.panel2).padding(start = 14.dp, end = 4.dp, top = 2.dp, bottom = 2.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(if (FileClipboard.cut) Icons.Outlined.ContentCut else Icons.Outlined.ContentCopy, null, tint = rx.ink2, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(10.dp))
                    Text(
                        I18n.t(if (FileClipboard.cut) "files.clipCut" else "files.clipCopy", "n" to FileClipboard.paths.size),
                        style = MaterialTheme.typography.bodySmall, modifier = Modifier.weight(1f),
                    )
                    TextButton(onClick = { paste() }) {
                        Icon(Icons.Outlined.ContentPaste, null, modifier = Modifier.size(18.dp)); Spacer(Modifier.width(6.dp)); Text(I18n.t("files.pasteHere"))
                    }
                    IconButton(onClick = { FileClipboard.clear() }) { Icon(Icons.Outlined.Close, I18n.t("cancel"), tint = rx.ink3) }
                }
            }

            when {
                m.error != null && m.listing == null -> EmptyState(m.error ?: "", null) {
                    TextButton(onClick = { m.error = null; refresh() }) { Text(I18n.t("retry")) }
                }
                m.listing != null && entries.isEmpty() -> EmptyState(I18n.t("files.empty"))
                else -> LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 88.dp)) {
                    if (m.listing?.truncated == true) item {
                        Text(I18n.t("files.truncated"), style = MaterialTheme.typography.bodySmall, color = rx.warn, modifier = Modifier.padding(14.dp))
                    }
                    items(entries, key = { it.path }) { e ->
                        val isSel = e.path in selected
                        val cutStyle = clipHere && FileClipboard.cut && e.path in FileClipboard.paths
                        ListItem(
                            modifier = Modifier.combinedClickable(
                                onClick = {
                                    when {
                                        selected.isNotEmpty() -> if (isSel) selected.remove(e.path) else selected.add(e.path)
                                        e.isDir -> load(e.path)
                                        isImage(e.name) -> onOpenImage(e.path)
                                        archiveFormat(e.name).isNotEmpty() -> sheet = e
                                        else -> onOpenFile(e.path, false)
                                    }
                                },
                                onLongClick = { if (isSel) selected.remove(e.path) else selected.add(e.path) },
                            ),
                            colors = ListItemDefaults.colors(containerColor = if (isSel) rx.panel2 else rx.ground),
                            leadingContent = {
                                Icon(iconFor(e.name, e.isDir), null, tint = if (cutStyle) rx.ink3 else if (e.isDir) rx.ink else rx.ink2)
                            },
                            headlineContent = { Ltr(e.name + if (e.isLink) "  →" else "", color = if (cutStyle) rx.ink3 else rx.ink) },
                            supportingContent = {
                                Text(
                                    (if (e.isDir) "" else bytes(e.size) + "  ·  ") + dateTime(e.modTime) + "  ·  " + e.perm,
                                    style = MaterialTheme.typography.bodySmall, color = rx.ink3, maxLines = 1,
                                )
                            },
                            trailingContent = if (selected.isEmpty()) {
                                { IconButton(onClick = { sheet = e }) { Icon(Icons.Outlined.MoreVert, null, tint = rx.ink3) } }
                            } else null,
                        )
                    }
                }
            }
        }
        if (selected.isEmpty() && m.path.isNotEmpty() && !editingPath) {
            FloatingActionButton(
                onClick = { pickUpload.launch(arrayOf("*/*")) },
                containerColor = rx.ink,
                contentColor = rx.ground,
                shape = RoundedCornerShape(50),
                modifier = Modifier.align(Alignment.BottomEnd).padding(18.dp),
            ) { Icon(Icons.Outlined.Upload, I18n.t("files.upload")) }
        }
    }

    // Per-item actions
    sheet?.let { e ->
        ModalBottomSheet(onDismissRequest = { sheet = null }, containerColor = rx.panel) {
            Column(Modifier.navigationBarsPadding().padding(bottom = 12.dp).verticalScroll(rememberScrollState())) {
                Row(Modifier.padding(horizontal = 20.dp, vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                    Icon(iconFor(e.name, e.isDir), null, tint = rx.ink2)
                    Spacer(Modifier.width(10.dp))
                    Ltr(e.name, color = rx.ink, modifier = Modifier.weight(1f))
                }
                val close = { sheet = null }
                if (e.isDir) {
                    SheetItem(Icons.Outlined.Folder, I18n.t("files.open")) { close(); load(e.path) }
                } else {
                    SheetItem(Icons.Outlined.Edit, I18n.t("files.edit")) { close(); onOpenFile(e.path, false) }
                    if (isHtml(e.name)) SheetItem(Icons.Outlined.Language, I18n.t("files.previewHtml")) { close(); onOpenFile(e.path, true) }
                    if (isImage(e.name)) SheetItem(Icons.AutoMirrored.Outlined.OpenInNew, I18n.t("files.preview")) { close(); onOpenImage(e.path) }
                }
                SheetItem(Icons.Outlined.Download, I18n.t("files.download")) { close(); download(listOf(e.path)) }
                if (!e.isDir && archiveFormat(e.name).isNotEmpty()) {
                    SheetItem(Icons.Outlined.Unarchive, I18n.t("files.extract")) { close(); extracting = e.path }
                }
                SheetItem(Icons.Outlined.Archive, I18n.t("files.compress")) { close(); compressing = listOf(e.path) }
                SheetItem(Icons.Outlined.ContentCopy, I18n.t("files.copy")) { close(); FileClipboard.set(serverId, listOf(e.path), false) }
                SheetItem(Icons.AutoMirrored.Outlined.DriveFileMove, I18n.t("files.cut")) { close(); FileClipboard.set(serverId, listOf(e.path), true) }
                SheetItem(Icons.Outlined.DriveFileRenameOutline, I18n.t("files.rename")) { close(); renaming = e }
                SheetItem(Icons.Outlined.Lock, I18n.t("files.permissions")) { close(); chmodding = listOf(e) }
                SheetItem(Icons.Outlined.Info, I18n.t("files.properties")) { close(); props = e.path }
                SheetItem(Icons.Outlined.ContentCopy, I18n.t("files.copyPath")) { close(); copyText(ctx, e.path) }
                SheetItem(Icons.Outlined.Delete, I18n.t("delete"), danger = true) { close(); deleting = listOf(e.path) }
            }
        }
    }

    renaming?.let { e ->
        NameDialog(I18n.t("files.rename"), e.name, onDismiss = { renaming = null }) { newName ->
            renaming = null
            scope.launch {
                try { Core.call("Files", "Rename", serverId, e.path, newName); refresh() } catch (ex: Exception) { Toasts.error(ex) }
            }
        }
    }
    if (newFolder) {
        NameDialog(I18n.t("files.newFolder"), "", onDismiss = { newFolder = false }) { name ->
            newFolder = false
            scope.launch {
                try { Core.call("Files", "Mkdir", serverId, m.path, name); refresh() } catch (ex: Exception) { Toasts.error(ex) }
            }
        }
    }
    if (newFile) {
        NameDialog(I18n.t("files.newFile"), "", onDismiss = { newFile = false }) { name ->
            newFile = false
            scope.launch {
                try {
                    val p = (Core.call("Files", "CreateFile", serverId, m.path, name) as JsonPrimitive).contentOrNull ?: joinPath(m.path, name)
                    refresh()
                    onOpenFile(p, false)
                } catch (ex: Exception) { Toasts.error(ex) }
            }
        }
    }
    deleting?.let { paths ->
        AlertDialog(
            onDismissRequest = { deleting = null },
            title = { Text(I18n.t("files.deleteTitle")) },
            text = { Text(I18n.t("files.deleteBody", "n" to paths.size)) },
            confirmButton = {
                TextButton(onClick = {
                    deleting = null
                    scope.launch {
                        try {
                            val res = Core.get<List<ItemResult>?>("Files", "Delete", serverId, paths, true) ?: emptyList()
                            res.firstOrNull { !it.ok }?.let { Toasts.show(errorFromWire(it.error).ifBlank { it.error }) }
                            refresh()
                        } catch (ex: Exception) { Toasts.error(ex) }
                    }
                }) { Text(I18n.t("delete"), color = rx.danger) }
            },
            dismissButton = { TextButton(onClick = { deleting = null }) { Text(I18n.t("cancel")) } },
        )
    }
    extracting?.let { p -> ExtractDialog(serverId, p) { extracting = null } }
    compressing?.let { ps -> CompressDialog(serverId, m.path, ps) { compressing = null; selected.clear() } }
    chmodding?.let { items ->
        ChmodDialog(items, onDismiss = { chmodding = null }) { mode, recursive ->
            chmodding = null
            scope.launch {
                try {
                    val res = Core.get<List<ItemResult>?>("Files", "Chmod", serverId, items.map { it.path }, mode, recursive) ?: emptyList()
                    res.firstOrNull { !it.ok }?.let { Toasts.show(errorFromWire(it.error).ifBlank { it.error }) }
                    selected.clear()
                    refresh()
                } catch (ex: Exception) { Toasts.error(ex) }
            }
        }
    }
    props?.let { p -> PropertiesDialog(serverId, p) { props = null } }
    if (searching) {
        SearchDialog(serverId, m.path, onDismiss = { searching = false }) { hit ->
            searching = false
            if (hit.isDir) load(hit.path) else {
                load(parentOf(hit.path))
                if (isImage(hit.name)) onOpenImage(hit.path) else onOpenFile(hit.path, false)
            }
        }
    }
    if (bookmarks) {
        BookmarksSheet(serverId, onDismiss = { bookmarks = false }) { bookmarks = false; load(it) }
    }
}

private fun copyText(ctx: Context, text: String) {
    (ctx.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager).setPrimaryClip(ClipData.newPlainText("path", text))
    Toasts.show(I18n.t("copied"))
}

@Composable
private fun MenuItem(icon: ImageVector, label: String, danger: Boolean = false, onClick: () -> Unit) {
    val rx = LocalRx.current
    DropdownMenuItem(
        text = { Text(label, color = if (danger) rx.danger else rx.ink) },
        leadingIcon = { Icon(icon, null, tint = if (danger) rx.danger else rx.ink2) },
        onClick = onClick,
    )
}

/**
 * Typed path with folder suggestions: type "/var/l" and the folders of /var
 * starting with "l" appear; tap one (or Tab-like "→") to continue, Enter to go.
 */
@Composable
private fun PathEditor(serverId: Long, start: String, hidden: Boolean, onGo: (String) -> Unit, onCancel: () -> Unit) {
    val rx = LocalRx.current
    val initial = if (start.endsWith("/")) start else "$start/"
    var value by remember { mutableStateOf(TextFieldValue(initial, TextRange(initial.length))) }
    var suggestions by remember { mutableStateOf<List<String>>(emptyList()) }
    var loadingDir by remember { mutableStateOf(false) }
    val cache = remember { HashMap<String, List<String>>() }
    val focus = remember { FocusRequester() }
    BackHandler { onCancel() }
    LaunchedEffect(Unit) { focus.requestFocus() }

    LaunchedEffect(value.text) {
        val text = value.text
        if (!text.startsWith("/")) { suggestions = emptyList(); return@LaunchedEffect }
        val dir = text.substringBeforeLast('/').ifEmpty { "/" }
        val prefix = text.substringAfterLast('/')
        val names = cache[dir] ?: run {
            delay(180) // debounce typing
            loadingDir = true
            val r = try { Core.get<List<String>?>("Files", "CompleteDirs", serverId, dir, hidden || prefix.startsWith(".")) ?: emptyList() } catch (_: Exception) { emptyList() }
            loadingDir = false
            cache[dir] = r
            r
        }
        suggestions = names.filter { it.startsWith(prefix, ignoreCase = true) && it != prefix }
            .sortedWith(compareBy({ !it.startsWith(prefix) }, { it.lowercase() })).take(40)
    }
    fun accept(name: String) {
        val dir = value.text.substringBeforeLast('/')
        val next = "$dir/$name/"
        value = TextFieldValue(next, TextRange(next.length))
    }
    fun go() {
        val t = value.text.trim()
        if (t.isEmpty()) return
        onGo(if (t.length > 1) t.trimEnd('/') else t)
    }

    Column(Modifier.fillMaxWidth().background(rx.panel).padding(horizontal = 8.dp, vertical = 6.dp)) {
        CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
            OutlinedTextField(
                value = value,
                onValueChange = { value = it },
                singleLine = true,
                textStyle = MaterialTheme.typography.bodyMedium.copy(fontFamily = FontFamily.Monospace),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Go, autoCorrectEnabled = false),
                keyboardActions = KeyboardActions(onGo = { go() }),
                trailingIcon = {
                    Row {
                        if (loadingDir) CircularProgressIndicator(Modifier.size(18.dp).padding(top = 2.dp), strokeWidth = 2.dp, color = rx.ink3)
                        IconButton(onClick = onCancel) { Icon(Icons.Outlined.Close, I18n.t("cancel")) }
                    }
                },
                modifier = Modifier.fillMaxWidth().focusRequester(focus),
            )
        }
        if (suggestions.isNotEmpty()) {
            LazyColumn(Modifier.fillMaxWidth().heightIn(max = 260.dp).padding(top = 4.dp)) {
                items(suggestions) { name ->
                    Row(
                        Modifier.fillMaxWidth().clickable { accept(name) }.padding(horizontal = 10.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(Icons.Outlined.Folder, null, tint = rx.ink2, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(10.dp))
                        Ltr(name, mono = true, modifier = Modifier.weight(1f))
                    }
                }
            }
        }
        Row(Modifier.fillMaxWidth().padding(top = 4.dp), horizontalArrangement = Arrangement.End) {
            TextButton(onClick = onCancel) { Text(I18n.t("cancel")) }
            TextButton(onClick = { go() }) { Text(I18n.t("files.go")) }
        }
    }
}

@Composable
private fun SheetItem(icon: ImageVector, label: String, danger: Boolean = false, onClick: () -> Unit) {
    val rx = LocalRx.current
    Row(
        Modifier.fillMaxWidth().clickable(onClick = onClick).padding(horizontal = 20.dp, vertical = 13.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, null, tint = if (danger) rx.danger else rx.ink2, modifier = Modifier.size(22.dp))
        Spacer(Modifier.width(16.dp))
        Text(label, style = MaterialTheme.typography.bodyLarge, color = if (danger) rx.danger else rx.ink)
    }
}

@Composable
fun NameDialog(title: String, initial: String, onDismiss: () -> Unit, onOk: (String) -> Unit) {
    var v by remember { mutableStateOf(initial) }
    val valid = v.isNotBlank() && !v.contains('/') && v != "." && v != ".."
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = { OutlinedTextField(value = v, onValueChange = { v = it }, singleLine = true, label = { Text(I18n.t("files.name")) }, modifier = Modifier.fillMaxWidth()) },
        confirmButton = { TextButton(enabled = valid, onClick = { onOk(v.trim()) }) { Text(I18n.t("ok")) } },
        dismissButton = { TextButton(onClick = onDismiss) { Text(I18n.t("cancel")) } },
    )
}

/** chmod with octal input and a 3x3 grid of read/write/execute boxes. */
@Composable
private fun ChmodDialog(items: List<RemoteEntry>, onDismiss: () -> Unit, onOk: (String, Boolean) -> Unit) {
    val rx = LocalRx.current
    val first = items.firstOrNull()
    var bits by remember { mutableStateOf(((first?.perm?.toIntOrNull(8)) ?: 0b110_100_100) and 0x1FF) }
    var text by remember { mutableStateOf(bits.toString(8).padStart(3, '0')) }
    var recursive by remember { mutableStateOf(false) }
    val anyDir = items.any { it.isDir }
    val valid = Regex("^[0-7]{3,4}$").matches(text)
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(I18n.t("files.permissions")) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (items.size == 1) Ltr(first?.name ?: "", color = rx.ink3) else Text(I18n.t("files.selected", "n" to items.size), color = rx.ink3)
                CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                    Column {
                        Row(Modifier.fillMaxWidth()) {
                            Spacer(Modifier.width(64.dp))
                            listOf("r", "w", "x").forEach { Text(it, Modifier.width(48.dp), color = rx.ink3, style = MaterialTheme.typography.labelMedium) }
                        }
                        listOf(I18n.t("perm.owner") to 6, I18n.t("perm.group") to 3, I18n.t("perm.others") to 0).forEach { (label, shift) ->
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(label, Modifier.width(64.dp), style = MaterialTheme.typography.bodySmall)
                                for (b in 2 downTo 0) {
                                    val mask = 1 shl (shift + b)
                                    Box(Modifier.width(48.dp)) {
                                        Checkbox(checked = (bits and mask) != 0, onCheckedChange = {
                                            bits = if (it) bits or mask else bits and mask.inv()
                                            text = bits.toString(8).padStart(3, '0')
                                        })
                                    }
                                }
                            }
                        }
                    }
                    OutlinedTextField(
                        value = text,
                        onValueChange = { v ->
                            text = v.filter { it in '0'..'7' }.take(4)
                            text.toIntOrNull(8)?.let { bits = it and 0x1FF }
                        },
                        singleLine = true,
                        label = { Text(I18n.t("perm.octal")) },
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                if (anyDir) {
                    Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.clickable { recursive = !recursive }) {
                        Checkbox(checked = recursive, onCheckedChange = { recursive = it })
                        Text(I18n.t("perm.recursive"), style = MaterialTheme.typography.bodyMedium)
                    }
                }
            }
        },
        confirmButton = { TextButton(enabled = valid, onClick = { onOk(text, recursive) }) { Text(I18n.t("ok")) } },
        dismissButton = { TextButton(onClick = onDismiss) { Text(I18n.t("cancel")) } },
    )
}

@Composable
private fun PropertiesDialog(serverId: Long, path: String, onDismiss: () -> Unit) {
    val rx = LocalRx.current
    var p by remember { mutableStateOf<FileProperties?>(null) }
    var dirSize by remember { mutableStateOf<Long?>(null) }
    var sizing by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    LaunchedEffect(path) {
        p = try { Core.get<FileProperties>("Files", "Properties", serverId, path) } catch (e: Exception) { Toasts.error(e); onDismiss(); null }
    }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(I18n.t("files.properties")) },
        text = {
            val v = p
            if (v == null) {
                Box(Modifier.fillMaxWidth().height(80.dp), contentAlignment = Alignment.Center) { CircularProgressIndicator(color = rx.ink) }
            } else {
                Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    PropRow(I18n.t("files.name"), v.name)
                    PropRow(I18n.t("prop.path"), v.path, mono = true)
                    if (v.realPath.isNotBlank() && v.realPath != v.path) PropRow(I18n.t("prop.realPath"), v.realPath, mono = true)
                    if (v.isLink) PropRow(I18n.t("prop.link"), v.linkTarget, mono = true)
                    PropRow(I18n.t("prop.type"), v.description.ifBlank { v.mime })
                    if (v.isDir) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Column(Modifier.weight(1f)) {
                                Text(I18n.t("prop.size"), style = MaterialTheme.typography.labelMedium, color = rx.ink3)
                                Text(dirSize?.let { bytes(it) } ?: "—", style = MaterialTheme.typography.bodyMedium)
                            }
                            TextButton(enabled = !sizing, onClick = {
                                sizing = true
                                scope.launch {
                                    try { dirSize = (Core.call("Files", "DirSize", serverId, path) as JsonPrimitive).contentOrNull?.toLongOrNull() } catch (e: Exception) { Toasts.error(e) }
                                    sizing = false
                                }
                            }) { Text(if (sizing) I18n.t("loading") else I18n.t("prop.calc")) }
                        }
                    } else {
                        PropRow(I18n.t("prop.size"), bytes(v.size) + "  (" + I18n.num(v.size.toString()) + ")")
                    }
                    PropRow(I18n.t("prop.modified"), dateTime(v.modTime))
                    PropRow(I18n.t("files.permissions"), "${v.perm}  ${v.modeString}", mono = true)
                    PropRow(I18n.t("prop.owner"), "${v.owner.ifBlank { v.uid.toString() }}:${v.group.ifBlank { v.gid.toString() }}", mono = true)
                }
            }
        },
        confirmButton = { TextButton(onClick = onDismiss) { Text(I18n.t("close")) } },
    )
}

@Composable
fun PropRow(label: String, value: String, mono: Boolean = false) {
    val rx = LocalRx.current
    Column {
        Text(label, style = MaterialTheme.typography.labelMedium, color = rx.ink3)
        if (mono) Ltr(value, mono = true, maxLines = 4) else Text(value, style = MaterialTheme.typography.bodyMedium)
    }
}

@Composable
private fun SearchDialog(serverId: Long, root: String, onDismiss: () -> Unit, onPick: (SearchHit) -> Unit) {
    val rx = LocalRx.current
    val scope = rememberCoroutineScope()
    var pattern by remember { mutableStateOf("") }
    var recursive by remember { mutableStateOf(true) }
    var hits by remember { mutableStateOf<List<SearchHit>?>(null) }
    var busy by remember { mutableStateOf(false) }
    var job by remember { mutableStateOf<Job?>(null) }
    fun run() {
        if (pattern.isBlank()) return
        busy = true
        job?.cancel()
        job = scope.launch {
            hits = try { Core.get<List<SearchHit>?>("Files", "Search", serverId, root, pattern.trim(), recursive) ?: emptyList() } catch (e: Exception) { Toasts.error(e); null }
            busy = false
        }
    }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(I18n.t("files.search")) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Ltr(root, mono = true, color = rx.ink3)
                OutlinedTextField(
                    value = pattern, onValueChange = { pattern = it }, singleLine = true,
                    label = { Text(I18n.t("search.pattern")) },
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search, autoCorrectEnabled = false),
                    keyboardActions = KeyboardActions(onSearch = { run() }),
                    modifier = Modifier.fillMaxWidth(),
                )
                Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.clickable { recursive = !recursive }) {
                    Checkbox(checked = recursive, onCheckedChange = { recursive = it })
                    Text(I18n.t("search.recursive"), style = MaterialTheme.typography.bodyMedium)
                }
                if (busy) LinearProgressIndicator(Modifier.fillMaxWidth(), color = rx.ink, trackColor = rx.line)
                hits?.let { list ->
                    if (list.isEmpty()) Text(I18n.t("search.none"), color = rx.ink3)
                    else Text(I18n.t("search.count", "n" to list.size), style = MaterialTheme.typography.labelMedium, color = rx.ink3)
                    LazyColumn(Modifier.fillMaxWidth().heightIn(max = 320.dp)) {
                        items(list) { h ->
                            Row(Modifier.fillMaxWidth().clickable { onPick(h) }.padding(vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                                Icon(iconFor(h.name, h.isDir), null, tint = rx.ink2, modifier = Modifier.size(18.dp))
                                Spacer(Modifier.width(10.dp))
                                Column(Modifier.weight(1f)) {
                                    Ltr(h.name)
                                    Ltr(h.path, mono = true, color = rx.ink3)
                                }
                            }
                            HorizontalDivider(color = rx.line)
                        }
                    }
                }
            }
        },
        confirmButton = { TextButton(enabled = pattern.isNotBlank() && !busy, onClick = { run() }) { Text(I18n.t("files.search")) } },
        dismissButton = { TextButton(onClick = onDismiss) { Text(I18n.t("close")) } },
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun BookmarksSheet(serverId: Long, onDismiss: () -> Unit, onGo: (String) -> Unit) {
    val rx = LocalRx.current
    val scope = rememberCoroutineScope()
    var list by remember { mutableStateOf<List<Bookmark>?>(null) }
    var recent by remember { mutableStateOf<List<String>>(emptyList()) }
    suspend fun reload() {
        list = try { Core.get<List<Bookmark>?>("Files", "Bookmarks", serverId) ?: emptyList() } catch (e: Exception) { Toasts.error(e); emptyList() }
        recent = try { Core.get<List<String>?>("Files", "PathHistory", serverId) ?: emptyList() } catch (_: Exception) { emptyList() }
    }
    LaunchedEffect(Unit) { reload() }
    ModalBottomSheet(onDismissRequest = onDismiss, containerColor = rx.panel) {
        LazyColumn(Modifier.navigationBarsPadding().padding(bottom = 12.dp)) {
            item { Text(I18n.t("files.bookmarks"), style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(horizontal = 20.dp, vertical = 8.dp)) }
            val l = list
            if (l != null && l.isEmpty()) item { Text(I18n.t("files.noBookmarks"), color = rx.ink3, modifier = Modifier.padding(horizontal = 20.dp, vertical = 6.dp)) }
            items(l ?: emptyList()) { b ->
                Row(Modifier.fillMaxWidth().clickable { onGo(b.path) }.padding(start = 20.dp, end = 6.dp, top = 4.dp, bottom = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Outlined.Bookmark, null, tint = rx.ink2, modifier = Modifier.size(20.dp))
                    Spacer(Modifier.width(14.dp))
                    Column(Modifier.weight(1f)) {
                        Ltr(b.name)
                        Ltr(b.path, mono = true, color = rx.ink3)
                    }
                    IconButton(onClick = {
                        scope.launch {
                            try { Core.call("Files", "RemoveBookmark", b.id); reload() } catch (e: Exception) { Toasts.error(e) }
                        }
                    }) { Icon(Icons.Outlined.Close, I18n.t("delete"), tint = rx.ink3) }
                }
            }
            if (recent.isNotEmpty()) {
                item { Text(I18n.t("files.recent"), style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 16.dp, bottom = 6.dp)) }
                items(recent.take(20)) { p ->
                    Row(Modifier.fillMaxWidth().clickable { onGo(p) }.padding(horizontal = 20.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
                        Icon(Icons.Outlined.Folder, null, tint = rx.ink3, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(14.dp))
                        Ltr(p, mono = true, color = rx.ink2)
                    }
                }
            }
        }
    }
}

/** Copies picked documents into app storage so the core can upload (and resume) them. */
private fun copyForUpload(ctx: Context, uris: List<Uri>): List<String> {
    val batch = File(Core.uploadsDir, UUID.randomUUID().toString().take(8)).apply { mkdirs() }
    val out = mutableListOf<String>()
    val used = mutableSetOf<String>()
    for (u in uris) {
        var name = ctx.contentResolver.query(u, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
            if (c.moveToFirst()) c.getString(0) else null
        } ?: "file"
        name = name.replace('/', '_').replace('\u0000', '_').ifBlank { "file" }
        var candidate = name
        var n = 1
        while (!used.add(candidate)) {
            candidate = name.substringBeforeLast('.', name) + " ($n)" + (if (name.contains('.')) "." + name.substringAfterLast('.') else "")
            n++
        }
        val f = File(batch, candidate)
        ctx.contentResolver.openInputStream(u)?.use { input -> f.outputStream().use { input.copyTo(it, 1 shl 16) } }
        out.add(f.absolutePath)
    }
    return out
}
