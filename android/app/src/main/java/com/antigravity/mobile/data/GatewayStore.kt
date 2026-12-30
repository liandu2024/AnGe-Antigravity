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
    val gatewayId: String? = null,
    val gatewayIdVerified: Boolean = false,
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

data class ParsedPairingLink(
    val name: String,
    val primaryUrl: String,
    val fallbackUrl: String? = null,
    val extraUrls: List<String> = emptyList(),
    val pairCode: String? = null,
    val gatewayId: String? = null
)

object PairingLinkParser {
    private val schemeSep = ":" + "//"
    private val supportedSchemes = setOf("agy", "multigravity", "antigravity")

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

    private fun wrapBareIpv6IfNeeded(raw: String): String {
        val trimmed = raw.trim()
        return if (isValidBareIpv6Literal(trimmed)) "[$trimmed]" else trimmed
    }

    private fun isPairingUriChar(ch: Char): Boolean {
        return ch in '0'..'9' ||
            ch in 'A'..'Z' ||
            ch in 'a'..'z' ||
            ch in "-._~%+&=:/?[]"
    }

    private fun startsWithSupportedPairingScheme(raw: String): Boolean {
        val lower = raw.trim().lowercase()
        return supportedSchemes.any { scheme -> lower.startsWith(scheme + schemeSep) }
    }

    /**
     * Tolerantly extracts the first pairing URI even when copied from wrapped terminal output.
     */
    fun extractPairingUri(rawText: String): String? {
        val lines = rawText.replace("\r\n", "\n").replace("\r", "\n").split('\n')
        val prefixes = supportedSchemes.map { it + schemeSep + "pair?" }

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
        val scheme = (if (ssl) "https" else "http") + schemeSep
        val bareHost = host.trim().trim('[', ']')
        val cleanHost = if (bareHost.contains(':')) "[$bareHost]" else bareHost
        if ((ssl && port == 443) || (!ssl && port == 80)) {
            return "$scheme$cleanHost"
        }
        return "$scheme$cleanHost:$port"
    }

    private fun normalizeEndpointString(
        raw: String,
        defaultPort: Int,
        defaultSsl: Boolean,
        explicitPortOverride: Int? = null
    ): String? {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return null
        val lower = trimmed.lowercase()
        val httpPrefix = "http$schemeSep"
        val httpsPrefix = "https$schemeSep"
        val hasHttpScheme = lower.startsWith(httpPrefix) || lower.startsWith(httpsPrefix)

        if (!hasHttpScheme && trimmed.contains(schemeSep)) {
            return null
        }

        val synthetic = if (hasHttpScheme) {
            trimmed
        } else {
            val splitIdx = trimmed.indexOfFirst { it == '/' || it == '?' || it == '#' }
            val authority = if (splitIdx >= 0) trimmed.substring(0, splitIdx) else trimmed
            val suffix = if (splitIdx >= 0) trimmed.substring(splitIdx) else ""
            if (authority.isEmpty()) return null
            (if (defaultSsl) httpsPrefix else httpPrefix) + wrapBareIpv6IfNeeded(authority) + suffix
        }

        val uri = runCatching { URI(synthetic) }.getOrNull() ?: return null
        val host = uri.host?.takeIf { it.isNotBlank() } ?: return null
        val bareHost = host.trim('[', ']')
        if (bareHost.contains(':') && !isValidBareIpv6Literal(bareHost)) {
            return null
        }
        val ssl = if (hasHttpScheme) {
            uri.scheme.equals("https", ignoreCase = true)
        } else {
            defaultSsl
        }
        val port = when {
            uri.port in 1..65535 -> {
                if (explicitPortOverride != null && explicitPortOverride != uri.port) {
                    return null
                }
                uri.port
            }
            uri.port == -1 -> {
                if (explicitPortOverride != null) {
                    if (explicitPortOverride !in 1..65535) return null
                    explicitPortOverride
                } else if (hasHttpScheme) {
                    if (ssl) 443 else 80
                } else {
                    defaultPort
                }
            }
            else -> return null
        }
        return formatBaseUrl(bareHost, port, ssl)
    }

