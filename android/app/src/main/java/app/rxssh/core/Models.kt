package app.rxssh.core

import kotlinx.serialization.Serializable

// Mirrors of the Go core's JSON types (only the fields the app uses).

@Serializable
data class Server(
    val id: Long = 0,
    val name: String = "",
    val host: String = "",
    val port: Int = 22,
    val username: String = "",
    val authMethod: String = "auto",
    val hasPassword: Boolean = false,
    val keyPath: String = "",
    val hasPrivateKey: Boolean = false,
    val hasPassphrase: Boolean = false,
    val groupId: Long = 0,
    val jumpServerId: Long = 0,
    val favorite: Boolean = false,
    val color: String = "",
    val icon: String = "",
    val notes: String = "",
    val keepAliveSec: Int = 0,
    val persistSession: String = "",
    val startupDir: String = "",
    val termType: String = "",
    val sort: Int = 0,
    val connectCount: Int = 0,
    val lastConnectedAt: Long = 0,
)

@Serializable
data class SecretInput(val action: String = "keep", val value: String = "")

@Serializable
data class RemoteEntry(
    val name: String = "",
    val path: String = "",
    val size: Long = 0,
    val mode: Long = 0,
    val perm: String = "",
    val isDir: Boolean = false,
    val isLink: Boolean = false,
    val linkTarget: String = "",
    val modTime: Long = 0,
    val owner: String = "",
    val group: String = "",
)

@Serializable
data class Listing(
    val path: String = "/",
    val parent: String = "/",
    val entries: List<RemoteEntry>? = null,
    val truncated: Boolean = false,
)

@Serializable
data class ItemResult(val path: String = "", val ok: Boolean = false, val error: String = "", val dest: String = "")

@Serializable
data class EnqueueOptions(val conflict: String = "rename", val verify: Boolean = false, val priority: Int = 0)

@Serializable
data class EnqueueResult(val batchId: String = "", val files: Int = 0, val folders: Int = 0, val bytes: Long = 0, val skipped: Int = 0)

@Serializable
data class TransferItem(
    val id: Long = 0,
    val batchLabel: String = "",
    val serverId: Long = 0,
    val direction: String = "",
    val isDir: Boolean = false,
    val src: String = "",
    val dst: String = "",
    val size: Long = 0,
    val confirmed: Long = 0,
    val status: String = "",
    val errorCode: String = "",
    val errorDetail: String = "",
    val sha256: String = "",
    val transferred: Long = 0,
    val speed: Long = 0,
    val eta: Long = -1,
    val phase: String = "",
)

@Serializable
data class TransferProgress(
    val id: Long = 0,
    val transferred: Long = 0,
    val size: Long = 0,
    val speed: Long = 0,
    val eta: Long = -1,
    val phase: String = "",
)

@Serializable
data class TransferDone(val kind: String = "", val item: TransferItem = TransferItem())

@Serializable
data class ArchiveTools(val extract: List<String>? = null, val create: List<String>? = null)

@Serializable
data class ArchiveEntry(val name: String = "", val size: Long = 0, val isDir: Boolean = false)

@Serializable
data class ArchivePreview(
    val entries: List<ArchiveEntry>? = null,
    val count: Int = 0,
    val size: Long = 0,
    val sizeKnown: Boolean = false,
    val truncated: Boolean = false,
)

@Serializable
data class ExtractRequest(val serverId: Long, val archive: String, val dest: String, val mode: String, val overwrite: Boolean)

@Serializable
data class CompressRequest(val serverId: Long, val paths: List<String>, val output: String, val format: String, val level: Int)

@Serializable
data class ArchiveProgress(
    val jobId: String = "",
    val percent: Int = -1,
    val phase: String? = null,
    val checked: Int? = null,
    val current: String? = null,
    val currentPct: Int? = null,
    val line: String? = null,
    val done: Boolean = false,
    val error: String? = null,
    val output: String? = null,
    val cancelled: Boolean = false,
    val cleaned: Boolean = false,
)

@Serializable
data class ConnStatus(val serverId: Long = 0, val lane: String = "", val state: String = "", val error: String = "", val latencyMs: Long = 0, val rttMs: Long = 0)

@Serializable
data class TermState(
    val state: String = "",
    val attempt: Int = 0,
    val nextInMs: Long = 0,
    val error: String = "",
    val exitCode: Int = 0,
    val reconnected: Boolean = false,
)

@Serializable
data class HostKeyPrompt(
    val id: String = "",
    val serverId: Long = 0,
    val host: String = "",
    val port: Int = 22,
    val keyType: String = "",
    val fingerprint: String = "",
    val otherKnown: Boolean = false,
)

@Serializable
data class SecretPrompt(
    val id: String = "",
    val serverId: Long = 0,
    val kind: String = "",
    val host: String = "",
    val user: String = "",
    val name: String = "",
    val instruction: String = "",
    val questions: List<String>? = null,
    val echo: List<Boolean>? = null,
)

@Serializable
data class PromptClosed(val id: String = "")

// ---------------------------------------------------------------- files (extra)

@Serializable
data class SearchHit(val path: String = "", val name: String = "", val isDir: Boolean = false, val size: Long = 0, val modTime: Long = 0)

