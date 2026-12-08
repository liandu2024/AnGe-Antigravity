package com.antigravity.mobile.ui.screen

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.KeyboardArrowLeft
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Hub
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.Smartphone
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material.icons.outlined.Verified
import androidx.compose.material.icons.outlined.Web
import androidx.compose.material.icons.rounded.ArrowDownward
import androidx.compose.material.icons.rounded.ArrowUpward
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.antigravity.mobile.data.model.SwarmBoardMessage
import com.antigravity.mobile.data.model.SwarmMemberInfo
import com.antigravity.mobile.data.model.SwarmSnapshot
import com.antigravity.mobile.ui.components.SwarmGraphTab
import com.antigravity.mobile.ui.components.SwarmHiveEngine
import com.antigravity.mobile.ui.components.SwarmMarkdownBody
import com.antigravity.mobile.ui.components.SwarmSynthesizedModel
import com.antigravity.mobile.ui.components.SwarmSynthesizedTask
import com.antigravity.mobile.ui.components.SwarmTaskBucketState
import com.antigravity.mobile.ui.components.SwarmThreadState
import com.antigravity.mobile.ui.components.extractTargets
import com.antigravity.mobile.ui.components.formatClock
import com.antigravity.mobile.ui.components.isRoleWorker
import com.antigravity.mobile.ui.components.needsSwarmBoardClamp
import com.antigravity.mobile.ui.components.stripLeadingMentions
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.theme.OnyxType
import com.antigravity.mobile.ui.theme.AppColors
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private enum class SwarmHeaderState {
    RUNNING, COMPLETED, PLANNING, RECONNECTING
}

private enum class WorkstreamBadgeState {
    DONE, RUNNING, ATTENTION, STANDBY
}

private data class WorkstreamCardModel(
    val id: String,
    val title: String,
    val state: WorkstreamBadgeState,
    val owners: List<String>,
    val subtitle: String,
    val subtasks: List<SwarmSynthesizedTask>
)

private data class AttentionSummaryModel(
    val count: Int,
    val headline: String,
    val detailLines: List<String>,
    val targetTab: Int
)

/**
 * Full-page Antigravity Onyx Swarm System Screen (replaces ModalBottomSheet).
 * Strictly follows Stitch designs:
 * - Solid 48dp top bar with statusBarsPadding(), back chevron, ellipsis title, single-line status pill
 * - Single-line 4-tab underline strip matching Home `Tasks | Projects`
 * - 4 full modules: Overview (with fixed bottom feedback dock), Board, Members, Topology Graph
 */