    private fun extractAuthorityHostForLocality(raw: String): String {
        val trimmed = raw.trim()
        val lower = trimmed.lowercase()
        val httpPrefix = "http$schemeSep"
        val httpsPrefix = "https$schemeSep"
        if (lower.startsWith(httpPrefix) || lower.startsWith(httpsPrefix)) {
            return runCatching { URI(trimmed).host }.getOrNull() ?: trimmed
        }
        val splitIdx = trimmed.indexOfFirst { it == '/' || it == '?' || it == '#' }
        val authority = if (splitIdx >= 0) trimmed.substring(0, splitIdx) else trimmed
        return when {
            authority.startsWith("[") && authority.contains("]") ->
                authority.substring(1, authority.indexOf(']'))
            !isValidBareIpv6Literal(authority) && authority.count { it == ':' } == 1 ->
                authority.substringBeforeLast(':')
            else -> authority
        }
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

    // A bare QR code is also a valid single-label host for manual entry.
    fun isBareScanCode(raw: String): Boolean =
        !raw.equals("localhost", ignoreCase = true) && raw.matches(Regex("[A-Za-z0-9_-]+"))

    fun parse(rawInput: String, overrideCode: String? = null): ParsedPairingLink? {
        val explicitCode = overrideCode?.trim()?.takeIf { it.isNotEmpty() }
        val trimmed = rawInput.trim()
        if (trimmed.isEmpty()) return null

        if (startsWithSupportedPairingScheme(trimmed)) {
            val extracted = extractPairingUri(rawInput)
            return if (extracted != null) {
                parsePairingUri(extracted, explicitCode)
            } else {
                parsePairingUri(trimmed, explicitCode)
            }
        }

        extractPairingUri(rawInput)?.let { extracted ->
            return parsePairingUri(extracted, explicitCode)
        }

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
        var explicitGatewayId: String? = null

        for ((rawKey, rawValue) in parseQueryParams(uri.rawQuery)) {
            val value = rawValue.trim()
            if (value.isEmpty()) continue
            when (rawKey.lowercase()) {
                "host", "public" -> host = value
                "port" -> {
                    val parsedPort = value.toIntOrNull()?.takeIf { it in 1..65535 } ?: return null
                    port = parsedPort
                }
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
                "gw", "gateway_id", "gatewayid" -> explicitGatewayId = value
            }
        }

        val rawHost = host ?: lanHost ?: relayHost ?: ddnsHost ?: return null
        val lowerRawHost = rawHost.lowercase()
        val rawHostHasHttps = lowerRawHost.startsWith("https$schemeSep")
        val rawHostHasHttp = lowerRawHost.startsWith("http$schemeSep")
        val isLocalPrimary = isPrivateOrLocalHost(extractAuthorityHostForLocality(rawHost))
        val effectivePort = port ?: when {
            rawHostHasHttps -> 443
            rawHostHasHttp -> 80
            sslExplicit == true -> 443
            sslExplicit == false -> if (isLocalPrimary) 58900 else 80
            isLocalPrimary -> 58900
            else -> 443
        }
        val effectiveSsl = when {
            rawHostHasHttps -> true
            rawHostHasHttp -> false
            sslExplicit != null -> sslExplicit
            effectivePort == 443 -> true
            else -> false
        }

        val primaryUrl = normalizeEndpointString(rawHost, effectivePort, effectiveSsl, port) ?: return null

        val alternates = mutableListOf<String>()
        if (lanHost != null) {
            // M01/M02: Full `http(s)` LAN URLs keep their own scheme & port; legacy bare `lan=<host>`
            // defaults to plain HTTP + 58900 and never copies public reverse-proxy HTTPS or custom ports.
            normalizeEndpointString(lanHost, 58900, false)?.let { lanUrl ->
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
            pairCode = explicitCode ?: code,
            gatewayId = explicitGatewayId
        )
    }

    private fun parseDirectUrl(raw: String, explicitCode: String?): ParsedPairingLink? {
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
        val queryCode = queryParams
            .firstOrNull { it.first.equals("pair_code", ignoreCase = true) || it.first.equals("code", ignoreCase = true) }
            ?.second
            ?.trim()
            ?.takeIf { it.isNotEmpty() }
        val queryGw = queryParams
            .firstOrNull {
                it.first.equals("gw", ignoreCase = true) ||
                    it.first.equals("gateway_id", ignoreCase = true) ||
                    it.first.equals("gatewayid", ignoreCase = true)
            }
            ?.second
            ?.trim()
            ?.takeIf { it.isNotEmpty() }

        return ParsedPairingLink(
            name = bareHost,
            primaryUrl = primaryUrl,
            fallbackUrl = null,
            extraUrls = emptyList(),
            pairCode = explicitCode ?: queryCode,
            gatewayId = queryGw
        )
    }
}

object LaunchUrlNavigationPolicy {
    private fun effectivePort(uri: URI, scheme: String): Int {
        return if (uri.port in 1..65535) uri.port else if (scheme == "https") 443 else 80
    }

    private fun normalizedPath(rawPath: String?): String {
        return if (rawPath.isNullOrEmpty()) "/" else rawPath
    }

    /**
     * Returns `true` when `nextUrl` differs from `previousUrl` solely by removing the consumed
     * `pair_code` query parameter while `reloadNonce` is unchanged and no main-frame load error is active.
     */
    fun shouldSkipReloadAfterPairCodeRemoval(
        previousUrl: String?,
        previousNonce: Long?,
        nextUrl: String,
        nextNonce: Long,
        hasLoadError: Boolean,
        verifiedGatewayId: String? = null
    ): Boolean {
        if (hasLoadError || previousUrl.isNullOrBlank() || previousNonce == null || previousNonce != nextNonce) {
            return false
        }
        val prevUri = runCatching { URI(previousUrl) }.getOrNull() ?: return false
        val nextUri = runCatching { URI(nextUrl) }.getOrNull() ?: return false

        val prevScheme = prevUri.scheme?.lowercase() ?: return false
        val nextScheme = nextUri.scheme?.lowercase() ?: return false
        if (prevScheme != nextScheme) return false

        val prevHost = PairingLinkParser.normalizeHostKey(prevUri.host) ?: return false
        val nextHost = PairingLinkParser.normalizeHostKey(nextUri.host) ?: return false
        if (prevHost != nextHost) return false

        if (effectivePort(prevUri, prevScheme) != effectivePort(nextUri, nextScheme)) return false
        if (normalizedPath(prevUri.rawPath) != normalizedPath(nextUri.rawPath)) return false
        if ((prevUri.rawFragment ?: "") != (nextUri.rawFragment ?: "")) return false

        val prevItems = PairingLinkParser.parseQueryParams(prevUri.rawQuery)
        val nextItems = PairingLinkParser.parseQueryParams(nextUri.rawQuery)

        val prevHadPairCode = prevItems.any { it.first.equals("pair_code", ignoreCase = true) }
        val nextHasPairCode = nextItems.any { it.first.equals("pair_code", ignoreCase = true) }
        if (!prevHadPairCode || nextHasPairCode) return false

        val prevRemaining = prevItems.filterNot { it.first.equals("pair_code", ignoreCase = true) }
        if (prevRemaining == nextItems) return true
        return !verifiedGatewayId.isNullOrBlank() && prevRemaining.isEmpty() &&
            nextItems == listOf("gw" to verifiedGatewayId)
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

    /**
     * Records `failedUrlOrBase` as attempted in the current round and selects the first candidate
     * from `candidates` not yet in `attemptedBaseUrls`. Ignores late error callbacks from an
     * already-abandoned navigation target, and returns `null` once all candidates have failed in
     * this round so the UI stops cycling and displays the error recovery overlay.
     */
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
    val pendingPairCode: String? = null,
    val expectedPairGatewayId: String? = null,
    val pendingProfileUpdate: GatewayProfile? = null,
    val completedPairAttempt: Long? = null,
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

    fun startingConnection(parsed: ParsedPairingLink): GatewayUiState {
        val now = System.currentTimeMillis()
        val existing = profiles.filter {
            it.primaryUrl.equals(parsed.primaryUrl, ignoreCase = true) &&
                (parsed.gatewayId == null || it.verifiedGatewayId == null || it.verifiedGatewayId == parsed.gatewayId)
        }.maxByOrNull { if (it.verifiedGatewayId != null) 1 else 0 }
        val trusted = existing?.takeIf { it.verifiedGatewayId != null }
        val proposed = if (existing != null) {
            existing.copy(
                name = parsed.name,
                fallbackUrl = parsed.fallbackUrl ?: trusted?.fallbackUrl,
                extraUrls = parsed.extraUrls.ifEmpty { trusted?.extraUrls.orEmpty() },
                gatewayIdVerified = false,
                gatewayId = parsed.gatewayId
                    ?: existing.gatewayId?.takeIf { it.isNotBlank() }
                    ?: PairingLinkParser.deriveEndpointGatewayId(parsed.primaryUrl),
                lastUsedAtMs = now
            )
        } else {
            GatewayProfile(
                name = parsed.name,
                primaryUrl = parsed.primaryUrl,
                fallbackUrl = parsed.fallbackUrl,
                extraUrls = parsed.extraUrls,
                gatewayId = parsed.gatewayId ?: PairingLinkParser.deriveEndpointGatewayId(parsed.primaryUrl),
                lastUsedAtMs = now
            )
        }

        // A scan can be cancelled, rejected or never submitted. Keep the saved
        // identity and its trusted endpoints unchanged until this attempt succeeds.
        val updatedProfile = trusted ?: proposed
        val updatedList = (listOf(updatedProfile) + profiles.filterNot { it.id == updatedProfile.id })
            .sortedByDescending { it.lastUsedAtMs }

        return copy(
            profiles = updatedList,
            activeProfileId = updatedProfile.id,
            activeEndpointOverride = null,
            pendingPairCode = parsed.pairCode,
            expectedPairGatewayId = parsed.gatewayId ?: trusted?.verifiedGatewayId,
            pendingProfileUpdate = proposed.takeIf { trusted != null && parsed.pairCode != null },
            pendingDeepLinkPath = null,
            reloadNonce = reloadNonce + 1,
            manualRoundNonce = manualRoundNonce + 1,
            isAutoFailoverHop = false
        )
    }

    fun completingPairing(attempt: Long, pageUrl: String, gatewayId: String): GatewayUiState? {
        val profile = activeProfile ?: return null
        val gateway = gatewayId.trim()
        val origin = EndpointFailoverTracker.extractOriginBaseUrl(currentBaseUrl) ?: return null
        if (attempt != reloadNonce || attempt == completedPairAttempt || gateway.isBlank() ||
            !origin.equals(EndpointFailoverTracker.extractOriginBaseUrl(pageUrl), ignoreCase = true)
        ) return null
        if (profile.verifiedGatewayId != null && profile.verifiedGatewayId != gateway) return null
        if (pendingPairCode != null && expectedPairGatewayId != null && expectedPairGatewayId != gateway) return null
        val verified = (pendingProfileUpdate?.takeIf { pendingPairCode != null && it.id == profile.id } ?: profile)
            .copy(gatewayId = gateway, gatewayIdVerified = true)
        return copy(
            profiles = profiles.map { if (it.id == profile.id) verified else it },
            pendingProfileUpdate = null,
            pendingPairCode = null,
            expectedPairGatewayId = null,
            completedPairAttempt = attempt
        )
    }

    fun removingProfile(id: String): GatewayUiState {
        val remaining = profiles.filterNot { it.id == id }
        if (remaining.size == profiles.size) return this
        // AndroidView is keyed by reloadNonce. Deleting a different profile
        // must leave the mounted workbench and its in-flight callbacks intact.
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
        val code = pendingPairCode?.takeIf { it.isNotBlank() } ?: run {
            if (gateway == null || pendingDeepLinkPath != null) return combined
            return "$combined?gw=" + URLEncoder.encode(gateway, "UTF-8")
        }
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

    fun connect(parsed: ParsedPairingLink) {
        val updated = _state.value.startingConnection(parsed)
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
            pendingPairCode = null,
            expectedPairGatewayId = null,
            pendingProfileUpdate = null,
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
            com.antigravity.mobile.GatewayNotificationService.syncStop(appContext)
        } else if (current.activeProfileId != nextState.activeProfileId) {
            val nextBase = nextState.currentBaseUrl
            if (!nextBase.isNullOrBlank()) {
                com.antigravity.mobile.GatewayNotificationService.syncStart(appContext, nextBase)
            } else {
                com.antigravity.mobile.GatewayNotificationService.syncStop(appContext)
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

    /** Capture this navigation before the asynchronous WebView callback is registered. */
    fun consumePairCode(): (String, String) -> Boolean {
        val attempt = _state.value.reloadNonce
        return complete@{ pageUrl, gatewayId ->
            val updated = _state.value.completingPairing(attempt, pageUrl, gatewayId) ?: return@complete false
            persist(updated.profiles, updated.activeProfileId)
            _state.value = updated
            true
        }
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
                pendingPairCode = null,
                expectedPairGatewayId = null,
                pendingProfileUpdate = null,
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
                val updated = _state.value.openingSession(uri) ?: return false
                _state.value = updated
                return true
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
