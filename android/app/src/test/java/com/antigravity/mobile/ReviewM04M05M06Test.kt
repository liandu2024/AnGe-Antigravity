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

    private fun httpU(hostPort: String) = "http$sep$hostPort"
    private fun httpsU(hostPort: String) = "https$sep$hostPort"

    @Test
    fun taskNotificationIdentityDoesNotDependOnJavaHashCodeOrDelimiters() {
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

        val profile2 = GatewayProfile(
            id = "p1",
            name = "Dual-Line Mac",
            primaryUrl = urlA,
            fallbackUrl = urlB
        )
        var uiState2 = GatewayUiState(
            profiles = listOf(profile2),
            activeProfileId = "p1",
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

        tracker3.onManualRetry(retryUrlOrBase = urlA)
        assertEquals(urlB, tracker3.onMainFrameError(urlA, threeCandidates))

        tracker3.onNetworkRestored(preferredUrlOrBase = urlB)
        assertEquals(urlA, tracker3.onMainFrameError(urlB, threeCandidates))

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
            assertFalse(tracker.onMainFrameLoadSucceeded(failed))
        }
        assertEquals("all 3 unreachable endpoints must be tried at most once", urls, visited)

        tracker.beginRound("profile", urls[0], 2L)
        assertEquals(urls[1], tracker.onMainFrameError(urls[0], urls))
        tracker.syncNavigation("profile", urls[1], 2L)
        assertNull("stale error for urls[0] while loading urls[1] must be ignored", tracker.onMainFrameError(urls[0], urls))
        assertEquals(urls[1], tracker.activeBaseUrl)

        val localHttp = httpU("box.local:58900")
        val localHttps = httpsU("box.local")
        tracker.beginRound("profile-local", localHttp, 3L)
        assertTrue(tracker.onMainFrameLoadSucceeded(localHttps))
        assertEquals(localHttps, tracker.activeBaseUrl)
    }

    @Test
    fun m05DeletingLastHostClearsPersistedUrlStopsServiceAndIgnoresLateCallbacksAndRestart() {
        BackgroundEventsPolicy.clearAllTerminalStates()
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
            cookieProvider = { "agy_sess=valid_session_cookie" },
            socketConnector = { wsUrl, origin, cookie, host, listener ->
                FakeManagedSocket(wsUrl, origin, cookie, host, listener).also { createdSockets.add(it) }
            },
            scheduler = scheduler,
            hasConfiguredProfiles = { hasProfiles },
            onStartForeground = { fgStarts += 1 },
            onStopService = { stopCount += 1 },
            onAlertFrame = { origin, raw -> deliveredAlerts.add("$origin $raw") }
        )

        val res1 = controller.onStartCommand(action = null, explicitBaseUrl = oldHost)
        assertEquals(Service.START_STICKY, res1)
        assertEquals(oldHost, urlStore.saved)
        assertEquals(1, createdSockets.size)
        assertEquals(1, fgStarts)
        val socketA = createdSockets.single()

        controller.onStartCommand(action = null, explicitBaseUrl = nextHost)
        assertEquals(2, createdSockets.size)
        assertTrue("old socket A must be canceled/closed on host switch", socketA.canceled || socketA.closed)
        val socketB = createdSockets.last()
        assertTrue(socketB.origin.contains("192.168.1.99"))

        socketA.listener.onMessage("""{"type":"alert"}""")
        socketA.listener.onFailure(httpCode = null)
        assertEquals("late message from invalidated socket A must be ignored", 0, deliveredAlerts.size)
        assertEquals("late failure from invalidated socket A must schedule 0 reconnects", 0, scheduler.queue.size)

        socketB.listener.onMessage("alert-on-B")
        assertEquals(listOf("$nextHost alert-on-B"), deliveredAlerts)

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

        val countBeforeLateExplicit = createdSockets.size
        val fgBeforeLateExplicit = fgStarts
        val explicitAfterDeleteMode = controller.onStartCommand(action = null, explicitBaseUrl = oldHost)
        assertEquals(Service.START_NOT_STICKY, explicitAfterDeleteMode)
        assertNull("late explicit start after profile deletion must NOT re-save URL", urlStore.saved)
        assertEquals("late explicit start after profile deletion must open 0 sockets", countBeforeLateExplicit, createdSockets.size)
        assertEquals("late explicit start after profile deletion must NOT start foreground", fgBeforeLateExplicit, fgStarts)

        urlStore.saved = oldHost
        val restartMode = controller.onStartCommand(action = null, explicitBaseUrl = null)
        assertEquals(Service.START_NOT_STICKY, restartMode)
        assertNull("stale persisted URL must be purged when 0 profiles exist", urlStore.saved)
        assertEquals("OS restart with no hosts must open 0 sockets", countBeforeLateExplicit, createdSockets.size)
    }

    @Test
    fun m05RejectsDeletedHostExplicitUrlWhilePreservingRemainingConfiguredHostConnection() {
        BackgroundEventsPolicy.clearAllTerminalStates()
        val deletedHostA = httpsU(hostA)
        val activeHostB = httpU("192.168.1.99:58900")
        val allowedOrigins = mutableSetOf(deletedHostA, activeHostB)
        val urlStore = FakeUrlStore()
        val scheduler = FakeScheduler()
        val createdSockets = mutableListOf<FakeManagedSocket>()
        var stopCount = 0

        val controller = NotificationServiceController(
            urlStore = urlStore,
            cookieProvider = { "agy_sess=ok_session" },
            socketConnector = { wsUrl, origin, cookie, host, listener ->
                FakeManagedSocket(wsUrl, origin, cookie, host, listener).also { createdSockets.add(it) }
            },
            scheduler = scheduler,
            hasConfiguredProfiles = { allowedOrigins.isNotEmpty() },
            onStopService = { stopCount += 1 },
            isAllowedEndpoint = { origin -> origin in allowedOrigins }
        )

        assertEquals(Service.START_STICKY, controller.onStartCommand(null, activeHostB))
        assertEquals(1, createdSockets.size)
        val socketB = createdSockets.single()
        allowedOrigins.remove(deletedHostA)

        assertEquals(Service.START_STICKY, controller.onStartCommand(null, deletedHostA))
        assertEquals(activeHostB, urlStore.saved)
        assertEquals(1, createdSockets.size)
        assertFalse(socketB.canceled || socketB.closed)
        assertEquals(0, stopCount)

        socketB.listener.onClosed(1006, "network drop")
        assertEquals(1, scheduler.queue.size)
        allowedOrigins.clear()
        assertTrue(scheduler.runNext())
        assertNull(urlStore.saved)
        assertEquals(1, createdSockets.size)
        assertEquals(1, stopCount)
    }

    @Test
    fun m06RequiresSessionCookieForBothLanAndPublicAndSuspendsOn401UntilSessionChanges() {
        BackgroundEventsPolicy.clearAllTerminalStates()
        val lanUrl = httpU("192.168.1.88:58900")
        val pubUrl = httpsU(pubHost)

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

        // 1. v2.0.0: LAN direct WITHOUT agy_sess -> MUST suspend (zero unauthenticated LAN bypass!)
        cookiesByOrigin[lanUrl] = null
        assertEquals(Service.START_NOT_STICKY, controller.onStartCommand(action = null, explicitBaseUrl = lanUrl))
        assertEquals(BackgroundEventsConnectAction.SUSPEND_MISSING_SESSION_COOKIE, controller.lastConnectAction)
        assertEquals("unauthenticated LAN URL must NOT dial /gateway/events in v2.0", 0, createdSockets.size)
        assertEquals(0, fgStarts)
        assertEquals(1, stopCalls)
        assertEquals(0, scheduler.queue.size)

        // 2. Legacy agy_dt cookie alone is ignored in v2.0.0
        cookiesByOrigin[lanUrl] = "agy_dt=legacy_token"
        assertEquals(Service.START_NOT_STICKY, controller.onStartCommand(action = null, explicitBaseUrl = lanUrl))
        assertEquals(BackgroundEventsConnectAction.SUSPEND_MISSING_SESSION_COOKIE, controller.lastConnectAction)
        assertEquals(0, createdSockets.size)

        // 3. LAN direct WITH agy_sess -> connects normally, promotes foreground, and backs off on transient disconnect
        cookiesByOrigin[lanUrl] = "agy_sess=lan_session_1"
        assertEquals(Service.START_STICKY, controller.onStartCommand(action = null, explicitBaseUrl = lanUrl))
        assertEquals(BackgroundEventsConnectAction.CONNECT, controller.lastConnectAction)
        assertEquals(1, createdSockets.size)
        assertEquals(1, fgStarts)
        createdSockets.last().listener.onFailure(httpCode = null)
        assertEquals("LAN transient failure should schedule 1 backoff reconnect", 1, scheduler.queue.size)
        assertEquals(3_000L, scheduler.queue.first().delayMs)
        scheduler.cancelAll()

        // 4. Public direct WITHOUT session cookie -> must suspend quietly with 0 sockets
        createdSockets.clear()
        fgStarts = 0
        stopCalls = 0
        cookiesByOrigin[pubUrl] = null
        assertEquals(Service.START_NOT_STICKY, controller.onStartCommand(action = null, explicitBaseUrl = pubUrl))
        assertEquals(BackgroundEventsConnectAction.SUSPEND_MISSING_SESSION_COOKIE, controller.lastConnectAction)
        assertEquals(0, createdSockets.size)
        assertEquals(0, fgStarts)
        assertEquals(1, stopCalls)
        assertEquals(0, scheduler.queue.size)

        // 5. Public direct WITH agy_sess -> connects immediately
        cookiesByOrigin[pubUrl] = "agy_sess=valid_pub_token"
        assertEquals(Service.START_STICKY, controller.onStartCommand(action = null, explicitBaseUrl = pubUrl))
        assertEquals(BackgroundEventsConnectAction.CONNECT, controller.lastConnectAction)
        assertEquals(1, createdSockets.size)
        assertEquals(1, fgStarts)
        assertEquals("agy_sess=valid_pub_token", createdSockets.last().cookie)

        // Expired cookie returning HTTP 401 -> suspends with 0 timers, exits foreground, until agy_sess changes!
        stopCalls = 0
        createdSockets.last().listener.onFailure(httpCode = 401)
        assertEquals(BackgroundEventsConnectAction.SUSPEND_AUTH_REJECTED, controller.lastConnectAction)
        assertEquals("HTTP 401 must NOT loop reconnect timers with rejected cookie", 0, scheduler.queue.size)
        assertEquals("HTTP 401 suspension must demote/stop idle foreground service", 1, stopCalls)
        cookiesByOrigin[pubUrl] = "agy_sess=refreshed_pub_token"
        assertEquals(Service.START_STICKY, controller.onStartCommand(action = null, explicitBaseUrl = pubUrl))
        assertEquals("refreshed agy_sess via syncStart must resume connection", 2, createdSockets.size)

        // 6. Android 14/15 ForegroundService onTimeout: cleans up active socket & timers and exits cleanly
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
        BackgroundEventsPolicy.clearAllTerminalStates()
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

        for (code in listOf(401, 403, 410)) {
            BackgroundEventsPolicy.clearAllTerminalStates()
            val sharedStore = FakeUrlStore()
            var currentCookie: String? = "agy_sess=dummy_$code"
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

            currentCookie = "agy_sess=refreshed_$code"
            second.onStartCommand(null, httpsU("$pubHost/"))
            assertEquals("refreshed agy_sess must clear $code block and dial again", 2, dials)
        }
    }

    @Test
    fun fourthReviewM04LateSupersededLoadAfterCommitAndM06AuthFingerprintOnly() {
        BackgroundEventsPolicy.clearAllTerminalStates()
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

        val origin = httpsU("old-session." + "example" + ".test")
        BackgroundEventsPolicy.recordAuthRejectedCookie(origin, "agy_sess=old; mgy_theme=dark")
        assertTrue(BackgroundEventsPolicy.isBlockedByTerminalState(origin, "agy_sess=old; mgy_theme=dark"))
        assertTrue(
            "changing only mgy_theme without changing agy_sess must stay blocked",
            BackgroundEventsPolicy.isBlockedByTerminalState(origin, "agy_sess=old; mgy_theme=light")
        )
        assertFalse(
            "changing real auth credential agy_sess lifts 401 block",
            BackgroundEventsPolicy.isBlockedByTerminalState(origin, "agy_sess=new; mgy_theme=light")
        )
        assertEquals(
            BackgroundEventsConnectAction.SUSPEND_MISSING_SESSION_COOKIE,
            BackgroundEventsPolicy.decide(origin, "mgy_theme=light; lang=zh-CN")
        )
        assertEquals(
            BackgroundChannelCapability.REQUIRES_WEB_SESSION_COOKIE,
            BackgroundEventsPolicy.describeCapability(origin, "mgy_theme=light")
        )
        assertEquals(
            BackgroundChannelCapability.FOREGROUND_WS_SUPPORTED,
            BackgroundEventsPolicy.describeCapability(origin, "agy_sess=valid_sess")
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
    fun csrfRotationIsNotSessionReauthentication() {
        BackgroundEventsPolicy.clearAllTerminalStates()
        val origin = httpsU(hostB)
        BackgroundEventsPolicy.recordAuthRejectedCookie(origin, "agy_sess=old; csrfToken=v1")
        assertTrue(BackgroundEventsPolicy.isBlockedByTerminalState(origin, "csrfToken=v2; agy_sess=old"))
        assertEquals(
            BackgroundEventsConnectAction.SUSPEND_MISSING_SESSION_COOKIE,
            BackgroundEventsPolicy.decide(origin, "csrfToken=v2; agy_dt=retired")
        )
        assertFalse(BackgroundEventsPolicy.isBlockedByTerminalState(origin, "agy_sess=new"))
        assertEquals(BackgroundEventsConnectAction.CONNECT, BackgroundEventsPolicy.decide(origin, "agy_sess=new"))
    }
}
