package com.snishaper.android.webview

import android.util.Log
import android.webkit.WebView
import com.snishaper.android.core.SnishaperEngine
import com.snishaper.core.mobile.App
import kotlinx.coroutines.runBlocking
import org.json.JSONArray
import org.json.JSONObject
import java.util.concurrent.atomic.AtomicInteger

/**
 * Serves the desktop frontend's `Call.ByName("snishaper/app.App.<Name>")` calls
 * on top of the gomobile AAR (full desktop feature surface).
 *
 * ## Transport contract
 * Verified against `@wailsio/runtime/dist/runtime.js`:
 *
 *  * The runtime detects `window.wails.invokeAsync` and installs its Android
 *    transport, so the frontend keeps using the stock `Call` / `Events` API.
 *  * A bound-method call arrives as
 *    `invokeAsync(id, JSON.stringify({object, method, windowName, args, clientId}))`
 *    with `object = 0` (objectNames.Call), `method = 0` (CallBinding) and
 *    `args = [{"call-id": id, "methodName": "snishaper/app.App.Foo", "args": [...]}]`.
 *  * The reply is `window._wailsAndroidCallback(id, "<envelope json>", null)`
 *    where the envelope is `{"ok":true,"data":<value>}` — transported as a
 *    *string* because the runtime calls `JSON.parse` on it.
 *  * Replies and events are never spliced into the executed script: a constant
 *    delivery script pulls each payload by numeric ticket through the
 *    `wails.takeMsg(ticket)` data channel, so page-supplied strings (call ids,
 *    method names, error messages) cannot become code.
 *
 * ## Why JSON passthrough
 * The desktop app binds Go structs directly (`proxy.SiteGroup`, `proxy.TUNConfig`,
 * …), and the gomobile wrapper exposes the very same structs through its `*JSON`
 * methods. Forwarding those JSON strings untouched guarantees the frontend sees
 * exactly the shapes the desktop build produces, including fields the old
 * Compose UI never needed. Re-encoding through `Models.kt` would silently drop
 * them.
 *
 * ## CA
 * The certificate surface mirrors the desktop binding names. `InstallCA`
 * publishes the generated root into the Android system trust store via root
 * su (see snishaper-core certmanager); the status/JSON payloads keep the
 * desktop shapes. `OpenCAFile` / `OpenCertDir` stay desktop-only (no file
 * manager on Android) and are not dispatched.
 */
internal class EngineBridge(private val webView: WebView) {

    private companion object {
        const val TAG = SnishaperEngine.LOG_TAG
        const val BINDING_PREFIX = "snishaper/app.App."

        // objectNames.Call -> CallBinding
        const val OBJECT_CALL = 0
        const val METHOD_CALL_BINDING = 0
        // objectNames.CancelCall / objectNames.Events
        const val OBJECT_CANCEL_CALL = 10
        const val OBJECT_EVENTS = 3

        // Long network calls (release check, APK download): they run on their
        // own worker so a slow mirror cannot stall the shared bridge thread.
        val UPDATER_METHODS = setOf("CheckUpdate", "DownloadUpdateAsset")

        // Cap for undelivered payloads: the delivery script normally consumes
        // each ticket immediately; the cap only bounds the leak when the page
        // is not running JavaScript (paused timers, crashed renderer).
        const val MAX_PENDING_MESSAGES = 256

        // Executed verbatim except for the numeric ticket. Pulls the payload
        // through the wails.takeMsg data channel and dispatches it; the guards
        // mirror the previous inline scripts (page not ready -> not delivered).
        const val DELIVERY_SCRIPT_HEAD =
            "(function(){var w=window.wails;if(!w||!w.takeMsg){return;}" +
                "var p;try{p=JSON.parse(w.takeMsg("
        const val DELIVERY_SCRIPT_TAIL =
            "))}catch(x){return;}" +
                "if(!p){return;}" +
                "if(p.k==='r'){if(window._wailsAndroidCallback){window._wailsAndroidCallback(p.i,p.e,p.m);}return;}" +
                "if(p.k==='v'){var d={name:p.n,data:p.d};" +
                "try{if(window._wails&&typeof window._wails.dispatchWailsEvent==='function'){window._wails.dispatchWailsEvent(d);}}catch(x){}" +
                "try{window.dispatchEvent(new CustomEvent('wails:event',{detail:d}));}catch(x){}}})();"
    }

