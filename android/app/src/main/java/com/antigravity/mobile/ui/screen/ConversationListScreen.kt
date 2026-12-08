package com.antigravity.mobile.ui.screen

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.layout
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalHapticFeedback
import com.antigravity.mobile.data.model.GatewayProfile
import com.antigravity.mobile.data.service.GatewayProfileStore
import com.antigravity.mobile.data.service.GatewaySwitcher
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.draggable
import androidx.compose.foundation.gestures.rememberDraggableState
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.*
import androidx.compose.ui.res.painterResource
import com.antigravity.mobile.R
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.AppUpdateInstaller
import com.antigravity.mobile.data.service.AppUpdateState
import com.antigravity.mobile.data.service.cloneGitHubRepo
import com.antigravity.mobile.data.service.createProjectWorkspace
import com.antigravity.mobile.data.service.createWorktreeSession
import com.antigravity.mobile.ui.util.rememberHaptic
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.DriveFileMove
import androidx.compose.material.icons.automirrored.outlined.LiveHelp
import androidx.compose.material.icons.filled.*
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.pulltorefresh.rememberPullToRefreshState
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalTextToolbar
import androidx.compose.ui.text.PlatformTextStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.zIndex
import kotlinx.coroutines.launch
import kotlin.math.roundToInt
import com.antigravity.mobile.data.model.CockpitQuotaResponse
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationProjectMatcher
import com.antigravity.mobile.data.model.HomeTabIds
import com.antigravity.mobile.data.model.HomeTasksPartition
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.data.model.ProjectTreeGroup
import com.antigravity.mobile.data.model.buildProjectTreeGroups
import com.antigravity.mobile.ui.components.*
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.theme.OnyxType
import androidx.compose.ui.unit.em
import com.antigravity.mobile.ui.viewmodel.ConversationListUiState
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel
import com.antigravity.mobile.ui.viewmodel.WorkspaceFilter
import com.antigravity.mobile.ui.viewmodel.WorkspaceFilterOption

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
fun ConversationListScreen(
    viewModel: ConversationListViewModel,
    onSelectConversation: (cascadeId: String, title: String, isNew: Boolean, isUnread: Boolean, status: com.antigravity.mobile.data.model.ConversationStatus, lastModifiedTime: String?) -> Unit,
    onNavigateToPair: () -> Unit,
    modifier: Modifier = Modifier,
    dismissModalsTrigger: Int = 0,
    openQuotaRequested: Boolean = false,
    onConsumeOpenQuota: () -> Unit = {},
    onSelectSideQuestionFromSearch: ((parentId: String, sideId: String, sideTitle: String, lastModifiedTime: String?) -> Unit)? = null,
    onAddGateway: () -> Unit = {},
    isSidebarMode: Boolean = false,
    selectedConversationId: String? = null
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    val searchQuery by viewModel.searchQuery.collectAsStateWithLifecycle()
    val expandedBranchParentIds by viewModel.expandedBranchParentIds.collectAsStateWithLifecycle()
    val searchCollapsedBranchParentIds by viewModel.searchCollapsedBranchParentIds.collectAsStateWithLifecycle()
    val manuallyCollapsedActionBranchParentIds by viewModel.manuallyCollapsedActionBranchParentIds.collectAsStateWithLifecycle()
    val selectedWorkspaceFilter by viewModel.selectedWorkspaceFilter.collectAsStateWithLifecycle()
    val workspaceFilterOptions by viewModel.workspaceFilterOptions.collectAsStateWithLifecycle()
    val totalVisibleCount by viewModel.totalVisibleCount.collectAsStateWithLifecycle()
    val archivedCount by viewModel.archivedCount.collectAsStateWithLifecycle()
    val workspaceTotalCount by viewModel.workspaceTotalCount.collectAsStateWithLifecycle()
    val hiddenPendingApprovalCount by viewModel.hiddenPendingApprovalCount.collectAsStateWithLifecycle()
    val contentResults by viewModel.contentResults.collectAsStateWithLifecycle()
    val compat by com.antigravity.mobile.data.model.GatewayCompatStore.state.collectAsStateWithLifecycle()
    val linkSnapshot by viewModel.linkSnapshot.collectAsStateWithLifecycle()
    val isSearchingContent by viewModel.isSearchingContent.collectAsStateWithLifecycle()
    val quotaData by viewModel.quotaData.collectAsStateWithLifecycle()
    val isRefreshingQuota by viewModel.isRefreshingQuota.collectAsStateWithLifecycle()
    val tokenHistory by viewModel.tokenHistory.collectAsStateWithLifecycle()
    val isLoadingTokenHistory by viewModel.isLoadingTokenHistory.collectAsStateWithLifecycle()
    val globalBackgroundTasks by viewModel.globalBackgroundTasks.collectAsStateWithLifecycle()
    val projects by viewModel.projects.collectAsStateWithLifecycle()
    val isLoadingProjects by viewModel.isLoadingProjects.collectAsStateWithLifecycle()
    val projectsError by viewModel.projectsError.collectAsStateWithLifecycle()
    val showWeeklyPaceCursor by viewModel.prefs.weeklyPaceCursorFlow.collectAsStateWithLifecycle()
    val selectedQuotaBucket by viewModel.prefs.selectedQuotaBucketFlow.collectAsStateWithLifecycle()
    val isEmailMasked by viewModel.prefs.cockpitEmailMaskedFlow.collectAsStateWithLifecycle()
    val conversationSortOrder by viewModel.prefs.conversationSortOrderFlow.collectAsStateWithLifecycle()
    val completedTaskDismissMinutes by viewModel.prefs.completedTaskDismissMinutesFlow.collectAsStateWithLifecycle()
    val clickedCompletedAt by viewModel.clickedCompletedAt.collectAsStateWithLifecycle()
    var taskClockNowMs by remember { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(completedTaskDismissMinutes, clickedCompletedAt) {
        taskClockNowMs = System.currentTimeMillis()
        if (completedTaskDismissMinutes > 0) {
            while (true) {
                kotlinx.coroutines.delay(15_000L)
                taskClockNowMs = System.currentTimeMillis()
            }
        }
    }
    val textToolbar = LocalTextToolbar.current
    val screenContext = LocalContext.current
    val appUpdateState by AppUpdateInstaller.state.collectAsStateWithLifecycle()
    val hasPendingAppUpdate = AppUpdateInstaller.isSupported && (
        appUpdateState is AppUpdateState.Available ||
            appUpdateState is AppUpdateState.ReadyToInstall ||
            appUpdateState is AppUpdateState.NeedsInstallPermission
        )
    LaunchedEffect(Unit) {
        com.antigravity.mobile.data.service.DiagnosticLogStore.setCurrentScreen("ConversationList")
        textToolbar.hide()
        com.antigravity.mobile.data.service.DiscoveryTooltipManager.ensureFirstLaunchRecorded(screenContext)
        if (AppUpdateInstaller.isSupported) {
            AppUpdateInstaller.checkInBackgroundIfNeeded(screenContext)
        }
    }

    var showQuotaSheet by remember { mutableStateOf(false) }
    var showBackgroundTasksSheet by remember { mutableStateOf(false) }
    var toolsSheetInitialTab by remember { mutableStateOf(McpSkillsTab.TASKS) }
    var homeTab by rememberSaveable { mutableStateOf(HomeTabIds.normalize(viewModel.prefs.homeTab)) }
    LaunchedEffect(homeTab) {
        val normalized = HomeTabIds.normalize(homeTab)
        if (normalized != homeTab) {
            homeTab = normalized
        }
        if (viewModel.prefs.homeTab != normalized) {
            viewModel.prefs.homeTab = normalized
        }
        if (normalized == HomeTabIds.PROJECTS && projects.isEmpty() && !isLoadingProjects && viewModel.prefs.isPaired()) {
            viewModel.loadProjects()
        }
    }
    var collapsedProjectKeys by remember { mutableStateOf(setOf<String>()) }
    var expandedMoreProjectKeys by remember { mutableStateOf(setOf<String>()) }
    var showNewConvSheet by remember { mutableStateOf(false) }
    var newConvSheetInitialSubPage by remember { mutableIntStateOf(0) }
    var showSettingsSheet by remember { mutableStateOf(false) }
    var showSearchBar by rememberSaveable { mutableStateOf(searchQuery.isNotEmpty()) }
    var showSortFilterMenu by remember { mutableStateOf(false) }
    var showLanguageMenu by remember { mutableStateOf(false) }
    val searchFocusRequester = remember { FocusRequester() }
    val focusManager = LocalFocusManager.current
    val currentAppLanguage by viewModel.prefs.appLanguageFlow.collectAsStateWithLifecycle()
    var firstCardWorkspaceIconBoundsInRoot by remember { mutableStateOf(Rect.Zero) }
    var showWorkspaceFilterTip by remember { mutableStateOf(false) }
    val p3Scope = rememberCoroutineScope()

    var easterEggTapCount by remember { mutableIntStateOf(0) }
    var lastEasterEggTapTime by remember { mutableLongStateOf(0L) }
    var showEasterEgg by remember { mutableStateOf(false) }
    val haptic = rememberHaptic()

    val handleEasterEggTap: () -> Unit = {
        if (!showEasterEgg) {
            val now = System.currentTimeMillis()
            if (now - lastEasterEggTapTime > 2000L) {
                easterEggTapCount = 1
            } else {
                easterEggTapCount++
            }
            lastEasterEggTapTime = now
            haptic.light()

            if (easterEggTapCount >= 10) {
                easterEggTapCount = 0
                haptic.success()
                showEasterEgg = true
            }
        }
    }

    var renamingItem by remember { mutableStateOf<ConversationItem?>(null) }
    var renameText by remember { mutableStateOf("") }
    var deletingItem by remember { mutableStateOf<ConversationItem?>(null) }
    var pinningItem by remember { mutableStateOf<ConversationItem?>(null) }
    var archivingItem by remember { mutableStateOf<ConversationItem?>(null) }
    var longPressedItem by remember { mutableStateOf<ConversationItem?>(null) }
    var movingProjectItem by remember { mutableStateOf<ConversationItem?>(null) }
    var swipedConversationId by remember { mutableStateOf<String?>(null) }
    var editingAliasProject by remember { mutableStateOf<ProjectItem?>(null) }
    var aliasInputText by remember { mutableStateOf("") }

    val gwStore = remember { GatewayProfileStore.sharedOrNull() }
    val emptyProfilesFlow = remember { kotlinx.coroutines.flow.MutableStateFlow<List<GatewayProfile>>(emptyList()) }
    val emptyActiveIdFlow = remember { kotlinx.coroutines.flow.MutableStateFlow<String?>(null) }
    val emptySummariesFlow = remember { kotlinx.coroutines.flow.MutableStateFlow<Map<String, com.antigravity.mobile.data.model.GatewaySummarySnapshot>>(emptyMap()) }
    val gatewayProfiles by (gwStore?.profilesFlow ?: emptyProfilesFlow).collectAsStateWithLifecycle()
    val activeGatewayId by (gwStore?.activeProfileIdFlow ?: emptyActiveIdFlow).collectAsStateWithLifecycle()
    val gatewaySummaries by (gwStore?.summariesFlow ?: emptySummariesFlow).collectAsStateWithLifecycle()
    val switchBannerText by GatewaySwitcher.switchBannerText.collectAsStateWithLifecycle()
    var copyToastMessage by remember { mutableStateOf<String?>(null) }
    var copyToastToken by remember { mutableIntStateOf(0) }
    LaunchedEffect(copyToastToken) {
        if (copyToastToken > 0) {
            kotlinx.coroutines.delay(1600L)
            copyToastMessage = null
        }
    }
    val gatewayPickerState = remember { GatewaySlidePickerState() }
    var inlineTitleBounds by remember { mutableStateOf(Rect.Zero) }
    var inlineTitleDragOffsetPx by remember { mutableFloatStateOf(0f) }
    val animatedInlineDragX by animateFloatAsState(
        targetValue = inlineTitleDragOffsetPx,
        animationSpec = spring(dampingRatio = 0.72f, stiffness = Spring.StiffnessMedium),
        label = "inlineTitleDragX"
    )
    var renamingGateway by remember { mutableStateOf<GatewayProfile?>(null) }
    var renameGatewayText by remember { mutableStateOf("") }
    var removingGateway by remember { mutableStateOf<GatewayProfile?>(null) }

    val activeGateway = remember(gatewayProfiles, activeGatewayId) {
        gatewayProfiles.firstOrNull { it.id == activeGatewayId } ?: gatewayProfiles.firstOrNull()
    }
    val hasMultipleGateways = gatewayProfiles.size > 1
    val hasInactivePendingAction = remember(gatewayProfiles, activeGatewayId, gatewaySummaries) {
        val aid = activeGateway?.id
        gatewayProfiles.size > 1 && gatewaySummaries.any { (pid, snap) ->
            pid != aid && snap.actionCount > 0
        }
    }

    val handleSelectGatewayProfile: (GatewayProfile) -> Unit = { profile ->
        val convs = (uiState as? ConversationListUiState.Success)?.conversations
        GatewaySwitcher.switchTo(
            profileId = profile.id,
            currentConversations = convs,
            showToast = true
        )
    }

    val handleHorizontalCycleGateway: (Int) -> Unit = { step ->
        swipedConversationId = null
        val convs = (uiState as? ConversationListUiState.Success)?.conversations
        GatewaySwitcher.cycle(
            step = step,
            currentConversations = convs,
            showToast = true
        )
    }

    val handleHeroLongPressOpened: () -> Unit = {
        swipedConversationId = null
        val convs = (uiState as? ConversationListUiState.Success)?.conversations
        if (convs != null) {
            gwStore?.updateActiveSummary(convs)
        }
        gwStore?.refreshInactiveSummaries(force = false, minIntervalMs = 8_000L)
    }

    val density = LocalDensity.current
    val handleCollapsedTitleTap: () -> Unit = {
        if (hasMultipleGateways && viewModel.prefs.isPaired()) {
            if (gatewayPickerState.isPresented) {
                gatewayPickerState.dismiss()
            } else {
                haptic.light()
                handleHeroLongPressOpened()
                val anchor = if (inlineTitleBounds != Rect.Zero) {
                    inlineTitleBounds
                } else {
                    val cx = gatewayPickerState.containerSize.width / 2f
                    val topPx = with(density) { 52.dp.toPx() }
                    Rect(cx - 80f, topPx - 32f, cx + 80f, topPx)
                }
                gatewayPickerState.openInteractive(anchor, centered = true)
            }
        } else {
            handleEasterEggTap()
        }
    }

    var lastSeenDismissTrigger by remember { mutableIntStateOf(dismissModalsTrigger) }
    val dismissHomeDiscoveryTooltips: () -> Unit = {
        showWorkspaceFilterTip = false
    }
    val selectConversationSortOrder: (String) -> Unit = { targetOrder ->
        dismissHomeDiscoveryTooltips()
        if (viewModel.prefs.conversationSortOrder != targetOrder) {
            haptic.light()
            viewModel.prefs.conversationSortOrder = targetOrder
        }
    }
    val hasBlockingHomeOverlay = showSettingsSheet ||
        showNewConvSheet ||
        showQuotaSheet ||
        showBackgroundTasksSheet ||
        showEasterEgg ||
        gatewayPickerState.isPresented ||
        renamingItem != null ||
        deletingItem != null ||
        pinningItem != null ||
        archivingItem != null ||
        longPressedItem != null ||
        movingProjectItem != null ||
        showSortFilterMenu ||
        showLanguageMenu
    val successConversationCount = (uiState as? ConversationListUiState.Success)?.conversations?.size ?: 0
    LaunchedEffect(
        successConversationCount > 0,
        searchQuery.isEmpty(),
        selectedWorkspaceFilter == null,
        hasBlockingHomeOverlay,
        firstCardWorkspaceIconBoundsInRoot.width > 0f
    ) {
        if (hasBlockingHomeOverlay || searchQuery.isNotEmpty() || selectedWorkspaceFilter != null) {
            dismissHomeDiscoveryTooltips()
            return@LaunchedEffect
        }
        if (successConversationCount <= 0 || !viewModel.prefs.isPaired()) return@LaunchedEffect
        // 晚于首卡滑动提示动画（700ms）触发，确保单次会话严格错峰不重叠
        kotlinx.coroutines.delay(950L)
        if (hasBlockingHomeOverlay || searchQuery.isNotEmpty() || selectedWorkspaceFilter != null) {
            return@LaunchedEffect
        }
        val canShowWs = com.antigravity.mobile.data.service.DiscoveryTooltipManager.canShowWorkspaceFilterTip(screenContext) &&
            firstCardWorkspaceIconBoundsInRoot.width > 0f &&
            firstCardWorkspaceIconBoundsInRoot.top > 120f
        if (canShowWs) {
            com.antigravity.mobile.data.service.DiscoveryTooltipManager.markWorkspaceFilterTipSeen(
                context = screenContext,
                markSessionShown = true
            )
            showWorkspaceFilterTip = true
            kotlinx.coroutines.delay(5500L)
            showWorkspaceFilterTip = false
        }
    }
    LaunchedEffect(dismissModalsTrigger) {
        if (dismissModalsTrigger != lastSeenDismissTrigger) {
            lastSeenDismissTrigger = dismissModalsTrigger
            dismissHomeDiscoveryTooltips()
            gatewayPickerState.dismiss()
            renamingGateway = null
            removingGateway = null
            showQuotaSheet = false
            showBackgroundTasksSheet = false
            showNewConvSheet = false
            showSettingsSheet = false
            showEasterEgg = false
            renamingItem = null
            deletingItem = null
            pinningItem = null
            archivingItem = null
            longPressedItem = null
            movingProjectItem = null
            editingAliasProject = null
            showSortFilterMenu = false
            showLanguageMenu = false
        }
    }
    LaunchedEffect(openQuotaRequested) {
        if (openQuotaRequested) {
            onConsumeOpenQuota()
            showBackgroundTasksSheet = false
            showNewConvSheet = false
            showSettingsSheet = false
            showEasterEgg = false
            renamingItem = null
            deletingItem = null
            pinningItem = null
            archivingItem = null
            longPressedItem = null
            movingProjectItem = null
            editingAliasProject = null
            showSortFilterMenu = false
            showLanguageMenu = false
            showQuotaSheet = true
            viewModel.loadQuotas()
        }
    }

    val colors = AntigravityTheme.colors
    val screenRadius = LocalOnyxRadius.current
    val isRefreshing by viewModel.isRefreshing.collectAsStateWithLifecycle()
    val pullRefreshState = rememberPullToRefreshState()
    var refreshTriggerToken by remember { mutableIntStateOf(0) }
    val listState = rememberLazyListState()
    val coroutineScope = rememberCoroutineScope()
    var previousSearchQuery by rememberSaveable { mutableStateOf(searchQuery) }
    var previousFilterKey by rememberSaveable { mutableStateOf(selectedWorkspaceFilter?.let { when { it.isPureChat -> "__chat__"; it.isStarred -> "__starred__"; it.isArchived -> "__archived__"; else -> "ws:${it.displayName}" } }) }

    // 仅在搜索词真正发生变化时回到顶部，避免从详情页返回重建组合后把已恢复的列表滚动位置重置回 0
    LaunchedEffect(searchQuery) {
        swipedConversationId = null
        if (searchQuery != previousSearchQuery) {
            previousSearchQuery = searchQuery
            if (listState.firstVisibleItemIndex > 0 || listState.firstVisibleItemScrollOffset > 0) {
                listState.scrollToItem(0)
            }
        }
    }

    LaunchedEffect(selectedWorkspaceFilter) {
        swipedConversationId = null
        val currentKey = selectedWorkspaceFilter?.let { when { it.isPureChat -> "__chat__"; it.isStarred -> "__starred__"; it.isArchived -> "__archived__"; else -> "ws:${it.displayName}" } }
        if (currentKey != previousFilterKey) {
            previousFilterKey = currentKey
            if (listState.firstVisibleItemIndex > 0 || listState.firstVisibleItemScrollOffset > 0) {
                listState.scrollToItem(0)
            }
        }
    }

    LaunchedEffect(uiState) {
        swipedConversationId = null
    }

    var previousActiveGatewayId by rememberSaveable { mutableStateOf(activeGatewayId) }
    LaunchedEffect(activeGatewayId) {
        if (activeGatewayId != previousActiveGatewayId) {
            val hadPrevious = previousActiveGatewayId != null
            previousActiveGatewayId = activeGatewayId
            if (hadPrevious && (listState.firstVisibleItemIndex > 0 || listState.firstVisibleItemScrollOffset > 0)) {
                listState.scrollToItem(0)
            }
        }
    }

    val lifecycleOwner = androidx.lifecycle.compose.LocalLifecycleOwner.current
    DisposableEffect(lifecycleOwner) {
        val observer = androidx.lifecycle.LifecycleEventObserver { _, event ->
            when (event) {
                androidx.lifecycle.Lifecycle.Event.ON_START, androidx.lifecycle.Lifecycle.Event.ON_RESUME -> {
                    taskClockNowMs = System.currentTimeMillis()
                    viewModel.startAutoRefresh()
                    // Don't trust an old green dot after the app was suspended.
                    viewModel.reconnectEventsIfStale()
                    viewModel.syncUIPrefsFromGateway(force = false)
                    gwStore?.refreshInactiveSummaries(force = false, minIntervalMs = 45_000L)
                }
                androidx.lifecycle.Lifecycle.Event.ON_STOP, androidx.lifecycle.Lifecycle.Event.ON_PAUSE -> {
                    viewModel.stopAutoRefresh()
                }
                else -> {}
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose {
            lifecycleOwner.lifecycle.removeObserver(observer)
            viewModel.stopAutoRefresh()
        }
    }

    LaunchedEffect(Unit) {
        if (projects.isEmpty()) {
            viewModel.loadProjects()
        }
    }



    val horizontalPad = if (isSidebarMode) 10.dp else 14.dp
    val normalizedHomeTab = HomeTabIds.normalize(homeTab)
    val currentConversations = (uiState as? ConversationListUiState.Success)?.conversations.orEmpty()
    val taskPartition = remember(
        currentConversations,
        completedTaskDismissMinutes,
        taskClockNowMs,
        clickedCompletedAt
    ) {
        HomeTasksPartition.from(
            conversations = currentConversations,
            completedTaskDismissMinutes = completedTaskDismissMinutes,
            nowMs = taskClockNowMs,
            clickedCompletedAt = clickedCompletedAt
        )
    }
    val headerTaskCount = taskPartition.totalCount
    val headerProjectCount = remember(currentConversations, projects) {
        buildProjectTreeGroups(currentConversations, projects).size
    }
    val openNewConversationFlow: () -> Unit = {
        swipedConversationId = null
        val activeFilter = selectedWorkspaceFilter
        val directProject = activeFilter?.let { viewModel.resolveProjectForFilter(it) }
        if (directProject != null) {
            haptic.light()
            val draftSession = viewModel.createLocalDraftSession(directProject)
            val title = if (directProject.isPureChat) "新对话".loc else directProject.displayName
            onSelectConversation(draftSession.id, title, true, false, com.antigravity.mobile.data.model.ConversationStatus.IDLE, null)
        } else {
            newConvSheetInitialSubPage = 0
            viewModel.loadProjects()
            showNewConvSheet = true
        }
    }
    val openAddOrOpenProjectFlow: () -> Unit = {
        swipedConversationId = null
        newConvSheetInitialSubPage = 2
        viewModel.loadProjects()
        showNewConvSheet = true
    }

    LaunchedEffect(showSearchBar) {
        if (showSearchBar) {
            kotlinx.coroutines.delay(60L)
            runCatching { searchFocusRequester.requestFocus() }
        } else {
            focusManager.clearFocus()
        }
    }

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(colors.background)
            .onSizeChanged { gatewayPickerState.containerSize = it }
    ) {
        Column(modifier = Modifier.fillMaxSize()) {
            // 1. Three-Row Compact Solid-Surface Top Chrome (1:1 Stitch agy-mobile-home-v2-compact)
            CompactHomeTopChrome(
                isSidebarMode = isSidebarMode,
                horizontalPad = horizontalPad,
                isPaired = viewModel.prefs.isPaired(),
                hasMultipleGateways = hasMultipleGateways,
                activeGateway = activeGateway,
                hasInactivePendingAction = hasInactivePendingAction,
                gatewayPickerState = gatewayPickerState,
                inlineTitleBounds = inlineTitleBounds,
                onInlineTitleBoundsChanged = { inlineTitleBounds = it },
                animatedInlineDragX = animatedInlineDragX,
                gatewayProfiles = gatewayProfiles,
                onInlineTitleHorizontalDragOffsetChanged = { inlineTitleDragOffsetPx = it },
                onHorizontalCycleGateway = handleHorizontalCycleGateway,
                onCollapsedTitleTap = handleCollapsedTitleTap,
                onHeroLongPressOpened = handleHeroLongPressOpened,
                onSelectGatewayProfile = handleSelectGatewayProfile,
                onAddGateway = onAddGateway,
                quotaData = quotaData,
                selectedQuotaBucket = selectedQuotaBucket,
                linkSnapshot = linkSnapshot,
                onQuotaTap = {
                    dismissHomeDiscoveryTooltips()
                    swipedConversationId = null
                    showQuotaSheet = true
                    viewModel.loadQuotas()
                },
                backgroundTaskCount = globalBackgroundTasks.size,
                onBackgroundTasksTap = {
                    dismissHomeDiscoveryTooltips()
                    swipedConversationId = null
                    toolsSheetInitialTab = McpSkillsTab.TASKS
                    showBackgroundTasksSheet = true
                },
                onNewConversationClick = openNewConversationFlow,
                onNewConversationLongClick = {
                    swipedConversationId = null
                    haptic.medium()
                    val draftSession = viewModel.createLocalDraftSession(ProjectItem.PURE_CHAT)
                    onSelectConversation(draftSession.id, "新对话".loc, true, false, com.antigravity.mobile.data.model.ConversationStatus.IDLE, null)
                },
                onOpenAutomationsTap = {
                    dismissHomeDiscoveryTooltips()
                    swipedConversationId = null
                    toolsSheetInitialTab = McpSkillsTab.AUTOMATIONS
                    showBackgroundTasksSheet = true
                },
                onOpenSkillsTap = {
                    dismissHomeDiscoveryTooltips()
                    swipedConversationId = null
                    toolsSheetInitialTab = McpSkillsTab.MCP
                    showBackgroundTasksSheet = true
                },
                normalizedHomeTab = normalizedHomeTab,
                tasksTabCount = headerTaskCount,
                projectsTabCount = headerProjectCount,
                onSelectHomeTab = { nextTab ->
                    dismissHomeDiscoveryTooltips()
                    swipedConversationId = null
                    val normalized = HomeTabIds.normalize(nextTab)
                    if (selectedWorkspaceFilter != null) {
                        viewModel.clearWorkspaceFilter()
                    }
                    homeTab = normalized
                    viewModel.prefs.homeTab = normalized
                },
                isSearchExpanded = showSearchBar || searchQuery.isNotEmpty(),
                onToggleSearch = {
                    dismissHomeDiscoveryTooltips()
                    swipedConversationId = null
                    if (showSearchBar || searchQuery.isNotEmpty()) {
                        showSearchBar = false
                        if (searchQuery.isNotEmpty()) {
                            viewModel.onSearchQueryChanged("")
                        }
                    } else {
                        showSearchBar = true
                    }
                },
                showSortFilterMenu = showSortFilterMenu,
                onSortFilterMenuExpandedChange = { expanded ->
                    dismissHomeDiscoveryTooltips()
                    swipedConversationId = null
                    showSortFilterMenu = expanded
                },
                selectedWorkspaceFilter = selectedWorkspaceFilter,
                workspaceFilterOptions = workspaceFilterOptions,
                totalVisibleCount = totalVisibleCount,
                archivedCount = archivedCount,
                conversationSortOrder = conversationSortOrder,
                onSelectSortOrder = selectConversationSortOrder,
                onSelectWorkspaceFilter = { filter ->
                    dismissHomeDiscoveryTooltips()
                    com.antigravity.mobile.data.service.DiscoveryTooltipManager.markWorkspaceFilterTipSeen(screenContext)
                    swipedConversationId = null
                    haptic.light()
                    viewModel.selectWorkspaceFilter(filter)
                },
                onClearWorkspaceFilter = {
                    dismissHomeDiscoveryTooltips()
                    swipedConversationId = null
                    haptic.light()
                    viewModel.clearWorkspaceFilter()
                },
                onOpenOrCreateProjectWorkspace = openAddOrOpenProjectFlow
            )

            // Expandable Compact Search Bar (toggled by Row 3 [Search] icon)
            AnimatedVisibility(
                visible = showSearchBar || searchQuery.isNotEmpty(),
                enter = expandVertically(animationSpec = tween(durationMillis = 180)) + fadeIn(animationSpec = tween(150)),
                exit = shrinkVertically(animationSpec = tween(durationMillis = 160)) + fadeOut(animationSpec = tween(120))
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(colors.background)
                ) {
                    val searchRadius = LocalOnyxRadius.current
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = horizontalPad, vertical = 6.dp)
                            .clip(searchRadius.fieldShape)
                            .background(colors.surface)
                            .border(0.8.dp, colors.border, searchRadius.fieldShape)
                            .padding(horizontal = 10.dp, vertical = 7.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.Search,
                            contentDescription = "搜索".loc,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                        BasicTextField(
                            value = searchQuery,
                            onValueChange = {
                                swipedConversationId = null
                                viewModel.onSearchQueryChanged(it)
                            },
                            singleLine = true,
                            textStyle = TextStyle(
                                color = colors.textPrimary,
                                fontSize = 14.sp
                            ),
                            cursorBrush = SolidColor(colors.accentIndigo),
                            decorationBox = { innerTextField ->
                                if (searchQuery.isEmpty()) {
                                    val placeholderText = selectedWorkspaceFilter?.let {
                                        "在「%s」中搜索...".loc(it.displayName)
                                    } ?: "搜索会话或工作区...".loc
                                    Text(
                                        text = placeholderText,
                                        color = colors.textMuted,
                                        fontSize = 14.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                                innerTextField()
                            },
                            modifier = Modifier
                                .weight(1f)
                                .focusRequester(searchFocusRequester)
                        )
                        Icon(
                            imageVector = Icons.Default.Close,
                            contentDescription = "关闭搜索".loc,
                            tint = colors.textMuted,
                            modifier = Modifier
                                .size(18.dp)
                                .clip(CircleShape)
                                .clickable {
                                    swipedConversationId = null
                                    if (searchQuery.isNotEmpty()) {
                                        viewModel.onSearchQueryChanged("")
                                    } else {
                                        showSearchBar = false
                                    }
                                }
                        )
                    }
                    HorizontalDivider(thickness = 0.6.dp, color = colors.border)
                }
            }

            // 2. Main Scrollable List Area with PullToRefresh
            PullToRefreshBox(
                isRefreshing = isRefreshing,
                onRefresh = {
                    refreshTriggerToken++
                    viewModel.refresh()
                },
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth()
                    .clipToBounds(),
                state = pullRefreshState,
                indicator = {
                    MgyPullToRefreshIndicator(
                        state = pullRefreshState,
                        isRefreshing = isRefreshing,
                        refreshTriggerToken = refreshTriggerToken,
                        modifier = Modifier.align(Alignment.TopCenter),
                        containerColor = colors.surface,
                        color = colors.accentIndigo
                    )
                }
            ) {
                when (val state = uiState) {
                    is ConversationListUiState.Loading -> {
                        Box(
                            modifier = Modifier.fillMaxSize(),
                            contentAlignment = Alignment.Center
                        ) {
                            CircularProgressIndicator(color = colors.accentIndigo)
                        }
                    }
                    is ConversationListUiState.Error -> {
                        if (!viewModel.prefs.isPaired()) {
                            LaunchedEffect(Unit) {
                                onNavigateToPair()
                            }
                        } else {
                            Column(
                                modifier = Modifier.fillMaxSize(),
                                verticalArrangement = Arrangement.Center,
                                horizontalAlignment = Alignment.CenterHorizontally
                            ) {
                                if (compat.isIncompatible) {
                                    Box(modifier = Modifier.padding(horizontal = 20.dp, vertical = 12.dp)) {
                                        CompatBanner(text = compat.bannerText)
                                    }
                                }
                                ErrorDiagnosticStateView(
                                    rawError = state.message,
                                    headerOverride = if (hasMultipleGateways && activeGateway != null) {
                                        "无法连接「%s」".loc(activeGateway.resolvedDisplayName)
                                    } else {
                                        null
                                    },
                                    actionContext = "fetchConversations",
                                    onRetry = { viewModel.loadConversations() },
                                    onSmartProbe = { viewModel.smartProbeAndReload() },
                                    onOpenSettings = { showSettingsSheet = true },
                                    onSwitchGateway = if (hasMultipleGateways) {
                                        {
                                            haptic.light()
                                            handleHeroLongPressOpened()
                                            val cx = gatewayPickerState.containerSize.width / 2f
                                            val topPx = with(density) { 100.dp.toPx() }
                                            val anchor = Rect(cx - 120f, topPx - 36f, cx + 120f, topPx)
                                            gatewayPickerState.openInteractive(anchor, centered = true)
                                        }
                                    } else null,
                                    onRunLinkProbe = { viewModel.runLinkProbe() },
                                    modifier = Modifier.weight(1f)
                                )
                            }
                        }
                    }
                    is ConversationListUiState.Success -> {
                        if (!viewModel.prefs.isPaired()) {
                            LaunchedEffect(Unit) {
                                onNavigateToPair()
                            }
                        } else {
                            ConversationListContent(
                                conversations = state.conversations,
                                taskPartition = taskPartition,
                                onCompletedTaskClick = { cascadeId ->
                                    viewModel.recordCompletedTaskClicked(cascadeId)
                                },
                                expandedBranchParentIds = expandedBranchParentIds,
                                searchCollapsedBranchParentIds = searchCollapsedBranchParentIds,
                                manuallyCollapsedActionBranchParentIds = manuallyCollapsedActionBranchParentIds,
                                onToggleBranchGroup = { parentId, hasAction ->
                                    swipedConversationId = null
                                    haptic.light()
                                    viewModel.toggleBranchGroup(parentId, hasAction)
                                },
                                listState = listState,
                                compat = compat,
                                searchQuery = searchQuery,
                                selectedWorkspaceFilter = selectedWorkspaceFilter,
                                workspaceFilterOptions = workspaceFilterOptions,
                                totalVisibleCount = totalVisibleCount,
                                archivedCount = archivedCount,
                                workspaceTotalCount = workspaceTotalCount,
                                hiddenPendingApprovalCount = hiddenPendingApprovalCount,
                                onWorkspaceTagTap = { item ->
                                    dismissHomeDiscoveryTooltips()
                                    com.antigravity.mobile.data.service.DiscoveryTooltipManager.markWorkspaceFilterTipSeen(screenContext)
                                    swipedConversationId = null
                                    haptic.light()
                                    viewModel.toggleWorkspaceFilter(item)
                                },
                                onSelectWorkspaceFilter = { filter ->
                                    dismissHomeDiscoveryTooltips()
                                    com.antigravity.mobile.data.service.DiscoveryTooltipManager.markWorkspaceFilterTipSeen(screenContext)
                                    swipedConversationId = null
                                    haptic.light()
                                    viewModel.selectWorkspaceFilter(filter)
                                },
                                onClearWorkspaceFilter = {
                                    dismissHomeDiscoveryTooltips()
                                    swipedConversationId = null
                                    haptic.light()
                                    viewModel.clearWorkspaceFilter()
                                },
                                conversationSortOrder = conversationSortOrder,
                                onSelectSortOrder = selectConversationSortOrder,
                                onFirstCardWorkspaceIconBoundsChanged = { rect ->
                                    if (rect.width > 0f && (kotlin.math.abs(firstCardWorkspaceIconBoundsInRoot.top - rect.top) > 1f || kotlin.math.abs(firstCardWorkspaceIconBoundsInRoot.left - rect.left) > 1f)) {
                                        firstCardWorkspaceIconBoundsInRoot = rect
                                    }
                                },
                                contentResults = contentResults.filter { hit ->
                                    val matchesFilter = selectedWorkspaceFilter?.let { filter ->
                                        val known = viewModel.getConversation(hit.cascadeId)
                                            ?: hit.parentConversationId?.let { viewModel.getConversation(it) }
                                        known != null && filter.matches(known)
                                    } ?: true
                                    matchesFilter && state.conversations.none { it.id == hit.cascadeId }
                                },
                                isSearchingContent = isSearchingContent,
                                onSelectContentHit = { hit ->
                                    val known = viewModel.getConversation(hit.cascadeId)
                                    val resolvedTitle = known?.displayTitle ?: hit.title.ifBlank { "未命名会话".loc }
                                    val parentId = (hit.parentConversationId ?: known?.branchParentId)?.trim().orEmpty()
                                    val isSide = hit.isSideQuestion || known?.isSideQuestion == true
                                    if (isSide && parentId.isNotEmpty() && parentId != hit.cascadeId && onSelectSideQuestionFromSearch != null) {
                                        onSelectSideQuestionFromSearch(
                                            parentId,
                                            hit.cascadeId,
                                            resolvedTitle,
                                            known?.lastModifiedTime ?: hit.lastModifiedTime
                                        )
                                    } else {
                                        onSelectConversation(
                                            hit.cascadeId,
                                            resolvedTitle,
                                            false,
                                            known?.isUnread ?: false,
                                            known?.status ?: com.antigravity.mobile.data.model.ConversationStatus.UNKNOWN,
                                            known?.lastModifiedTime ?: hit.lastModifiedTime
                                        )
                                    }
                                },
                                projects = projects,
                                homeTab = normalizedHomeTab,
                                onSelectHomeTab = { nextTab ->
                                    val normalized = HomeTabIds.normalize(nextTab)
                                    homeTab = normalized
                                    viewModel.prefs.homeTab = normalized
                                },
                                collapsedProjectKeys = collapsedProjectKeys,
                                expandedMoreProjectKeys = expandedMoreProjectKeys,
                                onToggleProjectCollapsed = { key ->
                                    collapsedProjectKeys = if (key in collapsedProjectKeys) collapsedProjectKeys - key else collapsedProjectKeys + key
                                },
                                onToggleProjectExpandedMore = { key ->
                                    expandedMoreProjectKeys = if (key in expandedMoreProjectKeys) expandedMoreProjectKeys - key else expandedMoreProjectKeys + key
                                },
                                onStartNewInProject = { project ->
                                    swipedConversationId = null
                                    haptic.light()
                                    val draftSession = viewModel.createLocalDraftSession(project)
                                    val title = if (project.isPureChat) "新对话".loc else project.displayName
                                    onSelectConversation(draftSession.id, title, true, false, com.antigravity.mobile.data.model.ConversationStatus.IDLE, null)
                                },
                                onAddOrOpenProjectTap = openAddOrOpenProjectFlow,
                                isSidebarMode = isSidebarMode,
                                selectedConversationId = selectedConversationId,
                                onRefresh = { viewModel.loadConversations() },
                                hasDraftFor = { viewModel.prefs.hasDraft(it) },
                                onSelect = onSelectConversation,
                                onRename = { item ->
                                    swipedConversationId = null
                                    if (!item.isDraft) {
                                        haptic.longPress()
                                        longPressedItem = item
                                    }
                                },
                                onDelete = { item ->
                                    swipedConversationId = null
                                    deletingItem = item
                                },
                                onPin = { item ->
                                    swipedConversationId = null
                                    if (!item.isSideQuestion) {
                                        pinningItem = item
                                    }
                                },
                                onArchive = { item ->
                                    swipedConversationId = null
                                    if (!item.isDraft && !item.isSideQuestion) {
                                        archivingItem = item
                                    }
                                },
                                swipedConversationId = swipedConversationId,
                                onSwipedConversationIdChange = { swipedConversationId = it }
                            )
                        }
                    }
                }
            }

            // 3. Compact Single-Row Bottom Bar (navigationBarsPadding() + 8.dp symmetric with top bar)
            CompactHomeBottomBar(
                horizontalPad = horizontalPad,
                hasPendingAppUpdate = hasPendingAppUpdate,
                currentAppLanguage = currentAppLanguage,
                showLanguageMenu = showLanguageMenu,
                onLanguageMenuExpandedChange = { showLanguageMenu = it },
                onSettingsClick = {
                    dismissHomeDiscoveryTooltips()
                    swipedConversationId = null
                    showSettingsSheet = true
                },
                onSettingsLongClick = {
                    dismissHomeDiscoveryTooltips()
                    swipedConversationId = null
                    haptic.medium()
                    p3Scope.launch {
                        val res = viewModel.copyFieldDiagnosticLogs(screenContext)
                        val msg = when {
                            res.hasCrashReport -> "已复制现场日志（含闪退堆栈）".loc
                            res.hasGatewayLogs -> "已复制现场日志（含网关日志）".loc
                            else -> "已复制现场日志".loc
                        }
                        android.widget.Toast.makeText(
                            screenContext,
                            msg,
                            android.widget.Toast.LENGTH_SHORT
                        ).show()
                    }
                },
                onSelectLanguage = { selected ->
                    showLanguageMenu = false
                    viewModel.prefs.appLanguage = selected
                    com.antigravity.mobile.data.service.NotificationChannelManager.createNotificationChannels(screenContext)
                    val cachedFcm = viewModel.prefs.fcmPushToken
                    if (viewModel.prefs.isPaired() && !cachedFcm.isNullOrBlank()) {
                        p3Scope.launch {
                            ApiClient.defaultInstance?.registerPushToken(cachedFcm)
                        }
                    }
                }
            )
        }

        if (showWorkspaceFilterTip && firstCardWorkspaceIconBoundsInRoot.width > 0f && firstCardWorkspaceIconBoundsInRoot.top > 120f) {
            com.antigravity.mobile.ui.components.DiscoveryTooltipBubble(
                anchorBoundsInRoot = firstCardWorkspaceIconBoundsInRoot,
                icon = Icons.Outlined.Folder,
                text = "轻点图标按项目筛选".loc,
                arrowEdge = com.antigravity.mobile.ui.components.TooltipArrowEdge.BOTTOM,
                onDismiss = dismissHomeDiscoveryTooltips
            )
        }

        // 3. Hidden Hero Long-Press Multi-Gateway Switcher Overlay (mirrored to bottom model picker)
        GatewaySlidePickerOverlay(
            state = gatewayPickerState,
            profiles = gatewayProfiles,
            activeProfileId = activeGatewayId,
            summaries = gatewaySummaries,
            onSelectProfile = handleSelectGatewayProfile,
            onAddGateway = onAddGateway,
            onRenameProfile = { profile ->
                renamingGateway = profile
                renameGatewayText = profile.resolvedDisplayName
            },
            onRemoveProfile = { profile ->
                removingGateway = profile
            }
        )

        // 4. Subtle 1.5s switch toast banner at top
        AnimatedVisibility(
            visible = !switchBannerText.isNullOrBlank(),
            enter = slideInVertically { -it } + fadeIn(),
            exit = slideOutVertically { -it } + fadeOut(),
            modifier = Modifier
                .align(Alignment.TopCenter)
                .statusBarsPadding()
                .padding(top = 10.dp)
                .zIndex(600f)
        ) {
            val toastShape = LocalOnyxRadius.current.fieldShape
            Surface(
                shape = toastShape,
                color = colors.surface.copy(alpha = 0.94f),
                shadowElevation = 8.dp,
                tonalElevation = 2.dp
            ) {
                Row(
                    modifier = Modifier
                        .border(0.8.dp, colors.border.copy(alpha = 0.85f), toastShape)
                        .padding(horizontal = 14.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.Sync,
                        contentDescription = null,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(14.dp)
                    )
                    Text(
                        text = switchBannerText.orEmpty(),
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }

        // 5. Subtle 1.6s copy confirmation toast banner at top
        AnimatedVisibility(
            visible = !copyToastMessage.isNullOrBlank() && switchBannerText.isNullOrBlank(),
            enter = slideInVertically { -it } + fadeIn(),
            exit = slideOutVertically { -it } + fadeOut(),
            modifier = Modifier
                .align(Alignment.TopCenter)
                .statusBarsPadding()
                .padding(top = 10.dp)
                .zIndex(601f)
        ) {
            val doneToastShape = LocalOnyxRadius.current.fieldShape
            Surface(
                shape = doneToastShape,
                color = colors.surface.copy(alpha = 0.94f),
                shadowElevation = 8.dp,
                tonalElevation = 2.dp
            ) {
                Row(
                    modifier = Modifier
                        .border(0.8.dp, colors.border.copy(alpha = 0.85f), doneToastShape)
                        .padding(horizontal = 14.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.CheckCircle,
                        contentDescription = null,
                        tint = colors.accentGreen,
                        modifier = Modifier.size(14.dp)
                    )
                    Text(
                        text = copyToastMessage.orEmpty(),
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }
    }

    // Rename Gateway Dialog
    renamingGateway?.let { target ->
        AlertDialog(
            onDismissRequest = { renamingGateway = null },
            shape = screenRadius.panelShape,
            tonalElevation = 0.dp,
            title = { Text("重命名主机".loc, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = {
                OutlinedTextField(
                    value = renameGatewayText,
                    onValueChange = { renameGatewayText = it },
                    placeholder = { Text("输入主机名称".loc, color = colors.textSecondary) },
                    singleLine = true,
                    shape = screenRadius.fieldShape,
                    colors = onyxOutlinedTextFieldColors(),
                    modifier = Modifier.fillMaxWidth()
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        if (renameGatewayText.isNotBlank()) {
                            gwStore?.renameProfile(target.id, renameGatewayText)
                        }
                        renamingGateway = null
                    },
                    shape = screenRadius.fieldShape,
                    colors = onyxPrimaryButtonColors()
                ) {
                    Text("保存".loc)
                }
            },
            dismissButton = {
                TextButton(
                    onClick = { renamingGateway = null },
                    shape = screenRadius.fieldShape,
                    colors = ButtonDefaults.textButtonColors(contentColor = colors.textSecondary)
                ) {
                    Text("取消".loc)
                }
            },
            containerColor = colors.surface
        )
    }

    // Remove Gateway Confirmation Dialog
    removingGateway?.let { target ->
        AlertDialog(
            onDismissRequest = { removingGateway = null },
            shape = screenRadius.panelShape,
            tonalElevation = 0.dp,
            title = { Text("移除主机".loc, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    text = "确定移除「%s」吗？将通知该网关解绑此设备并清除该主机的本地缓存。".loc(target.resolvedDisplayName),
                    color = colors.textSecondary,
                    fontSize = 14.sp
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        removingGateway = null
                        if (target.id == gwStore?.activeProfileId) {
                            onNavigateToPair()
                        } else {
                            gwStore?.removeProfile(target.id)
                        }
                    },
                    shape = screenRadius.fieldShape,
                    colors = onyxDangerButtonColors()
                ) {
                    Text("移除".loc)
                }
            },
            dismissButton = {
                TextButton(
                    onClick = { removingGateway = null },
                    shape = screenRadius.fieldShape,
                    colors = ButtonDefaults.textButtonColors(contentColor = colors.textSecondary)
                ) {
                    Text("取消".loc)
                }
            },
            containerColor = colors.surface
        )
    }

    // Sheets & Dialogs
    if (showEasterEgg) {
        EasterEggDialog(
            onDismiss = { showEasterEgg = false }
        )
    }

    if (showQuotaSheet) {
        AccountQuotaSheet(
            quotaData = quotaData,
            isRefreshing = isRefreshingQuota,
            showWeeklyPaceCursor = showWeeklyPaceCursor,
            selectedQuotaBucket = selectedQuotaBucket,
            onSelectQuotaBucket = { viewModel.prefs.selectedQuotaBucket = it },
            isMasked = isEmailMasked,
            onToggleMask = { viewModel.prefs.cockpitEmailMasked = !isEmailMasked },
            tokenHistory = tokenHistory,
            isLoadingTokenHistory = isLoadingTokenHistory,
            onLoadTokenHistory = { force -> viewModel.loadTokenHistory(force) },
            onLazyRefresh = { viewModel.refreshQuotas(lazy = true) },
            onRefresh = { viewModel.refreshQuotas(lazy = false) },
            onSwitchAccount = { viewModel.switchCockpitAccount(it) },
            onDismiss = { showQuotaSheet = false }
        )
    }

    if (showBackgroundTasksSheet) {
        McpSkillsSheet(
            initialTab = toolsSheetInitialTab,
            onSelectConversation = { cascadeId, title ->
                val known = viewModel.getConversation(cascadeId)
                onSelectConversation(
                    cascadeId,
                    known?.displayTitle ?: title.ifBlank { "会话详情".loc },
                    false,
                    known?.isUnread ?: false,
                    known?.status ?: com.antigravity.mobile.data.model.ConversationStatus.RUNNING,
                    known?.lastModifiedTime
                )
            },
            onTasksChanged = { viewModel.updateGlobalBackgroundTasks(it) },
            onCreateAutomationWithPrompt = {
                showBackgroundTasksSheet = false
                val automationCmd = com.antigravity.mobile.data.model.SlashCommandOption(
                    name = "automation",
                    title = "automation",
                    description = "交互式创建定时自动化任务".loc,
                    icon = "schedule",
                    kind = "skill"
                )
                val draftSession = viewModel.createLocalDraftSession(
                    project = ProjectItem.PURE_CHAT,
                    draftText = "引导我创建一个定时自动化任务".loc,
                    draftSlashCommands = listOf(automationCmd)
                )
                onSelectConversation(draftSession.id, "新对话".loc, true, false, com.antigravity.mobile.data.model.ConversationStatus.IDLE, null)
            },
            onDismiss = { showBackgroundTasksSheet = false }
        )
    }

    if (showNewConvSheet) {
        NewConversationSheet(
            projects = projects,
            isLoading = isLoadingProjects,
            errorMessage = projectsError,
            onRefreshProjects = { viewModel.loadProjects() },
            onSelectProject = { project ->
                showNewConvSheet = false
                newConvSheetInitialSubPage = 0
                val draftSession = viewModel.createLocalDraftSession(project)
                val title = if (project.isPureChat) "新对话".loc else project.displayName
                onSelectConversation(draftSession.id, title, true, false, com.antigravity.mobile.data.model.ConversationStatus.IDLE, null)
            },
            onEditProjectAlias = { project ->
                editingAliasProject = project
                aliasInputText = project.alias ?: ""
            },
            onStartWorktreeSession = { project ->
                showNewConvSheet = false
                newConvSheetInitialSubPage = 0
                p3Scope.launch {
                    val resp = ApiClient.defaultInstance?.createWorktreeSession(
                        repoUri = project.uri,
                        workspacePath = project.path
                    )?.getOrNull()
                    if (resp?.ok == true && !resp.cascadeId.isNullOrBlank()) {
                        viewModel.refresh()
                        onSelectConversation(
                            resp.cascadeId,
                            "${project.displayName} (Worktree)",
                            false,
                            false,
                            com.antigravity.mobile.data.model.ConversationStatus.IDLE,
                            null
                        )
                    } else {
                        val draftSession = viewModel.createLocalDraftSession(project)
                        onSelectConversation(draftSession.id, project.displayName, true, false, com.antigravity.mobile.data.model.ConversationStatus.IDLE, null)
                    }
                }
            },
            initialSubPage = newConvSheetInitialSubPage,
            onDismiss = {
                showNewConvSheet = false
                newConvSheetInitialSubPage = 0
            }
        )
    }

    if (showSettingsSheet) {
        SettingsSheet(
            prefs = viewModel.prefs,
            connectionManager = viewModel.connectionManager,
            linkSnapshot = linkSnapshot,
            onReconnectEvents = { viewModel.reconnectEvents() },
            onRunLinkProbe = { viewModel.runLinkProbe() },
            onThemeModeChange = { viewModel.prefs.themeMode = it },
            onCreateAutomationWithPrompt = {
                showSettingsSheet = false
                val automationCmd = com.antigravity.mobile.data.model.SlashCommandOption(
                    name = "automation",
                    title = "automation",
                    description = "交互式创建定时自动化任务".loc,
                    icon = "schedule",
                    kind = "skill"
                )
                val draftSession = viewModel.createLocalDraftSession(
                    project = ProjectItem.PURE_CHAT,
                    draftText = "引导我创建一个定时自动化任务".loc,
                    draftSlashCommands = listOf(automationCmd)
                )
                onSelectConversation(draftSession.id, "新对话".loc, true, false, com.antigravity.mobile.data.model.ConversationStatus.IDLE, null)
            },
            onUnpair = {
                showSettingsSheet = false
                onNavigateToPair()
            },
            onDismiss = { showSettingsSheet = false },
            onLoadModels = { viewModel.loadModelCatalog(force = true) },
            onSaveFavoriteModels = { f1, f2 -> viewModel.saveFavoriteModels(f1, f2) },
            onUpdateCompletedTaskDismissMinutes = { viewModel.updateCompletedTaskDismissMinutes(it) },
            onUpdateGlobalCornerRadius = { viewModel.updateGlobalCornerRadius(it) }
        )
    }

    // Unified Onyx Long-Press Conversation Action Sheet (Rename / Move to Project / Pin / Archive / Copy ID / Delete)
    longPressedItem?.let { item ->
        ConversationActionsBottomSheet(
            item = item,
            onDismiss = { longPressedItem = null },
            onRename = {
                longPressedItem = null
                renamingItem = item
                renameText = item.title
            },
            onMoveToProject = {
                longPressedItem = null
                if (projects.isEmpty()) {
                    viewModel.loadProjects()
                }
                movingProjectItem = item
            },
            onTogglePin = {
                longPressedItem = null
                haptic.light()
                viewModel.togglePinConversation(item.id)
            },
            onToggleArchive = {
                longPressedItem = null
                archivingItem = item
            },
            onCopyId = {
                val targetId = item.id.trim()
                longPressedItem = null
                if (targetId.isNotEmpty()) {
                    val cm = screenContext.getSystemService(android.content.Context.CLIPBOARD_SERVICE) as? android.content.ClipboardManager
                    cm?.setPrimaryClip(android.content.ClipData.newPlainText("Conversation ID", targetId))
                    haptic.light()
                    copyToastMessage = "已复制会话 ID".loc
                    copyToastToken++
                }
            },
            onDelete = {
                longPressedItem = null
                deletingItem = item
            }
        )
    }

    // Move Conversation to Project Onyx Sheet
    movingProjectItem?.let { item ->
        val candidateProjects = remember(projects, currentConversations) {
            buildMoveProjectCandidates(projects, currentConversations)
        }
        MoveToProjectBottomSheet(
            item = item,
            projects = candidateProjects,
            isLoading = isLoadingProjects,
            onSelectProject = { targetProject ->
                movingProjectItem = null
                haptic.light()
                viewModel.moveConversationProject(
                    cascadeId = item.id,
                    projectId = targetProject.rawId?.takeIf { it.isNotBlank() } ?: targetProject.id,
                    targetProject = targetProject
                ) { result ->
                    result.onSuccess {
                        copyToastMessage = "已移动到「%s」".loc(targetProject.displayName)
                        copyToastToken++
                    }.onFailure { err ->
                        android.widget.Toast.makeText(
                            screenContext,
                            err.message?.takeIf { it.isNotBlank() } ?: "移动会话失败".loc,
                            android.widget.Toast.LENGTH_SHORT
                        ).show()
                    }
                }
            },
            onRemoveFromProject = {
                movingProjectItem = null
                haptic.light()
                viewModel.moveConversationProject(
                    cascadeId = item.id,
                    projectId = ConversationItem.OUTSIDE_OF_PROJECT_ID
                ) { result ->
                    result.onSuccess {
                        copyToastMessage = "已移出项目".loc
                        copyToastToken++
                    }.onFailure { err ->
                        android.widget.Toast.makeText(
                            screenContext,
                            err.message?.takeIf { it.isNotBlank() } ?: "移动会话失败".loc,
                            android.widget.Toast.LENGTH_SHORT
                        ).show()
                    }
                }
            },
            onDismiss = { movingProjectItem = null }
        )
    }

    // Rename Conversation Dialog
    renamingItem?.let { item ->
        AlertDialog(
            onDismissRequest = { renamingItem = null },
            shape = screenRadius.panelShape,
            tonalElevation = 0.dp,
            title = { Text("重命名会话".loc, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = {
                OutlinedTextField(
                    value = renameText,
                    onValueChange = { renameText = it },
                    singleLine = true,
                    shape = screenRadius.fieldShape,
                    colors = onyxOutlinedTextFieldColors(),
                    modifier = Modifier.fillMaxWidth()
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        if (renameText.isNotBlank()) {
                            viewModel.renameConversation(item.id, renameText)
                        }
                        renamingItem = null
                    },
                    shape = screenRadius.fieldShape,
                    colors = onyxPrimaryButtonColors()
                ) {
                    Text("保存".loc)
                }
            },
            dismissButton = {
                TextButton(
                    onClick = { renamingItem = null },
                    shape = screenRadius.fieldShape,
                    colors = ButtonDefaults.textButtonColors(contentColor = colors.textSecondary)
                ) {
                    Text("取消".loc)
                }
            },
            containerColor = colors.surface
        )
    }

    // Workspace Alias Dialog (matches rename conversation dialog structure)
    editingAliasProject?.let { project ->
        AlertDialog(
            onDismissRequest = { editingAliasProject = null },
            shape = screenRadius.panelShape,
            tonalElevation = 0.dp,
            title = { Text("设置工作区备注".loc, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = "原文件夹：%s".loc(project.name),
                        fontSize = 13.sp,
                        color = colors.textSecondary
                    )
                    OutlinedTextField(
                        value = aliasInputText,
                        onValueChange = { aliasInputText = it },
                        placeholder = { Text("输入中文备注（留空恢复默认）".loc, color = colors.textMuted) },
                        singleLine = true,
                        shape = screenRadius.fieldShape,
                        colors = onyxOutlinedTextFieldColors(),
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        viewModel.updateProjectAlias(project, aliasInputText)
                        editingAliasProject = null
                    },
                    shape = screenRadius.fieldShape,
                    colors = onyxPrimaryButtonColors()
                ) {
                    Text("保存".loc)
                }
            },
            dismissButton = {
                TextButton(
                    onClick = { editingAliasProject = null },
                    shape = screenRadius.fieldShape,
                    colors = ButtonDefaults.textButtonColors(contentColor = colors.textSecondary)
                ) {
                    Text("取消".loc)
                }
            },
            containerColor = colors.surface
        )
    }

    // Delete Confirmation Dialog
    deletingItem?.let { item ->
        AlertDialog(
            onDismissRequest = { deletingItem = null },
            shape = screenRadius.panelShape,
            tonalElevation = 0.dp,
            title = { Text("确认删除此会话吗？".loc, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = { Text("此操作将永久删除会话记录且无法撤销。".loc, color = colors.textSecondary) },
            confirmButton = {
                Button(
                    onClick = {
                        viewModel.deleteConversation(item.id)
                        deletingItem = null
                    },
                    shape = screenRadius.fieldShape,
                    colors = onyxDangerButtonColors()
                ) {
                    Text("删除".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { deletingItem = null }, shape = screenRadius.fieldShape) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            },
            containerColor = colors.surface
        )
    }

    // Pin / Unpin Confirmation Dialog
    pinningItem?.let { item ->
        val isCurrentlyPinned = item.isPinned
        val pinTitle = if (isCurrentlyPinned) "取消置顶".loc else "置顶会话".loc
        val pinMessage = if (isCurrentlyPinned) {
            "确定取消置顶此会话吗？".loc
        } else {
            "确定置顶此会话吗？\n置顶后该会话将固定显示在会话列表顶部。".loc
        }
        AlertDialog(
            onDismissRequest = { pinningItem = null },
            shape = screenRadius.panelShape,
            tonalElevation = 0.dp,
            title = { Text(pinTitle, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = { Text(pinMessage, color = colors.textSecondary) },
            confirmButton = {
                Button(
                    onClick = {
                        haptic.medium()
                        viewModel.togglePinConversation(item.id)
                        pinningItem = null
                    },
                    shape = screenRadius.fieldShape,
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentOrange, contentColor = Color.White)
                ) {
                    Text(if (isCurrentlyPinned) "取消置顶".loc else "置顶".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { pinningItem = null }, shape = screenRadius.fieldShape) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            },
            containerColor = colors.surface
        )
    }

    // Archive / Unarchive Confirmation Dialog
    archivingItem?.let { item ->
        val isCurrentlyArchived = item.isArchived
        val archiveTitle = if (isCurrentlyArchived) "取消归档".loc else "归档会话".loc
        val archiveMessage = if (isCurrentlyArchived) {
            "确定取消归档此会话吗？".loc
        } else {
            "确定归档此会话吗？\n归档后该会话将移入「已归档」，随时可查看或恢复。".loc
        }
        AlertDialog(
            onDismissRequest = { archivingItem = null },
            shape = screenRadius.panelShape,
            tonalElevation = 0.dp,
            title = { Text(archiveTitle, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = { Text(archiveMessage, color = colors.textSecondary) },
            confirmButton = {
                Button(
                    onClick = {
                        haptic.medium()
                        viewModel.toggleArchiveConversation(item.id)
                        archivingItem = null
                    },
                    shape = screenRadius.fieldShape,
                    colors = if (isCurrentlyArchived) {
                        onyxPrimaryButtonColors()
                    } else {
                        ButtonDefaults.buttonColors(
                            containerColor = Color(0xFF64748B),
                            contentColor = Color.White
                        )
                    }
                ) {
                    Text(if (isCurrentlyArchived) "取消归档".loc else "归档".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { archivingItem = null }, shape = screenRadius.fieldShape) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            },
            containerColor = colors.surface
        )
    }
}

/** 升级自检提示条：当前 Antigravity 版本缺少基础接口，需要升级网关。 */
@Composable
private fun CompatBanner(text: String, modifier: Modifier = Modifier) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(onyxRadius.cardShape)
            .background(colors.accentRed.copy(alpha = 0.12f))
            .border(1.dp, colors.accentRed.copy(alpha = 0.35f), onyxRadius.cardShape)
            .padding(horizontal = 14.dp, vertical = 12.dp),
        verticalAlignment = Alignment.Top,
        horizontalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        Icon(
            imageVector = Icons.Default.Warning,
            contentDescription = null,
            tint = colors.accentRed,
            modifier = Modifier.padding(top = 1.dp).size(18.dp)
        )
        Text(text = text, color = colors.textPrimary, fontSize = 14.sp, lineHeight = 20.sp)
    }
}

private enum class BranchAggregateStatus {
    ACTION, ERROR, WORKING, DRAFT, UNREAD, NONE
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun ConversationListContent(
    conversations: List<ConversationItem>,
    taskPartition: HomeTasksPartition,
    onCompletedTaskClick: (String) -> Unit,
    expandedBranchParentIds: Set<String>,
    searchCollapsedBranchParentIds: Set<String>,
    manuallyCollapsedActionBranchParentIds: Set<String>,
    onToggleBranchGroup: (parentId: String, hasAction: Boolean) -> Unit,
    listState: LazyListState,
    compat: com.antigravity.mobile.data.model.GatewayCompat,
    searchQuery: String,
    selectedWorkspaceFilter: WorkspaceFilter?,
    workspaceFilterOptions: List<WorkspaceFilterOption>,
    totalVisibleCount: Int,
    archivedCount: Int = 0,
    workspaceTotalCount: Int,
    hiddenPendingApprovalCount: Int = 0,
    onWorkspaceTagTap: (ConversationItem) -> Unit,
    onSelectWorkspaceFilter: (WorkspaceFilter) -> Unit,
    onClearWorkspaceFilter: () -> Unit,
    conversationSortOrder: String = com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT,
    onSelectSortOrder: (String) -> Unit = {},
    onFirstCardWorkspaceIconBoundsChanged: (Rect) -> Unit = {},
    contentResults: List<com.antigravity.mobile.data.model.ConversationSearchResult>,
    isSearchingContent: Boolean,
    onSelectContentHit: (com.antigravity.mobile.data.model.ConversationSearchResult) -> Unit,
    projects: List<ProjectItem> = emptyList(),
    homeTab: String = "projects",
    onSelectHomeTab: (String) -> Unit = {},
    collapsedProjectKeys: Set<String> = emptySet(),
    expandedMoreProjectKeys: Set<String> = emptySet(),
    onToggleProjectCollapsed: (String) -> Unit = {},
    onToggleProjectExpandedMore: (String) -> Unit = {},
    onStartNewInProject: (ProjectItem) -> Unit = {},
    onAddOrOpenProjectTap: () -> Unit = {},
    isSidebarMode: Boolean = false,
    selectedConversationId: String? = null,
    onRefresh: () -> Unit,
    hasDraftFor: (String) -> Boolean,
    onSelect: (cascadeId: String, title: String, isNew: Boolean, isUnread: Boolean, status: com.antigravity.mobile.data.model.ConversationStatus, lastModifiedTime: String?) -> Unit,
    onRename: (ConversationItem) -> Unit,
    onDelete: (ConversationItem) -> Unit,
    onPin: (ConversationItem) -> Unit,
    onArchive: (ConversationItem) -> Unit = {},
    swipedConversationId: String?,
    onSwipedConversationIdChange: (String?) -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val context = androidx.compose.ui.platform.LocalContext.current
    val tipsPrefs = remember { context.getSharedPreferences("antigravity_tips", android.content.Context.MODE_PRIVATE) }
    var firstCardPeekOffset by remember { mutableStateOf(0f) }

    LaunchedEffect(Unit) {
        val openCount = tipsPrefs.getInt("conversation_list_open_count", 0) + 1
        tipsPrefs.edit().putInt("conversation_list_open_count", openCount).apply()
        val hasSeenSwipe = tipsPrefs.getBoolean("has_seen_swipe_gesture_hint", false)
        if (openCount >= 2 && !hasSeenSwipe) {
            kotlinx.coroutines.delay(700)
            if (conversations.isNotEmpty()) {
                com.antigravity.mobile.data.service.DiscoveryTooltipManager.noteHomeSwipeHintPlayedThisSession()
                androidx.compose.animation.core.animate(
                    initialValue = 0f,
                    targetValue = -60f,
                    animationSpec = androidx.compose.animation.core.spring(
                        dampingRatio = androidx.compose.animation.core.Spring.DampingRatioMediumBouncy,
                        stiffness = androidx.compose.animation.core.Spring.StiffnessMedium
                    )
                ) { value, _ -> firstCardPeekOffset = value }
                kotlinx.coroutines.delay(350)
                androidx.compose.animation.core.animate(
                    initialValue = -60f,
                    targetValue = 0f,
                    animationSpec = androidx.compose.animation.core.spring(
                        dampingRatio = androidx.compose.animation.core.Spring.DampingRatioMediumBouncy,
                        stiffness = androidx.compose.animation.core.Spring.StiffnessMedium
                    )
                ) { value, _ -> firstCardPeekOffset = value }
                tipsPrefs.edit().putBoolean("has_seen_swipe_gesture_hint", true).apply()
            }
        }
    }

    LaunchedEffect(listState.isScrollInProgress) {
        if (listState.isScrollInProgress && swipedConversationId != null) {
            onSwipedConversationIdChange(null)
        }
    }

    val normalizedHomeTab = HomeTabIds.normalize(homeTab)
    val displayGroups = remember(conversations) {
        ConversationListViewModel.groupConversationsWithBranches(conversations)
    }
    val groupedProjects = remember(conversations, projects) {
        buildProjectTreeGroups(conversations, projects)
    }
    val isSearchingBranches = searchQuery.trim().isNotEmpty()
    val firstConversationId = conversations.firstOrNull()?.id

    LazyColumn(
        state = listState,
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(
            top = 8.dp,
            bottom = 14.dp,
            start = if (isSidebarMode) 10.dp else 14.dp,
            end = if (isSidebarMode) 10.dp else 14.dp
        ),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        // 升级自检：基础能力缺失时在首页顶部提示（可选功能缺失只会隐藏对应入口，不打扰）
        if (compat.isIncompatible) {
            item(key = "header_compat_banner") {
                CompatBanner(
                    text = compat.bannerText,
                    modifier = Modifier.padding(top = 2.dp)
                )
            }
        }

        // Workspace Filter Capsule (appears when filtering by project, Chat, or Archived)
        selectedWorkspaceFilter?.let { activeFilter ->
            item(key = "header_workspace_filter") {
                WorkspaceFilterCapsule(
                    activeFilter = activeFilter,
                    options = workspaceFilterOptions,
                    totalVisibleCount = totalVisibleCount,
                    workspaceTotalCount = workspaceTotalCount,
                    conversationSortOrder = conversationSortOrder,
                    onSelectSortOrder = onSelectSortOrder,
                    onSelectFilter = onSelectWorkspaceFilter,
                    onClear = onClearWorkspaceFilter,
                    modifier = Modifier.animateItem(
                        placementSpec = spring(
                            dampingRatio = Spring.DampingRatioMediumBouncy,
                            stiffness = Spring.StiffnessLow
                        )
                    )
                )
            }
            if (hiddenPendingApprovalCount > 0) {
                item(key = "header_hidden_pending_approvals") {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .animateItem(
                                placementSpec = spring(
                                    dampingRatio = Spring.DampingRatioMediumBouncy,
                                    stiffness = Spring.StiffnessLow
                                )
                            )
                            .clip(onyxRadius.fieldShape)
                            .background(colors.accentOrange.copy(alpha = if (colors.isDark) 0.14f else 0.10f))
                            .border(0.8.dp, colors.accentOrange.copy(alpha = 0.34f), onyxRadius.fieldShape)
                            .clickable { onClearWorkspaceFilter() }
                            .padding(horizontal = 12.dp, vertical = 7.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Warning,
                            contentDescription = null,
                            tint = colors.accentOrange,
                            modifier = Modifier.size(14.dp)
                        )
                        Text(
                            text = when (L10n.currentLang) {
                                L10n.AppLang.EN -> if (hiddenPendingApprovalCount == 1) "1 approval waiting in other workspaces" else "$hiddenPendingApprovalCount approvals waiting in other workspaces"
                                L10n.AppLang.JA -> "他ワークスペースに承認待ち ${hiddenPendingApprovalCount} 件"
                                L10n.AppLang.ZH_HANT -> "其他工作區有 $hiddenPendingApprovalCount 個待審核"
                                L10n.AppLang.ZH -> "其他工作区有 $hiddenPendingApprovalCount 个待审批"
                            },
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium,
                            color = colors.textPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                        Text(
                            text = when (L10n.currentLang) {
                                L10n.AppLang.EN -> "Show ›"
                                L10n.AppLang.JA -> "表示 ›"
                                L10n.AppLang.ZH_HANT -> "檢視 ›"
                                L10n.AppLang.ZH -> "查看 ›"
                            },
                            fontSize = 12.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.accentOrange,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                }
            }
        }

        if (selectedWorkspaceFilter == null && searchQuery.isBlank() && normalizedHomeTab == HomeTabIds.TASKS) {
            if (taskPartition.isEmpty) {
                item(key = "tasks_empty_placeholder") {
                    TasksEmptyStateCard(
                        onViewProjects = { onSelectHomeTab(HomeTabIds.PROJECTS) }
                    )
                }
            } else {
                val inProgressLabel = when (L10n.currentLang) {
                    L10n.AppLang.EN -> "In Progress"
                    L10n.AppLang.JA -> "進行中"
                    L10n.AppLang.ZH_HANT -> "進行中"
                    L10n.AppLang.ZH -> "进行中"
                }
                val completedLabel = when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Completed"
                    L10n.AppLang.JA -> "完了"
                    L10n.AppLang.ZH_HANT -> "已完成"
                    L10n.AppLang.ZH -> "已完成"
                }
                if (taskPartition.inProgress.isNotEmpty()) {
                    item(key = "tasks_section_in_progress") {
                        HomeTaskSectionCard(
                            title = inProgressLabel,
                            items = taskPartition.inProgress,
                            isCompletedSection = false,
                            isSidebarMode = isSidebarMode,
                            selectedConversationId = selectedConversationId,
                            onSelect = onSelect,
                            onLongClick = onRename
                        )
                    }
                }
                if (taskPartition.completedUnread.isNotEmpty()) {
                    item(key = "tasks_section_completed") {
                        HomeTaskSectionCard(
                            title = completedLabel,
                            items = taskPartition.completedUnread,
                            isCompletedSection = true,
                            completedReadIds = taskPartition.completedReadIds,
                            isSidebarMode = isSidebarMode,
                            selectedConversationId = selectedConversationId,
                            onCompletedTaskClick = onCompletedTaskClick,
                            onSelect = onSelect,
                            onLongClick = onRename
                        )
                    }
                }
            }
        } else if (selectedWorkspaceFilter == null && searchQuery.isBlank() && normalizedHomeTab == HomeTabIds.PROJECTS) {
            items(groupedProjects, key = { "proj_group_${it.key}" }) { projGroup ->
                val isCollapsed = projGroup.key in collapsedProjectKeys
                val isExpandedMore = projGroup.key in expandedMoreProjectKeys
                val visibleItems = if (isExpandedMore) projGroup.conversations else projGroup.conversations.take(3)
                val selectedRowBg = if (colors.isDark) Color.White.copy(alpha = 0.085f) else Color(0x100A0A0C)
                val countBadgeBg = if (colors.isDark) Color.White.copy(alpha = 0.07f) else Color(0x0D0A0A0C)

                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(onyxRadius.cardShape)
                        .background(if (isSidebarMode) Color.Transparent else colors.surface)
                        .then(
                            if (isSidebarMode) Modifier
                            else Modifier.border(0.6.dp, colors.border, onyxRadius.cardShape)
                        )
                        .padding(horizontal = if (isSidebarMode) 4.dp else 10.dp, vertical = 8.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    // Folder Header Row: [Chevron] [Outline Folder Icon] [Project Name] [Count Pill] [+]
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(onyxRadius.fieldShape)
                            .clickable { onToggleProjectCollapsed(projGroup.key) }
                            .padding(horizontal = 4.dp, vertical = 3.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Icon(
                            imageVector = if (isCollapsed) Icons.Default.ChevronRight else Icons.Default.KeyboardArrowDown,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                        OnyxProjectFolderIcon(
                            isRunning = projGroup.hasRunningTasks,
                            isPureChat = projGroup.isPureChat,
                            iconSize = 15.dp
                        )
                        Text(
                            text = projGroup.title,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        if (projGroup.conversations.isNotEmpty()) {
                            Box(
                                modifier = Modifier
                                    .clip(onyxRadius.microShape)
                                    .background(countBadgeBg)
                                    .padding(horizontal = 6.dp, vertical = 1.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                Text(
                                    text = projGroup.conversations.size.toString(),
                                    fontSize = 11.sp,
                                    style = OnyxType.tabular,
                                    color = colors.textMuted,
                                    maxLines = 1
                                )
                            }
                        }
                        Spacer(modifier = Modifier.weight(1f))
                        Box(
                            modifier = Modifier
                                .size(26.dp)
                                .clip(onyxRadius.fieldShape)
                                .clickable { onStartNewInProject(projGroup.projectItem) },
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Add,
                                contentDescription = "在此项目新建会话".loc,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(16.dp)
                            )
                        }
                    }

                    if (!isCollapsed) {
                        Column(
                            modifier = Modifier.fillMaxWidth(),
                            verticalArrangement = Arrangement.spacedBy(1.dp)
                        ) {
                            if (visibleItems.isEmpty()) {
                                Text(
                                    text = "暂无对话，点右侧 + 开始".loc,
                                    fontSize = 12.sp,
                                    color = colors.textMuted,
                                    modifier = Modifier.padding(start = 47.dp, end = 6.dp, top = 4.dp, bottom = 4.dp)
                                )
                            } else {
                                visibleItems.forEach { conv ->
                                    val isCurrentSelected = selectedConversationId != null && selectedConversationId == conv.id
                                    val isRunningConv = !conv.status.isError && !conv.status.needsAction && (
                                        conv.isWorking || conv.hasRunningSubagents || conv.swarmWorkingCount > 0
                                    )
                                    val indicatorColor: Color? = when {
                                        conv.status.needsAction -> colors.accentOrange
                                        conv.status.isError -> colors.accentRed
                                        conv.isUnread && !isRunningConv -> colors.accentBlue
                                        else -> null
                                    }
                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .clip(onyxRadius.fieldShape)
                                            .background(if (isCurrentSelected) selectedRowBg else Color.Transparent)
                                            .combinedClickable(
                                                onClick = {
                                                    onSelect(
                                                        conv.id,
                                                        conv.displayTitle,
                                                        false,
                                                        conv.isUnread,
                                                        conv.status,
                                                        conv.lastModifiedTime
                                                    )
                                                },
                                                onLongClick = { onRename(conv) }
                                            )
                                            .padding(start = 26.dp, end = 6.dp, top = 7.dp, bottom = 7.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                    ) {
                                        Box(
                                            modifier = Modifier.size(15.dp),
                                            contentAlignment = Alignment.Center
                                        ) {
                                            if (isRunningConv) {
                                                OnyxRunningBlueDot()
                                            } else if (indicatorColor != null) {
                                                Box(
                                                    modifier = Modifier
                                                        .size(6.dp)
                                                        .clip(CircleShape)
                                                        .background(indicatorColor)
                                                )
                                            }
                                        }
                                        Text(
                                            text = conv.displayTitle,
                                            fontSize = 13.sp,
                                            fontWeight = if (isCurrentSelected || isRunningConv || indicatorColor != null) FontWeight.Medium else FontWeight.Normal,
                                            color = colors.textPrimary,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f)
                                        )
                                        val timeStr = conv.relativeTimeString
                                        if (isRunningConv) {
                                            OnyxRunningDots(color = colors.textMuted)
                                        } else if (timeStr.isNotBlank()) {
                                            Text(
                                                text = timeStr,
                                                fontSize = 12.sp,
                                                style = OnyxType.tabular,
                                                color = colors.textMuted,
                                                maxLines = 1,
                                                softWrap = false
                                            )
                                        }
                                    }
                                }
                                if (projGroup.conversations.size > 3) {
                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .clip(onyxRadius.fieldShape)
                                            .clickable { onToggleProjectExpandedMore(projGroup.key) }
                                            .padding(start = 47.dp, end = 6.dp, top = 5.dp, bottom = 3.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.SpaceBetween
                                    ) {
                                        Text(
                                            text = if (isExpandedMore) "收起".loc else "查看全部 (%d)".loc(projGroup.conversations.size),
                                            fontSize = 12.sp,
                                            fontWeight = FontWeight.Medium,
                                            color = colors.textMuted,
                                            maxLines = 1
                                        )
                                        Icon(
                                            imageVector = if (isExpandedMore) Icons.Default.KeyboardArrowUp else Icons.Default.ChevronRight,
                                            contentDescription = null,
                                            tint = colors.textMuted,
                                            modifier = Modifier.size(15.dp)
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // Lightweight "+ Add or Open Project" entry at the bottom of Projects list
            item(key = "projects_add_or_open_footer") {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(onyxRadius.cardShape)
                        .background(colors.surface)
                        .border(0.6.dp, colors.border, onyxRadius.cardShape)
                        .clickable(onClick = onAddOrOpenProjectTap)
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp, Alignment.CenterHorizontally)
                ) {
                    Icon(
                        imageVector = Icons.Outlined.Add,
                        contentDescription = null,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(15.dp)
                    )
                    Text(
                        text = "添加或打开项目".loc,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.textSecondary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        } else if (conversations.isEmpty() && contentResults.isEmpty() && !isSearchingContent) {
            item(key = "empty_placeholder") {
                val activeFilter = selectedWorkspaceFilter
                Column(
                    modifier = Modifier
                        .animateItem(
                            placementSpec = spring(
                                dampingRatio = Spring.DampingRatioMediumBouncy,
                                stiffness = Spring.StiffnessLow
                            )
                        )
                        .fillMaxWidth()
                        .padding(vertical = 48.dp, horizontal = 16.dp),
                    verticalArrangement = Arrangement.Center,
                    horizontalAlignment = Alignment.CenterHorizontally
                ) {
                    Icon(
                        imageVector = when {
                            searchQuery.isNotEmpty() -> Icons.Default.Search
                            activeFilter != null && !activeFilter.isPureChat -> Icons.Default.Folder
                            else -> Icons.Default.ChatBubbleOutline
                        },
                        contentDescription = "Empty",
                        tint = colors.textMuted,
                        modifier = Modifier.size(44.dp)
                    )
                    Spacer(modifier = Modifier.height(12.dp))
                    Text(
                        text = when {
                            activeFilter != null && searchQuery.isNotEmpty() -> "在「%s」中未找到匹配会话".loc(activeFilter.displayName)
                            activeFilter != null -> "「%s」暂无会话".loc(activeFilter.displayName)
                            searchQuery.isEmpty() -> "暂无会话".loc
                            else -> "未找到匹配会话".loc
                        },
                        color = colors.textPrimary,
                        fontSize = 16.sp,
                        fontWeight = FontWeight.SemiBold,
                        textAlign = TextAlign.Center
                    )
                    Spacer(modifier = Modifier.height(4.dp))
                    Text(
                        text = when {
                            activeFilter != null -> "可点击右上角 + 新建会话，或返回全部会话".loc
                            searchQuery.isEmpty() -> "可点击右上角 + 开启新会话，或下拉刷新同步".loc
                            else -> "请尝试其他关键词搜索".loc
                        },
                        color = colors.textSecondary,
                        fontSize = 13.sp,
                        textAlign = TextAlign.Center
                    )
                    if (activeFilter != null) {
                        Spacer(modifier = Modifier.height(16.dp))
                        Button(
                            onClick = onClearWorkspaceFilter,
                            shape = onyxRadius.fieldShape,
                            colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                        ) {
                            Text("查看全部会话".loc)
                        }
                    } else if (searchQuery.isEmpty()) {
                        Spacer(modifier = Modifier.height(16.dp))
                        Button(
                            onClick = onRefresh,
                            shape = onyxRadius.fieldShape,
                            colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                        ) {
                            Text("刷新列表".loc)
                        }
                    }
                }
            }
        } else {
            items(displayGroups, key = { it.root.id }) { group ->
                val conversation = group.root
                val hasDraft = conversation.isDraft || hasDraftFor(conversation.id)
                val isFirst = conversation.id == firstConversationId
                val hasBranches = group.branches.isNotEmpty()

                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = if (isFirst) 6.dp else 4.5.dp)
                        .animateItem(
                            placementSpec = spring(
                                dampingRatio = Spring.DampingRatioNoBouncy,
                                stiffness = Spring.StiffnessMediumLow
                            )
                        )
                ) {
                    SwipeableConversationCard(
                        modifier = Modifier
                            .offset { androidx.compose.ui.unit.IntOffset(if (isFirst) firstCardPeekOffset.toInt() else 0, 0) },
                        conversation = conversation,
                        hasDraft = hasDraft,
                        isEmbeddedBranchChild = false,
                        isSelected = selectedConversationId != null && selectedConversationId == conversation.id,
                        isSwiped = (swipedConversationId == conversation.id),
                        onSwipeOpened = {
                            tipsPrefs.edit().putBoolean("has_seen_swipe_gesture_hint", true).apply()
                            onSwipedConversationIdChange(conversation.id)
                        },
                        onSwipeClosed = {
                            if (swipedConversationId == conversation.id) {
                                onSwipedConversationIdChange(null)
                            }
                        },
                        onStartDrag = {
                            if (swipedConversationId != null && swipedConversationId != conversation.id) {
                                onSwipedConversationIdChange(null)
                            }
                        },
                        onClick = {
                            if (swipedConversationId != null) {
                                onSwipedConversationIdChange(null)
                            } else {
                                onSelect(
                                    conversation.id,
                                    conversation.displayTitle,
                                    false,
                                    conversation.isUnread,
                                    conversation.status,
                                    conversation.lastModifiedTime
                                )
                            }
                        },
                        onWorkspaceTap = {
                            if (swipedConversationId != null) {
                                onSwipedConversationIdChange(null)
                            } else {
                                onWorkspaceTagTap(conversation)
                            }
                        },
                        onWorkspaceIconBoundsChanged = if (isFirst) onFirstCardWorkspaceIconBoundsChanged else null,
                        onLongClick = { onRename(conversation) },
                        onDelete = {
                            onSwipedConversationIdChange(null)
                            onDelete(conversation)
                        },
                        onPin = {
                            onSwipedConversationIdChange(null)
                            onPin(conversation)
                        },
                        onArchive = {
                            onSwipedConversationIdChange(null)
                            onArchive(conversation)
                        }
                    )

                    if (hasBranches) {
                        val hasAction = group.branches.any { it.status.needsAction }
                        val isExpanded = when {
                            isSearchingBranches -> conversation.id !in searchCollapsedBranchParentIds
                            hasAction -> conversation.id !in manuallyCollapsedActionBranchParentIds
                            else -> conversation.id in expandedBranchParentIds
                        }
                        val aggStatus = when {
                            hasAction -> BranchAggregateStatus.ACTION
                            group.branches.any { it.status.isError } -> BranchAggregateStatus.ERROR
                            group.branches.any { it.isWorking } -> BranchAggregateStatus.WORKING
                            group.branches.any { it.isDraft || hasDraftFor(it.id) } -> BranchAggregateStatus.DRAFT
                            group.branches.any { it.isUnread } -> BranchAggregateStatus.UNREAD
                            else -> BranchAggregateStatus.NONE
                        }

                        BranchGroupDrawer(
                            branches = group.branches,
                            isExpanded = isExpanded,
                            aggregateStatus = aggStatus,
                            hasDraftFor = hasDraftFor,
                            swipedConversationId = swipedConversationId,
                            onSwipedConversationIdChange = { id ->
                                if (id != null) {
                                    tipsPrefs.edit().putBoolean("has_seen_swipe_gesture_hint", true).apply()
                                }
                                onSwipedConversationIdChange(id)
                            },
                            onToggle = {
                                onSwipedConversationIdChange(null)
                                onToggleBranchGroup(conversation.id, hasAction)
                            },
                            onSelectChild = { child ->
                                if (swipedConversationId != null) {
                                    onSwipedConversationIdChange(null)
                                } else {
                                    onSelect(
                                        child.id,
                                        child.displayTitle,
                                        false,
                                        child.isUnread,
                                        child.status,
                                        child.lastModifiedTime
                                    )
                                }
                            },
                            onLongClickChild = { child -> onRename(child) },
                            onDeleteChild = { child ->
                                onSwipedConversationIdChange(null)
                                onDelete(child)
                            }
                        )
                    }
                }
            }
        }

        if (selectedWorkspaceFilter == null && searchQuery.isBlank() && archivedCount > 0) {
            item(key = "archived_conversations_footer") {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 6.dp)
                        .clip(onyxRadius.cardShape)
                        .clickable { onSelectWorkspaceFilter(WorkspaceFilter.Archived) }
                        .padding(vertical = 10.dp),
                    horizontalArrangement = Arrangement.Center,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Icon(
                        imageVector = Icons.Default.Inventory2,
                        contentDescription = null,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(14.dp)
                    )
                    Spacer(modifier = Modifier.width(6.dp))
                    Text(
                        text = "已归档会话 (%d)".loc(archivedCount),
                        color = colors.textSecondary,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Medium
                    )
                    Spacer(modifier = Modifier.width(4.dp))
                    Icon(
                        imageVector = Icons.Default.ChevronRight,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(14.dp)
                    )
                }
            }
        }

        // 对话内容命中（language_server 全文搜索），与上面的标题/工作区匹配并列
        if (searchQuery.isNotBlank() && (contentResults.isNotEmpty() || isSearchingContent)) {
            item(key = "content_hits_header") {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(top = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = "对话内容匹配".loc,
                        color = colors.textSecondary,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                    if (isSearchingContent) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(12.dp),
                            strokeWidth = 1.5.dp,
                            color = colors.textMuted
                        )
                    }
                }
            }
            items(contentResults, key = { "hit_${it.cascadeId}" }) { hit ->
                ContentHitCard(
                    hit = hit,
                    onClick = {
                        if (swipedConversationId != null) {
                            onSwipedConversationIdChange(null)
                        } else {
                            onSelectContentHit(hit)
                        }
                    }
                )
            }
        }
    }
}

@Composable
private fun ContentHitCard(
    hit: com.antigravity.mobile.data.model.ConversationSearchResult,
    onClick: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val highlight = colors.accentOrange.copy(alpha = 0.28f)
    val annotated = remember(hit.snippet, hit.snippetMatchRanges, highlight) {
        androidx.compose.ui.text.buildAnnotatedString {
            append(hit.snippet)
            com.antigravity.mobile.ui.util.highlightRanges(hit.snippet, hit.snippetMatchRanges).forEach { r ->
                addStyle(
                    androidx.compose.ui.text.SpanStyle(background = highlight, fontWeight = FontWeight.SemiBold),
                    r.first,
                    r.last + 1
                )
            }
        }
    }
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(top = 6.dp)
            .clip(onyxRadius.cardShape)
            .background(colors.surface)
            .border(0.5.dp, colors.border, onyxRadius.cardShape)
            .clickable(onClick = onClick)
            .padding(horizontal = 14.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        Text(
            text = hit.title.ifBlank { "未命名会话".loc },
            color = colors.textPrimary,
            fontSize = 15.sp,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )
        if (hit.snippet.isNotBlank()) {
            Text(
                text = annotated,
                color = colors.textSecondary,
                fontSize = 13.sp,
                lineHeight = 18.sp,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis
            )
        }
        val wsName = hit.workspaceName?.trim().orEmpty()
        val metaText = when {
            hit.isSideQuestion && wsName.isNotEmpty() -> "↳ /btw · $wsName"
            hit.isSideQuestion -> "↳ /btw"
            else -> wsName
        }
        if (metaText.isNotEmpty()) {
            Text(text = metaText, color = colors.textMuted, fontSize = 12.sp, maxLines = 1)
        }
    }
}

@Composable
private fun WorkspaceFilterCapsule(
    activeFilter: WorkspaceFilter,
    options: List<WorkspaceFilterOption>,
    totalVisibleCount: Int,
    archivedCount: Int = 0,
    workspaceTotalCount: Int,
    hiddenPendingApprovalCount: Int = 0,
    conversationSortOrder: String = com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT,
    onSelectSortOrder: (String) -> Unit = {},
    onSelectFilter: (WorkspaceFilter) -> Unit,
    onClear: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    var menuExpanded by remember { mutableStateOf(false) }
    val isActiveScheduled = options.firstOrNull { it.filter == activeFilter }?.isScheduledTask == true

    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(onyxRadius.fieldShape)
            .background(colors.surface)
            .border(0.8.dp, colors.accentIndigo.copy(alpha = 0.28f), onyxRadius.fieldShape)
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Box(modifier = Modifier.weight(1f)) {
            Row(
                modifier = Modifier
                    .clip(onyxRadius.fieldShape)
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null
                    ) { menuExpanded = true }
                    .padding(vertical = 1.dp, horizontal = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(5.dp)
            ) {
                Icon(
                    imageVector = when {
                        activeFilter.isStarred -> Icons.Default.Star
                        activeFilter.isArchived -> Icons.Default.Inventory2
                        activeFilter.isPureChat -> Icons.Default.ChatBubbleOutline
                        else -> Icons.Default.Folder
                    },
                    contentDescription = null,
                    tint = if (activeFilter.isStarred) Color(0xFFF59E0B) else colors.accentIndigo,
                    modifier = Modifier.size(14.dp)
                )
                Text(
                    text = activeFilter.displayName,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                    fontFamily = if (activeFilter.isPureChat || activeFilter.isArchived || activeFilter.isStarred) FontFamily.Default else FontFamily.Monospace,
                    color = colors.textPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                if (isActiveScheduled) {
                    Icon(
                        imageVector = Icons.Default.Alarm,
                        contentDescription = "定时任务".loc,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(13.dp)
                    )
                }
                Icon(
                    imageVector = Icons.Default.KeyboardArrowDown,
                    contentDescription = "切换工作区".loc,
                    tint = colors.textSecondary,
                    modifier = Modifier.size(16.dp)
                )
            }

            OnyxDropdownMenu(
                expanded = menuExpanded,
                onDismissRequest = { menuExpanded = false }
            ) {
                DropdownMenuItem(
                    text = {
                        Text(
                            text = "全部会话 (%d)".loc(totalVisibleCount),
                            color = colors.textPrimary,
                            fontSize = 14.sp
                        )
                    },
                    leadingIcon = {
                        Icon(
                            imageVector = Icons.Default.Inbox,
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(18.dp)
                        )
                    },
                    onClick = {
                        menuExpanded = false
                        onClear()
                    }
                )
                if (options.isNotEmpty()) {
                    HorizontalDivider(thickness = 0.5.dp, color = colors.border)
                    options.forEach { opt ->
                        val isCurrent = opt.filter == activeFilter
                        DropdownMenuItem(
                            text = {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                                ) {
                                    Text(
                                        text = "${opt.filter.displayName} (${opt.count})",
                                        color = if (isCurrent) colors.accentIndigo else colors.textPrimary,
                                        fontWeight = if (isCurrent) FontWeight.SemiBold else FontWeight.Normal,
                                        fontSize = 14.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f, fill = false)
                                    )
                                    if (opt.isScheduledTask) {
                                        Icon(
                                            imageVector = Icons.Default.Alarm,
                                            contentDescription = "定时任务".loc,
                                            tint = if (isCurrent) colors.accentIndigo else colors.textMuted,
                                            modifier = Modifier.size(14.dp)
                                        )
                                    }
                                }
                            },
                            leadingIcon = {
                                Icon(
                                    imageVector = when {
                                        opt.filter.isStarred -> Icons.Default.Star
                                        opt.filter.isArchived -> Icons.Default.Inventory2
                                        opt.filter.isPureChat -> Icons.Default.ChatBubbleOutline
                                        else -> Icons.Default.Folder
                                    },
                                    contentDescription = null,
                                    tint = when {
                                        opt.filter.isStarred -> Color(0xFFF59E0B)
                                        isCurrent -> colors.accentIndigo
                                        else -> colors.textSecondary
                                    },
                                    modifier = Modifier.size(18.dp)
                                )
                            },
                            trailingIcon = if (isCurrent) {
                                {
                                    Icon(
                                        imageVector = Icons.Default.Check,
                                        contentDescription = null,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(17.dp)
                                    )
                                }
                            } else null,
                            onClick = {
                                menuExpanded = false
                                onSelectFilter(opt.filter)
                            }
                        )
                    }
                }
                HorizontalDivider(thickness = 0.5.dp, color = colors.border)
                DropdownMenuItem(
                    text = {
                        Text(
                            text = "会话排序".loc,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textSecondary
                        )
                    },
                    enabled = false,
                    onClick = {}
                )
                val isRecentSort = conversationSortOrder != com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_CREATED
                DropdownMenuItem(
                    text = {
                        Text(
                            text = "最近活跃".loc,
                            color = if (isRecentSort) colors.accentIndigo else colors.textPrimary,
                            fontWeight = if (isRecentSort) FontWeight.SemiBold else FontWeight.Normal,
                            fontSize = 14.sp
                        )
                    },
                    leadingIcon = {
                        Icon(
                            imageVector = Icons.Default.Schedule,
                            contentDescription = null,
                            tint = if (isRecentSort) colors.accentIndigo else colors.textSecondary,
                            modifier = Modifier.size(18.dp)
                        )
                    },
                    trailingIcon = if (isRecentSort) {
                        {
                            Icon(
                                imageVector = Icons.Default.Check,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(17.dp)
                            )
                        }
                    } else null,
                    onClick = {
                        menuExpanded = false
                        onSelectSortOrder(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT)
                    }
                )
                DropdownMenuItem(
                    text = {
                        Text(
                            text = "创建时间".loc,
                            color = if (!isRecentSort) colors.accentIndigo else colors.textPrimary,
                            fontWeight = if (!isRecentSort) FontWeight.SemiBold else FontWeight.Normal,
                            fontSize = 14.sp
                        )
                    },
                    leadingIcon = {
                        Icon(
                            imageVector = Icons.Default.CalendarToday,
                            contentDescription = null,
                            tint = if (!isRecentSort) colors.accentIndigo else colors.textSecondary,
                            modifier = Modifier.size(18.dp)
                        )
                    },
                    trailingIcon = if (!isRecentSort) {
                        {
                            Icon(
                                imageVector = Icons.Default.Check,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(17.dp)
                            )
                        }
                    } else null,
                    onClick = {
                        menuExpanded = false
                        onSelectSortOrder(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_CREATED)
                    }
                )
            }
        }

        Text(
            text = if (workspaceTotalCount == 1) "1 个会话".loc else "%d 个会话".loc(workspaceTotalCount),
            fontSize = 12.sp,
            fontWeight = FontWeight.Medium,
            color = colors.textSecondary,
            maxLines = 1,
            softWrap = false
        )

        Icon(
            imageVector = Icons.Default.Cancel,
            contentDescription = "退出项目筛选".loc,
            tint = colors.textMuted,
            modifier = Modifier
                .size(18.dp)
                .clip(CircleShape)
                .clickable(onClick = onClear)
        )
    }
}

@Composable
private fun BranchGroupDrawer(
    branches: List<ConversationItem>,
    isExpanded: Boolean,
    aggregateStatus: BranchAggregateStatus,
    hasDraftFor: (String) -> Boolean,
    swipedConversationId: String?,
    onSwipedConversationIdChange: (String?) -> Unit,
    onToggle: () -> Unit,
    onSelectChild: (ConversationItem) -> Unit,
    onLongClickChild: (ConversationItem) -> Unit,
    onDeleteChild: (ConversationItem) -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val countLabel = if (branches.size == 1) "1 个旁路".loc else "%d 个旁路".loc(branches.size)
    val previewTitle = branches.firstOrNull()?.displayTitle?.trim().orEmpty()
    val chevronRotation by animateFloatAsState(
        targetValue = if (isExpanded) 180f else 0f,
        animationSpec = tween(durationMillis = 240, easing = FastOutSlowInEasing),
        label = "BranchDrawerChevron"
    )
    val stemAlpha by animateFloatAsState(
        targetValue = if (isExpanded) 1f else 0f,
        animationSpec = tween(durationMillis = 200, easing = FastOutSlowInEasing),
        label = "BranchDrawerStemAlpha"
    )
    val onyxRadius = LocalOnyxRadius.current
    val drawerShape = onyxRadius.cardBottomShape
    val trayBg = when {
        colors.useNord -> Color(0xFF333947)
        colors.isDark -> Color(0xFF151519)
        else -> Color(0xFFECEDF4)
    }
    val borderColor = colors.accentIndigo.copy(alpha = if (colors.isDark) 0.24f else 0.17f)
    // Opaque pre-blended connector tone eliminates any alpha double-compositing at T-junctions
    val connectorColor = when {
        colors.useNord -> Color(0xFF577281)
        colors.isDark -> Color(0xFF3A3A73)
        else -> Color(0xFFB8B8E6)
    }
    val topHairlineColor = if (colors.isDark) Color.White.copy(alpha = 0.08f) else Color.Black.copy(alpha = 0.07f)
    val topShadowColor = Color.Black.copy(alpha = if (colors.isDark) 0.28f else 0.055f)

    Box(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 12.dp)
            .clip(drawerShape)
            .background(trayBg)
            .drawWithContent {
                drawContent()
                val strokePx = 0.75.dp.toPx()
                val inset = strokePx / 2f
                val r = 12.dp.toPx().coerceAtMost((size.width - strokePx) / 2f).coerceAtMost(size.height - inset)
                val borderPath = Path().apply {
                    moveTo(inset, 0f)
                    lineTo(inset, size.height - inset - r)
                    quadraticTo(inset, size.height - inset, inset + r, size.height - inset)
                    lineTo(size.width - inset - r, size.height - inset)
                    quadraticTo(size.width - inset, size.height - inset, size.width - inset, size.height - inset - r)
                    lineTo(size.width - inset, 0f)
                }
                drawPath(
                    path = borderPath,
                    color = borderColor,
                    style = Stroke(width = strokePx, cap = StrokeCap.Butt, join = StrokeJoin.Round)
                )
            }
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            // Fixed-height header row (prevents any vertical height jitter between collapsed & expanded)
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(35.dp)
                    .clickable(onClick = onToggle)
                    .drawBehind {
                        if (stemAlpha > 0.01f) {
                            val spineX = 16.dp.toPx()
                            val stemH = 7.dp.toPx()
                            drawLine(
                                color = connectorColor.copy(alpha = stemAlpha),
                                start = androidx.compose.ui.geometry.Offset(spineX, size.height - stemH),
                                end = androidx.compose.ui.geometry.Offset(spineX, size.height + 1f),
                                strokeWidth = 1.5.dp.toPx(),
                                cap = StrokeCap.Round
                            )
                        }
                    }
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(horizontal = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                ) {
                    Icon(
                        imageVector = Icons.AutoMirrored.Outlined.LiveHelp,
                        contentDescription = null,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(12.dp)
                    )
                    Text(
                        text = countLabel,
                        color = colors.accentIndigo,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        softWrap = false
                    )
                    if (!isExpanded && previewTitle.isNotEmpty()) {
                        Text(
                            text = "·",
                            color = colors.textSecondary.copy(alpha = 0.75f),
                            fontSize = 12.sp
                        )
                        Text(
                            text = previewTitle,
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                    } else {
                        Spacer(modifier = Modifier.weight(1f))
                    }

                    if (!isExpanded) {
                        when (aggregateStatus) {
                            BranchAggregateStatus.ACTION -> {
                                Text(
                                    text = "待审批".loc,
                                    color = colors.accentBlue,
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.Bold,
                                    maxLines = 1,
                                    softWrap = false,
                                    modifier = Modifier
                                        .clip(onyxRadius.microShape)
                                        .background(colors.accentBlue.copy(alpha = 0.15f))
                                        .padding(horizontal = 5.5.dp, vertical = 1.5.dp)
                                )
                            }
                            BranchAggregateStatus.ERROR -> {
                                Text(
                                    text = "错误".loc,
                                    color = colors.accentRed,
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.Bold,
                                    maxLines = 1,
                                    softWrap = false,
                                    modifier = Modifier
                                        .clip(onyxRadius.microShape)
                                        .background(colors.accentRed.copy(alpha = 0.15f))
                                        .padding(horizontal = 5.5.dp, vertical = 1.5.dp)
                                )
                            }
                            BranchAggregateStatus.WORKING -> {
                                Row(
                                    modifier = Modifier
                                        .clip(onyxRadius.microShape)
                                        .background(colors.accentGreen.copy(alpha = 0.15f))
                                        .padding(horizontal = 5.5.dp, vertical = 1.5.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(3.5.dp)
                                ) {
                                    CircularProgressIndicator(
                                        modifier = Modifier.size(9.dp),
                                        strokeWidth = 1.4.dp,
                                        color = colors.accentGreen
                                    )
                                    Text(
                                        text = "工作中".loc,
                                        color = colors.accentGreen,
                                        fontSize = 11.sp,
                                        fontWeight = FontWeight.Bold,
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }
                            BranchAggregateStatus.DRAFT -> {
                                Text(
                                    text = "草稿".loc,
                                    color = colors.accentYellow,
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.Bold,
                                    maxLines = 1,
                                    softWrap = false,
                                    modifier = Modifier
                                        .clip(onyxRadius.microShape)
                                        .background(colors.accentYellow.copy(alpha = 0.15f))
                                        .padding(horizontal = 5.dp, vertical = 1.5.dp)
                                )
                            }
                            BranchAggregateStatus.UNREAD -> {
                                UnreadDot(modifier = Modifier.size(14.dp))
                            }
                            BranchAggregateStatus.NONE -> Unit
                        }
                    } else {
                        Text(
                            text = "收起".loc,
                            color = colors.textSecondary,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            softWrap = false
                        )
                    }

                    Icon(
                        imageVector = Icons.Default.KeyboardArrowDown,
                        contentDescription = null,
                        tint = colors.textSecondary.copy(alpha = 0.85f),
                        modifier = Modifier
                            .size(15.dp)
                            .graphicsLayer { rotationZ = chevronRotation }
                    )
                }
            }

            AnimatedVisibility(
                visible = isExpanded,
                enter = expandVertically(
                    animationSpec = tween(durationMillis = 260, easing = FastOutSlowInEasing),
                    expandFrom = Alignment.Top
                ) + fadeIn(animationSpec = tween(durationMillis = 200)),
                exit = shrinkVertically(
                    animationSpec = tween(durationMillis = 220, easing = FastOutSlowInEasing),
                    shrinkTowards = Alignment.Top
                ) + fadeOut(animationSpec = tween(durationMillis = 150))
            ) {
                Column(modifier = Modifier.fillMaxWidth()) {
                    branches.forEachIndexed { idx, child ->
                        val isLast = idx == branches.lastIndex
                        val bottomPad = if (isLast) 8.dp else 6.dp
                        val childHasDraft = child.isDraft || hasDraftFor(child.id)

                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .drawBehind {
                                    val spineX = 16.dp.toPx()
                                    val endX = 27.dp.toPx()
                                    val strokePx = 1.5.dp.toPx()
                                    val bottomPadPx = bottomPad.toPx()
                                    val cardHeight = (size.height - bottomPadPx).coerceAtLeast(1f)
                                    val midY = cardHeight / 2f
                                    val r = 6.dp.toPx().coerceAtMost((midY - 1f).coerceAtLeast(0f)).coerceAtMost(endX - spineX)

                                    val elbowPath = Path().apply {
                                        if (!isLast) {
                                            moveTo(spineX, (midY - r).coerceAtLeast(0f))
                                            quadraticTo(spineX, midY, spineX + r, midY)
                                            lineTo(endX, midY)
                                        } else {
                                            moveTo(spineX, -0.5f)
                                            lineTo(spineX, (midY - r).coerceAtLeast(0f))
                                            quadraticTo(spineX, midY, spineX + r, midY)
                                            lineTo(endX, midY)
                                        }
                                    }
                                    if (!isLast) {
                                        drawLine(
                                            color = connectorColor,
                                            start = androidx.compose.ui.geometry.Offset(spineX, -0.5f),
                                            end = androidx.compose.ui.geometry.Offset(spineX, size.height + 0.5f),
                                            strokeWidth = strokePx,
                                            cap = StrokeCap.Butt
                                        )
                                    }
                                    drawPath(
                                        path = elbowPath,
                                        color = connectorColor,
                                        style = Stroke(width = strokePx, cap = StrokeCap.Round, join = StrokeJoin.Round)
                                    )
                                }
                                .padding(start = 28.dp, end = 8.dp, bottom = bottomPad)
                        ) {
                            SwipeableConversationCard(
                                conversation = child,
                                hasDraft = childHasDraft,
                                isEmbeddedBranchChild = true,
                                isSwiped = (swipedConversationId == child.id),
                                onSwipeOpened = { onSwipedConversationIdChange(child.id) },
                                onSwipeClosed = {
                                    if (swipedConversationId == child.id) {
                                        onSwipedConversationIdChange(null)
                                    }
                                },
                                onStartDrag = {
                                    if (swipedConversationId != null && swipedConversationId != child.id) {
                                        onSwipedConversationIdChange(null)
                                    }
                                },
                                onClick = { onSelectChild(child) },
                                onWorkspaceTap = { onSelectChild(child) },
                                onLongClick = { onLongClickChild(child) },
                                onDelete = { onDeleteChild(child) }
                            )
                        }
                    }
                }
            }
        }

        // Top tucked lip hairline + subtle recess shadow directly beneath the parent card
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .align(Alignment.TopCenter)
        ) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(0.5.dp)
                    .background(topHairlineColor)
            )
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(3.5.dp)
                    .background(
                        Brush.verticalGradient(
                            colors = listOf(topShadowColor, Color.Transparent)
                        )
                    )
            )
        }
    }
}

@Composable
private fun SwipeableConversationCard(
    conversation: ConversationItem,
    hasDraft: Boolean,
    isEmbeddedBranchChild: Boolean = false,
    isSelected: Boolean = false,
    isSwiped: Boolean,
    onSwipeOpened: () -> Unit,
    onSwipeClosed: () -> Unit,
    onStartDrag: () -> Unit,
    onClick: () -> Unit,
    onWorkspaceTap: () -> Unit,
    onWorkspaceIconBoundsChanged: ((Rect) -> Unit)? = null,
    onLongClick: () -> Unit,
    onDelete: () -> Unit,
    onPin: () -> Unit = {},
    onArchive: () -> Unit = {},
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val density = LocalDensity.current
    val coroutineScope = rememberCoroutineScope()
    val canPin = !conversation.isSideQuestion
    val canArchive = !conversation.isDraft && !conversation.isSideQuestion
    val leadingWidthDp = if (!canPin) 0.dp else if (isEmbeddedBranchChild) 54.dp else 72.dp
    val trailingWidthDp = if (isEmbeddedBranchChild) {
        if (canArchive) 96.dp else 54.dp
    } else {
        if (canArchive) 124.dp else 72.dp
    }
    val actionCircleSize = if (isEmbeddedBranchChild) 30.dp else 40.dp
    val actionIconSize = if (isEmbeddedBranchChild) 15.dp else 20.dp
    val clipShape = if (isEmbeddedBranchChild) onyxRadius.fieldShape else onyxRadius.cardShape
    val maxLeftRevealPx = if (canPin) with(density) { leadingWidthDp.toPx() } else 0f
    val maxRightRevealPx = with(density) { trailingWidthDp.toPx() }
    val offsetX = remember { Animatable(0f) }
    val haptic = com.antigravity.mobile.ui.util.rememberHaptic()

    LaunchedEffect(isSwiped) {
        if (!isSwiped && offsetX.value != 0f) {
            offsetX.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow))
        }
    }

    Box(
        modifier = modifier
            .fillMaxWidth()
            .clip(clipShape),
        contentAlignment = Alignment.Center
    ) {
        // Background Left: iOS-style circular orange pin button (only composed while swiping right)
        if (canPin && offsetX.value > 0.5f) {
            Box(
                modifier = Modifier.matchParentSize(),
                contentAlignment = Alignment.CenterStart
            ) {
                Box(
                    modifier = Modifier
                        .width(leadingWidthDp)
                        .fillMaxHeight(),
                    contentAlignment = Alignment.Center
                ) {
                    Box(
                        modifier = Modifier
                            .size(actionCircleSize)
                            .clip(CircleShape)
                            .background(if (conversation.isPinned) colors.textMuted else colors.accentOrange)
                            .clickable {
                                haptic.medium()
                                onSwipeClosed()
                                coroutineScope.launch {
                                    offsetX.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow))
                                }
                                onPin()
                            },
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Default.PushPin,
                            contentDescription = if (conversation.isPinned) "取消置顶".loc else "置顶".loc,
                            tint = Color.White,
                            modifier = Modifier.size(actionIconSize)
                        )
                    }
                }
            }
        }

        // Background Right: archive + delete circular buttons (only composed while swiping left)
        if (offsetX.value < -0.5f) {
            Box(
                modifier = Modifier.matchParentSize(),
                contentAlignment = Alignment.CenterEnd
            ) {
                Row(
                    modifier = Modifier
                        .width(trailingWidthDp)
                        .fillMaxHeight()
                        .padding(horizontal = if (isEmbeddedBranchChild) 6.dp else 10.dp),
                    horizontalArrangement = Arrangement.spacedBy(if (isEmbeddedBranchChild) 8.dp else 10.dp, Alignment.CenterHorizontally),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    if (canArchive) {
                        Box(
                            modifier = Modifier
                                .size(actionCircleSize)
                                .clip(CircleShape)
                                .background(if (conversation.isArchived) colors.accentIndigo else Color(0xFF64748B))
                                .clickable {
                                    haptic.medium()
                                    onSwipeClosed()
                                    coroutineScope.launch {
                                        offsetX.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow))
                                    }
                                    onArchive()
                                },
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = if (conversation.isArchived) Icons.Default.Unarchive else Icons.Default.Archive,
                                contentDescription = if (conversation.isArchived) "取消归档".loc else "归档".loc,
                                tint = if (conversation.isArchived) colors.onAccent else Color.White,
                                modifier = Modifier.size(if (isEmbeddedBranchChild) 15.dp else 19.dp)
                            )
                        }
                    }
                    Box(
                        modifier = Modifier
                            .size(actionCircleSize)
                            .clip(CircleShape)
                            .background(colors.accentRed)
                            .clickable {
                                haptic.medium()
                                onSwipeClosed()
                                coroutineScope.launch {
                                    offsetX.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow))
                                }
                                onDelete()
                            },
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Default.Delete,
                            contentDescription = "删除".loc,
                            tint = Color.White,
                            modifier = Modifier.size(actionIconSize)
                        )
                    }
                }
            }
        }

        // Foreground Card
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .offset { IntOffset(offsetX.value.roundToInt(), 0) }
                .draggable(
                    state = rememberDraggableState { delta ->
                        onStartDrag()
                        coroutineScope.launch {
                            val newOffset = (offsetX.value + delta).coerceIn(-maxRightRevealPx, maxLeftRevealPx)
                            offsetX.snapTo(newOffset)
                        }
                    },
                    orientation = Orientation.Horizontal,
                    onDragStarted = {
                        onStartDrag()
                    },
                    onDragStopped = { velocity ->
                        coroutineScope.launch {
                            val targetOffset = when {
                                velocity < -500f || offsetX.value < -maxRightRevealPx / 2 -> {
                                    haptic.light()
                                    -maxRightRevealPx
                                }
                                canPin && (velocity > 500f || offsetX.value > maxLeftRevealPx / 2) -> {
                                    haptic.light()
                                    maxLeftRevealPx
                                }
                                else -> 0f
                            }
                            if (targetOffset != 0f) {
                                onSwipeOpened()
                            } else {
                                onSwipeClosed()
                            }
                            offsetX.animateTo(targetOffset, spring(stiffness = Spring.StiffnessMediumLow))
                        }
                    }
                )
        ) {
            ConversationCard(
                conversation = conversation,
                hasDraft = hasDraft,
                isEmbeddedBranchChild = isEmbeddedBranchChild,
                isSelected = isSelected,
                onClick = {
                    if (offsetX.value != 0f) {
                        onSwipeClosed()
                        coroutineScope.launch {
                            offsetX.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow))
                        }
                    } else {
                        onClick()
                    }
                },
                onWorkspaceTap = {
                    if (offsetX.value != 0f) {
                        onSwipeClosed()
                        coroutineScope.launch {
                            offsetX.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow))
                        }
                    } else {
                        onWorkspaceTap()
                    }
                },
                onWorkspaceIconBoundsChanged = onWorkspaceIconBoundsChanged,
                onLongClick = {
                    if (offsetX.value != 0f) {
                        onSwipeClosed()
                        coroutineScope.launch {
                            offsetX.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow))
                        }
                    } else if (!conversation.isDraft) {
                        haptic.longPress()
                        onLongClick()
                    }
                }
            )
        }
    }
}

