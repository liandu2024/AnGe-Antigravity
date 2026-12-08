package com.antigravity.mobile.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.SwarmBoardMessage
import com.antigravity.mobile.data.model.SwarmSnapshot
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.theme.OnyxType
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlin.math.PI
import kotlin.math.ceil
import kotlin.math.cos
import kotlin.math.roundToInt
import kotlin.math.sin
import kotlin.math.sqrt

private enum class SwarmGraphSubMode { HIVE, MENTIONS }

enum class SwarmTopologyNodeStatus {
    WORKING, DONE, ERROR, WAITING
}

data class SwarmTopologyNode(
    val name: String,
    val displayName: String,
    val isCoordinator: Boolean,
    val status: SwarmTopologyNodeStatus,
    val conversationId: String,
    val interactionCount: Int
)

data class SwarmTopologyEdge(
    val from: String,
    val to: String,
    val count: Int
)

data class SwarmTopologyGraph(
    val nodes: List<SwarmTopologyNode>,
    val directedEdges: List<SwarmTopologyEdge>,
    val undirectedEdges: List<SwarmTopologyEdge>,
    val totalInteractions: Int
)

internal fun abbreviateSwarmNodeName(name: String, maxChars: Int = 14): String {
    val clean = name.trim()
    if (clean.length <= maxChars) return clean
    return clean.take(maxChars - 1) + "…"
}

/**
 * Pure builder computing hub-and-spoke collaboration nodes, directed edges,
 * and merged undirected line weights from a [SwarmSnapshot].
 */
internal fun buildSwarmTopologyGraph(snap: SwarmSnapshot): SwarmTopologyGraph {
    val leadMember = snap.members.firstOrNull {
        it.role.equals("coordinator", ignoreCase = true) || it.name.equals("coordinator", ignoreCase = true)
    }
    val leadName = leadMember?.name?.ifBlank { "coordinator" } ?: "coordinator"
    fun norm(raw: String): String =
        if (raw.equals(leadName, ignoreCase = true) || raw.equals("coordinator", ignoreCase = true)) {
            "coordinator"
        } else {
            raw.trim()
        }

    val memberByNorm = LinkedHashMap<String, com.antigravity.mobile.data.model.SwarmMemberInfo>()
    snap.members.forEach { m ->
        if (m.roleWorker || isRoleWorker(m.name, m.role)) return@forEach
        val key = norm(m.name)
        if (key.isNotEmpty() && !memberByNorm.containsKey(key)) {
            memberByNorm[key] = m
        }
    }

    val teamMessages = snap.messages.filter { m ->
        if (m.text.startsWith("[channel]")) return@filter false
        val info = snap.members.firstOrNull { it.name.equals(m.agent, ignoreCase = true) }
        if (info != null) !info.roleWorker && !isRoleWorker(info.name, info.role)
        else !isRoleWorker(m.agent, "")
    }

    val directedMap = LinkedHashMap<Pair<String, String>, Int>()
    val allParticipants = linkedSetOf("coordinator")
    allParticipants.addAll(memberByNorm.keys)

    teamMessages.forEach { msg ->
        val sender = norm(msg.agent)
        if (sender.isBlank()) return@forEach
        allParticipants.add(sender)
        val targets = extractTargets(msg)
            .filter { !it.equals("all", ignoreCase = true) && !isRoleWorker(it, "") }
            .map(::norm)
            .filter { it.isNotEmpty() && it != sender }
            .distinct()
        targets.forEach { target ->
            allParticipants.add(target)
            val pair = sender to target
            directedMap[pair] = (directedMap[pair] ?: 0) + 1
        }
    }

    // Fallback: if all traffic used @all broadcasts with zero direct mentions, map @all to active workers
    if (directedMap.isEmpty()) {
        val workers = allParticipants.filter { it != "coordinator" }
        teamMessages.forEach { msg ->
            val sender = norm(msg.agent)
            if (sender.isNotBlank() && msg.mentions.any { it.equals("all", ignoreCase = true) }) {
                workers.filter { it != sender }.forEach { target ->
                    val pair = sender to target
                    directedMap[pair] = (directedMap[pair] ?: 0) + 1
                }
            }
        }
    }

    val directedEdges = directedMap.entries
        .map { (pair, count) -> SwarmTopologyEdge(pair.first, pair.second, count) }
        .sortedWith(compareByDescending<SwarmTopologyEdge> { it.count }.thenBy { it.from }.thenBy { it.to })

    val undirectedMap = LinkedHashMap<Pair<String, String>, Int>()
    directedEdges.forEach { edge ->
        val key = if (edge.from <= edge.to) edge.from to edge.to else edge.to to edge.from
        undirectedMap[key] = (undirectedMap[key] ?: 0) + edge.count
    }
    val undirectedEdges = undirectedMap.entries
        .map { (pair, count) -> SwarmTopologyEdge(pair.first, pair.second, count) }
        .sortedByDescending { it.count }

    val interactionCounts = mutableMapOf<String, Int>()
    directedEdges.forEach { e ->
        interactionCounts[e.from] = (interactionCounts[e.from] ?: 0) + e.count
        interactionCounts[e.to] = (interactionCounts[e.to] ?: 0) + e.count
    }

    val doneTagRegex = Regex("""^(?:@[A-Za-z0-9_\-]+[\s,:–—\-]*)*(?:\*\*|\*|`|_)?\[done\]""", RegexOption.IGNORE_CASE)

    fun resolveNodeStatus(key: String): SwarmTopologyNodeStatus {
        val m = memberByNorm[key]
        val st = m?.status?.lowercase().orEmpty()
        if (m != null && !m.killed) {
            if (st == "working") return SwarmTopologyNodeStatus.WORKING
            if (st == "error" || st == "stuck") return SwarmTopologyNodeStatus.ERROR
        }
        val lastPost = teamMessages.lastOrNull { norm(it.agent) == key }
        if (m?.killed == true || (lastPost != null && doneTagRegex.containsMatchIn(lastPost.text.trim()))) {
            return SwarmTopologyNodeStatus.DONE
        }
        return SwarmTopologyNodeStatus.WAITING
    }

    val orderedNames = buildList {
        add("coordinator")
        val others = allParticipants.filter { it != "coordinator" }.sortedWith(
            compareByDescending<String> { interactionCounts[it] ?: 0 }
                .thenBy { memberByNorm[it]?.killed == true }
                .thenBy { it }
        )
        addAll(others)
    }

    val nodes = orderedNames.map { key ->
        val info = memberByNorm[key]
        SwarmTopologyNode(
            name = key,
            displayName = if (key == "coordinator") "coordinator" else abbreviateSwarmNodeName(key),
            isCoordinator = key == "coordinator",
            status = resolveNodeStatus(key),
            conversationId = info?.conversationId ?: if (key == "coordinator") snap.coordinatorId else "",
            interactionCount = interactionCounts[key] ?: 0
        )
    }

    return SwarmTopologyGraph(
        nodes = nodes,
        directedEdges = directedEdges,
        undirectedEdges = undirectedEdges,
        totalInteractions = directedEdges.sumOf { it.count }
    )
}

