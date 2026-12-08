package com.antigravity.mobile.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.automirrored.filled.Undo
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.outlined.AccountTree
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.GitBranchesResponse
import com.antigravity.mobile.data.model.GitFileStatus
import com.antigravity.mobile.data.model.GitPullRequestItem
import com.antigravity.mobile.data.model.GitStatusResponse
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.gitCheckoutBranch
import com.antigravity.mobile.data.service.gitDiscardFile
import com.antigravity.mobile.data.service.gitListBranches
import com.antigravity.mobile.data.service.updateWorktreePR
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.theme.OnyxType
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.viewmodel.GitSheetState
import kotlinx.coroutines.launch

/** 默认提交信息：只列文件名，让用户在此基础上改写；真正有语义的信息交给用户或 Agent。 */
internal fun suggestCommitMessage(files: List<GitFileStatus>): String {
    if (files.isEmpty()) return ""
    val names = files.map { it.path.substringAfterLast('/') }
    return if (names.size <= 3) "update ${names.joinToString(", ")}" else "update ${names.size} files"
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun GitCommitSheet(
    state: GitSheetState,
    cascadeId: String = "",
    onRefreshGit: (() -> Unit)? = null,
    onCommit: (message: String, paths: List<String>, push: Boolean) -> Unit,
    onRetryPush: () -> Unit,
    onDelegateToAgent: () -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val status = state.status
    val scope = rememberCoroutineScope()
    var showBranchDialog by remember { mutableStateOf(false) }
    var branchesResp by remember { mutableStateOf<GitBranchesResponse?>(null) }
    var newBranchInput by remember { mutableStateOf("") }
    var discardTargetPath by remember { mutableStateOf<String?>(null) }
    var showWorktreePrDialog by remember { mutableStateOf(false) }
    var prTitle by remember { mutableStateOf("") }
    var prBody by remember { mutableStateOf("") }
    var prDraft by remember { mutableStateOf(false) }
    var isUpdatingPr by remember { mutableStateOf(false) }
    var prResultUrl by remember { mutableStateOf<String?>(null) }
    var prError by remember { mutableStateOf<String?>(null) }
    val uriHandler = LocalUriHandler.current

    // 以文件路径为键保存勾选；状态刷新后保留仍存在的勾选，新增文件默认勾选。
    var unchecked by remember { mutableStateOf(setOf<String>()) }
    var message by remember { mutableStateOf("") }
    var messageEdited by remember { mutableStateOf(false) }

    val selectedPaths = status?.files?.map { it.path }?.filter { it !in unchecked }.orEmpty()
    LaunchedEffect(status?.files, unchecked) {
        if (!messageEdited && status != null) {
            message = suggestCommitMessage(status.files.filter { it.path !in unchecked })
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        sheetMaxWidth = Dp.Unspecified,
        containerColor = Color.Transparent,
        shape = RectangleShape,
        tonalElevation = 0.dp,
        dragHandle = null,
        contentWindowInsets = { WindowInsets(0, 0, 0, 0) },
        modifier = modifier
            .fillMaxWidth()
            .fillMaxHeight()
    ) {
        TallSheetBody(containerColor = colors.background, onDismiss = onDismiss) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .fillMaxHeight()
            ) {
                SheetGrabHandle(color = colors.textMuted.copy(alpha = 0.30f))

                OnyxSheetHeader(
                    title = "提交改动".loc,
                    onDone = onDismiss
                )

                val result = state.result
                val showStickyCommitBar = status != null && !status.clean && (result == null || !result.committed)

                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f)
                        .then(if (!showStickyCommitBar) Modifier.navigationBarsPadding().imePadding() else Modifier)
                        .padding(horizontal = 16.dp)
                        .padding(top = 4.dp, bottom = if (showStickyCommitBar) 12.dp else 20.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    when {
                        state.isLoading && status == null -> LoadingRow("正在读取 Git 状态...".loc)
                        state.error != null && status == null -> {
                            NoticeRow(state.error, isError = true)
                            OnyxPrimaryActionButton(
                                label = "改为让 Agent 提交".loc,
                                icon = Icons.Outlined.AutoAwesome,
                                onClick = onDelegateToAgent,
                                modifier = Modifier.fillMaxWidth()
                            )
                        }
                        result != null && result.committed -> CommitDone(
                            commitId = result.commitId,
                            pushed = result.pushed,
                            pushError = result.pushError,
                            state = state,
                            onRetryPush = onRetryPush,
                            onDismiss = onDismiss
                        )
                        status != null -> {
                            // 1. 分支同步条（单张纯白细框卡片）
                            BranchSyncCard(
                                status = status,
                                isRefreshing = state.isLoading,
                                onOpenBranches = if (cascadeId.isNotBlank()) {
                                    {
                                        showBranchDialog = true
                                        scope.launch {
                                            ApiClient.defaultInstance?.gitListBranches(cascadeId)?.onSuccess {
                                                branchesResp = it
                                            }
                                        }
                                    }
                                } else null,
                                onRefreshGit = onRefreshGit
                            )

                            if (status.pullRequests.isNotEmpty()) {
                                PullRequestsSection(status.pullRequests)
                            }

                            if (status.clean) {
                                NoticeRow("工作区没有可提交的改动".loc, isError = false)
                                if (status.ahead > 0 && status.upstream != null) {
                                    OnyxPrimaryActionButton(
                                        label = if (state.isWorking) "推送中...".loc else "推送 %d 个未推送的提交".loc(status.ahead),
                                        enabled = !state.isWorking,
                                        isLoading = state.isWorking,
                                        onClick = onRetryPush,
                                        modifier = Modifier.fillMaxWidth()
                                    )
                                }
                                if (status.isWorktree && cascadeId.isNotBlank()) {
                                    OnyxOutlineActionButton(
                                        label = "创建 / 更新 Worktree PR".loc,
                                        onClick = {
                                            prResultUrl = null
                                            prError = null
                                            showWorktreePrDialog = true
                                        },
                                        modifier = Modifier.fillMaxWidth()
                                    )
                                }
                                state.actionError?.let { NoticeRow(it, isError = true) }
                            } else {
                                // 2. 提交信息卡（右上角 AI 生成微胶囊 + 草稿 PR 开关行）
                                OnyxGroupedCard {
                                    Column(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .padding(horizontal = 14.dp, vertical = 12.dp),
                                        verticalArrangement = Arrangement.spacedBy(8.dp)
                                    ) {
                                        Row(
                                            modifier = Modifier.fillMaxWidth(),
                                            horizontalArrangement = Arrangement.SpaceBetween,
                                            verticalAlignment = Alignment.CenterVertically
                                        ) {
                                            Text(
                                                text = "提交信息".loc,
                                                fontSize = 12.sp,
                                                fontWeight = FontWeight.Medium,
                                                color = colors.textMuted
                                            )
                                            OnyxOutlineActionButton(
                                                label = "AI 生成".loc,
                                                icon = Icons.Outlined.AutoAwesome,
                                                compact = true,
                                                enabled = !state.isWorking,
                                                onClick = onDelegateToAgent
                                            )
                                        }

                                        BasicTextField(
                                            value = message,
                                            onValueChange = {
                                                message = it
                                                messageEdited = true
                                            },
                                            textStyle = TextStyle(
                                                color = colors.textPrimary,
                                                fontSize = 14.sp,
                                                lineHeight = 20.sp
                                            ),
                                            cursorBrush = SolidColor(colors.accentIndigo),
                                            minLines = 2,
                                            maxLines = 4,
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .heightIn(min = 52.dp),
                                            decorationBox = { innerTextField ->
                                                if (message.isBlank()) {
                                                    Text(
                                                        text = "输入本次提交说明，或点击右上角由 AI 生成...".loc,
                                                        fontSize = 14.sp,
                                                        lineHeight = 20.sp,
                                                        color = colors.textMuted
                                                    )
                                                }
                                                innerTextField()
                                            }
                                        )
                                    }

                                    if (status.isWorktree && cascadeId.isNotBlank()) {
                                        OnyxHairlineDivider()
                                        Row(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .clickable {
                                                    prResultUrl = null
                                                    prError = null
                                                    showWorktreePrDialog = true
                                                }
                                                .padding(horizontal = 14.dp, vertical = 8.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.SpaceBetween
                                        ) {
                                            Text(
                                                text = "标记为草稿 PR (Draft)".loc,
                                                fontSize = 13.sp,
                                                color = colors.textPrimary,
                                                modifier = Modifier.weight(1f).padding(end = 8.dp)
                                            )
                                            Switch(
                                                checked = prDraft,
                                                onCheckedChange = { prDraft = it },
                                                colors = onyxSwitchColors()
                                            )
                                        }
                                    }
                                }

                                state.actionError?.let { NoticeRow(it, isError = true) }

                                // 3. 待提交改动分区顶栏 + 单一纯白细框勾选列表
                                val allSelected = selectedPaths.size == status.files.size
                                OnyxSectionHeader(
                                    title = "待提交改动 (%d)".loc(status.files.size),
                                    trailing = {
                                        Text(
                                            text = if (allSelected) "取消全选".loc else "全选".loc,
                                            fontSize = 12.sp,
                                            fontWeight = FontWeight.Medium,
                                            color = colors.textPrimary,
                                            modifier = Modifier
                                                .clip(onyxRadius.fieldShape)
                                                .clickable {
                                                    unchecked = if (allSelected) {
                                                        status.files.mapTo(HashSet()) { it.path }
                                                    } else {
                                                        emptySet()
                                                    }
                                                }
                                                .padding(horizontal = 4.dp, vertical = 2.dp)
                                        )
                                    }
                                )

                                OnyxGroupedCard(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .weight(1f, fill = false)
                                ) {
                                    LazyColumn(
                                        modifier = Modifier.fillMaxWidth()
                                    ) {
                                        itemsIndexed(
                                            items = status.files,
                                            key = { _, f -> f.path }
                                        ) { idx, f ->
                                            GitFileRow(
                                                file = f,
                                                checked = f.path !in unchecked,
                                                onToggle = {
                                                    unchecked = if (f.path in unchecked) unchecked - f.path else unchecked + f.path
                                                },
                                                onDiscard = if (cascadeId.isNotBlank()) {
                                                    { discardTargetPath = f.path }
                                                } else null
                                            )
                                            if (idx < status.files.lastIndex) {
                                                OnyxHairlineDivider(startIndent = 46.dp)
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }

                // 4. 底部固定双按钮操作栏：「仅提交 | 提交并推送」
                if (showStickyCommitBar) {
                    val activeStatus = status!!
                    val canCommit = !state.isWorking && message.isNotBlank() && selectedPaths.isNotEmpty()
                    val pathsArg = if (selectedPaths.size == activeStatus.files.size) emptyList() else selectedPaths
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .background(colors.surface)
                    ) {
                        OnyxHairlineDivider()
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .navigationBarsPadding()
                                .imePadding()
                                .padding(horizontal = 16.dp, vertical = 12.dp),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            OnyxOutlineActionButton(
                                label = "仅提交".loc,
                                enabled = canCommit,
                                onClick = { onCommit(message, pathsArg, false) },
                                modifier = Modifier
                                    .weight(0.9f)
                                    .height(46.dp)
                            )
                            OnyxPrimaryActionButton(
                                label = if (state.isWorking) "处理中...".loc else "提交并推送".loc,
                                enabled = canCommit,
                                isLoading = state.isWorking,
                                onClick = { onCommit(message, pathsArg, true) },
                                height = 46.dp,
                                modifier = Modifier.weight(1.35f)
                            )
                        }
                    }
                }
            }
        }
    }

    if (showBranchDialog && status != null && cascadeId.isNotBlank()) {
        AlertDialog(
            onDismissRequest = { showBranchDialog = false },
            shape = onyxRadius.panelShape,
            containerColor = colors.surface,
            tonalElevation = 0.dp,
            title = { Text("切换 / 新建分支".loc, fontSize = 16.sp, fontWeight = FontWeight.SemiBold, color = colors.textPrimary) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    val list = branchesResp?.branches.orEmpty()
                    if (list.isEmpty()) {
                        Text("正在加载分支...".loc, fontSize = 13.sp, color = colors.textMuted)
                    } else {
                        Column(
                            modifier = Modifier.heightIn(max = 220.dp),
                            verticalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            list.forEach { b ->
                                val isCurrent = b == status.branch
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(onyxRadius.fieldShape)
                                        .background(if (isCurrent) colors.surfaceVariant else Color.Transparent)
                                        .border(
                                            width = if (isCurrent) 0.7.dp else 0.dp,
                                            color = if (isCurrent) colors.border else Color.Transparent,
                                            shape = onyxRadius.fieldShape
                                        )
                                        .clickable(enabled = !isCurrent) {
                                            showBranchDialog = false
                                            scope.launch {
                                                ApiClient.defaultInstance?.gitCheckoutBranch(cascadeId, b, create = false)
                                                onRefreshGit?.invoke()
                                            }
                                        }
                                        .padding(horizontal = 10.dp, vertical = 8.dp),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Text(
                                        b,
                                        fontSize = 13.sp,
                                        fontFamily = FontFamily.Monospace,
                                        fontWeight = if (isCurrent) FontWeight.SemiBold else FontWeight.Normal,
                                        color = colors.textPrimary,
                                        modifier = Modifier.weight(1f)
                                    )
                                    if (isCurrent) {
                                        OnyxMonochromeBadge(text = "当前".loc, inverted = true)
                                    }
                                }
                            }
                        }
                    }
                    OutlinedTextField(
                        value = newBranchInput,
                        onValueChange = { newBranchInput = it },
                        label = { Text("新建分支名".loc) },
                        singleLine = true,
                        shape = onyxRadius.fieldShape,
                        colors = onyxOutlinedTextFieldColors(),
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            },
            confirmButton = {
                Button(
                    enabled = newBranchInput.isNotBlank(),
                    shape = onyxRadius.fieldShape,
                    colors = onyxPrimaryButtonColors(),
                    onClick = {
                        val b = newBranchInput.trim()
                        showBranchDialog = false
                        newBranchInput = ""
                        scope.launch {
                            ApiClient.defaultInstance?.gitCheckoutBranch(cascadeId, b, create = true)
                            onRefreshGit?.invoke()
                        }
                    }
                ) { Text("新建并切换".loc) }
            },
            dismissButton = {
                TextButton(onClick = { showBranchDialog = false }) { Text("关闭".loc, color = colors.textSecondary) }
            }
        )
    }

    discardTargetPath?.let { path ->
        AlertDialog(
            onDismissRequest = { discardTargetPath = null },
            shape = onyxRadius.panelShape,
            containerColor = colors.surface,
            tonalElevation = 0.dp,
            title = { Text("丢弃文件改动？".loc, fontSize = 16.sp, fontWeight = FontWeight.SemiBold, color = colors.textPrimary) },
            text = { Text("确定丢弃 %s 的工作区改动？未跟踪文件也会被清理，此操作不可撤销。".loc(path), fontSize = 13.sp, color = colors.textSecondary) },
            confirmButton = {
                Button(
                    shape = onyxRadius.fieldShape,
                    colors = onyxDangerButtonColors(),
                    onClick = {
                        val target = path
                        discardTargetPath = null
                        scope.launch {
                            ApiClient.defaultInstance?.gitDiscardFile(cascadeId, target)
                            onRefreshGit?.invoke()
                        }
                    }
                ) { Text("丢弃".loc) }
            },
            dismissButton = {
                TextButton(onClick = { discardTargetPath = null }) { Text("取消".loc, color = colors.textSecondary) }
            }
        )
    }

    if (showWorktreePrDialog && cascadeId.isNotBlank()) {
        AlertDialog(
            onDismissRequest = { showWorktreePrDialog = false },
            shape = onyxRadius.panelShape,
            containerColor = colors.surface,
            tonalElevation = 0.dp,
            title = { Text("创建 / 更新 Worktree PR".loc, fontSize = 16.sp, fontWeight = FontWeight.SemiBold, color = colors.textPrimary) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        value = prTitle,
                        onValueChange = { prTitle = it },
                        label = { Text("PR 标题（可选，留空自动生成）".loc) },
                        singleLine = true,
                        shape = onyxRadius.fieldShape,
                        colors = onyxOutlinedTextFieldColors(),
                        modifier = Modifier.fillMaxWidth()
                    )
                    OutlinedTextField(
                        value = prBody,
                        onValueChange = { prBody = it },
                        label = { Text("PR 说明（可选）".loc) },
                        minLines = 2,
                        maxLines = 4,
                        shape = onyxRadius.fieldShape,
                        colors = onyxOutlinedTextFieldColors(),
                        modifier = Modifier.fillMaxWidth()
                    )
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        OnyxCheckbox(checked = prDraft, onCheckedChange = { prDraft = it })
                        Text("标记为草稿 PR (Draft)".loc, fontSize = 13.sp, color = colors.textPrimary)
                    }
                    prResultUrl?.let { url ->
                        Text(
                            text = url,
                            fontSize = 12.sp,
                            color = colors.accentBlue,
                            modifier = Modifier.clickable { runCatching { uriHandler.openUri(url) } }
                        )
                    }
                    prError?.let { Text(it, fontSize = 12.sp, color = colors.accentRed) }
                }
            },
            confirmButton = {
                Button(
                    enabled = !isUpdatingPr,
                    shape = onyxRadius.fieldShape,
                    colors = onyxPrimaryButtonColors(),
                    onClick = {
                        isUpdatingPr = true
                        prError = null
                        scope.launch {
                            ApiClient.defaultInstance?.updateWorktreePR(
                                cascadeId = cascadeId,
                                title = prTitle.trim().ifBlank { null },
                                body = prBody.trim().ifBlank { null },
                                draft = prDraft
                            )?.onSuccess { resp ->
                                if (resp.ok) {
                                    prResultUrl = resp.prUrl
                                    onRefreshGit?.invoke()
                                    if (resp.prUrl.isNullOrBlank()) showWorktreePrDialog = false
                                } else {
                                    prError = resp.error ?: "创建或更新 PR 失败".loc
                                }
                            }?.onFailure { prError = it.message }
                            isUpdatingPr = false
                        }
                    }
                ) {
                    Text(if (isUpdatingPr) "提交中...".loc else "同步到 PR".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { showWorktreePrDialog = false }) { Text("关闭".loc, color = colors.textSecondary) }
            }
        )
    }
}

@Composable
private fun BranchSyncCard(
    status: GitStatusResponse,
    isRefreshing: Boolean,
    onOpenBranches: (() -> Unit)? = null,
    onRefreshGit: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    OnyxGroupedCard(
        contentPadding = PaddingValues(horizontal = 14.dp, vertical = 10.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.weight(1f).padding(end = 8.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.AccountTree,
                    contentDescription = null,
                    tint = colors.textPrimary,
                    modifier = Modifier.size(16.dp)
                )
                Text(
                    text = status.branch.ifBlank { "HEAD" },
                    fontSize = 14.sp,
                    fontWeight = FontWeight.SemiBold,
                    fontFamily = FontFamily.Monospace,
                    color = colors.textPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                Text(
                    text = "↑${status.ahead} ↓${status.behind}",
                    fontSize = 12.sp,
                    style = OnyxType.tabular,
                    color = colors.textMuted,
                    maxLines = 1,
                    softWrap = false
                )
            }

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                if (onOpenBranches != null) {
                    Surface(
                        onClick = onOpenBranches,
                        shape = onyxRadius.fieldShape,
                        color = colors.surface,
                        border = BorderStroke(0.8.dp, colors.border),
                        tonalElevation = 0.dp
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(2.dp)
                        ) {
                            Text(
                                text = "切分支".loc,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.textPrimary,
                                maxLines = 1,
                                softWrap = false
                            )
                            Icon(
                                imageVector = Icons.Default.KeyboardArrowDown,
                                contentDescription = null,
                                tint = colors.textMuted,
                                modifier = Modifier.size(14.dp)
                            )
                        }
                    }
                }
                if (onRefreshGit != null) {
                    OnyxOutlineActionButton(
                        label = "拉取".loc,
                        icon = Icons.Default.Refresh,
                        compact = true,
                        isLoading = isRefreshing,
                        onClick = onRefreshGit
                    )
                }
            }
        }
    }
}

@Composable
private fun PullRequestsSection(prs: List<GitPullRequestItem>) {
    val colors = AntigravityTheme.colors
    val uriHandler = LocalUriHandler.current
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        OnyxSectionHeader(title = "GitHub Pull Requests")
        OnyxGroupedCard {
            prs.forEachIndexed { idx, pr ->
                val stateUpper = pr.state.uppercase()
                val stateColor = when (stateUpper) {
                    "MERGED" -> colors.accentBlue
                    "DRAFT" -> colors.textSecondary
                    "CLOSED" -> colors.accentRed
                    else -> colors.accentGreen
                }
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable(enabled = pr.url.isNotBlank()) {
                            runCatching { uriHandler.openUri(pr.url) }
                        }
                        .padding(horizontal = 14.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    OnyxMonochromeBadge(
                        text = stateUpper,
                        monospace = true,
                        accentColor = stateColor
                    )
                    Column(modifier = Modifier.weight(1f)) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                            if (pr.number > 0) {
                                Text(
                                    text = "#${pr.number}",
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    fontFamily = FontFamily.Monospace,
                                    color = colors.textSecondary
                                )
                            }
                            Text(
                                text = pr.title,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.textPrimary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                        if (!pr.headRefName.isNullOrBlank() && !pr.baseRefName.isNullOrBlank()) {
                            Text(
                                text = "${pr.headRefName} → ${pr.baseRefName}",
                                fontSize = 11.sp,
                                fontFamily = FontFamily.Monospace,
                                color = colors.textMuted,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                    if (pr.url.isNotBlank()) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.OpenInNew,
                            contentDescription = "Open PR",
                            tint = colors.textMuted,
                            modifier = Modifier.size(15.dp)
                        )
                    }
                }
                if (idx < prs.lastIndex) {
                    OnyxHairlineDivider(startIndent = 14.dp)
                }
            }
        }
    }
}

@Composable
private fun GitFileRow(
    file: GitFileStatus,
    checked: Boolean,
    onToggle: () -> Unit,
    onDiscard: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val (label, tint) = when (file.status) {
        "ADDED" -> "A" to colors.accentGreen
        "UNTRACKED" -> "U" to colors.accentGreen
        "DELETED" -> "D" to colors.accentRed
        "RENAMED" -> "R" to colors.accentBlue
        "CONFLICT" -> "!" to colors.accentRed
        else -> "M" to colors.accentOrange
    }
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onToggle)
            .padding(start = 6.dp, end = 10.dp, top = 8.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        OnyxCheckbox(checked = checked, onCheckedChange = { onToggle() })
        Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(2.dp)
        ) {
            Text(
                text = file.path.substringAfterLast('/'),
                fontSize = 14.sp,
                fontWeight = FontWeight.Medium,
                color = colors.textPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            val dir = file.path.substringBeforeLast('/', "")
            if (dir.isNotEmpty()) {
                Text(
                    text = dir,
                    fontSize = 11.sp,
                    color = colors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    fontFamily = FontFamily.Monospace
                )
            }
        }
        Text(
            text = label,
            fontSize = 12.sp,
            fontWeight = FontWeight.SemiBold,
            fontFamily = FontFamily.Monospace,
            color = tint
        )
        if (onDiscard != null) {
            IconButton(
                onClick = onDiscard,
                modifier = Modifier.size(30.dp)
            ) {
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.Undo,
                    contentDescription = "丢弃".loc,
                    tint = colors.textMuted,
                    modifier = Modifier.size(16.dp)
                )
            }
        }
    }
}

