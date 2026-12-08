package com.antigravity.mobile.ui.theme

import androidx.compose.ui.unit.dp
import com.antigravity.mobile.data.model.CompletedTaskVisibility
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.model.HomeTasksPartition
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.data.model.UIPrefsResponse
import com.antigravity.mobile.data.model.buildProjectTreeGroups
import com.antigravity.mobile.data.service.JsonConfig
import com.antigravity.mobile.data.service.parseConversationEventFrame
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.time.Instant

class OnyxUIPrefsTest {

    private fun iso(epochMs: Long): String = Instant.ofEpochMilli(epochMs).toString()

    // MARK: - 1. Open-Box Three-Tier Corner Radius Derivation

    @Test
    fun testOpenBoxThreeTierCornerRadiusDerivation() {
        // 0dp: sharp corners across all tiers
        val r0 = OnyxCornerRadius(0)
        assertEquals(0, r0.clamped)
        assertEquals(0.dp, r0.field)
        assertEquals(0.dp, r0.card)
        assertEquals(0.dp, r0.panel)
        assertEquals(0.dp, r0.micro)

        // 12dp: Compact preset
        val r12 = OnyxCornerRadius(12)
        assertEquals(12, r12.clamped)
        assertEquals(12.dp, r12.field)
        assertEquals(13.dp, r12.card)
        assertEquals(15.dp, r12.panel)
        assertEquals(5.dp, r12.micro) // round(12 * 0.45 = 5.4) = 5

        // 18dp: Standard default preset
        val r18 = OnyxCornerRadius()
        assertEquals(18, r18.base)
        assertEquals(18, r18.clamped)
        assertEquals(18.dp, r18.field)
        assertEquals(19.dp, r18.card)
        assertEquals(21.dp, r18.panel)
        assertEquals(8.dp, r18.micro) // round(18 * 0.45 = 8.1) = 8

        // 24dp: Large preset
        val r24 = OnyxCornerRadius(24)
        assertEquals(24, r24.clamped)
        assertEquals(24.dp, r24.field)
        assertEquals(25.dp, r24.card)
        assertEquals(27.dp, r24.panel)
        assertEquals(8.dp, r24.micro) // round(24 * 0.45 = 10.8) -> clamped to 8

        // 32dp: Max supported radius
        val r32 = OnyxCornerRadius(32)
        assertEquals(32, r32.clamped)
        assertEquals(32.dp, r32.field)
        assertEquals(33.dp, r32.card)
        assertEquals(35.dp, r32.panel)
        assertEquals(8.dp, r32.micro)

        // Small positive value clamps micro to minimum 4dp
        val r1 = OnyxCornerRadius(1)
        assertEquals(1.dp, r1.field)
        assertEquals(2.dp, r1.card)
        assertEquals(4.dp, r1.panel)
        assertEquals(4.dp, r1.micro)

        // Out-of-bounds inputs clamp cleanly into 0..32
        val rLow = OnyxCornerRadius(-10)
        assertEquals(0, rLow.clamped)
        assertEquals(0.dp, rLow.field)
        assertEquals(0.dp, rLow.card)
        assertEquals(0.dp, rLow.panel)
        assertEquals(0.dp, rLow.micro)

        val rHigh = OnyxCornerRadius(99)
        assertEquals(32, rHigh.clamped)
        assertEquals(32.dp, rHigh.field)
        assertEquals(33.dp, rHigh.card)
        assertEquals(35.dp, rHigh.panel)
        assertEquals(8.dp, rHigh.micro)

        // Concentric / directional helper shapes collapse cleanly at base=0 and derive smoothly across 0/12/18/24/32
        assertEquals(androidx.compose.foundation.shape.RoundedCornerShape(0.dp), r0.insetFieldShape(3.dp))
        assertEquals(androidx.compose.foundation.shape.RoundedCornerShape(9.dp), r12.insetFieldShape(3.dp))
        assertEquals(androidx.compose.foundation.shape.RoundedCornerShape(15.dp), r18.insetFieldShape(3.dp))
        assertEquals(androidx.compose.foundation.shape.RoundedCornerShape(21.dp), r24.insetFieldShape(3.dp))
        assertEquals(androidx.compose.foundation.shape.RoundedCornerShape(29.dp), r32.insetFieldShape(3.dp))
        assertEquals(androidx.compose.foundation.shape.RoundedCornerShape(0.dp), r0.insetFieldShape(2.dp))
        assertEquals(androidx.compose.foundation.shape.RoundedCornerShape(10.dp), r12.insetFieldShape(2.dp))
        assertEquals(androidx.compose.foundation.shape.RoundedCornerShape(16.dp), r18.insetFieldShape(2.dp))
        assertEquals(androidx.compose.foundation.shape.RoundedCornerShape(22.dp), r24.insetFieldShape(2.dp))
        assertEquals(androidx.compose.foundation.shape.RoundedCornerShape(30.dp), r32.insetFieldShape(2.dp))
        assertEquals(androidx.compose.foundation.shape.RoundedCornerShape(0.dp), r0.proportionalShape(18.dp, 0.28f))
        assertEquals(androidx.compose.foundation.shape.RoundedCornerShape(0.dp), r0.miniShape)
        assertEquals(androidx.compose.foundation.shape.RoundedCornerShape(0.dp), r0.panelBottomShape)
        assertEquals(androidx.compose.foundation.shape.RoundedCornerShape(0.dp), r0.cardBottomShape)
    }

