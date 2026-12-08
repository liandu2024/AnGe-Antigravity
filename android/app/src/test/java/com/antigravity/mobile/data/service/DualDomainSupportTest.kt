package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.PairingInfo
import kotlinx.coroutines.runBlocking
import okhttp3.OkHttpClient
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class DualDomainSupportTest {

    @Test
    fun cloudflareOptimizedDns_disabledInPrivateEdition() {
        assertFalse(CloudflareOptimizedDns.isCloudflareTunnelHost("agy.example.com"))
        assertFalse(CloudflareOptimizedDns.isCloudflareTunnelHost("example.com"))
    }

    @Test
    fun relayPoolResolver_disabledInPrivateEdition() {
        assertFalse(RelayPoolResolver.isOfficialOrPoolHost("https://agy.example.com"))
        assertFalse(RelayPoolResolver.isOfficialOrPoolHost("https://r-a1b2c3d4.byo-relay.example.com"))
        assertEquals("a1b2c3d4", RelayPoolResolver.extractSid("https://r-a1b2c3d4.proxy.example.com"))
    }

    @Test
    fun connectionManager_trustsPairedReverseProxyAndPrivateHostsOnly() {
        assertFalse(ConnectionManager.isRelayHost("agy.example.com"))
        assertFalse(ConnectionManager.isRelayHost("evil.example.com"))

        val info = PairingInfo(
            host = "agy.example.com",
            port = 443,
            code = "0123456789abcdef",
            ssl = true
        )
        assertTrue(
            ConnectionManager.isTrustedEndpoint(
                "https://agy.example.com",
                info,
                "https://agy.example.com"
            )
        )
        assertTrue(
            ConnectionManager.isTrustedEndpoint(
                "http://192.168.1.50:58900",
                info,
                "https://agy.example.com"
            )
        )
        assertFalse(
            ConnectionManager.isTrustedEndpoint(
                "http://agy.example.com",
                info,
                "https://agy.example.com"
            )
        )
        assertFalse(
            ConnectionManager.isValidAdvertisedCloudUrl(
                "https://attacker.example.com",
                prefs = null,
                trustedByE2ee = false
            )
        )
        assertTrue(
            ConnectionManager.isValidAdvertisedCloudUrl(
                "https://agy.example.com",
                prefs = null,
                trustedByE2ee = true
            )
        )
    }

    @Test
    fun relayPoolResolver_classifiesRelayPairingFailuresAccurately() {
        assertEquals(true to true, RelayPoolResolver.classifyRelayPairingFailure(503, """{"error":"gateway_offline"}"""))
        assertEquals(true to false, RelayPoolResolver.classifyRelayPairingFailure(503, """{"error":"relay_capacity_full"}"""))
        assertEquals(false to false, RelayPoolResolver.classifyRelayPairingFailure(503, """{"error":"upstream_not_connected"}"""))
        assertEquals(true to true, RelayPoolResolver.classifyRelayPairingFailure(530, "error code: 1033"))
        assertEquals(true to false, RelayPoolResolver.classifyRelayPairingFailure(502, """{"error":"gateway_unreachable"}"""))
        assertEquals(true to false, RelayPoolResolver.classifyRelayPairingFailure(429, """{"error":"tunnel_busy"}"""))
        assertEquals(false to false, RelayPoolResolver.classifyRelayPairingFailure(429, """{"error":"too many requests"}"""))
        assertEquals(false to false, RelayPoolResolver.classifyRelayPairingFailure(401, """{"error":"invalid_pairing_code"}"""))
        assertEquals(false to false, RelayPoolResolver.classifyRelayPairingFailure(426, """{"error":"e2ee_required"}"""))
    }

    @Test
    fun apiClient_formatsCloudflareTunnelOffline530Error() {
        val formatted = ApiClient.formatCloudflareTunnelOfflineError(530, "error code: 1033")
        assertTrue(!formatted.isNullOrBlank())
        assertTrue(formatted!!.contains("1033"))
        assertNull(ApiClient.formatCloudflareTunnelOfflineError(503, """{"error":"gateway_offline"}"""))
        assertNull(ApiClient.formatCloudflareTunnelOfflineError(530, "unrelated custom body"))
    }

    @Test
    fun relayPoolResolver_discoverPeerRelayForPairing_neverProbesExternalEndpoints() = runBlocking {
        var probeCalled = false
        val result = RelayPoolResolver.discoverPeerRelayForPairing(
            failedUrl = "https://agy.example.com",
            httpClient = OkHttpClient(),
            probeEndpoint = {
                probeCalled = true
                EndpointHealthStatus(it, isReachable = true, latencyMs = 10L)
            }
        )
        assertNull(result)
        assertFalse(probeCalled)
    }
}