    /** Ticket -> pending payload, consumed by the delivery script. */
    private val pendingMessages = LinkedHashMap<Int, String>()
    private val messageTicket = AtomicInteger()

    // ------------------------------------------------------------------
    // Entry point (called from the @JavascriptInterface on the JS thread)
    // ------------------------------------------------------------------

    fun handle(callId: String, payload: String) {
        val request = runCatching { JSONObject(payload) }.getOrNull()
        if (request == null) {
            reply(callId, error = "malformed bridge payload")
            return
        }

        val objectId = request.optInt("object", -1)
        val methodId = request.optInt("method", -1)

        // Calls that carry no engine work: settle them so the JS promise does
        // not leak, exactly like a successful no-op on the desktop side.
        if ((objectId != OBJECT_CALL) || (methodId != METHOD_CALL_BINDING)) {
            if ((objectId != OBJECT_CANCEL_CALL) && (objectId != OBJECT_EVENTS)) {
                Log.w(TAG, "bridge: unsupported runtime object=$objectId method=$methodId")
            }
            reply(callId, value = null)
            return
        }

        // The runtime version in the bundle sends the call descriptor as the
        // `args` node directly; older builds wrapped it as `args[0]`.
        // Accept both shapes.
        val argsNode = request.opt("args")
        val descriptor = (argsNode as? JSONObject) ?: (argsNode as? JSONArray)?.optJSONObject(0)
        if (descriptor == null) {
            reply(callId, error = "bridge payload has no call descriptor")
            return
        }

        val rawName = descriptor.optString("methodName", "")
        val name = rawName.removePrefix(BINDING_PREFIX).ifBlank { rawName }
        val args = descriptor.optJSONArray("args") ?: JSONArray()

        // In-app updater: check/download are long network operations; a full
        // APK download on the shared worker would freeze every bridge call
        // (Dashboard polls, log tailing, ...) for minutes.
        if (name in UPDATER_METHODS) {
            UpdateWorker.run(
                onResult = { value -> reply(callId, value = value) },
                onError = { message ->
                    Log.e(TAG, "bridge: $name failed: $message")
                    reply(callId, error = message)
                },
            ) {
                dispatchUpdater(name, Args(args))
            }
            return
        }

        EngineWorker.run(
            onResult = { value -> reply(callId, value = value) },
            onError = { message ->
                Log.e(TAG, "bridge: $name failed: $message")
                reply(callId, error = message)
            },
        ) {
            dispatch(name, Args(args))
        }
    }

    // ------------------------------------------------------------------
    // Reply
    // ------------------------------------------------------------------

    private fun reply(callId: String, value: Any? = null, error: String? = null) {
        val envelope =
            if (error != null) JsonBridge.errorEnvelope(error) else JsonBridge.successEnvelope(value)
        postMessage(JsonBridge.replyPayload(callId, envelope, error))
    }

    /** Called by the `wails.takeMsg(ticket)` bridge method on the JS thread. */
    fun takeMessage(ticket: Int): String? = synchronized(pendingMessages) {
        pendingMessages.remove(ticket)
    }

    private fun storeMessage(payload: String): Int = synchronized(pendingMessages) {
        val ticket = messageTicket.incrementAndGet()
        pendingMessages[ticket] = payload
        while (pendingMessages.size > MAX_PENDING_MESSAGES) {
            val eldest = pendingMessages.keys.iterator()
            if (!eldest.hasNext()) break
            eldest.next()
            eldest.remove()
        }
        ticket
    }

    /**
     * Delivers one payload (JSON text) to the page.
     *
     * Only this constant script plus a numeric ticket is executed; the payload
     * itself travels as the `wails.takeMsg` return value, i.e. as data. No
     * page-supplied string (call id, method name, error message) can become
     * executable code.
     */
    private fun postMessage(payload: String) {
        val ticket = storeMessage(payload)
        webView.post {
            runCatching {
                webView.evaluateJavascript(DELIVERY_SCRIPT_HEAD + ticket + DELIVERY_SCRIPT_TAIL, null)
            }.onFailure { takeMessage(ticket) }
        }
    }

