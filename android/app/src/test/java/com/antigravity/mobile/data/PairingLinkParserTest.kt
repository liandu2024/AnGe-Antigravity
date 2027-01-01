package com.antigravity.mobile.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.net.URI

class PairingLinkParserTest {
    private val sep = ":" + "//"
    private val pubDomain = "gw." + "example" + ".com"
    private val agyDomain = "agy." + "example" + ".com"
    private val workDomain = "work." + "example" + ".com"
    private val macDomain = "mac." + "example" + ".com"

    private fun httpU(hostPort: String) = "http$sep$hostPort"
    private fun httpsU(hostPort: String) = "https$sep$hostPort"
    private fun agyPair(query: String) = "agy${sep}pair?$query"
    private fun mgyPair(query: String) = "multigravity${sep}pair?$query"

    @Test
    fun retiredPairingSchemesAreRejectedCleanly() {
        assertTrue(PairingLinkParser.isRetiredPairingScheme(agyPair("code=abc&host=$pubDomain")))
        assertTrue(PairingLinkParser.isRetiredPairingScheme(mgyPair("code=abc&host=$pubDomain")))
        assertTrue(PairingLinkParser.isRetiredPairingScheme("antigravity${sep}pair?code=abc"))
        assertFalse(PairingLinkParser.isRetiredPairingScheme(httpsU(pubDomain)))
        assertFalse(PairingLinkParser.isRetiredPairingScheme("192.168.1.50:58900"))

        assertNull(PairingLinkParser.parseGatewayUrl(agyPair("code=abc&host=$pubDomain")))
        assertNull(PairingLinkParser.parseGatewayUrl(mgyPair("code=abc&host=$pubDomain")))
        assertNull(PairingLinkParser.parseGatewayUrl("ftp${sep}example.com"))
        assertNull(PairingLinkParser.parseGatewayUrl(""))
    }

    @Test
    fun pkceHelperComputesRfc7636S256VectorAndValidLengths() {
        // RFC 7636 Appendix B test vector
        val verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
        val expectedChallenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
        assertEquals(expectedChallenge, PkceHelper.computeChallenge(verifier))

        val pair = PkceHelper.generate()
        assertTrue("PKCE verifier length must be >= 43", pair.verifier.length >= 43)
        assertEquals("SHA-256 base64url challenge must be 43 chars", 43, pair.challenge.length)
        assertFalse(pair.verifier.contains('='))
        assertFalse(pair.verifier.contains('+'))
        assertFalse(pair.verifier.contains('/'))
        assertEquals(pair.challenge, PkceHelper.computeChallenge(pair.verifier))
    }