    @Test
    fun testGlobalCornerRadiusConvergenceGuardOnUiPrimitivesAndSources() {
        val uiRootCandidates = listOf(
            File("src/main/java/com/antigravity/mobile/ui"),
            File("app/src/main/java/com/antigravity/mobile/ui")
        )
        val uiRoot = uiRootCandidates.firstOrNull { it.isDirectory }
        assertNotNull("Expected Android UI source directory to exist for static guard", uiRoot)

        val ktFiles = uiRoot!!.walkTopDown().filter { it.isFile && it.extension == "kt" }.toList()
        assertTrue("Expected UI Kotlin source files", ktFiles.isNotEmpty())

        // 1. Zero hardcoded RoundedCornerShape(...) outside theme/Theme.kt
        val roundedCornerRegex = Regex("""\b(?:Absolute)?RoundedCornerShape\s*\(""")
        val hardcodedRoundedViolations = mutableListOf<String>()
        val pillTrueViolations = mutableListOf<String>()
        val pillTrueRegex = Regex("""\bpill\s*=\s*true\b""")

        for (file in ktFiles) {
            val relPath = file.relativeTo(uiRoot).path.replace('\\', '/')
            file.readLines().forEachIndexed { index, rawLine ->
                val trimmed = rawLine.trim()
                if (trimmed.startsWith("import ") || trimmed.startsWith("//") || trimmed.startsWith("*")) {
                    return@forEachIndexed
                }
                if (relPath != "theme/Theme.kt" && roundedCornerRegex.containsMatchIn(rawLine)) {
                    hardcodedRoundedViolations += "$relPath:${index + 1}: $trimmed"
                }
                if (pillTrueRegex.containsMatchIn(rawLine)) {
                    pillTrueViolations += "$relPath:${index + 1}: $trimmed"
                }
            }
        }
        assertTrue(
            "Found hardcoded RoundedCornerShape outside Theme.kt:\n${hardcodedRoundedViolations.joinToString("\n")}",
            hardcodedRoundedViolations.isEmpty()
        )
        assertTrue(
            "Found pill = true overrides bypassing global corner radius:\n${pillTrueViolations.joinToString("\n")}",
            pillTrueViolations.isEmpty()
        )

        // 2. Core OnyxUiKit primitives must obey LocalOnyxRadius rather than CircleShape / microShape regressions
        val uiKitFile = File(uiRoot, "components/OnyxUiKit.kt")
        assertTrue("Expected OnyxUiKit.kt to exist", uiKitFile.isFile)
        val uiKitSource = uiKitFile.readText()

        fun extractComposableBody(name: String): String {
            val start = uiKitSource.indexOf("fun $name(")
            assertTrue("Expected composable $name in OnyxUiKit.kt", start >= 0)
            val nextFun = uiKitSource.indexOf("\n@Composable", start + 1).let {
                if (it < 0) uiKitSource.length else it
            }
            return uiKitSource.substring(start, nextFun)
        }

        val sheetHeaderBody = extractComposableBody("OnyxSheetHeader")
        assertFalse("OnyxSheetHeader must not hardcode CircleShape", sheetHeaderBody.contains("CircleShape"))
        assertTrue("OnyxSheetHeader done button must use onyxRadius.fieldShape", sheetHeaderBody.contains("onyxRadius.fieldShape"))

        val badgeBody = extractComposableBody("OnyxMonochromeBadge")
        assertFalse("OnyxMonochromeBadge must not hardcode CircleShape", badgeBody.contains("CircleShape"))
        assertTrue("OnyxMonochromeBadge must use onyxRadius.microShape", badgeBody.contains("onyxRadius.microShape"))

        val outlineActionBody = extractComposableBody("OnyxOutlineActionButton")
        assertFalse("OnyxOutlineActionButton must not hardcode CircleShape", outlineActionBody.contains("CircleShape"))
        assertTrue("OnyxOutlineActionButton must use onyxRadius.fieldShape", outlineActionBody.contains("onyxRadius.fieldShape"))

        val outlineIconBody = extractComposableBody("OnyxOutlineIconButton")
        assertFalse("OnyxOutlineIconButton must not fall back to microShape", outlineIconBody.contains("onyxRadius.microShape"))
        assertTrue("OnyxOutlineIconButton must default to onyxRadius.fieldShape", outlineIconBody.contains("onyxRadius.fieldShape"))
        assertTrue("OnyxOutlineIconButton CircleShape branch must guard clamped > 0", outlineIconBody.contains("onyxRadius.clamped > 0"))

        val primaryActionBody = extractComposableBody("OnyxPrimaryActionButton")
        assertFalse("OnyxPrimaryActionButton must not hardcode CircleShape", primaryActionBody.contains("CircleShape"))
        assertTrue("OnyxPrimaryActionButton must use onyxRadius.fieldShape", primaryActionBody.contains("onyxRadius.fieldShape"))

        val segmentedBody = extractComposableBody("OnyxSegmentedControl")
        assertFalse("OnyxSegmentedControl must not hardcode CircleShape", segmentedBody.contains("CircleShape"))
        assertTrue("OnyxSegmentedControl outer track must use onyxRadius.fieldShape", segmentedBody.contains("onyxRadius.fieldShape"))
        assertTrue("OnyxSegmentedControl thumb must use concentric insetFieldShape", segmentedBody.contains("onyxRadius.insetFieldShape("))

        val togglePillBody = extractComposableBody("OnyxTogglePill")
        assertFalse("OnyxTogglePill must not hardcode CircleShape", togglePillBody.contains("CircleShape"))
        assertFalse("OnyxTogglePill must not use microShape", togglePillBody.contains("onyxRadius.microShape"))
        assertTrue("OnyxTogglePill must use onyxRadius.fieldShape", togglePillBody.contains("onyxRadius.fieldShape"))
    }