@Composable
fun SwarmScreen(
    cascadeId: String,
    initialTitle: String,
    apiClient: ApiClient,
    onNavigateBack: () -> Unit,
    onSelectConversation: (conversationId: String, title: String) -> Unit,
    modifier: Modifier = Modifier,
    applyStatusBarPadding: Boolean = true
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val isDark = colors.isDark
    val scope = rememberCoroutineScope()
    val haptic = rememberHaptic()
    val lifecycleOwner = LocalLifecycleOwner.current
    val snackbarHostState = remember { SnackbarHostState() }

    BackHandler { onNavigateBack() }

    var selectedTab by remember(cascadeId) { mutableIntStateOf(0) } // 0: 综述, 1: 消息板, 2: 成员, 3: 协作图

    var snapshot by remember(cascadeId) { mutableStateOf<SwarmSnapshot?>(null) }
    var isLoading by remember(cascadeId) { mutableStateOf(true) }
    var isPollingInFlight by remember(cascadeId) { mutableStateOf(false) }
    var consecutivePollFailures by remember(cascadeId) { mutableIntStateOf(0) }
    var isLoadingEarlier by remember(cascadeId) { mutableStateOf(false) }
    var lastETag by remember(cascadeId) { mutableStateOf<String?>(null) }
    var errorMessage by remember(cascadeId) { mutableStateOf<String?>(null) }
    val swarmPageSize = 80

    var feedbackText by remember(cascadeId) { mutableStateOf("") }
    var isSendingFeedback by remember(cascadeId) { mutableStateOf(false) }
    val nudgingMembers = remember(cascadeId) { mutableStateListOf<String>() }
    val expandedSeqs = remember(cascadeId) { mutableStateListOf<Int>() }
    var showRetiredMembers by remember(cascadeId) { mutableStateOf(false) }

    fun showNotice(message: String) {
        scope.launch {
            snackbarHostState.currentSnackbarData?.dismiss()
            snackbarHostState.showSnackbar(
                message = message,
                duration = SnackbarDuration.Short
            )
        }
    }

    suspend fun fetchDataNow(silent: Boolean = false) {
        if (silent && isPollingInFlight) return
        isPollingInFlight = true
        if (!silent) {
            isLoading = true
            errorMessage = null
        }
        try {
            val existing = snapshot
            val latestSeq = existing?.messages?.lastOrNull()?.seq ?: 0
            if (silent && existing != null && latestSeq > 0) {
                val res = apiClient.fetchSwarmSnapshotIfModified(
                    cascadeId = cascadeId,
                    afterSeq = latestSeq,
                    etag = lastETag
                )
                res.onSuccess { delta ->
                    consecutivePollFailures = 0
                    if (delta != null) {
                        if (delta.etag.isNotBlank()) lastETag = delta.etag
                        snapshot = existing.mergingMessages(delta, isOlderPage = false)
                    }
                }.onFailure {
                    consecutivePollFailures++
                    if (snapshot == null) {
                        errorMessage = it.message ?: "加载蜂群快照失败".loc
                    }
                }
            } else {
                val res = apiClient.fetchSwarmSnapshot(
                    cascadeId = cascadeId,
                    limit = swarmPageSize
                )
                res.onSuccess {
                    consecutivePollFailures = 0
                    if (it.etag.isNotBlank()) lastETag = it.etag
                    snapshot = it
                    if (!silent) errorMessage = null
                }.onFailure {
                    consecutivePollFailures++
                    if (!silent || snapshot == null) {
                        errorMessage = it.message ?: "加载蜂群快照失败".loc
                    }
                }
            }
        } finally {
            isPollingInFlight = false
            if (!silent) isLoading = false
        }
    }

    fun loadData(silent: Boolean = false) {
        scope.launch { fetchDataNow(silent = silent) }
    }

    fun loadEarlierMessages() {
        val existing = snapshot ?: return
        if (isLoadingEarlier || !existing.hasMoreBefore) return
        val oldest = if (existing.oldestSeq > 0) existing.oldestSeq else (existing.messages.firstOrNull()?.seq ?: 0)
        if (oldest <= 0) return
        scope.launch {
            isLoadingEarlier = true
            val res = apiClient.fetchSwarmSnapshot(
                cascadeId = cascadeId,
                beforeSeq = oldest,
                limit = swarmPageSize
            )
            res.onSuccess { older ->
                snapshot = existing.mergingMessages(older, isOlderPage = true)
            }.onFailure {
                showNotice(it.message ?: "加载更早消息失败".loc)
            }
            isLoadingEarlier = false
        }
    }

    LaunchedEffect(cascadeId) {
        lastETag = null
        consecutivePollFailures = 0
        fetchDataNow(silent = false)
        while (true) {
            val pollDelayMs = if (consecutivePollFailures > 0) {
                (3000L * (1L shl consecutivePollFailures.coerceAtMost(3))).coerceAtMost(24_000L)
            } else {
                3000L
            }
            delay(pollDelayMs)
            if (!lifecycleOwner.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)) {
                continue
            }
            fetchDataNow(silent = true)
        }
    }

    val synth = remember(snapshot, L10n.currentLang) {
        snapshot?.let { SwarmHiveEngine.synthesize(it) }
    }

    val headerState = remember(snapshot, synth, consecutivePollFailures) {
        if (consecutivePollFailures >= 2) {
            SwarmHeaderState.RECONNECTING
        } else {
            val snap = snapshot
            val model = synth
            when {
                snap == null || model == null -> SwarmHeaderState.PLANNING
                model.finished -> SwarmHeaderState.COMPLETED
                snap.brief.workingCount > 0 ||
                    model.runningCount > 0 ||
                    snap.members.any { !it.killed && !it.roleWorker && it.status.equals("working", ignoreCase = true) } ->
                    SwarmHeaderState.RUNNING
                model.totalTasksCount > 0 && model.doneCount == model.totalTasksCount -> SwarmHeaderState.COMPLETED
                else -> SwarmHeaderState.PLANNING
            }
        }
    }

    val boardCount = remember(snapshot) {
        val snap = snapshot ?: return@remember 0
        val visible = snap.messages.count { !it.text.startsWith("[channel]") }
        maxOf(visible, snap.totalMessages)
    }

    val memberCount = remember(snapshot) {
        snapshot?.members?.count { !it.roleWorker && !isRoleWorker(it.name, it.role) && !it.killed } ?: 0
    }

    val displayTitle = snapshot?.title?.trim()?.takeIf { it.isNotEmpty() }
        ?: initialTitle.trim().takeIf { it.isNotEmpty() }
        ?: "蜂群协同".loc

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(colors.background)
    ) {
        Column(modifier = Modifier.fillMaxSize()) {
            // 1. Solid Opaque Top Bar (Zero Blur, statusBarsPadding() + 48.dp)
            SwarmSolidTopBar(
                title = displayTitle,
                headerState = headerState,
                isRefreshing = isLoading && snapshot != null,
                applyStatusBarPadding = applyStatusBarPadding,
                onBack = {
                    haptic.light()
                    onNavigateBack()
                },
                onTapStatus = {
                    haptic.light()
                    loadData(silent = false)
                }
            )

            // 2. Single-line 4-Tab Underline Bar (1:1 Home Tasks | Projects style)
            SwarmUnderlineTabBar(
                selectedTab = selectedTab,
                boardCount = boardCount,
                memberCount = memberCount,
                onSelectTab = { idx ->
                    if (selectedTab != idx) {
                        haptic.light()
                        selectedTab = idx
                    }
                }
            )

            // 3. Content Area
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f)
            ) {
                when {
                    isLoading && snapshot == null -> {
                        Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                            Column(
                                horizontalAlignment = Alignment.CenterHorizontally,
                                verticalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                CircularProgressIndicator(
                                    color = colors.textPrimary,
                                    strokeWidth = 2.dp,
                                    modifier = Modifier.size(24.dp)
                                )
                                Text(
                                    text = "正在同步蜂群看板与成员状态...".loc,
                                    fontSize = 13.sp,
                                    color = colors.textMuted
                                )
                            }
                        }
                    }

                    errorMessage != null && snapshot == null -> {
                        Box(
                            modifier = Modifier
                                .fillMaxSize()
                                .padding(24.dp),
                            contentAlignment = Alignment.Center
                        ) {
                            Column(
                                horizontalAlignment = Alignment.CenterHorizontally,
                                verticalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                Text(
                                    text = "加载蜂群快照失败".loc,
                                    color = colors.textPrimary,
                                    fontSize = 15.sp,
                                    fontWeight = FontWeight.SemiBold
                                )
                                if (!errorMessage.isNullOrBlank()) {
                                    Text(
                                        text = errorMessage.orEmpty(),
                                        color = colors.textMuted,
                                        fontSize = 13.sp
                                    )
                                }
                                Spacer(modifier = Modifier.height(4.dp))
                                Box(
                                    modifier = Modifier
                                        .clip(onyxRadius.fieldShape)
                                        .background(colors.textPrimary)
                                        .clickable { loadData(silent = false) }
                                        .padding(horizontal = 18.dp, vertical = 9.dp)
                                ) {
                                    Text(
                                        text = "重试".loc,
                                        color = if (isDark) Color(0xFF0A0A0C) else Color.White,
                                        fontSize = 13.sp,
                                        fontWeight = FontWeight.SemiBold
                                    )
                                }
                            }
                        }
                    }

                    snapshot != null && synth != null -> {
                        val snap = snapshot!!
                        val model = synth
                        when (selectedTab) {
                            0 -> SwarmOverviewModule(
                                snap = snap,
                                synth = model,
                                feedbackText = feedbackText,
                                isSendingFeedback = isSendingFeedback,
                                onFeedbackChange = { feedbackText = it },
                                onSendFeedback = {
                                    val content = feedbackText.trim()
                                    if (content.isEmpty() || isSendingFeedback) return@SwarmOverviewModule
                                    scope.launch {
                                        isSendingFeedback = true
                                        val res = apiClient.sendSwarmFeedback(cascadeId, content, snap.coordinatorId)
                                        res.onSuccess {
                                            feedbackText = ""
                                            haptic.light()
                                            showNotice("已发送至协调员".loc)
                                            fetchDataNow(silent = true)
                                        }.onFailure { err ->
                                            showNotice(err.message ?: "发送反馈失败".loc)
                                        }
                                        isSendingFeedback = false
                                    }
                                },
                                onSwitchToTab = { selectedTab = it },
                                onSelectConversation = onSelectConversation
                            )

                            1 -> SwarmBoardModule(
                                snap = snap,
                                expandedSeqs = expandedSeqs,
                                isLoadingEarlier = isLoadingEarlier,
                                onLoadEarlier = { loadEarlierMessages() },
                                onToggleExpand = { seq ->
                                    if (expandedSeqs.contains(seq)) expandedSeqs.remove(seq) else expandedSeqs.add(seq)
                                }
                            )

                            2 -> SwarmMembersModule(
                                snap = snap,
                                synth = model,
                                showRetired = showRetiredMembers,
                                nudgingMembers = nudgingMembers,
                                onToggleRetired = { showRetiredMembers = !showRetiredMembers },
                                onNudge = { memberName ->
                                    if (nudgingMembers.contains(memberName)) return@SwarmMembersModule
                                    scope.launch {
                                        nudgingMembers.add(memberName)
                                        val res = apiClient.nudgeSwarmMember(cascadeId, memberName, snap.coordinatorId)
                                        res.onSuccess {
                                            haptic.light()
                                            showNotice("已唤醒 @%s".loc(memberName))
                                            fetchDataNow(silent = true)
                                        }.onFailure { err ->
                                            showNotice(err.message ?: "唤醒失败".loc)
                                        }
                                        delay(450)
                                        nudgingMembers.remove(memberName)
                                    }
                                },
                                onSelectConversation = onSelectConversation
                            )

                            else -> SwarmGraphTab(
                                snap = snap,
                                onSelectConversation = onSelectConversation
                            )
                        }
                    }
                }
            }
        }

        // Non-blocking Onyx Snackbar overlay
        SnackbarHost(
            hostState = snackbarHostState,
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .navigationBarsPadding()
                .imePadding()
                .padding(bottom = if (selectedTab == 0) 76.dp else 18.dp, start = 16.dp, end = 16.dp)
        ) { data ->
            Snackbar(
                snackbarData = data,
                containerColor = colors.textPrimary,
                contentColor = if (isDark) Color(0xFF0A0A0C) else Color.White,
                shape = onyxRadius.cardShape
            )
        }
    }
}