    @Test
    fun parsesDirectHostAddressesWithLocalityDefaultsAndIpv6Support() {
        val lan = PairingLinkParser.parseGatewayUrl("192.168.1.25")
        assertNotNull(lan)
        assertEquals(httpU("192.168.1.25:58900"), lan!!.primaryUrl)

        val lanPort = PairingLinkParser.parseGatewayUrl("192.168.50.9:59000/desktop?gw=GW1#top")
        assertNotNull(lanPort)
        assertEquals(httpU("192.168.50.9:59000"), lanPort!!.primaryUrl)
        assertEquals("GW1", lanPort.gatewayId)

        val pub = PairingLinkParser.parseGatewayUrl(workDomain)
        assertNotNull(pub)
        assertEquals(httpsU(workDomain), pub!!.primaryUrl)

        val direct = PairingLinkParser.parseGatewayUrl(httpsU("$macDomain:8443/auth"))
        assertNotNull(direct)
        assertEquals(httpsU("$macDomain:8443"), direct!!.primaryUrl)

        val bareV6 = PairingLinkParser.parseGatewayUrl("fd7a:115c:a1e0::1")
        assertEquals(httpU("[fd7a:115c:a1e0::1]:58900"), bareV6?.primaryUrl)

        val bracketV6 = PairingLinkParser.parseGatewayUrl("[fd7a:115c:a1e0::1]?gw=G6")
        assertEquals(httpU("[fd7a:115c:a1e0::1]:58900"), bracketV6?.primaryUrl)
        assertEquals("G6", bracketV6?.gatewayId)

        val httpsLocal = PairingLinkParser.parseGatewayUrl(httpsU("box.local"))
        assertEquals(httpsU("box.local"), httpsLocal?.primaryUrl)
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
        assertTrue(PairingLinkParser.isPrivateOrLocalHost("fd7a:115c:a1e0::1"))
        assertTrue(PairingLinkParser.isPrivateOrLocalHost("fe80::1"))

        assertFalse(PairingLinkParser.isPrivateOrLocalHost(agyDomain))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost("fdocs.example.com"))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost("fcloud.example.com"))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost("10.edge.example.com"))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost("192.168.proxy.example.com"))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost("10.20.30.300"))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost("172.32.0.1"))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost("8.8.8.8"))
    }

    @Test
    fun startingHostConnectionAndRecordingAuthSessionUpdatesIdentityAndUser() {
        val initial = GatewayUiState().startingHostConnection(
            primaryUrl = httpsU(pubDomain),
            fallbackUrl = httpU("192.168.1.10:58900"),
            name = pubDomain,
            gatewayId = null,
            verified = false
        )
        assertEquals(1, initial.profiles.size)
        assertEquals(httpsU(pubDomain), initial.currentBaseUrl)
        assertEquals(httpU("192.168.1.10:58900"), initial.nextFallbackEndpoint())
        assertNull(initial.activeProfile?.verifiedGatewayId)
        assertNull(initial.activeProfile?.loggedInUsername)

        // Wrong origin must be ignored
        assertNull(
            initial.recordingAuthSession(
                pageOrigin = httpsU(workDomain),
                gatewayId = "GW_WRONG",
                gatewayName = "Wrong",
                username = "alice",
                authenticated = true
            )
        )

        // Matching origin records verified gatewayId, gatewayName, and username
        val authed = initial.recordingAuthSession(
            pageOrigin = httpsU(pubDomain),
            gatewayId = "GW_A",
            gatewayName = "Mac Studio",
            username = "admin",
            authenticated = true
        )!!
        assertEquals("GW_A", authed.activeProfile?.verifiedGatewayId)
        assertEquals("Mac Studio", authed.activeProfile?.name)
        assertEquals("admin", authed.activeProfile?.loggedInUsername)
        assertEquals(httpsU("$pubDomain/?gw=GW_A"), authed.buildLaunchUrl())

        // Logout clears loggedInUsername while preserving verified gatewayId
        val loggedOut = authed.recordingAuthSession(
            pageOrigin = httpsU(pubDomain),
            gatewayId = "GW_A",
            gatewayName = "Mac Studio",
            username = "",
            authenticated = false
        )!!
        assertEquals("GW_A", loggedOut.activeProfile?.verifiedGatewayId)
        assertNull(loggedOut.activeProfile?.loggedInUsername)
    }

    @Test
    fun removingInactiveProfileKeepsTheMountedWorkbenchIntact() {
        val current = GatewayProfile(name = "A", primaryUrl = httpsU(pubDomain), gatewayId = "GA", gatewayIdVerified = true)
        val alternate = GatewayProfile(name = "B", primaryUrl = httpsU(workDomain))
        val state = GatewayUiState(
            profiles = listOf(current, alternate), activeProfileId = current.id,
            reloadNonce = 8, manualRoundNonce = 3, isAutoFailoverHop = true,
            pendingDeepLinkPath = "/chatgpt?thread=task"
        )
        assertEquals(state, state.removingProfile("unknown"))
        val retained = state.removingProfile(alternate.id)
        assertEquals(state.copy(profiles = listOf(current)), retained)
        val switched = state.removingProfile(current.id)
        assertEquals(alternate, switched.activeProfile)
        assertNull(switched.pendingDeepLinkPath)
        assertFalse(switched.isAutoFailoverHop)
        assertEquals(9L, switched.reloadNonce)
        assertEquals(4L, switched.manualRoundNonce)
        assertNull(switched.removingProfile(alternate.id).buildLaunchUrl())
    }

    @Test
    fun sessionLinksRetainTheGatewayNodeAndEngineWithoutSplittingEscapedIds() {
        val current = GatewayProfile(name = "A", primaryUrl = httpsU(pubDomain), gatewayId = "GA", gatewayIdVerified = true)
        val state = GatewayUiState(profiles = listOf(current), activeProfileId = current.id, isAutoFailoverHop = true)
        val opened = state.openingSession(URI("agy${sep}session/cx_task?gw=GA&node=node-A"))!!
        assertEquals(httpsU(pubDomain) + "/chatgpt?thread=task&node=node-A&gw=GA", opened.buildLaunchUrl())
        assertFalse(opened.isAutoFailoverHop)
        assertEquals(1L, opened.manualRoundNonce)
        val legacy = state.openingSession(URI("antigravity${sep}cascade/cas%26more?action=review"))!!
        assertEquals(httpsU(pubDomain) + "/desktop?cascade=cas%26more&gw=GA", legacy.buildLaunchUrl())
        assertNull(state.openingSession(URI("agy${sep}cascade/cas?gw=GB")))
        assertNull(state.openingSession(URI("agy${sep}cascade/cas?node=A&node_id=B")))
        assertNull(state.openingSession(URI("agy${sep}cascade/cx_")))
    }

    @Test
    fun successfulFailoverPreservesTheNotificationDocumentPath() {
        val a = httpsU(pubDomain)
        val b = httpsU(workDomain)
        for (path in listOf("/?gw=GA", "/chatgpt?thread=1&node=local&gw=GA", "/desktop?cascade=1&node=local&gw=GA")) {
            val tracker = EndpointFailoverTracker()
            tracker.syncNavigation("profile", a + path, 1L)
            val old = tracker.currentNavigationSeq
            assertEquals(b, tracker.onMainFrameError(a + path, listOf(a, b)))
            tracker.syncNavigation("profile", b + path, 1L)
            val hosts = setOf(pubDomain, workDomain)
            assertFalse(tracker.onMainFrameLoadSucceeded(a + path, hosts, old))
            assertTrue(path, tracker.onMainFrameLoadSucceeded(b + path, hosts, tracker.currentNavigationSeq))
            assertFalse(tracker.onMainFrameLoadSucceeded(a + path, hosts, old))
        }
    }

    @Test
    fun notificationRejectsConflictingExtrasAndLinks() {
        val fields = mapOf(
            "open_gateway_id" to "GB", "open_node_id" to "node-B",
            "open_cascade_id" to "cx_t", "open_event_id" to "event"
        )
        val urls = listOf("/chatgpt?thread=t&node=node-B&gw=GB")
        val expected = PendingCascadeNavigation("event", "cx_t", "node-B", "GB")
        assertEquals(expected, PendingCascadeNavigation.fromNotification(fields, urls))
        assertEquals(expected, PendingCascadeNavigation.fromNotification(fields, emptyList()))
        for ((key, value) in mapOf("gatewayId" to "GA", "nodeId" to "node-A", "cascadeId" to "cx_other")) {
            assertNull(PendingCascadeNavigation.fromNotification(fields + (key to value), urls))
        }
        assertNull(PendingCascadeNavigation.fromNotification(fields, listOf("/chatgpt?thread=t&node=node-A&gw=GB")))
        assertNull(PendingCascadeNavigation.fromNotification(fields - "open_gateway_id", emptyList()))
    }

    @Test
    fun backgroundFrameNeedsVerifiedIdentityForTheConnectedOrigin() {
        val profile = GatewayProfile(
            name = "B", primaryUrl = httpsU(pubDomain), fallbackUrl = httpU("box.local:58900"),
            gatewayId = "GB", gatewayIdVerified = true
        )
        assertTrue(profile.matchesEndpoint(httpsU(pubDomain), "GB"))
        assertTrue(profile.matchesEndpoint(httpU("box.local:58900"), "GB"))
        assertFalse(profile.matchesEndpoint(httpsU(pubDomain), "GA"))
        assertFalse(profile.matchesEndpoint(httpsU("$pubDomain:58943"), "GB"))
        assertFalse(profile.copy(gatewayIdVerified = false).matchesEndpoint(httpsU(pubDomain), "GB"))
    }

    @Test
    fun m07PendingCascadeNavigationConsumesOnlyOnMatchingReadyAckAndIsolatesGateways() {
        val tracker = CascadeNavigationTracker()

        val nav1 = tracker.enqueue(cascadeId = "cas-alpha-001", eventId = "ev-cold-1")
        assertEquals(PendingCascadeNavigation("ev-cold-1", "cas-alpha-001"), nav1)
        assertTrue(tracker.tryBeginAttempt("ev-cold-1"))
        assertFalse(tracker.tryBeginAttempt("ev-cold-1"))
        assertFalse(tracker.acknowledge("\"PENDING\"", "ev-cold-1"))
        assertTrue(tracker.tryBeginAttempt("ev-cold-1"))
        tracker.finishAttempt("ev-cold-1")
        assertFalse(tracker.acknowledge("null", "ev-cold-1"))
        assertEquals(nav1, tracker.pending)

        val script1 = CascadeNavigationTracker.buildDispatchScript(nav1!!)
        assertTrue(script1.contains("typeof window.__agyOpenCascade === \"function\""))
        assertTrue(script1.contains("\"ACK:\" + eid"))
        assertTrue(tracker.acknowledge("\"ACK:ev-cold-1\"", "ev-cold-1"))
        assertNull(tracker.pending)
        assertTrue(tracker.isAcknowledged("ev-cold-1"))
        assertNull(tracker.enqueue("cas-alpha-001", "ev-cold-1"))

        val nav = CascadeNavigationTracker()
        val a = nav.enqueue("C1", "done:3", "node-A", "GA")!!
        assertTrue(nav.tryBeginAttempt(a.eventId))
        val b = nav.enqueue("C2", "done:3", "node-B", "GB")!!
        assertFalse(a.eventId == b.eventId)
        assertFalse(nav.acknowledge("ACK:" + a.eventId, a.eventId))
        assertEquals(b, nav.pending)
        assertTrue(nav.acknowledge("ACK:" + b.eventId, b.eventId))
        assertNull(nav.pending)

        val dispatchJs = CascadeNavigationTracker.buildDispatchScript(
            PendingCascadeNavigation("evt-77", "cx_shared", "node-B", "GB")
        )
        assertTrue(dispatchJs.contains("!gwid||!nid||pageGw!==gwid"))
        assertTrue(dispatchJs.contains("__MGY_DESKTOP_POWER_TOOLS_LOADED__"))
    }
}