/**
 * Antigravity Onyx collaboration graph tab with segmented switcher:
 * 1. Honeycomb Hive map (default, parity with desktop swarm_board/hive.js)
 * 2. Full Mentions topology graph + directed interaction breakdown
 */
@Composable
fun SwarmGraphTab(
    snap: SwarmSnapshot,
    onSelectConversation: (conversationId: String, title: String) -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val isDark = colors.isDark
    val haptic = rememberHaptic()
    val synth = remember(snap) { SwarmHiveEngine.synthesize(snap) }
    val hive = remember(snap, synth) { SwarmHiveEngine.buildHiveMap(snap, synth, null) }
    val fullGraph = remember(snap) { buildSwarmTopologyGraph(snap) }
    var subMode by remember(snap.cascadeId) { mutableStateOf(SwarmGraphSubMode.HIVE) }
    var selectedHiveCellId by remember(snap.cascadeId) { mutableStateOf<String?>(null) }
    var selectedNodeName by remember(snap.cascadeId) { mutableStateOf<String?>(null) }
    var hideInactive by remember(snap.cascadeId) { mutableStateOf(false) }

    val graph = remember(fullGraph, snap.members, hideInactive) {
        if (!hideInactive) {
            fullGraph
        } else {
            val activeNames = snap.members.filter { !it.killed }.map { it.name.lowercase() }.toSet() + "coordinator"
            val filteredNodes = fullGraph.nodes.filter { it.isCoordinator || activeNames.contains(it.name.lowercase()) }
            val keep = filteredNodes.map { it.name }.toSet()
            fullGraph.copy(
                nodes = filteredNodes,
                undirectedEdges = fullGraph.undirectedEdges.filter { keep.contains(it.from) && keep.contains(it.to) }
            )
        }
    }

    val visibleEdges = remember(graph.directedEdges, selectedNodeName) {
        val sel = selectedNodeName ?: return@remember graph.directedEdges
        graph.directedEdges.filter { it.from == sel || it.to == sel }
    }

    val selectedNode = remember(graph.nodes, selectedNodeName) {
        selectedNodeName?.let { name -> graph.nodes.firstOrNull { it.name == name } }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(colors.background)
            .verticalScroll(rememberScrollState())
            .navigationBarsPadding()
            .padding(horizontal = 16.dp, vertical = 14.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        // Top Segmented Switcher: [蜂巢 | 关系图] + right meta/filter
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Row(
                modifier = Modifier
                    .clip(onyxRadius.fieldShape)
                    .background(if (isDark) Color(0xFF1A1E28) else Color(0xFFF1F2F4))
                    .border(0.7.dp, colors.border, onyxRadius.fieldShape)
                    .padding(3.dp),
                horizontalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                listOf(
                    SwarmGraphSubMode.HIVE to "蜂巢".loc,
                    SwarmGraphSubMode.MENTIONS to "关系图".loc
                ).forEach { (mode, label) ->
                    val active = subMode == mode
                    Box(
                        modifier = Modifier
                            .clip(onyxRadius.insetFieldShape(3.dp))
                            .background(if (active) colors.surface else Color.Transparent)
                            .clickable {
                                haptic.light()
                                subMode = mode
                            }
                            .padding(horizontal = 11.dp, vertical = 5.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        Text(
                            text = label,
                            fontSize = 12.sp,
                            fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium,
                            color = if (active) colors.textPrimary else colors.textMuted,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                }
            }

            if (subMode == SwarmGraphSubMode.HIVE) {
                Text(
                    text = "%d 蜂房 · %d 成员".loc(hive.cells.size + 1, hive.beeStates.size),
                    fontSize = 12.sp,
                    style = OnyxType.tabular,
                    color = colors.textMuted,
                    maxLines = 1,
                    softWrap = false
                )
            } else {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .clip(onyxRadius.fieldShape)
                            .background(if (hideInactive) colors.textPrimary else colors.surface)
                            .border(
                                0.7.dp,
                                if (hideInactive) Color.Transparent else colors.border,
                                onyxRadius.fieldShape
                            )
                            .clickable {
                                haptic.light()
                                hideInactive = !hideInactive
                                selectedNodeName = null
                            }
                            .padding(horizontal = 8.dp, vertical = 4.dp)
                    ) {
                        Text(
                            text = "仅活跃".loc,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Medium,
                            color = if (hideInactive) {
                                if (isDark) Color(0xFF0A0A0C) else Color.White
                            } else {
                                colors.textSecondary
                            },
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                    Text(
                        text = "%d 次交互".loc(graph.totalInteractions),
                        fontSize = 12.sp,
                        style = OnyxType.tabular,
                        color = colors.textMuted,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }
        }

        if (subMode == SwarmGraphSubMode.HIVE) {
            SwarmHiveHoneycombCard(
                snap = snap,
                hive = hive,
                synth = synth,
                selectedCellId = selectedHiveCellId,
                onSelectCell = { cid ->
                    haptic.light()
                    selectedHiveCellId = if (selectedHiveCellId == cid) null else cid
                },
                onSelectConversation = onSelectConversation
            )
            return@Column
        }

        // Main Onyx Topology Card
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(onyxRadius.cardShape)
                .background(colors.surface)
                .border(0.8.dp, colors.border, onyxRadius.cardShape)
                .padding(horizontal = 16.dp, vertical = 16.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp)
        ) {
            if (graph.nodes.isEmpty()) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(160.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = "暂无协作节点".loc,
                        fontSize = 13.sp,
                        color = colors.textMuted
                    )
                }
            } else {
                SwarmTopologyCanvasCard(
                    graph = graph,
                    selectedNodeName = selectedNodeName,
                    onSelectNode = { name ->
                        haptic.light()
                        selectedNodeName = if (selectedNodeName == name) null else name
                    }
                )
            }

            if (selectedNode != null) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(onyxRadius.fieldShape)
                        .background(if (isDark) Color(0xFF1F2430) else Color(0xFFF6F6F7))
                        .border(0.7.dp, colors.border, onyxRadius.fieldShape)
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = "@${selectedNode.name}",
                        fontSize = 13.sp,
                        fontFamily = FontFamily.Monospace,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f)
                    )
                    Text(
                        text = "清除筛选".loc,
                        fontSize = 12.sp,
                        color = colors.textMuted,
                        modifier = Modifier
                            .clip(onyxRadius.fieldShape)
                            .clickable { selectedNodeName = null }
                            .padding(horizontal = 6.dp, vertical = 3.dp)
                    )
                    if (selectedNode.conversationId.isNotBlank()) {
                        Row(
                            modifier = Modifier
                                .clip(onyxRadius.fieldShape)
                                .background(colors.surface)
                                .border(0.7.dp, colors.border, onyxRadius.fieldShape)
                                .clickable {
                                    haptic.light()
                                    onSelectConversation(selectedNode.conversationId, selectedNode.name)
                                }
                                .padding(horizontal = 8.dp, vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(2.dp)
                        ) {
                            Text(
                                text = "查看".loc,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.textPrimary,
                                maxLines = 1,
                                softWrap = false
                            )
                            Icon(
                                imageVector = Icons.Default.ChevronRight,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(14.dp)
                            )
                        }
                    }
                }
            }

            HorizontalDivider(thickness = 0.7.dp, color = colors.border)

            // Interaction Edges Breakdown List
            if (visibleEdges.isEmpty()) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 10.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = "暂无成员交互记录".loc,
                        fontSize = 13.sp,
                        color = colors.textMuted
                    )
                }
            } else {
                Column(
                    modifier = Modifier.fillMaxWidth(),
                    verticalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    visibleEdges.forEachIndexed { idx, edge ->
                        if (idx > 0) {
                            HorizontalDivider(
                                thickness = 0.5.dp,
                                color = colors.border.copy(alpha = 0.55f)
                            )
                        }
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(vertical = 9.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Row(
                                modifier = Modifier.weight(1f),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Text(
                                    text = edge.from,
                                    fontSize = 13.sp,
                                    fontFamily = FontFamily.Monospace,
                                    fontWeight = FontWeight.Medium,
                                    color = colors.textPrimary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false)
                                )
                                Text(
                                    text = "→",
                                    fontSize = 12.sp,
                                    color = colors.textMuted,
                                    maxLines = 1,
                                    softWrap = false
                                )
                                Text(
                                    text = edge.to,
                                    fontSize = 13.sp,
                                    fontFamily = FontFamily.Monospace,
                                    fontWeight = FontWeight.Medium,
                                    color = colors.textPrimary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false)
                                )
                            }
                            Spacer(modifier = Modifier.width(12.dp))
                            Text(
                                text = "%d 次".loc(edge.count),
                                fontSize = 13.sp,
                                style = OnyxType.tabular,
                                color = colors.textMuted,
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }
                }
            }
        }
    }
}

