package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.loc

/**
 * 首页 [任务 | 项目] 双页签标识与兼容迁移工具。
 */
object HomeTabIds {
    const val TASKS = "tasks"
    const val PROJECTS = "projects"

    /** 将历史保存或状态恢复中的旧值 ("conversations" / "chats") 统一迁移为 "tasks"。 */
    fun normalize(raw: String?): String = when (raw?.trim()?.lowercase()) {
        TASKS, "conversations", "chats" -> TASKS
        PROJECTS -> PROJECTS
        else -> PROJECTS
    }
}

/**
 * Visibility classification for a non-in-progress task inside the Tasks tab "Completed" group.
 */
enum class CompletedTaskVisibility {
    HIDDEN,
    UNREAD,
    READ_RETAINED
}

/**
 * 全端统一「任务」页签双分类结果（进行中 + 已完成：未读已完成 + 延时留存中的已读已完成）。
 */
data class HomeTasksPartition(
    val inProgress: List<ConversationItem>,
    val completedUnread: List<ConversationItem>,
    val completedReadIds: Set<String> = emptySet()
) {
    /** Visible items in the "Completed" section (unread + delayed-dismiss read items). */
    val completed: List<ConversationItem> get() = completedUnread
    val totalCount: Int get() = inProgress.size + completedUnread.size
    val isEmpty: Boolean get() = inProgress.isEmpty() && completedUnread.isEmpty()

    fun isCompletedItemRead(id: String): Boolean = id in completedReadIds

    companion object {
        const val RECENT_COMPLETION_WINDOW_MS: Long = 24L * 3600L * 1000L
        const val COLD_START_AUTO_VIEW_GRACE_MS: Long = 10L * 60L * 1000L
        const val SAME_COMPLETION_TOLERANCE_MS: Long = 5_000L

        fun isInProgress(item: ConversationItem): Boolean {
            val needsAction = item.status.needsAction
            val isRunning = !item.status.isError && (
                item.status.isRunning ||
                    item.hasRunningTasks ||
                    item.hasRunningSubagents ||
                    item.swarmWorkingCount > 0
                )
            return needsAction || isRunning
        }

        /**
         * Four-platform unified delayed-dismiss formula for completed tasks:
         * - Unread (`markedAsUnread || lastModMs > effectiveViewMs`, or `isUnread` when no view timestamp):
         *   shown with unread blue dot ([CompletedTaskVisibility.UNREAD]).
         * - Read (`!markedAsUnread && effectiveViewMs > 0 && effectiveViewMs >= lastModMs`):
         *   locks the countdown anchor to `completedFirstViewedEpochMs` (gateway authoritative),
         *   falling back to the first local click (`clickedCompletedAt[id]` >= completionRef) or
         *   `effectiveViewMs` only when viewed within 10 minutes of completion (prevents revisiting
         *   old history from Projects from resurrecting dismissed tasks or resetting the countdown).
         */
        fun evaluateCompletedVisibility(
            item: ConversationItem,
            dismissMinutes: Int = UIPrefsResponse.DEFAULT_COMPLETED_TASK_DISMISS_MINUTES,
            nowMs: Long = System.currentTimeMillis(),
            clickedCompletedAt: Map<String, Long> = emptyMap(),
            localViewTimes: Map<String, Long> = emptyMap()
        ): CompletedTaskVisibility {
            if (item.isSubagent || item.isSideQuestion || item.isArchived || item.isDraft) {
                return CompletedTaskVisibility.HIDDEN
            }
            if (isInProgress(item)) {
                return CompletedTaskVisibility.HIDDEN
            }
            val lastModMs = item.lastModifiedEpochMs
            val completionRefMs = completedSortEpochMs(item).takeIf { it > 0L } ?: lastModMs
            val effectiveViewMs = maxOf(
                item.effectiveViewEpochMs,
                ConversationItem.parseIsoDate(item.lastUserViewTime),
                localViewTimes[item.id] ?: 0L
            )
            if (item.markedAsUnread) {
                return CompletedTaskVisibility.UNREAD
            }
            if (effectiveViewMs > 0L) {
                if (lastModMs > effectiveViewMs) {
                    return CompletedTaskVisibility.UNREAD
                }
                if (dismissMinutes == 0) {
                    return CompletedTaskVisibility.HIDDEN
                }
                val serverFirstViewedMs = item.completedFirstViewedEpochMs ?: 0L
                val rawClickMs = clickedCompletedAt[item.id] ?: 0L
                val lockedClickMs = if (rawClickMs > 0L && (completionRefMs <= 0L || rawClickMs + SAME_COMPLETION_TOLERANCE_MS >= completionRefMs)) {
                    rawClickMs
                } else {
                    0L
                }
                if (dismissMinutes < 0) {
                    val isRecentForNeverDismiss = lockedClickMs > 0L ||
                        (serverFirstViewedMs > 0L && (completionRefMs <= 0L || (serverFirstViewedMs - completionRefMs) <= RECENT_COMPLETION_WINDOW_MS)) ||
                        (completionRefMs > 0L && effectiveViewMs >= completionRefMs && (effectiveViewMs - completionRefMs) <= RECENT_COMPLETION_WINDOW_MS)
                    return if (isRecentForNeverDismiss) {
                        CompletedTaskVisibility.READ_RETAINED
                    } else {
                        CompletedTaskVisibility.HIDDEN
                    }
                }
                val anchorViewMs = when {
                    serverFirstViewedMs > 0L -> serverFirstViewedMs
                    lockedClickMs > 0L -> lockedClickMs
                    completionRefMs > 0L && effectiveViewMs >= completionRefMs &&
                        (effectiveViewMs - completionRefMs) <= COLD_START_AUTO_VIEW_GRACE_MS -> effectiveViewMs
                    else -> return CompletedTaskVisibility.HIDDEN
                }
                val elapsedSinceAnchorMs = nowMs - anchorViewMs
                return if (elapsedSinceAnchorMs < dismissMinutes.toLong() * 60_000L) {
                    CompletedTaskVisibility.READ_RETAINED
                } else {
                    CompletedTaskVisibility.HIDDEN
                }
            }
            if (item.isUnread) {
                return CompletedTaskVisibility.UNREAD
            }
            val clickedAt = clickedCompletedAt[item.id] ?: return CompletedTaskVisibility.HIDDEN
            if (dismissMinutes == 0) {
                return CompletedTaskVisibility.HIDDEN
            }
            if (dismissMinutes < 0) {
                return CompletedTaskVisibility.READ_RETAINED
            }
            return if ((nowMs - clickedAt) < dismissMinutes.toLong() * 60_000L) {
                CompletedTaskVisibility.READ_RETAINED
            } else {
                CompletedTaskVisibility.HIDDEN
            }
        }

        /**
         * In-progress task sort timestamp (newest user submission first):
         * `lastUserInputEpochMs ?: createdEpochMs ?: lastModifiedEpochMs`.
         */
        fun inProgressSortEpochMs(item: ConversationItem): Long =
            item.lastUserInputEpochMs
                ?: item.createdEpochMs
                ?: item.lastModifiedEpochMs

        /**
         * Completed task sort timestamp (newest completion time first):
         * `completedEpochMs ?: lastModifiedEpochMs ?: lastUserInputEpochMs ?: createdEpochMs`.
         */
        fun completedSortEpochMs(item: ConversationItem): Long =
            item.completedEpochMs
                ?: item.lastModifiedEpochMs.takeIf { it > 0L }
                ?: item.lastUserInputEpochMs
                ?: item.createdEpochMs
                ?: 0L

        /**
         * 严格按全端统一公式分类与排序：
         * - 排除子代理、旁路提问、归档、本地草稿。
         * - 进行中：待审批/待输入 (ACTION) 或非错误态下的运行中/活跃后台任务/活跃子代理/活跃蜂群；
         *   严格按用户最新提交时间降序（`lastUserInputEpochMs ?: createdEpochMs ?: lastModifiedEpochMs`），
         *   平手按 `lastModifiedEpochMs` 降序再按 `id` 稳定序。
         * - 已完成：未读已完成，以及满足延时消失窗口的近期已读已完成；
         *   严格按任务完成时间降序（`completedEpochMs ?: lastModifiedEpochMs ?: lastUserInputEpochMs ?: createdEpochMs`），
         *   平手按 `id` 稳定序。
         */
        fun from(
            conversations: List<ConversationItem>,
            completedTaskDismissMinutes: Int = UIPrefsResponse.DEFAULT_COMPLETED_TASK_DISMISS_MINUTES,
            nowMs: Long = System.currentTimeMillis(),
            clickedCompletedAt: Map<String, Long> = emptyMap(),
            localViewTimes: Map<String, Long> = emptyMap()
        ): HomeTasksPartition {
            val inProgress = mutableListOf<ConversationItem>()
            val completed = mutableListOf<ConversationItem>()
            val completedReadIds = mutableSetOf<String>()

            for (item in conversations) {
                if (item.isSubagent || item.isSideQuestion || item.isArchived || item.isDraft) {
                    continue
                }
                if (isInProgress(item)) {
                    inProgress.add(item)
                } else {
                    when (
                        evaluateCompletedVisibility(
                            item = item,
                            dismissMinutes = completedTaskDismissMinutes,
                            nowMs = nowMs,
                            clickedCompletedAt = clickedCompletedAt,
                            localViewTimes = localViewTimes
                        )
                    ) {
                        CompletedTaskVisibility.UNREAD -> completed.add(item)
                        CompletedTaskVisibility.READ_RETAINED -> {
                            completed.add(item)
                            completedReadIds.add(item.id)
                        }
                        CompletedTaskVisibility.HIDDEN -> Unit
                    }
                }
            }

            inProgress.sortWith(
                compareByDescending<ConversationItem> { inProgressSortEpochMs(it) }
                    .thenByDescending { it.lastModifiedEpochMs }
                    .thenBy { it.id }
            )
            completed.sortWith(
                compareByDescending<ConversationItem> { completedSortEpochMs(it) }
                    .thenBy { it.id }
            )

            return HomeTasksPartition(
                inProgress = inProgress,
                completedUnread = completed,
                completedReadIds = completedReadIds
            )
        }
    }
}