// MARK: - Top Bar & Underline Tabs

@Composable
private fun SwarmSolidTopBar(
    title: String,
    headerState: SwarmHeaderState,
    isRefreshing: Boolean,
    applyStatusBarPadding: Boolean = true,
    onBack: () -> Unit,
    onTapStatus: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val isDark = colors.isDark

    val (dotColor, statusText) = when (headerState) {
        SwarmHeaderState.RUNNING -> colors.accentBlue to "执行中".loc
        SwarmHeaderState.COMPLETED -> colors.accentGreen to "已完成".loc
        SwarmHeaderState.PLANNING -> colors.textMuted to "规划中".loc
        SwarmHeaderState.RECONNECTING -> colors.accentOrange to "重连中".loc
    }
    val pillBg = if (isDark) Color(0xFF1F2430) else Color(0xFFF3F4F6)

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .background(colors.surface)
            .then(if (applyStatusBarPadding) Modifier.statusBarsPadding() else Modifier)
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .height(48.dp)
                .padding(start = 6.dp, end = 16.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            IconButton(
                onClick = onBack,
                modifier = Modifier.size(40.dp)
            ) {
                Icon(
                    imageVector = Icons.AutoMirrored.Rounded.KeyboardArrowLeft,
                    contentDescription = "返回".loc,
                    tint = colors.textPrimary,
                    modifier = Modifier.size(25.dp)
                )
            }

            Spacer(modifier = Modifier.width(2.dp))

            Text(
                text = title,
                color = colors.textPrimary,
                fontSize = 16.sp,
                fontWeight = FontWeight.Bold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f)
            )

            Spacer(modifier = Modifier.width(10.dp))

            Row(
                modifier = Modifier
                    .clip(onyxRadius.fieldShape)
                    .background(pillBg)
                    .border(0.7.dp, colors.border, onyxRadius.fieldShape)
                    .clickable(onClick = onTapStatus)
                    .padding(horizontal = 10.dp, vertical = 5.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(5.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(6.5.dp)
                        .clip(CircleShape)
                        .background(if (isRefreshing) colors.accentOrange else dotColor)
                )
                Text(
                    text = statusText,
                    color = colors.textPrimary,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    softWrap = false
                )
            }
        }
    }
}

@Composable
private fun SwarmUnderlineTabBar(
    selectedTab: Int,
    boardCount: Int,
    memberCount: Int,
    onSelectTab: (Int) -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val tabSpecs = listOf(
        Triple(0, "综述".loc, 0),
        Triple(1, "消息板".loc, boardCount),
        Triple(2, "成员".loc, memberCount),
        Triple(3, "协作图".loc, 0)
    )

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .background(colors.surface)
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .horizontalScroll(rememberScrollState())
                .padding(horizontal = 16.dp),
            horizontalArrangement = Arrangement.spacedBy(20.dp),
            verticalAlignment = Alignment.Bottom
        ) {
            tabSpecs.forEach { (idx, label, count) ->
                val isSelected = selectedTab == idx
                Column(
                    modifier = Modifier
                        .width(IntrinsicSize.Max)
                        .clip(onyxRadius.microTopShape)
                        .clickable { onSelectTab(idx) }
                        .padding(top = 6.dp),
                    horizontalAlignment = Alignment.CenterHorizontally
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                        modifier = Modifier.padding(horizontal = 2.dp)
                    ) {
                        Text(
                            text = label,
                            fontSize = 14.sp,
                            fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                            color = if (isSelected) colors.textPrimary else colors.textMuted,
                            maxLines = 1,
                            softWrap = false
                        )
                        if (count > 0) {
                            Text(
                                text = count.toString(),
                                fontSize = 13.sp,
                                style = OnyxType.tabular,
                                fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Normal,
                                color = if (isSelected) colors.textPrimary else colors.textMuted,
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }
                    Spacer(modifier = Modifier.height(8.dp))
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(2.dp)
                            .clip(CircleShape)
                            .background(if (isSelected) colors.textPrimary else Color.Transparent)
                    )
                }
            }
        }
        HorizontalDivider(thickness = 0.8.dp, color = colors.border)
    }
}