    @Test
    fun testUIPrefsJsonDecodingAndEventFrameTimestamp() {
        val decoded = JsonConfig.instance.decodeFromString<UIPrefsResponse>(
            """{"version":1,"completedTaskDismissMinutes":120,"globalCornerRadius":24,"updatedAt":1733123456789}"""
        ).clamped()
        assertEquals(1, decoded.version)
        assertEquals(120, decoded.completedTaskDismissMinutes)
        assertEquals(24, decoded.globalCornerRadius)
        assertEquals(1733123456789L, decoded.updatedAt)

        val clamped = UIPrefsResponse(
            version = 0,
            completedTaskDismissMinutes = -99,
            globalCornerRadius = 77,
            updatedAt = -5L
        ).clamped()
        assertEquals(1, clamped.version)
        assertEquals(-1, clamped.completedTaskDismissMinutes)
        assertEquals(32, clamped.globalCornerRadius)
        assertEquals(0L, clamped.updatedAt)

        val helloFrame = parseConversationEventFrame(
            """{"type":"hello","rev":4,"uiPrefsUpdatedAt":1733000001234}"""
        )
        assertNotNull(helloFrame)
        assertEquals(1733000001234L, helloFrame!!.uiPrefsUpdatedAt)

        val changedFrame = parseConversationEventFrame(
            """{"type":"changed","rev":5,"uiPrefsUpdatedAt":1733000005678}"""
        )
        assertEquals(1733000005678L, changedFrame?.uiPrefsUpdatedAt)

        val beatFrame = parseConversationEventFrame(
            """{"type":"beat","rev":5,"ts":1733000009000,"desktop":"ok","uiPrefsUpdatedAt":1733000005678}"""
        )
        assertEquals(1733000005678L, beatFrame?.uiPrefsUpdatedAt)
    }

    // MARK: - 2. Completed Task Delayed Dismiss Formula

