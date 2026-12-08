package com.antigravity.mobile.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Info
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.RunningTaskItem
import com.antigravity.mobile.data.model.SubagentItem
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.theme.OnyxType
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * 聊天顶栏极简状态胶囊（对齐 Antigravity 网页版）：
 * 不再在聊天底部展开笨重的任务/子代理卡片，有运行中项目时在顶栏显示微胶囊，点击进入任务详情下一页。
 */
@Composable
fun ActiveTasksHeaderPill(
    taskCount: Int,
    subagentCount: Int,
    compact: Boolean = false,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val total = taskCount + subagentCount
    if (total <= 0) return

    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val label = when {
        compact && taskCount > 0 && subagentCount > 0 -> "$total ${"运行中".loc}"
        taskCount > 0 && subagentCount > 0 -> "$taskCount ${"任务".loc} · $subagentCount ${"子代理".loc}"
        taskCount > 0 -> "$taskCount ${"任务".loc}"
        else -> "$subagentCount ${"子代理".loc}"
    }

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(5.dp),
        modifier = modifier
            .height(26.dp)
            .clip(onyxRadius.fieldShape)
            .background(colors.surface)
            .border(0.8.dp, colors.border, onyxRadius.fieldShape)
            .clickable(onClick = onClick)
            .padding(start = 8.dp, end = 6.dp)
    ) {
        CircularProgressIndicator(
            modifier = Modifier.size(11.dp),
            strokeWidth = 1.6.dp,
            color = colors.accentBlue,
            trackColor = colors.accentBlue.copy(alpha = 0.2f)
        )
        Text(
            text = label,
            fontSize = 11.sp,
            fontWeight = FontWeight.Medium,
            style = OnyxType.tabular,
            color = colors.textSecondary,
            maxLines = 1,
            softWrap = false,
            overflow = TextOverflow.Ellipsis
        )
        Icon(
            imageVector = Icons.Default.ChevronRight,
            contentDescription = null,
            tint = colors.textMuted,
            modifier = Modifier.size(13.dp)
        )
    }
}

/**
 * 当前会话「运行中任务与子代理」详情下一页（Sheet）。
 * 完整承载原先底部悬浮卡片的所有查看、复制、转后台、交互终端、终止与子代理跳转/关停能力。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ActiveTasksDetailSheet(
    cascadeId: String,
    tasks: List<RunningTaskItem>,
    subagents: List<SubagentItem>,
    canStopSubagent: Boolean,
    onStopTask: (RunningTaskItem) -> Unit,
    onSendTaskToBackground: (RunningTaskItem, (String) -> Unit) -> Unit,
    onOpenSubagent: (SubagentItem) -> Unit,
    onStopSubagent: (SubagentItem) -> Unit,
    onOpenGlobalTasks: () -> Unit,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    var localNotice by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(localNotice) {
        val msg = localNotice ?: return@LaunchedEffect
        delay(if (msg.length > 24) 4000L else 2800L)
        if (localNotice == msg) {
            localNotice = null
        }
    }

    val dismissSmoothly: ((() -> Unit)?) -> Unit = { afterDismiss ->
        scope.launch {
            runCatching { sheetState.hide() }
        }.invokeOnCompletion {
            onDismiss()
            afterDismiss?.invoke()
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = Color.Transparent,
        dragHandle = null,
        contentWindowInsets = { WindowInsets(0, 0, 0, 0) }
    ) {
        TallSheetBody(
            containerColor = colors.background,
            onDismiss = onDismiss
        ) {
            SheetGrabHandle(color = colors.textMuted.copy(alpha = 0.30f))

            OnyxSheetHeader(
                title = "运行中任务".loc,
                trailingActions = {
                    OnyxOutlineActionButton(
                        label = "终端与全局".loc,
                        compact = true,
                        onClick = { dismissSmoothly(onOpenGlobalTasks) }
                    )
                },
                onDone = { dismissSmoothly(null) }
            )

            // Sheet 内顶部局部反馈条，避免「转后台」结果被底部弹窗遮罩挡住
            AnimatedVisibility(
                visible = !localNotice.isNullOrBlank(),
                enter = fadeIn() + expandVertically(),
                exit = fadeOut() + shrinkVertically()
            ) {
                val msg = localNotice.orEmpty()
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 14.dp, vertical = 8.dp)
                        .clip(onyxRadius.fieldShape)
                        .background(colors.accentBlue.copy(alpha = 0.12f))
                        .border(0.6.dp, colors.accentBlue.copy(alpha = 0.3f), onyxRadius.fieldShape)
                        .clickable { localNotice = null }
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.Info,
                        contentDescription = null,
                        tint = colors.accentBlue,
                        modifier = Modifier.size(15.dp)
                    )
                    Text(
                        text = msg,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.textPrimary,
                        modifier = Modifier.weight(1f)
                    )
                    Icon(
                        imageVector = Icons.Default.Close,
                        contentDescription = "关闭".loc,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(14.dp)
                    )
                }
            }

            Column(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 14.dp, vertical = 14.dp)
                    .navigationBarsPadding(),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                if (tasks.isEmpty() && subagents.isEmpty()) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 44.dp, horizontal = 20.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Text(
                            text = "当前会话暂无运行中的任务或子代理".loc,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textPrimary,
                            textAlign = TextAlign.Center
                        )
                        Text(
                            text = "任务执行完毕后会自动收敛，保持对话界面清爽".loc,
                            fontSize = 13.sp,
                            color = colors.textMuted,
                            textAlign = TextAlign.Center
                        )
                        Spacer(modifier = Modifier.height(6.dp))
                        OnyxPrimaryActionButton(
                            label = "查看终端与全局后台任务".loc,
                            onClick = { dismissSmoothly(onOpenGlobalTasks) }
                        )
                    }
                } else {
                    if (tasks.isNotEmpty()) {
                        RunningTasksCard(
                            tasks = tasks,
                            onStopTask = onStopTask,
                            onSendToBackground = { task ->
                                onSendTaskToBackground(task) { feedback ->
                                    localNotice = feedback
                                }
                            },
                            cascadeId = cascadeId,
                            compactMode = false,
                            modifier = Modifier.fillMaxWidth()
                        )
                    }

                    if (subagents.isNotEmpty()) {
                        SubagentsCard(
                            items = subagents,
                            canStop = canStopSubagent,
                            onOpen = { item ->
                                dismissSmoothly { onOpenSubagent(item) }
                            },
                            onStop = onStopSubagent,
                            modifier = Modifier.fillMaxWidth()
                        )
                    }
                }
            }
        }
    }
}