private val ConversationCardCompactTextStyle = TextStyle(
    platformStyle = PlatformTextStyle(includeFontPadding = false)
)

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun ConversationCard(
    conversation: ConversationItem,
    hasDraft: Boolean = false,
    isEmbeddedBranchChild: Boolean = false,
    isSelected: Boolean = false,
    onClick: () -> Unit,
    onWorkspaceTap: (() -> Unit)? = null,
    onWorkspaceIconBoundsChanged: ((Rect) -> Unit)? = null,
    onLongClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current

    if (conversation.isSideQuestion) {
        if (isEmbeddedBranchChild) {
            val innerCardBg = if (colors.isDark) colors.surfaceVariant else colors.surface
            val innerCardBorder = if (colors.isDark) {
                Color.White.copy(alpha = 0.08f)
            } else {
                colors.border.copy(alpha = 0.45f)
            }
            Card(
                modifier = modifier
                    .fillMaxWidth()
                    .clip(onyxRadius.fieldShape)
                    .border(0.5.dp, innerCardBorder, onyxRadius.fieldShape)
                    .combinedClickable(
                        onClick = onClick,
                        onLongClick = onLongClick
                    ),
                shape = onyxRadius.fieldShape,
                colors = CardDefaults.cardColors(containerColor = innerCardBg),
                elevation = CardDefaults.cardElevation(defaultElevation = if (colors.isDark) 0.dp else 0.5.dp)
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 10.dp, vertical = 8.5.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                ) {
                    Text(
                        text = conversation.displayTitle,
                        color = colors.textPrimary,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f)
                    )
                    val timeStr = conversation.relativeTimeString
                    if (timeStr.isNotBlank()) {
                        Text(
                            text = timeStr,
                            color = colors.textSecondary,
                            fontSize = 11.sp,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                    if (conversation.isWorking || conversation.status.needsAction || conversation.status.isError) {
                        StatusBadge(status = conversation.status, hasRunningTasks = conversation.hasRunningTasks)
                    } else if (hasDraft || conversation.isDraft) {
                        DraftBadge()
                    } else if (conversation.isUnread) {
                        UnreadDot(modifier = Modifier.size(14.dp))
                    }
                }
            }
            return
        }

        Card(
            modifier = modifier
                .fillMaxWidth()
                .clip(onyxRadius.cardShape)
                .border(0.8.dp, colors.accentIndigo.copy(alpha = 0.24f), onyxRadius.cardShape)
                .combinedClickable(
                    onClick = onClick,
                    onLongClick = onLongClick
                ),
            shape = onyxRadius.cardShape,
            colors = CardDefaults.cardColors(containerColor = colors.surface)
        ) {
            Column(
                modifier = Modifier.padding(horizontal = 12.dp, vertical = 9.5.dp),
                verticalArrangement = Arrangement.spacedBy(4.5.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Row(
                        modifier = Modifier.weight(1f).padding(end = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp)
                    ) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Outlined.LiveHelp,
                            contentDescription = "旁路快问".loc,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(13.dp)
                        )
                        Text(
                            text = "旁路".loc,
                            color = colors.accentIndigo,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false,
                            modifier = Modifier
                                .clip(onyxRadius.microShape)
                                .background(colors.accentIndigo.copy(alpha = 0.12f))
                                .padding(horizontal = 5.dp, vertical = 1.dp)
                        )
                        Text(
                            text = conversation.displayTitle,
                            color = colors.textPrimary,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    if (conversation.isWorking || conversation.status.needsAction || conversation.status.isError) {
                        StatusBadge(status = conversation.status, hasRunningTasks = conversation.hasRunningTasks)
                    } else if (hasDraft || conversation.isDraft) {
                        DraftBadge()
                    } else if (conversation.isUnread) {
                        UnreadDot()
                    }
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    val subLabel = if (!conversation.branchParentTitle.isNullOrBlank()) {
                        "来自「%s」".loc(conversation.branchParentTitle)
                    } else {
                        conversation.workspaceName
                    }
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                        modifier = Modifier.weight(1f, fill = false)
                    ) {
                        Text(
                            text = subLabel,
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            fontFamily = FontFamily.Default,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        if (conversation.branchParentTitle.isNullOrBlank() && conversation.isScheduledTask && !conversation.isPureChat) {
                            Icon(
                                imageVector = Icons.Default.Alarm,
                                contentDescription = "定时任务".loc,
                                tint = colors.textMuted,
                                modifier = Modifier.size(12.dp)
                            )
                        }
                    }
                    val timeStr = conversation.relativeTimeString
                    if (timeStr.isNotBlank()) {
                        Text(
                            text = timeStr,
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            style = OnyxType.tabular
                        )
                    }
                }
            }
        }
        return
    }

    val indentPadding = (conversation.nestingDepth.coerceAtMost(3) * 14).dp

    val selectedCardBg = if (colors.isDark) Color(0xFF1F2430) else Color(0xFFF0F0F2)
    Card(
        modifier = modifier
            .fillMaxWidth()
            .padding(start = indentPadding)
            .shadow(
                elevation = if (isSelected) 0.dp else 1.dp,
                shape = onyxRadius.cardShape,
                ambientColor = Color.Black.copy(alpha = 0.04f),
                spotColor = Color.Black.copy(alpha = 0.08f)
            )
            .clip(onyxRadius.cardShape)
            .border(
                width = if (isSelected) 1.dp else 0.5.dp,
                color = if (isSelected) colors.separator else colors.border,
                shape = onyxRadius.cardShape
            )
            .combinedClickable(
                onClick = onClick,
                onLongClick = onLongClick
            ),
        shape = onyxRadius.cardShape,
        colors = CardDefaults.cardColors(containerColor = if (isSelected) selectedCardBg else colors.surface)
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 13.dp),
            verticalArrangement = Arrangement.spacedBy(7.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    modifier = Modifier.weight(1f).padding(end = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    if (conversation.isPinned) {
                        Icon(
                            imageVector = Icons.Default.PushPin,
                            contentDescription = "已置顶".loc,
                            tint = colors.accentOrange,
                            modifier = Modifier.size(14.dp)
                        )
                    }
                    if (conversation.nestingDepth > 0 || !conversation.parentConversationId.isNullOrBlank()) {
                        Icon(
                            imageVector = Icons.Default.SubdirectoryArrowRight,
                            contentDescription = "子代理".loc,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(15.dp)
                        )
                    }
                    if (conversation.hasSwarm) {
                        SwarmPixelBeeSprite(
                            name = "coordinator",
                            pose = if (conversation.isSwarmWorking) SwarmBeePose.WORKING else SwarmBeePose.LANDED,
                            width = 22.dp,
                            height = 18.dp,
                            contentDescription = "蜂群会话".loc
                        )
                    }
                    Text(
                        text = conversation.displayTitle,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        lineHeight = 22.sp,
                        style = ConversationCardCompactTextStyle,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }

                if (conversation.isWorking || conversation.status.needsAction || conversation.status.isError) {
                    StatusBadge(status = conversation.status, hasRunningTasks = conversation.hasRunningTasks)
                } else if (hasDraft || conversation.isDraft) {
                    DraftBadge()
                } else if (conversation.isUnread) {
                    UnreadDot()
                }
            }

            // Workspace & Step counts & Relative Time
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                    modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                        modifier = Modifier.weight(1f, fill = false)
                    ) {
                        // Preserve 24dp touch target without inflating the 17dp metadata row height.
                        Box(
                            modifier = Modifier
                                .layout { measurable, constraints ->
                                    val hitPx = 24.dp.roundToPx()
                                    val placeable = measurable.measure(
                                        constraints.copy(
                                            minWidth = hitPx,
                                            maxWidth = hitPx,
                                            minHeight = hitPx,
                                            maxHeight = hitPx
                                        )
                                    )
                                    val layoutSize = 17.dp.roundToPx()
                                    layout(layoutSize, layoutSize) {
                                        placeable.placeRelative(
                                            x = (layoutSize - placeable.width) / 2,
                                            y = (layoutSize - placeable.height) / 2
                                        )
                                    }
                                }
                                .then(
                                    if (onWorkspaceIconBoundsChanged != null) {
                                        Modifier.onGloballyPositioned { coords ->
                                            onWorkspaceIconBoundsChanged(coords.boundsInRoot())
                                        }
                                    } else {
                                        Modifier
                                    }
                                )
                                .then(
                                    if (onWorkspaceTap != null) {
                                        Modifier.clickable(
                                            interactionSource = remember { MutableInteractionSource() },
                                            indication = null,
                                            onClick = onWorkspaceTap
                                        )
                                    } else {
                                        Modifier
                                    }
                                ),
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = if (conversation.isPureChat) Icons.Default.ChatBubbleOutline else Icons.Default.Folder,
                                contentDescription = "Workspace",
                                tint = colors.textMuted,
                                modifier = Modifier.size(13.dp)
                            )
                        }
                        Text(
                            text = conversation.workspaceName,
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            lineHeight = 17.sp,
                            style = ConversationCardCompactTextStyle,
                            fontFamily = FontFamily.Monospace,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        if (conversation.isScheduledTask && !conversation.isPureChat) {
                            Icon(
                                imageVector = Icons.Default.Alarm,
                                contentDescription = "定时任务".loc,
                                tint = colors.textMuted,
                                modifier = Modifier.size(12.5.dp)
                            )
                        }
                    }
                    conversation.pullRequest?.let { pr ->
                        GitHubPRPillBadge(item = pr, compact = true)
                    }
                }

                val timeStr = conversation.relativeTimeString
                val metaText = if (conversation.isDraft) {
                    if (timeStr.isNotBlank()) "草稿 · %s".loc(timeStr) else "草稿".loc
                } else {
                    if (timeStr.isNotBlank()) "${conversation.stepCount} 步骤 · $timeStr".loc else "${conversation.stepCount} 步骤".loc
                }

                Text(
                    text = metaText,
                    color = colors.textSecondary,
                    fontSize = 12.sp,
                    lineHeight = 17.sp,
                    style = ConversationCardCompactTextStyle,
                    maxLines = 1,
                    softWrap = false
                )
            }
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun HomeTaskSectionCard(
    title: String,
    items: List<ConversationItem>,
    isCompletedSection: Boolean,
    isSidebarMode: Boolean,
    selectedConversationId: String?,
    onSelect: (cascadeId: String, title: String, isNew: Boolean, isUnread: Boolean, status: com.antigravity.mobile.data.model.ConversationStatus, lastModifiedTime: String?) -> Unit,
    onLongClick: (ConversationItem) -> Unit,
    completedReadIds: Set<String> = emptySet(),
    onCompletedTaskClick: ((String) -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val selectedRowBg = if (colors.isDark) Color.White.copy(alpha = 0.085f) else Color(0x100A0A0C)

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(bottom = 2.dp)
            .clip(onyxRadius.cardShape)
            .background(if (isSidebarMode) Color.Transparent else colors.surface)
            .then(
                if (isSidebarMode) Modifier
                else Modifier.border(0.6.dp, colors.border, onyxRadius.cardShape)
            )
            .padding(horizontal = if (isSidebarMode) 4.dp else 8.dp, vertical = 6.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp)
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 8.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Text(
                text = title,
                fontSize = 12.sp,
                fontWeight = FontWeight.SemiBold,
                color = colors.textMuted,
                maxLines = 1
            )
            Text(
                text = items.size.toString(),
                fontSize = 12.sp,
                style = OnyxType.tabular,
                color = colors.textMuted,
                maxLines = 1
            )
        }

        Column(
            modifier = Modifier.fillMaxWidth(),
            verticalArrangement = Arrangement.spacedBy(2.dp)
        ) {
            items.forEach { conv ->
                val isCurrentSelected = selectedConversationId != null && selectedConversationId == conv.id
                val isActionNeeded = !isCompletedSection && conv.status.needsAction
                val isRunningItem = !isCompletedSection && !isActionNeeded
                val isReadRetained = isCompletedSection && conv.id in completedReadIds
                val showStatusDot = !isReadRetained
                val dotColor = when {
                    isCompletedSection -> colors.accentBlue
                    isActionNeeded -> colors.accentOrange
                    else -> colors.accentBlue
                }
                val projectLabel = if (conv.isPureChat) "Chat" else conv.workspaceName
                val timeStr = if (isCompletedSection) {
                    ConversationItem.formatRelativeTime(HomeTasksPartition.completedSortEpochMs(conv))
                } else {
                    ConversationItem.formatRelativeTime(HomeTasksPartition.inProgressSortEpochMs(conv))
                }
                val titleColor = if (isReadRetained && !isCurrentSelected) {
                    colors.textSecondary
                } else {
                    colors.textPrimary
                }

                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(onyxRadius.fieldShape)
                        .background(if (isCurrentSelected) selectedRowBg else Color.Transparent)
                        .combinedClickable(
                            onClick = {
                                if (isCompletedSection) {
                                    onCompletedTaskClick?.invoke(conv.id)
                                }
                                onSelect(
                                    conv.id,
                                    conv.displayTitle,
                                    false,
                                    conv.isUnread,
                                    conv.status,
                                    conv.lastModifiedTime
                                )
                            },
                            onLongClick = { onLongClick(conv) }
                        )
                        .padding(horizontal = 6.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.Top,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .padding(top = 1.dp)
                            .size(14.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        if (isRunningItem) {
                            OnyxRunningBlueDot()
                        } else if (showStatusDot) {
                            Box(
                                modifier = Modifier
                                    .size(6.dp)
                                    .clip(CircleShape)
                                    .background(dotColor)
                            )
                        }
                    }

                    Column(
                        modifier = Modifier.weight(1f),
                        verticalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        Text(
                            text = conv.displayTitle,
                            fontSize = 13.sp,
                            fontWeight = when {
                                isCurrentSelected -> FontWeight.SemiBold
                                isCompletedSection && !isReadRetained -> FontWeight.Medium
                                else -> FontWeight.Normal
                            },
                            color = titleColor,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            Text(
                                text = projectLabel,
                                fontSize = 12.sp,
                                color = colors.textMuted,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false)
                            )
                            if (isActionNeeded) {
                                Text(
                                    text = "待审批".loc,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = colors.accentOrange,
                                    maxLines = 1,
                                    softWrap = false
                                )
                            } else if (!isCompletedSection && conv.swarmWorkingCount > 0) {
                                Text(
                                    text = "${"蜂群".loc} ${conv.swarmWorkingCount}",
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = colors.accentBlue,
                                    maxLines = 1,
                                    softWrap = false
                                )
                            }
                        }
                    }

                    if (!isCompletedSection && !isActionNeeded) {
                        OnyxRunningDots(
                            color = colors.textMuted,
                            modifier = Modifier.align(Alignment.CenterVertically)
                        )
                    } else if (timeStr.isNotBlank()) {
                        Text(
                            text = timeStr,
                            fontSize = 12.sp,
                            style = OnyxType.tabular,
                            color = colors.textMuted,
                            maxLines = 1,
                            softWrap = false,
                            modifier = Modifier.padding(top = 1.dp)
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun OnyxRunningDots(
    color: Color,
    modifier: Modifier = Modifier
) {
    val transition = rememberInfiniteTransition(label = "onyxRunningDots")
    val phase by transition.animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 1400, easing = androidx.compose.animation.core.LinearEasing),
            repeatMode = RepeatMode.Restart
        ),
        label = "onyxRunningDotsPhase"
    )
    val offsets = remember { floatArrayOf(0f, 0.75f, 0.25f, 0.5f) }
    fun dotAlpha(offset: Float): Float {
        val c = (phase + offset) % 1f
        return if (c < 0.3f) {
            0.2f + 0.8f * (c / 0.3f)
        } else {
            1f - 0.8f * ((c - 0.3f) / 0.7f)
        }
    }
    Column(
        modifier = modifier.size(14.dp),
        verticalArrangement = Arrangement.spacedBy(2.dp, Alignment.CenterVertically),
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        Row(horizontalArrangement = Arrangement.spacedBy(2.dp)) {
            Box(Modifier.size(4.dp).graphicsLayer { alpha = dotAlpha(offsets[0]) }.clip(CircleShape).background(color))
            Box(Modifier.size(4.dp).graphicsLayer { alpha = dotAlpha(offsets[1]) }.clip(CircleShape).background(color))
        }
        Row(horizontalArrangement = Arrangement.spacedBy(2.dp)) {
            Box(Modifier.size(4.dp).graphicsLayer { alpha = dotAlpha(offsets[2]) }.clip(CircleShape).background(color))
            Box(Modifier.size(4.dp).graphicsLayer { alpha = dotAlpha(offsets[3]) }.clip(CircleShape).background(color))
        }
    }
}

@Composable
private fun TasksEmptyStateCard(
    onViewProjects: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 28.dp, horizontal = 16.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        Icon(
            imageVector = Icons.Default.CheckCircleOutline,
            contentDescription = null,
            tint = colors.textMuted,
            modifier = Modifier.size(30.dp)
        )
        Text(
            text = "当前没有进行中或未查看的已完成任务".loc,
            fontSize = 13.sp,
            color = colors.textSecondary,
            textAlign = TextAlign.Center,
            lineHeight = 18.sp
        )
        Row(
            modifier = Modifier
                .clip(onyxRadius.fieldShape)
                .background(colors.surface)
                .border(0.8.dp, colors.border, onyxRadius.fieldShape)
                .clickable(onClick = onViewProjects)
                .padding(horizontal = 14.dp, vertical = 7.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            Icon(
                imageVector = Icons.Outlined.Folder,
                contentDescription = null,
                tint = colors.textSecondary,
                modifier = Modifier.size(14.dp)
            )
            Text(
                text = "查看项目".loc,
                fontSize = 13.sp,
                fontWeight = FontWeight.Medium,
                color = colors.textPrimary,
                maxLines = 1
            )
        }
    }
}

private val CompactTabNumStyle = TextStyle(
    platformStyle = PlatformTextStyle(includeFontPadding = false),
    fontFeatureSettings = "tnum"
)

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun CompactHomeTopChrome(
    isSidebarMode: Boolean,
    horizontalPad: Dp,
    isPaired: Boolean,
    hasMultipleGateways: Boolean,
    activeGateway: GatewayProfile?,
    hasInactivePendingAction: Boolean,
    gatewayPickerState: GatewaySlidePickerState,
    inlineTitleBounds: Rect,
    onInlineTitleBoundsChanged: (Rect) -> Unit,
    animatedInlineDragX: Float,
    gatewayProfiles: List<GatewayProfile>,
    onInlineTitleHorizontalDragOffsetChanged: (Float) -> Unit,
    onHorizontalCycleGateway: (Int) -> Unit,
    onCollapsedTitleTap: () -> Unit,
    onHeroLongPressOpened: () -> Unit,
    onSelectGatewayProfile: (GatewayProfile) -> Unit,
    onAddGateway: () -> Unit,
    quotaData: CockpitQuotaResponse?,
    selectedQuotaBucket: com.antigravity.mobile.data.model.QuotaBucketKind,
    linkSnapshot: com.antigravity.mobile.data.service.LinkSnapshot?,
    onQuotaTap: () -> Unit,
    backgroundTaskCount: Int,
    onBackgroundTasksTap: () -> Unit,
    onNewConversationClick: () -> Unit,
    onNewConversationLongClick: () -> Unit,
    onOpenAutomationsTap: () -> Unit,
    onOpenSkillsTap: () -> Unit,
    normalizedHomeTab: String,
    tasksTabCount: Int,
    projectsTabCount: Int,
    onSelectHomeTab: (String) -> Unit,
    isSearchExpanded: Boolean,
    onToggleSearch: () -> Unit,
    showSortFilterMenu: Boolean,
    onSortFilterMenuExpandedChange: (Boolean) -> Unit,
    selectedWorkspaceFilter: WorkspaceFilter?,
    workspaceFilterOptions: List<WorkspaceFilterOption>,
    totalVisibleCount: Int,
    archivedCount: Int,
    conversationSortOrder: String,
    onSelectSortOrder: (String) -> Unit,
    onSelectWorkspaceFilter: (WorkspaceFilter) -> Unit,
    onClearWorkspaceFilter: () -> Unit,
    onOpenOrCreateProjectWorkspace: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val density = LocalDensity.current
    val composeHaptic = LocalHapticFeedback.current
    val chevronRotation by animateFloatAsState(
        targetValue = if (gatewayPickerState.isPresented) 180f else 0f,
        animationSpec = spring(dampingRatio = 0.82f, stiffness = Spring.StiffnessMediumLow),
        label = "compactBrandHostChevron"
    )
    val resolvedQuota = quotaData?.currentAccount?.resolvedQuotaDisplay(selectedQuotaBucket)
    val showQuotaCapsule = isPaired && (resolvedQuota != null || linkSnapshot != null)
    val taskPillBg = if (colors.isDark) Color.White.copy(alpha = 0.08f) else Color(0x0D0A0A0C)

    val tasksTabLabel = when (L10n.currentLang) {
        L10n.AppLang.EN -> "Tasks"
        L10n.AppLang.JA -> "タスク"
        L10n.AppLang.ZH_HANT -> "任務"
        L10n.AppLang.ZH -> "任务"
    }
    val projectsTabLabel = when (L10n.currentLang) {
        L10n.AppLang.EN -> "Projects"
        L10n.AppLang.JA -> "プロジェクト"
        L10n.AppLang.ZH_HANT -> "專案"
        L10n.AppLang.ZH -> "项目"
    }
    val hasActiveFilterOrCustomSort = selectedWorkspaceFilter != null ||
        conversationSortOrder == com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_CREATED

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .background(colors.background)
            .statusBarsPadding()
            .padding(top = 8.dp)
    ) {
        // Row 1: Brand wordmark (left) + Compact monochrome quota pill (center-right) + Background tasks pill (far-right, hidden when 0)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = horizontalPad)
                .heightIn(min = 32.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Box(
                modifier = Modifier
                    .weight(1f, fill = false)
                    .onGloballyPositioned { onInlineTitleBoundsChanged(it.boundsInRoot()) }
                    .graphicsLayer { translationX = animatedInlineDragX }
                    .clip(onyxRadius.fieldShape)
                    .heroGatewayLongPressGesture(
                        enabled = isPaired,
                        pickerState = gatewayPickerState,
                        anchorRectProvider = { inlineTitleBounds },
                        profileCountProvider = { gatewayProfiles.size },
                        profilesProvider = { gatewayProfiles },
                        density = density,
                        haptic = composeHaptic,
                        centeredAnchor = false,
                        canHorizontalSwipe = { gatewayProfiles.size > 1 && isPaired },
                        onHorizontalDragOffsetChanged = onInlineTitleHorizontalDragOffsetChanged,
                        onHorizontalSwipe = onHorizontalCycleGateway,
                        onShortTap = onCollapsedTitleTap,
                        onLongPressOpened = onHeroLongPressOpened,
                        onSelectProfile = onSelectGatewayProfile,
                        onAddGateway = onAddGateway
                    )
                    .padding(vertical = 2.dp, horizontal = 2.dp),
                contentAlignment = Alignment.CenterStart
            ) {
                if (hasMultipleGateways && activeGateway != null) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        Text(
                            text = activeGateway.resolvedDisplayName,
                            fontWeight = FontWeight.Bold,
                            fontSize = if (isSidebarMode) 16.sp else 18.sp,
                            letterSpacing = (-0.02).em,
                            color = colors.textPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        Icon(
                            imageVector = Icons.Default.KeyboardArrowDown,
                            contentDescription = "切换主机".loc,
                            tint = colors.textSecondary,
                            modifier = Modifier
                                .size(16.dp)
                                .graphicsLayer { rotationZ = chevronRotation }
                        )
                        if (hasInactivePendingAction) {
                            Box(
                                modifier = Modifier
                                    .size(5.5.dp)
                                    .clip(CircleShape)
                                    .background(colors.accentOrange)
                            )
                        }
                    }
                } else {
                    Text(
                        text = "AnGe-Gravity",
                        fontWeight = FontWeight.Bold,
                        fontSize = if (isSidebarMode) 16.sp else 18.sp,
                        letterSpacing = (-0.02).em,
                        color = colors.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }

            Spacer(modifier = Modifier.weight(1f))

            if (showQuotaCapsule) {
                val pct = resolvedQuota?.second?.remainingPercent?.coerceIn(0.0, 100.0)
                val pctText = pct?.let { "${it.toInt()}%" } ?: "--"
                val pctColor = if (pct != null && pct <= 10.0) colors.accentRed else colors.textPrimary
                Row(
                    modifier = Modifier
                        .clip(onyxRadius.fieldShape)
                        .background(colors.surface)
                        .border(0.8.dp, colors.border, onyxRadius.fieldShape)
                        .clickable(onClick = onQuotaTap)
                        .padding(horizontal = 8.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Icon(
                        imageVector = Icons.Outlined.Speed,
                        contentDescription = null,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(13.5.dp)
                    )
                    Text(
                        text = pctText,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        color = pctColor,
                        style = CompactTabNumStyle,
                        maxLines = 1,
                        softWrap = false
                    )
                    if (linkSnapshot != null) {
                        LinkHealthDot(
                            snapshot = linkSnapshot,
                            modifier = Modifier.size(11.dp)
                        )
                    }
                }
            }

            if (backgroundTaskCount > 0) {
                Row(
                    modifier = Modifier
                        .clip(onyxRadius.fieldShape)
                        .background(taskPillBg)
                        .clickable(onClick = onBackgroundTasksTap)
                        .padding(start = 8.dp, end = 5.dp, top = 4.dp, bottom = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    Text(
                        text = if (isSidebarMode) "$backgroundTaskCount" else "$backgroundTaskCount 个后台任务".loc,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.textPrimary,
                        style = CompactTabNumStyle,
                        maxLines = 1,
                        softWrap = false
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

        Spacer(modifier = Modifier.height(8.dp))

        // Row 2: Three equal-width quick action cards (+ New Chat, Automations, Extensions & Skills)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = horizontalPad),
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            val quickCardShape = onyxRadius.fieldShape
            val quickFontSize = if (isSidebarMode) 12.sp else 13.sp
            val quickIconSize = if (isSidebarMode) 13.5.dp else 14.5.dp
            val quickHorizontalPad = if (isSidebarMode) 4.dp else 6.dp

            Row(
                modifier = Modifier
                    .weight(1f)
                    .clip(quickCardShape)
                    .background(colors.surface)
                    .border(0.8.dp, colors.border, quickCardShape)
                    .combinedClickable(
                        onClick = onNewConversationClick,
                        onLongClick = onNewConversationLongClick
                    )
                    .padding(horizontal = quickHorizontalPad, vertical = 9.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp, Alignment.CenterHorizontally)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Add,
                    contentDescription = null,
                    tint = colors.textPrimary,
                    modifier = Modifier.size(quickIconSize)
                )
                Text(
                    text = "新建对话".loc,
                    fontSize = quickFontSize,
                    fontWeight = FontWeight.Medium,
                    color = colors.textPrimary,
                    maxLines = 1,
                    softWrap = false,
                    overflow = TextOverflow.Ellipsis
                )
            }

            Row(
                modifier = Modifier
                    .weight(1f)
                    .clip(quickCardShape)
                    .background(colors.surface)
                    .border(0.8.dp, colors.border, quickCardShape)
                    .clickable(onClick = onOpenAutomationsTap)
                    .padding(horizontal = quickHorizontalPad, vertical = 9.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp, Alignment.CenterHorizontally)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Schedule,
                    contentDescription = null,
                    tint = colors.textPrimary,
                    modifier = Modifier.size(quickIconSize)
                )
                Text(
                    text = "自动化".loc,
                    fontSize = quickFontSize,
                    fontWeight = FontWeight.Medium,
                    color = colors.textPrimary,
                    maxLines = 1,
                    softWrap = false,
                    overflow = TextOverflow.Ellipsis
                )
            }

            Row(
                modifier = Modifier
                    .weight(1f)
                    .clip(quickCardShape)
                    .background(colors.surface)
                    .border(0.8.dp, colors.border, quickCardShape)
                    .clickable(onClick = onOpenSkillsTap)
                    .padding(horizontal = quickHorizontalPad, vertical = 9.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp, Alignment.CenterHorizontally)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Extension,
                    contentDescription = null,
                    tint = colors.textPrimary,
                    modifier = Modifier.size(quickIconSize)
                )
                Text(
                    text = "扩展与技能".loc,
                    fontSize = quickFontSize,
                    fontWeight = FontWeight.Medium,
                    color = colors.textPrimary,
                    maxLines = 1,
                    softWrap = false,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }

        Spacer(modifier = Modifier.height(6.dp))

        // Row 3: [Tasks | Projects] dual underline tabs (left) + strictly 2 outline icon buttons [Search] & [Sort/Filter] (right)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = horizontalPad),
            verticalAlignment = Alignment.Bottom
        ) {
            Row(
                horizontalArrangement = Arrangement.spacedBy(18.dp),
                verticalAlignment = Alignment.Bottom
            ) {
                listOf(
                    Triple(HomeTabIds.TASKS, tasksTabLabel, tasksTabCount),
                    Triple(HomeTabIds.PROJECTS, projectsTabLabel, projectsTabCount)
                ).forEach { (tabId, tabLabel, tabCount) ->
                    val isSelectedTab = selectedWorkspaceFilter == null && normalizedHomeTab == tabId
                    Column(
                        modifier = Modifier
                            .width(IntrinsicSize.Max)
                            .clip(onyxRadius.microTopShape)
                            .clickable { onSelectHomeTab(tabId) }
                            .padding(top = 6.dp),
                        horizontalAlignment = Alignment.CenterHorizontally
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                            modifier = Modifier.padding(horizontal = 2.dp)
                        ) {
                            Text(
                                text = tabLabel,
                                fontSize = 13.sp,
                                fontWeight = if (isSelectedTab) FontWeight.SemiBold else FontWeight.Medium,
                                color = if (isSelectedTab) colors.textPrimary else colors.textMuted,
                                maxLines = 1,
                                softWrap = false
                            )
                            if (tabCount > 0) {
                                Text(
                                    text = tabCount.toString(),
                                    fontSize = 12.sp,
                                    style = CompactTabNumStyle,
                                    color = colors.textMuted,
                                    maxLines = 1,
                                    softWrap = false
                                )
                            }
                        }
                        Spacer(modifier = Modifier.height(7.dp))
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(2.dp)
                                .clip(CircleShape)
                                .background(if (isSelectedTab) colors.textPrimary else Color.Transparent)
                        )
                    }
                }
            }

            Spacer(modifier = Modifier.weight(1f))

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(2.dp),
                modifier = Modifier.padding(bottom = 3.dp)
            ) {
                // Button 1: [Search]
                Box(
                    modifier = Modifier
                        .size(32.dp)
                        .clip(onyxRadius.fieldShape)
                        .background(if (isSearchExpanded) taskPillBg else Color.Transparent)
                        .clickable(onClick = onToggleSearch),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Outlined.Search,
                        contentDescription = "搜索".loc,
                        tint = if (isSearchExpanded) colors.textPrimary else colors.textSecondary,
                        modifier = Modifier.size(18.5.dp)
                    )
                }

                // Button 2: [Sort / Filter] (includes "New or Open Workspace…" entry)
                Box {
                    Box(
                        modifier = Modifier
                            .size(32.dp)
                            .clip(onyxRadius.fieldShape)
                            .background(if (showSortFilterMenu || hasActiveFilterOrCustomSort) taskPillBg else Color.Transparent)
                            .clickable { onSortFilterMenuExpandedChange(true) },
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.Tune,
                            contentDescription = "排序与筛选".loc,
                            tint = if (showSortFilterMenu || hasActiveFilterOrCustomSort) colors.textPrimary else colors.textSecondary,
                            modifier = Modifier.size(18.5.dp)
                        )
                        if (hasActiveFilterOrCustomSort) {
                            Box(
                                modifier = Modifier
                                    .align(Alignment.TopEnd)
                                    .padding(top = 5.dp, end = 5.dp)
                                    .size(5.dp)
                                    .clip(CircleShape)
                                    .background(colors.accentBlue)
                            )
                        }
                    }

                    OnyxDropdownMenu(
                        expanded = showSortFilterMenu,
                        onDismissRequest = { onSortFilterMenuExpandedChange(false) }
                    ) {
                        // Sort Order Section
                        DropdownMenuItem(
                            text = {
                                Text(
                                    text = "会话排序".loc,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textMuted
                                )
                            },
                            enabled = false,
                            onClick = {}
                        )
                        val isRecentSort = conversationSortOrder != com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_CREATED
                        DropdownMenuItem(
                            text = {
                                Text(
                                    text = "最近活跃".loc,
                                    fontSize = 14.sp,
                                    fontWeight = if (isRecentSort) FontWeight.SemiBold else FontWeight.Normal,
                                    color = colors.textPrimary
                                )
                            },
                            leadingIcon = {
                                Icon(
                                    imageVector = Icons.Outlined.Schedule,
                                    contentDescription = null,
                                    tint = if (isRecentSort) colors.textPrimary else colors.textSecondary,
                                    modifier = Modifier.size(17.dp)
                                )
                            },
                            trailingIcon = if (isRecentSort) {
                                {
                                    Icon(
                                        imageVector = Icons.Default.Check,
                                        contentDescription = null,
                                        tint = colors.textPrimary,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }
                            } else null,
                            onClick = {
                                onSortFilterMenuExpandedChange(false)
                                onSelectSortOrder(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT)
                            }
                        )
                        DropdownMenuItem(
                            text = {
                                Text(
                                    text = "创建时间".loc,
                                    fontSize = 14.sp,
                                    fontWeight = if (!isRecentSort) FontWeight.SemiBold else FontWeight.Normal,
                                    color = colors.textPrimary
                                )
                            },
                            leadingIcon = {
                                Icon(
                                    imageVector = Icons.Outlined.CalendarToday,
                                    contentDescription = null,
                                    tint = if (!isRecentSort) colors.textPrimary else colors.textSecondary,
                                    modifier = Modifier.size(16.dp)
                                )
                            },
                            trailingIcon = if (!isRecentSort) {
                                {
                                    Icon(
                                        imageVector = Icons.Default.Check,
                                        contentDescription = null,
                                        tint = colors.textPrimary,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }
                            } else null,
                            onClick = {
                                onSortFilterMenuExpandedChange(false)
                                onSelectSortOrder(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_CREATED)
                            }
                        )

                        // Filter Section
                        HorizontalDivider(thickness = 0.6.dp, color = colors.border)
                        DropdownMenuItem(
                            text = {
                                Text(
                                    text = "筛选".loc,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textMuted
                                )
                            },
                            enabled = false,
                            onClick = {}
                        )
                        DropdownMenuItem(
                            text = {
                                Text(
                                    text = "全部会话 (%d)".loc(totalVisibleCount),
                                    fontSize = 14.sp,
                                    fontWeight = if (selectedWorkspaceFilter == null) FontWeight.SemiBold else FontWeight.Normal,
                                    color = colors.textPrimary
                                )
                            },
                            leadingIcon = {
                                Icon(
                                    imageVector = Icons.Outlined.Inbox,
                                    contentDescription = null,
                                    tint = if (selectedWorkspaceFilter == null) colors.textPrimary else colors.textSecondary,
                                    modifier = Modifier.size(17.dp)
                                )
                            },
                            trailingIcon = if (selectedWorkspaceFilter == null) {
                                {
                                    Icon(
                                        imageVector = Icons.Default.Check,
                                        contentDescription = null,
                                        tint = colors.textPrimary,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }
                            } else null,
                            onClick = {
                                onSortFilterMenuExpandedChange(false)
                                onClearWorkspaceFilter()
                            }
                        )
                        workspaceFilterOptions.forEach { opt ->
                            val isCurrent = opt.filter == selectedWorkspaceFilter
                            DropdownMenuItem(
                                text = {
                                    Text(
                                        text = "${opt.filter.displayName} (${opt.count})",
                                        fontSize = 14.sp,
                                        fontWeight = if (isCurrent) FontWeight.SemiBold else FontWeight.Normal,
                                        color = colors.textPrimary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                },
                                leadingIcon = {
                                    Icon(
                                        imageVector = when {
                                            opt.filter.isStarred -> Icons.Outlined.StarOutline
                                            opt.filter.isArchived -> Icons.Outlined.Inventory2
                                            opt.filter.isPureChat -> Icons.Outlined.ChatBubbleOutline
                                            else -> Icons.Outlined.Folder
                                        },
                                        contentDescription = null,
                                        tint = if (isCurrent) colors.textPrimary else colors.textSecondary,
                                        modifier = Modifier.size(17.dp)
                                    )
                                },
                                trailingIcon = if (isCurrent) {
                                    {
                                        Icon(
                                            imageVector = Icons.Default.Check,
                                            contentDescription = null,
                                            tint = colors.textPrimary,
                                            modifier = Modifier.size(16.dp)
                                        )
                                    }
                                } else null,
                                onClick = {
                                    onSortFilterMenuExpandedChange(false)
                                    onSelectWorkspaceFilter(opt.filter)
                                }
                            )
                        }
                        if (archivedCount > 0 && workspaceFilterOptions.none { it.filter.isArchived }) {
                            val isArchivedSelected = selectedWorkspaceFilter?.isArchived == true
                            DropdownMenuItem(
                                text = {
                                    Text(
                                        text = "已归档会话 (%d)".loc(archivedCount),
                                        fontSize = 14.sp,
                                        fontWeight = if (isArchivedSelected) FontWeight.SemiBold else FontWeight.Normal,
                                        color = colors.textPrimary
                                    )
                                },
                                leadingIcon = {
                                    Icon(
                                        imageVector = Icons.Outlined.Inventory2,
                                        contentDescription = null,
                                        tint = if (isArchivedSelected) colors.textPrimary else colors.textSecondary,
                                        modifier = Modifier.size(17.dp)
                                    )
                                },
                                onClick = {
                                    onSortFilterMenuExpandedChange(false)
                                    onSelectWorkspaceFilter(WorkspaceFilter.Archived)
                                }
                            )
                        }

                        // Workspace Entry inside Sort/Filter Menu
                        HorizontalDivider(thickness = 0.6.dp, color = colors.border)
                        DropdownMenuItem(
                            text = {
                                Text(
                                    text = "新建或打开项目工作区…".loc,
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = colors.textPrimary
                                )
                            },
                            leadingIcon = {
                                Icon(
                                    imageVector = Icons.Outlined.CreateNewFolder,
                                    contentDescription = null,
                                    tint = colors.textSecondary,
                                    modifier = Modifier.size(17.dp)
                                )
                            },
                            onClick = {
                                onSortFilterMenuExpandedChange(false)
                                onOpenOrCreateProjectWorkspace()
                            }
                        )
                    }
                }
            }
        }

        HorizontalDivider(thickness = 0.6.dp, color = colors.border)
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun CompactHomeBottomBar(
    horizontalPad: Dp,
    hasPendingAppUpdate: Boolean,
    currentAppLanguage: String,
    showLanguageMenu: Boolean,
    onLanguageMenuExpandedChange: (Boolean) -> Unit,
    onSettingsClick: () -> Unit,
    onSettingsLongClick: () -> Unit,
    onSelectLanguage: (String) -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val currentLanguageShortLabel = when (currentAppLanguage) {
        "zh" -> "简体中文"
        "zh-Hant" -> "繁體中文"
        "en" -> "English"
        "ja" -> "日本語"
        else -> "自动".loc
    }
    val languageChoices = listOf(
        "system" to "自动".loc,
        "zh" to "简体中文",
        "zh-Hant" to "繁體中文",
        "en" to "English",
        "ja" to "日本語"
    )

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .background(colors.background)
            .navigationBarsPadding()
    ) {
        HorizontalDivider(thickness = 0.6.dp, color = colors.border)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = horizontalPad, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Row(
                modifier = Modifier
                    .clip(onyxRadius.fieldShape)
                    .combinedClickable(
                        onClick = onSettingsClick,
                        onLongClick = onSettingsLongClick
                    )
                    .padding(horizontal = 4.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Box {
                    Icon(
                        imageVector = Icons.Outlined.Settings,
                        contentDescription = "系统设置".loc,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(17.dp)
                    )
                    if (hasPendingAppUpdate) {
                        Box(
                            modifier = Modifier
                                .align(Alignment.TopEnd)
                                .size(6.dp)
                                .clip(CircleShape)
                                .background(colors.accentBlue)
                                .border(1.dp, colors.background, CircleShape)
                        )
                    }
                }
                Text(
                    text = "系统设置".loc,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Medium,
                    color = colors.textSecondary,
                    maxLines = 1,
                    softWrap = false
                )
            }

            Box {
                Row(
                    modifier = Modifier
                        .clip(onyxRadius.fieldShape)
                        .clickable { onLanguageMenuExpandedChange(true) }
                        .padding(horizontal = 6.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    Text(
                        text = currentLanguageShortLabel,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Normal,
                        color = colors.textSecondary,
                        maxLines = 1,
                        softWrap = false
                    )
                    Icon(
                        imageVector = Icons.Default.KeyboardArrowDown,
                        contentDescription = "语言".loc,
                        tint = colors.textMuted,
                        modifier = Modifier.size(16.dp)
                    )
                }

                OnyxDropdownMenu(
                    expanded = showLanguageMenu,
                    onDismissRequest = { onLanguageMenuExpandedChange(false) }
                ) {
                    languageChoices.forEach { (langId, langLabel) ->
                        val isSelected = currentAppLanguage == langId || (langId == "system" && currentAppLanguage.isBlank())
                        DropdownMenuItem(
                            text = {
                                Text(
                                    text = if (langId == "system") "跟随系统".loc else langLabel,
                                    fontSize = 14.sp,
                                    fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Normal,
                                    color = colors.textPrimary
                                )
                            },
                            trailingIcon = if (isSelected) {
                                {
                                    Icon(
                                        imageVector = Icons.Default.Check,
                                        contentDescription = null,
                                        tint = colors.textPrimary,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }
                            } else null,
                            onClick = { onSelectLanguage(langId) }
                        )
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ConversationActionsBottomSheet(
    item: ConversationItem,
    onDismiss: () -> Unit,
    onRename: () -> Unit,
    onMoveToProject: () -> Unit,
    onTogglePin: () -> Unit,
    onToggleArchive: () -> Unit,
    onCopyId: () -> Unit,
    onDelete: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val currentProjectLabel = if (item.isPureChat) "所有会话".loc else item.workspaceName

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = colors.surface,
        shape = onyxRadius.panelTopShape,
        tonalElevation = 0.dp,
        dragHandle = {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 10.dp, bottom = 6.dp),
                contentAlignment = Alignment.Center
            ) {
                Box(
                    modifier = Modifier
                        .size(width = 36.dp, height = 4.dp)
                        .clip(CircleShape)
                        .background(colors.textMuted.copy(alpha = 0.35f))
                )
            }
        }
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(horizontal = 16.dp)
                .padding(bottom = 14.dp),
            verticalArrangement = Arrangement.spacedBy(2.dp)
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 4.dp, vertical = 6.dp),
                verticalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                Text(
                    text = item.displayTitle,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.textPrimary,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis
                )
                Text(
                    text = currentProjectLabel,
                    fontSize = 12.sp,
                    color = colors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }

            HorizontalDivider(thickness = 0.6.dp, color = colors.border, modifier = Modifier.padding(vertical = 4.dp))

            if (!item.isSideQuestion) {
                OnyxActionMenuRow(
                    icon = Icons.Outlined.Edit,
                    label = "重命名".loc,
                    onClick = onRename
                )
                if (!item.isDraft) {
                    OnyxActionMenuRow(
                        icon = Icons.AutoMirrored.Outlined.DriveFileMove,
                        label = "移动到项目".loc,
                        trailingText = currentProjectLabel,
                        showChevron = true,
                        onClick = onMoveToProject
                    )
                }
                OnyxActionMenuRow(
                    icon = Icons.Outlined.PushPin,
                    label = if (item.isPinned) "取消置顶".loc else "置顶".loc,
                    iconTint = if (item.isPinned) colors.accentOrange else colors.textSecondary,
                    onClick = onTogglePin
                )
                if (!item.isDraft) {
                    OnyxActionMenuRow(
                        icon = Icons.Outlined.Inventory2,
                        label = if (item.isArchived) "取消归档".loc else "归档".loc,
                        onClick = onToggleArchive
                    )
                }
            }

            if (!item.isDraft && item.id.isNotBlank()) {
                OnyxActionMenuRow(
                    icon = Icons.Outlined.ContentCopy,
                    label = "复制会话 ID".loc,
                    onClick = onCopyId
                )
            }

            HorizontalDivider(thickness = 0.6.dp, color = colors.border, modifier = Modifier.padding(vertical = 4.dp))

            OnyxActionMenuRow(
                icon = Icons.Outlined.DeleteOutline,
                label = "删除".loc,
                iconTint = colors.accentRed,
                labelColor = colors.accentRed,
                onClick = onDelete
            )
        }
    }
}

@Composable
private fun OnyxActionMenuRow(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    label: String,
    trailingText: String? = null,
    showChevron: Boolean = false,
    iconTint: Color? = null,
    labelColor: Color? = null,
    onClick: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(onyxRadius.fieldShape)
            .clickable(onClick = onClick)
            .padding(horizontal = 8.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = iconTint ?: colors.textSecondary,
            modifier = Modifier.size(18.dp)
        )
        Text(
            text = label,
            fontSize = 14.sp,
            fontWeight = FontWeight.Medium,
            color = labelColor ?: colors.textPrimary,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f)
        )
        if (!trailingText.isNullOrBlank()) {
            Text(
                text = trailingText,
                fontSize = 12.sp,
                color = colors.textMuted,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.widthIn(max = 120.dp)
            )
        }
        if (showChevron) {
            Icon(
                imageVector = Icons.Default.ChevronRight,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(16.dp)
            )
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun MoveToProjectBottomSheet(
    item: ConversationItem,
    projects: List<ProjectItem>,
    isLoading: Boolean,
    onSelectProject: (ProjectItem) -> Unit,
    onRemoveFromProject: () -> Unit,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val currentRowBg = if (colors.isDark) Color.White.copy(alpha = 0.06f) else Color(0x0A0A0A0C)

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = colors.surface,
        shape = onyxRadius.panelTopShape,
        tonalElevation = 0.dp,
        dragHandle = {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 10.dp, bottom = 6.dp),
                contentAlignment = Alignment.Center
            ) {
                Box(
                    modifier = Modifier
                        .size(width = 36.dp, height = 4.dp)
                        .clip(CircleShape)
                        .background(colors.textMuted.copy(alpha = 0.35f))
                )
            }
        }
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(horizontal = 16.dp)
                .padding(bottom = 14.dp)
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 4.dp, vertical = 6.dp),
                verticalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                Text(
                    text = "移动到项目".loc,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.textPrimary,
                    maxLines = 1
                )
                Text(
                    text = item.displayTitle,
                    fontSize = 12.sp,
                    color = colors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }

            HorizontalDivider(thickness = 0.6.dp, color = colors.border, modifier = Modifier.padding(vertical = 4.dp))

            if (isLoading && projects.isEmpty()) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 24.dp),
                    contentAlignment = Alignment.Center
                ) {
                    CircularProgressIndicator(
                        color = colors.accentIndigo,
                        modifier = Modifier.size(22.dp),
                        strokeWidth = 2.dp
                    )
                }
            } else if (projects.isEmpty()) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 22.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = "暂无可用项目".loc,
                        fontSize = 13.sp,
                        color = colors.textMuted
                    )
                }
            } else {
                LazyColumn(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 340.dp),
                    verticalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    items(projects, key = { proj -> proj.rawId?.takeIf { it.isNotBlank() } ?: proj.uri.ifBlank { proj.name } }) { proj ->
                        val isCurrent = ConversationProjectMatcher.isInProject(item, proj)
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(onyxRadius.fieldShape)
                                .background(if (isCurrent) currentRowBg else Color.Transparent)
                                .clickable(enabled = !isCurrent) { onSelectProject(proj) }
                                .padding(horizontal = 10.dp, vertical = 11.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Folder,
                                contentDescription = null,
                                tint = if (isCurrent) colors.textMuted else colors.textSecondary,
                                modifier = Modifier.size(18.dp)
                            )
                            Column(
                                modifier = Modifier.weight(1f),
                                verticalArrangement = Arrangement.spacedBy(1.dp)
                            ) {
                                Text(
                                    text = proj.displayName,
                                    fontSize = 14.sp,
                                    fontWeight = if (isCurrent) FontWeight.SemiBold else FontWeight.Medium,
                                    color = if (isCurrent) colors.textMuted else colors.textPrimary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                                val subtitle = proj.path.ifBlank { proj.uri }
                                if (subtitle.isNotBlank()) {
                                    Text(
                                        text = subtitle,
                                        fontSize = 11.sp,
                                        fontFamily = FontFamily.Monospace,
                                        color = colors.textMuted,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                            if (isCurrent) {
                                Text(
                                    text = "当前".loc,
                                    fontSize = 11.sp,
                                    color = colors.textMuted,
                                    maxLines = 1
                                )
                                Icon(
                                    imageVector = Icons.Default.Check,
                                    contentDescription = null,
                                    tint = colors.textMuted,
                                    modifier = Modifier.size(16.dp)
                                )
                            }
                        }
                    }
                }
            }

            if (!item.isPureChat) {
                HorizontalDivider(thickness = 0.6.dp, color = colors.border, modifier = Modifier.padding(vertical = 6.dp))
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(onyxRadius.fieldShape)
                        .clickable(onClick = onRemoveFromProject)
                        .padding(horizontal = 10.dp, vertical = 11.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Icon(
                        imageVector = Icons.Outlined.FolderOff,
                        contentDescription = null,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(18.dp)
                    )
                    Text(
                        text = "移出项目（所有会话）".loc,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f)
                    )
                }
            }
        }
    }
}

