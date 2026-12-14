package com.snishaper.android.webview

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.SystemClock
import android.util.Log
import androidx.core.content.FileProvider
import com.snishaper.android.core.SnishaperEngine
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileInputStream
import java.io.FileOutputStream
import java.io.IOException
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest

/**
 * In-app update for Android: GitHub release check → APK download → package
 * installer. Mirrors the desktop bindings CheckUpdate / DownloadUpdateAsset /
 * InstallUpdateAsset / GetPendingUpdate (app/app_update.go), so the reused
 * About page works unchanged.
 *
 * Differences vs the desktop updater, all deliberate:
 *  * channel is always stable — Android ships the universal-ABI release APK;
 *  * the download mirrors follow the Settings "download source" (engine
 *    settings, exposed by gomobile Get/SetDownloadSource); "smart" tries the
 *    mirrors in order and direct last — no latency ranking
 *    (shortcut: first reachable mirror wins, when to upgrade: mirror the
 *    desktop rankedSourceOrder probes);
 *  * the SHA-256 digest is only trusted from the official api.github.com
 *    response; without it the download is accepted unverified — the Android
 *    package installer rejects APKs whose signing key differs from the
 *    installed app, which is the stronger guarantee anyway.
 */
internal object ApkUpdater {

    private const val TAG = SnishaperEngine.LOG_TAG
    private const val RELEASES_API =
        "https://api.github.com/repos/SnishaperTeam/SniShaper/releases?per_page=100"
    private const val USER_AGENT = "SniShaper-Update/1.0"
    private const val EVENT_PROGRESS = "update:download_progress"
    private const val BODY_LIMIT = 8 * 1024 * 1024

    /** Mirror prefixes; kept in sync with the desktop downloadSources map. */
    private val mirrorPrefixes = linkedMapOf(
        "down.mxw.qzz.io" to "https://down.mxw.qzz.io/",
        "gh-proxy.org" to "https://gh-proxy.org/",
        "v4.gh-proxy.org" to "https://v4.gh-proxy.org/",
        "v6.gh-proxy.org" to "https://v6.gh-proxy.org/",
        "cdn.gh-proxy.org" to "https://cdn.gh-proxy.org/",
        "axisnow.gh-proxy.org" to "https://axisnow.gh-proxy.org/",
    )

    /** API fallbacks for the release list (desktop: gh.llkk.cc + mirrors). */
    private val apiFallbackPrefixes = listOf("https://gh.llkk.cc/") + mirrorPrefixes.values

    /** SHA-256 digests seen on the official API, asset URL -> lowercase hex. */
    private val officialDigests = HashMap<String, String>()

    /** Last official-API HTTP status, for the rate_limited error detail. */
    private var officialStatus = 0

    /**
     * Connection of the in-flight APK download; disconnecting it aborts the
     * blocking read so the frontend download dock can cancel the task
     * (mirrors the desktop CancelUpdateDownload binding). Only touched from
     * UpdateWorker (writer) and the shared worker (cancel), hence @Volatile.
     */
    @Volatile
    private var activeConnection: HttpURLConnection? = null

    /** Aborts the in-flight APK download, if any. */
    fun cancelActiveDownload() {
        activeConnection?.disconnect()
    }

    // ------------------------------------------------------------------
    // Check
    // ------------------------------------------------------------------

    /** Desktop CheckUpdateResult shape; see App.CheckUpdate in app/app.go. */
    fun checkUpdate(context: Context, currentVersion: String): JSONObject {
        val result = JSONObject()
            .put("has_update", false)
            .put("latest_version", "")
            .put("channel", "stable")
            .put("release_name", "")
            .put("release_notes", "")
            .put("assets", JSONArray())
            .put("download_url", "")
            .put("message", "check_failed")
            .put("error_detail", if (officialStatus == 403 || officialStatus == 429) "rate_limited" else "api_error")

        val releases = fetchReleases() ?: return result
        result.put("error_detail", "")

        // Stable channel: newest non-prerelease (GitHub lists releases newest
        // first). Android has no channel picker; the APK follows the stable
        // release pipeline.
        var release: JSONObject? = null
        for (i in 0 until releases.length()) {
            val rel = releases.optJSONObject(i) ?: continue
            if (!rel.optBoolean("prerelease", false)) {
                release = rel
                break
            }
        }
        if (release == null) return result.put("message", "no_release_found")

        val latest = release.optString("tag_name").removePrefix("v")
        when (compareVersions(currentVersion, latest)) {
            -1 -> {
                val assets = JSONArray()
                val apiAssets = release.optJSONArray("assets") ?: JSONArray()
                for (i in 0 until apiAssets.length()) {
                    val asset = apiAssets.optJSONObject(i) ?: continue
                    val name = asset.optString("name")
                    if (!name.endsWith(".apk", ignoreCase = true)) continue
                    assets.put(
                        JSONObject()
                            .put("name", name)
                            .put("size", asset.optLong("size", 0))
                            .put("download_url", asset.optString("browser_download_url"))
                            .put("kind", "apk"),
                    )
                }
                if (assets.length() > 0) {
                    result.put("download_url", assets.getJSONObject(0).optString("download_url"))
                }
                result.put("has_update", true)
                    .put("latest_version", latest)
                    .put("release_name", release.optString("name"))
                    .put("release_notes", release.optString("body"))
                    .put("assets", assets)
                    .put("message", "update_available")
            }
            0 -> {
                purgeDownloads(context)
                result.put("latest_version", latest).put("message", "up_to_date")
            }
            else -> {
                purgeDownloads(context)
                result.put("latest_version", latest).put("message", "dev_version")
            }
        }
        return result
    }