// MARK: - Module 1: Overview Tab + Fixed Bottom Feedback Dock

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun SwarmOverviewModule(
    snap: SwarmSnapshot,
    synth: SwarmSynthesizedModel,
    feedbackText: String,
    isSendingFeedback: Boolean,
    onFeedbackChange: (String) -> Unit,
    onSendFeedback: () -> Unit,
    onSwitchToTab: (Int) -> Unit,
    onSelectConversation: (conversationId: String, title: String) -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val isDark = colors.isDark
    val expandedWorkstreamIds = remember(snap.cascadeId) { mutableStateListOf<String>() }
    var expandAttentionDetails by remember(snap.cascadeId) { mutableStateOf(false) }

    val workstreamCards = remember(synth) {
        buildWorkstreamCards(synth)
    }

    val attentionSummary = remember(snap.view, synth) {
        buildAttentionSummary(snap, synth)
    }

    val goalTitle = synth.goalTitle.trim()
        .ifBlank { snap.title.trim() }
        .ifBlank { "蜂群协同任务".loc }
    val goalSubtitle = synth.goalLine.trim()
        .ifBlank { synth.runningSummary.trim() }

    val progressFractionRaw = if (synth.totalTasksCount > 0) {
        (synth.doneCount.toFloat() / synth.totalTasksCount.toFloat()).coerceIn(0f, 1f)
    } else if (synth.finished) {
        1f
    } else {
        0f
    }
    val animatedProgress by animateFloatAsState(
        targetValue = progressFractionRaw,
        animationSpec = tween(durationMillis = 360),
        label = "swarmOverviewProgress"
    )

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(colors.background)
    ) {
        LazyColumn(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth(),
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 14.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            // 1. Goal & Overall Progress Card
            item(key = "overview_goal_card") {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(onyxRadius.cardShape)
                        .background(colors.surface)
                        .border(0.8.dp, colors.border, onyxRadius.cardShape)
                        .padding(horizontal = 16.dp, vertical = 15.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        text = goalTitle,
                        color = colors.textPrimary,
                        fontSize = 16.sp,
                        fontWeight = FontWeight.Bold,
                        lineHeight = 24.sp
                    )

                    if (goalSubtitle.isNotBlank() && goalSubtitle != goalTitle) {
                        Text(
                            text = goalSubtitle,
                            color = colors.textMuted,
                            fontSize = 14.sp,
                            lineHeight = 20.sp
                        )
                    }

                    Spacer(modifier = Modifier.height(6.dp))

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "整体进度".loc,
                            color = colors.textMuted,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            softWrap = false
                        )
                        val total = synth.totalTasksCount
                        val done = synth.doneCount
                        val progressText = buildAnnotatedString {
                            withStyle(
                                SpanStyle(
                                    color = colors.textPrimary,
                                    fontWeight = FontWeight.Bold,
                                    fontFeatureSettings = OnyxType.tabularFeature
                                )
                            ) {
                                append("$done / $total")
                            }
                            append(" ")
                            withStyle(
                                SpanStyle(
                                    color = colors.textPrimary,
                                    fontWeight = FontWeight.Medium
                                )
                            ) {
                                append("项已完成".loc)
                            }
                        }
                        Text(
                            text = progressText,
                            fontSize = 13.sp,
                            maxLines = 1,
                            softWrap = false
                        )
                    }

                    val trackColor = if (isDark) Color(0xFF252A36) else Color(0xFFECEEF1)
                    val barColor = if (progressFractionRaw >= 1f && synth.totalTasksCount > 0) {
                        colors.accentGreen
                    } else {
                        colors.accentBlue
                    }

                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = 2.dp)
                            .height(6.dp)
                            .clip(CircleShape)
                            .background(trackColor)
                    ) {
                        if (animatedProgress > 0f) {
                            Box(
                                modifier = Modifier
                                    .fillMaxHeight()
                                    .fillMaxWidth(animatedProgress)
                                    .clip(CircleShape)
                                    .background(barColor)
                            )
                        }
                    }
                }
            }

            // 2. Pending Attention Card (Amber left accent bar + outline exclamation icon; hidden when empty)
            if (attentionSummary != null) {
                item(key = "overview_attention_card") {
                    val amber = colors.accentOrange
                    val actionBg = if (isDark) Color(0xFF222736) else Color(0xFFF3F4F6)
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(onyxRadius.cardShape)
                            .background(colors.surface)
                            .border(0.8.dp, colors.border, onyxRadius.cardShape)
                            .drawWithContent {
                                drawContent()
                                drawRect(
                                    color = amber,
                                    topLeft = Offset.Zero,
                                    size = Size(width = 4.dp.toPx(), height = size.height)
                                )
                            }
                            .clickable(enabled = attentionSummary.detailLines.size > 1) {
                                expandAttentionDetails = !expandAttentionDetails
                            }
                            .padding(start = 16.dp, end = 12.dp, top = 12.dp, bottom = 12.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.ErrorOutline,
                                contentDescription = null,
                                tint = amber,
                                modifier = Modifier.size(19.dp)
                            )
                            Text(
                                text = attentionSummary.headline,
                                color = colors.textPrimary,
                                fontSize = 14.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f)
                            )
                            Box(
                                modifier = Modifier
                                    .clip(onyxRadius.fieldShape)
                                    .background(actionBg)
                                    .border(0.6.dp, colors.border, onyxRadius.fieldShape)
                                    .clickable { onSwitchToTab(attentionSummary.targetTab) }
                                    .padding(horizontal = 11.dp, vertical = 6.dp)
                            ) {
                                Text(
                                    text = "去处理".loc,
                                    color = colors.textPrimary,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    softWrap = false
                                )
                            }
                        }

                        AnimatedVisibility(visible = expandAttentionDetails && attentionSummary.detailLines.size > 1) {
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(start = 29.dp, top = 2.dp),
                                verticalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                attentionSummary.detailLines.forEach { detail ->
                                    Text(
                                        text = "• $detail",
                                        color = colors.textSecondary,
                                        fontSize = 12.sp,
                                        lineHeight = 17.sp
                                    )
                                }
                            }
                        }
                    }
                }
            }

            // 3. Workstream Progress Section Header
            item(key = "overview_workstreams_header") {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        text = "工作流推进".loc,
                        color = colors.textMuted,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        softWrap = false
                    )
                    Text(
                        text = workstreamCards.size.toString(),
                        color = colors.textPrimary,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        style = OnyxType.tabular,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }

            if (workstreamCards.isEmpty()) {
                item(key = "overview_workstreams_empty") {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(onyxRadius.cardShape)
                            .background(colors.surface)
                            .border(0.8.dp, colors.border, onyxRadius.cardShape)
                            .padding(horizontal = 16.dp, vertical = 20.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        Text(
                            text = "正在规划工作流...".loc,
                            color = colors.textMuted,
                            fontSize = 13.sp
                        )
                    }
                }
            } else {
                items(workstreamCards, key = { "ws_${it.id}" }) { card ->
                    val isExpanded = expandedWorkstreamIds.contains(card.id)
                    val (statusDot, statusText, statusTextColor) = when (card.state) {
                        WorkstreamBadgeState.DONE -> Triple(colors.accentGreen, "已完成".loc, colors.accentGreen)
                        WorkstreamBadgeState.RUNNING -> Triple(colors.accentBlue, "进行中".loc, colors.accentBlue)
                        WorkstreamBadgeState.ATTENTION -> Triple(colors.accentOrange, "待处理".loc, colors.accentOrange)
                        WorkstreamBadgeState.STANDBY -> Triple(colors.textMuted, "待命".loc, colors.textMuted)
                    }
                    val chipBg = if (isDark) Color(0xFF222736) else Color(0xFFF3F4F6)

                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(onyxRadius.cardShape)
                            .background(colors.surface)
                            .border(0.8.dp, colors.border, onyxRadius.cardShape)
                            .clickable(enabled = card.subtasks.size > 1) {
                                if (isExpanded) expandedWorkstreamIds.remove(card.id)
                                else expandedWorkstreamIds.add(card.id)
                            }
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Text(
                                text = card.title,
                                color = colors.textPrimary,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f)
                            )
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(7.dp)
                                        .clip(CircleShape)
                                        .background(statusDot)
                                )
                                Text(
                                    text = statusText,
                                    color = statusTextColor,
                                    fontSize = 13.sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    softWrap = false
                                )
                            }
                        }

                        if (card.owners.isNotEmpty()) {
                            FlowRow(
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                verticalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                card.owners.forEach { owner ->
                                    val convId = snap.members.firstOrNull {
                                        it.name.equals(owner, ignoreCase = true) ||
                                            (owner == "coordinator" && it.role.equals("coordinator", ignoreCase = true))
                                    }?.conversationId.orEmpty()
                                        .ifBlank { if (owner == "coordinator") snap.coordinatorId else "" }

                                    Row(
                                        modifier = Modifier
                                            .clip(onyxRadius.fieldShape)
                                            .background(chipBg)
                                            .then(
                                                if (convId.isNotBlank()) {
                                                    Modifier.clickable { onSelectConversation(convId, owner) }
                                                } else {
                                                    Modifier
                                                }
                                            )
                                            .padding(horizontal = 9.dp, vertical = 4.5.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(5.dp)
                                    ) {
                                        Icon(
                                            imageVector = iconForSwarmOwner(owner),
                                            contentDescription = null,
                                            tint = colors.textSecondary,
                                            modifier = Modifier.size(13.dp)
                                        )
                                        Text(
                                            text = owner,
                                            color = colors.textSecondary,
                                            fontSize = 12.sp,
                                            fontFamily = FontFamily.Monospace,
                                            fontWeight = FontWeight.Medium,
                                            maxLines = 1,
                                            softWrap = false
                                        )
                                    }
                                }
                            }
                        }

                        if (card.subtitle.isNotBlank() && !isExpanded) {
                            Text(
                                text = card.subtitle,
                                color = colors.textMuted,
                                fontSize = 12.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }

                        AnimatedVisibility(visible = isExpanded && card.subtasks.size > 1) {
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(top = 2.dp),
                                verticalArrangement = Arrangement.spacedBy(7.dp)
                            ) {
                                HorizontalDivider(thickness = 0.6.dp, color = colors.border)
                                card.subtasks.forEach { sub ->
                                    Row(
                                        modifier = Modifier.fillMaxWidth(),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                                    ) {
                                        val subDot = when (sub.state) {
                                            SwarmTaskBucketState.DONE -> colors.accentGreen
                                            SwarmTaskBucketState.RUNNING -> colors.accentBlue
                                            SwarmTaskBucketState.BLOCKED -> colors.accentOrange
                                            SwarmTaskBucketState.QUEUED -> colors.textMuted
                                        }
                                        if (sub.state == SwarmTaskBucketState.DONE) {
                                            Icon(
                                                imageVector = Icons.Default.Check,
                                                contentDescription = null,
                                                tint = colors.accentGreen,
                                                modifier = Modifier.size(13.dp)
                                            )
                                        } else {
                                            Box(
                                                modifier = Modifier
                                                    .size(6.dp)
                                                    .clip(CircleShape)
                                                    .background(subDot)
                                            )
                                        }
                                        Text(
                                            text = sub.title,
                                            color = if (sub.state == SwarmTaskBucketState.DONE) colors.textMuted else colors.textPrimary,
                                            fontSize = 13.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f)
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }

        // Fixed Bottom Feedback Composer Dock (navigationBarsPadding() + Onyx box + solid black send circle)
        SwarmFeedbackBottomDock(
            value = feedbackText,
            isSending = isSendingFeedback,
            onValueChange = onFeedbackChange,
            onSend = onSendFeedback
        )
    }
}

@Composable
private fun SwarmFeedbackBottomDock(
    value: String,
    isSending: Boolean,
    onValueChange: (String) -> Unit,
    onSend: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val isDark = colors.isDark
    val canSend = value.isNotBlank() && !isSending
    val fieldBg = if (isDark) Color(0xFF181C26) else Color(0xFFFAFAFA)
    val sendBg = if (canSend) colors.textPrimary else colors.textMuted.copy(alpha = 0.22f)
    val sendFg = if (canSend) {
        if (isDark) Color(0xFF0A0A0C) else Color.White
    } else {
        colors.textMuted
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .background(colors.surface)
            .navigationBarsPadding()
            .imePadding()
    ) {
        HorizontalDivider(thickness = 0.8.dp, color = colors.border)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 14.dp, vertical = 10.dp)
                .clip(onyxRadius.panelShape)
                .background(fieldBg)
                .border(0.9.dp, colors.border, onyxRadius.panelShape)
                .padding(start = 16.dp, end = 6.dp, top = 6.dp, bottom = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Box(
                modifier = Modifier
                    .weight(1f)
                    .padding(vertical = 4.dp),
                contentAlignment = Alignment.CenterStart
            ) {
                if (value.isEmpty()) {
                    Text(
                        text = "向协调员发送纠偏或补充指令...".loc,
                        color = colors.textMuted,
                        fontSize = 14.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
                BasicTextField(
                    value = value,
                    onValueChange = onValueChange,
                    textStyle = TextStyle(
                        color = colors.textPrimary,
                        fontSize = 14.sp,
                        lineHeight = 20.sp
                    ),
                    cursorBrush = SolidColor(colors.textPrimary),
                    maxLines = 4,
                    modifier = Modifier.fillMaxWidth()
                )
            }

            Box(
                modifier = Modifier
                    .size(36.dp)
                    .clip(CircleShape)
                    .background(sendBg)
                    .clickable(enabled = canSend, onClick = onSend),
                contentAlignment = Alignment.Center
            ) {
                if (isSending) {
                    CircularProgressIndicator(
                        color = sendFg,
                        strokeWidth = 2.dp,
                        modifier = Modifier.size(16.dp)
                    )
                } else {
                    Icon(
                        imageVector = Icons.Rounded.ArrowUpward,
                        contentDescription = "发送".loc,
                        tint = sendFg,
                        modifier = Modifier.size(18.dp)
                    )
                }
            }
        }
    }
}

private fun iconForSwarmOwner(owner: String): ImageVector {
    val lower = owner.lowercase()
    return when {
        lower == "coordinator" || lower.contains("coord") -> Icons.Outlined.Hub
        lower.contains("ios") || lower.contains("android") || lower.contains("mobile") -> Icons.Outlined.Smartphone
        lower.contains("web") || lower.contains("frontend") || lower.contains("ui") -> Icons.Outlined.Web
        lower.contains("verif") || lower.contains("test") || lower.contains("qa") || lower.contains("audit") -> Icons.Outlined.Verified
        else -> Icons.Outlined.Terminal
    }
}

private fun buildWorkstreamCards(synth: SwarmSynthesizedModel): List<WorkstreamCardModel> {
    if (synth.threads.isNotEmpty()) {
        return synth.threads.map { th ->
            val badge = when (th.state) {
                SwarmThreadState.DONE -> WorkstreamBadgeState.DONE
                SwarmThreadState.RUNNING -> WorkstreamBadgeState.RUNNING
                SwarmThreadState.NEEDS, SwarmThreadState.WAITING, SwarmThreadState.STUCK -> WorkstreamBadgeState.ATTENTION
                SwarmThreadState.QUEUED -> WorkstreamBadgeState.STANDBY
            }
            val owners = th.tasks.flatMap { it.owners }.distinct()
            WorkstreamCardModel(
                id = th.id,
                title = th.title,
                state = badge,
                owners = owners,
                subtitle = th.now.ifBlank { th.goal },
                subtasks = th.tasks
            )
        }
    }
    return synth.tasks.map { task ->
        val badge = when (task.state) {
            SwarmTaskBucketState.DONE -> WorkstreamBadgeState.DONE
            SwarmTaskBucketState.RUNNING -> WorkstreamBadgeState.RUNNING
            SwarmTaskBucketState.BLOCKED -> WorkstreamBadgeState.ATTENTION
            SwarmTaskBucketState.QUEUED -> WorkstreamBadgeState.STANDBY
        }
        WorkstreamCardModel(
            id = task.id,
            title = task.title,
            state = badge,
            owners = task.owners.distinct(),
            subtitle = task.waitingOn?.let { "等待 @%s".loc(it) } ?: (task.liveActivity ?: task.note),
            subtasks = listOf(task)
        )
    }
}

private fun buildAttentionSummary(snap: SwarmSnapshot, synth: SwarmSynthesizedModel): AttentionSummaryModel? {
    val lines = mutableListOf<String>()
    snap.view?.attention.orEmpty().forEach { att ->
        val t = att.title.trim()
        val w = att.why?.trim().orEmpty()
        val combined = when {
            t.isNotEmpty() && w.isNotEmpty() -> "$t · $w"
            t.isNotEmpty() -> t
            w.isNotEmpty() -> w
            else -> ""
        }
        if (combined.isNotEmpty()) lines.add(combined)
    }
    if (synth.stallText != null && synth.stallSeq != null) {
        lines.add("蜂群停滞 — %s".loc(synth.stallText))
    }
    if (lines.isEmpty()) {
        synth.tasks.filter { it.state == SwarmTaskBucketState.BLOCKED }.forEach { task ->
            val reason = task.waitingOn?.let { "等待 @%s".loc(it) } ?: task.note.ifBlank { "等待处理".loc }
            lines.add("${task.title} · $reason")
        }
    }
    if (lines.isEmpty() && synth.stuckCount > 0) {
        lines.add("%d 项卡住".loc(synth.stuckCount))
    }
    if (lines.isEmpty()) return null
    val count = maxOf(lines.size, snap.brief.attentionCount)
    val headline = "待确认 %1\$d 项 · %2\$s".loc(count, lines.first())
    return AttentionSummaryModel(
        count = count,
        headline = headline,
        detailLines = lines,
        targetTab = 1
    )
}

// MARK: - Module 2: Board Tab (Full-bleed Timeline + Load Earlier + Scroll-to-Bottom FAB)

@Composable
private fun SwarmBoardModule(
    snap: SwarmSnapshot,
    expandedSeqs: List<Int>,
    isLoadingEarlier: Boolean,
    onLoadEarlier: () -> Unit,
    onToggleExpand: (Int) -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val isDark = colors.isDark
    val haptic = LocalHapticFeedback.current
    val density = LocalDensity.current
    val coroutineScope = rememberCoroutineScope()

    val visibleMessages = remember(snap.messages) {
        snap.messages.filter { !it.text.startsWith("[channel]") }
    }

    if (visibleMessages.isEmpty()) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(colors.surface),
            contentAlignment = Alignment.Center
        ) {
            Text(
                text = "暂无协作留言".loc,
                color = colors.textMuted,
                fontSize = 14.sp
            )
        }
        return
    }

    val listState = rememberLazyListState()
    var hasInitialScrolled by remember(snap.cascadeId) { mutableStateOf(false) }
    LaunchedEffect(visibleMessages.size) {
        if (!hasInitialScrolled && visibleMessages.isNotEmpty()) {
            hasInitialScrolled = true
            val targetIdx = (if (snap.hasMoreBefore) 1 else 0) + visibleMessages.size
            listState.scrollToItem(targetIdx.coerceAtLeast(0))
        }
    }

    val bottomThresholdPx = remember(density) { with(density) { 64.dp.roundToPx() } }
    var scrollJob by remember { mutableStateOf<Job?>(null) }
    val showScrollToBottom by remember(bottomThresholdPx) {
        derivedStateOf {
            if (!listState.canScrollForward) return@derivedStateOf false
            val layoutInfo = listState.layoutInfo
            val totalItems = layoutInfo.totalItemsCount
            if (totalItems == 0) return@derivedStateOf false
            val lastVisible = layoutInfo.visibleItemsInfo.lastOrNull() ?: return@derivedStateOf false
            if (lastVisible.index >= totalItems - 1) return@derivedStateOf false
            if (lastVisible.index < totalItems - 2) return@derivedStateOf true
            val itemBottom = lastVisible.offset + lastVisible.size
            val viewportEnd = layoutInfo.viewportEndOffset - layoutInfo.afterContentPadding
            (itemBottom - viewportEnd) > bottomThresholdPx
        }
    }

    val navBarBottom = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(colors.surface)
    ) {
        LazyColumn(
            state = listState,
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(bottom = 24.dp + navBarBottom)
        ) {
            if (snap.hasMoreBefore) {
                item(key = "swarm-board-load-earlier") {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable(enabled = !isLoadingEarlier, onClick = onLoadEarlier)
                            .padding(vertical = 14.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            if (isLoadingEarlier) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(13.dp),
                                    strokeWidth = 1.8.dp,
                                    color = colors.textMuted
                                )
                            }
                            Text(
                                text = if (isLoadingEarlier) "正在加载更早消息...".loc else "加载更早消息".loc,
                                color = colors.textMuted,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium
                            )
                        }
                    }
                }
            }

            items(visibleMessages, key = { it.seq }) { msg ->
                SwarmBoardMessageItem(
                    msg = msg,
                    isExpanded = expandedSeqs.contains(msg.seq),
                    onToggleExpand = { onToggleExpand(msg.seq) }
                )
                HorizontalDivider(
                    modifier = Modifier.padding(horizontal = 16.dp),
                    thickness = 0.7.dp,
                    color = colors.border
                )
            }

            item(key = "swarm-board-tail-anchor") {
                Spacer(modifier = Modifier.height(1.dp))
            }
        }

        // Floating Circular Scroll-to-Bottom Button (bottom-right)
        AnimatedVisibility(
            visible = showScrollToBottom,
            enter = fadeIn(tween(180)) + scaleIn(tween(180), initialScale = 0.88f),
            exit = fadeOut(tween(150)) + scaleOut(tween(150), targetScale = 0.88f),
            modifier = Modifier
                .align(Alignment.BottomEnd)
                .navigationBarsPadding()
                .padding(end = 18.dp, bottom = 20.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(44.dp)
                    .shadow(
                        elevation = 4.dp,
                        shape = CircleShape,
                        ambientColor = Color.Black.copy(alpha = 0.16f),
                        spotColor = Color.Black.copy(alpha = 0.22f)
                    )
                    .clip(CircleShape)
                    .background(if (isDark) Color(0xFF1D2230) else Color.White)
                    .border(0.8.dp, colors.border, CircleShape)
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null
                    ) {
                        haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                        scrollJob?.cancel()
                        scrollJob = coroutineScope.launch {
                            val target = (listState.layoutInfo.totalItemsCount - 1).coerceAtLeast(0)
                            if (target > 0) {
                                listState.animateScrollToItem(target)
                                val settled = (listState.layoutInfo.totalItemsCount - 1).coerceAtLeast(0)
                                if (listState.canScrollForward && settled > 0) {
                                    listState.scrollToItem(settled)
                                }
                            }
                        }
                    },
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.Rounded.ArrowDownward,
                    contentDescription = "直达底部".loc,
                    tint = colors.textPrimary,
                    modifier = Modifier.size(20.dp)
                )
            }
        }
    }
}

