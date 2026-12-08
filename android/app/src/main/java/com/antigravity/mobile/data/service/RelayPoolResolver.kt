package com.antigravity.mobile.data.service

import okhttp3.OkHttpClient
import java.net.URI

/**
 * Private-network & reverse-proxy edition stub for relay pool resolution.
 * Managed public relay pools have been removed; this resolver never contacts
 * third-party dispatcher endpoints and preserves method signatures for callers.
 */
object RelayPoolResolver {
    data class PoolNode(
        val id: String,
        val region: String,
        val priority: Int,
        val hostTemplate: String
    )

    fun extractSid(cloudUrl: String?): String? {
        val raw = cloudUrl?.trim()?.takeIf { it.isNotEmpty() } ?: return null
        val host = try {
            URI(if (!raw.contains("://")) "https://$raw" else raw).host?.lowercase().orEmpty()
        } catch (_: Exception) {
            return null
        }
        val firstLabel = host.substringBefore('.')
        val candidate = if (firstLabel.startsWith("r-")) firstLabel.removePrefix("r-") else firstLabel
        if (candidate.length !in 6..16) return null
        if (!candidate.all { it in '0'..'9' || it in 'a'..'f' }) return null
        return candidate
    }

    fun isPoolDomainHost(host: String): Boolean = false

    fun isOfficialOrPoolHost(hostOrUrl: String): Boolean = false

    fun fetchPoolNodes(httpClient: OkHttpClient, forceRefresh: Boolean = false): List<PoolNode> = emptyList()

    suspend fun resolveReachableCloudUrl(
        currentCloudUrl: String?,
        prefs: PreferencesManager,
        connectionManager: ConnectionManager,
        httpClient: OkHttpClient
    ): String? = null

    fun classifyRelayPairingFailure(outerCode: Int, rawBody: String): Pair<Boolean, Boolean> {
        val snippet = rawBody.take(320).lowercase()
        return when (outerCode) {
            503 -> {
                if (snippet.contains("upstream_not_connected") ||
                    snippet.contains("antigravity upstream not connected") ||
                    snippet.contains("language_server")
                ) {
                    false to false
                } else {
                    true to snippet.contains("gateway_offline")
                }
            }
            530 -> true to true
            502, 520, 521, 522, 523, 524 -> true to false
            429 -> snippet.contains("tunnel_busy") to false
            else -> false to false
        }
    }

    suspend fun discoverPeerRelayForPairing(
        failedUrl: String,
        httpClient: OkHttpClient,
        probeEndpoint: suspend (String) -> EndpointHealthStatus
    ): String? = null
}
