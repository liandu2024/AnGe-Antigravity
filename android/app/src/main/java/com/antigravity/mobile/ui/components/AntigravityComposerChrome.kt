package com.antigravity.mobile.ui.components

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AccountTree
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.AlternateEmail
import androidx.compose.material.icons.filled.AttachFile
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Code
import androidx.compose.material.icons.filled.Computer
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Shield
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.GatewayProfile
import com.antigravity.mobile.data.model.ModelDefaults
import com.antigravity.mobile.data.model.ModelsResponse
import com.antigravity.mobile.data.model.PermissionStateResponse
import com.antigravity.mobile.data.service.GatewayProfileStore
import com.antigravity.mobile.data.service.GatewaySwitcher
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.flow.MutableStateFlow

/**
 * Official Antigravity 2.37.0 outer composer top context bar.
 * Always visible across phone, tablet, and desktop layouts:
 * [ Host v | Project v | Branch v ]
 * Every dropdown anchors directly to its own trigger button.
 */
@Composable
fun AntigravityContextBar(
    workspaceName: String,
    isDraftSession: Boolean,
    currentBranch: String?,
    availableBranches: List<String>,
    isLoadingBranches: Boolean,
    hasGitChanges: Boolean,
    hasSessionChanges: Boolean,
    onSwitchDraftWorkspace: () -> Unit,
    onStartNewSession: () -> Unit,
    onRefreshBranches: () -> Unit,
    onCheckoutBranch: (String) -> Unit,
    onRequestCreateBranch: () -> Unit,
    onOpenGitSheet: () -> Unit,
    onOpenChangesSheet: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val gwStore = remember { GatewayProfileStore.sharedOrNull() }
    val emptyProfiles = remember { MutableStateFlow<List<GatewayProfile>>(emptyList()) }
    val emptyActiveId = remember { MutableStateFlow<String?>(null) }
    val profiles by (gwStore?.profilesFlow ?: emptyProfiles).collectAsState()
    val activeProfileId by (gwStore?.activeProfileIdFlow ?: emptyActiveId).collectAsState()
    val activeProfile = remember(profiles, activeProfileId) {
        profiles.firstOrNull { it.id == activeProfileId } ?: profiles.firstOrNull()
    }

    var showHostMenu by remember { mutableStateOf(false) }
    var showProjectMenu by remember { mutableStateOf(false) }
    var showBranchMenu by remember { mutableStateOf(false) }

    val hostLabel = activeProfile?.resolvedDisplayName?.takeIf { it.isNotBlank() } ?: "本机电脑".loc
    val projectLabel = workspaceName.trim().ifBlank { "Chat" }
    val branchLabel = currentBranch?.trim().orEmpty().ifBlank { "main" }
    val showBranchTrigger = !workspaceName.equals("Chat", ignoreCase = true) && workspaceName.isNotBlank()

    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 10.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(2.dp)
    ) {
        // 1. Host trigger
        Box(modifier = Modifier.weight(1f, fill = false)) {
            Row(
                modifier = Modifier
                    .clip(onyxRadius.fieldShape)
                    .clickable { showHostMenu = true }
                    .padding(horizontal = 6.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Computer,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(13.dp)
                )
                Text(
                    text = hostLabel,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.Medium,
                    color = colors.textSecondary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                Icon(
                    imageVector = Icons.Default.KeyboardArrowDown,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(13.dp)
                )
            }

            OnyxDropdownMenu(
                expanded = showHostMenu,
                onDismissRequest = { showHostMenu = false }
            ) {
                if (profiles.isEmpty()) {
                    DropdownMenuItem(
                        text = {
                            Text(
                                text = "本机电脑".loc,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.textPrimary
                            )
                        },
                        trailingIcon = {
                            Icon(
                                imageVector = Icons.Default.Check,
                                contentDescription = null,
                                tint = colors.textPrimary,
                                modifier = Modifier.size(15.dp)
                            )
                        },
                        onClick = { showHostMenu = false }
                    )
                } else {
                    profiles.forEach { profile ->
                        val isCurrent = profile.id == activeProfile?.id
                        DropdownMenuItem(
                            text = {
                                Text(
                                    text = profile.resolvedDisplayName,
                                    fontSize = 13.sp,
                                    fontWeight = if (isCurrent) FontWeight.SemiBold else FontWeight.Normal,
                                    color = colors.textPrimary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            },
                            leadingIcon = {
                                Icon(
                                    imageVector = Icons.Default.Computer,
                                    contentDescription = null,
                                    tint = if (isCurrent) colors.textPrimary else colors.textMuted,
                                    modifier = Modifier.size(16.dp)
                                )
                            },
                            trailingIcon = if (isCurrent) {
                                {
                                    Icon(
                                        imageVector = Icons.Default.Check,
                                        contentDescription = null,
                                        tint = colors.textPrimary,
                                        modifier = Modifier.size(15.dp)
                                    )
                                }
                            } else null,
                            onClick = {
                                showHostMenu = false
                                if (!isCurrent) {
                                    GatewaySwitcher.switchTo(
                                        profileId = profile.id,
                                        currentConversations = null,
                                        showToast = true
                                    )
                                }
                            }
                        )
                    }
                }
            }
        }

        // 2. Project / Workspace trigger
        Box(modifier = Modifier.weight(1.2f, fill = false)) {
            Row(
                modifier = Modifier
                    .clip(onyxRadius.fieldShape)
                    .clickable {
                        if (isDraftSession) {
                            onSwitchDraftWorkspace()
                        } else {
                            showProjectMenu = true
                        }
                    }
                    .padding(horizontal = 6.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Folder,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(13.dp)
                )
                Text(
                    text = projectLabel,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.Medium,
                    color = colors.textSecondary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                Icon(
                    imageVector = Icons.Default.KeyboardArrowDown,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(13.dp)
                )
            }

            OnyxDropdownMenu(
                expanded = showProjectMenu,
                onDismissRequest = { showProjectMenu = false }
            ) {
                DropdownMenuItem(
                    text = {
                        Text(
                            text = "在「%s」新建会话".loc(projectLabel),
                            fontSize = 13.sp,
                            color = colors.textPrimary
                        )
                    },
                    leadingIcon = {
                        Icon(
                            imageVector = Icons.Default.Add,
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(16.dp)
                        )
                    },
                    onClick = {
                        showProjectMenu = false
                        onStartNewSession()
                    }
                )
                if (hasSessionChanges) {
                    DropdownMenuItem(
                        text = {
                            Text(
                                text = "查看本会话改动".loc,
                                fontSize = 13.sp,
                                color = colors.textPrimary
                            )
                        },
                        leadingIcon = {
                            Icon(
                                imageVector = Icons.Default.Code,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(16.dp)
                            )
                        },
                        onClick = {
                            showProjectMenu = false
                            onOpenChangesSheet()
                        }
                    )
                }
            }
        }

        // 3. Git Branch trigger
        if (showBranchTrigger) {
            Box(modifier = Modifier.weight(1f, fill = false)) {
                Row(
                    modifier = Modifier
                        .clip(onyxRadius.fieldShape)
                        .clickable {
                            onRefreshBranches()
                            showBranchMenu = true
                        }
                        .padding(horizontal = 6.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.AccountTree,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(13.dp)
                    )
                    Text(
                        text = branchLabel,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.textSecondary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    Icon(
                        imageVector = Icons.Default.KeyboardArrowDown,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(13.dp)
                    )
                }

                OnyxDropdownMenu(
                    expanded = showBranchMenu,
                    onDismissRequest = { showBranchMenu = false }
                ) {
                    if (isLoadingBranches && availableBranches.isEmpty()) {
                        DropdownMenuItem(
                            text = {
                                Text(
                                    text = "正在加载分支...".loc,
                                    fontSize = 13.sp,
                                    color = colors.textMuted
                                )
                            },
                            onClick = {}
                        )
                    } else {
                        val shownBranches = availableBranches.ifEmpty { listOf(branchLabel) }
                        shownBranches.take(12).forEach { branch ->
                            val isCurrent = branch == branchLabel
                            DropdownMenuItem(
                                text = {
                                    Text(
                                        text = branch,
                                        fontSize = 13.sp,
                                        fontWeight = if (isCurrent) FontWeight.SemiBold else FontWeight.Normal,
                                        color = colors.textPrimary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                },
                                leadingIcon = {
                                    Icon(
                                        imageVector = Icons.Default.AccountTree,
                                        contentDescription = null,
                                        tint = if (isCurrent) colors.textPrimary else colors.textMuted,
                                        modifier = Modifier.size(15.dp)
                                    )
                                },
                                trailingIcon = if (isCurrent) {
                                    {
                                        Icon(
                                            imageVector = Icons.Default.Check,
                                            contentDescription = null,
                                            tint = colors.textPrimary,
                                            modifier = Modifier.size(15.dp)
                                        )
                                    }
                                } else null,
                                onClick = {
                                    showBranchMenu = false
                                    if (!isCurrent) onCheckoutBranch(branch)
                                }
                            )
                        }
                    }
                    HorizontalDivider(color = colors.border, thickness = 0.5.dp)
                    DropdownMenuItem(
                        text = {
                            Text(
                                text = "新建分支...".loc,
                                fontSize = 13.sp,
                                color = colors.textPrimary
                            )
                        },
                        leadingIcon = {
                            Icon(
                                imageVector = Icons.Default.Add,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(16.dp)
                            )
                        },
                        onClick = {
                            showBranchMenu = false
                            onRequestCreateBranch()
                        }
                    )
                    if (hasGitChanges) {
                        DropdownMenuItem(
                            text = {
                                Text(
                                    text = "打开 Git 提交面板".loc,
                                    fontSize = 13.sp,
                                    color = colors.textPrimary
                                )
                            },
                            leadingIcon = {
                                Icon(
                                    imageVector = Icons.Default.Refresh,
                                    contentDescription = null,
                                    tint = colors.textSecondary,
                                    modifier = Modifier.size(16.dp)
                                )
                            },
                            onClick = {
                                showBranchMenu = false
                                onOpenGitSheet()
                            }
                        )
                    }
                }
            }
        }
    }
}

/**
 * Official Antigravity 2.37.0 inner composer bottom toolbar:
 * Left: [+] [Model Name Effort v]
 * Right: [Shield Permission v] [Mic] [Action Circle Button Slot]
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun AntigravityComposerToolbar(
    activeModel: String,
    modelCatalog: ModelsResponse?,
    modelSlidePickerState: ModelSlidePickerState,
    effectivePermissionMode: String,
    isPermissionOverridden: Boolean,
    globalPermissionMode: String,
    showPermissionChip: Boolean = true,
    isDictating: Boolean,
    hasGitChanges: Boolean,
    hasSessionChanges: Boolean,
    onDismissKeyboard: () -> Unit,
    onOpenAttachments: () -> Unit,
    onOpenMentionPicker: () -> Unit,
    onOpenWorkflowTemplates: () -> Unit,
    onOpenChangesSheet: () -> Unit,
    onOpenGitSheet: () -> Unit,
    onSelectPermissionMode: (String) -> Unit,
    onToggleDictation: () -> Unit,
    actionButton: @Composable () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val fullModelName = remember(activeModel, modelCatalog) {
        ModelDefaults.displayName(activeModel, modelCatalog?.models.orEmpty())
    }
    val (modelTitle, modelEffort) = remember(fullModelName) {
        splitModelLabelAndEffort(fullModelName)
    }

    var showPlusMenu by remember { mutableStateOf(false) }
    var showPermissionDropdown by remember { mutableStateOf(false) }

    val modelChevronRotation by animateFloatAsState(
        targetValue = if (modelSlidePickerState.isPresented) 180f else 0f,
        label = "modelChevronRotation"
    )
    val permissionLabel = remember(effectivePermissionMode) {
        PermissionStateResponse.compactLabel(effectivePermissionMode)
    }
    val permissionTint = when (PermissionStateResponse.canonicalMode(effectivePermissionMode)) {
        "turbo" -> colors.accentRed
        "auto" -> colors.accentOrange
        "default" -> colors.accentBlue
        else -> colors.textSecondary
    }

    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(start = 8.dp, end = 8.dp, top = 2.dp, bottom = 7.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp)
    ) {
        // 1. "+" Menu Button
        Box {
            Box(
                modifier = Modifier
                    .size(32.dp)
                    .clip(CircleShape)
                    .combinedClickable(
                        onClick = {
                            onDismissKeyboard()
                            showPlusMenu = true
                        },
                        onLongClick = {
                            onDismissKeyboard()
                            onOpenAttachments()
                        }
                    ),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.Default.Add,
                    contentDescription = "添加附件或上下文".loc,
                    tint = colors.textSecondary,
                    modifier = Modifier.size(19.dp)
                )
            }

            OnyxDropdownMenu(
                expanded = showPlusMenu,
                onDismissRequest = { showPlusMenu = false }
            ) {
                DropdownMenuItem(
                    text = { Text("上传图片或文件".loc, fontSize = 13.sp, color = colors.textPrimary) },
                    leadingIcon = {
                        Icon(
                            imageVector = Icons.Default.AttachFile,
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(16.dp)
                        )
                    },
                    onClick = {
                        showPlusMenu = false
                        onOpenAttachments()
                    }
                )
                DropdownMenuItem(
                    text = { Text("引用代码或文件 (@)".loc, fontSize = 13.sp, color = colors.textPrimary) },
                    leadingIcon = {
                        Icon(
                            imageVector = Icons.Default.AlternateEmail,
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(16.dp)
                        )
                    },
                    onClick = {
                        showPlusMenu = false
                        onOpenMentionPicker()
                    }
                )
                DropdownMenuItem(
                    text = { Text("工作流模板 (Workflow)".loc, fontSize = 13.sp, color = colors.textPrimary) },
                    leadingIcon = {
                        Icon(
                            imageVector = Icons.Default.AutoAwesome,
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(16.dp)
                        )
                    },
                    onClick = {
                        showPlusMenu = false
                        onOpenWorkflowTemplates()
                    }
                )
                if (hasSessionChanges || hasGitChanges) {
                    HorizontalDivider(color = colors.border, thickness = 0.5.dp)
                }
                if (hasSessionChanges) {
                    DropdownMenuItem(
                        text = { Text("查看会话改动 (Changes)".loc, fontSize = 13.sp, color = colors.textPrimary) },
                        leadingIcon = {
                            Icon(
                                imageVector = Icons.Default.Code,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(16.dp)
                            )
                        },
                        onClick = {
                            showPlusMenu = false
                            onOpenChangesSheet()
                        }
                    )
                }
                if (hasGitChanges) {
                    DropdownMenuItem(
                        text = { Text("Git 提交与推送".loc, fontSize = 13.sp, color = colors.textPrimary) },
                        leadingIcon = {
                            Icon(
                                imageVector = Icons.Default.AccountTree,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(16.dp)
                            )
                        },
                        onClick = {
                            showPlusMenu = false
                            onOpenGitSheet()
                        }
                    )
                }
            }
        }

        // 2. Borderless Native Model Trigger (single tap opens 6.dp anchored ModelPopoverMenu directly above)
        Row(
            modifier = Modifier
                .weight(1f, fill = false)
                .onGloballyPositioned { coords ->
                    modelSlidePickerState.anchorRect = coords.boundsInRoot()
                }
                .clip(onyxRadius.fieldShape)
                .background(
                    if (modelSlidePickerState.isPresented) {
                        if (colors.isDark) Color.White.copy(alpha = 0.08f) else Color(0x0E0A0A0C)
                    } else {
                        Color.Transparent
                    }
                )
                .clickable {
                    onDismissKeyboard()
                    if (modelSlidePickerState.isPresented) {
                        modelSlidePickerState.dismiss()
                    } else {
                        modelSlidePickerState.open(activeModel, modelCatalog?.models.orEmpty())
                    }
                }
                .padding(horizontal = 7.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp)
        ) {
            Text(
                text = modelTitle,
                fontSize = 13.sp,
                fontWeight = FontWeight.Medium,
                color = colors.textPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false)
            )
            if (modelEffort.isNotBlank()) {
                Text(
                    text = modelEffort,
                    fontSize = 12.sp,
                    color = colors.textMuted,
                    maxLines = 1,
                    softWrap = false
                )
            }
            Icon(
                imageVector = Icons.Default.KeyboardArrowDown,
                contentDescription = "选择模型".loc,
                tint = colors.textMuted,
                modifier = Modifier
                    .size(14.dp)
                    .graphicsLayer { rotationZ = modelChevronRotation }
            )
        }

        Spacer(modifier = Modifier.weight(1f))

        // 3. Persistent Permission Preset Trigger (anchored DropdownMenu)
        if (showPermissionChip) {
        Box {
            Row(
                modifier = Modifier
                    .clip(onyxRadius.fieldShape)
                    .clickable {
                        onDismissKeyboard()
                        showPermissionDropdown = true
                    }
                    .padding(horizontal = 6.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(3.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Shield,
                    contentDescription = "权限模式".loc,
                    tint = permissionTint,
                    modifier = Modifier.size(14.dp)
                )
                Text(
                    text = permissionLabel,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.Medium,
                    color = colors.textSecondary,
                    maxLines = 1,
                    softWrap = false
                )
                Icon(
                    imageVector = Icons.Default.KeyboardArrowDown,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(13.dp)
                )
            }

            OnyxDropdownMenu(
                expanded = showPermissionDropdown,
                onDismissRequest = { showPermissionDropdown = false }
            ) {
                val modes = listOf("strict", "default", "auto", "turbo")
                modes.forEach { mode ->
                    val isSelected = PermissionStateResponse.canonicalMode(effectivePermissionMode) == mode
                    DropdownMenuItem(
                        text = {
                            Text(
                                text = PermissionStateResponse.localizedLabel(mode),
                                fontSize = 13.sp,
                                fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Normal,
                                color = if (mode == "turbo") colors.accentRed else colors.textPrimary
                            )
                        },
                        trailingIcon = if (isSelected) {
                            {
                                Icon(
                                    imageVector = Icons.Default.Check,
                                    contentDescription = null,
                                    tint = colors.textPrimary,
                                    modifier = Modifier.size(15.dp)
                                )
                            }
                        } else null,
                        onClick = {
                            showPermissionDropdown = false
                            onSelectPermissionMode(mode)
                        }
                    )
                }
                if (isPermissionOverridden) {
                    HorizontalDivider(color = colors.border, thickness = 0.5.dp)
                    DropdownMenuItem(
                        text = {
                            Text(
                                text = "跟随全局 (%s)".loc(PermissionStateResponse.compactLabel(globalPermissionMode)),
                                fontSize = 13.sp,
                                color = colors.textSecondary
                            )
                        },
                        onClick = {
                            showPermissionDropdown = false
                            onSelectPermissionMode("inherit")
                        }
                    )
                }
            }
        }
        }

        // 4. Dedicated Voice Dictation Mic Button
        Box(
            modifier = Modifier
                .size(32.dp)
                .clip(CircleShape)
                .background(if (isDictating) colors.accentRed.copy(alpha = 0.14f) else Color.Transparent)
                .clickable {
                    onDismissKeyboard()
                    onToggleDictation()
                },
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = Icons.Default.Mic,
                contentDescription = if (isDictating) "停止语音听写".loc else "语音听写".loc,
                tint = if (isDictating) colors.accentRed else colors.textSecondary,
                modifier = Modifier.size(17.dp)
            )
        }

        Spacer(modifier = Modifier.width(2.dp))

        // 5. Iconic Onyx Circular Voice / Send / Stop Action Button
        actionButton()
    }
}

private fun splitModelLabelAndEffort(fullName: String): Pair<String, String> {
    val trimmed = fullName.trim()
    if (trimmed.isEmpty()) return "Gemini 4 Neon" to ""
    val parenIdx = trimmed.lastIndexOf('(')
    if (parenIdx > 0 && trimmed.endsWith(')')) {
        val base = trimmed.substring(0, parenIdx).trim()
        val inside = trimmed.substring(parenIdx + 1, trimmed.length - 1).trim()
        val normalizedEffort = when (inside.lowercase()) {
            "xhigh", "extra", "extra high", "extra-high" -> "Extra High"
            "high" -> "High"
            "medium", "med" -> "Medium"
            "low" -> "Low"
            else -> ""
        }
        if (normalizedEffort.isNotEmpty() && base.isNotEmpty()) {
            return base to normalizedEffort
        }
    }
    return trimmed to ""
}
