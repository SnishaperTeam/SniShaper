package com.snishaper.android.webview

import org.json.JSONArray
import org.json.JSONObject
import org.json.JSONTokener

/**
 * Small helpers around `org.json` (bundled with Android, no extra dependency).
 *
 * Replies and events are **not** string-built into JavaScript anymore: the
 * payload is stored Kotlin-side and pulled by the page through the
 * `wails.takeMsg(ticket)` data channel (see `EngineBridge.postMessage`).
 * Only a constant script with a numeric ticket is ever executed, so no
 * page-supplied value can become code (code-scanning XSS / error-exposure
 * hardening).
 */
internal object JsonBridge {

    /** Quotes a string as a JavaScript/JSON string literal (quotes included). */
    fun quote(value: String): String = JSONObject.quote(value)

    /**
     * Serializes [value] into the JSON text that is embedded into the envelope.
     *
     * `String` values are quoted (they are plain text, e.g. the exported config
     * or the log buffer); `JSONObject` / `JSONArray` are inlined as JSON.
     */
    fun dataJson(value: Any?): String = when (value) {
        null -> "null"
        is JSONObject -> value.toString()
        is JSONArray -> value.toString()
        is String -> quote(value)
        is Boolean, is Int, is Long, is Short, is Byte, is Double, is Float -> value.toString()
        else -> quote(value.toString())
    }

    /** `{"ok":true,"data":<value>}` */
    fun successEnvelope(value: Any?): String = "{\"ok\":true,\"data\":" + dataJson(value) + "}"

    /** `{"ok":false,"error":"<message>"}` */
    fun errorEnvelope(message: String): String = "{\"ok\":false,\"error\":" + quote(message) + "}"

    /**
     * The reply payload the page pulls through `wails.takeMsg`:
     * `{"k":"r","i":callId,"e":envelope,"m":error}` where `e` is the envelope
     * *string* the runtime `JSON.parse`s (transport contract of
     * `window._wailsAndroidCallback(id, response, error)`) and `m` is the human
     * readable error (JSON null on success).
     */
    fun replyPayload(callId: String, envelope: String, error: String?): String =
        JSONObject()
            .put("k", "r")
            .put("i", callId)
            .put("e", envelope)
            .put("m", error ?: JSONObject.NULL)
            .toString()

    /**
     * The event payload: `{"k":"v","n":name,"d":<data>}`. [dataJson] must be
     * valid JSON — it is parsed here, so an invalid payload is dropped instead
     * of being spliced into a script. Returns null when it is not valid JSON.
     */
    fun eventPayload(name: String, dataJson: String): String? = runCatching {
        JSONObject()
            .put("k", "v")
            .put("n", name)
            .put("d", JSONTokener(dataJson).nextValue())
            .toString()
    }.getOrNull()
}

/** A call that cannot be served (unknown method, bad arguments, engine error). */
internal class BridgeException(message: String) : Exception(message)
