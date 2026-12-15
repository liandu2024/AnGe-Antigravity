package com.antigravity.mobile.data

import android.content.Context
import android.content.SharedPreferences
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import java.net.URI
import java.net.URLDecoder
import java.net.URLEncoder
import java.util.UUID

@Serializable
data class GatewayProfile(
    val id: String = UUID.randomUUID().toString(),
    val name: String,
    val primaryUrl: String,
    val fallbackUrl: String? = null,
    val extraUrls: List<String> = emptyList(),
    val lastUsedAtMs: Long = System.currentTimeMillis()
) {
    val allCandidateUrls: List<String>
        get() = buildList {
            for (raw in listOfNotNull(primaryUrl, fallbackUrl) + extraUrls) {
                val trimmed = raw.trim()
                if (trimmed.isNotEmpty() && !contains(trimmed)) {
                    add(trimmed)
                }
            }
        }
}

data class ParsedPairingLink(
    val name: String,
    val primaryUrl: String,
    val fallbackUrl: String? = null,
    val extraUrls: List<String> = emptyList(),
    val pairCode: String? = null
)

object PairingLinkParser {
    private val supportedSchemes = setOf("agy", "multigravity", "antigravity")

    fun isPrivateOrLocalHost(rawHost: String?): Boolean {
        val host = rawHost
            ?.trim()
            ?.trim('[', ']')
            ?.lowercase()
            .orEmpty()
        if (host.isEmpty()) return false

        if (host == "localhost" ||
            host == "::1" ||
            host == "0.0.0.0" ||
            host.endsWith(".local") ||
            host.endsWith(".lan") ||
            host.endsWith(".home.arpa") ||
            host.startsWith("127.") ||
            host.startsWith("10.") ||
            host.startsWith("192.168.") ||
            host.startsWith("169.254.") ||
            host.startsWith("fe80:") ||
            host.startsWith("fc") ||
            host.startsWith("fd")
        ) {
            return true
        }

        val octets = host.split('.').mapNotNull { it.toIntOrNull() }
        if (octets.size == 4) {
            if (octets[0] == 172 && octets[1] in 16..31) return true
            if (octets[0] == 100 && octets[1] in 64..127) return true
        }
        return false
    }

    private fun isPairingUriChar(ch: Char): Boolean {
        return ch in '0'..'9' ||
            ch in 'A'..'Z' ||
            ch in 'a'..'z' ||
            ch in "-._~%+&=:/?[]"
    }

    /**
     * Tolerantly extracts the first pairing URI (`agy://pair?...`, `multigravity://pair?...`,
     * or `antigravity://pair?...`) even when copied from wrapped terminal output.
     */
    fun extractPairingUri(rawText: String): String? {
        val lines = rawText.replace("\r\n", "\n").replace("\r", "\n").split('\n')
        val prefixes = listOf("agy://pair?", "multigravity://pair?", "antigravity://pair?")

        var matchLineIdx = -1
        var matchCol = -1
        for ((idx, line) in lines.withIndex()) {
            val lower = line.lowercase()
            for (prefix in prefixes) {
                val pos = lower.indexOf(prefix)
                if (pos >= 0 && (matchCol < 0 || pos < matchCol)) {
                    matchLineIdx = idx
                    matchCol = pos
                }
            }
            if (matchLineIdx >= 0) break
        }
        if (matchLineIdx < 0 || matchCol < 0) return null

        val firstLine = lines[matchLineIdx]
        val tail = firstLine.substring(matchCol)
        var end = 0
        while (end < tail.length && isPairingUriChar(tail[end])) {
            end++
        }
        val acc = StringBuilder(tail.substring(0, end))
        val remainder = tail.substring(end).trim()
        if (remainder.isEmpty()) {
            var prevLen = firstLine.trim().length
            var nextIdx = matchLineIdx + 1
            while (nextIdx < lines.size) {
                val nextLine = lines[nextIdx].trim()
                if (nextLine.isEmpty() || !nextLine.all(::isPairingUriChar)) break
                val lowerAcc = acc.toString().lowercase()
                val missingCore = !lowerAcc.contains("host=") || !lowerAcc.contains("code=")
                val continuesQuery = nextLine.startsWith("&") || nextLine.contains("=")
                if (missingCore || continuesQuery || prevLen >= 32) {
                    acc.append(nextLine)
                    prevLen = nextLine.length
                    nextIdx++
                } else {
                    break
                }
            }
        }
        return acc.toString().ifEmpty { null }
    }

