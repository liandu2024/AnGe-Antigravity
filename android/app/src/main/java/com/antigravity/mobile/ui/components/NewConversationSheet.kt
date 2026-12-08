package com.antigravity.mobile.ui.components

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.MoreHoriz
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material.icons.outlined.ChatBubbleOutline
import androidx.compose.material.icons.outlined.CreateNewFolder
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.WorkOutline
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathFillType
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.util.loc

private val GitHubOctocatIcon: ImageVector by lazy {
    val pathData = "M12.3364 2.2467C6.81143 2.2467 2.33643 6.7217 2.33643 12.2467C2.33643 16.6717 5.19893 20.4092 9.17393 21.7342C9.67393 21.8217 9.86143 21.5217 9.86143 21.2592C9.86143 21.0217 9.84893 20.2342 9.84893 19.3967C7.33643 19.8592 6.68643 18.7842 6.48643 18.2217C6.37393 17.9342 5.88643 17.0467 5.46143 16.8092C5.11143 16.6217 4.61143 16.1592 5.44893 16.1467C6.23643 16.1342 6.79893 16.8717 6.98643 17.1717C7.88643 18.6842 9.32393 18.2592 9.89893 17.9967C9.98643 17.3467 10.2489 16.9092 10.5364 16.6592C8.31143 16.4092 5.98643 15.5467 5.98643 11.7217C5.98643 10.6342 6.37393 9.7342 7.01143 9.0342C6.91143 8.7842 6.56143 7.7592 7.11143 6.3842C7.11143 6.3842 7.94893 6.1217 9.86143 7.4092C10.6614 7.1842 11.5114 7.0717 12.3614 7.0717C13.2114 7.0717 14.0614 7.1842 14.8614 7.4092C16.7739 6.1092 17.6114 6.3842 17.6114 6.3842C18.1614 7.7592 17.8114 8.7842 17.7114 9.0342C18.3489 9.7342 18.7364 10.6217 18.7364 11.7217C18.7364 15.5592 16.3989 16.4092 14.1739 16.6592C14.5364 16.9717 14.8489 17.5717 14.8489 18.5092C14.8489 19.8467 14.8364 20.9217 14.8364 21.2592C14.8364 21.5217 15.0239 21.8342 15.5239 21.7342C17.5091 21.064 19.2341 19.7882 20.4562 18.0862C21.6783 16.3843 22.3359 14.342 22.3364 12.2467C22.3364 6.7217 17.8614 2.2467 12.3364 2.2467Z"
    ImageVector.Builder(
        name = "GitHubOctocat",
        defaultWidth = 24.dp,
        defaultHeight = 24.dp,
        viewportWidth = 25f,
        viewportHeight = 24f
    ).addPath(
        pathData = PathParser().parsePathString(pathData).toNodes(),
        fill = SolidColor(Color.Black),
        pathFillType = PathFillType.EvenOdd
    ).build()
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
fun NewConversationSheet(
    projects: List<ProjectItem>,
    isLoading: Boolean,
    errorMessage: String? = null,
    onRefreshProjects: () -> Unit = {},
    onSelectProject: (ProjectItem) -> Unit,
    onEditProjectAlias: ((ProjectItem) -> Unit)? = null,
    onStartWorktreeSession: ((ProjectItem) -> Unit)? = null,
    onCloneGitHubRepo: ((String) -> Unit)? = null,
    onAddLocalWorkspace: (suspend (String) -> String?)? = null,
    initialSubPage: Int = 0,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    var longPressedProject by remember { mutableStateOf<ProjectItem?>(null) }
    var activeSubPage by remember(initialSubPage) { mutableIntStateOf(initialSubPage) } // 0 = Main list, 1 = Clone GitHub, 2 = Add Local Workspace
    val hasProjectMoreActions = onStartWorktreeSession != null || onEditProjectAlias != null
    val displayedError = errorMessage

    LaunchedEffect(Unit) {
        onRefreshProjects()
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
            BackHandler(enabled = activeSubPage != 0) {
                activeSubPage = 0
            }
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .fillMaxHeight()
            ) {
                SheetGrabHandle(color = colors.textMuted.copy(alpha = 0.30f))

                if (activeSubPage == 1) {
                    CloneGitHubRepoSubView(
                        onBack = { activeSubPage = 0 },
                        onProjectReady = { _ -> onRefreshProjects() },
                        onStartConversation = { project ->
                            activeSubPage = 0
                            onSelectProject(project)
                        }
                    )
                } else if (activeSubPage == 2) {
                    AddLocalWorkspaceSubView(
                        onBack = { activeSubPage = 0 },
                        onProjectReady = { _ -> onRefreshProjects() },
                        onStartConversation = { project ->
                            activeSubPage = 0
                            onSelectProject(project)
                        }
                    )
                } else {
                    // Onyx v2 Sheet Header: 左对齐标题 + 右侧微描边 GitHub/添加目录图标按钮 + 「完成」胶囊
                    OnyxSheetHeader(
                        title = "新建会话".loc,
                        trailingActions = {
                            OnyxOutlineIconButton(
                                icon = GitHubOctocatIcon,
                                contentDescription = "克隆 GitHub 仓库".loc,
                                size = 34.dp,
                                iconSize = 17.dp,
                                onClick = { activeSubPage = 1 }
                            )
                            OnyxOutlineIconButton(
                                icon = Icons.Outlined.CreateNewFolder,
                                contentDescription = "添加本地工作区".loc,
                                size = 34.dp,
                                iconSize = 17.dp,
                                onClick = { activeSubPage = 2 }
                            )
                        },
                        onDone = onDismiss
                    )

                    // Error banner if any
                    if (displayedError != null) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 16.dp, vertical = 6.dp)
                                .clip(onyxRadius.fieldShape)
                                .background(colors.accentOrange.copy(alpha = 0.10f))
                                .border(0.6.dp, colors.accentOrange.copy(alpha = 0.28f), onyxRadius.fieldShape)
                                .padding(horizontal = 12.dp, vertical = 9.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Warning,
                                contentDescription = null,
                                tint = colors.accentOrange,
                                modifier = Modifier.size(15.dp)
                            )
                            Text(
                                text = displayedError,
                                fontSize = 13.sp,
                                color = colors.textPrimary,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }

                    LazyColumn(
                        modifier = Modifier
                            .fillMaxWidth()
                            .weight(1f),
                        verticalArrangement = Arrangement.spacedBy(16.dp),
                        contentPadding = PaddingValues(
                            start = 16.dp,
                            end = 16.dp,
                            top = 4.dp,
                            bottom = 24.dp + WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
                        )
                    ) {
                        // 1. 纯白「纯对话 (Chat)」行（0 紫蓝微底）
                        item(key = "chat_pure") {
                            OnyxGroupedCard {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clickable { onSelectProject(ProjectItem.PURE_CHAT) }
                                        .padding(horizontal = 14.dp, vertical = 14.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(38.dp)
                                            .clip(onyxRadius.fieldShape)
                                            .background(colors.surfaceVariant)
                                            .border(0.6.dp, colors.border, onyxRadius.fieldShape),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Icon(
                                            imageVector = Icons.Outlined.ChatBubbleOutline,
                                            contentDescription = "对话".loc,
                                            tint = colors.textPrimary,
                                            modifier = Modifier.size(19.dp)
                                        )
                                    }

                                    Column(
                                        modifier = Modifier.weight(1f),
                                        verticalArrangement = Arrangement.spacedBy(2.dp)
                                    ) {
                                        Text(
                                            text = "纯对话 (Chat)".loc,
                                            fontSize = 15.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = colors.textPrimary,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                        Text(
                                            text = "不关联任何工作区，即开即聊".loc,
                                            fontSize = 12.sp,
                                            color = colors.textMuted,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }

                                    Icon(
                                        imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                        contentDescription = null,
                                        tint = colors.textMuted,
                                        modifier = Modifier.size(18.dp)
                                    )
                                }
                            }
                        }

                        // 2. 单一纯白细框「本地工作区」合集列表（底部内嵌自定义目录行）
                        item(key = "local_workspaces_group") {
                            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                OnyxSectionHeader(
                                    title = if (projects.isNotEmpty()) {
                                        "${"本地工作区".loc} · ${projects.size}"
                                    } else {
                                        "本地工作区".loc
                                    }
                                )

                                OnyxGroupedCard {
                                    if (isLoading && projects.isEmpty()) {
                                        Row(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .padding(vertical = 22.dp),
                                            horizontalArrangement = Arrangement.Center,
                                            verticalAlignment = Alignment.CenterVertically
                                        ) {
                                            CircularProgressIndicator(
                                                color = colors.accentIndigo,
                                                modifier = Modifier.size(18.dp),
                                                strokeWidth = 2.dp
                                            )
                                            Spacer(modifier = Modifier.width(10.dp))
                                            Text(
                                                text = "正在拉取工作区列表...".loc,
                                                fontSize = 13.sp,
                                                color = colors.textMuted
                                            )
                                        }
                                    } else {
                                        projects.forEachIndexed { idx, project ->
                                            Row(
                                                modifier = Modifier
                                                    .fillMaxWidth()
                                                    .combinedClickable(
                                                        onClick = { onSelectProject(project) },
                                                        onLongClick = if (hasProjectMoreActions) {
                                                            {
                                                                if (onStartWorktreeSession != null) longPressedProject = project
                                                                else onEditProjectAlias?.invoke(project)
                                                            }
                                                        } else null
                                                    )
                                                    .padding(start = 14.dp, end = 12.dp, top = 12.dp, bottom = 12.dp),
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(12.dp)
                                            ) {
                                                Icon(
                                                    imageVector = if (project.isWorkspace) Icons.Outlined.WorkOutline else Icons.Outlined.Folder,
                                                    contentDescription = "工作区".loc,
                                                    tint = colors.textPrimary,
                                                    modifier = Modifier.size(19.dp)
                                                )

                                                Column(
                                                    modifier = Modifier.weight(1f),
                                                    verticalArrangement = Arrangement.spacedBy(2.dp)
                                                ) {
                                                    Row(
                                                        verticalAlignment = Alignment.CenterVertically,
                                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                                    ) {
                                                        Text(
                                                            text = project.displayName,
                                                            modifier = Modifier.weight(1f, fill = false),
                                                            fontSize = 15.sp,
                                                            fontWeight = FontWeight.SemiBold,
                                                            color = colors.textPrimary,
                                                            maxLines = 1,
                                                            overflow = TextOverflow.Ellipsis
                                                        )
                                                        if (project.sessionCount > 0) {
                                                            OnyxMonochromeBadge(
                                                                text = "${project.sessionCount} 会话".loc
                                                            )
                                                        }
                                                    }

                                                    val displayPath = project.path.ifBlank { project.uri }
                                                    val subtitleText = if (project.hasCustomAlias) {
                                                        "${project.name} · $displayPath"
                                                    } else {
                                                        displayPath
                                                    }
                                                    if (subtitleText.isNotBlank()) {
                                                        Text(
                                                            text = subtitleText,
                                                            fontSize = 11.sp,
                                                            fontFamily = FontFamily.Monospace,
                                                            color = colors.textMuted,
                                                            maxLines = 1,
                                                            overflow = TextOverflow.Ellipsis
                                                        )
                                                    }
                                                }

                                                if (hasProjectMoreActions) {
                                                    IconButton(
                                                        onClick = {
                                                            if (onStartWorktreeSession != null) longPressedProject = project
                                                            else onEditProjectAlias?.invoke(project)
                                                        },
                                                        modifier = Modifier.size(30.dp)
                                                    ) {
                                                        Icon(
                                                            imageVector = Icons.Default.MoreHoriz,
                                                            contentDescription = "工作区更多操作".loc,
                                                            tint = colors.textMuted,
                                                            modifier = Modifier.size(18.dp)
                                                        )
                                                    }
                                                }

                                                Icon(
                                                    imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                                    contentDescription = null,
                                                    tint = colors.textMuted,
                                                    modifier = Modifier.size(18.dp)
                                                )
                                            }
                                            if (idx < projects.lastIndex) {
                                                OnyxHairlineDivider(startIndent = 45.dp)
                                            }
                                        }
                                    }

                                    // 底部内嵌自定义目录行
                                    if (projects.isNotEmpty() || isLoading) {
                                        OnyxHairlineDivider()
                                    }
                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .clickable { activeSubPage = 2 }
                                            .padding(start = 14.dp, end = 12.dp, top = 13.dp, bottom = 13.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(12.dp)
                                    ) {
                                        Icon(
                                            imageVector = Icons.Outlined.CreateNewFolder,
                                            contentDescription = null,
                                            tint = colors.textSecondary,
                                            modifier = Modifier.size(19.dp)
                                        )
                                        Text(
                                            text = "指定自定义目录路径...".loc,
                                            fontSize = 14.sp,
                                            fontWeight = FontWeight.Medium,
                                            color = colors.textPrimary,
                                            modifier = Modifier.weight(1f)
                                        )
                                        Icon(
                                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                            contentDescription = null,
                                            tint = colors.textMuted,
                                            modifier = Modifier.size(18.dp)
                                        )
                                    }
                                }
                            }
                        }

                        // 3. 紧凑 SSH 远端主机卡片
                        item(key = "remote_ssh_section") {
                            RemoteSshSection(onConnected = onRefreshProjects)
                        }
                    }
                }
            }
        }
    }

    longPressedProject?.let { proj ->
        AlertDialog(
            onDismissRequest = { longPressedProject = null },
            shape = onyxRadius.panelShape,
            containerColor = colors.surface,
            tonalElevation = 0.dp,
            titleContentColor = colors.textPrimary,
            textContentColor = colors.textSecondary,
            title = { Text(proj.displayName, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    if (proj.path.isNotBlank()) {
                        Text(
                            text = proj.path,
                            fontSize = 11.sp,
                            fontFamily = FontFamily.Monospace,
                            color = colors.textMuted,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    if (onStartWorktreeSession != null) {
                        OnyxPrimaryActionButton(
                            label = "在独立 Worktree 开启会话".loc,
                            onClick = {
                                val target = proj
                                longPressedProject = null
                                onStartWorktreeSession.invoke(target)
                            },
                            modifier = Modifier.fillMaxWidth()
                        )
                    }
                    if (onEditProjectAlias != null) {
                        OnyxOutlineActionButton(
                            label = "设置工作区备注".loc,
                            icon = Icons.Default.Edit,
                            onClick = {
                                val target = proj
                                longPressedProject = null
                                onEditProjectAlias.invoke(target)
                            },
                            modifier = Modifier.fillMaxWidth()
                        )
                    }
                }
            },
            confirmButton = {},
            dismissButton = {
                TextButton(onClick = { longPressedProject = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }
}
