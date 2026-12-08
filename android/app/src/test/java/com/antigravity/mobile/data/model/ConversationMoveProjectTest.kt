package com.antigravity.mobile.data.model

import com.antigravity.mobile.data.service.JsonConfig
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ConversationMoveProjectTest {

    @Test
    fun fromSummary_extractsProjectIdAndWorkspaceUri() {
        val summary = TrajectorySummary(
            summary = "UI布局和标签优化",
            status = "CASCADE_RUN_STATUS_IDLE",
            workspaceName = "MultiGravity",
            trajectoryMetadata = TrajectoryMetadata(
                projectId = "proj-mg-001",
                workspaceUris = listOf("file:///Users/demo/Code/MultiGravity")
            )
        )
        val item = ConversationItem.fromSummary("conv-1", summary)
        assertEquals("proj-mg-001", item.projectId)
        assertEquals("file:///Users/demo/Code/MultiGravity", item.workspaceUri)
        assertEquals("MultiGravity", item.workspaceName)
        assertFalse(item.isPureChat)
    }

    @Test
    fun fromSummary_outsideOfProjectTreatsConversationAsPureChat() {
        val summary = TrajectorySummary(
            summary = "Standalone chat",
            status = "CASCADE_RUN_STATUS_IDLE",
            workspaceName = "OldWorkspace",
            trajectoryMetadata = TrajectoryMetadata(
                projectId = ConversationItem.OUTSIDE_OF_PROJECT_ID,
                workspaceUris = listOf("file:///Users/demo/Code/OldWorkspace")
            )
        )
        val item = ConversationItem.fromSummary("conv-out", summary)
        assertEquals(ConversationItem.OUTSIDE_OF_PROJECT_ID, item.projectId)
        assertEquals("Chat", item.workspaceName)
        assertNull(item.workspaceUri)
        assertTrue(item.isPureChat)
    }

    @Test
    fun matcher_matchesByProjectIdUriAndDisplayName() {
        val projectA = ProjectItem(
            rawId = "proj-a",
            name = "MultiGravity",
            alias = "主工程",
            uri = "file:///Users/demo/Code/MultiGravity/",
            path = "/Users/demo/Code/MultiGravity"
        )
        val projectB = ProjectItem(
            rawId = "proj-b",
            name = "Open-Box",
            uri = "file:///Users/demo/Code/Open-Box",
            path = "/Users/demo/Code/Open-Box"
        )

        val byId = ConversationItem(
            id = "c1",
            title = "By ID",
            workspaceName = "DifferentLabel",
            projectId = "proj-a"
        )
        assertTrue(ConversationProjectMatcher.isInProject(byId, projectA))
        assertFalse(ConversationProjectMatcher.isInProject(byId, projectB))

        val byUri = ConversationItem(
            id = "c2",
            title = "By URI",
            workspaceName = "MultiGravity",
            workspaceUri = "file:///users/demo/code/multigravity"
        )
        assertTrue(ConversationProjectMatcher.isInProject(byUri, projectA))
        assertFalse(ConversationProjectMatcher.isInProject(byUri, projectB))

        val byAlias = ConversationItem(
            id = "c3",
            title = "By Alias",
            workspaceName = "主工程"
        )
        assertTrue(ConversationProjectMatcher.isInProject(byAlias, projectA))
        assertFalse(ConversationProjectMatcher.isInProject(byAlias, projectB))

        val pureChat = ConversationItem(
            id = "c4",
            title = "Pure",
            workspaceName = "Chat",
            projectId = ConversationItem.OUTSIDE_OF_PROJECT_ID
        )
        assertFalse(ConversationProjectMatcher.isInProject(pureChat, projectA))
        assertTrue(ConversationProjectMatcher.isInProject(pureChat, ProjectItem.PURE_CHAT))
    }

    @Test
    fun moveConversationProjectResponse_parsesGatewayPayload() {
        val raw = """
            {
              "ok": true,
              "cascadeId": "abc-123",
              "projectId": "proj-mg",
              "workspaceUri": "file:///Users/demo/Code/MultiGravity",
              "workspaceName": "MultiGravity",
              "upstreamSynced": true
            }
        """.trimIndent()
        val parsed = JsonConfig.instance.decodeFromString<MoveConversationProjectResponse>(raw)
        assertTrue(parsed.ok)
        assertEquals("abc-123", parsed.cascadeId)
        assertEquals("proj-mg", parsed.projectId)
        assertEquals("MultiGravity", parsed.workspaceName)
        assertTrue(parsed.upstreamSynced)
    }

    @Test
    fun compactHomeAndMoveProjectL10n_allLocalesCovered() {
        try {
            L10n.setLanguagePreference("en")
            assertEquals("Automations", "自动化".loc)
            assertEquals("Skills", "扩展与技能".loc)
            assertEquals("Settings", "系统设置".loc)
            assertEquals("Auto", "自动".loc)
            assertEquals("Sort & Filter", "排序与筛选".loc)
            assertEquals("New or Open Workspace…", "新建或打开项目工作区…".loc)
            assertEquals("Add or Open Project", "添加或打开项目".loc)
            assertEquals("Move to Project", "移动到项目".loc)
            assertEquals("Remove from Project (All Chats)", "移出项目（所有会话）".loc)
            assertEquals("Moved to \"MultiGravity\"", "已移动到「%s」".loc("MultiGravity"))
            assertEquals("Removed from project", "已移出项目".loc)
            assertEquals("1 bg task", "1 个后台任务".loc)
            assertEquals("3 bg tasks", "3 个后台任务".loc)

            L10n.setLanguagePreference("ja")
            assertEquals("自動化", "自动化".loc)
            assertEquals("拡張・スキル", "扩展与技能".loc)
            assertEquals("システム設定", "系统设置".loc)
            assertEquals("プロジェクトへ移動", "移动到项目".loc)
            assertEquals("プロジェクトから外す（すべての会話）", "移出项目（所有会话）".loc)
            assertEquals("実行中 2 件", "2 个后台任务".loc)

            L10n.setLanguagePreference("zh-Hant")
            assertEquals("自動化", "自动化".loc)
            assertEquals("擴充與技能", "扩展与技能".loc)
            assertEquals("系統設定", "系统设置".loc)
            assertEquals("移動到專案", "移动到项目".loc)
            assertEquals("移出專案（所有對話）", "移出项目（所有会话）".loc)
            assertEquals("2 個背景任務", "2 个后台任务".loc)
        } finally {
            L10n.setLanguagePreference("system")
        }
    }
}