    fun formatBaseUrl(host: String, port: Int, ssl: Boolean): String {
        val scheme = if (ssl) "https://" else "http://"
        var cleanHost = host.trim()
        if (!cleanHost.startsWith("[") && cleanHost.count { it == ':' } >= 2) {
            cleanHost = "[$cleanHost]"
        }
        if ((ssl && port == 443) || (!ssl && port == 80)) {
            return "$scheme$cleanHost"
        }
        return "$scheme$cleanHost:$port"
    }

    private fun normalizeEndpointString(raw: String, defaultPort: Int, defaultSsl: Boolean): String? {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return null
        val lower = trimmed.lowercase()

        val synthetic = if (lower.startsWith("http://") || lower.startsWith("https://")) {
            trimmed
        } else {
            (if (defaultSsl) "https://" else "http://") + trimmed
        }

        val uri = runCatching { URI(synthetic) }.getOrNull() ?: return null
        val host = uri.host?.takeIf { it.isNotBlank() } ?: return null
        val ssl = uri.scheme?.equals("https", ignoreCase = true) ?: defaultSsl
        val port = if (uri.port in 1..65535) {
            uri.port
        } else if (lower.startsWith("http://") || lower.startsWith("https://")) {
            if (ssl) 443 else 80
        } else {
            defaultPort
        }
        return formatBaseUrl(host, port, ssl)
    }

    private fun displayName(host: String, platform: String?, explicitName: String?): String {
        explicitName?.trim()?.takeIf { it.isNotEmpty() }?.let { return it }
        val cleanHost = host.trim('[', ']')
        return when (platform?.lowercase()) {
            "darwin", "macos", "mac" -> "Mac · $cleanHost"
            "windows", "win" -> "Windows · $cleanHost"
            "linux" -> "Linux · $cleanHost"
            else -> cleanHost
        }
    }

    private fun parseQueryParams(rawQuery: String?): List<Pair<String, String>> {
        if (rawQuery.isNullOrBlank()) return emptyList()
        return rawQuery.split('&').mapNotNull { segment ->
            if (segment.isBlank()) return@mapNotNull null
            val eqIdx = segment.indexOf('=')
            val rawKey = if (eqIdx >= 0) segment.substring(0, eqIdx) else segment
            val rawVal = if (eqIdx >= 0) segment.substring(eqIdx + 1) else ""
            val key = runCatching { URLDecoder.decode(rawKey, "UTF-8") }.getOrDefault(rawKey)
            val value = runCatching { URLDecoder.decode(rawVal, "UTF-8") }.getOrDefault(rawVal)
            key to value
        }
    }

    fun parse(rawInput: String, overrideCode: String? = null): ParsedPairingLink? {
        val explicitCode = overrideCode?.trim()?.takeIf { it.isNotEmpty() }

        extractPairingUri(rawInput)?.let { extracted ->
            parsePairingUri(extracted, explicitCode)?.let { return it }
        }

        val trimmed = rawInput.trim()
        if (trimmed.isEmpty()) return null

        parsePairingUri(trimmed, explicitCode)?.let { return it }
        return parseDirectUrl(trimmed, explicitCode)
    }

