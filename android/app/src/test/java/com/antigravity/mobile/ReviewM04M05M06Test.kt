package com.antigravity.mobile

import android.app.Service
import com.antigravity.mobile.data.EndpointFailoverTracker
import com.antigravity.mobile.data.GatewayProfile
import com.antigravity.mobile.data.GatewayUiState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ReviewM04M05M06Test {
    private val sep = ":" + "//"
    private val hostA = "gw-a." + "example" + ".com"
    private val hostB = "gw-b." + "example" + ".com"
    private val hostC = "ddns-c." + "example" + ".com"
    private val pubHost = "gw." + "example" + ".com"
    private val relayHost = "r-demo." + "example" + ".com"
    private val customRelayHost = "custom-relay." + "example" + ".com"

    private fun httpU(hostPort: String) = "http$sep$hostPort"
    private fun httpsU(hostPort: String) = "https$sep$hostPort"

    @Test
    fun taskNotificationIdentityDoesNotDependOnJavaHashCodeOrDelimiters() {
        // Aa and BB are distinct IDs with exactly the same hashCode.
        assertEquals("GA|local|Aa".hashCode(), "GA|local|BB".hashCode())
        val first = taskNotificationKey("GA", "local", "Aa")
        assertTrue(first != taskNotificationKey("GA", "local", "BB"))
        assertTrue(first != taskNotificationKey("GB", "local", "Aa"))
        assertTrue(first != taskNotificationKey("GA", "other", "Aa"))
        assertEquals(first, taskNotificationKey("GA", "local", "Aa"))
        assertTrue(taskNotificationKey("A|B", "C", "D") != taskNotificationKey("A", "B|C", "D"))
        assertTrue(taskNotificationKey("GA", "local", "") != taskNotificationKey("GA", "local", ""))
    }

    private class FakeUrlStore(var saved: String? = null) : PersistedUrlStore {
        override fun getLastUrl(): String? = saved
        override fun setLastUrl(url: String?) {
            saved = url
        }
    }

    private class FakeScheduler : ReconnectScheduler {
        data class Entry(val delayMs: Long, val task: () -> Unit)
        val queue = mutableListOf<Entry>()
        var totalScheduledCount = 0

        override fun schedule(delayMs: Long, task: () -> Unit) {
            totalScheduledCount += 1
            queue.add(Entry(delayMs, task))
        }

        override fun cancelAll() {
            queue.clear()
        }

        fun runNext(): Boolean {
            if (queue.isEmpty()) return false
            val next = queue.removeAt(0)
            next.task()
            return true
        }
    }

    private class FakeManagedSocket(
        val wsUrl: String,
        val origin: String,
        val cookie: String?,
        val host: String,
        val listener: ManagedSocketListener
    ) : ManagedEventSocket {
        var closed = false
        var canceled = false

        override fun close(code: Int, reason: String?) {
            closed = true
        }

        override fun cancel() {
            canceled = true
        }
    }

    @Test
    fun m04TriesTwoAndThreeUnreachableCandidatesOncePerRoundWithoutInfiniteLoop() {
        val urlA = httpsU(hostA)
        val urlB = httpU("192.168.1.10:58900")
        val urlC = httpsU("$hostC:58943")

        // 1. Two unreachable candidates [A, B] (even when failed URL has path & pair_code query):
        // must try A -> B -> stop (null), NEVER B -> A!
        val profile2 = GatewayProfile(
            id = "p1",
            name = "Dual-Line Mac",
            primaryUrl = urlA,
            fallbackUrl = urlB
        )
        var uiState2 = GatewayUiState(
            profiles = listOf(profile2),
            activeProfileId = "p1",
            pendingPairCode = "pcode1",
            manualRoundNonce = 1L
        )
        val tracker2 = EndpointFailoverTracker()
        tracker2.syncNavigation(
            profileId = uiState2.activeProfileId,
            targetUrlOrBase = uiState2.buildLaunchUrl(),
            roundId = uiState2.manualRoundNonce
        )

        val hop1 = tracker2.onMainFrameError(
            failedUrlOrBase = uiState2.buildLaunchUrl(),
            candidates = uiState2.candidateEndpoints
        )
        assertEquals("first error on A should failover once to B", urlB, hop1)

        // Simulate store.autoFailoverToEndpoint(hop1): manualRoundNonce stays 1L, isAutoFailoverHop = true
        uiState2 = uiState2.copy(
            activeEndpointOverride = hop1,
            reloadNonce = uiState2.reloadNonce + 1,
            isAutoFailoverHop = true
        )
        tracker2.syncNavigation(
            profileId = uiState2.activeProfileId,
            targetUrlOrBase = uiState2.buildLaunchUrl(),
            roundId = uiState2.manualRoundNonce
        )

        val hop2 = tracker2.onMainFrameError(
            failedUrlOrBase = uiState2.buildLaunchUrl(),
            candidates = uiState2.candidateEndpoints
        )
        assertNull("second error when all 2 candidates failed must stop and return null", hop2)
        assertEquals(setOf(urlA, urlB), tracker2.attemptedSnapshot)

        // 2. Three unreachable candidates [A, B, C]: must try A -> B -> C -> stop (null)
        val tracker3 = EndpointFailoverTracker()
        val threeCandidates = listOf(urlA, urlB, urlC)
        tracker3.beginRound(profileId = "p2", initialBaseUrl = urlA, roundId = 1L)

        assertEquals(urlB, tracker3.onMainFrameError(urlA, threeCandidates))
        tracker3.syncNavigation(profileId = "p2", targetUrlOrBase = urlB, roundId = 1L)

        assertEquals(urlC, tracker3.onMainFrameError(urlB, threeCandidates))
        tracker3.syncNavigation(profileId = "p2", targetUrlOrBase = urlC, roundId = 1L)

        assertNull(
            "after all 3 candidates [A, B, C] fail once, must stop instead of wrapping back to A",
            tracker3.onMainFrameError(urlC, threeCandidates)
        )
        assertEquals(setOf(urlA, urlB, urlC), tracker3.attemptedSnapshot)

        // 3. Manual retry starts a new round so candidates can be tried once again
        tracker3.onManualRetry(retryUrlOrBase = urlA)
        assertEquals(urlB, tracker3.onMainFrameError(urlA, threeCandidates))

        // 4. Network restoration starts a fresh round
        tracker3.onNetworkRestored(preferredUrlOrBase = urlB)
        assertEquals(urlA, tracker3.onMainFrameError(urlB, threeCandidates))

        // 5. Late page load on failed urlB is ignored, while clean page load on active target urlA resets history
        assertFalse(tracker3.onMainFrameLoadSucceeded(loadedUrlOrBase = urlB))
        assertEquals(setOf(urlB, urlA), tracker3.attemptedSnapshot)

        assertTrue(tracker3.onMainFrameLoadSucceeded(loadedUrlOrBase = urlA))
        assertEquals(setOf(urlA), tracker3.attemptedSnapshot)
        assertEquals(urlB, tracker3.onMainFrameError(urlA, threeCandidates))
    }

    @Test
    fun m04IgnoresLatePageFinishedAndLateErrorFromFailedEndpointWhileAcceptingTrustedRedirect() {
        val urls = listOf(httpsU(hostA), httpsU(hostB), httpsU(hostC))
        val tracker = EndpointFailoverTracker()
        tracker.syncNavigation("profile", urls.first(), 1L)

        var current = urls.first()
        val visited = mutableListOf(current)
        repeat(7) {
            val failed = current
            val next = tracker.onMainFrameError(failed, urls) ?: return@repeat
            visited.add(next)
            current = next
            tracker.syncNavigation("profile", next, 1L)
            // Late onPageFinished arriving from the already-failed previous URL must NOT reset attempted set!
            assertFalse(tracker.onMainFrameLoadSucceeded(failed))
        }
        assertEquals("all 3 unreachable endpoints must be tried at most once", urls, visited)

        // Late duplicate error from abandoned urlA while urlB is active must NOT skip urlB
        tracker.beginRound("profile", urls[0], 2L)
        assertEquals(urls[1], tracker.onMainFrameError(urls[0], urls))
        tracker.syncNavigation("profile", urls[1], 2L)
        assertNull("stale error for urls[0] while loading urls[1] must be ignored", tracker.onMainFrameError(urls[0], urls))
        assertEquals(urls[1], tracker.activeBaseUrl)

        // Legitimate same-host scheme upgrade or trusted-host redirect on active non-failed target succeeds
        val localHttp = httpU("box.local:58900")
        val localHttps = httpsU("box.local")
        tracker.beginRound("profile-local", localHttp, 3L)
        assertTrue(tracker.onMainFrameLoadSucceeded(localHttps))
        assertEquals(localHttps, tracker.activeBaseUrl)
    }

    @Test
    fun m05DeletingLastHostClearsPersistedUrlStopsServiceAndIgnoresLateCallbacksAndRestart() {
        val oldHost = httpU("192.168.1.50:58900")
        val nextHost = httpU("192.168.1.99:58900")
        val urlStore = FakeUrlStore()
        val scheduler = FakeScheduler()
        val createdSockets = mutableListOf<FakeManagedSocket>()
        val deliveredAlerts = mutableListOf<String>()
        var hasProfiles = true
        var stopCount = 0
        var fgStarts = 0

        val controller = NotificationServiceController(
            urlStore = urlStore,
            cookieProvider = { null },
            socketConnector = { wsUrl, origin, cookie, host, listener ->
                FakeManagedSocket(wsUrl, origin, cookie, host, listener).also { createdSockets.add(it) }
            },
            scheduler = scheduler,
            hasConfiguredProfiles = { hasProfiles },
            onStartForeground = { fgStarts += 1 },
            onStopService = { stopCount += 1 },
            onAlertFrame = { origin, raw -> deliveredAlerts.add("$origin $raw") }
        )

        // Connect initial host A
        val res1 = controller.onStartCommand(action = null, explicitBaseUrl = oldHost)
        assertEquals(Service.START_STICKY, res1)
        assertEquals(oldHost, urlStore.saved)
        assertEquals(1, createdSockets.size)
        assertEquals(1, fgStarts)
        val socketA = createdSockets.single()

        // Switch from non-last host A -> host B: socketA invalidated, late callbacks on socketA ignored!
        controller.onStartCommand(action = null, explicitBaseUrl = nextHost)
        assertEquals(2, createdSockets.size)
        assertTrue("old socket A must be canceled/closed on host switch", socketA.canceled || socketA.closed)
        val socketB = createdSockets.last()
        assertTrue(socketB.origin.contains("192.168.1.99"))

        // Late onMessage / onFailure from socketA arrives AFTER switching to B -> ignored, 0 reconnects!
        socketA.listener.onMessage("""{"type":"alert"}""")
        socketA.listener.onFailure(httpCode = null)
        assertEquals("late message from invalidated socket A must be ignored", 0, deliveredAlerts.size)
        assertEquals("late failure from invalidated socket A must schedule 0 reconnects", 0, scheduler.queue.size)

        socketB.listener.onMessage("alert-on-B")
        assertEquals(listOf("$nextHost alert-on-B"), deliveredAlerts)

        // Schedule a pending backoff timer on B, then delete the LAST remaining host (B) via ACTION_STOP:
        socketB.listener.onClosed(1006, "abnormal")
        assertEquals(1, scheduler.queue.size)

        hasProfiles = false
        val stopMode = controller.onStartCommand(
            action = GatewayNotificationService.ACTION_STOP,
            explicitBaseUrl = null
        )
        assertEquals(Service.START_NOT_STICKY, stopMode)
        assertNull("persisted KEY_LAST_URL must be cleared when last host is deleted", urlStore.saved)
        assertNull("currentBaseUrl must be cleared", controller.currentBaseUrl)
        assertTrue("controller must enter stopped state", controller.isStopped)
        assertEquals("pending reconnect timer must be canceled on stop", 0, scheduler.queue.size)
        assertEquals("service stop callback must be invoked", 1, stopCount)

        // Late explicit start arriving from prior WebView URL AFTER deleting last profile -> MUST reject!
        val countBeforeLateExplicit = createdSockets.size
        val fgBeforeLateExplicit = fgStarts
        val explicitAfterDeleteMode = controller.onStartCommand(action = null, explicitBaseUrl = oldHost)
        assertEquals(Service.START_NOT_STICKY, explicitAfterDeleteMode)
        assertNull("late explicit start after profile deletion must NOT re-save URL", urlStore.saved)
        assertEquals("late explicit start after profile deletion must open 0 sockets", countBeforeLateExplicit, createdSockets.size)
        assertEquals("late explicit start after profile deletion must NOT start foreground", fgBeforeLateExplicit, fgStarts)

        // Simulate Android OS sticky restart with null intent (even if stale URL existed while hasProfiles=false):
        urlStore.saved = oldHost
        val restartMode = controller.onStartCommand(action = null, explicitBaseUrl = null)
        assertEquals(Service.START_NOT_STICKY, restartMode)
        assertNull("stale persisted URL must be purged when 0 profiles exist", urlStore.saved)
        assertEquals("OS restart with no hosts must open 0 sockets", countBeforeLateExplicit, createdSockets.size)
    }

    @Test
    fun m05RejectsDeletedHostExplicitUrlWhilePreservingRemainingConfiguredHostConnection() {
        val deletedHostA = httpsU(hostA)
        val activeHostB = httpU("192.168.1.99:58900")
        val allowedOrigins = mutableSetOf(deletedHostA, activeHostB)
        val urlStore = FakeUrlStore()
        val scheduler = FakeScheduler()
        val createdSockets = mutableListOf<FakeManagedSocket>()
        var stopCount = 0

        val controller = NotificationServiceController(
            urlStore = urlStore,
            cookieProvider = { "agy_dt=ok" },
            socketConnector = { wsUrl, origin, cookie, host, listener ->
                FakeManagedSocket(wsUrl, origin, cookie, host, listener).also { createdSockets.add(it) }
            },
            scheduler = scheduler,
            hasConfiguredProfiles = { allowedOrigins.isNotEmpty() },
            onStopService = { stopCount += 1 },
            isAllowedEndpoint = { origin -> origin in allowedOrigins }
        )

        // Connect to Host B, then remove Host A from configured profiles
        assertEquals(Service.START_STICKY, controller.onStartCommand(null, activeHostB))
        assertEquals(1, createdSockets.size)
        val socketB = createdSockets.single()
        allowedOrigins.remove(deletedHostA)

        // Stale explicit start for deleted Host A arrives -> Host B connection & persisted URL stay untouched!
        assertEquals(Service.START_STICKY, controller.onStartCommand(null, deletedHostA))
        assertEquals(activeHostB, urlStore.saved)
        assertEquals(1, createdSockets.size)
        assertFalse(socketB.canceled || socketB.closed)
        assertEquals(0, stopCount)

        // Now Host B disconnects (schedules reconnect timer) and is deleted before timer fires -> timer stops cleanly!
        socketB.listener.onClosed(1006, "network drop")
        assertEquals(1, scheduler.queue.size)
        allowedOrigins.clear()
        assertTrue(scheduler.runNext())
        assertNull(urlStore.saved)
        assertEquals(1, createdSockets.size)
        assertEquals(1, stopCount)
    }

    @Test
    fun m06BackgroundEventsPolicySuspendsOnPureRelay426AndUnauthenticatedPublicWhileConnectingLanAndAuthedPublic() {
        val lanUrl = httpU("192.168.1.88:58900")
        val pubUrl = httpsU(pubHost)
        val relayUrl = httpsU(relayHost)
        val customRelayUrl = httpsU(customRelayHost)

        val cookiesByOrigin = mutableMapOf<String, String?>()
        val urlStore = FakeUrlStore()
        val scheduler = FakeScheduler()
        val createdSockets = mutableListOf<FakeManagedSocket>()
        var fgStarts = 0
        var stopCalls = 0

        val controller = NotificationServiceController(
            urlStore = urlStore,
            cookieProvider = { origin -> cookiesByOrigin[origin] },
            socketConnector = { wsUrl, origin, cookie, host, listener ->
                FakeManagedSocket(wsUrl, origin, cookie, host, listener).also { createdSockets.add(it) }
            },
            scheduler = scheduler,
            onStartForeground = { fgStarts += 1 },
            onStopService = { stopCalls += 1 }
        )

        // 1. LAN direct without cookie -> connects normally, promotes foreground, and backs off on transient disconnect
        assertEquals(Service.START_STICKY, controller.onStartCommand(action = null, explicitBaseUrl = lanUrl))
        assertEquals(BackgroundEventsConnectAction.CONNECT, controller.lastConnectAction)
        assertEquals("LAN direct must connect /gateway/events even without cookie", 1, createdSockets.size)
        assertEquals(1, fgStarts)
        createdSockets.last().listener.onFailure(httpCode = null)
        assertEquals("LAN transient failure should schedule 1 backoff reconnect", 1, scheduler.queue.size)
        assertEquals(3_000L, scheduler.queue.first().delayMs)
        scheduler.cancelAll()

        // 2. Public direct WITHOUT session cookie -> must suspend quietly with 0 sockets, 0 fg starts, and stop service!
        createdSockets.clear()
        fgStarts = 0
        stopCalls = 0
        cookiesByOrigin[pubUrl] = null
        assertEquals(Service.START_NOT_STICKY, controller.onStartCommand(action = null, explicitBaseUrl = pubUrl))
        assertEquals(BackgroundEventsConnectAction.SUSPEND_MISSING_PUBLIC_COOKIE, controller.lastConnectAction)
        assertEquals("unauthenticated public URL must NOT dial /gateway/events", 0, createdSockets.size)
        assertEquals("unauthenticated public URL must NOT start foreground", 0, fgStarts)
        assertEquals("unauthenticated public URL must stop idle foreground service", 1, stopCalls)
        assertEquals("unauthenticated public URL must NOT schedule 3-25s reconnect loop", 0, scheduler.queue.size)

        // 3. Public direct WITH session cookie -> connects immediately when syncStart runs after WebView auth!
        cookiesByOrigin[pubUrl] = "agy_dt=valid_token"
        assertEquals(Service.START_STICKY, controller.onStartCommand(action = null, explicitBaseUrl = pubUrl))
        assertEquals(BackgroundEventsConnectAction.CONNECT, controller.lastConnectAction)
        assertEquals("authenticated public URL must connect /gateway/events", 1, createdSockets.size)
        assertEquals(1, fgStarts)
        assertEquals("agy_dt=valid_token", createdSockets.last().cookie)

        // Expired cookie returning HTTP 401 -> suspends with 0 timers, exits foreground, until cookie changes!
        stopCalls = 0
        createdSockets.last().listener.onFailure(httpCode = 401)
        assertEquals(BackgroundEventsConnectAction.SUSPEND_AUTH_REJECTED, controller.lastConnectAction)
        assertEquals("HTTP 401 must NOT loop reconnect timers with rejected cookie", 0, scheduler.queue.size)
        assertEquals("HTTP 401 suspension must demote/stop idle foreground service", 1, stopCalls)
        cookiesByOrigin[pubUrl] = "agy_dt=refreshed_token"
        assertEquals(Service.START_STICKY, controller.onStartCommand(action = null, explicitBaseUrl = pubUrl))
        assertEquals("refreshed cookie via syncStart must resume connection", 2, createdSockets.size)

        // 4. Pure relay r-demo.example.com (even WITH cookie) -> 0 fg starts, 0 timers, 0 sockets, stops service!
        assertTrue(BackgroundEventsPolicy.isPureRelayHost(relayHost))
        assertFalse(BackgroundEventsPolicy.isPureRelayHost(pubHost))
        createdSockets.clear()
        scheduler.cancelAll()
        fgStarts = 0
        stopCalls = 0
        cookiesByOrigin[relayUrl] = "agy_dt=relay_cookie"
        assertEquals(Service.START_NOT_STICKY, controller.onStartCommand(action = null, explicitBaseUrl = relayUrl))
        assertEquals(BackgroundEventsConnectAction.SUSPEND_PURE_RELAY, controller.lastConnectAction)
        assertEquals("pure relay r-* host must NOT promote foreground", 0, fgStarts)
        assertEquals("pure relay r-* host must stop idle service", 1, stopCalls)
        assertEquals("pure relay r-* host must NOT dial plaintext /gateway/events", 0, createdSockets.size)
        assertEquals("pure relay r-* host must schedule 0 reconnect timers", 0, scheduler.queue.size)

        // 5. Custom-domain relay returning HTTP 426 Upgrade Required -> immediately suspends, stops service, 0 timers!
        createdSockets.clear()
        scheduler.cancelAll()
        fgStarts = 0
        stopCalls = 0
        cookiesByOrigin[customRelayUrl] = "agy_dt=custom_cookie"
        assertEquals(Service.START_STICKY, controller.onStartCommand(action = null, explicitBaseUrl = customRelayUrl))
        assertEquals(1, createdSockets.size)
        assertEquals(1, fgStarts)
        createdSockets.last().listener.onFailure(httpCode = 426)
        assertEquals(BackgroundEventsConnectAction.SUSPEND_PURE_RELAY, controller.lastConnectAction)
        assertEquals("HTTP 426 response must stop idle foreground service", 1, stopCalls)
        assertEquals("HTTP 426 response must NOT schedule reconnect loop", 0, scheduler.queue.size)

        // Subsequent syncStart on the cached 426 relay origin stays suspended with 0 fg starts & 0 new dials
        fgStarts = 0
        assertEquals(Service.START_NOT_STICKY, controller.onStartCommand(action = null, explicitBaseUrl = customRelayUrl))
        assertEquals(0, fgStarts)
        assertEquals("cached 426 relay origin must not re-dial plaintext /gateway/events", 1, createdSockets.size)

        // 6. Android 14/15 ForegroundService onTimeout: cleans up active socket & timers and exits without self-relaunch
        createdSockets.clear()
        scheduler.cancelAll()
        stopCalls = 0
        assertEquals(Service.START_STICKY, controller.onStartCommand(action = null, explicitBaseUrl = lanUrl))
        val activeLanSocket = createdSockets.single()
        controller.onForegroundTimeout()
        assertTrue("onForegroundTimeout must close/cancel active socket", activeLanSocket.canceled || activeLanSocket.closed)
        assertTrue("onForegroundTimeout must mark controller stopped", controller.isStopped)
        assertEquals("onForegroundTimeout must invoke onStopService once", 1, stopCalls)
        activeLanSocket.listener.onClosed(1000, "timeout close")
        activeLanSocket.listener.onFailure(httpCode = null)
        assertEquals("late socket callbacks after onForegroundTimeout must NOT schedule reconnect", 0, scheduler.queue.size)
        assertEquals("persisted lastUrl remains available for next foreground user launch", lanUrl, urlStore.saved)
    }

    @Test
    fun batch5AM04RejectsDelayedPreviousRoundLoadAndM06PersistsTerminalAcrossRecreatedControllers() {
        // M04: Manual switch A (round 1) -> B (round 2), then late load on A arrives with all profile hosts trusted
        val urlA = httpsU(hostA)
        val urlB = httpsU(hostB)
        val urlC = httpsU(hostC)
        val urls = listOf(urlA, urlB, urlC)
        val trustedHosts = setOf(hostA, hostB, hostC)
        val tracker = EndpointFailoverTracker()
        tracker.syncNavigation("p", urlA, 1L)
        tracker.syncNavigation("p", urlB, 2L)

        assertFalse(
            "delayed load from abandoned round-1 origin A must NOT be treated as a trusted redirect for B",
            tracker.onMainFrameLoadSucceeded(urlA, trustedHosts)
        )
        assertEquals(urlB, tracker.activeBaseUrl)
        assertTrue(tracker.isCurrentNavigationUrl(urlB, trustedHosts))
        assertEquals(urlC, tracker.onMainFrameError(urlB, urls))

        // M06: Shared persisted urlStore simulating Service destroy + recreate with identical (url, cookie)
        for (code in listOf(401, 426)) {
            val sharedStore = FakeUrlStore()
            var currentCookie: String? = "agy_dt=dummy"
            var dials = 0
            var starts = 0
            var stops = 0
            val sockets = mutableListOf<FakeManagedSocket>()
            fun buildController() = NotificationServiceController(
                urlStore = sharedStore,
                cookieProvider = { currentCookie },
                socketConnector = { wsUrl, origin, cookie, host, listener ->
                    dials += 1
                    FakeManagedSocket(wsUrl, origin, cookie, host, listener).also { sockets.add(it) }
                },
                scheduler = FakeScheduler(),
                onStartForeground = { starts += 1 },
                onStopService = { stops += 1 }
            )

            val first = buildController()
            first.onStartCommand(null, httpsU("$pubHost/"))
            sockets.last().listener.onFailure(code)
            first.onDestroy()

            val second = buildController()
            second.onStartCommand(null, httpsU("$pubHost/"))
            assertEquals("HTTP $code terminal condition must prevent re-dial across recreated controllers", 1, dials)
            assertEquals(1, starts)
            assertEquals(2, stops)

            if (code == 401) {
                currentCookie = "agy_dt=refreshed"
                second.onStartCommand(null, httpsU("$pubHost/"))
                assertEquals("refreshed cookie must clear 401 block and dial again", 2, dials)
            }
        }
    }

    @Test
    fun fourthReviewM04LateSupersededLoadAfterCommitAndM06AuthFingerprintOnly() {
        // M04: A -> B -> A rejected -> B committed -> second late A callback MUST STILL be rejected!
        val hA = "a." + "example" + ".com"
        val hB = "b." + "example" + ".com"
        val hC = "c." + "example" + ".com"
        val hosts = setOf(hA, hB, hC)
        val urlA = httpsU(hA)
        val urlB = httpsU(hB)
        val tracker = EndpointFailoverTracker()
        tracker.syncNavigation("p", urlA, 1L)
        tracker.syncNavigation("p", urlB, 2L)
        assertFalse(tracker.onMainFrameLoadSucceeded(urlA, hosts))
        assertTrue(tracker.onMainFrameLoadSucceeded(urlB, hosts))
        assertFalse(
            "late load callback from superseded origin A after B committed must remain rejected",
            tracker.onMainFrameLoadSucceeded(urlA, hosts)
        )
        assertEquals(urlB, tracker.activeBaseUrl)

        // M06: UI preference cookie changes (mgy_theme) must NOT lift 401 block, and preference-only cookies must NOT dial
        val h = "old-session." + "example" + ".test"
        val origin = httpsU(h)
        BackgroundEventsPolicy.recordAuthRejectedCookie(origin, "agy_dt=old; mgy_theme=dark")
        assertTrue(BackgroundEventsPolicy.isBlockedByTerminalState(h, origin, "agy_dt=old; mgy_theme=dark"))
        assertTrue(
            "changing only mgy_theme without changing auth credential must stay blocked",
            BackgroundEventsPolicy.isBlockedByTerminalState(h, origin, "agy_dt=old; mgy_theme=light")
        )
        assertFalse(
            "changing real auth credential agy_dt lifts 401 block",
            BackgroundEventsPolicy.isBlockedByTerminalState(h, origin, "agy_dt=new; mgy_theme=light")
        )
        assertEquals(
            BackgroundEventsConnectAction.SUSPEND_MISSING_PUBLIC_COOKIE,
            BackgroundEventsPolicy.decide(h, origin, "mgy_theme=light; lang=zh-CN")
        )
        assertEquals(
            BackgroundChannelCapability.UNSUPPORTED_PURE_RELAY_E2EE_ONLY,
            BackgroundEventsPolicy.describeCapability("direct", "r-b." + "example" + ".test", httpsU("r-b." + "example" + ".test"), "agy_dt=valid")
        )
        assertEquals(
            BackgroundChannelCapability.UNSUPPORTED_PURE_RELAY_E2EE_ONLY,
            BackgroundEventsPolicy.describeCapability("play", "r-b." + "example" + ".test", httpsU("r-b." + "example" + ".test"), "agy_dt=valid")
        )
    }

    @Test
    fun lateCallbacksDoNotSurviveReloadEvenWhenUrlIsIdentical() {
        val tracker = EndpointFailoverTracker()
        val a = httpsU(hostA)
        val b = httpsU(hostB)
        val trusted = setOf(hostA, hostB)
        tracker.syncNavigation("p", a, 1)
        val oldA = tracker.currentNavigationSeq
        tracker.syncNavigation("p", b, 2)
        val oldB = tracker.currentNavigationSeq
        assertTrue(tracker.onMainFrameLoadSucceeded(b, trusted, oldB))
        tracker.syncNavigation("p", b, 3)
        assertFalse(tracker.onMainFrameLoadSucceeded(a, trusted))
        assertFalse(tracker.onMainFrameLoadSucceeded(a, trusted, oldA))
        assertFalse(tracker.onMainFrameLoadSucceeded(b, trusted, oldB))
        assertNull(tracker.onMainFrameError(b, listOf(a, b), oldB))
        assertEquals(b, tracker.activeBaseUrl)
        assertTrue(tracker.onMainFrameLoadSucceeded(b, trusted, tracker.currentNavigationSeq))
        tracker.syncNavigation("p", "$b/old", 4)
        tracker.syncNavigation("p", "$b/new", 5)
        assertFalse(tracker.isCurrentNavigationUrl("$b/old", trusted))
        assertNull(tracker.onMainFrameError("$b/old", listOf(b, a)))
        assertEquals(b, tracker.activeBaseUrl)
    }

    @Test
    fun csrfRotationIsNotDeviceReauthentication() {
        val origin = httpsU(hostB)
        BackgroundEventsPolicy.recordAuthRejectedCookie(origin, "agy_dt=old; csrfToken=v1")
        assertTrue(BackgroundEventsPolicy.isBlockedByTerminalState(hostB, origin, "csrfToken=v2; agy_dt=old"))
        assertEquals(
            BackgroundEventsConnectAction.SUSPEND_MISSING_PUBLIC_COOKIE,
            BackgroundEventsPolicy.decide(hostB, origin, "csrfToken=v2; agy_session=unrelated")
        )
        assertFalse(BackgroundEventsPolicy.isBlockedByTerminalState(hostB, origin, "agy_dt=new"))
        assertEquals(BackgroundEventsConnectAction.CONNECT, BackgroundEventsPolicy.decide(hostB, origin, "agy_dt=new"))
    }
}
