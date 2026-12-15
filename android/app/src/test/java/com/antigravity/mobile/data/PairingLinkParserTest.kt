package com.antigravity.mobile.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PairingLinkParserTest {

    @Test
    fun parsesStandardPublicAndLanPairingUri() {
        val parsed = PairingLinkParser.parse(
            "agy://pair?code=abc123&host=agy.example.com&lan=192.168.31.148&platform=darwin"
        )
        assertNotNull(parsed)
        assertEquals("https://agy.example.com", parsed!!.primaryUrl)
        assertEquals("http://192.168.31.148:58900", parsed.fallbackUrl)
        assertEquals("abc123", parsed.pairCode)
        assertEquals("Mac · agy.example.com", parsed.name)
    }

    @Test
    fun parsesLanOnlyPairingUri() {
        val parsed = PairingLinkParser.parse(
            "agy://pair?code=xyz789&host=192.168.50.9&port=58900&platform=windows"
        )
        assertNotNull(parsed)
        assertEquals("http://192.168.50.9:58900", parsed!!.primaryUrl)
        assertNull(parsed.fallbackUrl)
        assertEquals("xyz789", parsed.pairCode)
        assertEquals("Windows · 192.168.50.9", parsed.name)
    }

    @Test
    fun extractsWrappedTerminalClipboardPairingUri() {
        val wrapped = """
            Pairing URI:
              agy://pair?code=deadbeef1234&host=r-123456.multigravity.app
            &lan=10.0.0.8&platform=linux
            Done!
        """.trimIndent()
        val parsed = PairingLinkParser.parse(wrapped)
        assertNotNull(parsed)
        assertEquals("https://r-123456.multigravity.app", parsed!!.primaryUrl)
        assertEquals("http://10.0.0.8:58900", parsed.fallbackUrl)
        assertEquals("deadbeef1234", parsed.pairCode)
        assertEquals("Linux · r-123456.multigravity.app", parsed.name)
    }

    @Test
    fun parsesBareIpAndDomainAndDirectUrlWithQueryCode() {
        val lan = PairingLinkParser.parse("192.168.1.25")
        assertNotNull(lan)
        assertEquals("http://192.168.1.25:58900", lan!!.primaryUrl)

        val pub = PairingLinkParser.parse("work.example.com", overrideCode = "999999")
        assertNotNull(pub)
        assertEquals("https://work.example.com", pub!!.primaryUrl)
        assertEquals("999999", pub.pairCode)

        val direct = PairingLinkParser.parse("https://mac.example.com:8443/?pair_code=k77")
        assertNotNull(direct)
        assertEquals("https://mac.example.com:8443", direct!!.primaryUrl)
        assertEquals("k77", direct.pairCode)
    }

    @Test
    fun classifiesPrivateAndPublicHostsStrictlyForTlsBoundary() {
        assertTrue(PairingLinkParser.isPrivateOrLocalHost("localhost"))
        assertTrue(PairingLinkParser.isPrivateOrLocalHost("127.0.0.1"))
        assertTrue(PairingLinkParser.isPrivateOrLocalHost("192.168.1.2"))
        assertTrue(PairingLinkParser.isPrivateOrLocalHost("10.0.0.5"))
        assertTrue(PairingLinkParser.isPrivateOrLocalHost("172.20.0.1"))
        assertTrue(PairingLinkParser.isPrivateOrLocalHost("100.88.1.5"))
        assertTrue(PairingLinkParser.isPrivateOrLocalHost("macbook.local"))

        assertFalse(PairingLinkParser.isPrivateOrLocalHost("agy.example.com"))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost("r-123456.multigravity.app"))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost("172.32.0.1"))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost("8.8.8.8"))
    }

    @Test
    fun buildsLaunchUrlWithPairCodeAndDeepLink() {
        val profile = GatewayProfile(
            id = "g1",
            name = "Mac",
            primaryUrl = "https://agy.example.com",
            fallbackUrl = "http://192.168.1.10:58900"
        )
        val state = GatewayUiState(
            profiles = listOf(profile),
            activeProfileId = "g1",
            pendingPairCode = "code42",
            pendingDeepLinkPath = "/?cascade=abc-123"
        )
        assertEquals("https://agy.example.com/?cascade=abc-123&pair_code=code42", state.buildLaunchUrl())
        assertEquals("http://192.168.1.10:58900", state.nextFallbackEndpoint())
    }
}