    private fun parsePairingUri(uriString: String, explicitCode: String?): ParsedPairingLink? {
        val uri = runCatching { URI(uriString) }.getOrNull() ?: return null
        val scheme = uri.scheme?.lowercase() ?: return null
        if (scheme !in supportedSchemes) return null
        if (!uri.host.equals("pair", ignoreCase = true)) return null

        var host: String? = null
        var port: Int? = null
        var sslExplicit: Boolean? = null
        var code: String? = null
        var lanHost: String? = null
        var ddnsHost: String? = null
        var relayHost: String? = null
        var platform: String? = null
        var explicitName: String? = null

        for ((rawKey, rawValue) in parseQueryParams(uri.rawQuery)) {
            val value = rawValue.trim()
            if (value.isEmpty()) continue
            when (rawKey.lowercase()) {
                "host", "public" -> host = value
                "port" -> value.toIntOrNull()?.takeIf { it in 1..65535 }?.let { port = it }
                "ssl", "https", "tls" -> {
                    val lower = value.lowercase()
                    sslExplicit = lower == "1" || lower == "true" || lower == "yes"
                }
                "code", "pair_code" -> code = value
                "lan" -> lanHost = value
                "ddns" -> ddnsHost = value
                "relay" -> relayHost = value
                "platform", "os" -> platform = value
                "name" -> explicitName = value
            }
        }

        val rawHost = host ?: lanHost ?: relayHost ?: ddnsHost ?: return null
        val isLocalPrimary = isPrivateOrLocalHost(rawHost)
        val effectivePort = port ?: if (isLocalPrimary) 58900 else 443
        val effectiveSsl = sslExplicit ?: (effectivePort == 443 && !isLocalPrimary)

        val primaryUrl = normalizeEndpointString(rawHost, effectivePort, effectiveSsl) ?: return null

        val alternates = mutableListOf<String>()
        if (lanHost != null) {
            val lanPort = if (effectiveSsl && effectivePort == 443) 58900 else effectivePort
            val lanSsl = if (effectiveSsl && effectivePort == 443) false else effectiveSsl
            normalizeEndpointString(lanHost, lanPort, lanSsl)?.let { lanUrl ->
                if (lanUrl != primaryUrl && lanUrl !in alternates) alternates.add(lanUrl)
            }
        }
        if (relayHost != null) {
            normalizeEndpointString(relayHost, 443, true)?.let { relayUrl ->
                if (relayUrl != primaryUrl && relayUrl !in alternates) alternates.add(relayUrl)
            }
        }
        if (ddnsHost != null) {
            normalizeEndpointString(ddnsHost, effectivePort, effectiveSsl)?.let { ddnsUrl ->
                if (ddnsUrl != primaryUrl && ddnsUrl !in alternates) alternates.add(ddnsUrl)
            }
        }

        val primaryHostLabel = runCatching { URI(primaryUrl).host }.getOrNull() ?: rawHost
        return ParsedPairingLink(
            name = displayName(primaryHostLabel, platform, explicitName),
            primaryUrl = primaryUrl,
            fallbackUrl = alternates.firstOrNull(),
            extraUrls = alternates.drop(1),
            pairCode = explicitCode ?: code
        )
    }

    private fun parseDirectUrl(raw: String, explicitCode: String?): ParsedPairingLink? {
        val lower = raw.lowercase()
        val hasScheme = lower.startsWith("http://") || lower.startsWith("https://")
        val working = if (hasScheme) {
            raw
        } else {
            val hostSegment = raw.substringBefore('/').substringBefore('?').substringBefore('#')
            val bareHost = when {
                hostSegment.startsWith("[") && hostSegment.contains("]") ->
                    hostSegment.substring(1, hostSegment.indexOf(']'))
                hostSegment.count { it == ':' } == 1 ->
                    hostSegment.substringBeforeLast(':')
                else -> hostSegment
            }
            val isLocal = isPrivateOrLocalHost(bareHost)
            val hasPort = hostSegment.contains(':') && (!hostSegment.startsWith("[") || hostSegment.contains("]:"))
            if (isLocal) {
                if (hasPort) "http://$raw" else "http://$raw:58900"
            } else {
                "https://$raw"
            }
        }

        val uri = runCatching { URI(working) }.getOrNull() ?: return null
        val scheme = uri.scheme?.lowercase() ?: return null
        if (scheme != "http" && scheme != "https") return null
        val host = uri.host?.takeIf { it.isNotBlank() } ?: return null

        val ssl = scheme == "https"
        val port = if (uri.port in 1..65535) uri.port else if (ssl) 443 else 80
        val primaryUrl = formatBaseUrl(host, port, ssl)

        val queryCode = parseQueryParams(uri.rawQuery)
            .firstOrNull { it.first.equals("pair_code", ignoreCase = true) || it.first.equals("code", ignoreCase = true) }
            ?.second
            ?.trim()
            ?.takeIf { it.isNotEmpty() }

        return ParsedPairingLink(
            name = host,
            primaryUrl = primaryUrl,
            fallbackUrl = null,
            extraUrls = emptyList(),
            pairCode = explicitCode ?: queryCode
        )
    }
}

