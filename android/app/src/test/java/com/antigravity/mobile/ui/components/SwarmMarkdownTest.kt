package com.antigravity.mobile.ui.components

import com.antigravity.mobile.data.model.SwarmBoardMessage
import com.antigravity.mobile.data.model.SwarmBrief
import com.antigravity.mobile.data.model.SwarmMemberInfo
import com.antigravity.mobile.data.model.SwarmSnapshot
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SwarmMarkdownTest {

    @Test
    fun parsesBoardMessageHeadingInlineCodeAndNestedBullets() {
        val boardMsg = """
            用户本地试用后反馈了 3 项高价值移动端交互与体验优化（同时配合`seed-curator`将课程扩充至 8 阶段 128 单元），请在`src/**/*`内完成以下升级（严禁触碰`server/`、`data/`、`shared/`，不要`git commit`）：

            ### 1. 根治手账及全站搜索栏图标遮挡文字（Bug 修复）
            - 根因：`src/styles/index.css`中的`.washi-input`（以及`.washi-card`）未包裹在`@layer components { ... }`中，在 Tailwind v4 下覆盖了`pl-10`工具类，导致`<Search>`图标直接压在输入文字和占位符上！
            - 修复：
              - 将`src/styles/index.css`中上述组件类统一移入`@layer components { ... }`；
              - 检查`NotebookPage.tsx`及全站所有带`<Search>`的输入框：为`<Search>`加`pointer-events-none`。
        """.trimIndent()

        val blocks = MarkdownParser.parse(boardMsg)
        assertEquals(3, blocks.size)
        assertTrue(blocks[0] is MarkdownBlock.Paragraph)

        val heading = blocks[1] as MarkdownBlock.Heading
        assertEquals(3, heading.level)
        assertEquals("1. 根治手账及全站搜索栏图标遮挡文字（Bug 修复）", heading.text)

        val list = blocks[2] as MarkdownBlock.BulletList
        assertEquals(4, list.items.size)
        assertEquals(listOf(0, 0, 1, 1), list.indents)
        assertTrue(list.items[0].contains("`<Search>`"))

        val plain = MarkdownPlainText.convert(boardMsg)
        assertFalse(plain.contains("### "))
        assertTrue(plain.contains("• 修复：\n  • 将"))
        assertTrue(plain.contains("<Search>"))
    }

    @Test
    fun collapsedPreviewPreservesShortTextAndClosesOpenCodeFence() {
        assertFalse(needsSwarmBoardClamp("短消息 `ok`"))
        assertTrue(needsSwarmBoardClamp("```kotlin\nval x = 1\n```"))

        val longWithFence = (1..20).joinToString("\n") { i ->
            when (i) {
                1 -> "### 标题"
                2 -> "```ts"
                else -> "const line$i = $i;"
            }
        } + "\n```"

        val preview = buildSwarmCollapsedMarkdownPreview(longWithFence, maxLines = 6, maxChars = 400)
        val fenceCount = preview.lines().count { it.trim().startsWith("```") }
        assertEquals(2, fenceCount)
        assertTrue(preview.trimEnd().endsWith("```"))
    }

    @Test
    fun parsesSwarmSidecarLinkIntoDedicatedCardAndSkipsInlineCode() {
        val md = """
            已完成移动端对话流与标签栏的视觉收敛，并将构建版本更新至 `v119`。

            [Open the Swarm UI](sidecar://swarm/swarm_board)

            代码示例：`sidecar://swarm/swarm_board` 不会被转换为卡片。
        """.trimIndent()

        val blocks = MarkdownParser.parse(md)
        assertEquals(3, blocks.size)
        assertTrue(blocks[0] is MarkdownBlock.Paragraph)
        assertTrue(blocks[1] is MarkdownBlock.SwarmLinkCard)
        val card = blocks[1] as MarkdownBlock.SwarmLinkCard
        assertEquals("Open the Swarm UI", card.title)
        assertEquals("sidecar://swarm/swarm_board", card.uri)
        assertTrue(blocks[2] is MarkdownBlock.Paragraph)

        val plain = MarkdownPlainText.convert(md)
        assertTrue(plain.contains("Open the Swarm UI"))
    }

    @Test
    fun parsesBoldAndInlineSwarmSidecarLinkInsideParagraph() {
        val md = "蜂群已启动：**[Open the Swarm UI](sidecar://swarm/swarm_board?conversationId=abc)** 查看进度"
        val blocks = MarkdownParser.parse(md)
        assertEquals(3, blocks.size)
        assertTrue(blocks[0] is MarkdownBlock.Paragraph)
        val card = blocks[1] as MarkdownBlock.SwarmLinkCard
        assertEquals("Open the Swarm UI", card.title)
        assertEquals("sidecar://swarm/swarm_board?conversationId=abc", card.uri)
        assertTrue(blocks[2] is MarkdownBlock.Paragraph)
    }

    @Test
    fun resolvesSwarmEntryPillAcrossStatesAndLocales() {
        val prev = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("zh")
            val running = resolveSwarmEntryPill(
                SwarmBrief(active = true, workingCount = 4, totalMembers = 6)
            )
            assertTrue(running.isWorking)
            assertEquals("进行中 · 4/6", running.label)

            val attention = resolveSwarmEntryPill(
                SwarmBrief(active = true, workingCount = 2, totalMembers = 4, attentionCount = 1)
            )
            assertTrue(attention.isAttention)
            assertEquals("待处理 · 1", attention.label)

            val done = resolveSwarmEntryPill(
                SwarmBrief(active = true, workingCount = 0, totalMembers = 4, phase = "done")
            )
            assertTrue(done.isCompleted)
            assertEquals("已完成 · 4/4", done.label)

            L10n.setLanguagePreference("en")
            assertEquals("Overview", "综述".loc)
            assertEquals("Board", "消息板".loc)
            assertEquals("Graph", "协作图".loc)
            assertEquals("Workstreams", "工作流推进".loc)
            assertEquals("Nudge", "唤醒".loc)
            assertEquals("Collaboration Topology", "协作关系拓扑".loc)
            assertEquals("Active · 4/6", "进行中 · %1\$d/%2\$d".loc(4, 6))

            L10n.setLanguagePreference("ja")
            assertEquals("概要", "综述".loc)
            assertEquals("ボード", "消息板".loc)
            assertEquals("グラフ", "协作图".loc)
            assertEquals("起動", "唤醒".loc)

            L10n.setLanguagePreference("zh-Hant")
            assertEquals("綜述", "综述".loc)
            assertEquals("訊息板", "消息板".loc)
            assertEquals("協作圖", "协作图".loc)
            assertEquals("喚醒", "唤醒".loc)
        } finally {
            L10n.setLanguagePreference(prev)
        }
    }

    @Test
    fun buildsSwarmTopologyGraphWithCoordinatorHubAndSortedEdges() {
        val snap = SwarmSnapshot(
            cascadeId = "c1",
            coordinatorId = "c1",
            members = listOf(
                SwarmMemberInfo(name = "coordinator", role = "coordinator", status = "working", conversationId = "c1"),
                SwarmMemberInfo(name = "web-home", role = "worker", status = "working", conversationId = "c2"),
                SwarmMemberInfo(name = "ios-home", role = "worker", status = "waiting", conversationId = "c3"),
                SwarmMemberInfo(name = "monitor", role = "monitor", roleWorker = true, status = "waiting")
            ),
            messages = listOf(
                SwarmBoardMessage(seq = 1, agent = "coordinator", text = "@web-home start", mentions = listOf("web-home")),
                SwarmBoardMessage(seq = 2, agent = "coordinator", text = "@web-home refine", mentions = listOf("web-home")),
                SwarmBoardMessage(seq = 3, agent = "coordinator", text = "@ios-home start", mentions = listOf("ios-home")),
                SwarmBoardMessage(seq = 4, agent = "web-home", text = "@ios-home sync tokens", mentions = listOf("ios-home")),
                SwarmBoardMessage(seq = 5, agent = "monitor", text = "@coordinator [stall]", mentions = listOf("coordinator"))
            )
        )

        val graph = buildSwarmTopologyGraph(snap)
        assertEquals(3, graph.nodes.size)
        assertTrue(graph.nodes.first().isCoordinator)
        assertFalse(graph.nodes.any { it.name == "monitor" })
        assertEquals(4, graph.totalInteractions)
        assertEquals("coordinator", graph.directedEdges.first().from)
        assertEquals("web-home", graph.directedEdges.first().to)
        assertEquals(2, graph.directedEdges.first().count)
    }
}