private fun buildMoveProjectCandidates(
    projects: List<ProjectItem>,
    conversations: List<ConversationItem>
): List<ProjectItem> {
    val result = mutableListOf<ProjectItem>()
    val seenKeys = mutableSetOf<String>()

    fun projectDedupKey(proj: ProjectItem): String {
        val id = proj.rawId?.trim().orEmpty()
        if (id.isNotEmpty()) return "id:$id"
        val uri = proj.uri.trim().trimEnd('/').lowercase()
        if (uri.isNotEmpty()) return "uri:$uri"
        return "name:${proj.displayName.trim().lowercase()}"
    }

    projects.filter { !it.isPureChat }.forEach { proj ->
        val key = projectDedupKey(proj)
        if (seenKeys.add(key)) {
            result.add(proj)
        }
    }

    conversations.filter { !it.isPureChat && !it.isDraft && !it.isSubagent }.forEach { conv ->
        val alreadyMatched = result.any { ConversationProjectMatcher.isInProject(conv, it) }
        if (!alreadyMatched && conv.workspaceName.isNotBlank()) {
            val fallback = ProjectItem(
                rawId = conv.projectId?.takeIf { !it.equals(ConversationItem.OUTSIDE_OF_PROJECT_ID, ignoreCase = true) },
                name = conv.workspaceName,
                alias = null,
                uri = conv.workspaceUri.orEmpty(),
                path = "",
                isWorkspace = true
            )
            if (seenKeys.add(projectDedupKey(fallback))) {
                result.add(fallback)
            }
        }
    }

    return result
}
