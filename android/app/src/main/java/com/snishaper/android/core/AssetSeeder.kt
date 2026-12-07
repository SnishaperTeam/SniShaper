package com.snishaper.android.core

import android.content.Context
import com.snishaper.core.mobile.Mobile
import java.io.File

/**
 * Seeds the Go engine data directory on first launch.
 *
 * The Go wrapper expects `<filesDir>/config/settings.json` and
 * `<filesDir>/rules/config.json` (see docs/android-bridge-api.md §2). The APK
 * bundles the desktop repo defaults verbatim (`config/settings.json` +
 * `rules/config.json`, copied by the build scripts); the settings are adapted
 * for Android by the engine (`Mobile.androidDefaultSettings`) before the
 * first write. Both files are seeded once and never overwritten afterwards
 * (the Go engine persists user changes back to the same files).
 */
object AssetSeeder {

    fun seed(context: Context) {
        val filesDir = context.filesDir
        copyIfMissing(context, "defaults/rules.json", File(filesDir, "rules/config.json"))
        seedSettings(context, File(filesDir, "config/settings.json"))
    }

    private fun seedSettings(context: Context, target: File) {
        if (target.exists() && (target.length() > 0L)) return
        val raw = runCatching {
            context.assets.open("defaults/settings.json").bufferedReader().use { it.readText() }
        }.getOrNull() ?: return
        // On failure leave the file absent: the engine then falls back to its
        // built-in defaults (migration off), never to the desktop raw copy.
        val seeded = runCatching { Mobile.androidDefaultSettings(raw) }.getOrNull() ?: return
        target.parentFile?.mkdirs()
        runCatching { target.writeText(seeded) }
    }

    private fun copyIfMissing(context: Context, assetPath: String, target: File) {
        if (target.exists() && (target.length() > 0L)) return
        target.parentFile?.mkdirs()
        runCatching {
            context.assets.open(assetPath).use { input ->
                target.outputStream().use { output -> input.copyTo(output) }
            }
        }
    }
}