data class GatewayUiState(
    val profiles: List<GatewayProfile> = emptyList(),
    val activeProfileId: String? = null,
    val activeEndpointOverride: String? = null,
    val pendingPairCode: String? = null,
    val pendingDeepLinkPath: String? = null,
    val reloadNonce: Long = 0L
) {
    val activeProfile: GatewayProfile?
        get() = profiles.firstOrNull { it.id == activeProfileId }

    val currentBaseUrl: String?
        get() = activeEndpointOverride?.takeIf { it.isNotBlank() } ?: activeProfile?.primaryUrl

    val allowedHosts: Set<String>
        get() = buildSet {
            activeProfile?.allCandidateUrls?.forEach { url ->
                runCatching { URI(url).host?.lowercase() }.getOrNull()?.let(::add)
            }
        }

    fun nextFallbackEndpoint(): String? {
        val profile = activeProfile ?: return null
        val candidates = profile.allCandidateUrls
        if (candidates.size <= 1) return null
        val current = currentBaseUrl ?: profile.primaryUrl
        val idx = candidates.indexOf(current)
        val next = if (idx >= 0) candidates[(idx + 1) % candidates.size] else candidates.first()
        return next.takeIf { it != current }
    }

    fun buildLaunchUrl(): String? {
        val base = currentBaseUrl?.trimEnd('/') ?: return null
        val pathPart = pendingDeepLinkPath?.takeIf { it.isNotBlank() } ?: "/"
        val combined = if (pathPart.startsWith("/")) "$base$pathPart" else "$base/$pathPart"
        val code = pendingPairCode?.takeIf { it.isNotBlank() } ?: return combined
        val encoded = URLEncoder.encode(code, "UTF-8")
        val separator = if (combined.contains('?')) '&' else '?'
        return "$combined${separator}pair_code=$encoded"
    }
}

class GatewayStore(context: Context) {
    companion object {
        private const val PREFS_NAME = "agy_pwa_gateway_store_v1"
        private const val KEY_PROFILES = "profiles_json"
        private const val KEY_ACTIVE_ID = "active_id"
    }

    private val prefs: SharedPreferences =
        context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
    private val json = Json { ignoreUnknownKeys = true; encodeDefaults = true }

    private val _state = MutableStateFlow(loadInitialState())
    val state: StateFlow<GatewayUiState> = _state.asStateFlow()

    private fun loadInitialState(): GatewayUiState {
        val raw = prefs.getString(KEY_PROFILES, null)
        val profiles = if (!raw.isNullOrBlank()) {
            runCatching { json.decodeFromString<List<GatewayProfile>>(raw) }.getOrDefault(emptyList())
        } else {
            emptyList()
        }.sortedByDescending { it.lastUsedAtMs }

        val savedActive = prefs.getString(KEY_ACTIVE_ID, null)
        val activeId = savedActive?.takeIf { id -> profiles.any { it.id == id } } ?: profiles.firstOrNull()?.id
        return GatewayUiState(profiles = profiles, activeProfileId = activeId)
    }

    private fun persist(profiles: List<GatewayProfile>, activeId: String?) {
        prefs.edit()
            .putString(KEY_PROFILES, json.encodeToString(profiles))
            .putString(KEY_ACTIVE_ID, activeId)
            .apply()
    }

