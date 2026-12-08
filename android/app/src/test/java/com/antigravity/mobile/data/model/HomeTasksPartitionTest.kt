package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class HomeTasksPartitionTest {

    @Test
    fun testHomeTabNormalizationAndLegacyMigration() {
        assertEquals(HomeTabIds.TASKS, HomeTabIds.normalize("tasks"))
        assertEquals(HomeTabIds.TASKS, HomeTabIds.normalize("conversations"))
        assertEquals(HomeTabIds.TASKS, HomeTabIds.normalize("CONVERSATIONS"))
        assertEquals(HomeTabIds.TASKS, HomeTabIds.normalize("chats"))
        assertEquals(HomeTabIds.PROJECTS, HomeTabIds.normalize("projects"))
        assertEquals(HomeTabIds.PROJECTS, HomeTabIds.normalize(null))
        assertEquals(HomeTabIds.PROJECTS, HomeTabIds.normalize("unknown"))
    }

    @Test
    fun testPartitionStrictlySplitsInProgressAndUnreadCompleted() {
        val actionOld = ConversationItem(
            id = "action-1",
            title = "Waiting approval",
            status = ConversationStatus.ACTION,
            workspaceName = "MultiGravity",
            lastModifiedTime = "2026-12-03T10:00:00Z",
            isUnread = false
        )
        val runningNew = ConversationItem(
            id = "running-1",
            title = "Active build",
            status = ConversationStatus.RUNNING,
            workspaceName = "Open-Box",
            lastModifiedTime = "2026-12-03T11:30:00Z",
            isUnread = false
        )
        val bgTaskIdle = ConversationItem(
            id = "bg-task-1",
            title = "Background dev server",
            status = ConversationStatus.IDLE,
            workspaceName = "DownMan",
            lastModifiedTime = "2026-12-03T11:00:00Z",
            hasRunningTasks = true,
            isUnread = true // running background task belongs ONLY to inProgress
        )
        val activeSwarm = ConversationItem(
            id = "swarm-1",
            title = "Swarm coordination",
            status = ConversationStatus.IDLE,
            workspaceName = "MultiGravity",
            lastModifiedTime = "2026-12-03T10:30:00Z",
            hasSwarm = true,
            swarmWorkingCount = 2,
            isUnread = true
        )
        val activeSubagents = ConversationItem(
            id = "subagents-parent",
            title = "Subagent parent",
            status = ConversationStatus.IDLE,
            workspaceName = "MultiGravity",
            lastModifiedTime = "2026-12-03T10:15:00Z",
            hasRunningSubagents = true
        )
        val unreadCompletedNew = ConversationItem(
            id = "done-unread-new",
            title = "Finished task new",
            status = ConversationStatus.IDLE,
            workspaceName = "Open-Box",
            lastModifiedTime = "2026-12-03T11:45:00Z",
            isUnread = true
        )
        val unreadCompletedError = ConversationItem(
            id = "error-unread",
            title = "Errored task unread",
            status = ConversationStatus.ERROR,
            workspaceName = "Open-Box",
            lastModifiedTime = "2026-12-03T11:20:00Z",
            hasRunningTasks = true, // ERROR status must NOT classify as running
            isUnread = true
        )
        val readCompleted = ConversationItem(
            id = "done-read",
            title = "Already viewed task",
            status = ConversationStatus.IDLE,
            workspaceName = "MultiGravity",
            lastModifiedTime = "2026-12-03T11:55:00Z",
            isUnread = false
        )
        val subagentSession = ConversationItem(
            id = "sub-child",
            title = "Child subagent",
            status = ConversationStatus.RUNNING,
            isSubagent = true,
            isUnread = true,
            lastModifiedTime = "2026-12-03T11:59:00Z"
        )
        val sideQuestion = ConversationItem(
            id = "btw-1",
            title = "Side question",
            status = ConversationStatus.RUNNING,
            isSideQuestion = true,
            isUnread = true,
            lastModifiedTime = "2026-12-03T11:59:00Z"
        )
        val archivedUnread = ConversationItem(
            id = "arch-1",
            title = "Archived item",
            status = ConversationStatus.IDLE,
            isArchived = true,
            isUnread = true,
            lastModifiedTime = "2026-12-03T11:59:00Z"
        )
        val localDraft = ConversationItem(
            id = "local_draft_1",
            title = "Draft",
            status = ConversationStatus.IDLE,
            isUnread = true,
            lastModifiedTime = "2026-12-03T11:59:00Z"
        )

        val partition = HomeTasksPartition.from(
            listOf(
                runningNew,
                actionOld,
                bgTaskIdle,
                activeSwarm,
                activeSubagents,
                unreadCompletedNew,
                unreadCompletedError,
                readCompleted,
                subagentSession,
                sideQuestion,
                archivedUnread,
                localDraft
            )
        )

        // Strictly ordered by user submit time (falling back to createdTime / lastModifiedTime) descending
        assertEquals(
            listOf("running-1", "bg-task-1", "swarm-1", "subagents-parent", "action-1"),
            partition.inProgress.map { it.id }
        )
        // Completed strictly holds ONLY unread non-in-progress items (excludes read, subagent, sideQuestion, archived, draft)
        assertEquals(
            listOf("done-unread-new", "error-unread"),
            partition.completedUnread.map { it.id }
        )
        assertEquals(7, partition.totalCount)
        assertFalse(partition.isEmpty)

        // Marking a completed task read immediately removes it from completedUnread
        val afterMarkedRead = HomeTasksPartition.from(
            listOf(unreadCompletedNew.copy(isUnread = false), readCompleted)
        )
        assertTrue(afterMarkedRead.inProgress.isEmpty())
        assertTrue(afterMarkedRead.completedUnread.isEmpty())
        assertTrue(afterMarkedRead.isEmpty)
    }

    @Test
    fun testInProgressSortedByLastUserInputTimeDescendingWithFallbacksAndTieBreakers() {
        // Older modified time, but NEWEST user submission -> must sort first!
        val newestSubmit = ConversationItem(
            id = "task-newest-submit",
            title = "Newest user submit",
            status = ConversationStatus.RUNNING,
            lastUserInputTime = "2026-12-03T12:00:00Z",
            createdTime = "2026-12-03T09:00:00Z",
            lastModifiedTime = "2026-12-03T12:00:05Z"
        )
        // Newer modified time (agent streaming output), but OLDER user submission -> must sort behind newestSubmit!
        val olderSubmitActiveStream = ConversationItem(
            id = "task-older-submit",
            title = "Older user submit with fresh agent output",
            status = ConversationStatus.ACTION, // ACTION no longer jumps ahead of newer user submissions
            lastUserInputTime = "2026-12-03T11:00:00Z",
            createdTime = "2026-12-03T08:00:00Z",
            lastModifiedTime = "2026-12-03T12:30:00Z"
        )
        // Missing lastUserInputTime -> falls back to createdTime (11:30 > 11:00)
        val fallbackCreated = ConversationItem(
            id = "task-fallback-created",
            title = "Fallback to createdTime",
            status = ConversationStatus.RUNNING,
            createdTime = "2026-12-03T11:30:00Z",
            lastModifiedTime = "2026-12-03T11:31:00Z"
        )
        // Tie on lastUserInputTime (10:30), tie-break by lastModifiedTime descending
        val tieEarlierMod = ConversationItem(
            id = "tie-a",
            title = "Tie earlier mod",
            status = ConversationStatus.RUNNING,
            lastUserInputTime = "2026-12-03T10:30:00Z",
            lastModifiedTime = "2026-12-03T10:31:00Z"
        )
        val tieLaterMod = ConversationItem(
            id = "tie-z",
            title = "Tie later mod",
            status = ConversationStatus.RUNNING,
            lastUserInputTime = "2026-12-03T10:30:00Z",
            lastModifiedTime = "2026-12-03T10:35:00Z"
        )
        // Full timestamp tie -> stable ascending id order
        val tieSameB = ConversationItem(
            id = "tie-id-b",
            title = "Tie ID B",
            status = ConversationStatus.RUNNING,
            lastUserInputTime = "2026-12-03T10:00:00Z",
            lastModifiedTime = "2026-12-03T10:00:00Z"
        )
        val tieSameA = ConversationItem(
            id = "tie-id-a",
            title = "Tie ID A",
            status = ConversationStatus.RUNNING,
            lastUserInputTime = "2026-12-03T10:00:00Z",
            lastModifiedTime = "2026-12-03T10:00:00Z"
        )

        val partition = HomeTasksPartition.from(
            listOf(
                tieSameB,
                olderSubmitActiveStream,
                tieEarlierMod,
                fallbackCreated,
                tieSameA,
                newestSubmit,
                tieLaterMod
            )
        )

        assertEquals(
            listOf(
                "task-newest-submit",
                "task-fallback-created",
                "task-older-submit",
                "tie-z",
                "tie-a",
                "tie-id-a",
                "tie-id-b"
            ),
            partition.inProgress.map { it.id }
        )
    }

    @Test
    fun testCompletedSortedByCompletedTimeDescendingImmuneToMetadataEdits() {
        // Finished later (11:50), unmodified afterward
        val completedNewer = ConversationItem(
            id = "done-newer",
            title = "Completed at 11:50",
            status = ConversationStatus.IDLE,
            completedTime = "2026-12-03T11:50:00Z",
            lastModifiedTime = "2026-12-03T11:50:00Z",
            isUnread = true
        )
        // Finished earlier (11:10), but renamed/moved at 12:30 -> completedTime keeps it behind done-newer!
        val completedOlderRenamed = ConversationItem(
            id = "done-older-renamed",
            title = "Completed at 11:10 then renamed at 12:30",
            status = ConversationStatus.IDLE,
            completedTime = "2026-12-03T11:10:00Z",
            lastModifiedTime = "2026-12-03T12:30:00Z",
            isUnread = true
        )
        // Legacy gateway item without completedTime -> falls back to lastModifiedTime (11:30)
        val legacyFallbackMod = ConversationItem(
            id = "done-legacy-mod",
            title = "Legacy no completedTime",
            status = ConversationStatus.IDLE,
            lastModifiedTime = "2026-12-03T11:30:00Z",
            isUnread = true
        )
        // Fallback chain: no completedTime, no lastModifiedTime -> lastUserInputTime (11:20)
        val fallbackInput = ConversationItem(
            id = "done-fallback-input",
            title = "Fallback to lastUserInputTime",
            status = ConversationStatus.IDLE,
            lastUserInputTime = "2026-12-03T11:20:00Z",
            createdTime = "2026-12-03T09:00:00Z",
            isUnread = true
        )
        // Fallback chain: only createdTime (11:05)
        val fallbackCreated = ConversationItem(
            id = "done-fallback-created",
            title = "Fallback to createdTime",
            status = ConversationStatus.IDLE,
            createdTime = "2026-12-03T11:05:00Z",
            isUnread = true
        )

        val partition = HomeTasksPartition.from(
            listOf(
                fallbackCreated,
                completedOlderRenamed,
                fallbackInput,
                completedNewer,
                legacyFallbackMod
            )
        )

        assertEquals(
            listOf(
                "done-newer",
                "done-legacy-mod",
                "done-fallback-input",
                "done-older-renamed",
                "done-fallback-created"
            ),
            partition.completed.map { it.id }
        )
    }

    @Test
    fun testTrajectorySummaryPreservesLastUserInputTimeAndCompletedTime() {
        val summary = TrajectorySummary(
            summary = "Build Android release",
            status = "CASCADE_RUN_STATUS_IDLE",
            lastModifiedTime = "2026-12-03T12:10:00Z",
            createdTime = "2026-12-03T10:00:00Z",
            lastUserInputTime = "2026-12-03T11:40:00Z",
            completedTime = "2026-12-03T11:55:00Z"
        )
        val item = ConversationItem.fromSummary(id = "cid-timing", summary = summary)
        assertEquals("2026-12-03T11:40:00Z", item.lastUserInputTime)
        assertEquals("2026-12-03T11:55:00Z", item.completedTime)
        assertEquals(ConversationItem.parseIsoDate("2026-12-03T11:40:00Z"), item.lastUserInputEpochMs)
        assertEquals(ConversationItem.parseIsoDate("2026-12-03T11:55:00Z"), item.completedEpochMs)
        assertEquals(ConversationItem.parseIsoDate("2026-12-03T10:00:00Z"), item.createdEpochMs)
    }

    @Test
    fun testProjectTreeGroupRunningDetectionCoversCollapsedAndBeyondPreviewTruncation() {
        val alphaProject = ProjectItem(
            rawId = "proj-alpha",
            name = "AlphaRepo",
            alias = null,
            uri = "file:///code/AlphaRepo",
            path = "/code/AlphaRepo",
            isWorkspace = true
        )
        val betaProject = ProjectItem(
            rawId = "proj-beta",
            name = "BetaRepo",
            alias = null,
            uri = "file:///code/BetaRepo",
            path = "/code/BetaRepo",
            isWorkspace = true
        )

        // AlphaRepo has 4 conversations; top 3 (default expanded preview) are IDLE, 4th (oldest) is RUNNING!
        val alphaIdle1 = ConversationItem(
            id = "a-1",
            title = "Idle 1",
            status = ConversationStatus.IDLE,
            workspaceName = "AlphaRepo",
            projectId = "proj-alpha",
            lastModifiedTime = "2026-12-03T12:00:00Z"
        )
        val alphaIdle2 = ConversationItem(
            id = "a-2",
            title = "Idle 2",
            status = ConversationStatus.IDLE,
            workspaceName = "AlphaRepo",
            projectId = "proj-alpha",
            lastModifiedTime = "2026-12-03T11:50:00Z"
        )
        val alphaIdle3 = ConversationItem(
            id = "a-3",
            title = "Idle 3",
            status = ConversationStatus.IDLE,
            workspaceName = "AlphaRepo",
            projectId = "proj-alpha",
            lastModifiedTime = "2026-12-03T11:40:00Z"
        )
        val alphaRunning4th = ConversationItem(
            id = "a-4-running",
            title = "Running beyond preview 3",
            status = ConversationStatus.RUNNING,
            workspaceName = "AlphaRepo",
            projectId = "proj-alpha",
            lastModifiedTime = "2026-12-03T10:00:00Z"
        )
        // BetaRepo has only IDLE and ERROR (with stale hasRunningTasks=true) -> must NOT mark project running
        val betaError = ConversationItem(
            id = "b-1-err",
            title = "Failed task",
            status = ConversationStatus.ERROR,
            hasRunningTasks = true,
            workspaceName = "BetaRepo",
            projectId = "proj-beta",
            lastModifiedTime = "2026-12-03T12:05:00Z"
        )

        val groups = buildProjectTreeGroups(
            conversations = listOf(alphaIdle1, alphaIdle2, alphaIdle3, alphaRunning4th, betaError),
            projects = listOf(alphaProject, betaProject)
        )
        val alphaGroup = groups.first { it.title == "AlphaRepo" }
        val betaGroup = groups.first { it.title == "BetaRepo" }

        // Even though the 3 preview items are all IDLE (and even if collapsed in UI), hasRunningTasks is true!
        assertEquals(listOf("a-1", "a-2", "a-3"), alphaGroup.conversations.take(3).map { it.id })
        assertTrue(alphaGroup.hasRunningTasks)
        assertFalse(betaGroup.hasRunningTasks)
    }

    @Test
    fun testNewLocalizationEntriesAcrossLanguages() {
        try {
            L10n.setLanguagePreference("en")
            assertEquals("Welcome to AnGe-Gravity", "欢迎使用 AnGe-Gravity".loc)
            assertEquals("No in-progress or unread completed tasks", "当前没有进行中或未查看的已完成任务".loc)
            assertEquals("View Projects", "查看项目".loc)
            assertEquals("Expand actions", "展开操作栏".loc)
            assertEquals("Collapse actions", "收起操作栏".loc)

            L10n.setLanguagePreference("ja")
            assertEquals("AnGe-Gravity へようこそ", "欢迎使用 AnGe-Gravity".loc)
            assertEquals("進行中または未確認の完了タスクはありません", "当前没有进行中或未查看的已完成任务".loc)
            assertEquals("プロジェクトを見る", "查看项目".loc)

            L10n.setLanguagePreference("zh-Hant")
            assertEquals("歡迎使用 AnGe-Gravity", "欢迎使用 AnGe-Gravity".loc)
            assertEquals("目前沒有進行中或未檢視的已完成任務", "当前没有进行中或未查看的已完成任务".loc)
            assertEquals("檢視專案", "查看项目".loc)
        } finally {
            L10n.setLanguagePreference("system")
        }
    }
}