private val LEADING_STATUS_TAG_REGEX = Regex("""^(\[[A-Za-z0-9_\-]{2,20}\])\s*""")
private val INLINE_BOARD_TOKEN_REGEX = Regex("""(@[A-Za-z0-9_\-\.]+|`[^`\n]+`|\*\*[^*\n]+\*\*)""")

private fun hasRichMarkdownStructure(text: String): Boolean {
    if (text.contains("```") || text.contains("~~~")) return true
    for (rawLine in text.lineSequence()) {
        val t = rawLine.trim()
        if (t.startsWith("# ") || t.startsWith("## ") || t.startsWith("### ") ||
            t.startsWith("- ") || t.startsWith("* ") || t.startsWith("> ") ||
            (t.startsWith("|") && t.endsWith("|"))
        ) {
            return true
        }
    }
    return false
}

internal fun buildSwarmBoardAnnotatedBody(
    text: String,
    colors: AppColors
): AnnotatedString {
    val isDark = colors.isDark
    val tagBg = colors.textPrimary
    val tagFg = if (isDark) Color(0xFF0A0A0C) else Color.White
    val mentionBg = if (isDark) Color(0xFF232836) else Color(0xFFF1F2F4)
    val mentionFg = colors.textPrimary
    val codeBg = if (isDark) Color(0xFF232836) else Color(0xFFF1F2F4)
    val codeFg = colors.textPrimary

    return buildAnnotatedString {
        var remaining = text.trim()
        val tagMatch = LEADING_STATUS_TAG_REGEX.find(remaining)
        if (tagMatch != null) {
            val badge = tagMatch.groupValues[1]
            withStyle(
                SpanStyle(
                    background = tagBg,
                    color = tagFg,
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.SemiBold,
                    fontSize = 12.sp
                )
            ) {
                append(" $badge ")
            }
            append(" ")
            remaining = remaining.substring(tagMatch.range.last + 1).trimStart()
        }

        var cursor = 0
        for (match in INLINE_BOARD_TOKEN_REGEX.findAll(remaining)) {
            val range = match.range
            if (range.first > cursor) {
                append(remaining.substring(cursor, range.first))
            }
            val token = match.value
            when {
                token.startsWith("@") -> {
                    withStyle(
                        SpanStyle(
                            background = mentionBg,
                            color = mentionFg,
                            fontFamily = FontFamily.Monospace,
                            fontWeight = FontWeight.Medium,
                            fontSize = 13.sp
                        )
                    ) {
                        append(" $token ")
                    }
                }
                token.startsWith("`") && token.endsWith("`") && token.length >= 2 -> {
                    val inner = token.substring(1, token.length - 1)
                    withStyle(
                        SpanStyle(
                            background = codeBg,
                            color = codeFg,
                            fontFamily = FontFamily.Monospace,
                            fontSize = 13.sp
                        )
                    ) {
                        append(" $inner ")
                    }
                }
                token.startsWith("**") && token.endsWith("**") && token.length >= 4 -> {
                    withStyle(SpanStyle(fontWeight = FontWeight.SemiBold, color = colors.textPrimary)) {
                        append(token.substring(2, token.length - 2))
                    }
                }
                else -> append(token)
            }
            cursor = range.last + 1
        }
        if (cursor < remaining.length) {
            append(remaining.substring(cursor))
        }
    }
}