    // ------------------------------------------------------------------
    // Download
    // ------------------------------------------------------------------

    /** Desktop DownloadResult shape: {local_path, size}. */
    fun download(
        context: Context,
        emit: (event: String, dataJson: String) -> Unit,
        source: String,
        customSource: String,
        assetURL: String,
    ): JSONObject {
        val dir = updateDir(context)
        if (!dir.exists() && !dir.mkdirs()) {
            throw BridgeException("cannot create the update download directory")
        }
        // One APK at a time; a fresh download invalidates the previous file.
        dir.listFiles()?.forEach { it.delete() }
        val name = assetURL.substringBefore('?').substringAfterLast('/')
            .ifBlank { "snishaper-update.apk" }
        val dest = File(dir, name)

        var lastError: Exception? = null
        for (prefix in downloadPrefixes(source, customSource)) {
            try {
                downloadOne(prefix + assetURL, dest, name, emit)
                val expected = officialDigests[assetURL]
                if (expected != null) {
                    val sum = sha256Hex(dest)
                    if (!sum.equals(expected, ignoreCase = true)) {
                        dest.delete()
                        throw IOException("integrity check failed for $name")
                    }
                }
                Log.i(TAG, "update: downloaded $name via ${prefix.ifBlank { "direct" }}")
                return JSONObject().put("local_path", dest.absolutePath).put("size", dest.length())
            } catch (error: Exception) {
                lastError = error
                Log.w(TAG, "update: download attempt failed (${prefix.ifBlank { "direct" }}): ${error.message}")
            }
        }
        throw BridgeException("download failed: ${lastError?.message ?: "no download source reachable"}")
    }

    /**
     * Ordered download prefixes for the configured source, mirroring the
     * desktop downloadSourceEntries: configured source first, then direct,
     * then the remaining mirrors. "smart" = every mirror in order, direct
     * last (direct GitHub is the least reachable path for this app's users).
     */
    private fun downloadPrefixes(source: String, customSource: String): List<String> {
        val out = ArrayList<String>()
        fun add(prefix: String) {
            if (prefix.isNotBlank() && !out.contains(prefix)) out.add(prefix)
        }
        when {
            source == "custom" && customSource.isNotBlank() ->
                add(customSource.trim().trimEnd('/') + "/")
            source == "smart" || source.isBlank() ->
                mirrorPrefixes.values.forEach { add(it) }
            source != "direct" && source != "custom" ->
                add(mirrorPrefixes[source] ?: "")
        }
        add("") // direct
        mirrorPrefixes.values.forEach { add(it) }
        return out
    }

    private fun downloadOne(
        url: String,
        dest: File,
        name: String,
        emit: (event: String, dataJson: String) -> Unit,
    ) {
        val connection = URL(url).openConnection() as HttpURLConnection
        activeConnection = connection
        try {
            connection.connectTimeout = 15_000
            connection.readTimeout = 60_000
            connection.setRequestProperty("User-Agent", USER_AGENT)
            if (connection.responseCode != 200) {
                throw IOException("http status ${connection.responseCode}")
            }
            val total = connection.contentLengthLong // -1 = unknown
            val tmp = File(dest.parentFile, dest.name + ".part")
            var received = 0L
            var lastEmitAt = 0L
            var lastEmitBytes = 0L
            connection.inputStream.use { input ->
                FileOutputStream(tmp).use { output ->
                    val buffer = ByteArray(64 * 1024)
                    while (true) {
                        val read = input.read(buffer)
                        if (read < 0) break
                        output.write(buffer, 0, read)
                        received += read
                        val now = SystemClock.elapsedRealtime()
                        if (now - lastEmitAt >= 150) {
                            val speed = if (lastEmitAt > 0) {
                                (received - lastEmitBytes) * 1000.0 / (now - lastEmitAt)
                            } else {
                                0.0
                            }
                            lastEmitAt = now
                            lastEmitBytes = received
                            emit(
                                EVENT_PROGRESS,
                                JSONObject()
                                    .put("asset_name", name)
                                    .put("received", received)
                                    .put("total", if (total > 0) total else received)
                                    .put("percent", if (total > 0) received * 100.0 / total else 0.0)
                                    .put("speed", speed)
                                    .toString(),
                            )
                        }
                    }
                }
            }
            if (!tmp.renameTo(dest)) {
                tmp.delete()
                throw IOException("cannot finalize the download")
            }
        } finally {
            activeConnection = null
            connection.disconnect()
        }
    }

    // ------------------------------------------------------------------
    // Install / pending
    // ------------------------------------------------------------------

