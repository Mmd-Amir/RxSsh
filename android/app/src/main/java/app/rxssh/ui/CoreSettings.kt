package app.rxssh.ui

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import app.rxssh.core.Core
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonObject

/**
 * The core's settings document (the same JSON the Windows app edits), read and
 * written by dotted path, e.g. "transfer.maxConcurrent".
 */
object CoreSettings {
    var doc by mutableStateOf<JsonObject?>(null)
        private set

    suspend fun load(): JsonObject? {
        try {
            doc = Core.call("App", "GetBootstrap").jsonObject["settings"]?.jsonObject
        } catch (e: Exception) {
            Toasts.error(e)
        }
        return doc
    }

    private fun find(path: String): JsonElement? {
        var cur: JsonElement? = doc
        for (part in path.split('.')) cur = (cur as? JsonObject)?.get(part) ?: return null
        return cur
    }

    fun bool(path: String, def: Boolean = false): Boolean = (find(path) as? JsonPrimitive)?.booleanOrNull ?: def
    fun int(path: String, def: Int = 0): Int = (find(path) as? JsonPrimitive)?.intOrNull ?: def
    fun str(path: String, def: String = ""): String = (find(path) as? JsonPrimitive)?.contentOrNull ?: def

    private fun with(obj: JsonObject, parts: List<String>, v: JsonElement): JsonObject {
        val head = parts.first()
        val next = if (parts.size == 1) v else with((obj[head] as? JsonObject) ?: JsonObject(emptyMap()), parts.drop(1), v)
        return JsonObject(obj + (head to next))
    }

    /** Changes one value and saves the whole document (the core validates and clamps it). */
    suspend fun set(path: String, v: Any) {
        val base = doc ?: load() ?: return
        val updated = with(base, path.split('.'), Core.toJson(v))
        doc = updated
        try {
            doc = Core.call("App", "SaveSettings", updated).jsonObject
        } catch (e: Exception) {
            doc = base
            Toasts.error(e)
        }
    }

    suspend fun reset() {
        try {
            doc = Core.call("App", "ResetSettings").jsonObject
        } catch (e: Exception) {
            Toasts.error(e)
        }
    }
}