    fun connect(parsed: ParsedPairingLink) {
        val now = System.currentTimeMillis()
        val current = _state.value
        val existing = current.profiles.firstOrNull { it.primaryUrl.equals(parsed.primaryUrl, ignoreCase = true) }
        val updatedProfile = if (existing != null) {
            existing.copy(
                name = parsed.name,
                fallbackUrl = parsed.fallbackUrl ?: existing.fallbackUrl,
                extraUrls = parsed.extraUrls.ifEmpty { existing.extraUrls },
                lastUsedAtMs = now
            )
        } else {
            GatewayProfile(
                name = parsed.name,
                primaryUrl = parsed.primaryUrl,
                fallbackUrl = parsed.fallbackUrl,
                extraUrls = parsed.extraUrls,
                lastUsedAtMs = now
            )
        }

        val updatedList = (listOf(updatedProfile) + current.profiles.filterNot { it.id == updatedProfile.id })
            .sortedByDescending { it.lastUsedAtMs }

        persist(updatedList, updatedProfile.id)
        _state.value = current.copy(
            profiles = updatedList,
            activeProfileId = updatedProfile.id,
            activeEndpointOverride = null,
            pendingPairCode = parsed.pairCode,
            pendingDeepLinkPath = null,
            reloadNonce = current.reloadNonce + 1
        )
    }

    fun selectProfile(id: String) {
        val current = _state.value
        val target = current.profiles.firstOrNull { it.id == id } ?: return
        val updated = current.profiles.map {
            if (it.id == id) it.copy(lastUsedAtMs = System.currentTimeMillis()) else it
        }.sortedByDescending { it.lastUsedAtMs }
        persist(updated, target.id)
        _state.value = current.copy(
            profiles = updated,
            activeProfileId = target.id,
            activeEndpointOverride = null,
            pendingPairCode = null,
            pendingDeepLinkPath = null,
            reloadNonce = current.reloadNonce + 1
        )
    }

    fun removeProfile(id: String) {
        val current = _state.value
        val updated = current.profiles.filterNot { it.id == id }
        val nextActive = if (current.activeProfileId == id) updated.firstOrNull()?.id else current.activeProfileId
        persist(updated, nextActive)
        _state.value = current.copy(
            profiles = updated,
            activeProfileId = nextActive,
            activeEndpointOverride = if (current.activeProfileId == id) null else current.activeEndpointOverride,
            pendingPairCode = if (current.activeProfileId == id) null else current.pendingPairCode,
            pendingDeepLinkPath = if (current.activeProfileId == id) null else current.pendingDeepLinkPath,
            reloadNonce = current.reloadNonce + 1
        )
    }

    fun switchEndpoint(url: String) {
        val current = _state.value
        _state.value = current.copy(
            activeEndpointOverride = url,
            reloadNonce = current.reloadNonce + 1
        )
    }

    fun consumePairCode() {
        val current = _state.value
        if (current.pendingPairCode != null) {
            _state.value = current.copy(pendingPairCode = null)
        }
    }

    fun triggerReload() {
        val current = _state.value
        _state.value = current.copy(reloadNonce = current.reloadNonce + 1)
    }

    fun handleIncomingUri(rawUri: String?): Boolean {
        val raw = rawUri?.trim()?.takeIf { it.isNotEmpty() } ?: return false
        val uri = runCatching { URI(raw) }.getOrNull() ?: return false
        val scheme = uri.scheme?.lowercase().orEmpty()
        val host = uri.host?.lowercase().orEmpty()

        if (scheme == "agy" || scheme == "multigravity" || scheme == "antigravity") {
            if (host == "pair") {
                val parsed = PairingLinkParser.parse(raw) ?: return false
                connect(parsed)
                return true
            }
            if (host == "session" || host == "cascade") {
                val id = uri.path.orEmpty().trim('/')
                if (id.isNotEmpty() && _state.value.activeProfile != null) {
                    val current = _state.value
                    _state.value = current.copy(
                        pendingDeepLinkPath = "/?cascade=$id",
                        reloadNonce = current.reloadNonce + 1
                    )
                    return true
                }
            }
            return false
        }

        if (scheme == "http" || scheme == "https") {
            val parsed = PairingLinkParser.parse(raw) ?: return false
            connect(parsed)
            return true
        }
        return false
    }
}