private fun buildHexagonPath(cx: Float, cy: Float, radius: Float, startDeg: Float = 0f): Path {
    val path = Path()
    for (k in 0 until 6) {
        val rad = ((startDeg + k * 60f) * PI / 180.0).toFloat()
        val x = cx + radius * cos(rad)
        val y = cy + radius * sin(rad)
        if (k == 0) path.moveTo(x, y) else path.lineTo(x, y)
    }
    path.close()
    return path
}

private fun buildTrimmedHexProgressPath(cx: Float, cy: Float, radius: Float, fraction: Float): Path {
    val f = fraction.coerceIn(0f, 1f)
    val pts = Array(7) { k ->
        val rad = ((-120f + (k % 6) * 60f) * PI / 180.0).toFloat()
        Offset(cx + radius * cos(rad), cy + radius * sin(rad))
    }
    val totalSegs = 6f * f
    val fullSegs = totalSegs.toInt().coerceIn(0, 6)
    val rem = (totalSegs - fullSegs).coerceIn(0f, 1f)
    val path = Path()
    path.moveTo(pts[0].x, pts[0].y)
    for (i in 0 until fullSegs) {
        path.lineTo(pts[i + 1].x, pts[i + 1].y)
    }
    if (fullSegs < 6 && rem > 0.001f) {
        val p0 = pts[fullSegs]
        val p1 = pts[fullSegs + 1]
        path.lineTo(p0.x + (p1.x - p0.x) * rem, p0.y + (p1.y - p0.y) * rem)
    }
    return path
}