    @Test
    fun testCompletedTaskImmediateDismissZeroMinutes() {
        val t0 = 1_760_000_000_000L
        val modMs = t0 - 5 * 60_000L
        val viewMs = t0 - 1_000L

        val readRecent = ConversationItem(
            id = "done-read-recent",
            title = "Recently read task",
            status = ConversationStatus.IDLE,
            lastModifiedTime = iso(modMs),
            isUnread = false,
            effectiveViewEpochMs = viewMs
        )
        val unreadTask = ConversationItem(
            id = "done-unread",
            title = "Still unread task",
            status = ConversationStatus.IDLE,
            lastModifiedTime = iso(modMs),
            isUnread = true,
            effectiveViewEpochMs = modMs - 60_000L
        )
        val markedUnreadTask = ConversationItem(
            id = "done-marked-unread",
            title = "Explicitly marked unread",
            status = ConversationStatus.IDLE,
            lastModifiedTime = iso(modMs),
            isUnread = true,
            markedAsUnread = true,
            effectiveViewEpochMs = viewMs
        )

        val partition = HomeTasksPartition.from(
            conversations = listOf(readRecent, unreadTask, markedUnreadTask),
            completedTaskDismissMinutes = 0,
            nowMs = t0,
            clickedCompletedAt = mapOf(readRecent.id to viewMs)
        )

        assertEquals(listOf("done-marked-unread", "done-unread"), partition.completed.map { it.id })
        assertTrue(partition.completedReadIds.isEmpty())
        assertEquals(2, partition.totalCount)
    }

    @Test
    fun testCompletedTaskDelayedDismiss30MinutesAndAutoExpiry() {
        val t0 = 1_760_000_000_000L
        val modMs = t0 - 10 * 60_000L
        val viewMs = t0

        val clickedRecent = ConversationItem(
            id = "done-clicked-recent",
            title = "Clicked completed task",
            status = ConversationStatus.IDLE,
            lastModifiedTime = iso(modMs),
            isUnread = false,
            effectiveViewEpochMs = viewMs
        )

        // Immediately after clicking (0m elapsed) -> retained as read (no blue dot)
        assertEquals(
            CompletedTaskVisibility.READ_RETAINED,
            HomeTasksPartition.evaluateCompletedVisibility(
                item = clickedRecent,
                dismissMinutes = 30,
                nowMs = viewMs + 10_000L,
                clickedCompletedAt = mapOf(clickedRecent.id to viewMs)
            )
        )

        // 29m59s after clicking -> still retained
        val beforeExpiry = HomeTasksPartition.from(
            conversations = listOf(clickedRecent),
            completedTaskDismissMinutes = 30,
            nowMs = viewMs + 30L * 60_000L - 1_000L,
            clickedCompletedAt = mapOf(clickedRecent.id to viewMs)
        )
        assertEquals(listOf("done-clicked-recent"), beforeExpiry.completed.map { it.id })
        assertTrue(beforeExpiry.isCompletedItemRead("done-clicked-recent"))
        assertEquals(1, beforeExpiry.totalCount)

        // Exactly 30m after clicking -> auto-dismissed
        val atExpiry = HomeTasksPartition.from(
            conversations = listOf(clickedRecent),
            completedTaskDismissMinutes = 30,
            nowMs = viewMs + 30L * 60_000L,
            clickedCompletedAt = mapOf(clickedRecent.id to viewMs)
        )
        assertTrue(atExpiry.completed.isEmpty())
        assertEquals(0, atExpiry.totalCount)
        assertTrue(atExpiry.isEmpty)
    }

    @Test
    fun testCompletedTaskNeverAutoDismissNegativeOneAndArchiveExclusion() {
        val t0 = 1_760_000_000_000L
        val modMs = t0 - 2 * 3600_000L
        val viewMs = t0 - 1 * 3600_000L
        val tenDaysLater = t0 + 10L * 24L * 3600_000L

        val retainedForever = ConversationItem(
            id = "done-never-dismiss",
            title = "Keep forever until archived",
            status = ConversationStatus.IDLE,
            lastModifiedTime = iso(modMs),
            isUnread = false,
            effectiveViewEpochMs = viewMs
        )
        val archivedSame = retainedForever.copy(id = "done-archived", isArchived = true)

        val partition = HomeTasksPartition.from(
            conversations = listOf(retainedForever, archivedSame),
            completedTaskDismissMinutes = -1,
            nowMs = tenDaysLater
        )
        assertEquals(listOf("done-never-dismiss"), partition.completed.map { it.id })
        assertTrue(partition.isCompletedItemRead("done-never-dismiss"))
        assertEquals(1, partition.totalCount)
    }

