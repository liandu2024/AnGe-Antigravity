package com.antigravity.mobile.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.ui.screen.SwarmScreen
import com.antigravity.mobile.ui.theme.AntigravityTheme

/**
 * Compatibility entry point delegating to full-page [SwarmScreen] (replaces legacy ModalBottomSheet).
 */
@Composable
fun SwarmSheet(
    cascadeId: String,
    apiClient: ApiClient,
    onSelectConversation: (String) -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
    initialTitle: String = ""
) {
    SwarmScreen(
        cascadeId = cascadeId,
        initialTitle = initialTitle,
        apiClient = apiClient,
        onNavigateBack = onDismiss,
        onSelectConversation = { targetId, _ ->
            onDismiss()
            onSelectConversation(targetId)
        },
        modifier = modifier.fillMaxSize()
    )
}

internal fun needsSwarmBoardClamp(text: String): Boolean {
    val trimmed = text.trim()
    if (trimmed.isEmpty()) return false
    if (trimmed.length > 160) return true
    var newlines = 0
    for (ch in trimmed) {
        if (ch == '\n') {
            newlines++
            if (newlines >= 4) return true
        }
    }
    return trimmed.contains("```") || trimmed.contains("~~~")
}

internal fun buildSwarmCollapsedMarkdownPreview(
    markdown: String,
    maxLines: Int = 10,
    maxChars: Int = 520
): String {
    val unified = markdown.replace("\r\n", "\n").replace('\r', '\n')
    val lines = unified.split('\n')
    val picked = ArrayList<String>(minOf(lines.size, maxLines))
    var charTotal = 0
    var openFence: String? = null

    for (rawLine in lines) {
        if (picked.size >= maxLines || charTotal >= maxChars) break
        val trimmed = rawLine.trim()
        if (openFence != null) {
            if (trimmed.startsWith(openFence)) {
                openFence = null
            }
        } else if (trimmed.startsWith("```") || trimmed.startsWith("~~~")) {
            val fc = trimmed[0]
            var count = 0
            while (count < trimmed.length && trimmed[count] == fc) count++
            if (count >= 3) {
                openFence = fc.toString().repeat(count)
            }
        }
        val remaining = maxChars - charTotal
        if (rawLine.length > remaining && picked.isEmpty()) {
            picked.add(rawLine.take(remaining))
            charTotal = maxChars
            break
        }
        picked.add(rawLine)
        charTotal += rawLine.length + 1
    }

    if (openFence != null) {
        picked.add(openFence)
    }
    return picked.joinToString("\n")
}

@Composable
internal fun SwarmMarkdownBody(
    markdown: String,
    collapsed: Boolean = false,
    maxCollapsedHeight: Dp = 112.dp,
    fadeColor: Color = AntigravityTheme.colors.surface,
    scaleMultiplier: Float = 0.88f,
    blockSpacing: Dp = 6.dp,
    modifier: Modifier = Modifier
) {
    val baseBodyScale = LocalMarkdownBodyScale.current
    val baseCodeScale = LocalMarkdownCodeScale.current
    val scaledBody = (baseBodyScale * scaleMultiplier).coerceAtLeast(0.75f)
    val scaledCode = (baseCodeScale * (scaleMultiplier + 0.02f).coerceAtMost(1.0f)).coerceAtLeast(0.75f)

    CompositionLocalProvider(
        LocalMarkdownBodyScale provides scaledBody,
        LocalMarkdownCodeScale provides scaledCode
    ) {
        if (collapsed) {
            val preview = remember(markdown) { buildSwarmCollapsedMarkdownPreview(markdown) }
            Layout(
                modifier = modifier
                    .fillMaxWidth()
                    .clipToBounds(),
                content = {
                    MarkdownContentView(
                        content = preview,
                        selectable = false,
                        blockSpacing = blockSpacing
                    )
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(28.dp)
                            .background(
                                Brush.verticalGradient(
                                    colors = listOf(fadeColor.copy(alpha = 0f), fadeColor)
                                )
                            )
                    )
                }
            ) { measurables, constraints ->
                val contentMeasurable = measurables[0]
                val fadeMeasurable = measurables[1]
                val contentPlaceable = contentMeasurable.measure(
                    constraints.copy(minHeight = 0, maxHeight = Constraints.Infinity)
                )
                val maxHeightPx = maxCollapsedHeight.roundToPx()
                val overflows = contentPlaceable.height > maxHeightPx + 1
                val layoutHeight = if (overflows) maxHeightPx else contentPlaceable.height
                val fadePlaceable = if (overflows) {
                    val fadeH = minOf(28.dp.roundToPx(), layoutHeight)
                    fadeMeasurable.measure(Constraints.fixed(contentPlaceable.width, fadeH))
                } else {
                    null
                }
                layout(contentPlaceable.width, layoutHeight) {
                    contentPlaceable.placeRelative(0, 0)
                    fadePlaceable?.placeRelative(0, layoutHeight - fadePlaceable.height)
                }
            }
        } else {
            MarkdownContentView(
                content = markdown,
                selectable = false,
                blockSpacing = blockSpacing,
                modifier = modifier.fillMaxWidth()
            )
        }
    }
}