    /** Fires the system package installer for a downloaded APK. */
    fun install(context: Context, path: String) {
        val dir = updateDir(context)
        val file = File(path)
        // Only a file this app downloaded into the update directory may be
        // installed; anything else must not reach the package installer.
        if (!file.exists() ||
            !file.canonicalPath.startsWith(dir.canonicalPath + File.separator)
        ) {
            throw BridgeException("refusing to install $path: it is not the downloaded update")
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O &&
            !context.packageManager.canRequestPackageInstalls()
        ) {
            // Send the user to the "install unknown apps" toggle; the bridge
            // reports install_unknown_sources so the About page can explain
            // and the downloaded APK stays available for a retry.
            context.startActivity(
                Intent(
                    android.provider.Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                    Uri.parse("package:" + context.packageName),
                ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
            )
            throw BridgeException("install_unknown_sources")
        }
        val uri = FileProvider.getUriForFile(context, context.packageName + ".files", file)
        context.startActivity(
            Intent(Intent.ACTION_VIEW)
                .setDataAndType(uri, "application/vnd.android.package-archive")
                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK),
        )
    }

    /** Path of the newest downloaded APK, or "" (desktop GetPendingUpdate). */
    fun pendingPath(context: Context): String {
        val files = updateDir(context).listFiles { file ->
            file.isFile && file.name.endsWith(".apk", ignoreCase = true)
        } ?: return ""
        return files.maxByOrNull { it.lastModified() }?.absolutePath ?: ""
    }

    // ------------------------------------------------------------------
    // GitHub API access
    // ------------------------------------------------------------------

    private fun fetchReleases(): JSONArray? {
        officialStatus = 0
        officialDigests.clear()
        fetchOfficialReleases()?.let { return it }
        for (prefix in apiFallbackPrefixes) {
            fetchReleasesFrom(prefix + RELEASES_API)?.let { return it }
        }
        return null
    }

    /** Official API first: only its digests are trusted for verification. */
    private fun fetchOfficialReleases(): JSONArray? {
        val releases = fetchReleasesFrom(RELEASES_API) ?: return null
        for (i in 0 until releases.length()) {
            val assets = releases.optJSONObject(i)?.optJSONArray("assets") ?: continue
            for (j in 0 until assets.length()) {
                val asset = assets.optJSONObject(j) ?: continue
                val digest = asset.optString("digest").removePrefix("sha256:").lowercase()
                if (digest.isNotBlank()) {
                    officialDigests[asset.optString("browser_download_url")] = digest
                }
            }
        }
        return releases
    }

    private fun fetchReleasesFrom(url: String): JSONArray? {
        return try {
            val connection = URL(url).openConnection() as HttpURLConnection
            try {
                connection.connectTimeout = 15_000
                connection.readTimeout = 20_000
                connection.setRequestProperty("User-Agent", USER_AGENT)
                connection.setRequestProperty("Accept", "application/vnd.github+json")
                val status = connection.responseCode
                if (url == RELEASES_API) officialStatus = status
                if (status != 200) return null
                val body = connection.inputStream.use { readBounded(it, BODY_LIMIT) }
                    .toString(Charsets.UTF_8)
                JSONArray(body)
            } finally {
                connection.disconnect()
            }
        } catch (error: Exception) {
            Log.w(TAG, "update: releases fetch failed ($url): ${error.message}")
            null
        }
    }

    private fun readBounded(stream: InputStream, limit: Int): ByteArray {
        val output = ByteArrayOutputStream()
        val buffer = ByteArray(64 * 1024)
        var total = 0
        while (true) {
            val read = stream.read(buffer)
            if (read < 0) break
            total += read
            if (total > limit) throw IOException("response too large")
            output.write(buffer, 0, read)
        }
        return output.toByteArray()
    }

    // ------------------------------------------------------------------
    // Helpers
    // ------------------------------------------------------------------

    private fun updateDir(context: Context): File = File(context.cacheDir, "snishaper-update")

    private fun purgeDownloads(context: Context) {
        updateDir(context).listFiles()?.forEach { it.delete() }
    }

    /** Numeric dotted-version compare: -1 current < latest, 0 equal, 1 newer. */
    private fun compareVersions(current: String, latest: String): Int {
        val a = versionParts(current)
        val b = versionParts(latest)
        for (i in 0 until maxOf(a.size, b.size)) {
            val x = a.getOrElse(i) { 0 }
            val y = b.getOrElse(i) { 0 }
            if (x != y) return if (x < y) -1 else 1
        }
        return 0
    }

    private fun versionParts(version: String): List<Int> =
        version.trim()
            .removePrefix("v")
            .substringBefore('-')
            .split(".")
            .map { it.trim().toIntOrNull() ?: 0 }

    private fun sha256Hex(file: File): String {
        val digest = MessageDigest.getInstance("SHA-256")
        FileInputStream(file).use { input ->
            val buffer = ByteArray(64 * 1024)
            while (true) {
                val read = input.read(buffer)
                if (read < 0) break
                digest.update(buffer, 0, read)
            }
        }
        return digest.digest().joinToString("") { "%02x".format(it) }
    }
}