    @Test
    fun testOldHistoricalSessionDoesNotIntrudeIntoCompletedSection() {
        val t0 = 1_760_000_000_000L
        val threeDaysAgo = t0 - 72L * 3600_000L

        // User opens a 3-day-old already-read conversation from the Projects tab (not clicked from Completed)
        val oldProjectChat = ConversationItem(
            id = "old-project-chat",
            title = "Legacy discussion from 3 days ago",
            status = ConversationStatus.IDLE,
            lastModifiedTime = iso(threeDaysAgo),
            isUnread = false,
            effectiveViewEpochMs = t0
        )

        // Must stay hidden under both 30-minute delayed dismiss and never-auto-dismiss (-1)
        assertEquals(
            CompletedTaskVisibility.HIDDEN,
            HomeTasksPartition.evaluateCompletedVisibility(
                item = oldProjectChat,
                dismissMinutes = 30,
                nowMs = t0 + 5_000L,
                clickedCompletedAt = emptyMap()
            )
        )
        assertEquals(
            CompletedTaskVisibility.HIDDEN,
            HomeTasksPartition.evaluateCompletedVisibility(
                item = oldProjectChat,
                dismissMinutes = -1,
                nowMs = t0 + 5_000L,
                clickedCompletedAt = emptyMap()
            )
        )

        // Conversely, if an >24h unread task WAS explicitly clicked from Completed, clickedCompletedAt keeps it for the window
        assertEquals(
            CompletedTaskVisibility.READ_RETAINED,
            HomeTasksPartition.evaluateCompletedVisibility(
                item = oldProjectChat,
                dismissMinutes = 30,
                nowMs = t0 + 5_000L,
                clickedCompletedAt = mapOf(oldProjectChat.id to t0)
            )
        )
    }

    @Test
    fun testTaskCountsMatchVisibleItemsAcrossMixedStates() {
        val t0 = 1_760_000_000_000L
        val running = ConversationItem(
            id = "running-1",
            title = "Running",
            status = ConversationStatus.RUNNING,
            lastModifiedTime = iso(t0 - 60_000L)
        )
        val unreadDone = ConversationItem(
            id = "unread-done",
            title = "Unread Done",
            status = ConversationStatus.IDLE,
            lastModifiedTime = iso(t0 - 120_000L),
            isUnread = true,
            effectiveViewEpochMs = t0 - 300_000L
        )
        val readRetained = ConversationItem(
            id = "read-retained",
            title = "Read Retained",
            status = ConversationStatus.IDLE,
            lastModifiedTime = iso(t0 - 180_000L),
            isUnread = false,
            effectiveViewEpochMs = t0 - 5 * 60_000L // viewed before mod? No, make viewed after mod
        ).copy(
            lastModifiedTime = iso(t0 - 10 * 60_000L),
            effectiveViewEpochMs = t0 - 5 * 60_000L
        )
        val readExpired = ConversationItem(
            id = "read-expired",
            title = "Read Expired",
            status = ConversationStatus.IDLE,
            lastModifiedTime = iso(t0 - 45 * 60_000L),
            isUnread = false,
            effectiveViewEpochMs = t0 - 35 * 60_000L
        )

        val partition = HomeTasksPartition.from(
            conversations = listOf(running, unreadDone, readRetained, readExpired),
            completedTaskDismissMinutes = 30,
            nowMs = t0
        )

        assertEquals(listOf("running-1"), partition.inProgress.map { it.id })
        assertEquals(listOf("unread-done", "read-retained"), partition.completed.map { it.id })
        assertFalse(partition.isCompletedItemRead("unread-done"))
        assertTrue(partition.isCompletedItemRead("read-retained"))
        assertEquals(3, partition.totalCount)
    }