    /** Dispatches a Wails event to the page (dataJson must be serialized JSON). */
    fun emit(name: String, dataJson: String) {
        val payload = JsonBridge.eventPayload(name, dataJson)
        if (payload == null) {
            Log.w(TAG, "bridge: dropped non-JSON payload for event $name")
            return
        }
        postMessage(payload)
    }

    // ------------------------------------------------------------------
    // Method routing
    // ------------------------------------------------------------------

    /**
     * Executes one bridge call. Runs on a background thread.
     *
     * JSON-returning gomobile methods are parsed here so the JS side receives a
     * real JSON value (not a doubly-encoded string). Methods whose desktop
     * counterpart returns a plain string (e.g. `ExportConfig`, `FetchECHConfig`,
     * `GetRecentLogs`) keep returning a string.
     */
    // `getIPv6Available()` has no synthesized Kotlin property (gomobile naming),
    // so the property-access inspection is a false positive here.
    @Suppress("UsePropertyAccessSyntax")
    private fun dispatch(name: String, a: Args): Any? = withApp { app ->
        when (name) {
            // ---- proxy lifecycle -------------------------------------
            "StartProxy" -> { app.startProxy(); null }
            "StopProxy" -> { app.stopProxy(); null }
            "IsProxyRunning" -> app.isProxyRunning
            "GetListenPort" -> JSONObject(app.statusJSON).optInt("listenPort", 0)
            "SetListenPort" -> { app.setListenPort(a.int(0)); null }
            "GetListenAddress" -> app.getListenAddress()
            "SetListenAddress" -> { app.setListenAddress(a.string(0)); null }
            "GetProxyMode" -> app.proxyMode
            "GetStats" -> parse(app.statsJSON)

            // ---- notices (SnishaperDroid announcement channel) ------
            "GetNotices" -> parse(app.getNoticesJSON(a.bool(0)))

            // ---- status / logs ---------------------------------------
            "GetIPv6Available" -> app.getIPv6Available()
            "RefreshIPv6Check" -> app.refreshIPv6Check()
            "GetRecentLogs" -> app.getRecentLogs(a.int(0, 500).takeIf { it > 0 } ?: 500)
            "ClearLogs" -> { app.clearLogs(); null }
            // Logs live in the in-memory ring buffer only; the capture toggle
            // just drives the UI state machine (no file capture on Android).
            "IsLogCaptureEnabled" -> false
            "StartLogCapture" -> null
            "StopLogCapture" -> null

            // ---- site groups -----------------------------------------
            "GetSiteGroups" -> parse(app.getSiteGroupsJSON())
            "AddSiteGroup" -> app.addSiteGroupJSON(a.obj(0).toString())
            "UpdateSiteGroup" -> { app.updateSiteGroupJSON(a.obj(0).toString()); null }
            "DeleteSiteGroup" -> { app.deleteSiteGroup(a.string(0)); null }

            // ---- upstreams -------------------------------------------
            "GetRulesLayerInfo" -> parse(app.getRulesLayerInfoJSON())
            "RevertSiteGroupToUpstream" -> { app.revertSiteGroupToUpstream(a.string(0)); null }

            // ---- upstreams (config) ----------------------------------
            "GetUpstreams" -> parse(app.getUpstreamsJSON())
            "AddUpstream" -> { app.addUpstreamJSON(a.obj(0).toString()); null }
            "UpdateUpstream" -> { app.updateUpstreamJSON(a.obj(0).toString()); null }
            "DeleteUpstream" -> { app.deleteUpstream(a.string(0)); null }
            "RevertUpstreamConfigToUpstream" -> { app.revertUpstreamConfigToUpstream(a.string(0)); null }

            // ---- DNS -------------------------------------------------
            "GetDNSNodes" -> parse(app.getDNSNodesJSON())
            "AddDNSNode" -> app.addDNSNodeJSON(a.obj(0).toString())
            "UpdateDNSNode" -> { app.updateDNSNodeJSON(a.obj(0).toString()); null }
            "DeleteDNSNode" -> { app.deleteDNSNode(a.string(0)); null }
            "SetDNSNodePriority" -> { app.setDNSNodePriority(a.string(0), a.int(1)); null }
            "TestDNSNode" -> parse(app.testDNSNode(a.string(0)))

            // ---- ECH -------------------------------------------------
            "GetECHProfiles" -> parse(app.getECHProfilesJSON())
            "UpsertECHProfile" -> { app.upsertECHProfileJSON(a.obj(0).toString()); null }
            "DeleteECHProfile" -> { app.deleteECHProfile(a.string(0)); null }
            "FetchECHConfig" -> app.fetchECHConfigJSON(a.string(0), a.string(1))

            // ---- NAT64 -----------------------------------------------
            "GetNAT64Profiles" -> parse(app.getNAT64ProfilesJSON())
            "AddNAT64Profile" -> app.addNAT64ProfileJSON(a.obj(0).toString())
            "UpdateNAT64Profile" -> { app.updateNAT64ProfileJSON(a.obj(0).toString()); null }
            "DeleteNAT64Profile" -> { app.deleteNAT64Profile(a.string(0)); null }
            "TestNAT64Profile" -> parse(app.testNAT64Profile(a.string(0)))

            // ---- fragment / TUN / Cloudflare -------------------------

            "GetFragmentConfig" -> parse(app.getFragmentConfigJSON())
            "SetFragmentConfig" -> { app.setFragmentConfigJSON(a.obj(0).toString()); null }
            "ResetFragmentConfig" -> { app.resetFragmentConfig(); null }

            "GetTUNConfig" -> parse(app.getTUNConfigJSON())
            "UpdateTUNConfig" -> { app.updateTUNConfigJSON(a.obj(0).toString()); null }
            "GetTUNStatus" -> parse(app.getTUNStatusJSON())

            // ---- TUN lifecycle (Android VpnService) -------------------
            // Start: consent already granted -> start the service directly;
            // otherwise hand the consent intent to the host activity, the
            // frontend polls GetTUNStatus until the tunnel is actually up.
            "StartTUN" -> {
                val context = webView.context
                val consent = com.snishaper.android.vpn.VpnInstaller.prepare(context)
                if (consent == null) {
                    // minSdk 24: ContextCompat falls back to startService below API 26
                    androidx.core.content.ContextCompat.startForegroundService(
                        context,
                        android.content.Intent(context, com.snishaper.android.vpn.TunVpnService::class.java),
                    )
                    "started"
                } else {
                    val activity = (context as? MainWebViewActivity)
                        ?: throw BridgeException("VPN consent requires the main activity")
                    activity.requestVpnConsent(consent)
                    "consent"
                }
            }
            "StopTUN" -> {
                val context = webView.context
                context.startService(
                    android.content.Intent(context, com.snishaper.android.vpn.TunVpnService::class.java)
                        .setAction(com.snishaper.android.vpn.TunVpnService.ACTION_STOP),
                )
                "stopped"
            }

            "GetCloudflareConfig" -> parse(app.getCloudflareConfigJSON())
            "UpdateCloudflareConfig" -> { app.updateCloudflareConfigJSON(a.obj(0).toString()); null }
            "GetCloudflareIPStats" -> parse(app.getCloudflareIPStatsJSON())
            "ForceFetchCloudflareIPs" -> { app.forceFetchCloudflareIPs(); null }
            "TriggerCFHealthCheck" -> { app.triggerCFHealthCheck(); null }
            "RemoveInvalidCFIPs" -> { app.removeInvalidCFIPs(); null }

            // ---- routing (Android: read-only status) -----------------
            "GetAutoRoutingStatus" -> parse(app.getAutoRoutingStatusJSON())
            "GetAutoRoutingConfig" -> parse(app.getAutoRoutingConfigJSON())
            "UpdateAutoRoutingConfig" -> { app.updateAutoRoutingConfigJSON(a.obj(0).toString()); null }

            // ---- subscriptions (shared frontend page) ----------------
            "GetSubscriptions" -> parse(app.getSubscriptionsJSON())
            "AddSubscription" -> parse(app.addSubscriptionJSON(a.string(0), a.string(1)))
            "UpdateSubscription" -> parse(app.updateSubscriptionJSON(a.string(0)))
            "DeleteSubscription" -> { app.deleteSubscription(a.string(0)); null }
            "ActivateSubscription" -> { app.activateSubscription(a.string(0)); null }
            "SelectSubscriptionNode" -> { app.selectSubscriptionNode(a.string(0), a.string(1), a.string(2)); null }
            "GetActiveSubscriptionID" -> app.getActiveSubscriptionID()
            "TestSubscriptionNodeByID" -> app.testSubscriptionNodeByID(a.string(0), a.string(1))
            "TestServiceLatency" -> app.testServiceLatency(a.string(0))

            // ---- evolution -------------------------------------------
            "StartEvolutionTest" -> {
                app.startEvolutionTest(a.stringList(0).toString(), a.bool(1), a.stringList(2).toString(), a.stringList(3).toString())
                parse(app.getEvolutionStatusJSON())
            }
            "StopEvolutionTest" -> { app.stopEvolutionTest(); null }
            "GetEvolutionTestStatus" -> parse(app.getEvolutionStatusJSON())
            "ApplyEvolutionRule" -> { app.applyEvolutionRule(a.string(0)); null }
            "ResolveEvolutionIPs" -> parse(app.resolveEvolutionIPsJSON(a.stringList(0).toString(), a.bool(1)))

            // ---- CA (certmanager) ------------------------------------
            "InstallCA" -> { app.installCA(); null }
            "RegenerateCert" -> { app.regenerateCert(); null }
            "UninstallCert" -> { app.uninstallCert(a.string(0)); null }
            "GetCAInstallStatus" -> parse(app.getCAInstallStatusJSON())
            "GetInstalledCerts" -> parse(app.getInstalledCertsJSON())
            // Desktop bindings return the PEM string verbatim.
            "GetCACertPEM" -> app.getCACertPEM()
            // Issue #19: exports must land in a user-chosen directory (SAF),
            // not the app sandbox. The system picker opens; the outcome toast
            // comes from the snishaper:cert-export event.
            "ExportCACert" -> {
                val pem = app.getCACertPEM()
                if (pem.isBlank()) throw BridgeException("no CA certificate to export")
                val activity = (webView.context as? MainWebViewActivity)
                    ?: throw BridgeException("certificate export requires the main activity")
                if (!activity.requestCertExport(pem.toByteArray())) {
                    throw BridgeException("could not open the system file picker")
                }
                "exporting"
            }

            // ---- migration session service ---------------------------
            "GetMigrationServer" -> settings(app).optString("migration_server", "")
            "SetMigrationServer" -> { patchSettings(app) { it.put("migration_server", a.string(0)) }; null }
            "TestMigration" -> app.testMigration(a.string(0))

            // ---- import / export -------------------------------------
            // Desktop `ExportConfig` returns a JSON *string*: keep that shape.
            "ExportConfig" -> app.exportConfigJSON()
            "ImportConfigWithSummary" -> parse(app.importConfigWithSummaryJSON(a.string(0)))

            // ---- settings --------------------------------------------
            // Always read fresh from the engine: the desktop frontend fires
            // several Set* calls in one burst, and a cached snapshot would
            // revert earlier keys in the same burst.
            "GetLanguage" -> settings(app).optString("language", "")
            "SetLanguage" -> { patchSettings(app) { it.put("language", a.string(0)) }; null }
            "GetTheme" -> settings(app).optString("theme", "")
            "SetTheme" -> { patchSettings(app) { it.put("theme", a.string(0)) }; null }
            "GetAppearanceMode" -> settings(app).optString("appearance_mode", "")
            "SetAppearanceMode" -> { patchSettings(app) { it.put("appearance_mode", a.string(0)) }; null }
            "GetAutoUpdateRules" -> settings(app).optBoolean("auto_update_rules", false)
            "SetAutoUpdateRules" -> { patchSettings(app) { it.put("auto_update_rules", a.bool(0)) }; null }
            "UpdateRules" -> { app.forceFetchCloudflareIPs(); null }

            // ---- first-launch tutorial (settings-backed) ------------
            "GetTutorialDone" -> settings(app).optBoolean("tutorial_done", false)
            "SetTutorialDone" -> { patchSettings(app) { it.put("tutorial_done", true) }; null }

            // ---- external links --------------------------------------
            "OpenURL" -> {
                val intent = android.content.Intent(
                        android.content.Intent.ACTION_VIEW,
                        android.net.Uri.parse(a.string(0)),
                    ).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK)
                runCatching { webView.context.startActivity(intent) }
                    .onFailure { Log.w(TAG, "bridge: OpenURL failed: ${it.message}") }
                null
            }

            // ---- live connections / rule explanation -----------------
            "GetActiveConnections" -> parse(app.getActiveConnectionsJSON())
            "ExplainMatch" -> parse(app.explainMatchJSON(a.string(0), a.string(1)))

            // ---- named IP pools --------------------------------------
            "GetIPPools" -> parse(app.getIPPoolsJSON())
            "UpdateIPPools" -> { app.updateIPPoolsJSON(a.json(0)); null }
            "GetIPPoolStats" -> parse(app.getIPPoolStatsJSON(a.string(0)))
            "ForceFetchIPPoolIPs" -> parse(app.forceFetchIPPoolIPsJSON(a.string(0)))
            "RefreshIPPool" -> { app.refreshIPPoolJSON(a.string(0)); null }
            "RemoveInvalidIPPoolIPs" -> app.removeInvalidIPPoolIPsJSON(a.string(0))
            "TriggerIPPoolHealthCheck" -> { app.triggerIPPoolHealthCheckJSON(a.string(0)); null }

            // ---- configuration profiles ------------------------------
            "ListProfiles" -> parse(app.listProfilesJSON())
            "GetActiveProfile" -> app.activeProfileJSON
            "CreateProfile" -> parse(app.createProfileJSON(a.string(0)))
            "RenameProfile" -> { app.renameProfileJSON(a.string(0), a.string(1)); null }
            "DuplicateProfile" -> { app.duplicateProfileJSON(a.string(0), a.string(1)); null }
            "SwitchProfile" -> { app.switchProfileJSON(a.string(0)); null }
            "DeleteProfile" -> { app.deleteProfileJSON(a.string(0)); null }
            // Desktop parity: export returns a file path, Reveal opens it.
            // Android: the bundle is written to the cache, Reveal shares it.
            "ExportProfile" ->
                FileExporter.saveToCache(
                        webView.context,
                        "profile-${a.string(0)}.json",
                        app.exportProfileJSON(a.string(0)).toByteArray(),
                    ).absolutePath
            "RevealProfileExport" -> {
                val path = a.string(0)
                if (!FileExporter.sharePath(webView.context, path, FileExporter.mimeFor(path))) {
                    throw BridgeException("profile export not found: $path")
                }
                null
            }
            "ImportProfile" -> parse(app.importProfileJSON(a.string(0)))
            "ImportRulesAsProfile" -> parse(app.importRulesAsProfileJSON(a.string(0), a.string(1)))

            // ---- diagnostics / file export ---------------------------
            "GetLastMigrationReport" -> parse(app.lastMigrationReportJSON)
            // Desktop flow: export returns the zip path, Reveal opens it.
            // Android: Reveal triggers the SAF share.
            "ExportDiagnostics" -> app.exportDiagnosticsJSON()
            "RevealDiagnosticsExport" -> {
                val path = a.string(0)
                if (!FileExporter.sharePath(webView.context, path, "application/zip")) {
                    throw BridgeException("diagnostics export not found: $path")
                }
                null
            }
            "SaveFile" -> {
                val name = a.string(0)
                val file = FileExporter.saveToCache(webView.context, name, a.string(1).toByteArray())
                FileExporter.sharePath(webView.context, file.absolutePath, FileExporter.mimeFor(name))
                name
            }

            "GetAppVersion" -> appVersion()
            "GetBuildInfo" -> parse(app.buildInfoJSON)

            // ---- in-app update ----------------------------------------
            // Install/pending are quick local operations and stay on the
            // shared worker; CheckUpdate/DownloadUpdateAsset run on
            // UpdateWorker (see handle).
            "InstallUpdateAsset" -> { ApkUpdater.install(webView.context, a.string(0)); null }
            "GetPendingUpdate" -> ApkUpdater.pendingPath(webView.context)
            // Runs on the shared worker while the download blocks UpdateWorker,
            // so a cancel from the download dock is never queued behind it.
            "CancelUpdateDownload" -> { ApkUpdater.cancelActiveDownload(); null }

            // ---- download source (Settings page, shared with the updater)
            "GetDownloadSource" -> app.getDownloadSource()
            "SetDownloadSource" -> { app.setDownloadSource(a.string(0)); null }
            "GetCustomDownloadSource" -> app.getCustomDownloadSource()
            "SetCustomDownloadSource" -> { app.setCustomDownloadSource(a.string(0)); null }

            else -> throw BridgeException("unsupported Android bridge method: $name")
        }
    }

    /**
     * Updater calls on the dedicated worker thread; mirrors the desktop
     * bindings in app/app_update.go. The download order follows the Settings
     * "download source" (gomobile Get/SetDownloadSource).
     */
    private fun dispatchUpdater(name: String, a: Args): Any? = when (name) {
        "CheckUpdate" -> ApkUpdater.checkUpdate(webView.context, appVersion())
        "DownloadUpdateAsset" -> {
            val app = withApp { it }
            ApkUpdater.download(
                webView.context,
                emit = { event, data -> emit(event, data) },
                source = app.getDownloadSource(),
                customSource = app.getCustomDownloadSource(),
                assetURL = a.string(0),
            )
        }
        else -> throw BridgeException("unsupported updater method: $name")
    }

    // ------------------------------------------------------------------
    // Engine access helpers
    // ------------------------------------------------------------------

    /** Runs [block] with the live gomobile `App` on the IO dispatcher. */
    private fun <T> withApp(block: (App) -> T): T = runBlocking {
        SnishaperEngine.withApp { app -> block(app) }
    }

    /** Reads the live settings document from the engine (never cached). */
    private fun settings(app: App): JSONObject =
        runCatching { JSONObject(app.getSettingsJSON()) }.getOrElse { JSONObject() }

    /**
     * Applies a single settings key. `UpdateSettingsJSON` replaces every section
     * it receives, so the complete current document is read fresh, patched and
     * sent back.
     */
    private fun patchSettings(app: App, edit: (JSONObject) -> Unit) {
        val current = settings(app)
        edit(current)
        app.updateSettingsJSON(current.toString())
    }

    private fun appVersion(): String =
        runCatching {
            webView.context.packageManager
                .getPackageInfo(webView.context.packageName, 0)
                .versionName ?: ""
        }.getOrDefault("")

    /** Parses a gomobile JSON payload into a real JSON value for the envelope. */
    private fun parse(raw: String): Any? {
        val text = raw.trim()
        if (text.isEmpty()) return null
        if (!text.startsWith("{") && !text.startsWith("[")) return text
        return runCatching { org.json.JSONTokener(text).nextValue() }.getOrNull() ?: text
    }

    /** Positional view over the bridge call's `args` array. */
    private class Args(private val array: JSONArray) {
        fun obj(index: Int): JSONObject =
            array.optJSONObject(index) ?: throw BridgeException("argument $index is missing")

        fun json(index: Int): String =
            array.opt(index)?.toString() ?: throw BridgeException("argument $index is missing")

        fun string(index: Int): String = array.optString(index, "")

        fun int(index: Int, fallback: Int = 0): Int =
            if (array.isNull(index)) fallback else array.optInt(index, fallback)

        fun bool(index: Int): Boolean = array.optBoolean(index, false)

        fun stringList(index: Int): JSONArray {
            val source = array.optJSONArray(index) ?: return JSONArray()
            val out = JSONArray()
            for (i in 0 until source.length()) {
                val value = source.optString(i, "")
                if (value.isNotBlank()) out.put(value)
            }
            return out
        }
    }
}

/** Runs bridge work off the UI thread. */
internal object EngineWorker {

    private val executor = java.util.concurrent.Executors.newSingleThreadExecutor { runnable ->
        Thread(runnable, "snishaper-bridge").apply { isDaemon = true }
    }

    fun <T> run(onResult: (T) -> Unit, onError: (String) -> Unit, block: () -> T) {
        executor.execute {
            try {
                onResult(block())
            } catch (error: Throwable) {
                onError(error.message ?: error.javaClass.simpleName)
            }
        }
    }
}

/** Runs updater network calls (release check, APK download) off the bridge. */
internal object UpdateWorker {

    private val executor = java.util.concurrent.Executors.newSingleThreadExecutor { runnable ->
        Thread(runnable, "snishaper-update").apply { isDaemon = true }
    }

    fun <T> run(onResult: (T) -> Unit, onError: (String) -> Unit, block: () -> T) {
        executor.execute {
            try {
                onResult(block())
            } catch (error: Throwable) {
                onError(error.message ?: error.javaClass.simpleName)
            }
        }
    }
}
