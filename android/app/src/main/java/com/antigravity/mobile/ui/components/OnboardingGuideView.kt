package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import android.content.Intent
import android.net.Uri
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowForwardIos
import androidx.compose.material.icons.filled.*
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.PhotoCamera
import androidx.compose.material.icons.outlined.QrCode2
import androidx.compose.material.icons.outlined.VerifiedUser
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.R
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.LocalOnyxRadius
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * 1:1 Kotlin port of iOS OnboardingGuideView.swift.
 * First-launch onboarding view guiding user to download Mac gateway, run mgy, and scan QR code.
 */
@Composable
fun OnboardingGuideView(
    onScanTapped: () -> Unit,
    onManualInputTapped: () -> Unit,
    onEasterEggTap: (() -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val context = LocalContext.current
    val colors = AntigravityTheme.colors
    val onyxRadius = LocalOnyxRadius.current
    val haptic = rememberHaptic()
    val clipboardManager = LocalClipboardManager.current
    val coroutineScope = rememberCoroutineScope()

    val agentInstallPrompt = "请读取 https://github.com/liandu2024/AnGe-Antigravity#readme，在这台电脑上安装并配置 AnGe-Gravity (agy) 为后台常驻服务，然后生成配对二维码或链接让我连接手机。".loc
    val useChinaMirror = java.util.Locale.getDefault().country.equals("CN", ignoreCase = true)
    val scriptBaseUrl = if (useChinaMirror) {
        "https://ghfast.top/https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts"
    } else {
        "https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts"
    }
    val unixInstallCommand = "curl -fsSL $scriptBaseUrl/install.sh | bash"
    val winInstallCommand = "irm $scriptBaseUrl/install.ps1 | iex"
    val runCommand = "mgy"

    var isAgentCopied by remember { mutableStateOf(false) }
    var isUnixCopied by remember { mutableStateOf(false) }
    var isWinCopied by remember { mutableStateOf(false) }
    var showManualCommands by remember { mutableStateOf(false) }

    val copyCommand: (String, String) -> Unit = { command, target ->
        clipboardManager.setText(AnnotatedString(command))
        haptic.success()
        when (target) {
            "agent" -> isAgentCopied = true
            "unix" -> isUnixCopied = true
            "win" -> isWinCopied = true
        }
        coroutineScope.launch {
            delay(2000L)
            when (target) {
                "agent" -> isAgentCopied = false
                "unix" -> isUnixCopied = false
                "win" -> isWinCopied = false
            }
        }
    }

    BoxWithConstraints(
        modifier = modifier.fillMaxSize()
    ) {
        val minHeight = maxHeight
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .heightIn(min = minHeight)
                .padding(horizontal = 20.dp, vertical = 14.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(12.dp, Alignment.CenterVertically)
        ) {
            // App Logo & Welcome Header
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
            val logoShape = onyxRadius.proportionalShape(60.dp, 0.24f)
            Image(
                painter = painterResource(id = R.drawable.app_logo),
                contentDescription = "AnGe-Gravity Logo",
                modifier = Modifier
                    .size(60.dp)
                    .clip(logoShape)
                    .border(1.dp, colors.textPrimary.copy(alpha = 0.08f), logoShape)
                    .shadow(8.dp, logoShape, ambientColor = Color.Black.copy(alpha = 0.12f))
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null,
                        enabled = onEasterEggTap != null,
                        onClick = { onEasterEggTap?.invoke() }
                    )
            )

            Text(
                text = "欢迎使用 AnGe-Gravity".loc,
                fontSize = 20.sp,
                lineHeight = 28.sp,
                fontWeight = FontWeight.Bold,
                color = colors.textPrimary,
                textAlign = TextAlign.Center
            )

            Text(
                text = "本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令".loc,
                fontSize = 13.sp,
                color = colors.textSecondary,
                textAlign = TextAlign.Center,
                lineHeight = 17.sp,
                modifier = Modifier.padding(horizontal = 12.dp)
            )
        }

        // Step 1: Download & Run Gateway
        Card(
            modifier = Modifier.fillMaxWidth(),
            shape = onyxRadius.cardShape,
            colors = CardDefaults.cardColors(containerColor = colors.surface),
            border = androidx.compose.foundation.BorderStroke(0.6.dp, colors.border.copy(alpha = 0.5f))
        ) {
            Column(
                modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(24.dp)
                            .clip(CircleShape)
                            .background(colors.accentBlue.copy(alpha = 0.15f)),
                        contentAlignment = Alignment.Center
                    ) {
                        Text(
                            text = "1",
                            fontSize = 13.sp,
                            fontWeight = FontWeight.Bold,
                            color = colors.accentBlue
                        )
                    }
                    Text(
                        text = "在电脑上启动网关服务".loc,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textPrimary
                    )
                }

                Text(
                    text = "手机端需配合运行在 Mac、Linux 或 Windows 电脑上的本地网关协同工作，嗅探后台 Google Antigravity 实例打通直连。".loc,
                    fontSize = 12.sp,
                    color = colors.textSecondary,
                    lineHeight = 16.sp
                )

                // Primary: One-click AI Agent setup prompt + collapsible manual terminal fallback
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(onyxRadius.fieldShape)
                        .background(colors.surfaceVariant.copy(alpha = 0.45f))
                        .border(0.6.dp, colors.border.copy(alpha = 0.6f), onyxRadius.fieldShape)
                        .padding(horizontal = 9.dp, vertical = 8.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    // AI Agent one-click prompt block (recommended, cross-platform)
                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 24.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(5.dp),
                                modifier = Modifier.weight(1f, fill = false)
                            ) {
                                Icon(
                                    imageVector = Icons.Default.AutoAwesome,
                                    contentDescription = null,
                                    tint = colors.accentIndigo,
                                    modifier = Modifier.size(13.dp)
                                )
                                Text(
                                    text = "发给电脑上的 AI Agent".loc,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textPrimary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false)
                                )
                                Box(
                                    modifier = Modifier
                                        .clip(onyxRadius.microShape)
                                        .background(colors.accentIndigo.copy(alpha = 0.14f))
                                        .padding(horizontal = 5.dp, vertical = 1.dp)
                                ) {
                                    Text(
                                        text = "推荐".loc,
                                        fontSize = 11.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = colors.accentIndigo,
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }

                            Spacer(modifier = Modifier.width(6.dp))

                            Box(
                                modifier = Modifier
                                    .defaultMinSize(minWidth = 66.dp)
                                    .heightIn(min = 22.dp)
                                    .clip(onyxRadius.fieldShape)
                                    .background(
                                        if (isAgentCopied) colors.accentGreen.copy(alpha = 0.15f)
                                        else colors.accentBlue.copy(alpha = 0.12f)
                                    )
                                    .clickable(onClick = { copyCommand(agentInstallPrompt, "agent") })
                                    .padding(horizontal = 7.dp, vertical = 2.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(3.5.dp)
                                ) {
                                    Icon(
                                        imageVector = if (isAgentCopied) Icons.Default.Check else Icons.Default.ContentCopy,
                                        contentDescription = null,
                                        tint = if (isAgentCopied) colors.accentGreen else colors.accentBlue,
                                        modifier = Modifier.size(11.dp)
                                    )
                                    Text(
                                        text = if (isAgentCopied) "已复制".loc else "一键复制".loc,
                                        fontSize = 11.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = if (isAgentCopied) colors.accentGreen else colors.accentBlue,
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }
                        }

                        // Multi-line readable prompt card
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(onyxRadius.fieldShape)
                                .background(colors.surface)
                                .border(0.8.dp, colors.accentIndigo.copy(alpha = 0.24f), onyxRadius.fieldShape)
                                .clickable(onClick = { copyCommand(agentInstallPrompt, "agent") })
                                .padding(horizontal = 9.dp, vertical = 7.dp)
                        ) {
                            Text(
                                text = agentInstallPrompt,
                                fontSize = 12.sp,
                                color = colors.textPrimary,
                                lineHeight = 16.sp
                            )
                        }

                        Text(
                            text = "支持 macOS / Windows / Linux · 自动安装并后台常驻".loc,
                            fontSize = 11.sp,
                            color = colors.textMuted,
                            lineHeight = 14.sp,
                            modifier = Modifier.padding(horizontal = 2.dp)
                        )
                    }

                    HorizontalDivider(
                        thickness = 0.5.dp,
                        color = colors.border.copy(alpha = 0.5f)
                    )

                    // Collapsible manual terminal commands toggle
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(onyxRadius.fieldShape)
                            .clickable {
                                haptic.light()
                                showManualCommands = !showManualCommands
                            }
                            .padding(horizontal = 2.dp, vertical = 2.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Terminal,
                                contentDescription = null,
                                tint = colors.textMuted,
                                modifier = Modifier.size(12.dp)
                            )
                            Text(
                                text = "手动终端安装命令".loc,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.textSecondary
                            )
                        }
                        Icon(
                            imageVector = if (showManualCommands) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                    }

                    AnimatedVisibility(visible = showManualCommands) {
                        Column(
                            modifier = Modifier.fillMaxWidth(),
                            verticalArrangement = Arrangement.spacedBy(7.dp)
                        ) {
                            // macOS / Linux
                            Column(
                                modifier = Modifier.fillMaxWidth(),
                                verticalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .heightIn(min = 22.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.SpaceBetween
                                ) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.5.dp),
                                        modifier = Modifier.weight(1f, fill = false)
                                    ) {
                                        Icon(
                                            painter = painterResource(id = R.drawable.ic_apple_logo),
                                            contentDescription = null,
                                            tint = colors.textSecondary,
                                            modifier = Modifier.size(12.dp)
                                        )
                                        Text(
                                            text = "macOS",
                                            fontSize = 12.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = colors.textPrimary,
                                            maxLines = 1
                                        )
                                        Text(
                                            text = "/",
                                            fontSize = 12.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = colors.textSecondary,
                                            maxLines = 1
                                        )
                                        Icon(
                                            painter = painterResource(id = R.drawable.ic_linux_logo),
                                            contentDescription = null,
                                            tint = colors.textSecondary,
                                            modifier = Modifier.size(12.dp)
                                        )
                                        Text(
                                            text = "Linux",
                                            fontSize = 12.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = colors.textPrimary,
                                            maxLines = 1
                                        )
                                    }

                                    Spacer(modifier = Modifier.width(6.dp))

                                    Box(
                                        modifier = Modifier
                                            .defaultMinSize(minWidth = 66.dp)
                                            .heightIn(min = 22.dp)
                                            .clip(onyxRadius.fieldShape)
                                            .background(
                                                if (isUnixCopied) colors.accentGreen.copy(alpha = 0.15f)
                                                else colors.accentBlue.copy(alpha = 0.12f)
                                            )
                                            .clickable(onClick = { copyCommand(unixInstallCommand, "unix") })
                                            .padding(horizontal = 7.dp, vertical = 2.dp),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(3.5.dp)
                                        ) {
                                            Icon(
                                                imageVector = if (isUnixCopied) Icons.Default.Check else Icons.Default.ContentCopy,
                                                contentDescription = null,
                                                tint = if (isUnixCopied) colors.accentGreen else colors.accentBlue,
                                                modifier = Modifier.size(11.dp)
                                            )
                                            Text(
                                                text = if (isUnixCopied) "已复制".loc else "一键复制".loc,
                                                fontSize = 11.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                color = if (isUnixCopied) colors.accentGreen else colors.accentBlue,
                                                maxLines = 1,
                                                softWrap = false
                                            )
                                        }
                                    }
                                }

                                // Horizontal scrollable single-line code block for macOS / Linux
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(onyxRadius.fieldShape)
                                        .background(colors.surface)
                                        .border(0.6.dp, colors.border.copy(alpha = 0.5f), onyxRadius.fieldShape)
                                        .clickable(onClick = { copyCommand(unixInstallCommand, "unix") })
                                        .padding(horizontal = 8.dp, vertical = 4.5.dp)
                                ) {
                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .horizontalScroll(rememberScrollState()),
                                        verticalAlignment = Alignment.CenterVertically
                                    ) {
                                        Text(
                                            text = unixInstallCommand,
                                            fontSize = 11.sp,
                                            fontFamily = FontFamily.Monospace,
                                            color = colors.textPrimary,
                                            maxLines = 1,
                                            softWrap = false
                                        )
                                    }
                                }
                            }

                            // Windows (PowerShell)
                            Column(
                                modifier = Modifier.fillMaxWidth(),
                                verticalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .heightIn(min = 22.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.SpaceBetween
                                ) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(5.dp),
                                        modifier = Modifier.weight(1f, fill = false)
                                    ) {
                                        Icon(
                                            painter = painterResource(id = R.drawable.ic_windows_logo),
                                            contentDescription = null,
                                            tint = colors.textSecondary,
                                            modifier = Modifier.size(12.dp)
                                        )
                                        Text(
                                            text = "Windows (PowerShell)",
                                            fontSize = 12.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = colors.textPrimary,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }

                                    Spacer(modifier = Modifier.width(6.dp))

                                    Box(
                                        modifier = Modifier
                                            .defaultMinSize(minWidth = 66.dp)
                                            .heightIn(min = 22.dp)
                                            .clip(onyxRadius.fieldShape)
                                            .background(
                                                if (isWinCopied) colors.accentGreen.copy(alpha = 0.15f)
                                                else colors.accentBlue.copy(alpha = 0.12f)
                                            )
                                            .clickable(onClick = { copyCommand(winInstallCommand, "win") })
                                            .padding(horizontal = 7.dp, vertical = 2.dp),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(3.5.dp)
                                        ) {
                                            Icon(
                                                imageVector = if (isWinCopied) Icons.Default.Check else Icons.Default.ContentCopy,
                                                contentDescription = null,
                                                tint = if (isWinCopied) colors.accentGreen else colors.accentBlue,
                                                modifier = Modifier.size(11.dp)
                                            )
                                            Text(
                                                text = if (isWinCopied) "已复制".loc else "一键复制".loc,
                                                fontSize = 11.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                color = if (isWinCopied) colors.accentGreen else colors.accentBlue,
                                                maxLines = 1,
                                                softWrap = false
                                            )
                                        }
                                    }
                                }

                                // Horizontal scrollable single-line code block for Windows
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(onyxRadius.fieldShape)
                                        .background(colors.surface)
                                        .border(0.6.dp, colors.border.copy(alpha = 0.5f), onyxRadius.fieldShape)
                                        .clickable(onClick = { copyCommand(winInstallCommand, "win") })
                                        .padding(horizontal = 8.dp, vertical = 4.5.dp)
                                ) {
                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .horizontalScroll(rememberScrollState()),
                                        verticalAlignment = Alignment.CenterVertically
                                    ) {
                                        Text(
                                            text = winInstallCommand,
                                            fontSize = 11.sp,
                                            fontFamily = FontFamily.Monospace,
                                            color = colors.textPrimary,
                                            maxLines = 1,
                                            softWrap = false
                                        )
                                    }
                                }
                            }

                            // Clean mgy prompt without redundant copy button
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(horizontal = 2.dp, vertical = 0.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                            ) {
                                Text(
                                    text = "若已安装网关，直接在终端执行".loc,
                                    fontSize = 12.sp,
                                    color = colors.textMuted,
                                    modifier = Modifier.weight(1f, fill = false)
                                )
                                Box(
                                    modifier = Modifier
                                        .clip(onyxRadius.microShape)
                                        .background(colors.surface)
                                        .border(0.5.dp, colors.border.copy(alpha = 0.6f), onyxRadius.microShape)
                                        .padding(horizontal = 5.dp, vertical = 1.dp)
                                ) {
                                    Text(
                                        text = runCommand,
                                        fontSize = 12.sp,
                                        fontFamily = FontFamily.Monospace,
                                        fontWeight = FontWeight.Bold,
                                        color = colors.accentIndigo,
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }
                        }
                    }
                }

                // GitHub guide button
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(onyxRadius.fieldShape)
                        .background(colors.accentBlue.copy(alpha = 0.08f))
                        .clickable {
                            haptic.light()
                            val intent = Intent(
                                Intent.ACTION_VIEW,
                                Uri.parse("https://github.com/liandu2024/AnGe-Antigravity#readme")
                            )
                            context.startActivity(intent)
                        }
                        .padding(horizontal = 12.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Icon(
                        imageVector = Icons.Default.ArrowCircleDown,
                        contentDescription = null,
                        tint = colors.accentBlue,
                        modifier = Modifier.size(14.dp)
                    )
                    Spacer(modifier = Modifier.width(6.dp))
                    Text(
                        text = "查看 GitHub 部署指南与下载".loc,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.accentBlue,
                        modifier = Modifier.weight(1f).padding(end = 6.dp)
                    )
                    Icon(
                        painter = painterResource(id = R.drawable.ic_arrow_up_right),
                        contentDescription = null,
                        tint = colors.accentBlue.copy(alpha = 0.7f),
                        modifier = Modifier.size(11.dp)
                    )
                }
            }
        }

        // Step 2: 核心扫码卡片（Onyx v2 居中 QR 框 + 实黑主按钮，彻底去紫蓝渐变与白底白字）
        OnyxGroupedCard(contentPadding = PaddingValues(18.dp)) {
            Column(
                modifier = Modifier.fillMaxWidth(),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(56.dp)
                        .clip(onyxRadius.fieldShape)
                        .background(colors.surfaceVariant)
                        .border(0.7.dp, colors.border, onyxRadius.fieldShape),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Outlined.QrCode2,
                        contentDescription = null,
                        tint = colors.textPrimary,
                        modifier = Modifier.size(28.dp)
                    )
                }

                Text(
                    text = "扫描桌面端配对二维码".loc,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.textPrimary,
                    textAlign = TextAlign.Center
                )

                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp, Alignment.CenterHorizontally),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Text(
                        text = "在电脑终端运行".loc,
                        fontSize = 12.sp,
                        color = colors.textMuted
                    )
                    OnyxMonochromeBadge(text = "mgy", monospace = true)
                    Text(
                        text = "获取临时一次性配对码".loc,
                        fontSize = 12.sp,
                        color = colors.textMuted,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }

                OnyxPrimaryActionButton(
                    label = "打开相机扫码".loc,
                    icon = Icons.Outlined.PhotoCamera,
                    height = 46.dp,
                    onClick = {
                        haptic.medium()
                        onScanTapped()
                    },
                    modifier = Modifier.fillMaxWidth()
                )
            }
        }

        // Secondary Action: Manual Input / Paste Link
        OnyxOutlineActionButton(
            label = "粘贴配对链接或手动输入".loc,
            icon = Icons.Default.Link,
            onClick = {
                haptic.light()
                onManualInputTapped()
            },
            modifier = Modifier
                .fillMaxWidth()
                .height(44.dp)
        )

        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 6.dp, vertical = 2.dp),
            verticalAlignment = Alignment.Top,
            horizontalArrangement = Arrangement.spacedBy(6.dp, Alignment.CenterHorizontally)
        ) {
            Icon(
                imageVector = Icons.Outlined.Lock,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier
                    .padding(top = 1.dp)
                    .size(13.dp)
            )
            Text(
                text = "设备密钥仅存储于本机安全存储区，可随时在设置中一键解绑。".loc,
                color = colors.textMuted,
                fontSize = 11.sp,
                lineHeight = 15.sp
            )
        }
    }
}
}