    @Test
    fun testCompletedTaskOrderUsesCompletedTimeAndProjectRunningIgnoresCollapse() {
        val t0 = 1_760_000_000_000L
        val olderCompletedButLaterRenamed = ConversationItem(
            id = "done-a",
            title = "Older done, later metadata edit",
            status = ConversationStatus.IDLE,
            workspaceName = "MultiGravity",
            completedTime = iso(t0 - 30 * 60_000L),
            lastModifiedTime = iso(t0 - 1 * 60_000L),
            isUnread = true
        )
        val newerCompleted = ConversationItem(
            id = "done-b",
            title = "Newer done",
            status = ConversationStatus.IDLE,
            workspaceName = "MultiGravity",
            completedTime = iso(t0 - 5 * 60_000L),
            lastModifiedTime = iso(t0 - 5 * 60_000L),
            isUnread = true
        )
        val runningBySubmitOlderMod = ConversationItem(
            id = "run-new-submit",
            title = "New submit",
            status = ConversationStatus.RUNNING,
            workspaceName = "MultiGravity",
            lastUserInputTime = iso(t0 - 2 * 60_000L),
            lastModifiedTime = iso(t0 - 2 * 60_000L)
        )
        val runningBySubmitOlder = ConversationItem(
            id = "run-old-submit",
            title = "Old submit",
            status = ConversationStatus.RUNNING,
            workspaceName = "OtherRepo",
            lastUserInputTime = iso(t0 - 15 * 60_000L),
            lastModifiedTime = iso(t0 - 30_000L)
        )
        val idleOnlyProjectConv = ConversationItem(
            id = "idle-only",
            title = "Idle",
            status = ConversationStatus.IDLE,
            workspaceName = "StaticRepo",
            lastModifiedTime = iso(t0 - 10 * 60_000L)
        )

        val partition = HomeTasksPartition.from(
            conversations = listOf(
                olderCompletedButLaterRenamed,
                newerCompleted,
                runningBySubmitOlder,
                runningBySubmitOlderMod,
                idleOnlyProjectConv
            ),
            completedTaskDismissMinutes = 30,
            nowMs = t0
        )

        assertEquals(listOf("run-new-submit", "run-old-submit"), partition.inProgress.map { it.id })
        assertEquals(listOf("done-b", "done-a"), partition.completed.map { it.id })

        val groups = buildProjectTreeGroups(
            conversations = listOf(
                olderCompletedButLaterRenamed,
                newerCompleted,
                runningBySubmitOlderMod,
                idleOnlyProjectConv
            ),
            projects = listOf(
                ProjectItem(rawId = "p1", name = "MultiGravity", alias = null, uri = "", path = "", isWorkspace = true),
                ProjectItem(rawId = "p2", name = "StaticRepo", alias = null, uri = "", path = "", isWorkspace = true)
            )
        )
        assertTrue(groups.first { it.title == "MultiGravity" }.hasRunningTasks)
        assertFalse(groups.first { it.title == "StaticRepo" }.hasRunningTasks)
    }

    // MARK: - 3. AnGe-Gravity Settings Localization Coverage

    @Test
    fun testAnGeGravitySettingsLocalizationAcrossLanguages() {
        try {
            L10n.setLanguagePreference("en")
            assertEquals("Completed task dismiss delay", "已完成任务点击后消失时间".loc)
            assertEquals("30 min (Default)", "30 分钟（默认）".loc)
            assertEquals("Never", "不自动消失".loc)
            assertEquals("Global corner radius", "全局圆角".loc)
            assertEquals("Compact 12", "紧凑 12".loc)
            assertEquals("Standard 18", "标准 18".loc)
            assertEquals("Large 24", "大圆角 24".loc)
            assertEquals("Control 18dp · Card 19dp · Panel 21dp", "控件 %1\$ddp · 卡片 %2\$ddp · 面板 %3\$ddp".loc(18, 19, 21))

            L10n.setLanguagePreference("ja")
            assertEquals("完了タスクの自動非表示時間", "已完成任务点击后消失时间".loc)
            assertEquals("30 分（デフォルト）", "30 分钟（默认）".loc)
            assertEquals("全体の角丸", "全局圆角".loc)
            assertEquals("コンパクト 12", "紧凑 12".loc)
            assertEquals("コントロール 18dp · カード 19dp · パネル 21dp", "控件 %1\$ddp · 卡片 %2\$ddp · 面板 %3\$ddp".loc(18, 19, 21))

            L10n.setLanguagePreference("zh-Hant")
            assertEquals("已完成任務點擊後消失時間", "已完成任务点击后消失时间".loc)
            assertEquals("30 分鐘（預設）", "30 分钟（默认）".loc)
            assertEquals("全域圓角", "全局圆角".loc)
            assertEquals("緊湊 12", "紧凑 12".loc)
            assertEquals("控制項 18dp · 卡片 19dp · 面板 21dp", "控件 %1\$ddp · 卡片 %2\$ddp · 面板 %3\$ddp".loc(18, 19, 21))
        } finally {
            L10n.setLanguagePreference("system")
        }
    }
}
