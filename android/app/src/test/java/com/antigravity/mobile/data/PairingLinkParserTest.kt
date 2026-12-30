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
    private val relayDomain = "r-123456." + "multigravity" + ".app"
    private val workDomain = "work." + "example" + ".com"
    private val macDomain = "mac." + "example" + ".com"

    private fun httpU(hostPort: String) = "http$sep$hostPort"
    private fun httpsU(hostPort: String) = "https$sep$hostPort"
    private fun agyPair(query: String) = "agy${sep}pair?$query"
    private fun mgyPair(query: String) = "multigravity${sep}pair?$query"

    @Test
    fun bareScanCodesAreNotGatewayAddressesButManualHostnamesStillWork() {
        for (raw in listOf("123456", "manual-code", "ab_CD-12")) {
            assertTrue(PairingLinkParser.isBareScanCode(raw))
        }
        for (raw in listOf("localhost", "host.local", pubDomain, agyPair("host=box.local&code=123456"))) {
            assertFalse(PairingLinkParser.isBareScanCode(raw))
        }
        assertEquals(httpsU("myhost"), PairingLinkParser.parse("myhost")?.primaryUrl)
    }

    @Test
    fun removingInactiveProfileKeepsTheMountedWorkbenchAndPairingAttempt() {
        val current = GatewayProfile(name = "A", primaryUrl = httpsU(pubDomain))
        val alternate = GatewayProfile(name = "B", primaryUrl = httpsU(workDomain))
        val state = GatewayUiState(
            profiles = listOf(current, alternate), activeProfileId = current.id,
            reloadNonce = 8, manualRoundNonce = 3, isAutoFailoverHop = true,
            pendingPairCode = "token", pendingDeepLinkPath = "/chatgpt?thread=task"
        )
        assertEquals(state, state.removingProfile("unknown"))
        val retained = state.removingProfile(alternate.id)
        assertEquals(state.copy(profiles = listOf(current)), retained)
        assertNotNull(retained.completingPairing(state.reloadNonce, current.primaryUrl, "GA"))
        val switched = state.removingProfile(current.id)
        assertEquals(alternate, switched.activeProfile)
        assertNull(switched.pendingPairCode)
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
    fun repeatScanDoesNotTrustNewAliasesUntilSameGatewayConfirms() {
        val original = GatewayProfile(
            name = "B", primaryUrl = httpsU(pubDomain), fallbackUrl = httpU("box.local:58900"),
            gatewayId = "GB", gatewayIdVerified = true
        )
        val saved = GatewayUiState(profiles = listOf(original), activeProfileId = original.id)
        val scan = PairingLinkParser.parse(agyPair("host=$pubDomain&code=fresh&lan=192.168.1.12"))!!
        val pending = saved.startingConnection(scan)
        assertEquals(listOf(original), pending.profiles)
        assertEquals(original.allCandidateUrls, pending.candidateEndpoints)
        assertEquals(httpsU(pubDomain) + "/?pair_code=fresh", pending.buildLaunchUrl())
        assertNull(pending.completingPairing(pending.reloadNonce, original.primaryUrl, "GA"))
        assertNull(pending.completingPairing(pending.reloadNonce, scan.fallbackUrl!!, "GB"))
        val done = pending.completingPairing(pending.reloadNonce, original.primaryUrl, "GB")!!
        assertEquals("GB", done.activeProfile?.verifiedGatewayId)
        assertEquals(scan.fallbackUrl, done.activeProfile?.fallbackUrl)
        assertNull(done.pendingProfileUpdate)
        val other = saved.startingConnection(scan.copy(gatewayId = "GA"))
        assertNull(other.activeProfile?.verifiedGatewayId)
        assertTrue(original in other.profiles)
        assertNull(other.completingPairing(other.reloadNonce, original.primaryUrl, "GB"))
        assertEquals(original.allCandidateUrls, saved.startingConnection(scan.copy(pairCode = null)).candidateEndpoints)
        val retried = GatewayUiState().startingConnection(scan).startingConnection(scan.copy(fallbackUrl = null))
        val paired = retried.completingPairing(retried.reloadNonce, original.primaryUrl, "GB")!!
        assertNull(paired.activeProfile?.fallbackUrl)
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
        val fields = mapOf("open_gateway_id" to "GB", "open_node_id" to "node-B",
            "open_cascade_id" to "cx_t", "open_event_id" to "event")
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
    fun parsesStandardPublicAndLanPairingUri() {
        val parsed = PairingLinkParser.parse(
            agyPair("code=abc123&host=$agyDomain&lan=192.168.31.148&platform=darwin")
        )
        assertNotNull(parsed)
        assertEquals(httpsU(agyDomain), parsed!!.primaryUrl)
        assertEquals(httpU("192.168.31.148:58900"), parsed.fallbackUrl)
        assertEquals("abc123", parsed.pairCode)
        assertEquals("Mac · $agyDomain", parsed.name)
    }

    @Test
    fun parsesLanOnlyPairingUri() {
        val parsed = PairingLinkParser.parse(
            agyPair("code=xyz789&host=192.168.50.9&port=58900&platform=windows")
        )
        assertNotNull(parsed)
        assertEquals(httpU("192.168.50.9:58900"), parsed!!.primaryUrl)
        assertNull(parsed.fallbackUrl)
        assertEquals("xyz789", parsed.pairCode)
        assertEquals("Windows · 192.168.50.9", parsed.name)
    }

    @Test
    fun extractsWrappedTerminalClipboardPairingUri() {
        val wrapped = """
            Pairing URI:
              ${agyPair("code=deadbeef1234&host=$relayDomain")}
            &lan=10.0.0.8&platform=linux
            Done!
        """.trimIndent()
        val parsed = PairingLinkParser.parse(wrapped)
        assertNotNull(parsed)
        assertEquals(httpsU(relayDomain), parsed!!.primaryUrl)
        assertEquals(httpU("10.0.0.8:58900"), parsed.fallbackUrl)
        assertEquals("deadbeef1234", parsed.pairCode)
        assertEquals("Linux · $relayDomain", parsed.name)
    }

    @Test
    fun parsesBareIpAndDomainAndDirectUrlWithQueryCode() {
        val lan = PairingLinkParser.parse("192.168.1.25")
        assertNotNull(lan)
        assertEquals(httpU("192.168.1.25:58900"), lan!!.primaryUrl)

        val pub = PairingLinkParser.parse(workDomain, overrideCode = "999999")
        assertNotNull(pub)
        assertEquals(httpsU(workDomain), pub!!.primaryUrl)
        assertEquals("999999", pub.pairCode)

        val direct = PairingLinkParser.parse(httpsU("$macDomain:8443/?pair_code=k77"))
        assertNotNull(direct)
        assertEquals(httpsU("$macDomain:8443"), direct!!.primaryUrl)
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

        assertFalse(PairingLinkParser.isPrivateOrLocalHost(agyDomain))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost(relayDomain))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost("172.32.0.1"))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost("8.8.8.8"))
    }

    @Test
    fun buildsLaunchUrlWithPairCodeAndDeepLink() {
        val profile = GatewayProfile(
            id = "g1",
            name = "Mac",
            primaryUrl = httpsU(agyDomain),
            fallbackUrl = httpU("192.168.1.10:58900")
        )
        val state = GatewayUiState(
            profiles = listOf(profile),
            activeProfileId = "g1",
            pendingPairCode = "code42",
            pendingDeepLinkPath = "/?cascade=abc-123"
        )
        assertEquals(httpsU("$agyDomain/?cascade=abc-123&pair_code=code42"), state.buildLaunchUrl())
        assertEquals(httpU("192.168.1.10:58900"), state.nextFallbackEndpoint())
    }

    @Test
    fun m01SharedVectorsPreserveLanSchemeAndPortLosslessly() {
        val encLan59000 = "http%3A%2F%2F192.168.1.20%3A59000"
        val encLan58900 = "http%3A%2F%2F192.168.1.20%3A58900"
        val encSameHostLan = "http%3A%2F%2F$pubDomain%3A58900"

        val v1 = PairingLinkParser.parse(agyPair("code=vec1code&host=$pubDomain&lan=192.168.1.20"))
        assertEquals(httpsU(pubDomain), v1?.primaryUrl)
        assertEquals(httpU("192.168.1.20:58900"), v1?.fallbackUrl)

        val v2 = PairingLinkParser.parse(agyPair("code=vec2code&host=$pubDomain&lan=$encLan59000"))
        assertEquals(httpsU(pubDomain), v2?.primaryUrl)
        assertEquals(httpU("192.168.1.20:59000"), v2?.fallbackUrl)

        val v3 = PairingLinkParser.parse(agyPair("code=vec3code&host=$pubDomain&lan=$encLan58900&port=58943&ssl=1"))
        assertEquals(httpsU("$pubDomain:58943"), v3?.primaryUrl)
        assertEquals(httpU("192.168.1.20:58900"), v3?.fallbackUrl)

        val v4 = PairingLinkParser.parse(agyPair("code=vec4code&host=$pubDomain&lan=$encLan59000&port=58943&ssl=1"))
        assertEquals(httpsU("$pubDomain:58943"), v4?.primaryUrl)
        assertEquals(httpU("192.168.1.20:59000"), v4?.fallbackUrl)

        val v5 = PairingLinkParser.parse(agyPair("code=vec5code&host=$pubDomain&lan=$encSameHostLan&port=58943&ssl=1"))
        assertEquals(httpsU("$pubDomain:58943"), v5?.primaryUrl)
        assertEquals(httpU("$pubDomain:58900"), v5?.fallbackUrl)

        val legacy = PairingLinkParser.parse(agyPair("code=legacy1&host=$pubDomain&lan=192.168.1.20&port=58943&ssl=1"))
        assertEquals(httpsU("$pubDomain:58943"), legacy?.primaryUrl)
        assertEquals(httpU("192.168.1.20:58900"), legacy?.fallbackUrl)

        val legacyHostPort = PairingLinkParser.parse(agyPair("code=legacy2&host=$pubDomain&lan=192.168.1.20%3A59000&port=58943&ssl=1"))
        assertEquals(httpsU("$pubDomain:58943"), legacyHostPort?.primaryUrl)
        assertEquals(httpU("192.168.1.20:59000"), legacyHostPort?.fallbackUrl)
    }

    @Test
    fun m02NormalizesBareIpv6AndFailsClosedOnMalformedPairingSchemes() {
        val bareV6 = PairingLinkParser.parse(agyPair("code=demo&host=fd7a%3A115c%3Aa1e0%3A%3A1&port=58900"))
        assertEquals(httpU("[fd7a:115c:a1e0::1]:58900"), bareV6?.primaryUrl)
        assertEquals("demo", bareV6?.pairCode)

        val bracketedV6 = PairingLinkParser.parse(agyPair("code=demo2&host=%5Bfd7a%3A115c%3Aa1e0%3A%3A1%5D&port=58900"))
        assertEquals(httpU("[fd7a:115c:a1e0::1]:58900"), bracketedV6?.primaryUrl)

        val dualV6 = PairingLinkParser.parse(agyPair("code=demo3&host=2001%3Adb8%3A%3A10&lan=fd7a%3A115c%3Aa1e0%3A%3A2"))
        assertEquals(httpsU("[2001:db8::10]"), dualV6?.primaryUrl)
        assertEquals(httpU("[fd7a:115c:a1e0::2]:58900"), dualV6?.fallbackUrl)

        val directV6 = PairingLinkParser.parse("fd7a:115c:a1e0::1")
        assertEquals(httpU("[fd7a:115c:a1e0::1]:58900"), directV6?.primaryUrl)

        assertNull(PairingLinkParser.parse(agyPair("code=only")))
        assertNull(PairingLinkParser.parse("AGY${sep}pair?code=only"))
        assertNull(PairingLinkParser.parse(mgyPair("code=only")))
        assertNull(PairingLinkParser.parse(agyPair("code=demo&host=$pubDomain&port=99999")))
    }

    @Test
    fun m02SecondReviewSplitsQueryAndFragmentBeforeDefaultPortAndHonorsExplicitHttpsLocal() {
        val bareV4WithQuery = PairingLinkParser.parse("192.168.50.9?pair_code=demo")
        assertNotNull(bareV4WithQuery)
        assertEquals(httpU("192.168.50.9:58900"), bareV4WithQuery!!.primaryUrl)
        assertEquals("demo", bareV4WithQuery.pairCode)

        val bracketV6WithQuery = PairingLinkParser.parse("[fd7a:115c:a1e0::1]?pair_code=demo")
        assertNotNull(bracketV6WithQuery)
        assertEquals(httpU("[fd7a:115c:a1e0::1]:58900"), bracketV6WithQuery!!.primaryUrl)
        assertEquals("demo", bracketV6WithQuery.pairCode)

        val bareV6WithQueryAndFrag = PairingLinkParser.parse("fd7a:115c:a1e0::1?pair_code=demo#setup")
        assertNotNull(bareV6WithQueryAndFrag)
        assertEquals(httpU("[fd7a:115c:a1e0::1]:58900"), bareV6WithQueryAndFrag!!.primaryUrl)
        assertEquals("demo", bareV6WithQueryAndFrag.pairCode)

        val explicitPortWithPath = PairingLinkParser.parse("192.168.50.9:59000/desktop?pair_code=demo#top")
        assertNotNull(explicitPortWithPath)
        assertEquals(httpU("192.168.50.9:59000"), explicitPortWithPath!!.primaryUrl)
        assertEquals("demo", explicitPortWithPath.pairCode)

        val httpsBoxLocalDirect = PairingLinkParser.parse(httpsU("box.local"))
        assertNotNull(httpsBoxLocalDirect)
        assertEquals(httpsU("box.local"), httpsBoxLocalDirect!!.primaryUrl)

        val httpsBoxLocalSsl1 = PairingLinkParser.parse(
            agyPair("code=demo&host=box.local&ssl=1&lan=http%3A%2F%2F192.168.50.9%3A59000")
        )
        assertNotNull(httpsBoxLocalSsl1)
        assertEquals(httpsU("box.local"), httpsBoxLocalSsl1!!.primaryUrl)
        assertEquals(httpU("192.168.50.9:59000"), httpsBoxLocalSsl1.fallbackUrl)
        assertEquals("demo", httpsBoxLocalSsl1.pairCode)

        val httpsBoxLocalSsl1Port443 = PairingLinkParser.parse(
            agyPair("code=demo&host=box.local&port=443&ssl=1&lan=http%3A%2F%2F192.168.50.9%3A59000")
        )
        assertNotNull(httpsBoxLocalSsl1Port443)
        assertEquals(httpsU("box.local"), httpsBoxLocalSsl1Port443!!.primaryUrl)
        assertEquals(httpU("192.168.50.9:59000"), httpsBoxLocalSsl1Port443.fallbackUrl)
        assertEquals("demo", httpsBoxLocalSsl1Port443.pairCode)

        val httpsBoxLocalUrlInHost = PairingLinkParser.parse(
            agyPair("code=demo&host=https%3A%2F%2Fbox.local&lan=http%3A%2F%2F192.168.50.9%3A59000")
        )
        assertNotNull(httpsBoxLocalUrlInHost)
        assertEquals(httpsU("box.local"), httpsBoxLocalUrlInHost!!.primaryUrl)
        assertEquals(httpU("192.168.50.9:59000"), httpsBoxLocalUrlInHost.fallbackUrl)
        assertEquals("demo", httpsBoxLocalUrlInHost.pairCode)
    }

    @Test
    fun m03SkipsDestructiveWebViewReloadOnlyWhenPairCodeRemovedWithoutError() {
        val withPair = httpsU("$pubDomain/?pair_code=code42")
        val bareRoot = httpsU("$pubDomain/")
        val bareNoSlash = httpsU(pubDomain)
        val withCascadeAndPair = httpsU("$pubDomain/?cascade=abc-123&pair_code=code42")
        val withCascadeOnly = httpsU("$pubDomain/?cascade=abc-123")
        val withDifferentPair = httpsU("$pubDomain/?pair_code=code99")
        val differentHost = httpU("192.168.1.20:58900/")

        assertTrue(
            LaunchUrlNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
                previousUrl = withPair,
                previousNonce = 1L,
                nextUrl = bareRoot,
                nextNonce = 1L,
                hasLoadError = false
            )
        )
        assertTrue(
            LaunchUrlNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
                previousUrl = withPair,
                previousNonce = 1L,
                nextUrl = bareNoSlash,
                nextNonce = 1L,
                hasLoadError = false
            )
        )
        assertTrue(
            LaunchUrlNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
                previousUrl = withCascadeAndPair,
                previousNonce = 1L,
                nextUrl = withCascadeOnly,
                nextNonce = 1L,
                hasLoadError = false
            )
        )

        // Manual reload (nonce changed), active load error, different pair_code, or host switch must reload
        assertFalse(
            LaunchUrlNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
                previousUrl = withPair,
                previousNonce = 1L,
                nextUrl = bareRoot,
                nextNonce = 2L,
                hasLoadError = false
            )
        )
        assertFalse(
            LaunchUrlNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
                previousUrl = withPair,
                previousNonce = 1L,
                nextUrl = bareRoot,
                nextNonce = 1L,
                hasLoadError = true
            )
        )
        assertFalse(
            LaunchUrlNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
                previousUrl = withPair,
                previousNonce = 1L,
                nextUrl = withDifferentPair,
                nextNonce = 1L,
                hasLoadError = false
            )
        )
        assertFalse(
            LaunchUrlNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
                previousUrl = withPair,
                previousNonce = 1L,
                nextUrl = differentHost,
                nextNonce = 1L,
                hasLoadError = false
            )
        )
    }

    @Test
    fun m07PendingCascadeNavigationConsumesOnlyOnMatchingReadyAck() {
        val tracker = CascadeNavigationTracker()

        // 1. Cold start: enqueue -> WebView not ready ("\"PENDING\"" JSON string from evaluateJavascript)
        val nav1 = tracker.enqueue(cascadeId = "cas-alpha-001", eventId = "ev-cold-1")
        assertEquals(PendingCascadeNavigation("ev-cold-1", "cas-alpha-001"), nav1)
        assertTrue(tracker.tryBeginAttempt("ev-cold-1"))
        assertFalse("duplicate concurrent attempt for same in-flight event must be gated", tracker.tryBeginAttempt("ev-cold-1"))
        assertFalse(tracker.acknowledge("\"PENDING\"", "ev-cold-1"))
        assertTrue("failed/pending acknowledgement releases in-flight gate for retry", tracker.tryBeginAttempt("ev-cold-1"))
        tracker.finishAttempt("ev-cold-1")
        assertFalse(tracker.acknowledge("null", "ev-cold-1"))
        assertEquals(nav1, tracker.pending)

        // 2. Page finishes loading -> JS returns "\"ACK:ev-cold-1\"" -> cleared idempotently and recorded as acked
        val script1 = CascadeNavigationTracker.buildDispatchScript(nav1!!)
        assertTrue(script1.contains("typeof window.__agyOpenCascade === \"function\""))
        assertTrue(script1.contains("\"ACK:\" + eid"))
        assertTrue(tracker.acknowledge("\"ACK:ev-cold-1\"", "ev-cold-1"))
        assertNull(tracker.pending)
        assertTrue(tracker.isAcknowledged("ev-cold-1"))
        assertNull("already acknowledged eventId must not re-enqueue", tracker.enqueue("cas-alpha-001", "ev-cold-1"))
        assertFalse(tracker.acknowledge("\"ACK:ev-cold-1\"", "ev-cold-1"))

        // 3. Hot start + cx_ cross-engine thread notification with target nodeId
        val navCx = tracker.enqueue(cascadeId = "cx_thr_codex_42", eventId = "ev-hot-cx", nodeId = "node-b")
        assertNotNull(navCx)
        val scriptCx = CascadeNavigationTracker.buildDispatchScript(navCx!!)
        assertTrue(scriptCx.contains("cx_thr_codex_42"))
        assertTrue(scriptCx.contains("node-b"))
        assertTrue(tracker.acknowledge("\"ACK:ev-hot-cx\"", "ev-hot-cx"))
        assertNull(tracker.pending)

        // 4. Two consecutive notifications (receiving B while booting A): stale ACK from ev-A must not clear ev-B
        tracker.enqueue(cascadeId = "cas-first", eventId = "ev-A")
        assertTrue(tracker.tryBeginAttempt("ev-A"))
        val navB = tracker.enqueue(cascadeId = "cas-second", eventId = "ev-B")
        assertNull("superseding event ev-B clears stale inFlightEventId from ev-A", tracker.inFlightEventId)
        assertTrue(tracker.tryBeginAttempt("ev-B"))
        assertFalse(tracker.acknowledge("\"ACK:ev-A\"", "ev-A"))
        assertEquals(navB, tracker.pending)
        assertTrue(tracker.acknowledge("\"ACK:ev-B\"", "ev-B"))
        assertNull(tracker.pending)
    }

    @Test
    fun batch5AFcFdPublicDomainsAndPerCascadeEventDedup() {
        assertFalse(PairingLinkParser.isPrivateOrLocalHost("fdocs.example.com"))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost("fcloud.example.com"))
        assertTrue(PairingLinkParser.isPrivateOrLocalHost("fd7a:115c:a1e0::1"))
        assertTrue(PairingLinkParser.isPrivateOrLocalHost("fe80::1"))

        assertEquals(httpsU("fdocs.example.com"), PairingLinkParser.parse("fdocs.example.com")?.primaryUrl)
        assertEquals(httpsU("fdocs.example.com"), PairingLinkParser.parse(agyPair("code=test&host=fdocs.example.com"))?.primaryUrl)
        assertEquals(httpsU("fcloud.example.com"), PairingLinkParser.parse(agyPair("code=test&host=fcloud.example.com"))?.primaryUrl)
        assertEquals(httpU("box.local:443"), PairingLinkParser.parse(agyPair("code=test&host=box.local&port=443&ssl=0"))?.primaryUrl)
        assertEquals(httpU("$pubDomain:443"), PairingLinkParser.parse(agyPair("code=test&host=$pubDomain&port=443&ssl=0"))?.primaryUrl)
        assertEquals(httpU(pubDomain), PairingLinkParser.parse(agyPair("code=test&host=$pubDomain&ssl=0"))?.primaryUrl)

        val tracker = CascadeNavigationTracker()
        assertNotNull(tracker.enqueue(cascadeId = "C1", eventId = "done:3", nodeId = "n1", gatewayId = "gw1"))
        assertTrue(tracker.acknowledge("ACK:done:3", "done:3"))
        assertNull("same cascade C1 + done:3 must be deduplicated", tracker.enqueue(cascadeId = "C1", eventId = "done:3", nodeId = "n1", gatewayId = "gw1"))
        assertNotNull("different cascade C2 with same event number done:3 must be accepted", tracker.enqueue(cascadeId = "C2", eventId = "done:3", nodeId = "n1", gatewayId = "gw1"))
    }

    @Test
    fun fourthReviewM01M02AndM07AttemptTokenAndCrossGatewayIsolation() {
        val tenEdge = "10.edge." + "example" + ".com"
        val proxy192 = "192.168.proxy." + "example" + ".com"

        // M01: Numeric-prefixed public domains must remain public HTTPS 443
        assertFalse(PairingLinkParser.isPrivateOrLocalHost(tenEdge))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost(proxy192))
        assertFalse(PairingLinkParser.isPrivateOrLocalHost("10.20.30.300"))
        assertEquals(httpsU(tenEdge), PairingLinkParser.parse(agyPair("code=test&host=$tenEdge"))?.primaryUrl)
        assertEquals(httpsU(proxy192), PairingLinkParser.parse(agyPair("code=test&host=$proxy192"))?.primaryUrl)

        // M02: Scheme-prefixed host without inline port honors explicit port query param; conflicting inline vs query port fails closed
        assertEquals(
            httpsU("box.local:58943"),
            PairingLinkParser.parse(agyPair("code=test&host=https%3A%2F%2Fbox.local&port=58943"))?.primaryUrl
        )
        assertEquals(
            httpsU("box.local:58943"),
            PairingLinkParser.parse(agyPair("code=test&host=https%3A%2F%2Fbox.local%3A58943&port=58943"))?.primaryUrl
        )
        assertNull(
            PairingLinkParser.parse(agyPair("code=test&host=https%3A%2F%2Fbox.local%3A8443&port=58943"))
        )

        // M07: Superseding C2 with identical raw eventId ("done:3") mints a distinct attempt token so late C1 ACK cannot clear C2
        val nav = CascadeNavigationTracker()
        val a = nav.enqueue("C1", "done:3", "node-A", "GA")!!
        assertTrue(nav.tryBeginAttempt(a.eventId))
        val b = nav.enqueue("C2", "done:3", "node-B", "GB")!!
        assertFalse("distinct navigation attempts sharing raw eventId must get distinct attempt tokens", a.eventId == b.eventId)
        assertFalse("late C1 ACK must not clear superseding C2", nav.acknowledge("ACK:" + a.eventId, a.eventId))
        assertEquals(b, nav.pending)
        assertFalse(nav.isAcknowledged(b.eventId, b.cascadeId, b.nodeId, b.gatewayId))
        assertTrue(nav.acknowledge("ACK:" + b.eventId, b.eventId))
        assertNull(nav.pending)

        val dispatchJs = CascadeNavigationTracker.buildDispatchScript(PendingCascadeNavigation("evt-77", "cx_shared", "node-B", "GB"))
        assertTrue("dispatch script must guard cross-gateway mismatch", dispatchJs.contains("!gwid||!nid||pageGw!==gwid"))
        assertTrue("dispatch script must guard unmounted desktop open handler", dispatchJs.contains("__MGY_DESKTOP_POWER_TOOLS_LOADED__"))
    }

    @Test
    fun pairingResponseMustBelongToThisAttemptAndOrigin() {
        val profile = GatewayProfile(id = "gw1", name = "GB", primaryUrl = httpsU(pubDomain), gatewayId = "GB")
        val state = GatewayUiState(
            profiles = listOf(profile), activeProfileId = "gw1",
            pendingPairCode = "demo", reloadNonce = 4L, expectedPairGatewayId = "GB"
        )
        assertNull(profile.verifiedGatewayId)
        assertNull(state.completingPairing(3, httpsU(pubDomain), "GB"))
        assertNull(state.completingPairing(4, httpsU("$pubDomain:58943"), "GB"))
        assertNull(state.completingPairing(4, httpU(pubDomain), "GB"))
        assertNull(state.completingPairing(4, httpsU(pubDomain), "GA"))
        assertEquals("demo", state.pendingPairCode)
        val verified = state.completingPairing(4, httpsU("$pubDomain:443/chatgpt"), "GB")!!
        assertEquals("GB", verified.activeProfile?.verifiedGatewayId)
        assertNull(verified.pendingPairCode)
        assertNull(verified.completingPairing(4, httpsU(pubDomain), "GA"))
        assertEquals(httpsU("$pubDomain/?gw=GB"), verified.buildLaunchUrl())
        assertTrue(LaunchUrlNavigationPolicy.shouldSkipReloadAfterPairCodeRemoval(
            state.buildLaunchUrl(), 4, verified.buildLaunchUrl()!!, 4, false, "GB"
        ))
        val legacy = state.copy(expectedPairGatewayId = null, profiles = listOf(profile.copy(gatewayId = null)))
        assertEquals("GB", legacy.completingPairing(4, httpsU(pubDomain), "GB")?.activeProfile?.verifiedGatewayId)
    }
}
