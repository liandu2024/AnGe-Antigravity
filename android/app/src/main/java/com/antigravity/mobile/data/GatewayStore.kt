package com.antigravity.mobile.data

import android.content.Context
import android.content.SharedPreferences
import com.antigravity.mobile.GatewayNotificationService
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonObject
import okhttp3.Request
import java.net.URI
import java.net.URLDecoder
import java.net.URLEncoder
import java.security.MessageDigest
import java.security.SecureRandom
import java.util.UUID

@Serializable
data class GatewayProfile(
    val id: String = UUID.randomUUID().toString(),
    val name: String,
    val primaryUrl: String,
    val fallbackUrl: String? = null,
    val extraUrls: List<String> = emptyList(),
    val gatewayId: String? = null,
    val gatewayIdVerified: Boolean = false,
    val loggedInUsername: String? = null,
    val lastUsedAtMs: Long = System.currentTimeMillis()
) {
    val verifiedGatewayId: String?
        get() = gatewayId?.takeIf { gatewayIdVerified && it.isNotBlank() }

    fun matchesEndpoint(origin: String, requiredGatewayId: String? = null): Boolean {
        if (requiredGatewayId != null && verifiedGatewayId != requiredGatewayId) return false
        return allCandidateUrls.any { candidate ->
            EndpointFailoverTracker.extractOriginBaseUrl(candidate)?.equals(origin, ignoreCase = true) == true
        }
    }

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

data class ParsedGatewayAddress(
    val name: String,
    val primaryUrl: String,
    val fallbackUrl: String? = null,
    val extraUrls: List<String> = emptyList(),
    val gatewayId: String? = null
)

data class PkcePair(
    val verifier: String,
    val challenge: String
)

object PkceHelper {
    private val secureRandom = SecureRandom()
    private const val BASE64_URL_ALPHABET = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

    fun generate(): PkcePair {
        val raw = ByteArray(48)
        secureRandom.nextBytes(raw)
        val verifier = base64UrlNoPadding(raw)
        return PkcePair(verifier = verifier, challenge = computeChallenge(verifier))
    }

    fun computeChallenge(verifier: String): String {
        val digest = MessageDigest.getInstance("SHA-256")
            .digest(verifier.toByteArray(Charsets.US_ASCII))
        return base64UrlNoPadding(digest)
    }

    internal fun base64UrlNoPadding(bytes: ByteArray): String {
        val out = StringBuilder(((bytes.size + 2) / 3) * 4)
        var i = 0
        while (i < bytes.size) {
            val b0 = bytes[i].toInt() and 0xFF
            val hasB1 = i + 1 < bytes.size
            val hasB2 = i + 2 < bytes.size
            val b1 = if (hasB1) bytes[i + 1].toInt() and 0xFF else 0
            val b2 = if (hasB2) bytes[i + 2].toInt() and 0xFF else 0

            out.append(BASE64_URL_ALPHABET[b0 ushr 2])
            out.append(BASE64_URL_ALPHABET[((b0 and 0x03) shl 4) or (b1 ushr 4)])
            if (hasB1) {
                out.append(BASE64_URL_ALPHABET[((b1 and 0x0F) shl 2) or (b2 ushr 6)])
            }
            if (hasB2) {
                out.append(BASE64_URL_ALPHABET[b2 and 0x3F])
            }
            i += 3
        }
        return out.toString()
    }
}

data class GatewayProbeResult(
    val baseUrl: String,
    val reachable: Boolean,
    val isAccountsV2: Boolean,
    val isLegacyV1: Boolean,
    val initialized: Boolean,
    val authenticated: Boolean,
    val oidcEnabled: Boolean,
    val oidcDisplayName: String?,
    val gatewayId: String?,
    val gatewayName: String?,
    val version: String?,
    val errorMessage: String?
) {
    val statusSummary: String
        get() {
            if (!reachable) {
                return errorMessage ?: "无法连接到该网关地址"
            }
            if (isLegacyV1) {
                return "检测到旧版 v1 网关，请先将服务端升级至 v2.0.0+"
            }
            val verLabel = version?.trim()?.trimStart('v', 'V')?.takeIf { it.isNotEmpty() }?.let { "v$it" } ?: "v2.0"
            if (!initialized) {
                return "已检测到网关 · $verLabel · 待初始化管理员密码"
            }
            if (oidcEnabled) {
                val idp = oidcDisplayName?.takeIf { it.isNotBlank() } ?: "OIDC"
                return "已检测到网关 · $verLabel · 支持密码与 $idp 登录"
            }
            return "已检测到网关 · $verLabel · 支持账号密码登录"
        }
}

object GatewayProber {
    private val probeJson = Json { ignoreUnknownKeys = true }

    fun probe(baseUrl: String): GatewayProbeResult {
        val cleanBase = baseUrl.trim().trimEnd('/')
        val parsedUri = runCatching { URI(cleanBase) }.getOrNull()
        val host = parsedUri?.host?.trim('[', ']')?.takeIf { it.isNotEmpty() }
            ?: return GatewayProbeResult(
                baseUrl = cleanBase,
                reachable = false,
                isAccountsV2 = false,
                isLegacyV1 = false,
                initialized = false,
                authenticated = false,
                oidcEnabled = false,
                oidcDisplayName = null,
                gatewayId = null,
                gatewayName = null,
                version = null,
                errorMessage = "地址格式无效"
            )

        return try {
            val client = GatewayNotificationService.buildGatewayOkHttpClient(
                host = host,
                pingIntervalSec = 0,
                readTimeoutMs = 5_000L
            )
            val req = Request.Builder()
                .url("$cleanBase/api/v1/auth/status")
                .get()
                .build()
            client.newCall(req).execute().use { resp ->
                if (resp.code == 404 || resp.code == 410) {
                    return GatewayProbeResult(
                        baseUrl = cleanBase,
                        reachable = true,
                        isAccountsV2 = false,
                        isLegacyV1 = true,
                        initialized = false,
                        authenticated = false,
                        oidcEnabled = false,
                        oidcDisplayName = null,
                        gatewayId = null,
                        gatewayName = null,
                        version = null,
                        errorMessage = null
                    )
                }
                if (resp.code != 200) {
                    return GatewayProbeResult(
                        baseUrl = cleanBase,
                        reachable = false,
                        isAccountsV2 = false,
                        isLegacyV1 = false,
                        initialized = false,
                        authenticated = false,
                        oidcEnabled = false,
                        oidcDisplayName = null,
                        gatewayId = null,
                        gatewayName = null,
                        version = null,
                        errorMessage = "网关返回异常状态 (${resp.code})"
                    )
                }
                val rawBody = resp.body?.string().orEmpty()
                val obj = runCatching { probeJson.parseToJsonElement(rawBody).jsonObject }.getOrNull()
                    ?: return GatewayProbeResult(
                        baseUrl = cleanBase,
                        reachable = false,
                        isAccountsV2 = false,
                        isLegacyV1 = false,
                        initialized = false,
                        authenticated = false,
                        oidcEnabled = false,
                        oidcDisplayName = null,
                        gatewayId = null,
                        gatewayName = null,
                        version = null,
                        errorMessage = "网关状态响应格式无效"
                    )

                fun str(key: String): String? =
                    (obj[key] as? JsonPrimitive)?.contentOrNull?.trim()?.takeIf { it.isNotEmpty() }

                fun bool(key: String): Boolean? =
                    (obj[key] as? JsonPrimitive)?.booleanOrNull

                val authMode = str("auth_mode").orEmpty()
                val isV2 = authMode == "accounts_v2" || bool("initialized") != null
                GatewayProbeResult(
                    baseUrl = cleanBase,
                    reachable = true,
                    isAccountsV2 = isV2,
                    isLegacyV1 = !isV2,
                    initialized = bool("initialized") ?: false,
                    authenticated = bool("authenticated") ?: false,
                    oidcEnabled = bool("oidc_enabled") ?: false,
                    oidcDisplayName = str("oidc_display_name"),
                    gatewayId = str("gateway_id"),
                    gatewayName = str("gateway_name"),
                    version = str("version"),
                    errorMessage = null
                )
            }
        } catch (t: Throwable) {
            GatewayProbeResult(
                baseUrl = cleanBase,
                reachable = false,
                isAccountsV2 = false,
                isLegacyV1 = false,
                initialized = false,
                authenticated = false,
                oidcEnabled = false,
                oidcDisplayName = null,
                gatewayId = null,
                gatewayName = null,
                version = null,
                errorMessage = "无法连接：${t.localizedMessage ?: "网络不可达"}"
            )
        }
    }
}

object PairingLinkParser {
    private val schemeSep = ":" + "//"
    private val retiredSchemes = setOf("agy", "multigravity", "antigravity")

    fun deriveEndpointGatewayId(primaryUrl: String): String {
        return "origin:" + primaryUrl.trim().lowercase()
    }

    fun normalizeHostKey(rawHost: String?): String? {
        val cleaned = rawHost
            ?.trim()
            ?.trim('[', ']')
            ?.lowercase()
            .orEmpty()
        return cleaned.ifEmpty { null }
    }

    fun isValidIpv4Literal(raw: String): Boolean {
        val parts = raw.trim().split('.')
        if (parts.size != 4) return false
        for (part in parts) {
            if (part.length !in 1..3 || !part.all { it in '0'..'9' }) return false
            val value = part.toIntOrNull() ?: return false
            if (value !in 0..255) return false
        }
        return true
    }

    fun isPrivateOrLocalHost(rawHost: String?): Boolean {
        val host = normalizeHostKey(rawHost) ?: return false

        if (host == "localhost" ||
            host == "::1" ||
            host == "::" ||
            host.endsWith(".local") ||
            host.endsWith(".lan") ||
            host.endsWith(".home.arpa")
        ) {
            return true
        }

        if (isValidIpv4Literal(host)) {
            val octets = host.split('.').map { it.toInt() }
            if (octets[0] == 0 && octets[1] == 0 && octets[2] == 0 && octets[3] == 0) return true
            if (octets[0] == 127 || octets[0] == 10) return true
            if (octets[0] == 192 && octets[1] == 168) return true
            if (octets[0] == 169 && octets[1] == 254) return true
            if (octets[0] == 172 && octets[1] in 16..31) return true
            if (octets[0] == 100 && octets[1] in 64..127) return true
            return false
        }

        if (isValidBareIpv6Literal(host)) {
            val firstGroup = host.substringBefore(':')
            val word = firstGroup.toIntOrNull(16)
            if (word != null) {
                if ((word and 0xfe00) == 0xfc00) return true
                if ((word and 0xffc0) == 0xfe80) return true
            }
            return false
        }

        return false
    }

    fun isValidBareIpv6Literal(raw: String): Boolean {
        val candidate = raw.trim()
        if (candidate.isEmpty() ||
            candidate.startsWith("[") ||
            candidate.endsWith("]") ||
            candidate.contains(schemeSep) ||
            candidate.count { it == ':' } < 2 ||
            candidate.contains(":::")
        ) {
            return false
        }
        if (candidate.startsWith(":") && !candidate.startsWith("::")) return false
        if (candidate.endsWith(":") && !candidate.endsWith("::")) return false
        for (ch in candidate) {
            val isHex = ch in '0'..'9' || ch in 'a'..'f' || ch in 'A'..'F'
            if (!isHex && ch != ':' && ch != '.') return false
        }

        val doubleColonParts = candidate.split("::")
        if (doubleColonParts.size != 1 && doubleColonParts.size != 2) return false

        val leftTokens = if (doubleColonParts[0].isEmpty()) {
            emptyList()
        } else {
            doubleColonParts[0].split(":")
        }
        val rightTokens = if (doubleColonParts.size == 2 && doubleColonParts[1].isNotEmpty()) {
            doubleColonParts[1].split(":")
        } else {
            emptyList()
        }
        if (leftTokens.any { it.isEmpty() } || rightTokens.any { it.isEmpty() }) return false

        val allTokens = leftTokens + rightTokens
        var groupCount = 0
        for ((idx, token) in allTokens.withIndex()) {
            if (token.contains('.')) {
                if (idx != allTokens.lastIndex) return false
                val octets = token.split('.')
                if (octets.size != 4) return false
                for (oct in octets) {
                    val v = oct.takeIf { it.length in 1..3 }?.toIntOrNull() ?: return false
                    if (v !in 0..255) return false
                }
                groupCount += 2
            } else {
                if (token.length !in 1..4) return false
                if (token.toIntOrNull(16) == null) return false
                groupCount += 1
            }
        }

        return if (doubleColonParts.size == 2) groupCount < 8 else groupCount == 8
    }

    fun isRetiredPairingScheme(raw: String): Boolean {
        val lower = raw.trim().lowercase()
        return retiredSchemes.any { scheme ->
            lower.startsWith("$scheme${schemeSep}pair")
        }
    }

    fun formatBaseUrl(host: String, port: Int, ssl: Boolean): String {
        val scheme = (if (ssl) "https" else "http") + schemeSep
        val bareHost = host.trim().trim('[', ']')
        val cleanHost = if (bareHost.contains(':')) "[$bareHost]" else bareHost
        if ((ssl && port == 443) || (!ssl && port == 80)) {
            return "$scheme$cleanHost"
        }
        return "$scheme$cleanHost:$port"
    }

    internal fun parseQueryParams(rawQuery: String?): List<Pair<String, String>> {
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

    fun parseGatewayUrl(rawInput: String): ParsedGatewayAddress? {
        val raw = rawInput.trim()
        if (raw.isEmpty() || isRetiredPairingScheme(raw)) return null
        val lower = raw.lowercase()
        val httpPrefix = "http$schemeSep"
        val httpsPrefix = "https$schemeSep"
        val hasScheme = lower.startsWith(httpPrefix) || lower.startsWith(httpsPrefix)
        val working = if (hasScheme) {
            raw
        } else {
            if (raw.contains(schemeSep)) return null
            val splitIdx = raw.indexOfFirst { it == '/' || it == '?' || it == '#' }
            val hostSegment = if (splitIdx >= 0) raw.substring(0, splitIdx) else raw
            val suffix = if (splitIdx >= 0) raw.substring(splitIdx) else ""
            if (hostSegment.isEmpty()) return null

            if (isValidBareIpv6Literal(hostSegment)) {
                val isLocal = isPrivateOrLocalHost(hostSegment)
                if (isLocal) {
                    "$httpPrefix[$hostSegment]:58900$suffix"
                } else {
                    "$httpsPrefix[$hostSegment]$suffix"
                }
            } else {
                if (hostSegment.startsWith("[")) {
                    val closeIdx = hostSegment.indexOf(']')
                    if (closeIdx <= 1) return null
                    val afterBracket = hostSegment.substring(closeIdx + 1)
                    if (afterBracket.isNotEmpty() && !afterBracket.startsWith(":")) return null
                }
                val bareHost = when {
                    hostSegment.startsWith("[") && hostSegment.contains("]") ->
                        hostSegment.substring(1, hostSegment.indexOf(']'))
                    hostSegment.count { it == ':' } == 1 ->
                        hostSegment.substringBeforeLast(':')
                    else -> hostSegment
                }
                val isLocal = isPrivateOrLocalHost(bareHost)
                val hasPort = if (hostSegment.startsWith("[")) {
                    hostSegment.substringAfter(']', "").startsWith(":")
                } else {
                    hostSegment.count { it == ':' } == 1
                }
                if (isLocal) {
                    if (hasPort) "$httpPrefix$hostSegment$suffix" else "$httpPrefix$hostSegment:58900$suffix"
                } else {
                    "$httpsPrefix$hostSegment$suffix"
                }
            }
        }

        val uri = runCatching { URI(working) }.getOrNull() ?: return null
        val scheme = uri.scheme?.lowercase() ?: return null
        if (scheme != "http" && scheme != "https") return null
        val host = uri.host?.takeIf { it.isNotBlank() } ?: return null
        val bareHost = host.trim('[', ']')
        if (bareHost.contains(':') && !isValidBareIpv6Literal(bareHost)) return null

        val ssl = scheme == "https"
        val port = when {
            uri.port == -1 -> if (ssl) 443 else 80
            uri.port in 1..65535 -> uri.port
            else -> return null
        }
        val primaryUrl = formatBaseUrl(bareHost, port, ssl)

        val queryParams = parseQueryParams(uri.rawQuery)
        val queryGw = queryParams
            .firstOrNull {
                it.first.equals("gw", ignoreCase = true) ||
                    it.first.equals("gateway_id", ignoreCase = true) ||
                    it.first.equals("gatewayid", ignoreCase = true)
            }
            ?.second
            ?.trim()
            ?.takeIf { it.isNotEmpty() }

        return ParsedGatewayAddress(
            name = bareHost,
            primaryUrl = primaryUrl,
            fallbackUrl = null,
            extraUrls = emptyList(),
            gatewayId = queryGw
        )
    }
}

data class PendingCascadeNavigation(
    val eventId: String,
    val cascadeId: String,
    val nodeId: String? = null,
    val gatewayId: String? = null
) {
    companion object {
        fun fromNotification(fields: Map<String, String>, urls: List<String>): PendingCascadeNavigation? {
            val params = fields.toList().toMutableList()
            for (url in urls) {
                val parsed = runCatching { URI(url) }.getOrNull() ?: return null
                params.addAll(PairingLinkParser.parseQueryParams(parsed.rawQuery))
            }
            fun values(vararg names: String) = params.mapNotNull { (key, raw) ->
                val name = key.lowercase()
                if (name !in names) return@mapNotNull null
                val value = raw.trim()
                if (name == "thread" && value.isNotEmpty() && !value.startsWith("cx_")) "cx_$value" else value
            }.distinct()
            val gateway = values("open_gateway_id", "gw", "gateway_id", "gatewayid").singleOrNull()
            val node = values("open_node_id", "node", "node_id", "nodeid", "mgy_node", "sourcenodeid", "source_node_id").singleOrNull()
            val cascade = values("open_cascade_id", "cascade", "cascadeid", "cascade_id", "thread").singleOrNull()
            val events = values("open_event_id", "event_id", "eventid").filter { it.isNotEmpty() }
            if (gateway.isNullOrBlank() || node.isNullOrBlank() || cascade.isNullOrBlank() ||
                cascade == "cx_" || events.size > 1
            ) return null
            return PendingCascadeNavigation(events.firstOrNull() ?: UUID.randomUUID().toString(), cascade, node, gateway)
        }
    }
}

class CascadeNavigationTracker {
    var pending: PendingCascadeNavigation? = null
        private set

    var inFlightEventId: String? = null
        private set

    private val acknowledgedKeys = LinkedHashSet<String>()
    private val issuedEventTokens = HashSet<String>()
    private val rawKeyByToken = HashMap<String, String>()
    private var attemptSeq: Int = 0

    private fun dedupKey(nav: PendingCascadeNavigation): String {
        return "${nav.gatewayId.orEmpty()}|${nav.nodeId.orEmpty()}|${nav.cascadeId}|${nav.eventId}"
    }

    private fun resolvedDedupKey(nav: PendingCascadeNavigation): String {
        return rawKeyByToken[nav.eventId] ?: dedupKey(nav)
    }

    fun cancelPending(attemptedEventId: String? = null) {
        val clean = attemptedEventId?.trim().orEmpty()
        if (clean.isNotEmpty()) {
            if (inFlightEventId == clean) inFlightEventId = null
            if (pending?.eventId == clean) pending = null
        } else {
            inFlightEventId = null
            pending = null
        }
    }

    fun isAcknowledged(
        eventId: String,
        cascadeId: String? = null,
        nodeId: String? = null,
        gatewayId: String? = null
    ): Boolean {
        val cleanEid = eventId.trim()
        if (cleanEid.isEmpty()) return false
        val mappedKey = rawKeyByToken[cleanEid]
        if (mappedKey != null) {
            return mappedKey in acknowledgedKeys
        }
        if (cascadeId != null) {
            val nav = PendingCascadeNavigation(
                eventId = cleanEid,
                cascadeId = cascadeId.trim(),
                nodeId = nodeId?.trim()?.takeIf { it.isNotEmpty() },
                gatewayId = gatewayId?.trim()?.takeIf { it.isNotEmpty() }
            )
            return dedupKey(nav) in acknowledgedKeys
        }
        val suffix = "|$cleanEid"
        return acknowledgedKeys.any { it.endsWith(suffix) }
    }

    fun enqueue(
        cascadeId: String,
        eventId: String = UUID.randomUUID().toString(),
        nodeId: String? = null,
        gatewayId: String? = null
    ): PendingCascadeNavigation? {
        val cleanCid = cascadeId.trim()
        val cleanEid = eventId.trim()
        val cleanNode = nodeId?.trim()?.takeIf { it.isNotEmpty() }
        val cleanGw = gatewayId?.trim()?.takeIf { it.isNotEmpty() }
        if (cleanCid.isEmpty() || cleanEid.isEmpty()) return null
        val rawNav = PendingCascadeNavigation(
            eventId = cleanEid,
            cascadeId = cleanCid,
            nodeId = cleanNode,
            gatewayId = cleanGw
        )
        val rawKey = dedupKey(rawNav)
        if (rawKey in acknowledgedKeys) return null
        val attemptToken = if (cleanEid !in issuedEventTokens) {
            cleanEid
        } else {
            var candidate: String
            do {
                attemptSeq += 1
                candidate = "$cleanEid#$attemptSeq"
            } while (candidate in issuedEventTokens)
            candidate
        }
        issuedEventTokens.add(attemptToken)
        rawKeyByToken[attemptToken] = rawKey
        val nav = PendingCascadeNavigation(
            eventId = attemptToken,
            cascadeId = cleanCid,
            nodeId = cleanNode,
            gatewayId = cleanGw
        )
        val prevPending = pending
        if (inFlightEventId != attemptToken || (prevPending != null && resolvedDedupKey(prevPending) != rawKey)) {
            inFlightEventId = null
        }
        pending = nav
        return nav
    }

    fun tryBeginAttempt(eventId: String): Boolean {
        val clean = eventId.trim()
        val current = pending ?: return false
        if (clean.isEmpty() || current.eventId != clean || resolvedDedupKey(current) in acknowledgedKeys) return false
        if (inFlightEventId == clean) return false
        inFlightEventId = clean
        return true
    }

    fun finishAttempt(eventId: String) {
        val clean = eventId.trim()
        if (clean.isNotEmpty() && inFlightEventId == clean) {
            inFlightEventId = null
        }
    }

    fun resetInFlight() {
        inFlightEventId = null
    }

    fun acknowledge(
        rawResult: String?,
        attemptedEventId: String
    ): Boolean {
        val cleanAttempt = attemptedEventId.trim()
        if (inFlightEventId == cleanAttempt) {
            inFlightEventId = null
        }
        val current = pending ?: return false
        if (cleanAttempt.isEmpty() || current.eventId != cleanAttempt) return false
        val normalized = normalizeEvaluationResult(rawResult) ?: return false
        if (normalized != "ACK:$cleanAttempt") return false
        acknowledgedKeys.add(resolvedDedupKey(current))
        while (acknowledgedKeys.size > 64) {
            val oldest = acknowledgedKeys.iterator().next()
            acknowledgedKeys.remove(oldest)
        }
        pending = null
        return true
    }

    companion object {
        fun normalizeEvaluationResult(raw: String?): String? {
            if (raw == null) return null
            var trimmed = raw.trim()
            if (trimmed.length >= 2 && trimmed.startsWith("\"") && trimmed.endsWith("\"")) {
                trimmed = trimmed.substring(1, trimmed.length - 1)
                    .replace("\\\"", "\"")
                    .replace("\\\\", "\\")
            }
            return trimmed.ifEmpty { null }
        }

        internal fun jsStringLiteral(value: String): String {
            val sb = StringBuilder(value.length + 2)
            sb.append('"')
            for (ch in value) {
                when (ch) {
                    '"' -> sb.append("\\\"")
                    '\\' -> sb.append("\\\\")
                    '\b' -> sb.append("\\b")
                    '\u000C' -> sb.append("\\f")
                    '\n' -> sb.append("\\n")
                    '\r' -> sb.append("\\r")
                    '\t' -> sb.append("\\t")
                    '<' -> sb.append("\\u003c")
                    '>' -> sb.append("\\u003e")
                    '\u2028' -> sb.append("\\u2028")
                    '\u2029' -> sb.append("\\u2029")
                    else -> if (ch.code < 0x20) {
                        sb.append(String.format("\\u%04x", ch.code))
                    } else {
                        sb.append(ch)
                    }
                }
            }
            sb.append('"')
            return sb.toString()
        }

        fun buildDispatchScript(navigation: PendingCascadeNavigation): String {
            val eidLit = jsStringLiteral(navigation.eventId)
            val cidLit = jsStringLiteral(navigation.cascadeId)
            val nidLit = jsStringLiteral(navigation.nodeId?.trim().orEmpty())
            val gwLit = jsStringLiteral(navigation.gatewayId?.trim().orEmpty())
            return "(function(){try{" +
                "var eid=$eidLit;var cid=$cidLit;var nid=$nidLit;var gwid=$gwLit;" +
                "if(!cid||!eid){return \"PENDING\";}" +
                "var readPageGw=function(){" +
                "var loc=window.location||{},id=\"\",conflict=false;" +
                "var add=function(v){v=String(v||\"\").trim();if(!v)return;if(id&&v!==id)conflict=true;id=v;};" +
                "var query=function(q){" +
                "if(!q)return;" +
                "var text=String(q).split(\"#\")[0],i=text.indexOf(\"?\");" +
                "if(i>=0)text=text.slice(i+1);" +
                "text.split(\"&\").forEach(function(item){" +
                "var p=item.indexOf(\"=\");if(p<0)return;" +
                "var k=decodeURIComponent(item.slice(0,p)).toLowerCase();" +
                "if(k===\"gw\"||k===\"gateway_id\"||k===\"gatewayid\")add(decodeURIComponent(item.slice(p+1)));" +
                "});" +
                "};" +
                "if(loc.href&&loc.href.indexOf(\"?\")>=0)query(loc.href);" +
                "query(loc.search);query(window.__MGY_ENTRY_SEARCH__);" +
                "add(window.__MGY_GATEWAY_ID__);add(window.__AGY_GATEWAY_ID__);" +
                "return conflict?\"\":id;" +
                "};" +
                "var pageGw=readPageGw();if(!gwid||!nid||pageGw!==gwid){return \"PENDING\";}" +
                "var key=gwid+\"|\"+nid+\"|\"+cid+\"|\"+eid;" +
                "var st=(window.__AGY_CASCADE_NAV_STATE__=window.__AGY_CASCADE_NAV_STATE__||{});" +
                "if(st[key]===\"done\"||window.__AGY_LAST_ACKED_CASCADE_KEY__===key){st[key]=\"done\";return \"ACK:\" + eid;}" +
                "if(st[key]===\"inflight\"){return \"INFLIGHT:\" + eid;}" +
                "var rts=(window.__AGY_CASCADE_REDIRECT_TS__=window.__AGY_CASCADE_REDIRECT_TS__||{});" +
                "if(rts[key]&&(Date.now()-rts[key])<300){return \"PENDING\";}" +
                "if(typeof window.__agyOpenCascade === \"function\"){" +
                "if(window.__agyOpenCascade.__mgyEngineWrapped===true&&!window.__MGY_DESKTOP_POWER_TOOLS_LOADED__&&cid.indexOf(\"cx_\")!==0){return \"PENDING\";}" +
                "var isNotReady=function(v){return v==null||v===false||v===\"PENDING\"||(!!v&&typeof v===\"object\"&&(v.ok===false||v.ready===false||v.pending===true||v.redirecting===true||v.status===\"pending\"||v.status===\"retry\"));};" +
                "var meta={eventId:eid,cascadeId:cid,nodeId:nid,gatewayId:gwid};" +
                "var loc=window.location;" +
                "var curPath=(loc&&typeof loc.pathname===\"string\")?loc.pathname:\"\";" +
                "var didRedirect=false;var origAssign=null;var origReplace=null;var hookedLoc=false;" +
                "if(loc){try{if(typeof loc.assign===\"function\"){origAssign=loc.assign;loc.assign=function(){didRedirect=true;return origAssign.apply(this,arguments);};hookedLoc=true;}if(typeof loc.replace===\"function\"){origReplace=loc.replace;loc.replace=function(){didRedirect=true;return origReplace.apply(this,arguments);};hookedLoc=true;}}catch(_){}}" +
                "st[key]=\"inflight\";" +
                "var res;try{res=nid?window.__agyOpenCascade(cid,nid,meta):window.__agyOpenCascade(cid,undefined,meta);}catch(_){delete st[key];return \"PENDING\";}finally{if(hookedLoc&&loc){try{if(origAssign)loc.assign=origAssign;if(origReplace)loc.replace=origReplace;}catch(_){}}}" +
                "if(!didRedirect&&curPath){if(curPath.indexOf(\"/desktop\")===0&&cid.indexOf(\"cx_\")===0){didRedirect=true;}else if(curPath.indexOf(\"/chatgpt\")===0&&cid.indexOf(\"cx_\")!==0&&(!window.state||String(window.state.activeThreadId||\"\")!==cid)){didRedirect=true;}}" +
                "if(didRedirect){delete st[key];rts[key]=Date.now();return \"PENDING\";}" +
                "if(isNotReady(res)){delete st[key];return \"PENDING\";}" +
                "if(res&&(typeof res===\"object\"||typeof res===\"function\")&&typeof res.then===\"function\"){" +
                "res.then(function(ok){" +
                "if(isNotReady(ok)){if(st[key]===\"inflight\")delete st[key];return;}" +
                "st[key]=\"done\";window.__AGY_LAST_ACKED_CASCADE_KEY__=key;" +
                "try{if(window.webkit&&window.webkit.messageHandlers&&window.webkit.messageHandlers.agyNative){window.webkit.messageHandlers.agyNative.postMessage({type:\"cascadeNavAck\",eventId:eid});}}catch(_){}" +
                "try{if(window.AgyNative&&typeof window.AgyNative.onCascadeNavAck===\"function\"){window.AgyNative.onCascadeNavAck(eid);}}catch(_){}" +
                "},function(){if(st[key]===\"inflight\")delete st[key];});" +
                "return \"INFLIGHT:\" + eid;" +
                "}" +
                "st[key]=\"done\";window.__AGY_LAST_ACKED_CASCADE_KEY__=key;" +
                "return \"ACK:\" + eid;" +
                "}" +
                "return \"PENDING\";" +
                "}catch(_){return \"PENDING\";}})();"
        }
    }
}

class EndpointFailoverTracker {
    private var activeProfileId: String? = null
    private var activeRoundId: Long = -1L
    private var navigationSeq: Long = 0L
    private var currentBaseUrl: String? = null
    private var currentTargetFailed: Boolean = false
    private var requestedDocument: String? = null
    private val retiredDocuments = mutableSetOf<String>()

    private fun documentKey(url: String?): String? =
        url?.substringBefore('#')?.substringBefore('?')?.trimEnd('/')?.lowercase()

    private fun trackDocument(url: String?) {
        val target = documentKey(url)
        requestedDocument?.takeIf { it != target }?.let(retiredDocuments::add)
        retiredDocuments.remove(target)
        requestedDocument = target
    }
    private val attemptedBaseUrls = LinkedHashSet<String>()
    private val failedBaseUrls = LinkedHashSet<String>()
    private val abandonedOrigins = LinkedHashSet<String>()
    private val supersededOrigins = LinkedHashSet<String>()

    val attemptedSnapshot: Set<String>
        get() = attemptedBaseUrls.toSet()

    val activeBaseUrl: String?
        get() = currentBaseUrl

    val currentRoundId: Long
        get() = activeRoundId

    val currentNavigationSeq: Long
        get() = navigationSeq

    companion object {
        fun normalizeCandidateUrl(raw: String?): String? {
            val trimmed = raw?.trim()?.trimEnd('/').orEmpty()
            return trimmed.ifEmpty { null }
        }

        fun extractOriginBaseUrl(fullOrBaseUrl: String?): String? {
            val clean = normalizeCandidateUrl(fullOrBaseUrl) ?: return null
            val uri = runCatching { URI(clean) }.getOrNull() ?: return clean
            val scheme = uri.scheme?.lowercase() ?: return clean
            val host = uri.host ?: return clean
            val bareHost = host.trim('[', ']')
            val ssl = scheme == "https"
            val port = if (uri.port in 1..65535) uri.port else if (ssl) 443 else 80
            return PairingLinkParser.formatBaseUrl(bareHost, port, ssl)
        }

        fun extractHostKey(fullOrBaseUrl: String?): String? {
            val clean = normalizeCandidateUrl(fullOrBaseUrl) ?: return null
            val uri = runCatching { URI(clean) }.getOrNull() ?: return null
            return PairingLinkParser.normalizeHostKey(uri.host)
        }
    }

    fun isCurrentNavigationUrl(
        urlOrBase: String?,
        trustedRedirectHosts: Set<String> = emptySet(),
        sequence: Long = navigationSeq
    ): Boolean {
        if (sequence != navigationSeq || documentKey(urlOrBase) in retiredDocuments) return false
        val target = currentBaseUrl ?: return false
        val origin = extractOriginBaseUrl(urlOrBase) ?: return false
        if (origin in failedBaseUrls || origin in abandonedOrigins || origin in supersededOrigins) return false
        if (origin.equals(target, ignoreCase = true)) return true
        val originHost = extractHostKey(origin) ?: return false
        val targetHost = extractHostKey(target)
        if (targetHost != null && originHost == targetHost) return true
        if (abandonedOrigins.any { extractHostKey(it) == originHost }) return false
        if (supersededOrigins.any { extractHostKey(it) == originHost && originHost != targetHost }) return false
        return originHost in trustedRedirectHosts
    }

    fun beginRound(profileId: String?, initialBaseUrl: String?, roundId: Long = activeRoundId + 1L) {
        if (activeProfileId != profileId) {
            retiredDocuments.clear()
            supersededOrigins.clear()
        }
        trackDocument(initialBaseUrl)
        activeProfileId = profileId
        activeRoundId = roundId
        navigationSeq += 1L
        attemptedBaseUrls.clear()
        failedBaseUrls.clear()
        abandonedOrigins.clear()
        val norm = extractOriginBaseUrl(initialBaseUrl)
        supersededOrigins.remove(norm)
        currentBaseUrl = norm
        currentTargetFailed = false
        if (norm != null) {
            attemptedBaseUrls.add(norm)
        }
    }

    fun syncNavigation(profileId: String?, targetUrlOrBase: String?, roundId: Long) {
        val norm = extractOriginBaseUrl(targetUrlOrBase)
        if (profileId != activeProfileId) {
            beginRound(profileId, targetUrlOrBase, roundId)
            return
        }
        trackDocument(targetUrlOrBase)
        if (roundId != activeRoundId) {
            val prevTarget = currentBaseUrl
            if (prevTarget == null || norm == null || norm.equals(prevTarget, ignoreCase = true)) {
                beginRound(profileId, targetUrlOrBase, roundId)
                return
            }
            val carryAbandoned = LinkedHashSet<String>()
            carryAbandoned.addAll(abandonedOrigins)
            carryAbandoned.add(prevTarget)
            carryAbandoned.removeAll { it.equals(norm, ignoreCase = true) }
            supersededOrigins.addAll(carryAbandoned)
            supersededOrigins.removeAll { it.equals(norm, ignoreCase = true) }
            activeRoundId = roundId
            navigationSeq += 1L
            abandonedOrigins.clear()
            abandonedOrigins.addAll(carryAbandoned)
            failedBaseUrls.removeAll { it.equals(norm, ignoreCase = true) }
            attemptedBaseUrls.clear()
            attemptedBaseUrls.addAll(carryAbandoned)
            attemptedBaseUrls.add(norm)
            currentBaseUrl = norm
            currentTargetFailed = false
            return
        }
        if (norm != currentBaseUrl) {
            currentBaseUrl?.let { prev ->
                if (!prev.equals(norm, ignoreCase = true)) {
                    abandonedOrigins.add(prev)
                    supersededOrigins.add(prev)
                }
            }
            if (norm != null) {
                abandonedOrigins.removeAll { it.equals(norm, ignoreCase = true) }
                supersededOrigins.removeAll { it.equals(norm, ignoreCase = true) }
            }
            navigationSeq += 1L
        }
        currentBaseUrl = norm
        currentTargetFailed = norm != null && norm in failedBaseUrls
        if (norm != null) {
            attemptedBaseUrls.add(norm)
        }
    }

    fun onMainFrameError(failedUrlOrBase: String?, candidates: List<String>, sequence: Long = navigationSeq): String? {
        if (sequence != navigationSeq || documentKey(failedUrlOrBase) in retiredDocuments) return null
        val failedOrigin = extractOriginBaseUrl(failedUrlOrBase)
        val curTarget = currentBaseUrl
        if (failedOrigin != null &&
            curTarget != null &&
            !failedOrigin.equals(curTarget, ignoreCase = true) &&
            extractHostKey(failedOrigin) != extractHostKey(curTarget)
        ) {
            failedBaseUrls.add(failedOrigin)
            abandonedOrigins.add(failedOrigin)
            supersededOrigins.add(failedOrigin)
            attemptedBaseUrls.add(failedOrigin)
            return null
        }

        failedOrigin?.let {
            failedBaseUrls.add(it)
            abandonedOrigins.add(it)
            supersededOrigins.add(it)
            attemptedBaseUrls.add(it)
        }
        curTarget?.let {
            failedBaseUrls.add(it)
            abandonedOrigins.add(it)
            supersededOrigins.add(it)
            attemptedBaseUrls.add(it)
        }
        currentTargetFailed = true

        for (rawCandidate in candidates) {
            val rawTrimmed = normalizeCandidateUrl(rawCandidate) ?: continue
            val normCandidate = extractOriginBaseUrl(rawTrimmed) ?: continue
            if (normCandidate !in attemptedBaseUrls) {
                abandonedOrigins.removeAll { it.equals(normCandidate, ignoreCase = true) }
                supersededOrigins.removeAll { it.equals(normCandidate, ignoreCase = true) }
                attemptedBaseUrls.add(normCandidate)
                trackDocument(rawTrimmed)
                currentBaseUrl = normCandidate
                currentTargetFailed = false
                navigationSeq += 1L
                return rawTrimmed
            }
        }
        return null
    }

    fun onMainFrameLoadSucceeded(
        loadedUrlOrBase: String? = currentBaseUrl,
        trustedRedirectHosts: Set<String> = emptySet(),
        sequence: Long = navigationSeq
    ): Boolean {
        if (sequence != navigationSeq || documentKey(loadedUrlOrBase) in retiredDocuments) return false
        if (currentTargetFailed) return false
        val norm = extractOriginBaseUrl(loadedUrlOrBase) ?: return false
        if (norm in failedBaseUrls || norm in abandonedOrigins || norm in supersededOrigins) return false
        if (currentBaseUrl != null && !isCurrentNavigationUrl(loadedUrlOrBase, trustedRedirectHosts, sequence)) {
            return false
        }
        attemptedBaseUrls.clear()
        failedBaseUrls.clear()
        abandonedOrigins.clear()
        supersededOrigins.removeAll { it.equals(norm, ignoreCase = true) }
        currentBaseUrl = norm
        currentTargetFailed = false
        attemptedBaseUrls.add(norm)
        return true
    }

    fun onManualRetry(retryUrlOrBase: String? = currentBaseUrl) {
        beginRound(activeProfileId, retryUrlOrBase ?: currentBaseUrl, activeRoundId + 1L)
    }

    fun onNetworkRestored(preferredUrlOrBase: String? = currentBaseUrl) {
        beginRound(activeProfileId, preferredUrlOrBase ?: currentBaseUrl, activeRoundId + 1L)
    }
}

data class GatewayUiState(
    val profiles: List<GatewayProfile> = emptyList(),
    val activeProfileId: String? = null,
    val activeEndpointOverride: String? = null,
    val pendingDeepLinkPath: String? = null,
    val reloadNonce: Long = 0L,
    val manualRoundNonce: Long = 0L,
    val isAutoFailoverHop: Boolean = false
) {
    val activeProfile: GatewayProfile?
        get() = profiles.firstOrNull { it.id == activeProfileId }

    val currentBaseUrl: String?
        get() = activeEndpointOverride?.takeIf { it.isNotBlank() } ?: activeProfile?.primaryUrl

    val candidateEndpoints: List<String>
        get() = activeProfile?.allCandidateUrls ?: emptyList()

    val allowedHosts: Set<String>
        get() = buildSet {
            activeProfile?.allCandidateUrls?.forEach { url ->
                runCatching { PairingLinkParser.normalizeHostKey(URI(url).host) }.getOrNull()?.let(::add)
            }
        }

    fun startingHostConnection(
        primaryUrl: String,
        fallbackUrl: String? = null,
        name: String? = null,
        gatewayId: String? = null,
        verified: Boolean = false
    ): GatewayUiState {
        val cleanPrimary = primaryUrl.trim()
        if (cleanPrimary.isEmpty()) return this
        val now = System.currentTimeMillis()
        val cleanFallback = fallbackUrl?.trim()?.takeIf { it.isNotEmpty() && !it.equals(cleanPrimary, ignoreCase = true) }
        val cleanGw = gatewayId?.trim()?.takeIf { it.isNotEmpty() }
        val cleanName = name?.trim()?.takeIf { it.isNotEmpty() }
        val fallbackHostLabel = runCatching { URI(cleanPrimary).host?.trim('[', ']') }.getOrNull()
            ?.takeIf { it.isNotEmpty() } ?: cleanPrimary

        val targetOrigin = EndpointFailoverTracker.extractOriginBaseUrl(cleanPrimary)
        val existing = profiles.firstOrNull {
            EndpointFailoverTracker.extractOriginBaseUrl(it.primaryUrl)?.equals(targetOrigin, ignoreCase = true) == true
        }

        val updatedProfile = if (existing != null) {
            existing.copy(
                name = cleanName ?: existing.name,
                fallbackUrl = cleanFallback ?: existing.fallbackUrl,
                gatewayId = cleanGw ?: existing.gatewayId ?: PairingLinkParser.deriveEndpointGatewayId(cleanPrimary),
                gatewayIdVerified = if (cleanGw != null && verified) true else existing.gatewayIdVerified,
                lastUsedAtMs = now
            )
        } else {
            GatewayProfile(
                name = cleanName ?: fallbackHostLabel,
                primaryUrl = cleanPrimary,
                fallbackUrl = cleanFallback,
                extraUrls = emptyList(),
                gatewayId = cleanGw ?: PairingLinkParser.deriveEndpointGatewayId(cleanPrimary),
                gatewayIdVerified = verified && cleanGw != null,
                loggedInUsername = null,
                lastUsedAtMs = now
            )
        }

        val updatedList = (listOf(updatedProfile) + profiles.filterNot { it.id == updatedProfile.id })
            .sortedByDescending { it.lastUsedAtMs }

        return copy(
            profiles = updatedList,
            activeProfileId = updatedProfile.id,
            activeEndpointOverride = null,
            pendingDeepLinkPath = null,
            reloadNonce = reloadNonce + 1,
            manualRoundNonce = manualRoundNonce + 1,
            isAutoFailoverHop = false
        )
    }

    fun recordingAuthSession(
        pageOrigin: String,
        gatewayId: String?,
        gatewayName: String?,
        username: String?,
        authenticated: Boolean
    ): GatewayUiState? {
        val profile = activeProfile ?: return null
        val activeOrigin = EndpointFailoverTracker.extractOriginBaseUrl(currentBaseUrl) ?: return null
        val reportedOrigin = EndpointFailoverTracker.extractOriginBaseUrl(pageOrigin) ?: return null
        if (!activeOrigin.equals(reportedOrigin, ignoreCase = true)) return null

        var updated = profile
        var changed = false

        val cleanGw = gatewayId?.trim()?.takeIf { it.isNotEmpty() }
        if (cleanGw != null && (updated.gatewayId != cleanGw || !updated.gatewayIdVerified)) {
            updated = updated.copy(gatewayId = cleanGw, gatewayIdVerified = true)
            changed = true
        }

        val cleanName = gatewayName?.trim()?.takeIf { it.isNotEmpty() }
        if (cleanName != null) {
            val hostLabel = runCatching { URI(updated.primaryUrl).host?.trim('[', ']') }.getOrNull().orEmpty()
            if (updated.name == hostLabel || updated.name.isBlank()) {
                updated = updated.copy(name = cleanName)
                changed = true
            }
        }

        val nextUser = if (authenticated) username?.trim()?.takeIf { it.isNotEmpty() } else null
        if (updated.loggedInUsername != nextUser) {
            updated = updated.copy(loggedInUsername = nextUser)
            changed = true
        }

        if (!changed) return null
        return copy(profiles = profiles.map { if (it.id == profile.id) updated else it })
    }

    fun removingProfile(id: String): GatewayUiState {
        val remaining = profiles.filterNot { it.id == id }
        if (remaining.size == profiles.size) return this
        if (id != activeProfileId) return copy(profiles = remaining)
        return GatewayUiState(
            profiles = remaining,
            activeProfileId = remaining.firstOrNull()?.id,
            reloadNonce = reloadNonce + 1,
            manualRoundNonce = manualRoundNonce + 1
        )
    }

    fun openingSession(uri: URI): GatewayUiState? {
        val profile = activeProfile ?: return null
        val id = uri.path.orEmpty().trim('/').trim()
        if (id.isEmpty() || id == "cx_") return null
        val nodes = mutableSetOf<String>()
        for ((name, raw) in PairingLinkParser.parseQueryParams(uri.rawQuery)) {
            val value = raw.trim()
            when (name.lowercase()) {
                "gw", "gateway_id", "gatewayid" ->
                    if (value.isEmpty() || value != profile.verifiedGatewayId) return null
                "node", "node_id", "nodeid", "mgy_node", "sourcenodeid", "source_node_id" -> {
                    if (value.isEmpty()) return null
                    nodes.add(value)
                }
            }
        }
        if (nodes.size > 1) return null
        return copy(
            pendingDeepLinkPath = makeNotificationDeepLinkPath(id, nodes.singleOrNull(), profile.verifiedGatewayId),
            reloadNonce = reloadNonce + 1,
            manualRoundNonce = manualRoundNonce + 1,
            isAutoFailoverHop = false
        )
    }

    internal fun makeNotificationDeepLinkPath(
        cascadeId: String,
        nodeId: String?,
        gatewayId: String?
    ): String {
        val cleanCid = cascadeId.trim()
        val params = mutableListOf<String>()
        val path = if (cleanCid.startsWith("cx_")) {
            val tid = cleanCid.removePrefix("cx_").trim()
            if (tid.isNotEmpty()) params.add("thread=${URLEncoder.encode(tid, "UTF-8")}")
            "/chatgpt"
        } else {
            if (cleanCid.isNotEmpty()) params.add("cascade=${URLEncoder.encode(cleanCid, "UTF-8")}")
            "/desktop"
        }
        nodeId?.trim()?.takeIf { it.isNotEmpty() }?.let {
            params.add("node=${URLEncoder.encode(it, "UTF-8")}")
        }
        gatewayId?.trim()?.takeIf { it.isNotEmpty() }?.let {
            params.add("gw=${URLEncoder.encode(it, "UTF-8")}")
        }
        return if (params.isEmpty()) path else "$path?${params.joinToString("&")}"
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
        val gateway = activeProfile?.verifiedGatewayId
        if (gateway == null || pendingDeepLinkPath != null) return combined
        return "$combined?gw=" + URLEncoder.encode(gateway, "UTF-8")
    }
}

class GatewayStore(context: Context) {
    companion object {
        private const val PREFS_NAME = "agy_pwa_gateway_store_v1"
        private const val KEY_PROFILES = "profiles_json"
        private const val KEY_ACTIVE_ID = "active_id"
        private val companionJson = Json { ignoreUnknownKeys = true; encodeDefaults = true }

        fun hasSavedProfiles(context: Context): Boolean {
            val prefs = context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            val raw = prefs.getString(KEY_PROFILES, null)?.trim().orEmpty()
            return raw.isNotEmpty() && raw != "[]"
        }

        fun isEndpointConfigured(context: Context, rawUrlOrOrigin: String?, requiredGatewayId: String? = null): Boolean {
            val targetOrigin = EndpointFailoverTracker.extractOriginBaseUrl(rawUrlOrOrigin) ?: return false
            val prefs = context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            val raw = prefs.getString(KEY_PROFILES, null)?.trim().orEmpty()
            if (raw.isEmpty() || raw == "[]") return false
            val profiles = runCatching { companionJson.decodeFromString<List<GatewayProfile>>(raw) }.getOrNull()
                ?: return false
            return profiles.any { it.matchesEndpoint(targetOrigin, requiredGatewayId) }
        }
    }

    private val appContext: Context = context.applicationContext
    private val prefs: SharedPreferences =
        appContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
    private val json = companionJson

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

    fun connectHost(
        primaryUrl: String,
        fallbackUrl: String? = null,
        name: String? = null,
        gatewayId: String? = null,
        verified: Boolean = false
    ) {
        val updated = _state.value.startingHostConnection(
            primaryUrl = primaryUrl,
            fallbackUrl = fallbackUrl,
            name = name,
            gatewayId = gatewayId,
            verified = verified
        )
        persist(updated.profiles, updated.activeProfileId)
        _state.value = updated
    }

    fun recordAuthSession(
        pageOrigin: String,
        gatewayId: String?,
        gatewayName: String?,
        username: String?,
        authenticated: Boolean
    ) {
        val updated = _state.value.recordingAuthSession(
            pageOrigin = pageOrigin,
            gatewayId = gatewayId,
            gatewayName = gatewayName,
            username = username,
            authenticated = authenticated
        ) ?: return
        persist(updated.profiles, updated.activeProfileId)
        _state.value = updated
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
            pendingDeepLinkPath = null,
            reloadNonce = current.reloadNonce + 1,
            manualRoundNonce = current.manualRoundNonce + 1,
            isAutoFailoverHop = false
        )
    }

    fun removeProfile(id: String) {
        val current = _state.value
        val nextState = current.removingProfile(id)
        if (nextState === current) return
        persist(nextState.profiles, nextState.activeProfileId)
        _state.value = nextState
        if (nextState.profiles.isEmpty()) {
            GatewayNotificationService.syncStop(appContext)
        } else if (current.activeProfileId != nextState.activeProfileId) {
            val nextBase = nextState.currentBaseUrl
            if (!nextBase.isNullOrBlank()) {
                GatewayNotificationService.syncStart(appContext, nextBase)
            } else {
                GatewayNotificationService.syncStop(appContext)
            }
        }
    }

    fun switchEndpoint(url: String) {
        val current = _state.value
        _state.value = current.copy(
            activeEndpointOverride = url,
            reloadNonce = current.reloadNonce + 1,
            manualRoundNonce = current.manualRoundNonce + 1,
            isAutoFailoverHop = false
        )
    }

    fun autoFailoverToEndpoint(url: String) {
        val current = _state.value
        _state.value = current.copy(
            activeEndpointOverride = url,
            reloadNonce = current.reloadNonce + 1,
            isAutoFailoverHop = true
        )
    }

    fun triggerReload() {
        val current = _state.value
        _state.value = current.copy(
            reloadNonce = current.reloadNonce + 1,
            manualRoundNonce = current.manualRoundNonce + 1,
            isAutoFailoverHop = false
        )
    }

    private fun notificationGatewayId(gatewayId: String?, hint: String?): String? {
        val ids = mutableSetOf<String>()
        gatewayId?.trim()?.takeIf { it.isNotEmpty() }?.let(ids::add)
        val query = runCatching { URI(hint.orEmpty()).rawQuery }.getOrNull()
        for ((key, value) in PairingLinkParser.parseQueryParams(query)) {
            if (key.lowercase() in setOf("gw", "gateway_id", "gatewayid") && value.isNotBlank()) ids.add(value.trim())
        }
        return ids.singleOrNull()
    }

    fun canDeliverNotificationToActiveGateway(
        gatewayId: String?,
        gatewayUrlHint: String? = null
    ): Boolean {
        val target = notificationGatewayId(gatewayId, gatewayUrlHint) ?: return false
        return _state.value.activeProfile?.verifiedGatewayId == target
    }

    fun routeToGatewayForNotification(
        gatewayId: String?,
        gatewayUrlHint: String?,
        cascadeId: String,
        nodeId: String?
    ): Boolean {
        val current = _state.value
        val effectiveGw = notificationGatewayId(gatewayId, gatewayUrlHint) ?: return false
        if (nodeId.isNullOrBlank()) return false
        val matched = current.profiles.firstOrNull { it.verifiedGatewayId == effectiveGw } ?: return false

        if (matched.id != current.activeProfileId) {
            val now = System.currentTimeMillis()
            val updated = current.profiles.map {
                if (it.id == matched.id) it.copy(lastUsedAtMs = now) else it
            }.sortedByDescending { it.lastUsedAtMs }
            persist(updated, matched.id)
            _state.value = current.copy(
                profiles = updated,
                activeProfileId = matched.id,
                activeEndpointOverride = null,
                pendingDeepLinkPath = current.makeNotificationDeepLinkPath(
                    cascadeId = cascadeId,
                    nodeId = nodeId,
                    gatewayId = effectiveGw.ifEmpty { null }
                ),
                reloadNonce = current.reloadNonce + 1,
                manualRoundNonce = current.manualRoundNonce + 1,
                isAutoFailoverHop = false
            )
            return true
        }
        return true
    }

    fun handleIncomingUri(rawUri: String?): Boolean {
        val raw = rawUri?.trim()?.takeIf { it.isNotEmpty() } ?: return false
        if (PairingLinkParser.isRetiredPairingScheme(raw)) return false
        val uri = runCatching { URI(raw) }.getOrNull() ?: return false
        val scheme = uri.scheme?.lowercase().orEmpty()
        val host = uri.host?.lowercase().orEmpty()

        if (scheme == "agy" || scheme == "multigravity" || scheme == "antigravity") {
            if (host == "session" || host == "cascade") {
                val updated = _state.value.openingSession(uri) ?: return false
                _state.value = updated
                return true
            }
            return false
        }

        if (scheme == "http" || scheme == "https") {
            val parsed = PairingLinkParser.parseGatewayUrl(raw) ?: return false
            connectHost(
                primaryUrl = parsed.primaryUrl,
                fallbackUrl = parsed.fallbackUrl,
                name = parsed.name,
                gatewayId = parsed.gatewayId,
                verified = false
            )
            return true
        }
        return false
    }
}
