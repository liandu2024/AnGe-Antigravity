package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowBack
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.Undo
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.model.RevertPreviewFile
import com.antigravity.mobile.data.model.RevertPreviewResponse
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ConfirmUndoBottomSheet(
    message: GatewayMessageItem?,
    preview: RevertPreviewResponse?,
    isLoadingPreview: Boolean,
    isReverting: Boolean,
    errorMessage: String? = null,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    var viewingDiffFile by remember { mutableStateOf<RevertPreviewFile?>(null) }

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
                    title = "撤回确认".loc,
                    onDone = onDismiss
                )

                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f)
                        .navigationBarsPadding()
                        .padding(horizontal = 16.dp)
                        .padding(top = 6.dp, bottom = 20.dp)
                ) {

            // Warning / Explanation Banner
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(onyxRadius.cardShape)
                    .background(colors.accentOrange.copy(alpha = 0.12f))
                    .padding(14.dp)
            ) {
                Text(
                    text = "撤回将删除此消息及后续的所有对话历史与代码修改。该句话将被放回输入框，方便您重新编辑。".loc,
                    fontSize = 13.sp,
                    color = colors.textSecondary,
                    lineHeight = 18.sp
                )
            }

            Spacer(modifier = Modifier.height(14.dp))

            // Message text preview
            if (message != null) {
                val text = message.effectiveText
                Text(
                    text = "撤回的内容：".loc,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.textMuted,
                    modifier = Modifier.padding(bottom = 6.dp)
                )
                OnyxGroupedCard(contentPadding = PaddingValues(14.dp)) {
                    Text(
                        text = if (text.isBlank()) "（图片附件消息）".loc else text,
                        fontSize = 14.sp,
                        color = colors.textPrimary,
                        maxLines = 4,
                        overflow = TextOverflow.Ellipsis
                    )
                }

                Spacer(modifier = Modifier.height(14.dp))
            }

            // Code changes section
            if (isLoadingPreview) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 16.dp),
                    horizontalArrangement = Arrangement.Center,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    CircularProgressIndicator(
                        modifier = Modifier.size(18.dp),
                        strokeWidth = 2.dp,
                        color = colors.accentIndigo
                    )
                    Spacer(modifier = Modifier.width(10.dp))
                    Text(
                        text = "正在计算代码变更差异...".loc,
                        fontSize = 13.sp,
                        color = colors.textMuted
                    )
                }
            } else if (preview != null) {
                if (preview.hasCodeChanges) {
                    OnyxSectionHeader(
                        title = "代码回退变更 (%d 个文件)".loc(preview.files.size),
                        modifier = Modifier.padding(bottom = 8.dp)
                    )

                    OnyxGroupedCard(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(max = 240.dp)
                    ) {
                        LazyColumn(
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            itemsIndexed(preview.files) { idx, file ->
                                OnyxIdeFileChangeRow(
                                    file = file,
                                    onClick = { viewingDiffFile = file }
                                )
                                if (idx < preview.files.lastIndex) {
                                    OnyxHairlineDivider(startIndent = 44.dp)
                                }
                            }
                        }
                    }
                } else {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(onyxRadius.fieldShape)
                            .background(colors.surfaceVariant)
                            .padding(12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.CheckCircle,
                            contentDescription = "No changes",
                            tint = Color(0xFF4CAF50),
                            modifier = Modifier.size(18.dp)
                        )
                        Text(
                            text = "无工作区代码变更（仅回退会话与指令记录）".loc,
                            fontSize = 13.sp,
                            color = colors.textSecondary
                        )
                    }
                }
            }

            if (!errorMessage.isNullOrBlank()) {
                Spacer(modifier = Modifier.height(14.dp))
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(onyxRadius.fieldShape)
                        .background(Color(0xFFE53935).copy(alpha = 0.12f))
                        .padding(horizontal = 12.dp, vertical = 9.dp)
                ) {
                    Text(
                        text = errorMessage,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Medium,
                        color = Color(0xFFE53935),
                        lineHeight = 17.sp
                    )
                }
            }

            Spacer(modifier = Modifier.height(20.dp))

            // Action Buttons: Cancel and Confirm Undo
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                OnyxOutlineActionButton(
                    label = "取消".loc,
                    enabled = !isReverting,
                    onClick = onDismiss,
                    modifier = Modifier
                        .weight(1f)
                        .height(46.dp)
                )

                Button(
                    onClick = onConfirm,
                    enabled = !isReverting,
                    modifier = Modifier
                        .weight(1f)
                        .height(46.dp),
                    shape = onyxRadius.fieldShape,
                    colors = onyxDangerButtonColors()
                ) {
                    if (isReverting) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            strokeWidth = 2.dp,
                            color = Color.White
                        )
                        Spacer(modifier = Modifier.width(8.dp))
                        Text(text = "正在撤回...".loc, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
                    } else {
                        Text(text = "确认撤回".loc, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
                    }
                }
            }
        }
    }
}
}

    // Line-level diff dialog
    viewingDiffFile?.let { file ->
        DiffViewerDialog(
            file = file,
            onDismiss = { viewingDiffFile = null }
        )
    }
}

@Composable
internal fun FileChangeItem(
    file: RevertPreviewFile,
    onViewDiff: () -> Unit,
    modifier: Modifier = Modifier
) {
    OnyxGroupedCard(modifier = modifier) {
        OnyxIdeFileChangeRow(
            file = file,
            onClick = onViewDiff
        )
    }
}

@Composable
private fun ActionMiniBadge(
    actionType: String,
    modifier: Modifier = Modifier
) {
    val onyxRadius = LocalOnyxRadius.current
    val (bgColor, textColor, label) = when (actionType.uppercase()) {
        "CREATE" -> Triple(Color(0x264CAF50), Color(0xFF4CAF50), "新增".loc)
        "DELETE" -> Triple(Color(0x26F44336), Color(0xFFF44336), "删除".loc)
        else -> Triple(Color(0x262196F3), Color(0xFF2196F3), "修改".loc)
    }

    Box(
        modifier = modifier
            .clip(onyxRadius.miniShape)
            .background(bgColor)
            .padding(horizontal = 4.dp, vertical = 1.dp)
    ) {
        Text(
            text = label,
            fontSize = 11.sp,
            fontWeight = FontWeight.Bold,
            color = textColor
        )
    }
}