@Composable
private fun ColumnScope.CommitDone(
    commitId: String?,
    pushed: Boolean,
    pushError: String?,
    state: GitSheetState,
    onRetryPush: () -> Unit,
    onDismiss: () -> Unit
) {
    NoticeRow(
        buildString {
            append("已提交".loc)
            if (!commitId.isNullOrBlank()) append(" $commitId")
            if (pushed) append("，已推送".loc)
        },
        isError = false
    )
    val err = pushError ?: state.actionError
    if (err != null) {
        NoticeRow("推送失败：%s".loc(err), isError = true)
        OnyxOutlineActionButton(
            label = if (state.isWorking) "推送中...".loc else "重试推送".loc,
            enabled = !state.isWorking,
            isLoading = state.isWorking,
            onClick = onRetryPush,
            modifier = Modifier.fillMaxWidth()
        )
    }
    OnyxPrimaryActionButton(
        label = "完成".loc,
        onClick = onDismiss,
        modifier = Modifier.fillMaxWidth()
    )
}

@Composable
private fun LoadingRow(text: String) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = Modifier.fillMaxWidth().padding(vertical = 28.dp),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically
    ) {
        CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp, color = colors.accentIndigo)
        Spacer(Modifier.width(10.dp))
        Text(text, fontSize = 13.sp, color = colors.textMuted)
    }
}

@Composable
private fun NoticeRow(text: String, isError: Boolean) {
    val colors = AntigravityTheme.colors
    OnyxGroupedCard(contentPadding = PaddingValues(14.dp)) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Icon(
                imageVector = if (isError) Icons.Default.ErrorOutline else Icons.Default.CheckCircle,
                contentDescription = null,
                tint = if (isError) colors.accentOrange else colors.accentGreen,
                modifier = Modifier.size(18.dp)
            )
            Text(text, fontSize = 13.sp, color = colors.textSecondary)
        }
    }
}