private fun hivePoseForState(state: SwarmHiveBeeState): SwarmBeePose = when (state) {
    SwarmHiveBeeState.WORKING -> SwarmBeePose.WORKING
    SwarmHiveBeeState.IDLE -> SwarmBeePose.ASLEEP
    else -> SwarmBeePose.LANDED
}

@Composable
private fun SwarmHiveHoneycombCard(
    snap: SwarmSnapshot,
    hive: SwarmHiveMapModel,
    synth: SwarmSynthesizedModel,
    selectedCellId: String?,
    onSelectCell: (String) -> Unit,
    onSelectConversation: (conversationId: String, title: String) -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val isDark = colors.isDark
    val density = LocalDensity.current
    val cells = hive.cells
    val kRatio = (sqrt(3.0) / 2.0).toFloat()
    fun ux(q: Int) = 1.5f * q
    fun uy(q: Int, r: Int) = 2f * kRatio * (r + q / 2f)

    val xs = remember(cells) { listOf(0f) + cells.map { ux(it.q) } }
    val ys = remember(cells) { listOf(0f) + cells.map { uy(it.q, it.r) } }
    val minX = xs.minOrNull() ?: 0f
    val maxX = xs.maxOrNull() ?: 0f
    val minY = ys.minOrNull() ?: 0f
    val maxY = ys.maxOrNull() ?: 0f
    val spanX = maxX - minX + 2f
    val spanY = maxY - minY + 2f * kRatio

    var stageWidthPx by remember { mutableIntStateOf(0) }
    val stageWidthDp = if (stageWidthPx > 0) with(density) { stageWidthPx.toDp() } else 320.dp
    val gapDp = if (cells.size > 6) 4.dp else 7.dp
    val rDp = ((stageWidthDp - 12.dp) / spanX - gapDp / 2f).coerceIn(30.dp, 68.dp)
    val gDp = rDp + gapDp / 2f
    val stageHeightDp = (gDp * spanY + 18.dp).coerceAtLeast(210.dp)
    val isFull = rDp >= 54.dp

    val rPx = with(density) { rDp.toPx() }
    val gPx = with(density) { gDp.toPx() }
    val stageW = if (stageWidthPx > 0) stageWidthPx.toFloat() else with(density) { 320.dp.toPx() }
    val ox = stageW / 2f - ((maxX + minX) / 2f) * gPx
    val oy = with(density) { 9.dp.toPx() } + kRatio * rPx - minY * gPx

    val beePosMap = remember(cells, ox, oy, rPx, gPx, isFull) {
        val map = LinkedHashMap<String, Offset>()
        map["coordinator"] = Offset(ox, if (isFull) oy - rPx * 0.14f else oy - rPx * 0.12f)
        val spacing = with(density) { (if (isFull) 25.dp else 21.dp).toPx() }
        cells.forEach { c ->
            val cx = ox + ux(c.q) * gPx
            val cy = oy + uy(c.q, c.r) * gPx
            val maxVis = if (isFull) 4 else 3
            val shown = if (c.bees.size > maxVis) c.bees.take((maxVis - 1).coerceAtLeast(1)) else c.bees
            val overflow = c.bees.size > shown.size
            val totalSlots = shown.size + (if (overflow) 1 else 0)
            val by = cy + rPx * 0.24f
            shown.forEachIndexed { idx, name ->
                val bx = cx + (idx - (totalSlots - 1) / 2f) * spacing
                map[name] = Offset(bx, by)
            }
            c.bees.drop(shown.size).forEach { hidden ->
                map[hidden] = Offset(cx, by)
            }
        }
        map
    }

    val selectedCell: SwarmHiveCell? = remember(selectedCellId, cells, hive) {
        if (selectedCellId == "_coordinator") {
            SwarmHiveCell(
                id = "_coordinator",
                title = "协调员".loc,
                goal = "统筹蜂群目标、分配任务与汇总进度".loc,
                bees = listOf("coordinator"),
                done = hive.allDone,
                total = hive.allTotal,
                countOnly = null,
                q = 0,
                r = 0
            )
        } else {
            cells.firstOrNull { it.id == selectedCellId }
        }
    }

    val hubFill = if (isDark) Color(0x18FFFFFF) else Color(0x0D000000)
    val defaultCellFill = if (isDark) Color(0xFF1D222F) else Color(0xFFF5F6F8)
    val greenColor = colors.accentGreen
    val amberColor = SwarmColors.warnAmber(isDark)
    val redColor = colors.accentRed
    val blueColor = colors.accentBlue

    fun stateBadge(st: SwarmHiveBeeState): Pair<String, Color> = when (st) {
        SwarmHiveBeeState.WORKING -> "工作中".loc to blueColor
        SwarmHiveBeeState.WAIT -> "等待中".loc to amberColor
        SwarmHiveBeeState.NEEDS -> "待确认".loc to amberColor
        SwarmHiveBeeState.ISSUE -> "异常".loc to redColor
        SwarmHiveBeeState.DONE -> "已完成".loc to greenColor
        SwarmHiveBeeState.RETIRED -> "已归档".loc to colors.textMuted
        else -> "待命中".loc to colors.textMuted
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(onyxRadius.cardShape)
            .background(colors.surface)
            .border(0.8.dp, colors.border, onyxRadius.cardShape)
            .padding(horizontal = 14.dp, vertical = 14.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(stageHeightDp)
                .onSizeChanged { stageWidthPx = it.width }
        ) {
            Canvas(modifier = Modifier.fillMaxSize()) {
                val strokeBase = Stroke(width = 1.1.dp.toPx())
                val strokeProg = Stroke(width = 2.2.dp.toPx(), cap = StrokeCap.Round)
                val strokeSel = Stroke(width = 1.8.dp.toPx())

                // Center coordinator hexagon
                val coordPath = buildHexagonPath(ox, oy, rPx)
                drawPath(coordPath, color = hubFill)
                drawPath(coordPath, color = colors.border, style = strokeBase)
                val coordFrac = if (hive.allTotal > 0) hive.allDone.toFloat() / hive.allTotal.toFloat() else 0f
                if (coordFrac > 0f) {
                    drawPath(
                        buildTrimmedHexProgressPath(ox, oy, rPx - 2.2.dp.toPx(), coordFrac),
                        color = greenColor,
                        style = strokeProg
                    )
                }
                if (selectedCellId == "_coordinator") {
                    drawPath(buildHexagonPath(ox, oy, rPx + 1.8.dp.toPx()), color = colors.textPrimary, style = strokeSel)
                }

                // Surrounding thread / status cells
                cells.forEach { c ->
                    val cx = ox + ux(c.q) * gPx
                    val cy = oy + uy(c.q, c.r) * gPx
                    val frac = if (c.total > 0) c.done.toFloat() / c.total.toFloat() else 0f
                    val states = c.bees.map { hive.beeStates[it] ?: SwarmHiveBeeState.IDLE }
                    val fillCol = when {
                        states.contains(SwarmHiveBeeState.ISSUE) -> redColor.copy(alpha = 0.11f)
                        states.contains(SwarmHiveBeeState.WAIT) -> amberColor.copy(alpha = 0.11f)
                        states.contains(SwarmHiveBeeState.WORKING) -> blueColor.copy(alpha = 0.10f)
                        frac >= 1f -> greenColor.copy(alpha = 0.09f)
                        else -> defaultCellFill
                    }
                    val hp = buildHexagonPath(cx, cy, rPx)
                    drawPath(hp, color = fillCol)
                    drawPath(hp, color = colors.border, style = strokeBase)
                    if (frac > 0f) {
                        drawPath(
                            buildTrimmedHexProgressPath(cx, cy, rPx - 2.2.dp.toPx(), frac),
                            color = greenColor,
                            style = strokeProg
                        )
                    }
                    if (selectedCellId == c.id) {
                        drawPath(buildHexagonPath(cx, cy, rPx + 1.8.dp.toPx()), color = colors.textPrimary, style = strokeSel)
                    }
                }

                // Wait dashed links
                val dashEffect = PathEffect.dashPathEffect(floatArrayOf(4.dp.toPx(), 3.dp.toPx()))
                hive.waitLinks.forEach { (from, to) ->
                    val p1 = beePosMap[from] ?: return@forEach
                    val p2 = beePosMap[to] ?: return@forEach
                    val lp = Path().apply {
                        moveTo(p1.x, p1.y)
                        quadraticTo((p1.x + p2.x) * 0.5f, (p1.y + p2.y) * 0.5f - 14.dp.toPx(), p2.x, p2.y)
                    }
                    drawPath(lp, color = amberColor, style = Stroke(width = 1.4.dp.toPx(), pathEffect = dashEffect, cap = StrokeCap.Round))
                }

                // Recent message beam
                val beamFrom = hive.beamFrom
                if (beamFrom != null) {
                    val p1 = beePosMap[beamFrom]
                    if (p1 != null) {
                        hive.beamTargets.forEach { target ->
                            val p2 = beePosMap[target] ?: return@forEach
                            val ctrlX = (p1.x + p2.x) * 0.5f
                            val ctrlY = (p1.y + p2.y) * 0.5f - 12.dp.toPx()
                            val bp = Path().apply {
                                moveTo(p1.x, p1.y)
                                quadraticTo(ctrlX, ctrlY, p2.x, p2.y)
                            }
                            drawPath(bp, color = blueColor.copy(alpha = 0.72f), style = Stroke(width = 1.5.dp.toPx(), cap = StrokeCap.Round))
                            val midX = (p1.x + 2f * ctrlX + p2.x) / 4f
                            val midY = (p1.y + 2f * ctrlY + p2.y) / 4f
                            drawCircle(color = blueColor, radius = 3.dp.toPx(), center = Offset(midX, midY))
                        }
                    }
                }
            }

            // Center coordinator hit target + bee + label
            val coordW = rDp * 1.72f
            val coordH = rDp * 1.52f
            val coordWPx = with(density) { coordW.toPx() }
            val coordHPx = with(density) { coordH.toPx() }
            Box(
                modifier = Modifier
                    .size(coordW, coordH)
                    .offset { IntOffset((ox - coordWPx / 2f).roundToInt(), (oy - coordHPx / 2f).roundToInt()) }
                    .clickable { onSelectCell("_coordinator") },
                contentAlignment = Alignment.Center
            ) {
                val cState = hive.beeStates["coordinator"] ?: SwarmHiveBeeState.IDLE
                val cBadge = stateBadge(cState)
                Column(
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    SwarmPixelBeeSprite(
                        name = "coordinator",
                        pose = hivePoseForState(cState),
                        width = if (isFull) 34.dp else 28.dp,
                        height = if (isFull) 28.dp else 23.dp,
                        statusDotColor = if (hive.coordinatorNeedsYou) cBadge.second else null,
                        dotBorderColor = colors.surface,
                        isRetired = cState == SwarmHiveBeeState.RETIRED,
                        bobbing = cState == SwarmHiveBeeState.WORKING
                    )
                    if (isFull) {
                        Text(
                            text = "协调员".loc,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textPrimary,
                            maxLines = 1
                        )
                    }
                    Text(
                        text = if (hive.coordinatorNeedsYou) "待确认".loc else "${hive.allDone}/${hive.allTotal}",
                        fontSize = 10.sp,
                        style = OnyxType.tabular,
                        color = if (hive.coordinatorNeedsYou) amberColor else colors.textMuted,
                        maxLines = 1
                    )
                }
            }

            // Surrounding cells hit targets + titles + pixel bees
            cells.forEach { c ->
                val cx = ox + ux(c.q) * gPx
                val cy = oy + uy(c.q, c.r) * gPx
                val maxVis = if (isFull) 4 else 3
                val shown = if (c.bees.size > maxVis) c.bees.take((maxVis - 1).coerceAtLeast(1)) else c.bees
                val overflow = c.bees.size - shown.size
                val countLabel = c.countOnly?.let { "%d 位".loc(it) } ?: "${c.done}/${c.total}"

                Box(
                    modifier = Modifier
                        .size(coordW, coordH)
                        .offset { IntOffset((cx - coordWPx / 2f).roundToInt(), (cy - coordHPx / 2f).roundToInt()) }
                        .clickable { onSelectCell(c.id) },
                    contentAlignment = Alignment.Center
                ) {
                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(3.dp),
                        modifier = Modifier.padding(horizontal = 6.dp)
                    ) {
                        Column(horizontalAlignment = Alignment.CenterHorizontally) {
                            Text(
                                text = c.title,
                                fontSize = 11.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = colors.textPrimary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                textAlign = TextAlign.Center
                            )
                            Text(
                                text = countLabel,
                                fontSize = 10.sp,
                                style = OnyxType.tabular,
                                color = colors.textMuted,
                                maxLines = 1
                            )
                        }
                        Row(
                            horizontalArrangement = Arrangement.spacedBy(2.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            shown.forEach { bName ->
                                val st = hive.beeStates[bName] ?: SwarmHiveBeeState.IDLE
                                val bMeta = stateBadge(st)
                                val showDot = st == SwarmHiveBeeState.WAIT || st == SwarmHiveBeeState.ISSUE || st == SwarmHiveBeeState.DONE || st == SwarmHiveBeeState.NEEDS
                                SwarmPixelBeeSprite(
                                    name = bName,
                                    pose = hivePoseForState(st),
                                    width = if (isFull) 23.dp else 19.dp,
                                    height = if (isFull) 19.dp else 16.dp,
                                    statusDotColor = if (showDot) bMeta.second else null,
                                    dotBorderColor = colors.surface,
                                    isTilted = st == SwarmHiveBeeState.WAIT,
                                    isRetired = st == SwarmHiveBeeState.RETIRED,
                                    bobbing = st == SwarmHiveBeeState.WORKING
                                )
                            }
                            if (overflow > 0) {
                                Text(
                                    text = "+$overflow",
                                    fontSize = 10.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    style = OnyxType.tabular,
                                    color = colors.textSecondary
                                )
                            }
                        }
                    }
                }
            }
        }

        // Compact legend
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(12.dp, Alignment.CenterHorizontally),
            verticalAlignment = Alignment.CenterVertically
        ) {
            listOf(
                blueColor to "工作中".loc,
                amberColor to "等待中".loc,
                greenColor to "已完成".loc,
                colors.textMuted to "待命/归档".loc
            ).forEach { (dotCol, label) ->
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Box(modifier = Modifier.size(6.5.dp).clip(CircleShape).background(dotCol))
                    Text(text = label, fontSize = 11.sp, color = colors.textMuted)
                }
            }
        }

        HorizontalDivider(thickness = 0.7.dp, color = colors.border)

        if (selectedCell == null) {
            Text(
                text = "点击任意六边形蜂房，查看对应工作线与成员动态".loc,
                fontSize = 12.sp,
                color = colors.textMuted,
                textAlign = TextAlign.Center,
                modifier = Modifier.fillMaxWidth().padding(vertical = 2.dp)
            )
        } else {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.Top,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = selectedCell.title,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textPrimary
                        )
                        if (selectedCell.goal.isNotBlank()) {
                            Text(
                                text = selectedCell.goal,
                                fontSize = 12.sp,
                                color = colors.textMuted,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                    Text(
                        text = "收起".loc,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.textSecondary,
                        modifier = Modifier
                            .clip(onyxRadius.fieldShape)
                            .background(defaultCellFill)
                            .border(0.7.dp, colors.border, onyxRadius.fieldShape)
                            .clickable { onSelectCell(selectedCell.id) }
                            .padding(horizontal = 8.dp, vertical = 4.dp)
                    )
                }

                if (selectedCell.bees.isEmpty()) {
                    Text(
                        text = "该工作线暂未分配成员".loc,
                        fontSize = 12.sp,
                        color = colors.textMuted
                    )
                } else {
                    selectedCell.bees.forEach { bName ->
                        val st = hive.beeStates[bName] ?: SwarmHiveBeeState.IDLE
                        val (stLabel, stColor) = stateBadge(st)
                        val sm = synth.members[bName]
                        val convId = sm?.conversationId?.ifBlank { null }
                            ?: if (bName == "coordinator") snap.coordinatorId else ""
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(onyxRadius.fieldShape)
                                .background(defaultCellFill)
                                .border(0.7.dp, colors.border, onyxRadius.fieldShape)
                                .padding(horizontal = 10.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            SwarmPixelBeeSprite(
                                name = bName,
                                pose = hivePoseForState(st),
                                width = 26.dp,
                                height = 21.dp,
                                isRetired = st == SwarmHiveBeeState.RETIRED,
                                bobbing = st == SwarmHiveBeeState.WORKING
                            )
                            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Text(
                                        text = bName,
                                        fontSize = 12.sp,
                                        fontFamily = FontFamily.Monospace,
                                        fontWeight = FontWeight.SemiBold,
                                        color = colors.textPrimary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f, fill = false)
                                    )
                                    Text(
                                        text = stLabel,
                                        fontSize = 10.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = stColor,
                                        modifier = Modifier
                                            .clip(onyxRadius.microShape)
                                            .background(colors.surface)
                                            .border(0.6.dp, colors.border, onyxRadius.microShape)
                                            .padding(horizontal = 6.dp, vertical = 1.dp)
                                    )
                                }
                                if (!sm?.now.isNullOrBlank()) {
                                    Text(
                                        text = sm!!.now,
                                        fontSize = 11.sp,
                                        color = colors.textMuted,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                            if (convId.isNotBlank()) {
                                Row(
                                    modifier = Modifier
                                        .clip(onyxRadius.fieldShape)
                                        .background(colors.surface)
                                        .border(0.7.dp, colors.border, onyxRadius.fieldShape)
                                        .clickable { onSelectConversation(convId, bName) }
                                        .padding(horizontal = 8.dp, vertical = 4.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(2.dp)
                                ) {
                                    Text(
                                        text = "查看".loc,
                                        fontSize = 11.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = colors.textSecondary
                                    )
                                    Icon(
                                        imageVector = Icons.Default.ChevronRight,
                                        contentDescription = null,
                                        tint = colors.textSecondary,
                                        modifier = Modifier.size(13.dp)
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun SwarmTopologyCanvasCard(
    graph: SwarmTopologyGraph,
    selectedNodeName: String?,
    onSelectNode: (String) -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val isDark = colors.isDark
    val density = LocalDensity.current

    val workers = remember(graph.nodes) { graph.nodes.filter { !it.isCoordinator } }
    val coordinator = remember(graph.nodes) { graph.nodes.firstOrNull { it.isCoordinator } }
    val rowCount = remember(workers.size) {
        when {
            workers.isEmpty() -> 0
            workers.size <= 3 -> 1
            workers.size <= 6 -> 2
            else -> ceil(workers.size / 3.0).toInt()
        }
    }
    val graphHeightDp = when (rowCount) {
        0 -> 96.dp
        1 -> 186.dp
        2 -> 262.dp
        else -> (112 + rowCount * 74).dp
    }

    var containerWidthPx by remember { mutableIntStateOf(0) }
    val graphHeightPx = with(density) { graphHeightDp.toPx() }

    val nodeCenters = remember(coordinator, workers, containerWidthPx, graphHeightPx) {
        val map = LinkedHashMap<String, Offset>()
        if (containerWidthPx <= 0) return@remember map
        val w = containerWidthPx.toFloat()
        val topY = if (rowCount == 0) graphHeightPx * 0.5f else with(density) { 28.dp.toPx() }
        if (coordinator != null) {
            map[coordinator.name] = Offset(w * 0.5f, topY)
        }
        if (workers.isNotEmpty()) {
            val rows = when {
                workers.size <= 3 -> listOf(workers)
                workers.size == 4 -> listOf(workers.take(2), workers.drop(2))
                workers.size <= 6 -> listOf(workers.take(3), workers.drop(3))
                else -> workers.chunked(3)
            }
            val bottomPad = with(density) { 26.dp.toPx() }
            val startY = topY + with(density) { 120.dp.toPx() }.coerceAtMost((graphHeightPx - topY - bottomPad).coerceAtLeast(64f))
            val availRowsH = (graphHeightPx - startY - bottomPad).coerceAtLeast(0f)
            rows.forEachIndexed { rIdx, row ->
                val y = if (rows.size == 1) {
                    graphHeightPx - bottomPad
                } else {
                    startY + (availRowsH * rIdx / (rows.size - 1).coerceAtLeast(1))
                }
                val count = row.size
                val sideMargin = when (count) {
                    1 -> w * 0.5f
                    2 -> w * 0.24f
                    else -> w * 0.16f
                }
                row.forEachIndexed { cIdx, node ->
                    val x = if (count == 1) {
                        w * 0.5f
                    } else {
                        sideMargin + (w - sideMargin * 2f) * (cIdx.toFloat() / (count - 1).toFloat())
                    }
                    map[node.name] = Offset(x, y)
                }
            }
        }
        map
    }

    val displayedUndirected = remember(graph.undirectedEdges, nodeCenters) {
        graph.undirectedEdges.filter { nodeCenters.containsKey(it.from) && nodeCenters.containsKey(it.to) }
    }
    val maxWeight = remember(displayedUndirected) {
        (displayedUndirected.maxOfOrNull { it.count } ?: 1).coerceAtLeast(1)
    }

    val lineBaseColor = if (isDark) Color(0x47FFFFFF) else Color(0xFFD0D5DD)
    val lineActiveColor = colors.textPrimary
    val badgeBg = if (isDark) Color(0xFF232836) else Color(0xFFF1F2F4)

    Box(
        modifier = Modifier
            .fillMaxWidth()
            .height(graphHeightDp)
            .onSizeChanged { containerWidthPx = it.width }
    ) {
        // 1. Canvas Layer: monochrome lines connecting topology nodes
        Canvas(modifier = Modifier.fillMaxSize()) {
            displayedUndirected.forEach { edge ->
                val p1 = nodeCenters[edge.from] ?: return@forEach
                val p2 = nodeCenters[edge.to] ?: return@forEach
                val isSelectedEdge = selectedNodeName == null ||
                    edge.from == selectedNodeName ||
                    edge.to == selectedNodeName
                val strokeDp = 1.2f + (edge.count.toFloat() / maxWeight.toFloat()) * 1.1f
                val strokeCol = when {
                    selectedNodeName != null && isSelectedEdge -> lineActiveColor.copy(alpha = 0.80f)
                    selectedNodeName != null -> lineBaseColor.copy(alpha = 0.28f)
                    else -> lineBaseColor
                }
                drawLine(
                    color = strokeCol,
                    start = p1,
                    end = p2,
                    strokeWidth = strokeDp.dp.toPx(),
                    cap = StrokeCap.Round
                )
            }
        }

        // 2. Edge Count Pill Labels (crisp Compose pills centered along each edge)
        val sameRowOffsetPx = with(density) { 18.dp.toPx() }
        displayedUndirected.forEach { edge ->
            val p1 = nodeCenters[edge.from] ?: return@forEach
            val p2 = nodeCenters[edge.to] ?: return@forEach
            val isHorizontal = kotlin.math.abs(p1.y - p2.y) < 12f
            val midX = (p1.x + p2.x) * 0.5f
            val midY = if (isHorizontal) {
                (p1.y + p2.y) * 0.5f - sameRowOffsetPx
            } else {
                (p1.y + p2.y) * 0.5f
            }
            val isSelectedEdge = selectedNodeName == null ||
                edge.from == selectedNodeName ||
                edge.to == selectedNodeName

            var pillW by remember { mutableIntStateOf(0) }
            var pillH by remember { mutableIntStateOf(0) }
            Box(
                modifier = Modifier
                    .onSizeChanged {
                        pillW = it.width
                        pillH = it.height
                    }
                    .offset {
                        IntOffset(
                            (midX - pillW / 2f).roundToInt(),
                            (midY - pillH / 2f).roundToInt()
                        )
                    }
                    .clip(onyxRadius.microShape)
                    .background(badgeBg.copy(alpha = if (isSelectedEdge) 1f else 0.45f))
                    .border(
                        width = 0.6.dp,
                        color = colors.border.copy(alpha = if (isSelectedEdge) 0.9f else 0.35f),
                        shape = onyxRadius.microShape
                    )
                    .padding(horizontal = 7.dp, vertical = 2.dp)
            ) {
                Text(
                    text = "%d次".loc(edge.count),
                    fontSize = 11.sp,
                    style = OnyxType.tabular,
                    fontWeight = FontWeight.Medium,
                    color = if (isSelectedEdge) colors.textSecondary else colors.textMuted.copy(alpha = 0.5f),
                    maxLines = 1,
                    softWrap = false
                )
            }
        }

        // 3. Node Pills Layer (coordinator black pill at top, worker neutral pills below)
        val displayedNodes = buildList {
            coordinator?.let { add(it) }
            addAll(workers)
        }
        displayedNodes.forEach { node ->
            val center = nodeCenters[node.name] ?: return@forEach
            val isSelected = selectedNodeName == node.name
            val isDimmed = selectedNodeName != null &&
                !isSelected &&
                displayedUndirected.none {
                    (it.from == selectedNodeName && it.to == node.name) ||
                        (it.to == selectedNodeName && it.from == node.name)
                }

            val dotColor = when (node.status) {
                SwarmTopologyNodeStatus.WORKING -> colors.accentBlue
                SwarmTopologyNodeStatus.DONE -> colors.accentGreen
                SwarmTopologyNodeStatus.ERROR -> colors.accentRed
                SwarmTopologyNodeStatus.WAITING -> colors.textMuted
            }
            val pillBg = when {
                node.isCoordinator -> colors.textPrimary
                isDark -> Color(0xFF222736)
                else -> Color(0xFFF3F4F6)
            }
            val pillFg = when {
                node.isCoordinator -> if (isDark) Color(0xFF0A0A0C) else Color.White
                else -> colors.textPrimary
            }
            val pillBorder = when {
                isSelected -> colors.textPrimary
                node.isCoordinator -> Color.Transparent
                else -> colors.border
            }

            var nodeW by remember { mutableIntStateOf(0) }
            var nodeH by remember { mutableIntStateOf(0) }

            Row(
                modifier = Modifier
                    .onSizeChanged {
                        nodeW = it.width
                        nodeH = it.height
                    }
                    .offset {
                        IntOffset(
                            (center.x - nodeW / 2f).roundToInt().coerceIn(0, (containerWidthPx - nodeW).coerceAtLeast(0)),
                            (center.y - nodeH / 2f).roundToInt()
                        )
                    }
                    .clip(onyxRadius.fieldShape)
                    .background(pillBg.copy(alpha = if (isDimmed) 0.48f else 1f))
                    .border(
                        width = if (isSelected) 1.4.dp else 0.8.dp,
                        color = pillBorder,
                        shape = onyxRadius.fieldShape
                    )
                    .clickable { onSelectNode(node.name) }
                    .padding(
                        horizontal = if (node.isCoordinator) 13.dp else 9.dp,
                        vertical = if (node.isCoordinator) 7.dp else 6.dp
                    ),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(5.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(6.5.dp)
                        .clip(CircleShape)
                        .background(dotColor)
                )
                Text(
                    text = node.displayName,
                    fontSize = if (node.isCoordinator) 13.sp else 12.sp,
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.SemiBold,
                    color = pillFg.copy(alpha = if (isDimmed) 0.55f else 1f),
                    maxLines = 1,
                    softWrap = false
                )
            }
        }
    }
}

internal fun isRoleWorker(name: String, role: String): Boolean {
    val r = role.trim().lowercase()
    if (r.isNotEmpty() && r != "worker" && r != "coordinator") return true
    val n = name.lowercase()
    return n == "narrator" || n == "monitor" || n.startsWith("narrator-") || n.startsWith("monitor-")
}

internal fun extractTargets(msg: SwarmBoardMessage): List<String> {
    return msg.mentions.filter { !it.equals(msg.agent, ignoreCase = true) }.distinct()
}

internal fun stripLeadingMentions(text: String): String {
    val trimmed = text.trim()
    if (!trimmed.startsWith("@")) return text
    val regex = Regex("""^(?:\s*@[A-Za-z0-9_\-\.]+[,:]?)+\s*""")
    val stripped = regex.replace(trimmed, "")
    return if (stripped.isNotBlank()) stripped else text
}

internal fun formatClock(raw: String): String {
    val trimmed = raw.trim()
    if (trimmed.isEmpty()) return ""
    val spaceParts = trimmed.split(" ")
    if (spaceParts.size >= 2) {
        val comps = spaceParts[1].split(":")
        if (comps.size >= 2) {
            val h = comps[0].padStart(2, '0')
            return "$h:${comps[1]}"
        }
    }
    val tIdx = trimmed.indexOf('T')
    if (tIdx in 0 until trimmed.length - 1) {
        val timePart = trimmed.substring(tIdx + 1)
        val comps = timePart.split(":")
        if (comps.size >= 2) {
            return "${comps[0].padStart(2, '0')}:${comps[1]}"
        }
    }
    return trimmed
}
