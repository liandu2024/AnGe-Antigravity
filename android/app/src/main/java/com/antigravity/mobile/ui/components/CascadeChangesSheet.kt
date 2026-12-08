package com.antigravity.mobile.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material.icons.outlined.Code
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.FilterList
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.RevertPreviewFile
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.theme.OnyxType
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.viewmodel.ChangesSheetState
import java.util.Locale

private val codeExtensions = setOf(
    "kt", "kts", "java", "swift", "js", "mjs", "cjs", "ts", "tsx", "jsx",
    "go", "py", "rs", "c", "h", "cpp", "cc", "hpp", "cs", "rb", "php",
    "html", "htm", "css", "scss", "less", "json", "yaml", "yml", "toml",
    "xml", "sh", "zsh", "bash", "sql", "gradle"
)

private enum class ChangeFilterKind { ALL, MODIFY, CREATE, DELETE }

/** 「本会话改动」：Onyx v2 单一纯白细框 IDE 文件列表容器，点开查看正向 Diff；内嵌工作区搜代码/搜文件。 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CascadeChangesSheet(
    state: ChangesSheetState,
    cascadeId: String = "",
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    var viewingDiffFile by remember { mutableStateOf<RevertPreviewFile?>(null) }
    var activeSegment by remember { mutableIntStateOf(0) } // 0 = 改动, 1 = 搜代码, 2 = 搜文件
    var filterKind by remember { mutableStateOf(ChangeFilterKind.ALL) }
    var showFilterMenu by remember { mutableStateOf(false) }

    val fileCount = state.data?.files?.size ?: 0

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
                    title = "本会话改动".loc,
                    onDone = onDismiss
                )

                if (cascadeId.isNotBlank()) {
                    val changesLabel = if (fileCount > 0) "${"改动".loc} $fileCount" else "改动".loc
                    OnyxSegmentedControl(
                        labels = listOf(changesLabel, "搜代码".loc, "搜文件".loc),
                        selectedIndex = activeSegment,
                        onSelect = { activeSegment = it },
                        modifier = Modifier
                            .padding(horizontal = 16.dp)
                            .padding(bottom = 12.dp)
                    )
                }

                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f)
                        .navigationBarsPadding()
                        .padding(horizontal = 16.dp)
                        .padding(bottom = 16.dp)
                ) {
                    if (cascadeId.isNotBlank() && activeSegment == 1) {
                        WorkspaceSearchTab(cascadeId = cascadeId, mode = WorkspaceSearchMode.CODE)
                    } else if (cascadeId.isNotBlank() && activeSegment == 2) {
                        WorkspaceSearchTab(cascadeId = cascadeId, mode = WorkspaceSearchMode.FILES)
                    } else {
                        val data = state.data
                        when {
                            state.isLoading -> {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(vertical = 32.dp),
                                    horizontalArrangement = Arrangement.Center,
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    CircularProgressIndicator(
                                        modifier = Modifier.size(18.dp),
                                        strokeWidth = 2.dp,
                                        color = colors.accentIndigo
                                    )
                                    Spacer(Modifier.width(10.dp))
                                    Text("正在汇总代码改动...".loc, fontSize = 13.sp, color = colors.textMuted)
                                }
                            }
                            state.error != null -> {
                                ChangesNotice(state.error, isError = true)
                            }
                            data == null || !data.hasChanges -> {
                                ChangesNotice("本会话没有产生文件改动".loc, isError = false)
                            }
                            else -> {
                                val filteredFiles = remember(data.files, filterKind) {
                                    when (filterKind) {
                                        ChangeFilterKind.ALL -> data.files
                                        ChangeFilterKind.MODIFY -> data.files.filter {
                                            val act = it.actionType.uppercase(Locale.US)
                                            act != "CREATE" && act != "DELETE"
                                        }
                                        ChangeFilterKind.CREATE -> data.files.filter { it.actionType.equals("CREATE", ignoreCase = true) }
                                        ChangeFilterKind.DELETE -> data.files.filter { it.actionType.equals("DELETE", ignoreCase = true) }
                                    }
                                }

                                // 汇总栏：文件数 + 新增/删减行数 + 右侧过滤按钮
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(horizontal = 4.dp)
                                        .padding(bottom = 10.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.SpaceBetween
                                ) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                                    ) {
                                        Text(
                                            text = "${filteredFiles.size} 个文件".loc,
                                            fontSize = 13.sp,
                                            fontWeight = FontWeight.Medium,
                                            style = OnyxType.tabular,
                                            color = colors.textSecondary
                                        )
                                        Text(
                                            text = "+${String.format(Locale.US, "%,d", data.additions)}",
                                            fontSize = 13.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            style = OnyxType.tabular,
                                            color = colors.accentGreen
                                        )
                                        Text(
                                            text = "-${String.format(Locale.US, "%,d", data.deletions)}",
                                            fontSize = 13.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            style = OnyxType.tabular,
                                            color = colors.accentRed
                                        )
                                    }

                                    Box {
                                        OnyxOutlineIconButton(
                                            icon = Icons.Outlined.FilterList,
                                            contentDescription = "筛选改动".loc,
                                            active = filterKind != ChangeFilterKind.ALL,
                                            size = 30.dp,
                                            iconSize = 16.dp,
                                            onClick = { showFilterMenu = true }
                                        )
                                        OnyxDropdownMenu(
                                            expanded = showFilterMenu,
                                            onDismissRequest = { showFilterMenu = false }
                                        ) {
                                            listOf(
                                                ChangeFilterKind.ALL to "全部".loc,
                                                ChangeFilterKind.MODIFY to "修改 (M)".loc,
                                                ChangeFilterKind.CREATE to "新增 (A)".loc,
                                                ChangeFilterKind.DELETE to "删除 (D)".loc
                                            ).forEach { (kind, label) ->
                                                DropdownMenuItem(
                                                    text = {
                                                        Text(
                                                            text = label,
                                                            fontSize = 13.sp,
                                                            fontWeight = if (filterKind == kind) FontWeight.SemiBold else FontWeight.Normal,
                                                            color = colors.textPrimary
                                                        )
                                                    },
                                                    onClick = {
                                                        filterKind = kind
                                                        showFilterMenu = false
                                                    }
                                                )
                                            }
                                        }
                                    }
                                }

                                // 单一纯白 / 深 Onyx 细框 IDE 文件列表容器
                                if (filteredFiles.isEmpty()) {
                                    ChangesNotice("当前筛选条件下无匹配文件".loc, isError = false)
                                } else {
                                    OnyxGroupedCard(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .weight(1f, fill = false)
                                    ) {
                                        LazyColumn(
                                            modifier = Modifier.fillMaxWidth()
                                        ) {
                                            itemsIndexed(
                                                items = filteredFiles,
                                                key = { idx, item -> item.fileUri.ifBlank { "${item.fileName}_$idx" } }
                                            ) { index, file ->
                                                OnyxIdeFileChangeRow(
                                                    file = file,
                                                    onClick = { viewingDiffFile = file }
                                                )
                                                if (index < filteredFiles.lastIndex) {
                                                    OnyxHairlineDivider(startIndent = 44.dp)
                                                }
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    viewingDiffFile?.let { file ->
        DiffViewerDialog(file = file, onDismiss = { viewingDiffFile = null })
    }
}

@Composable
internal fun OnyxIdeFileChangeRow(
    file: RevertPreviewFile,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val ext = file.fileName.substringAfterLast('.', "").lowercase(Locale.US)
    val isCode = ext in codeExtensions
    val dirPath = remember(file.fileUri, file.fileName) {
        compactIdeDirectoryPath(file.fileUri, file.fileName)
    }
    val statusLetter = when (file.actionType.uppercase(Locale.US)) {
        "CREATE" -> "A"
        "DELETE" -> "D"
        else -> "M"
    }

    Row(
        modifier = modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(horizontal = 14.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Icon(
            imageVector = if (isCode) Icons.Outlined.Code else Icons.Outlined.Description,
            contentDescription = null,
            tint = colors.textSecondary,
            modifier = Modifier.size(18.dp)
        )

        Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(2.dp)
        ) {
            Text(
                text = file.fileName,
                fontSize = 14.sp,
                lineHeight = 20.sp,
                fontWeight = FontWeight.Medium,
                color = colors.textPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            if (dirPath.isNotEmpty()) {
                Text(
                    text = dirPath,
                    fontSize = 11.sp,
                    lineHeight = 15.sp,
                    fontFamily = FontFamily.Monospace,
                    color = colors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }

        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(7.dp)
        ) {
            // 极细框单字母 M / A / D 标识
            Box(
                modifier = Modifier
                    .size(20.dp)
                    .clip(onyxRadius.microShape)
                    .background(colors.surfaceVariant)
                    .border(0.6.dp, colors.border, onyxRadius.microShape),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = statusLetter,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.Medium,
                    fontFamily = FontFamily.Monospace,
                    color = colors.textSecondary
                )
            }

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                if (file.additions > 0) {
                    Text(
                        text = "+${file.additions}",
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        style = OnyxType.tabular,
                        color = colors.accentGreen,
                        maxLines = 1,
                        softWrap = false
                    )
                }
                if (file.deletions > 0) {
                    Text(
                        text = "-${file.deletions}",
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        style = OnyxType.tabular,
                        color = colors.accentRed,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }

            Icon(
                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(16.dp)
            )
        }
    }
}

private fun compactIdeDirectoryPath(fileUri: String, fileName: String): String {
    if (fileUri.isBlank()) return ""
    var cleaned = fileUri
        .removePrefix("file://")
        .substringBefore('?')
        .substringBefore('#')
    if (cleaned.endsWith("/$fileName")) {
        cleaned = cleaned.removeSuffix("/$fileName")
    } else if (cleaned == fileName) {
        return ""
    } else {
        cleaned = cleaned.substringBeforeLast('/', "")
    }
    val segments = cleaned.split('/').filter { it.isNotBlank() }
    if (segments.isEmpty()) return ""
    // Strip leading OS user home prefix (/Users/<name>/... or /home/<name>/...)
    val trimmed = when {
        segments.size > 3 && (segments[0] == "Users" || segments[0] == "home") -> segments.drop(3)
        segments.size > 2 && (segments[0] == "Users" || segments[0] == "home") -> segments.drop(2)
        else -> segments
    }
    return when {
        trimmed.size <= 3 -> trimmed.joinToString("/")
        else -> "${trimmed.first()}/.../${trimmed.takeLast(2).joinToString("/")}"
    }
}

@Composable
private fun ChangesNotice(text: String, isError: Boolean) {
    val colors = AntigravityTheme.colors
    OnyxGroupedCard(
        modifier = Modifier.padding(top = 8.dp),
        contentPadding = PaddingValues(14.dp)
    ) {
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
