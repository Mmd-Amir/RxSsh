package app.rxssh.core

import android.content.Context
import app.rxssh.go.rxcore.Listener
import app.rxssh.go.rxcore.Rxcore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.decodeFromJsonElement
import kotlinx.serialization.json.encodeToJsonElement
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import java.io.File
import java.util.concurrent.atomic.AtomicBoolean

/** One backend event: name (e.g. "archive:progress") and its JSON payload. */
data class CoreEvent(val name: String, val payload: String)

/**
 * Error from the Go core. [raw] is the wire JSON {code, detail, params}.
 */
class CoreException(raw: String) : Exception(raw) {
    val code: String
    val detail: String
    val params: Map<String, String>

    init {
        var c = "internal"
        var d = raw
        var p = emptyMap<String, String>()
        try {
            val o = Core.json.parseToJsonElement(raw).jsonObject
            c = o["code"]?.jsonPrimitive?.contentOrNull ?: "internal"
            d = o["detail"]?.jsonPrimitive?.contentOrNull ?: ""
            p = (o["params"] as? JsonObject)?.mapValues { it.value.jsonPrimitive.contentOrNull ?: "" } ?: emptyMap()
        } catch (_: Exception) {
        }
        code = c
        detail = d
        params = p
    }
}

/**
 * Bridge to the shared RX SSH core (Go). Every call goes through
 * Rxcore.call(service, method, argsJSON), the same binding methods the
 * Windows app uses, so both apps share one implementation.
 */
object Core {
    val json = Json {
        ignoreUnknownKeys = true
        explicitNulls = false
        encodeDefaults = true
        coerceInputValues = true
    }

    private val _events = MutableSharedFlow<CoreEvent>(extraBufferCapacity = 8192, onBufferOverflow = BufferOverflow.DROP_OLDEST)
    val events: SharedFlow<CoreEvent> = _events

    /** Long-lived scope for fire-and-forget calls and app-wide listeners. */
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    lateinit var app: Context
        private set
    lateinit var downloadsDir: File
        private set
    lateinit var uploadsDir: File
        private set

    private val started = AtomicBoolean(false)
    @Volatile var startError: String? = null
        private set

    fun init(ctx: Context) {
        app = ctx.applicationContext
        downloadsDir = File(app.filesDir, "downloads").apply { mkdirs() }
        uploadsDir = File(app.filesDir, "uploads").apply { mkdirs() }
    }

    /** Starts the core once per process (blocking; call off the main thread). */
    fun start(): Boolean {
        if (started.get()) return true
        synchronized(this) {
            if (started.get()) return true
            return try {
                val key = VaultKey.get(app)
                Rxcore.start(File(app.filesDir, "core").absolutePath, key, object : Listener {
                    override fun onEvent(name: String, payload: String) {
                        _events.tryEmit(CoreEvent(name, payload))
                    }
                })
                key.fill(0)
                started.set(true)
                Downloads.watch()
                true
            } catch (e: Exception) {
                startError = e.message ?: e.toString()
                false
            }
        }
    }

    val isStarted: Boolean get() = started.get()

    fun version(): String = try { Rxcore.version() } catch (_: Throwable) { "" }

    /** Calls service.method with JSON-encodable arguments; throws CoreException. */
    suspend fun call(service: String, method: String, vararg args: Any?): JsonElement = withContext(Dispatchers.IO) {
        callBlocking(service, method, *args)
    }

    fun callBlocking(service: String, method: String, vararg args: Any?): JsonElement {
        val arr = JsonArray(args.map { toJson(it) })
        val out = Rxcore.call(service, method, arr.toString())
        val obj = json.parseToJsonElement(out).jsonObject
        if (obj["ok"]?.jsonPrimitive?.boolean == true) return obj["result"] ?: JsonNull
        throw CoreException(obj["error"]?.jsonPrimitive?.contentOrNull ?: "")
    }

    /** Fire-and-forget call (errors are ignored). */
    fun fire(service: String, method: String, vararg args: Any?) {
        scope.launch {
            try {
                callBlocking(service, method, *args)
            } catch (_: Exception) {
            }
        }
    }

    suspend inline fun <reified T> get(service: String, method: String, vararg args: Any?): T =
        json.decodeFromJsonElement(call(service, method, *args))

    inline fun <reified T> decode(payload: String): T = json.decodeFromString(payload)

    inline fun <reified T> encode(v: T): JsonElement = json.encodeToJsonElement(v)

    fun toJson(v: Any?): JsonElement = when (v) {
        null -> JsonNull
        is JsonElement -> v
        is String -> JsonPrimitive(v)
        is Number -> JsonPrimitive(v)
        is Boolean -> JsonPrimitive(v)
        is Collection<*> -> JsonArray(v.map { toJson(it) })
        is Map<*, *> -> JsonObject(v.entries.associate { it.key.toString() to toJson(it.value) })
        is Array<*> -> JsonArray(v.map { toJson(it) })
        else -> throw IllegalArgumentException("cannot encode ${v::class.java}")
    }
}

/** Runs [block] on the IO dispatcher. */
suspend fun <T> io(block: suspend () -> T): T = withContext(Dispatchers.IO) { block() }