/**
 * Grouped project bucket for the Projects tab, exposing full-group running detection
 * regardless of collapsed UI state or preview truncation.
 */
data class ProjectTreeGroup(
    val key: String,
    val title: String,
    val isPureChat: Boolean,
    val projectItem: ProjectItem,
    val conversations: List<ConversationItem>
) {
    /**
     * True if ANY non-archived, non-subagent, non-draft conversation in this project is currently
     * in progress (covers collapsed state and conversations beyond the default 3-item preview).
     */
    val hasRunningTasks: Boolean
        get() = conversations.any { isConversationRunningInProject(it) }

    companion object {
        fun isConversationRunningInProject(item: ConversationItem): Boolean {
            if (item.isSubagent || item.isSideQuestion || item.isArchived || item.isDraft) {
                return false
            }
            return HomeTasksPartition.isInProgress(item)
        }
    }
}

fun buildProjectTreeGroups(
    conversations: List<ConversationItem>,
    projects: List<ProjectItem>
): List<ProjectTreeGroup> {
    val buckets = linkedMapOf<String, MutableList<ConversationItem>>()
    val projectByKey = linkedMapOf<String, ProjectItem>()

    val nonPureProjects = projects.filter { !it.isPureChat }
    nonPureProjects.forEach { proj ->
        val k = proj.displayName.ifBlank { proj.name }
        if (k.isNotBlank()) {
            projectByKey[k] = proj
            buckets.getOrPut(k) { mutableListOf() }
        }
    }

    conversations.forEach { conv ->
        val isPure = conv.isPureChat
        val matchedProject = if (isPure) null else nonPureProjects.firstOrNull { ConversationProjectMatcher.isInProject(conv, it) }
        val key = when {
            isPure -> "__pure_chat__"
            matchedProject != null -> matchedProject.displayName.ifBlank { matchedProject.name }
            else -> conv.workspaceName.ifBlank { "__pure_chat__" }
        }
        if (key == "__pure_chat__") {
            projectByKey.putIfAbsent(key, ProjectItem.PURE_CHAT)
        } else if (!projectByKey.containsKey(key)) {
            projectByKey[key] = matchedProject ?: ProjectItem(
                rawId = conv.projectId?.takeIf { !it.equals(ConversationItem.OUTSIDE_OF_PROJECT_ID, ignoreCase = true) },
                name = key,
                alias = null,
                uri = conv.workspaceUri.orEmpty(),
                path = "",
                isWorkspace = true
            )
        }
        buckets.getOrPut(key) { mutableListOf() }.add(conv)
    }

    val result = buckets.map { (key, list) ->
        val isPure = key == "__pure_chat__"
        val proj = projectByKey[key] ?: ProjectItem.PURE_CHAT
        val title = if (isPure) "自由对话".loc else proj.displayName.ifBlank { key }
        val sortedList = list.sortedByDescending { it.lastModifiedEpochMs }
        ProjectTreeGroup(
            key = key,
            title = title,
            isPureChat = isPure,
            projectItem = proj,
            conversations = sortedList
        )
    }

    return result.sortedWith(
        compareBy<ProjectTreeGroup> { it.isPureChat }
            .thenByDescending { it.conversations.firstOrNull()?.lastModifiedEpochMs ?: 0L }
            .thenBy { it.title.lowercase() }
    )
}
