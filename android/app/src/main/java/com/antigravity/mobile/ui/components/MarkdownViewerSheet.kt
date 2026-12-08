package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.widget.Toast
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.FileDownload
import androidx.compose.material.icons.filled.History
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.outlined.Code
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.FileProvider
import com.antigravity.mobile.data.model.ArtifactSnapshotItem
import com.antigravity.mobile.data.model.MarkdownFileViewerData
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.fetchArtifactSnapshots
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.theme.OnyxType
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File
import java.net.URLDecoder
import java.util.Locale

/**
 * Android Markdown Document & Artifact Viewer Sheet (aligned with iOS QuickLookPreviewSheet).
 * Features:
 * - Top-centered iOS-style drag handle indicator (36x5dp capsule).
 * - Top navigation bar: Top-left Apple native Save button, Center Title, Top-right Apple native Share button.
 * - Sheet container with 16dp rounded top corners.
 * - Markdown preview with interactive proceed bar for planning mode artifacts.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MarkdownViewerSheet(
    data: MarkdownFileViewerData,
    onProceed: () -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
    cascadeId: String = "",
    urlResolver: ((String) -> String)? = null,
    onImageClick: ((String) -> Unit)? = null,
    onLinkClick: ((String, String) -> Unit)? = null
) {
    val context = LocalContext.current
    val clipboardManager = LocalClipboardManager.current
    val coroutineScope = rememberCoroutineScope()
    val haptic = rememberHaptic()
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)

    var snapshots by remember(cascadeId, data.uri) { mutableStateOf<List<ArtifactSnapshotItem>>(emptyList()) }
    var activeSnapshot by remember(cascadeId, data.uri) { mutableStateOf<ArtifactSnapshotItem?>(null) }
    var showSnapshotsDialog by remember { mutableStateOf(false) }
    var showRawSource by remember(cascadeId, data.uri) { mutableStateOf(false) }

    LaunchedEffect(cascadeId, data.uri) {
        if (cascadeId.isNotBlank() && data.uri.isNotBlank()) {
            ApiClient.defaultInstance?.fetchArtifactSnapshots(cascadeId, data.uri)?.onSuccess {
                snapshots = it
            }
        }
    }

    val effectiveContent = activeSnapshot?.content ?: data.content

    val rawTitle = data.title.ifBlank { data.filename }
    val displayTitle = remember(rawTitle) {
        try { URLDecoder.decode(rawTitle, "UTF-8") } catch (_: Exception) { rawTitle }
    }
    val rawFilename = data.filename
    val displayFilename = remember(rawFilename) {
        try { URLDecoder.decode(rawFilename, "UTF-8") } catch (_: Exception) { rawFilename }
    }
    val displaySubtitle = remember(data.uri, displayFilename, displayTitle) {
        val candidate = data.uri.removePrefix("file://").substringBefore('?').substringBefore('#')
        when {
            candidate.isNotBlank() && candidate != displayTitle -> candidate
            displayFilename.isNotBlank() && displayFilename != displayTitle -> displayFilename
            else -> null
        }
    }
    val contentStatsText = remember(effectiveContent) {
        val lines = if (effectiveContent.isEmpty()) 0 else effectiveContent.count { it == '\n' } + 1
        val bytes = effectiveContent.toByteArray(Charsets.UTF_8).size
        val sizeStr = if (bytes >= 1024) {
            String.format(Locale.US, "%.1f KB", bytes / 1024.0)
        } else {
            "$bytes B"
        }
        "${"%d 行".loc(lines)} · $sizeStr"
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
        TallSheetBody(containerColor = colors.surface, onDismiss = onDismiss) {
            SheetGrabHandle(color = colors.textMuted.copy(alpha = 0.30f))

            Column(
                modifier = Modifier.fillMaxSize()
            ) {
                OnyxSheetHeader(
                    title = displayTitle,
                    subtitle = displaySubtitle,
                    subtitleMonospace = true,
                    trailingActions = {
                        OnyxOutlineIconButton(
                            icon = Icons.Outlined.ContentCopy,
                            contentDescription = "复制".loc,
                            onClick = {
                                haptic.light()
                                clipboardManager.setText(AnnotatedString(effectiveContent))
                                Toast.makeText(context, "已复制文档内容".loc, Toast.LENGTH_SHORT).show()
                            }
                        )
                        if (snapshots.size > 1) {
                            OnyxOutlineIconButton(
                                icon = Icons.Default.History,
                                contentDescription = "历史版本快照".loc,
                                active = activeSnapshot != null,
                                onClick = {
                                    haptic.light()
                                    showSnapshotsDialog = true
                                }
                            )
                        }
                        OnyxOutlineIconButton(
                            icon = Icons.Default.Share,
                            contentDescription = "分享Markdown".loc,
                            onClick = {
                                haptic.medium()
                                shareMarkdown(context, displayFilename.ifBlank { "$displayTitle.md" }, effectiveContent)
                            }
                        )
                    },
                    onDone = onDismiss
                )

                // 编辑级元信息与操作工具条
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp)
                        .padding(bottom = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier.weight(1f).padding(end = 8.dp)
                    ) {
                        OnyxMonochromeBadge(text = "Markdown")
                        Text(
                            text = contentStatsText,
                            fontSize = 12.sp,
                            style = OnyxType.tabular,
                            color = colors.textMuted,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        OnyxOutlineActionButton(
                            label = "保存".loc,
                            icon = Icons.Default.FileDownload,
                            compact = true,
                            onClick = {
                                haptic.light()
                                coroutineScope.launch {
                                    saveMarkdownToDownloads(context, displayFilename.ifBlank { "$displayTitle.md" }, effectiveContent)
                                }
                            }
                        )
                        if (!data.canProceed) {
                            OnyxOutlineActionButton(
                                label = if (showRawSource) "预览".loc else "源码".loc,
                                icon = if (showRawSource) Icons.Outlined.Description else Icons.Outlined.Code,
                                compact = true,
                                onClick = {
                                    haptic.light()
                                    showRawSource = !showRawSource
                                }
                            )
                        }
                    }
                }

                OnyxHairlineDivider()

                // Body
                if (data.isLoading) {
                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .fillMaxWidth(),
                        contentAlignment = Alignment.Center
                    ) {
                        CircularProgressIndicator(color = colors.accentIndigo)
                    }
                } else {
                    Column(
                        modifier = Modifier
                            .weight(1f)
                            .fillMaxWidth()
                            .verticalScroll(rememberScrollState())
                            .padding(horizontal = 20.dp, vertical = 14.dp),
                        verticalArrangement = Arrangement.spacedBy(14.dp)
                    ) {
                        if (activeSnapshot != null) {
                            OnyxGroupedCard(
                                containerColor = colors.surfaceVariant,
                                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 8.dp)
                            ) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Text(
                                        text = "正在查看历史快照 v%d".loc((activeSnapshot?.index ?: 0) + 1),
                                        fontSize = 12.sp,
                                        color = colors.accentOrange,
                                        fontWeight = FontWeight.Medium
                                    )
                                    TextButton(
                                        onClick = { activeSnapshot = null },
                                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)
                                    ) {
                                        Text("返回最新版".loc, fontSize = 12.sp, color = colors.textPrimary, fontWeight = FontWeight.Medium)
                                    }
                                }
                            }
                        }

                        if (showRawSource) {
                            SelectionContainer {
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(onyxRadius.cardShape)
                                        .background(colors.codeBlockBg)
                                        .border(0.7.dp, colors.border, onyxRadius.cardShape)
                                        .horizontalScroll(rememberScrollState())
                                        .padding(14.dp)
                                ) {
                                    Text(
                                        text = effectiveContent,
                                        fontSize = 12.sp,
                                        lineHeight = 18.sp,
                                        fontFamily = FontFamily.Monospace,
                                        color = colors.textPrimary
                                    )
                                }
                            }
                        } else {
                            val renderedContent = remember(effectiveContent, displayFilename, data.uri) {
                                formatViewerDocumentContent(effectiveContent, displayFilename.ifBlank { data.uri })
                            }
                            MarkdownContentView(
                                content = renderedContent,
                                urlResolver = urlResolver,
                                onPlanClick = onLinkClick,
                                onImageClick = onImageClick
                            )
                        }

                        if (!data.canProceed) {
                            Spacer(modifier = Modifier.navigationBarsPadding().height(20.dp))
                        }
                    }
                }

                // Bottom Fixed Proceed Bar (Onyx v2: 左微描边查看源码 + 右实黑高对比批准执行)
                if (data.canProceed) {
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
                                .padding(horizontal = 16.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            OnyxOutlineActionButton(
                                label = if (showRawSource) "返回预览".loc else "查看源码".loc,
                                onClick = {
                                    haptic.light()
                                    showRawSource = !showRawSource
                                },
                                modifier = Modifier
                                    .weight(0.85f)
                                    .height(46.dp)
                            )
                            OnyxPrimaryActionButton(
                                label = "批准并继续执行".loc,
                                onClick = onProceed,
                                height = 46.dp,
                                modifier = Modifier.weight(1.45f)
                            )
                        }
                    }
                }
            }
        }
    }

    if (showSnapshotsDialog && snapshots.size > 1) {
        ArtifactSnapshotsDialog(
            snapshots = snapshots,
            onSelectSnapshot = { snap -> activeSnapshot = snap },
            onDismiss = { showSnapshotsDialog = false }
        )
    }
}

private suspend fun saveMarkdownToDownloads(context: Context, filename: String, content: String) {
    withContext(Dispatchers.IO) {
        try {
            val safeName = if (filename.endsWith(".md", ignoreCase = true)) filename else "$filename.md"
            val resolver = context.contentResolver
            val contentValues = ContentValues().apply {
                put(MediaStore.MediaColumns.DISPLAY_NAME, safeName)
                put(MediaStore.MediaColumns.MIME_TYPE, "text/markdown")
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    put(MediaStore.MediaColumns.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS + "/Antigravity")
                    put(MediaStore.MediaColumns.IS_PENDING, 1)
                }
            }
            val collectionUri = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                MediaStore.Downloads.EXTERNAL_CONTENT_URI
            } else {
                MediaStore.Files.getContentUri("external")
            }
            val itemUri = resolver.insert(collectionUri, contentValues)
            if (itemUri != null) {
                resolver.openOutputStream(itemUri)?.use { out ->
                    out.write(content.toByteArray(Charsets.UTF_8))
                }
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    contentValues.clear()
                    contentValues.put(MediaStore.MediaColumns.IS_PENDING, 0)
                    resolver.update(itemUri, contentValues, null, null)
                }
                withContext(Dispatchers.Main) {
                    Toast.makeText(context, "已保存到下载目录".loc, Toast.LENGTH_SHORT).show()
                }
            } else {
                val targetDir = Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS)
                val destFile = File(targetDir, safeName)
                destFile.writeText(content, Charsets.UTF_8)
                withContext(Dispatchers.Main) {
                    Toast.makeText(context, "已保存到下载目录".loc, Toast.LENGTH_SHORT).show()
                }
            }
        } catch (e: Exception) {
            withContext(Dispatchers.Main) {
                Toast.makeText(context, "保存失败: %s".loc(e.localizedMessage ?: e.message.orEmpty()), Toast.LENGTH_SHORT).show()
            }
        }
    }
}

private fun shareMarkdown(context: Context, filename: String, content: String) {
    try {
        val safeName = if (filename.endsWith(".md", ignoreCase = true)) filename else "$filename.md"
        val cacheFile = File(context.cacheDir, safeName)
        cacheFile.writeText(content, Charsets.UTF_8)

        val uri = FileProvider.getUriForFile(
            context,
            "${context.packageName}.fileprovider",
            cacheFile
        )
        val shareIntent = Intent(Intent.ACTION_SEND).apply {
            type = "text/markdown"
            putExtra(Intent.EXTRA_STREAM, uri)
            putExtra(Intent.EXTRA_TEXT, content)
            putExtra(Intent.EXTRA_SUBJECT, safeName)
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        }
        com.antigravity.mobile.ui.util.ShareImageUtils.startShare(context, shareIntent, "分享Markdown文档".loc)
    } catch (e: Exception) {
        Toast.makeText(context, "分享失败: %s".loc(e.message.orEmpty()), Toast.LENGTH_SHORT).show()
    }
}

private val viewerCodeLangByExt = mapOf(
    "go" to "go", "js" to "javascript", "mjs" to "javascript", "cjs" to "javascript",
    "ts" to "typescript", "tsx" to "tsx", "jsx" to "jsx",
    "py" to "python", "swift" to "swift", "kt" to "kotlin", "kts" to "kotlin",
    "java" to "java", "rs" to "rust", "c" to "c", "h" to "c",
    "cpp" to "cpp", "cc" to "cpp", "hpp" to "cpp", "cs" to "csharp",
    "rb" to "ruby", "php" to "php", "css" to "css", "scss" to "scss", "less" to "less",
    "json" to "json", "yaml" to "yaml", "yml" to "yaml", "toml" to "toml",
    "xml" to "xml", "sql" to "sql", "sh" to "bash", "zsh" to "bash", "bash" to "bash",
    "r" to "r", "rprofile" to "r", "renviron" to "r"
)

private fun formatViewerDocumentContent(raw: String, filenameOrUri: String): String {
    val pathOnly = filenameOrUri.substringBefore('#').substringBefore('?')
    val ext = pathOnly.substringAfterLast('.', missingDelimiterValue = "").lowercase()
    val lang = viewerCodeLangByExt[ext] ?: return raw
    var fence = "```"
    while (raw.contains(fence)) fence += "`"
    return "$fence$lang\n$raw\n$fence"
}
