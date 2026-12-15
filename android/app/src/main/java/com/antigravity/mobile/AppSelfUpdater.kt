package com.antigravity.mobile

import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import androidx.core.content.FileProvider
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream
import java.security.MessageDigest
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

/**
 * In-app APK self-updater for direct-distribution Android builds.
 * Downloads from the paired AnGe-Gravity gateway proxy first (using gateway's local proxy/mirrors),
 * falls back to official GitHub / mirror URLs, verifies ZIP/APK magic + optional SHA-256 + packageId,
 * and launches the system package installer via FileProvider.
 */
object AppSelfUpdater {
    private const val UPDATES_DIR = "updates"
    private const val APK_FILENAME = "ange-gravity-update.apk"
    private const val MAX_APK_BYTES = 256L * 1024L * 1024L

    private val mainHandler = Handler(Looper.getMainLooper())
    private val inFlight = AtomicBoolean(false)
    private val client = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(90, TimeUnit.SECONDS)
        .followRedirects(true)
        .followSslRedirects(true)
        .build()

    @Volatile
    private var lastStateJson: String = buildStateJson(state = "idle")

    @Volatile
    private var pendingInstallApkPath: String? = null

    @Volatile
    private var stateListener: ((String) -> Unit)? = null

    fun setStateListener(listener: ((String) -> Unit)?) {
        stateListener = listener
    }

    fun getCurrentStateJson(): String = lastStateJson

    fun startUpdate(
        context: Context,
        primaryUrl: String?,
        fallbackUrlsJson: String?,
        cookieHeader: String?,
        expectedSha256: String?,
        versionLabel: String?
    ) {
        val appCtx = context.applicationContext
        if (BuildConfig.DISTRIBUTION_CHANNEL != "direct") {
            emitState(
                state = "error",
                version = versionLabel.orEmpty(),
                error = "当前发行渠道不支持应用内直接安装更新包，请通过商店或发布页更新"
            )
            return
        }

        val candidates = buildCandidateList(primaryUrl, fallbackUrlsJson)
        if (candidates.isEmpty()) {
            emitState(
                state = "error",
                version = versionLabel.orEmpty(),
                error = "未找到可用的 Android 安装包下载地址"
            )
            return
        }

        if (!inFlight.compareAndSet(false, true)) {
            stateListener?.invoke(lastStateJson)
            return
        }

        val normSha = expectedSha256?.trim()?.lowercase()?.takeIf { it.matches(Regex("^[0-9a-f]{64}$")) }
        val targetVersion = versionLabel?.trim().orEmpty()
        emitState(state = "downloading", progress = 0, version = targetVersion, message = "正在连接更新源...")

        Thread({
            try {
                val updatesDir = File(appCtx.cacheDir, UPDATES_DIR).apply { mkdirs() }
                val partFile = File(updatesDir, "$APK_FILENAME.part")
                val finalFile = File(updatesDir, APK_FILENAME)
                partFile.delete()

                var lastErr: String? = null
                var downloadedSha = ""
                var downloadedOk = false

                for ((index, url) in candidates.withIndex()) {
                    val isGatewayProxy = index == 0 && !primaryUrl.isNullOrBlank() && url == primaryUrl.trim()
                    val result = downloadOnce(
                        url = url,
                        cookieHeader = if (isGatewayProxy) cookieHeader else null,
                        destFile = partFile,
                        versionLabel = targetVersion
                    )
                    if (result.ok) {
                        downloadedSha = result.sha256
                        val headerSha = result.headerSha256?.trim()?.lowercase()
                            ?.takeIf { it.matches(Regex("^[0-9a-f]{64}$")) }
                        val effectiveExpected = normSha ?: headerSha
                        if (effectiveExpected != null && !effectiveExpected.equals(downloadedSha, ignoreCase = true)) {
                            partFile.delete()
                            lastErr = "安装包 SHA-256 校验不匹配"
                            continue
                        }
                        downloadedOk = true
                        break
                    } else {
                        partFile.delete()
                        lastErr = result.error
                    }
                }

                if (!downloadedOk) {
                    emitState(
                        state = "error",
                        version = targetVersion,
                        error = lastErr ?: "下载安装包失败，请检查网络或前往发布页手动下载"
                    )
                    return@Thread
                }

                emitState(state = "verifying", progress = 100, version = targetVersion, message = "正在校验安装包完整性...")
                val verifyErr = verifyApkFile(appCtx, partFile)
                if (verifyErr != null) {
                    partFile.delete()
                    emitState(state = "error", version = targetVersion, error = verifyErr)
                    return@Thread
                }

                if (finalFile.exists()) {
                    finalFile.delete()
                }
                if (!partFile.renameTo(finalFile)) {
                    partFile.copyTo(finalFile, overwrite = true)
                    partFile.delete()
                }

                launchInstallOrRequestPermission(appCtx, finalFile, targetVersion)
            } catch (t: Throwable) {
                emitState(
                    state = "error",
                    version = targetVersion,
                    error = t.message ?: "更新过程出现异常"
                )
            } finally {
                inFlight.set(false)
            }
        }, "agy-apk-updater").start()
    }