@Composable
private fun SwarmBoardMessageItem(
    msg: SwarmBoardMessage,
    isExpanded: Boolean,
    onToggleExpand: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val isDark = colors.isDark
    val targetPillBg = if (isDark) Color(0xFF232836) else Color(0xFFF1F2F4)

    val targets = remember(msg) { extractTargets(msg) }
    val cleanBody = remember(msg, targets) {
        if (targets.isEmpty()) msg.text.trim() else stripLeadingMentions(msg.text).trim()
    }
    val useFullMarkdown = remember(cleanBody) { hasRichMarkdownStructure(cleanBody) }
    val needsClamp = remember(cleanBody) { needsSwarmBoardClamp(cleanBody) }
    val clockStr = remember(msg.time) { formatClock(msg.time) }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 14.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        // Route header: @sender -> @target   #seq  HH:mm
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(
                modifier = Modifier.weight(1f),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(5.dp)
            ) {
                Text(
                    text = "@${msg.agent}",
                    color = colors.textPrimary,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )

                if (targets.isNotEmpty()) {
                    Text(
                        text = "→",
                        color = colors.textMuted,
                        fontSize = 12.sp,
                        maxLines = 1,
                        softWrap = false
                    )
                    val shownTarget = targets.first()
                    Box(
                        modifier = Modifier
                            .clip(onyxRadius.microShape)
                            .background(targetPillBg)
                            .padding(horizontal = 8.dp, vertical = 2.dp)
                    ) {
                        Text(
                            text = "@$shownTarget",
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            fontFamily = FontFamily.Monospace,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            softWrap = false,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    if (targets.size > 1) {
                        Text(
                            text = "+${targets.size - 1}",
                            color = colors.textMuted,
                            fontSize = 12.sp,
                            style = OnyxType.tabular,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                }
            }

            Spacer(modifier = Modifier.width(8.dp))

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Text(
                    text = "#${msg.seq}",
                    color = colors.textMuted,
                    fontSize = 12.sp,
                    fontFamily = FontFamily.Monospace,
                    maxLines = 1,
                    softWrap = false
                )
                if (clockStr.isNotEmpty()) {
                    Text(
                        text = clockStr,
                        color = colors.textMuted,
                        fontSize = 12.sp,
                        style = OnyxType.tabular,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }
        }

        // Body content
        if (useFullMarkdown) {
            SwarmMarkdownBody(
                markdown = cleanBody,
                collapsed = needsClamp && !isExpanded,
                maxCollapsedHeight = 132.dp,
                fadeColor = colors.surface,
                scaleMultiplier = 0.92f,
                blockSpacing = 6.dp
            )
        } else {
            val annotated = remember(cleanBody, colors) {
                buildSwarmBoardAnnotatedBody(cleanBody, colors)
            }
            Text(
                text = annotated,
                color = colors.textPrimary,
                fontSize = 14.sp,
                lineHeight = 22.sp,
                maxLines = if (needsClamp && !isExpanded) 5 else Int.MAX_VALUE,
                overflow = TextOverflow.Ellipsis
            )
        }

        if (needsClamp) {
            Text(
                text = if (isExpanded) "收起".loc else "展开更多".loc,
                color = colors.accentBlue,
                fontSize = 12.sp,
                fontWeight = FontWeight.Medium,
                modifier = Modifier
                    .clickable(onClick = onToggleExpand)
                    .padding(top = 2.dp)
            )
        }
    }
}

// MARK: - Module 3: Members Tab (Summary Header + Minimal Onyx Member Cards)

@Composable
private fun SwarmMembersModule(
    snap: SwarmSnapshot,
    synth: SwarmSynthesizedModel,
    showRetired: Boolean,
    nudgingMembers: List<String>,
    onToggleRetired: () -> Unit,
    onNudge: (String) -> Unit,
    onSelectConversation: (conversationId: String, title: String) -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val taskMembers = remember(snap.members) {
        snap.members.filter { !it.roleWorker && !isRoleWorker(it.name, it.role) }
    }

    val liveMembers = remember(taskMembers, snap.messages) {
        taskMembers.filter { !it.killed }.sortedWith(
            compareBy<SwarmMemberInfo> {
                val isCoord = it.name.equals("coordinator", ignoreCase = true) || it.role.equals("coordinator", ignoreCase = true)
                when {
                    isCoord -> 0
                    it.status.equals("working", ignoreCase = true) -> 1
                    it.status.equals("error", ignoreCase = true) || it.status.equals("stuck", ignoreCase = true) -> 2
                    else -> 3
                }
            }.thenBy { it.name }
        )
    }

    val retiredMembers = remember(taskMembers) {
        taskMembers.filter { it.killed }.sortedBy { it.name }
    }

    val doneTagRegex = remember {
        Regex("""^(?:@[A-Za-z0-9_\-]+[\s,:–—\-]*)*(?:\*\*|\*|`|_)?\[done\]""", RegexOption.IGNORE_CASE)
    }

    fun isMemberDone(m: SwarmMemberInfo): Boolean {
        if (m.killed) return true
        if (m.status.equals("working", ignoreCase = true)) return false
        val lp = snap.messages.lastOrNull { it.agent.equals(m.name, ignoreCase = true) }
        return synth.finished || (lp != null && doneTagRegex.containsMatchIn(lp.text.trim()))
    }

    val workingCount = liveMembers.count { it.status.equals("working", ignoreCase = true) }
    val doneCount = liveMembers.count { !it.status.equals("working", ignoreCase = true) && isMemberDone(it) }
    val waitingCount = (liveMembers.size - workingCount - doneCount).coerceAtLeast(0)

    val statusSummaryText = remember(workingCount, waitingCount, doneCount, L10n.currentLang) {
        buildList {
            if (workingCount > 0) add("%d 工作中".loc(workingCount))
            if (waitingCount > 0) add("%d 等待".loc(waitingCount))
            if (doneCount > 0) add("%d 完成".loc(doneCount))
        }.joinToString(" · ").ifBlank { "0 工作中".loc }
    }

    val navBarBottom = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()

    LazyColumn(
        modifier = Modifier
            .fillMaxSize()
            .background(colors.background),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 14.dp, bottom = 20.dp + navBarBottom),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        // Active Members Summary Header
        item(key = "members_summary_header") {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(bottom = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                ) {
                    Text(
                        text = "活跃成员".loc,
                        color = colors.textMuted,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        softWrap = false
                    )
                    Text(
                        text = liveMembers.size.toString(),
                        color = colors.textMuted,
                        fontSize = 13.sp,
                        style = OnyxType.tabular,
                        maxLines = 1,
                        softWrap = false
                    )
                }

                Text(
                    text = statusSummaryText,
                    color = colors.textMuted,
                    fontSize = 12.sp,
                    maxLines = 1,
                    softWrap = false,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }

        if (liveMembers.isEmpty() && retiredMembers.isEmpty()) {
            item(key = "members_empty") {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(onyxRadius.cardShape)
                        .background(colors.surface)
                        .border(0.8.dp, colors.border, onyxRadius.cardShape)
                        .padding(vertical = 28.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = "暂无成员".loc,
                        color = colors.textMuted,
                        fontSize = 14.sp
                    )
                }
            }
        } else {
            items(liveMembers, key = { "live_${it.name}" }) { member ->
                SwarmMemberMinimalCard(
                    member = member,
                    snap = snap,
                    isDone = isMemberDone(member),
                    isNudging = nudgingMembers.contains(member.name),
                    onNudge = { onNudge(member.name) },
                    onView = {
                        if (member.conversationId.isNotBlank()) {
                            onSelectConversation(member.conversationId, member.name)
                        }
                    }
                )
            }

            if (retiredMembers.isNotEmpty()) {
                item(key = "members_retired_toggle") {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(onyxRadius.fieldShape)
                            .clickable(onClick = onToggleRetired)
                            .padding(vertical = 8.dp, horizontal = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Text(
                            text = "已退役".loc,
                            color = colors.textMuted,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.Medium
                        )
                        Text(
                            text = retiredMembers.size.toString(),
                            color = colors.textMuted,
                            fontSize = 12.sp,
                            style = OnyxType.tabular
                        )
                        Icon(
                            imageVector = if (showRetired) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                }

                if (showRetired) {
                    items(retiredMembers, key = { "retired_${it.name}" }) { member ->
                        SwarmMemberMinimalCard(
                            member = member,
                            snap = snap,
                            isDone = true,
                            isNudging = false,
                            onNudge = {},
                            onView = {
                                if (member.conversationId.isNotBlank()) {
                                    onSelectConversation(member.conversationId, member.name)
                                }
                            }
                        )
                    }
                }
            }
        }
    }
}

private fun formatSwarmModelShort(raw: String): String {
    val clean = raw.trim()
    if (clean.isEmpty()) return ""
    return com.antigravity.mobile.data.model.ModelDefaults.STATIC_DISPLAY_NAME_BY_ID[clean]
        ?: clean.replace(Regex("-(?:dropdown)$", RegexOption.IGNORE_CASE), "")
}

@Composable
private fun SwarmMemberMinimalCard(
    member: SwarmMemberInfo,
    snap: SwarmSnapshot,
    isDone: Boolean,
    isNudging: Boolean,
    onNudge: () -> Unit,
    onView: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val isDark = colors.isDark
    val isCoord = member.name.equals("coordinator", ignoreCase = true) || member.role.equals("coordinator", ignoreCase = true)
    val statusLower = member.status.lowercase()
    val isWorking = !member.killed && statusLower == "working"
    val isError = !member.killed && (statusLower == "error" || statusLower == "stuck")

    val dotColor = when {
        isError -> colors.accentRed
        isWorking -> colors.accentBlue
        isDone -> colors.accentGreen
        else -> colors.textMuted
    }
    val roleLabel = when {
        isCoord -> "协调员".loc
        member.killed -> "已退役".loc
        else -> "执行员".loc
    }
    val chipBg = if (isDark) Color(0xFF222736) else Color(0xFFF3F4F6)

    val lastPost = remember(snap.messages, member.name) {
        snap.messages.lastOrNull { it.agent.equals(member.name, ignoreCase = true) }
    }
    val modelShort = remember(member.model) { formatSwarmModelShort(member.model) }
    val activityLine = remember(member.lastActivity, lastPost, isWorking, isError) {
        val liveAct = member.lastActivity?.trim().orEmpty()
        val isGenericWait = liveAct.contains("swarm_wait")
        val detail = when {
            (isWorking || isError) && liveAct.isNotEmpty() && !isGenericWait -> liveAct
            lastPost != null -> stripLeadingMentions(lastPost.text)
                .replace(Regex("\\s+"), " ")
                .trim()
            liveAct.isNotEmpty() && !isGenericWait -> liveAct
            else -> ""
        }
        listOfNotNull(
            modelShort.takeIf { it.isNotBlank() },
            detail.takeIf { it.isNotBlank() }
        ).joinToString(" · ")
    }
    val timeLabel = remember(lastPost?.time, member.waitSince) {
        formatClock(lastPost?.time ?: member.waitSince.orEmpty())
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(onyxRadius.cardShape)
            .background(colors.surface)
            .border(0.8.dp, colors.border, onyxRadius.cardShape)
            .padding(horizontal = 14.dp, vertical = 13.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        // Row 1: status dot + monospace name + role pill + Nudge button + View button
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(
                modifier = Modifier.weight(1f),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(7.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(7.dp)
                        .clip(CircleShape)
                        .background(dotColor)
                )
                Text(
                    text = member.name,
                    color = if (member.killed) colors.textMuted else colors.textPrimary,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                Box(
                    modifier = Modifier
                        .clip(onyxRadius.microShape)
                        .background(chipBg)
                        .padding(horizontal = 6.dp, vertical = 2.dp)
                ) {
                    Text(
                        text = roleLabel,
                        color = colors.textMuted,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }

            Spacer(modifier = Modifier.width(8.dp))

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                if (!member.killed) {
                    Row(
                        modifier = Modifier
                            .clip(onyxRadius.fieldShape)
                            .background(chipBg)
                            .border(0.6.dp, colors.border, onyxRadius.fieldShape)
                            .clickable(enabled = !isNudging, onClick = onNudge)
                            .padding(horizontal = 8.dp, vertical = 5.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        if (isNudging) {
                            CircularProgressIndicator(
                                color = colors.textPrimary,
                                strokeWidth = 1.6.dp,
                                modifier = Modifier.size(12.dp)
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Outlined.Notifications,
                                contentDescription = null,
                                tint = colors.textPrimary,
                                modifier = Modifier.size(13.dp)
                            )
                        }
                        Text(
                            text = "唤醒".loc,
                            color = colors.textPrimary,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                }

                if (member.conversationId.isNotBlank()) {
                    Row(
                        modifier = Modifier
                            .clip(onyxRadius.fieldShape)
                            .background(chipBg)
                            .border(0.6.dp, colors.border, onyxRadius.fieldShape)
                            .clickable(onClick = onView)
                            .padding(start = 9.dp, end = 6.dp, top = 5.dp, bottom = 5.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(1.dp)
                    ) {
                        Text(
                            text = "查看".loc,
                            color = colors.textPrimary,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium,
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

        // Row 2: model + activity summary on left, right-aligned clock
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = activityLine.ifBlank { "等待指令".loc },
                color = colors.textMuted,
                fontSize = 13.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f)
            )
            if (timeLabel.isNotEmpty()) {
                Spacer(modifier = Modifier.width(10.dp))
                Text(
                    text = timeLabel,
                    color = colors.textMuted,
                    fontSize = 12.sp,
                    style = OnyxType.tabular,
                    maxLines = 1,
                    softWrap = false
                )
            }
        }
    }
}