@Serializable
data class FileProperties(
    val name: String = "",
    val path: String = "",
    val size: Long = 0,
    val mode: Long = 0,
    val perm: String = "",
    val modeString: String = "",
    val isDir: Boolean = false,
    val isLink: Boolean = false,
    val linkTarget: String = "",
    val modTime: Long = 0,
    val uid: Long = 0,
    val gid: Long = 0,
    val owner: String = "",
    val group: String = "",
    val realPath: String = "",
    val description: String = "",
    val mime: String = "",
)

@Serializable
data class Bookmark(val id: Long = 0, val serverId: Long = 0, val path: String = "", val name: String = "")

// ---------------------------------------------------------------- editor

@Serializable
data class EditorDocument(
    val path: String = "",
    val realPath: String = "",
    val content: String = "",
    val size: Long = 0,
    val modTime: Long = 0,
    val mode: Long = 0,
    val hash: String = "",
    val eol: String = "lf",
    val language: String = "",
    val readOnly: Boolean = false,
    val bom: Boolean = false,
)

@Serializable
data class SaveRequest(
    val serverId: Long,
    val path: String,
    val content: String,
    val baseHash: String,
    val baseMtime: Long,
    val force: Boolean,
    val backup: Boolean,
    val bom: Boolean,
)

@Serializable
data class SaveResult(val hash: String = "", val modTime: Long = 0, val size: Long = 0, val backup: String = "")

// ---------------------------------------------------------------- monitor

@Serializable
data class SystemInfo(
    val hostname: String = "",
    val os: String = "",
    val kernel: String = "",
    val arch: String = "",
    val cpuModel: String = "",
    val cores: Int = 0,
)

@Serializable
data class Disk(val mount: String = "", val fs: String = "", val total: Long = 0, val used: Long = 0, val free: Long = 0)

@Serializable
data class Snapshot(
    val at: Long = 0,
    val info: SystemInfo = SystemInfo(),
    val cpu: Double = 0.0,
    val memTotal: Long = 0,
    val memUsed: Long = 0,
    val memAvail: Long = 0,
    val swapTotal: Long = 0,
    val swapUsed: Long = 0,
    val load: List<Double>? = null,
    val uptime: Long = 0,
    val netRx: Long = 0,
    val netTx: Long = 0,
    val disks: List<Disk>? = null,
    val paused: Boolean = false,
    val error: String = "",
)

@Serializable
data class Process(
    val pid: Int = 0,
    val user: String = "",
    val cpu: Double = 0.0,
    val mem: Double = 0.0,
    val rss: Long = 0,
    val elapsed: String = "",
    val command: String = "",
    val args: String = "",
)

// ---------------------------------------------------------------- services

@Serializable
data class ServiceUnit(
    val name: String = "",
    val load: String = "",
    val active: String = "",
    val sub: String = "",
    val description: String = "",
    val enabled: String = "",
)

@Serializable
data class JournalEvent(val lines: List<String>? = null, val done: Boolean = false, val error: String = "")

// ---------------------------------------------------------------- tunnels

@Serializable
data class TunnelProfile(
    val id: Long = 0,
    val serverId: Long = 0,
    val name: String = "",
    val kind: String = "local",
    val bindHost: String = "127.0.0.1",
    val bindPort: Int = 0,
    val targetHost: String = "127.0.0.1",
    val targetPort: Int = 0,
    val autoStart: Boolean = false,
    val autoReconnect: Boolean = true,
)

@Serializable
data class TunnelStatus(
    val id: Long = 0,
    val state: String = "stopped",
    val error: String = "",
    val connections: Long = 0,
    val bytesIn: Long = 0,
    val bytesOut: Long = 0,
)

// ---------------------------------------------------------------- saved commands

@Serializable
data class CmdVariable(val name: String = "", val default: String = "")

@Serializable
data class SavedCommand(
    val id: Long = 0,
    val name: String = "",
    val description: String = "",
    val body: String = "",
    val categoryId: Long = 0,
    val favorite: Boolean = false,
    val pinned: Boolean = false,
    val confirm: Boolean = false,
    val runCount: Int = 0,
    val lastRunAt: Long = 0,
    val variables: List<CmdVariable>? = null,
    val dangerous: List<String>? = null,
)

@Serializable
data class Rendered(val text: String = "", val dangerous: List<String>? = null)

/** A background delete/copy/move/permission change (Files.StartOp). */
@Serializable
data class FileOpRequest(
    val serverId: Long,
    val op: String, // delete | copy | move | perm
    val paths: List<String>,
    val destDir: String = "",
    val policy: String = "",
    val mode: String = "",
    val owner: String = "",
    val recursive: Boolean = false,
)

/** "fileop:progress": done items out of total; the last event has finished = true. */
@Serializable
data class FileOpProgress(
    val id: String = "",
    val op: String = "",
    val serverId: Long = 0,
    val total: Int = 0,
    val done: Int = 0,
    val failed: Int = 0,
    val current: String? = null,
    val finished: Boolean = false,
    val cancelled: Boolean = false,
    val errors: List<ItemResult> = emptyList(),
)