    /**
     * Called from MainActivity.onResume() so that after granting "Install unknown apps",
     * the pending downloaded APK immediately opens the system installer.
     */
    fun resumePendingInstallIfAllowed(context: Context) {
        val path = pendingInstallApkPath ?: return
        val file = File(path)
        if (!file.exists()) {
            pendingInstallApkPath = null
            return
        }
        val appCtx = context.applicationContext
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O || appCtx.packageManager.canRequestPackageInstalls()) {
            pendingInstallApkPath = null
            openSystemInstaller(appCtx, file, "")
        }
    }

    private data class DownloadAttempt(
        val ok: Boolean,
        val sha256: String = "",
        val headerSha256: String? = null,
        val error: String? = null
    )

    private fun downloadOnce(
        url: String,
        cookieHeader: String?,
        destFile: File,
        versionLabel: String
    ): DownloadAttempt {
        return try {
            val reqBuilder = Request.Builder()
                .url(url)
                .header("User-Agent", "AnGe-Gravity-Android/${BuildConfig.VERSION_NAME}")
            if (!cookieHeader.isNullOrBlank()) {
                reqBuilder.header("Cookie", cookieHeader)
            }
            client.newCall(reqBuilder.build()).execute().use { resp ->
                if (!resp.isSuccessful) {
                    return DownloadAttempt(ok = false, error = "下载失败 (HTTP ${resp.code})")
                }
                val body = resp.body ?: return DownloadAttempt(ok = false, error = "响应内容为空")
                val total = body.contentLength()
                if (total > MAX_APK_BYTES) {
                    return DownloadAttempt(ok = false, error = "安装包体积超出安全限制")
                }

                val digest = MessageDigest.getInstance("SHA-256")
                var downloaded = 0L
                var lastEmitAt = 0L
                val buf = ByteArray(16 * 1024)

                body.byteStream().use { input ->
                    FileOutputStream(destFile).use { output ->
                        while (true) {
                            val n = input.read(buf)
                            if (n <= 0) break
                            downloaded += n
                            if (downloaded > MAX_APK_BYTES) {
                                return DownloadAttempt(ok = false, error = "安装包体积超出安全限制")
                            }
                            output.write(buf, 0, n)
                            digest.update(buf, 0, n)

                            val now = System.currentTimeMillis()
                            if (now - lastEmitAt >= 180L || (total > 0 && downloaded >= total)) {
                                lastEmitAt = now
                                val pct = if (total > 0) ((downloaded * 100L) / total).toInt().coerceIn(0, 100) else -1
                                emitState(
                                    state = "downloading",
                                    progress = pct,
                                    downloadedBytes = downloaded,
                                    totalBytes = total.coerceAtLeast(0L),
                                    version = versionLabel,
                                    message = if (pct >= 0) "正在下载安装包 ($pct%)..." else "正在下载安装包..."
                                )
                            }
                        }
                        output.flush()
                    }
                }

                if (downloaded < 64 * 1024) {
                    return DownloadAttempt(ok = false, error = "下载的安装包文件不完整")
                }
                val hex = digest.digest().joinToString("") { "%02x".format(it) }
                DownloadAttempt(
                    ok = true,
                    sha256 = hex,
                    headerSha256 = resp.header("X-APK-SHA256")
                )
            }
        } catch (t: Throwable) {
            DownloadAttempt(ok = false, error = t.message ?: "网络请求失败")
        }
    }

    private fun verifyApkFile(context: Context, apkFile: File): String? {
        if (!apkFile.exists() || apkFile.length() < 64 * 1024) {
            return "安装包文件无效或体积异常"
        }
        // Check ZIP/APK magic header ("PK\x03\x04").
        val magic = ByteArray(4)
        apkFile.inputStream().use { ins ->
            if (ins.read(magic) != 4 ||
                magic[0] != 0x50.toByte() ||
                magic[1] != 0x4B.toByte() ||
                magic[2] != 0x03.toByte() ||
                magic[3] != 0x04.toByte()
            ) {
                return "下载的文件不是有效的 Android APK 安装包"
            }
        }
        val archiveInfo = runCatching {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                context.packageManager.getPackageArchiveInfo(
                    apkFile.absolutePath,
                    PackageManager.PackageInfoFlags.of(0)
                )
            } else {
                @Suppress("DEPRECATION")
                context.packageManager.getPackageArchiveInfo(apkFile.absolutePath, 0)
            }
        }.getOrNull() ?: return "无法解析 APK 包信息，文件可能已损坏"

        if (archiveInfo.packageName != context.packageName) {
            return "APK 包名不匹配 (${archiveInfo.packageName})，已中止安装"
        }
        return null
    }

    private fun launchInstallOrRequestPermission(context: Context, apkFile: File, versionLabel: String) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && !context.packageManager.canRequestPackageInstalls()) {
            pendingInstallApkPath = apkFile.absolutePath
            emitState(
                state = "permission_required",
                progress = 100,
                version = versionLabel,
                message = "请在系统设置中允许 AnGe-Gravity 安装未知应用，授权后返回即可自动安装"
            )
            mainHandler.post {
                runCatching {
                    val permIntent = Intent(
                        Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                        Uri.parse("package:${context.packageName}")
                    ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                    context.startActivity(permIntent)
                }
            }
            return
        }
        openSystemInstaller(context, apkFile, versionLabel)
    }

    private fun openSystemInstaller(context: Context, apkFile: File, versionLabel: String) {
        val uri = FileProvider.getUriForFile(
            context,
            "${context.packageName}.fileprovider",
            apkFile
        )
        emitState(
            state = "installing",
            progress = 100,
            version = versionLabel,
            message = "已校验完成，正在唤起系统安装器..."
        )
        mainHandler.post {
            runCatching {
                val installIntent = Intent(Intent.ACTION_VIEW).apply {
                    setDataAndType(uri, "application/vnd.android.package-archive")
                    addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                    addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                }
                context.startActivity(installIntent)
            }.onFailure { err ->
                emitState(
                    state = "error",
                    version = versionLabel,
                    error = err.message ?: "唤起系统安装器失败"
                )
            }
        }
    }

    private fun buildCandidateList(primaryUrl: String?, fallbackUrlsJson: String?): List<String> {
        val out = LinkedHashSet<String>()
        primaryUrl?.trim()?.takeIf { it.startsWith("http://") || it.startsWith("https://") }?.let(out::add)
        if (!fallbackUrlsJson.isNullOrBlank()) {
            runCatching {
                val arr = JSONArray(fallbackUrlsJson)
                for (i in 0 until arr.length()) {
                    val u = arr.optString(i).trim()
                    if (u.startsWith("http://") || u.startsWith("https://")) {
                        out.add(u)
                    }
                }
            }
        }
        return out.toList()
    }

    private fun emitState(
        state: String,
        progress: Int = 0,
        downloadedBytes: Long = 0L,
        totalBytes: Long = 0L,
        version: String = "",
        message: String = "",
        error: String = ""
    ) {
        val json = buildStateJson(
            state = state,
            progress = progress,
            downloadedBytes = downloadedBytes,
            totalBytes = totalBytes,
            version = version,
            message = message,
            error = error
        )
        lastStateJson = json
        val listener = stateListener ?: return
        mainHandler.post {
            listener.invoke(json)
        }
    }

    private fun buildStateJson(
        state: String,
        progress: Int = 0,
        downloadedBytes: Long = 0L,
        totalBytes: Long = 0L,
        version: String = "",
        message: String = "",
        error: String = ""
    ): String {
        return JSONObject().apply {
            put("state", state)
            put("progress", progress)
            put("downloadedBytes", downloadedBytes)
            put("totalBytes", totalBytes)
            put("version", version)
            put("message", message)
            put("error", error)
        }.toString()
    }
}
