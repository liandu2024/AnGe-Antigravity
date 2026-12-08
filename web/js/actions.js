// --- Send Message & Actions ---

let isSendingMessage = false;
let postSendStopGuardUntil = 0;
let postSendStopGuardTimer = null;

function isPostSendStopGuarded() {
  return isSendingMessage || Date.now() < postSendStopGuardUntil;
}

function armPostSendStopGuard(durationMs = 650) {
  postSendStopGuardUntil = Date.now() + durationMs;
  if (postSendStopGuardTimer) clearTimeout(postSendStopGuardTimer);
  postSendStopGuardTimer = setTimeout(() => {
    postSendStopGuardTimer = null;
    if (Date.now() >= postSendStopGuardUntil) {
      postSendStopGuardUntil = 0;
    }
    if (typeof updateChatControls === "function") {
      updateChatControls(isCascadeRunning(activeCascadeId), null, false);
    }
  }, durationMs + 25);
}

function clearPostSendStopGuard() {
  postSendStopGuardUntil = 0;
  if (postSendStopGuardTimer) {
    clearTimeout(postSendStopGuardTimer);
    postSendStopGuardTimer = null;
  }
  if (typeof updateChatControls === "function") {
    updateChatControls(isCascadeRunning(activeCascadeId), null, false);
  }
}

async function sendMessage(options = null) {
  if ((!activeCascadeId && !activeDraftSession) || isSendingMessage) return;

  const opts = (options && typeof options === "object" && !(options instanceof Event)) ? options : null;
  const preserveDraft = Boolean(opts?.preserveDraft);
  const inputEl = document.getElementById("chat-input");
  const text = opts && typeof opts.overrideText === "string"
    ? opts.overrideText.trim()
    : (inputEl ? inputEl.value.trim() : "");

  if (!preserveDraft && typeof pendingAttachments !== "undefined" && pendingAttachments.some(a => a.uploading)) {
    if (typeof showToast === "function") showToast(typeof t === "function" ? t("附件正在上传，请稍候…") : "附件正在上传，请稍候…");
    return;
  }

  // Antigravity 2.33.0: /btw side-question slash command in main composer (forwards images, attachments & @contextItems)
  if (!preserveDraft && activeCascadeId && (text === "/btw" || /^\/btw\s+/i.test(text))) {
    const q = text.replace(/^\/btw\s*/i, "").trim();
    const imagesToSend = [...pendingImages];
    const attachmentsToSend = typeof pendingAttachments !== "undefined" ? [...pendingAttachments] : [];
    const ctxItems = window.Phase3?.consumeContextItems?.() || [];
    const hasExtras = imagesToSend.length > 0 || attachmentsToSend.length > 0 || ctxItems.length > 0;
    if (!q && !hasExtras) {
      window.Phase3?.closeExpandedComposer?.();
      inputEl.value = "";
      inputEl.style.height = "auto";
      clearTimeout(draftDebounceTimer);
      DraftManager.clear(activeCascadeId);
      updateChatControls(isCascadeRunning(activeCascadeId), null, false);
      window.V233?.openBtwModal?.({ parentCascadeId: activeCascadeId });
      return;
    }
    const mediaPayload = imagesToSend.map(img => ({
      inlineData: img.base64Data,
      mimeType: img.mimeType || "image/jpeg"
    }));
    const attachmentPayload = attachmentsToSend.map(a => ({ id: a.id }));
    window.Phase3?.closeExpandedComposer?.();
    pendingImages = [];
    if (typeof pendingAttachments !== "undefined") pendingAttachments = [];
    renderImagePreviews();
    inputEl.value = "";
    inputEl.style.height = "auto";
    clearTimeout(draftDebounceTimer);
    DraftManager.clear(activeCascadeId);
    updateChatControls(isCascadeRunning(activeCascadeId), null, false);
    const ok = await window.V233?.startBtwAndOpen?.({
      parentCascadeId: activeCascadeId,
      question: q,
      media: mediaPayload,
      attachments: attachmentPayload,
      contextItems: ctxItems,
    });
    if (!ok) {
      inputEl.value = text;
      pendingImages = imagesToSend;
      if (typeof pendingAttachments !== "undefined") pendingAttachments = attachmentsToSend;
      renderImagePreviews();
      if (ctxItems.length > 0 && window.Phase3?.restoreContextItems) {
        window.Phase3.restoreContextItems(ctxItems);
      }
      updateChatControls(isCascadeRunning(activeCascadeId), null, false);
    }
    return;
  }

  const hasImages = !preserveDraft && pendingImages.length > 0;
  const hasAttachments = !preserveDraft && typeof pendingAttachments !== "undefined" && pendingAttachments.some(a => !a.uploading);
  const slashSelected = Array.isArray(opts?.overrideSlashes)
    ? [...opts.overrideSlashes]
    : (typeof getSelectedSlashCommands === "function" ? [...getSelectedSlashCommands()] : []);
  const hasSlash = slashSelected.length > 0;
  const hasContextItems = !preserveDraft && !!(window.Phase3?.contextItems?.length);
  if (!text && !hasImages && !hasAttachments && !hasSlash && !hasContextItems) return;

  if (!preserveDraft) {
    window.Phase3?.closeExpandedComposer?.();
  }

  if (!activeCascadeId && activeDraftSession) {
    isSendingMessage = true;
    armPostSendStopGuard(650);
    const sessionToCreate = activeDraftSession;
    activeDraftSession = null;

    const imagesToSend = [...pendingImages];
    pendingImages = [];
    const attachmentsToSend = typeof pendingAttachments !== "undefined" ? [...pendingAttachments] : [];
    if (typeof pendingAttachments !== "undefined") pendingAttachments = [];
    renderImagePreviews();

    const sentSlashes = [...slashSelected];
    const ctxItems = window.Phase3?.consumeContextItems?.() || [];
    const draftPermMode = window.Phase3?.localDraftPermissionMode || null;
    const needsSeparateMessage = imagesToSend.length > 0 || attachmentsToSend.length > 0 || sentSlashes.length > 0 || ctxItems.length > 0 || Boolean(draftPermMode);
    const effectiveText = text || (attachmentsToSend.length > 0 && !imagesToSend.length ? (typeof t === "function" ? t("请查收附件") : "请查收附件") : "");
    const items = needsSeparateMessage ? buildSendItems(effectiveText, sentSlashes) : null;
    if (sentSlashes.length > 0) {
      clearSelectedSlash();
    }

    inputEl.value = "";
    clearTimeout(draftDebounceTimer);
    inputEl.style.height = "auto";

    const streamEl = document.getElementById("messages-stream");
    if (streamEl) {
      streamEl.innerHTML = `
        <div class="loading-state">
          <div class="ios-spinner"></div>
          <p>${typeof t === "function" ? t("正在创建会话并启动 Agent...") : "正在创建会话并启动 Agent..."}</p>
        </div>
      `;
    }

    try {
      const isPure = sessionToCreate.isPure;
      const res = await fetch("/gateway/cascade/new", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          workspaceUri: isPure ? "" : sessionToCreate.uri,
          projectId: isPure ? "outside-of-project" : (sessionToCreate.rawId || undefined),
          prompt: needsSeparateMessage ? "" : text,
          model: activeModel || undefined
        })
      });

      const data = await res.json().catch(() => ({}));
      if (!res.ok || data.status === "error" || !data.cascadeId) {
        throw new Error(data.error || ((typeof t === "function" ? t("创建会话失败") : "创建会话失败") + (!res.ok ? ` (HTTP ${res.status})` : "")));
      }

      const newCascadeId = data.cascadeId;
      if (draftPermMode && window.Phase3?.applyDraftPermissionToCascade) {
        await window.Phase3.applyDraftPermissionToCascade(newCascadeId, draftPermMode);
        window.Phase3.localDraftPermissionMode = null;
      }
      if (needsSeparateMessage) {
        const mediaPayload = imagesToSend.map(img => ({
          inlineData: img.base64Data,
          mimeType: img.mimeType || "image/jpeg"
        }));
        const sendPayload = {
          cascadeId: newCascadeId,
          model: activeModel || undefined,
          items: items || []
        };
        if (ctxItems.length > 0) {
          sendPayload.contextItems = ctxItems;
        }
        if (mediaPayload.length > 0) {
          sendPayload.media = mediaPayload;
        }
        if (attachmentsToSend.length > 0) {
          sendPayload.attachments = attachmentsToSend.map(a => ({ id: a.id }));
        }
        await rpc("SendUserCascadeMessage", sendPayload);
      }

      const nowIso = new Date().toISOString();
      currentTrajectories[newCascadeId] = {
        id: newCascadeId,
        annotations: { title: isPure ? "新对话" : sessionToCreate.name },
        status: "CASCADE_RUN_STATUS_RUNNING",
        stepCount: 1,
        workspaceUris: isPure ? [] : [sessionToCreate.uri],
        createdTime: nowIso,
        lastUserInputTime: nowIso,
        lastModifiedTime: nowIso
      };

      try {
        localStorage.setItem(`ag_last_view_${newCascadeId}`, Date.now().toString());
      } catch (_) {}
      if (typeof markChatScrollBookmarkAtBottom === "function") {
        markChatScrollBookmarkAtBottom(newCascadeId);
      }

      navigateTo("#c=" + newCascadeId);
      loadConversations();
    } catch (err) {
      clearPostSendStopGuard();
      activeDraftSession = sessionToCreate;
      if (draftPermMode && window.Phase3) {
        window.Phase3.localDraftPermissionMode = draftPermMode;
        window.Phase3.renderPermissionUI?.();
      }
      inputEl.value = text;
      pendingImages = imagesToSend;
      if (typeof pendingAttachments !== "undefined") pendingAttachments = attachmentsToSend;
      renderImagePreviews();
      if (sentSlashes.length > 0 && typeof slashState !== "undefined") {
        slashState.selected = [...sentSlashes];
        slashState.cascadeId = "__draft__";
        if (typeof renderSlashChip === "function") renderSlashChip();
      }
      if (ctxItems.length > 0 && window.Phase3?.restoreContextItems) {
        window.Phase3.restoreContextItems(ctxItems);
      }
      if (window.ErrorDiagnostics?.showChatErrorBanner) {
        window.ErrorDiagnostics.showChatErrorBanner(err, { action: "createCascade" });
      } else {
        window.AgyModal?.notice(typeof t === "function" ? t("创建会话失败: " + err.message) : "创建会话失败: " + err.message, { tone: "error" });
      }
      if (streamEl) {
        if (window.ErrorDiagnostics?.renderErrorStateHtml) {
          streamEl.innerHTML = window.ErrorDiagnostics.renderErrorStateHtml(err, {
            action: "createCascade",
            showNewSession: true
          });
        } else {
          streamEl.innerHTML = `
            <div class="chat-empty-state">
              <div class="chat-empty-icon" style="background: rgba(255, 59, 48, 0.12); color: var(--ios-red);">
                <svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <circle cx="12" cy="12" r="10"></circle>
                  <line x1="12" y1="8" x2="12" y2="12"></line>
                  <line x1="12" y1="16" x2="12.01" y2="16"></line>
                </svg>
              </div>
              <div class="chat-empty-title">创建会话失败</div>
              <div class="chat-empty-desc">${escapeHtml(err.message)}</div>
            </div>
          `;
        }
      }
    } finally {
      isSendingMessage = false;
    }
    return;
  }

  if (!activeCascadeId) {
    window.AgyModal?.notice(typeof t === "function" ? t("请先选择或新建一个会话") : "请先选择或新建一个会话");
    return;
  }

  isSendingMessage = true;
  armPostSendStopGuard(650);
  const isRunning = isCascadeRunning(activeCascadeId);

  const imagesToSend = preserveDraft ? [] : [...pendingImages];
  if (!preserveDraft) pendingImages = [];
  const attachmentsToSend = (!preserveDraft && typeof pendingAttachments !== "undefined") ? [...pendingAttachments] : [];
  if (!preserveDraft && typeof pendingAttachments !== "undefined") pendingAttachments = [];
  if (!preserveDraft) renderImagePreviews();

  if (!preserveDraft && inputEl) {
    inputEl.value = "";
    inputEl.style.height = "auto";
    clearTimeout(draftDebounceTimer);
    DraftManager.clear(activeCascadeId);
  }
  currentCanProceed = false;
  updateProceedButton(false);
  updateContinueButton(false);

  const sentSlashes = [...slashSelected];
  const effectiveText = text || (attachmentsToSend.length > 0 && !imagesToSend.length ? "请查收附件" : "");
  const items = buildSendItems(effectiveText, sentSlashes);
  const ctxItems = preserveDraft ? [] : (window.Phase3?.consumeContextItems?.() || []);
  const displayText = slashDisplayText(text, sentSlashes);
  if (!preserveDraft) clearSelectedSlash();
  // Only media[] is stored by language_server (and read by the model); the legacy images[] copy
  // would just double the upload.
  const mediaPayload = imagesToSend.map(img => ({
    inlineData: img.base64Data,
    mimeType: img.mimeType || "image/jpeg"
  }));

  if (isRunning) {
    // Enqueue message while agent is running
    const targetCascadeId = activeCascadeId;
    const queueClientMsgId = "web-q-" + Date.now() + "-" + Math.random().toString(36).slice(2, 8);
    const qLabel = displayText || (attachmentsToSend.length ? `[${attachmentsToSend.length} 个附件]` : (imagesToSend.length ? `[${imagesToSend.length} 张图片]` : ""));
    const qMedia = imagesToSend.length > 0 ? imagesToSend.map(img => img.base64Data).filter(Boolean) : null;
    const queuedLocalId = LocalQueueManager.enqueue(qLabel, queueClientMsgId, qMedia);
    const abortCtrl = typeof AbortController !== "undefined" ? new AbortController() : null;
    LocalQueueManager.registerInFlight(queueClientMsgId, abortCtrl);
    updateChatControls(true, null, false);
    try {
      const payload = {
        cascadeId: targetCascadeId,
        model: activeModel,
        items: items,
        deliveryStrategy: 2 // WHEN_IDLE
      };
      if (ctxItems.length > 0) {
        payload.contextItems = ctxItems;
      }
      if (mediaPayload.length > 0) {
        payload.media = mediaPayload;
      }
      if (attachmentsToSend.length > 0) {
        payload.attachments = attachmentsToSend.map(a => ({ id: a.id }));
      }
      const isTimeoutErr = (e) => {
        const m = String(e?.message || e || "").toLowerCase();
        return m.includes("超时") || m.includes("timeout") || m.includes("timed out") || m.includes("送达服务器");
      };
      const sendHeaders = { "X-Client-Message-Id": queueClientMsgId };
      const rpcOpts = abortCtrl ? { signal: abortCtrl.signal } : {};
      if (LocalQueueManager.isCancelled(queueClientMsgId)) {
        return;
      }
      try {
        await rpc("SendUserCascadeMessage", payload, sendHeaders, rpcOpts);
      } catch (firstErr) {
        if (LocalQueueManager.isCancelled(queueClientMsgId) || firstErr?.name === "AbortError") {
          return;
        }
        if (isTimeoutErr(firstErr)) throw firstErr;
        await new Promise(resolve => setTimeout(resolve, 800));
        if (LocalQueueManager.isCancelled(queueClientMsgId)) {
          return;
        }
        await rpc("SendUserCascadeMessage", payload, sendHeaders, rpcOpts);
      }
    } catch (err) {
      clearPostSendStopGuard();
      if (LocalQueueManager.isCancelled(queueClientMsgId) || err?.name === "AbortError") {
        return;
      }
      console.warn("[Queue] SendUserCascadeMessage with WHEN_IDLE failed:", err);
      const msg = String(err?.message || err || "").toLowerCase();
      const timedOut = msg.includes("超时") || msg.includes("timeout") || msg.includes("timed out") || msg.includes("送达服务器");
      if (!timedOut) {
        LocalQueueManager.discardOptimistic(queuedLocalId, targetCascadeId);
        if (!preserveDraft && text && text.trim()) {
          if (activeCascadeId === targetCascadeId) {
            const curInput = document.getElementById("chat-input");
            if (curInput) {
              const existing = (curInput.value || "").trim();
              curInput.value = existing ? `${curInput.value}\n${text}` : text;
              curInput.dispatchEvent(new Event("input", { bubbles: true }));
              DraftManager.set(targetCascadeId, curInput.value);
            } else {
              DraftManager.set(targetCascadeId, text);
            }
          } else {
            const saved = DraftManager.get(targetCascadeId);
            DraftManager.set(targetCascadeId, saved && saved.trim() ? `${saved}\n${text}` : text);
          }
        }
        if (!preserveDraft && sentSlashes.length > 0 && activeCascadeId === targetCascadeId && typeof slashState !== "undefined" && slashState.selected.length === 0) {
          slashState.selected = [...sentSlashes];
          slashState.cascadeId = targetCascadeId;
          if (typeof renderSlashChip === "function") renderSlashChip();
        }
        if (!preserveDraft && ctxItems.length > 0 && activeCascadeId === targetCascadeId && window.Phase3?.restoreContextItems) {
          window.Phase3.restoreContextItems(ctxItems);
        }
        if (typeof showToast === "function") {
          const tr = (typeof t === "function") ? t : (s) => s;
          showToast(tr("排队消息发送失败，已恢复到输入框"));
        }
      }
    } finally {
      LocalQueueManager.clearInFlight(queueClientMsgId);
      isSendingMessage = false;
    }
    return;
  }

  const streamEl = document.getElementById("messages-stream");
  const tempId = `temp-user-${Date.now()}`;
  let imgHtml = "";
  if (imagesToSend.length > 0) {
    imgHtml = `<div class="user-message-images">` +
      imagesToSend.map(img => {
        // Attached images carry a blob preview URL plus the base64 payload (there is no dataUrl).
        const src = img.previewUrl || `data:${img.mimeType || "image/jpeg"};base64,${img.base64Data}`;
        return `<img src="${src}" class="bubble-image" data-action="open-image" alt="上传图片" />`;
      }).join("") +
      `</div>`;
  }
  let attPreviewHtml = "";
  if (attachmentsToSend.length > 0) {
    const paperclipSvg = `<svg class="agy-ui-ico" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21.44 11.05l-9.19 9.19a6 6 0 0 1-8.49-8.49l9.19-9.19a4 4 0 0 1 5.66 5.66l-9.2 9.19a2 2 0 0 1-2.83-2.83l8.49-8.48"></path></svg>`;
    attPreviewHtml = `<div style="display:flex;flex-wrap:wrap;gap:4px;margin-bottom:4px;">` +
      attachmentsToSend.map(a => `<span style="display:inline-flex;align-items:center;gap:4px;font-size:12px;opacity:0.85;">${paperclipSvg}<span>${escapeHtml(a.name)}</span></span>`).join("") +
      `</div>`;
  }
  const renderedDisplay = displayText
    ? (typeof renderUserTextWithSlashPills === "function"
        ? renderUserTextWithSlashPills(displayText, sentSlashes)
        : escapeHtml(displayText))
    : "";
  const textHtml = renderedDisplay ? `<div>${renderedDisplay}</div>` : "";
  streamEl.insertAdjacentHTML("beforeend", `
    <div id="${tempId}" class="message-row user">
      <div class="bubble">${imgHtml}${attPreviewHtml}${textHtml}</div>
    </div>
  `);
  autoFollowStream = true;
  userIsNearBottom = true;
  if (typeof markChatScrollBookmarkAtBottom === "function") {
    markChatScrollBookmarkAtBottom(activeCascadeId);
  }
  streamEl.scrollTop = streamEl.scrollHeight;

  const targetCascadeId = activeCascadeId;
  const prevEntry = currentTrajectories[targetCascadeId] || null;
  const prevSnapshot = prevEntry ? {
    status: prevEntry.status || "CASCADE_RUN_STATUS_IDLE",
    needsInput: Boolean(prevEntry.needsInput),
    hasError: Boolean(prevEntry.hasError),
    errorMessage: prevEntry.errorMessage || "",
    lastUserInputTime: prevEntry.lastUserInputTime || "",
    completedTime: prevEntry.completedTime || "",
    completedFirstViewedTime: prevEntry.completedFirstViewedTime || "",
    waitingSteps: Array.isArray(prevEntry.waitingSteps) ? [...prevEntry.waitingSteps] : [],
    notFullyIdle: Boolean(prevEntry.notFullyIdle),
    backgroundTaskCount: Number(prevEntry.backgroundTaskCount || 0),
  } : null;

  try {
    const submitNowIso = new Date().toISOString();
    if (typeof syncActiveTrajectoryLiveState === "function") {
      syncActiveTrajectoryLiveState(targetCascadeId, {
        status: "CASCADE_RUN_STATUS_RUNNING",
        needsInput: false,
        hasError: false,
        lastUserInputTime: submitNowIso,
      }, { source: "optimistic", rerender: true });
    } else if (currentTrajectories[targetCascadeId]) {
      currentTrajectories[targetCascadeId].status = "CASCADE_RUN_STATUS_RUNNING";
      currentTrajectories[targetCascadeId].needsInput = false;
      currentTrajectories[targetCascadeId].hasError = false;
      currentTrajectories[targetCascadeId].lastUserInputTime = submitNowIso;
      delete currentTrajectories[targetCascadeId].errorMessage;
      delete currentTrajectories[targetCascadeId].completedTime;
      delete currentTrajectories[targetCascadeId].completedFirstViewedTime;
    }
    updateChatControls(true, null, false);

    const payload = {
      cascadeId: targetCascadeId,
      model: activeModel,
      items: items
    };
    if (ctxItems.length > 0) {
      payload.contextItems = ctxItems;
    }
    if (mediaPayload.length > 0) {
      payload.media = mediaPayload;
    }
    if (attachmentsToSend.length > 0) {
      payload.attachments = attachmentsToSend.map(a => ({ id: a.id }));
    }

    await rpc("SendUserCascadeMessage", payload);

    // Ensure WebSocket stream is actively connected
    if (activeCascadeId === targetCascadeId && (!activeWs || activeWs.readyState !== WebSocket.OPEN)) {
      connectStreamWs(targetCascadeId);
    }
  } catch (err) {
    clearPostSendStopGuard();
    if (prevSnapshot && typeof syncActiveTrajectoryLiveState === "function") {
      syncActiveTrajectoryLiveState(targetCascadeId, prevSnapshot, { source: "rollback", rerender: true });
    } else if (typeof clearActiveTrajectoryLiveState === "function") {
      clearActiveTrajectoryLiveState(targetCascadeId);
    }
    if (activeCascadeId === targetCascadeId) {
      updateChatControls(isCascadeRunning(targetCascadeId), null, Boolean(prevSnapshot?.needsInput));
    }
    if (window.ErrorDiagnostics?.showChatErrorBanner) {
      window.ErrorDiagnostics.showChatErrorBanner(err, { action: "sendMessage" });
    } else {
      window.AgyModal?.notice(typeof t === "function" ? t("发送失败: " + err.message) : "发送失败: " + err.message, { tone: "error" });
    }
    const tempEl = document.getElementById(tempId);
    if (tempEl) tempEl.remove();
    if (!preserveDraft) {
      if (sentSlashes.length > 0) {
        slashState.selected = [...sentSlashes];
        slashState.cascadeId = activeCascadeId;
        renderSlashChip();
      }
      if (ctxItems.length > 0 && window.Phase3?.restoreContextItems) {
        window.Phase3.restoreContextItems(ctxItems);
      }
      if (inputEl) inputEl.value = text;
      pendingImages = imagesToSend;
      if (typeof pendingAttachments !== "undefined") pendingAttachments = attachmentsToSend;
      renderImagePreviews();
    }
  } finally {
    isSendingMessage = false;
  }
}

async function handleProceed() {
  if (!currentCanProceed || !currentProceedArtifactUri || !activeCascadeId) return;
  const artifactUri = currentProceedArtifactUri;
  updateProceedButton(false);
  currentCanProceed = false;

  const streamEl = document.getElementById("messages-stream");
  let thinkingIndicator = document.getElementById("agent-thinking-indicator");
  if (!thinkingIndicator) {
    thinkingIndicator = document.createElement("div");
    thinkingIndicator.id = "agent-thinking-indicator";
    thinkingIndicator.className = "message-row focus-indicator-row message-entering";
    thinkingIndicator.setAttribute("data-focus-sig", "|");
    thinkingIndicator.innerHTML = (typeof buildActiveFocusRowHtml === "function")
      ? buildActiveFocusRowHtml("Working", "", "", "", false)
      : `<div class="focus-tool-row static"><span class="focus-tool-text">Working</span></div>`;
    streamEl.appendChild(thinkingIndicator);
  }
  autoFollowStream = true;
  userIsNearBottom = true;
  if (typeof markChatScrollBookmarkAtBottom === "function") {
    markChatScrollBookmarkAtBottom(activeCascadeId);
  }
  streamEl.scrollTop = streamEl.scrollHeight;

  const targetCascadeId = activeCascadeId;
  const prevEntry = currentTrajectories[targetCascadeId] || null;
  const prevSnapshot = prevEntry ? {
    status: prevEntry.status || "CASCADE_RUN_STATUS_IDLE",
    needsInput: Boolean(prevEntry.needsInput),
    hasError: Boolean(prevEntry.hasError),
    errorMessage: prevEntry.errorMessage || "",
    lastUserInputTime: prevEntry.lastUserInputTime || "",
    completedTime: prevEntry.completedTime || "",
    completedFirstViewedTime: prevEntry.completedFirstViewedTime || "",
    waitingSteps: Array.isArray(prevEntry.waitingSteps) ? [...prevEntry.waitingSteps] : [],
    notFullyIdle: Boolean(prevEntry.notFullyIdle),
    backgroundTaskCount: Number(prevEntry.backgroundTaskCount || 0),
  } : null;

  try {
    const submitNowIso = new Date().toISOString();
    if (typeof syncActiveTrajectoryLiveState === "function") {
      syncActiveTrajectoryLiveState(targetCascadeId, {
        status: "CASCADE_RUN_STATUS_RUNNING",
        needsInput: false,
        hasError: false,
        lastUserInputTime: submitNowIso,
      }, { source: "optimistic", rerender: true });
    } else if (currentTrajectories[targetCascadeId]) {
      currentTrajectories[targetCascadeId].status = "CASCADE_RUN_STATUS_RUNNING";
      currentTrajectories[targetCascadeId].needsInput = false;
      currentTrajectories[targetCascadeId].hasError = false;
      currentTrajectories[targetCascadeId].lastUserInputTime = submitNowIso;
      delete currentTrajectories[targetCascadeId].errorMessage;
      delete currentTrajectories[targetCascadeId].completedTime;
      delete currentTrajectories[targetCascadeId].completedFirstViewedTime;
    }
    updateChatControls(true, null, false);

    await rpc("SendUserCascadeMessage", {
      cascadeId: targetCascadeId,
      model: activeModel,
      items: [],
      artifactComments: [
        {
          artifactUri: artifactUri,
          scope: { case: "fullFile", value: {} },
          approvalStatus: 1,
          comment: ""
        }
      ]
    });

    if (activeCascadeId === targetCascadeId && (!activeWs || activeWs.readyState !== WebSocket.OPEN)) {
      connectStreamWs(targetCascadeId);
    }
  } catch (err) {
    window.AgyModal?.notice(typeof t === "function" ? t("确认方案失败: " + err.message) : "确认方案失败: " + err.message, { tone: "error" });
    if (prevSnapshot && typeof syncActiveTrajectoryLiveState === "function") {
      syncActiveTrajectoryLiveState(targetCascadeId, prevSnapshot, { source: "rollback", rerender: true });
    } else if (typeof clearActiveTrajectoryLiveState === "function") {
      clearActiveTrajectoryLiveState(targetCascadeId);
    }
    if (thinkingIndicator) thinkingIndicator.remove();
    if (activeCascadeId === targetCascadeId) {
      updateProceedButton(true);
      currentCanProceed = true;
      updateChatControls(false, null, true);
    }
  }
}

async function handleContinue() {
  if (!activeCascadeId || isSendingMessage) return;
  const inputEl = document.getElementById("chat-input");
  const text = inputEl ? inputEl.value.trim() : "";
  const textToSend = text ? `${text}\nContinue` : "Continue";
  if (inputEl) {
    inputEl.value = textToSend;
  }
  updateContinueButton(false);
  await sendMessage();
}

async function cancelCurrentTask() {
  if (!activeCascadeId) return;
  if (isPostSendStopGuarded()) return;
  const targetCascadeId = activeCascadeId;
  const ok = await window.AgyModal.confirm({
    title: typeof t === "function" ? t("终止当前 Agent 任务？") : "终止当前 Agent 任务？",
    message: typeof t === "function" ? t("正在执行的步骤与非守护后台命令将立即中止。") : "正在执行的步骤与非守护后台命令将立即中止。",
    confirmLabel: typeof t === "function" ? t("确认终止") : "确认终止",
    cancelLabel: typeof t === "function" ? t("继续执行") : "继续执行",
    danger: true,
  });
  if (!ok) return;

  const isStillCurrent = activeCascadeId === targetCascadeId;
  let hasDaemon = false;
  if (isStillCurrent) {
    currentCanProceed = false;
    updateProceedButton(false);
    updatePendingInteraction(null, false);

    const tasksToStop = RunningTasksManager.tasks ? RunningTasksManager.tasks.filter(t => !t.isDaemon) : [];
    for (const t of tasksToStop) {
      RunningTasksManager.stopTask(t.stepIndex, t.id, true);
    }
    hasDaemon = !!(RunningTasksManager.tasks && RunningTasksManager.tasks.some(t => t.isDaemon));
  }

  try {
    await rpc("CancelCascadeInvocation", { cascadeId: targetCascadeId, killBackgroundTasks: !hasDaemon });
    if (typeof syncActiveTrajectoryLiveState === "function") {
      syncActiveTrajectoryLiveState(targetCascadeId, {
        status: "CASCADE_RUN_STATUS_IDLE",
        hasRunningTasks: false,
        hasRunningSubagents: false,
        needsInput: false,
        hasError: false,
      }, { source: "cancel", rerender: true });
    } else if (currentTrajectories[targetCascadeId]) {
      currentTrajectories[targetCascadeId].status = "CASCADE_RUN_STATUS_IDLE";
    }
    if (activeCascadeId === targetCascadeId) {
      updateChatControls(false);
    }
  } catch (err) {
    window.AgyModal?.notice(typeof t === "function" ? t("取消任务失败: " + err.message) : "取消任务失败: " + err.message, { tone: "error" });
  }
}

// --- Markdown File Viewer Sheet ---
let currentViewerData = null;
let currentViewerUri = null;
const mdContentCache = new Map();

async function fetchFileContent(uri, cascadeId) {
  const params = new URLSearchParams();
  if (uri) params.set("uri", uri);
  if (cascadeId) params.set("cascade_id", cascadeId);
  const resp = await fetch(`/api/v1/files/content?${params.toString()}`);
  if (!resp.ok) {
    let msg = `HTTP ${resp.status}`;
    try {
      const err = await resp.json();
      if (err.error) msg = err.error;
    } catch (_) {}
    throw new Error(msg);
  }
  return resp.json();
}

function isHtmlArtifactFilename(nameOrUri) {
  const clean = String(nameOrUri || "").split("?")[0].split("#")[0].toLowerCase().trim();
  return clean.endsWith(".html") || clean.endsWith(".htm");
}

function renderViewerContent(contentEl, content, filename, uri) {
  if (!contentEl) return;
  const sheetBody = contentEl.closest(".md-viewer-sheet-body");
  const isHtml = isHtmlArtifactFilename(filename) || isHtmlArtifactFilename(uri);

  if (isHtml && typeof window.buildAntigravityThemedHtml === "function") {
    sheetBody?.classList.add("is-html-preview");
    const iframe = document.createElement("iframe");
    iframe.className = "html-artifact-preview-frame";
    iframe.setAttribute("sandbox", "allow-scripts");
    iframe.title = filename || "HTML Preview";
    const isDark = typeof window.isWebDarkTheme === "function" ? window.isWebDarkTheme() : false;
    iframe.srcdoc = window.buildAntigravityThemedHtml(content || "", isDark, { mode: "standalone" });
    contentEl.replaceChildren(iframe);
    return;
  }

  sheetBody?.classList.remove("is-html-preview");
  contentEl.innerHTML = renderViewerDocumentText(content || "", filename);
  renderAllMermaidDiagrams(contentEl);
  if (typeof hydrateAllAgentEmbeds === "function") hydrateAllAgentEmbeds(contentEl);
}

function renderViewerDocumentText(content, filename) {
  const lower = String(filename || "").toLowerCase();
  const text = content || "";
  if (lower.endsWith(".r") || lower.endsWith(".rprofile") || lower.endsWith(".renviron") || lower.endsWith(".namespace")) {
    return renderMarkdown("```r\n" + text + "\n```");
  }
  const codeLangByExt = {
    ".go": "go", ".js": "javascript", ".mjs": "javascript", ".cjs": "javascript",
    ".ts": "typescript", ".tsx": "tsx", ".jsx": "jsx",
    ".py": "python", ".swift": "swift", ".kt": "kotlin", ".kts": "kotlin",
    ".java": "java", ".rs": "rust", ".c": "c", ".h": "c",
    ".cpp": "cpp", ".cc": "cpp", ".hpp": "cpp", ".cs": "csharp",
    ".rb": "ruby", ".php": "php", ".css": "css", ".scss": "scss", ".less": "less",
    ".json": "json", ".yaml": "yaml", ".yml": "yaml", ".toml": "toml",
    ".xml": "xml", ".sql": "sql", ".sh": "bash", ".zsh": "bash", ".bash": "bash"
  };
  const dotIdx = lower.lastIndexOf(".");
  const ext = dotIdx >= 0 ? lower.slice(dotIdx) : "";
  const lang = codeLangByExt[ext];
  if (lang) {
    let fence = "```";
    while (text.includes(fence)) fence += "`";
    return renderMarkdown(`${fence}${lang}\n${text}\n${fence}`);
  }
  return renderMarkdown(text);
}

function isImageArtifactPath(uri, title) {
  const check = (raw) => {
    if (!raw) return false;
    if (typeof isImageResource === "function" && isImageResource(raw)) return true;
    const s = String(raw).trim();
    if (!s) return false;
    if (/^data:image\//i.test(s)) return true;
    const clean = s.split("#")[0].split("?")[0].replace(/:l?\d+(?:[:-]l?\d+)?$/i, "").toLowerCase();
    return /\.(?:png|jpe?g|webp|gif|svg|bmp|ico|avif)$/.test(clean);
  };
  return check(uri) || check(title);
}

function isInlineMediaArtifactPath(uri, title) {
  const check = (raw) => {
    if (!raw) return false;
    const clean = String(raw).split("#")[0].split("?")[0].replace(/:l?\d+(?:[:-]l?\d+)?$/i, "").toLowerCase();
    return /\.(?:pdf|mp4|mov|m4v|webm|avi|mkv|3gp|mp3|m4a|wav|aac|flac|ogg|oga|opus|amr|caf|wma)$/.test(clean);
  };
  return check(uri) || check(title);
}

function openImageArtifactInViewer(uri, title) {
  const ivm = typeof ImageViewerManager !== "undefined" ? ImageViewerManager : window.ImageViewerManager;
  if (!ivm || typeof ivm.open !== "function") return false;
  const isRemote = /^https?:\/\//i.test(uri || "");
  const cleanUri = (!isRemote && uri)
    ? String(uri).split("#")[0].replace(/:l?\d+(?:[:-]l?\d+)?$/i, "")
    : String(uri || "");
  if (!cleanUri) return false;

  const cid = typeof activeCascadeId !== "undefined" ? activeCascadeId : "";
  const origRawUrl = typeof resolveMediaRawUrl === "function"
    ? resolveMediaRawUrl(cleanUri, cid)
    : (isRemote ? cleanUri : `/api/v1/files/raw?uri=${encodeURIComponent(cleanUri)}${cid ? `&cascade_id=${encodeURIComponent(cid)}` : ""}`);
  if (!origRawUrl) return false;

  let rawFilename = cleanUri.split("?")[0].split("/").pop() || cleanUri;
  try { rawFilename = decodeURIComponent(rawFilename); } catch (_) {}
  let displayTitle = title;
  try { if (displayTitle) displayTitle = decodeURIComponent(displayTitle); } catch (_) {}
  if (!displayTitle || displayTitle === "文档详情" || displayTitle === "Markdown 文档") {
    displayTitle = rawFilename || "图片预览";
  }

  const lowerPath = cleanUri.split("?")[0].toLowerCase();
  const isSvg = (typeof isSvgResource === "function" && isSvgResource(cleanUri, displayTitle)) || lowerPath.endsWith(".svg");
  const isGif = lowerPath.endsWith(".gif") || String(displayTitle || "").toLowerCase().endsWith(".gif");
  const isGatewayRaw = origRawUrl.includes("/api/v1/files/raw");
  const previewUrl = (isGatewayRaw && !isSvg && !isGif && typeof withImagePreviewUrl === "function")
    ? withImagePreviewUrl(origRawUrl, "1")
    : origRawUrl;
  const thumbUrl = (isGatewayRaw && !isSvg && !isGif && typeof withImagePreviewUrl === "function")
    ? withImagePreviewUrl(origRawUrl, "thumb")
    : origRawUrl;

  ivm.open(previewUrl, displayTitle, thumbUrl, origRawUrl);
  return true;
}

async function openMarkdownViewer(uri, title) {
  const isRemoteOrUi = /^(?:https?|ui):\/\//i.test(uri || "");
  const normalizedUri = (!isRemoteOrUi && uri)
    ? uri.split("#")[0].replace(/:l?\d+(?:[:-]l?\d+)?$/i, "")
    : uri;

  // Binary image files (e.g. "已分析 zh-CN-light.png") cannot be read as UTF-8 text via /api/v1/files/content;
  // route them directly into the full-screen zoomable ImageViewerManager backed by /api/v1/files/raw.
  if (normalizedUri && isImageArtifactPath(normalizedUri, title)) {
    if (openImageArtifactInViewer(normalizedUri, title)) {
      return;
    }
  }

  // Inline playable/previewable binary media (PDF, audio, video) route to the dedicated media preview dialog.
  if (normalizedUri && isInlineMediaArtifactPath(normalizedUri, title) && window.V233?.openMediaPreviewModal) {
    let mediaTitle = title || "";
    try { if (mediaTitle) mediaTitle = decodeURIComponent(mediaTitle); } catch (_) {}
    if (!mediaTitle || mediaTitle === "文档详情" || mediaTitle === "Markdown 文档") {
      const base = normalizedUri.split("?")[0].split("/").pop() || normalizedUri;
      try { mediaTitle = decodeURIComponent(base); } catch (_) { mediaTitle = base; }
    }
    if (window.V233.openMediaPreviewModal(normalizedUri, mediaTitle)) {
      return;
    }
  }

  const sheet = document.getElementById("sheet-markdown-viewer");
  if (!sheet) return;

  currentViewerUri = normalizedUri || "implementation_plan.md";
  currentViewerData = null;

  const titleEl = document.getElementById("md-viewer-title");
  const subtitleEl = document.getElementById("md-viewer-subtitle");
  const loadingEl = document.getElementById("md-viewer-loading");
  const errorEl = document.getElementById("md-viewer-error");
  const contentEl = document.getElementById("md-viewer-content");
  const proceedBar = document.getElementById("md-viewer-proceed-bar");

  // Determine display title & subtitle
  let rawFilename = (currentViewerUri || "").split("#")[0].split("?")[0].split("/").pop() || currentViewerUri;
  let filename = rawFilename;
  try {
    filename = decodeURIComponent(rawFilename);
  } catch (_) {}

  let displayTitle = title;
  try {
    if (displayTitle) displayTitle = decodeURIComponent(displayTitle);
  } catch (_) {}

  if (!displayTitle || displayTitle === "Markdown 文档") {
    if (filename.includes("walkthrough")) {
      displayTitle = "Walkthrough";
    } else if (filename.includes("implementation_plan")) {
      displayTitle = "Implementation Plan";
    } else {
      displayTitle = filename || "Markdown 文档";
    }
  }
  let displaySubtitle = filename || uri || "implementation_plan.md";

  if (titleEl) titleEl.textContent = displayTitle;
  if (subtitleEl) subtitleEl.textContent = displaySubtitle;

  const isPlan = (filename.includes("implementation_plan") || (title && title.includes("实施方案"))) && !filename.includes("walkthrough");

  // Fast-path: Check memory cache first
  const cacheKey = `${activeCascadeId || ""}_${currentViewerUri}`;
  const cached = mdContentCache.get(cacheKey);
  let hasCache = false;

  if (cached && cached.content) {
    hasCache = true;
    currentViewerData = cached;
    if (loadingEl) loadingEl.classList.add("hidden");
    if (errorEl) errorEl.classList.add("hidden");
    if (contentEl) {
      renderViewerContent(contentEl, cached.content || "", cached.filename || filename, currentViewerUri);
    }
    if (cached.filename) {
      if (subtitleEl) subtitleEl.textContent = cached.filename;
      if (titleEl && (!displayTitle || displayTitle.includes("%") || displayTitle === "Markdown 文档")) {
        titleEl.textContent = cached.filename;
      }
    }
    if (proceedBar) {
      const canProceedThis = currentCanProceed && isPlan && (cached.request_feedback || isPlan);
      if (canProceedThis) {
        proceedBar.classList.remove("hidden");
      } else {
        proceedBar.classList.add("hidden");
      }
    }
  } else {
    // Reset state when not cached
    if (contentEl) {
      contentEl.closest(".md-viewer-sheet-body")?.classList.remove("is-html-preview");
      contentEl.replaceChildren();
    }
    if (errorEl) errorEl.classList.add("hidden");
    if (loadingEl) loadingEl.classList.remove("hidden");
    if (proceedBar) {
      if (currentCanProceed && isPlan) {
        proceedBar.classList.remove("hidden");
      } else {
        proceedBar.classList.add("hidden");
      }
    }
  }

  if (window.AgySheet) {
    window.AgySheet.open(sheet, { onClose: cleanupMarkdownViewerState });
  } else {
    sheet.classList.remove("hidden");
  }
  triggerHaptic("selection");
  window.Phase4?.refreshArtifactSnapshots?.(activeCascadeId, currentViewerUri);

  try {
    const data = await fetchFileContent(currentViewerUri, activeCascadeId);
    currentViewerData = data;
    if (mdContentCache.size >= 64) {
      const oldestKey = mdContentCache.keys().next().value;
      if (oldestKey !== undefined) mdContentCache.delete(oldestKey);
    }
    mdContentCache.set(cacheKey, data);

    if (loadingEl) loadingEl.classList.add("hidden");

    if (data.filename) {
      if (subtitleEl) subtitleEl.textContent = data.filename;
      if (titleEl && (!displayTitle || displayTitle.includes("%") || displayTitle === "Markdown 文档")) {
        titleEl.textContent = data.filename;
      }
    }

    // Render markdown or standalone HTML artifact content (skip redundant iframe rebuild if identical to cache)
    const isSameCachedHtml = hasCache &&
      cached &&
      cached.content === data.content &&
      (isHtmlArtifactFilename(data.filename || filename) || isHtmlArtifactFilename(currentViewerUri));
    if (contentEl && !isSameCachedHtml) {
      renderViewerContent(contentEl, data.content || "", data.filename || filename, currentViewerUri);
    }

    // Check proceed capability
    if (proceedBar) {
      const canProceedThis = currentCanProceed && isPlan && (data.request_feedback || isPlan);
      if (canProceedThis) {
        proceedBar.classList.remove("hidden");
      } else {
        proceedBar.classList.add("hidden");
      }
    }
  } catch (err) {
    if (loadingEl) loadingEl.classList.add("hidden");
    if (!hasCache && errorEl) {
      errorEl.classList.remove("hidden");
      const errText = document.getElementById("md-viewer-error-text");
      if (errText) errText.textContent = `加载失败: ${err.message}`;
    }
  }
}

function cleanupMarkdownViewerState() {
  const sheet = document.getElementById("sheet-markdown-viewer");
  if (sheet) {
    const sheetBody = sheet.querySelector(".md-viewer-sheet-body");
    sheetBody?.classList.remove("is-html-preview");
    const contentEl = document.getElementById("md-viewer-content");
    if (contentEl && contentEl.querySelector("iframe.html-artifact-preview-frame")) {
      contentEl.replaceChildren();
    }
  }
  currentViewerData = null;
}

function closeMarkdownViewer() {
  const sheet = document.getElementById("sheet-markdown-viewer");
  if (sheet) {
    if (window.AgySheet) {
      window.AgySheet.close(sheet, { silent: true });
    } else {
      sheet.classList.add("hidden");
    }
  }
  cleanupMarkdownViewerState();
}

window.openMarkdownViewer = openMarkdownViewer;
window.closeMarkdownViewer = closeMarkdownViewer;

function enableSheetPullToDismiss(sheetEl, closeCallback) {
  // All sheets now present as full-screen next-page push views with a top-left < back button;
  // support native iOS left-edge swipe-right back gesture instead of downward pull-to-dismiss.
  if (!sheetEl || sheetEl.__agyEdgeSwipeBound) return;
  sheetEl.__agyEdgeSwipeBound = true;
  const cardEl = sheetEl.querySelector(".ios-sheet-card") || sheetEl;

  let startX = 0;
  let startY = 0;
  let currentX = 0;
  let isSwiping = false;
  let swipeAllowed = false;

  cardEl.addEventListener("touchstart", (e) => {
    const touch = e.touches && e.touches[0];
    if (!touch || touch.clientX > 28) {
      swipeAllowed = false;
      return;
    }
    startX = touch.clientX;
    startY = touch.clientY;
    currentX = startX;
    isSwiping = false;
    swipeAllowed = true;
  }, { passive: true });

  cardEl.addEventListener("touchmove", (e) => {
    if (!swipeAllowed) return;
    const touch = e.touches && e.touches[0];
    if (!touch) return;
    const dx = touch.clientX - startX;
    const dy = touch.clientY - startY;
    if (!isSwiping) {
      if (dx > 10 && dx > Math.abs(dy) * 1.4) {
        isSwiping = true;
        cardEl.style.transition = "none";
      } else if (Math.abs(dy) > 12) {
        swipeAllowed = false;
        return;
      }
    }
    if (isSwiping && dx > 0) {
      if (e.cancelable) e.preventDefault();
      currentX = touch.clientX;
      cardEl.style.transform = `translateX(${dx}px)`;
    }
  }, { passive: false });

  const finishSwipe = () => {
    if (!isSwiping) {
      swipeAllowed = false;
      return;
    }
    const dx = currentX - startX;
    isSwiping = false;
    swipeAllowed = false;
    cardEl.style.transition = "transform 240ms cubic-bezier(0.16, 1, 0.3, 1)";
    if (dx > 84) {
      cardEl.style.transform = "translateX(100%)";
      setTimeout(() => {
        closeCallback();
        cardEl.style.transform = "";
        cardEl.style.transition = "";
      }, 200);
    } else {
      cardEl.style.transform = "";
      setTimeout(() => { cardEl.style.transition = ""; }, 260);
    }
  };

  cardEl.addEventListener("touchend", finishSwipe, { passive: true });
  cardEl.addEventListener("touchcancel", finishSwipe, { passive: true });
}

function isPreviewableBinary(url) {
  if (!url) return false;
  const clean = url.split("?")[0].split("#")[0].toLowerCase();
  const binaryExts = [
    ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".bmp", ".ico", ".heic",
    ".pdf", ".pptx", ".ppt", ".key", ".docx", ".doc", ".xlsx", ".xls",
    ".mp4", ".mov", ".m4v", ".webm", ".avi", ".mkv", ".3gp",
    ".mp3", ".m4a", ".wav", ".aac", ".flac", ".ogg", ".oga", ".opus", ".amr", ".caf", ".wma",
    ".zip", ".tar", ".gz"
  ];
  return binaryExts.some(ext => clean.endsWith(ext));
}

function initMarkdownViewer() {
  const sheet = document.getElementById("sheet-markdown-viewer");
  const closeBtn = document.getElementById("btn-md-viewer-close");
  const retryBtn = document.getElementById("btn-md-viewer-retry");
  const proceedBtn = document.getElementById("btn-md-viewer-proceed");

  enableSheetPullToDismiss(sheet, closeMarkdownViewer);
  closeBtn?.addEventListener("click", closeMarkdownViewer);
  window.AgySheet?.bind(sheet, { onClose: cleanupMarkdownViewerState });

  retryBtn?.addEventListener("click", () => {
    if (currentViewerUri) {
      openMarkdownViewer(currentViewerUri);
    }
  });

  proceedBtn?.addEventListener("click", () => {
    closeMarkdownViewer();
    handleProceed();
  });

  // Delegated click on document for any markdown file links
  document.addEventListener("click", (e) => {
    const copyCmdBtn = e.target.closest('[data-action="copy-terminal-cmd"]');
    if (copyCmdBtn) {
      e.preventDefault();
      e.stopPropagation();
      const cmd = copyCmdBtn.getAttribute("data-cmd") || "";
      if (cmd && navigator.clipboard?.writeText) {
        navigator.clipboard.writeText(cmd).then(() => {
          copyCmdBtn.classList.add("copied");
          setTimeout(() => copyCmdBtn.classList.remove("copied"), 1500);
        }).catch(() => {});
      }
      return;
    }

    const desktopFileBtn = e.target.closest('[data-action="open-desktop-file"]');
    if (desktopFileBtn) {
      e.preventDefault();
      e.stopPropagation();
      const targetUrl = desktopFileBtn.getAttribute("data-uri");
      const targetTitle = desktopFileBtn.getAttribute("data-title") || "文档详情";
      if (targetUrl) {
        openMarkdownViewer(targetUrl, targetTitle);
      }
      return;
    }

    const card = e.target.closest(".artifact-preview-card");
    if (card) {
      e.preventDefault();
      e.stopPropagation();
      const targetUrl = card.getAttribute("data-uri");
      const targetTitle = card.getAttribute("data-title") || "文档详情";
      if (targetUrl) {
        openMarkdownViewer(targetUrl, targetTitle);
      }
      return;
    }

    const link = e.target.closest("a");
    if (!link) return;

    const dataMdUrl = link.getAttribute("data-md-url");
    const href = link.getAttribute("href") || "";
    const linkTitle = link.textContent.trim();
    const lowerHref = href.toLowerCase();
    const isHttpHref = lowerHref.startsWith("http://") || lowerHref.startsWith("https://");
    const isExternalHref = isHttpHref && !lowerHref.includes(window.location.host);

    if (!isExternalHref &&
        typeof isWeChatChatArchiveName === "function" &&
        typeof WeChatArchiveModal !== "undefined") {
      let wxUri = href;
      if (lowerHref.includes("/api/v1/files/raw")) {
        try {
          const u = new URL(href, window.location.origin);
          wxUri = u.searchParams.get("uri") || href;
        } catch (_) {}
      }
      if (isWeChatChatArchiveName(wxUri) || isWeChatChatArchiveName(linkTitle)) {
        e.preventDefault();
        e.stopPropagation();
        WeChatArchiveModal.open(wxUri, linkTitle);
        return;
      }
    }

    if (!isExternalHref &&
        !link.closest(".image-thumb-card") &&
        link.getAttribute("data-action") !== "open-lightbox" &&
        isImageArtifactPath(href, linkTitle)) {
      e.preventDefault();
      e.stopPropagation();
      openImageArtifactInViewer(href, linkTitle);
      return;
    }

    let isLocalMd = !!dataMdUrl || link.classList.contains("markdown-file-link");
    if (!isLocalMd) {
      const lower = href.toLowerCase();
      const lowerPath = lower.split("#")[0].split("?")[0].replace(/:l?\d+(?:[:-]l?\d+)?$/i, "");
      const isHttp = lower.startsWith("http://") || lower.startsWith("https://");
      const isExternal = isHttp && !lower.includes(window.location.host);
      if (!isExternal && !isPreviewableBinary(href)) {
        if (lowerPath.endsWith(".md") || lowerPath.endsWith(".markdown") || lowerPath.endsWith(".html") || lowerPath.endsWith(".htm") || lowerPath.endsWith(".rmd") || lowerPath.endsWith(".rmarkdown") || lowerPath.endsWith(".r") || lowerPath.endsWith(".rprofile") || lower.includes("/brain/") || lower.includes("/static/artifacts/")) {
          isLocalMd = true;
        }
      }
    }

    if (isLocalMd) {
      e.preventDefault();
      e.stopPropagation();
      const targetUrl = dataMdUrl || href;
      const targetTitle = link.getAttribute("data-md-title") || link.textContent.trim() || "Markdown 文档";
      openMarkdownViewer(targetUrl, targetTitle);
    }
  });
}

// --- iOS Bottom Sheets (New Conversation & Settings) ---

let discoveredProjects = [];
let activeDraftSession = null;

async function openNewSheet() {
  const sheet = document.getElementById("sheet-new");
  if (!sheet) return;
  window.Phase3?.resetNewSheetSubView?.();
  if (window.AgySheet) {
    window.AgySheet.open(sheet, { onClose: () => window.Phase3?.resetNewSheetSubView?.() });
  } else {
    sheet.classList.remove("hidden");
  }

  // Render existing cached projects or chat card immediately
  renderNewProjectsList(discoveredProjects);

  // Fetch discovered upstream projects from gateway
  try {
    const res = await fetch("/gateway/projects");
    if (res.ok) {
      discoveredProjects = await res.json();
      renderNewProjectsList(discoveredProjects);
    }
  } catch (err) {
    console.warn("Failed to fetch projects for new conversation sheet:", err);
  }
}

function renderNewProjectsList(projects) {
  const listEl = document.getElementById("new-projects-list");
  const countEl = document.getElementById("new-projects-count");
  if (!listEl) return;

  if (countEl) {
    countEl.textContent = projects && projects.length > 0 ? `${projects.length} 个工作区` : "选择模式";
  }

  // 1. Chat card (Pure Chat / no workspace)
  let html = `
    <div class="project-select-card chat-card" data-mode="chat">
      <div class="project-card-icon indigo">
        <svg width="22" height="22" viewBox="0 0 24 24" fill="currentColor">
          <path d="M20 2H4c-1.1 0-2 .9-2 2v18l4-4h14c1.1 0 2-.9 2-2V4c0-1.1-.9-2-2-2zm-2 12H6v-2h12v2zm0-3H6V9h12v2zm0-3H6V6h12v2z"/>
        </svg>
      </div>
      <div class="project-card-info">
        <div class="project-card-title-row">
          <span class="project-card-title">Chat</span>
          <span class="project-card-badge indigo">新对话</span>
        </div>
        <span class="project-card-subtitle">新对话 · 不关联任何工作区</span>
      </div>
      <svg class="project-card-chevron" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
        <polyline points="9 18 15 12 9 6"></polyline>
      </svg>
    </div>
  `;

  // 2. Discovered project cards
  if (projects && projects.length > 0) {
    html += projects.map((p, idx) => {
      const isWs = !!p.isWorkspace;
      const countBadge = p.sessionCount > 0 ? `<span class="project-card-badge gray">${p.sessionCount} 会话</span>` : "";
      return `
        <div class="project-select-card" data-index="${idx}">
          <div class="project-card-icon blue">
            ${isWs ? `
              <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor">
                <path d="M20 6h-4V4c0-1.11-.89-2-2-2h-4c-1.11 0-2 .89-2 2v2H4c-1.11 0-1.99.89-1.99 2L2 19c0 1.11.89 2 2 2h16c1.11 0 2-.89 2-2V8c0-1.11-.89-2-2-2zm-6 0h-4V4h4v2z"/>
              </svg>
            ` : `
              <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor">
                <path d="M10 4H4c-1.1 0-1.99.9-1.99 2L2 18c0 1.1.9 2 2 2h16c1.1 0 2-.9 2-2V8c0-1.1-.9-2-2-2h-8l-2-2z"/>
              </svg>
            `}
          </div>
          <div class="project-card-info">
            <div class="project-card-title-row">
              <span class="project-card-title">${escapeHtml(p.name)}</span>
              ${window.Phase3?.workspaceNotes?.[p.uri || p.path] ? `<span class="p3-ws-note-badge">${escapeHtml(window.Phase3.workspaceNotes[p.uri || p.path])}</span>` : ""}
              ${countBadge}
            </div>
            <span class="project-card-subtitle monospaced">${escapeHtml(p.path)}</span>
          </div>
          <button type="button" class="project-card-more-btn" data-project-menu="${idx}" title="Worktree / 备注" aria-label="工作区更多操作">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
              <circle cx="5" cy="12" r="1.8"></circle>
              <circle cx="12" cy="12" r="1.8"></circle>
              <circle cx="19" cy="12" r="1.8"></circle>
            </svg>
          </button>
          <svg class="project-card-chevron" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
            <polyline points="9 18 15 12 9 6"></polyline>
          </svg>
        </div>
      `;
    }).join("");
  }

  // 3. Custom NAS directory card
  html += `
    <div class="project-select-card custom-path-card" data-mode="custom">
      <div class="project-card-icon green">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor">
          <path d="M10 4H4c-1.1 0-1.99.9-1.99 2L2 18c0 1.1.9 2 2 2h16c1.1 0 2-.9 2-2V8c0-1.1-.9-2-2-2h-8l-2-2z"/>
        </svg>
      </div>
      <div class="project-card-info">
        <div class="project-card-title-row">
          <span class="project-card-title">指定 NAS 目录</span>
          <span class="project-card-badge green">自定义路径</span>
        </div>
        <span class="project-card-subtitle">输入 NAS 绝对路径开启新工作区</span>
      </div>
      <svg class="project-card-chevron" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
        <polyline points="9 18 15 12 9 6"></polyline>
      </svg>
    </div>
  `;

  listEl.innerHTML = html + `<div id="new-remotes-container"></div>`;
  window.Phase4?.renderRemoteSshSection?.(document.getElementById("new-remotes-container"));

  listEl.querySelectorAll(".project-select-card").forEach(card => {
    card.addEventListener("click", async (e) => {
      if (e.target.closest("[data-project-menu]")) return;
      triggerHaptic("medium");
      closeNewSheet();
      const mode = card.getAttribute("data-mode");
      if (mode === "chat") {
        startDraftSession({ isPure: true, name: "新对话", path: "", uri: "", rawId: "outside-of-project" });
      } else if (mode === "custom") {
        const defaultPath = (projects && projects.length > 0 && projects[0].path) ? projects[0].path : "/home/user";
        const customPath = await window.AgyModal.prompt({
          title: typeof t === "function" ? t("自定义工作区目录") : "自定义工作区目录",
          label: typeof t === "function" ? t("工作区绝对路径") : "工作区绝对路径",
          placeholder: "/home/user/workspace",
          defaultValue: defaultPath,
          hint: typeof t === "function" ? t("例如 /home/user/projects 或 /Users/demo/code") : "例如 /home/user/projects 或 /Users/demo/code",
          confirmLabel: typeof t === "function" ? t("开启工作区") : "开启工作区",
          selectAll: true,
        });
        if (customPath && customPath.trim()) {
          const trimmed = customPath.trim();
          const folderName = trimmed.split("/").filter(Boolean).pop() || trimmed;
          startDraftSession({
            isPure: false,
            name: folderName,
            path: trimmed,
            uri: trimmed.startsWith("file://") ? trimmed : `file://${trimmed}`
          });
        }
      } else {
        const idx = parseInt(card.getAttribute("data-index"), 10);
        const p = projects[idx];
        if (p) {
          startDraftSession({
            isPure: false,
            name: p.name,
            path: p.path,
            uri: p.uri || p.path,
            rawId: p.rawId || (p.id !== p.path ? p.id : undefined)
          });
        }
      }
    });
  });
}

function startDraftSession(sessionInfo) {
  activeDraftSession = sessionInfo;
  activeCascadeId = null;
  hasUserManuallySelectedModel = false;
  if (typeof getFavoriteModel === "function") {
    activeModel = getFavoriteModel(1);
    try { localStorage.setItem("agy_active_model", activeModel); } catch (_) {}
    if (typeof updateModelSwitchUI === "function") updateModelSwitchUI();
  }
  navigateTo("#draft");
  // Synchronously focus inside user gesture call stack so mobile Safari opens keyboard immediately
  const chatInput = document.getElementById("chat-input");
  if (chatInput) {
    try { chatInput.focus(); } catch (_) {}
  }
}

function closeNewSheet() {
  window.Phase3?.resetNewSheetSubView?.();
  const sheet = document.getElementById("sheet-new");
  if (sheet) {
    if (window.AgySheet) window.AgySheet.close(sheet, { silent: true });
    else sheet.classList.add("hidden");
  }
}

function updateAuthUI() {
  const statusEl = document.getElementById("settings-auth-status");
  const deviceIdRow = document.getElementById("settings-device-id-row");
  const deviceIdEl = document.getElementById("settings-device-id");
  const btnUnpair = document.getElementById("btn-unpair-device");
  const paired = isDevicePaired();
  const devId = localStorage.getItem("agy_device_id");

  if (paired) {
    if (statusEl) {
      statusEl.textContent = "已配对";
      statusEl.className = "status-badge connected";
    }
    if (deviceIdRow) deviceIdRow.classList.remove("hidden");
    if (deviceIdEl) deviceIdEl.textContent = devId || "已绑定";
    if (btnUnpair) btnUnpair.classList.remove("hidden");
  } else {
    if (statusEl) {
      statusEl.textContent = "未配对";
      statusEl.className = "status-badge disconnected";
    }
    if (deviceIdRow) deviceIdRow.classList.add("hidden");
    if (btnUnpair) btnUnpair.classList.add("hidden");
  }
}

function parsePairingInput(raw) {
  raw = (raw || "").trim();
  if (!raw) return null;

  // Case 1: agy://pair?host=...&port=...&code=...
  if (raw.startsWith("agy://pair")) {
    try {
      const url = new URL(raw.replace("agy://", "http://"));
      const code = url.searchParams.get("code");
      if (code) return code;
    } catch (_) {
      const match = raw.match(/code=([a-zA-Z0-9]+)/);
      if (match) return match[1];
    }
  }

  return raw;
}

function getDeviceKey() {
  try {
    let k = localStorage.getItem("agy_device_key");
    if (!k) {
      k = (window.crypto && crypto.randomUUID) ? crypto.randomUUID() : (Date.now().toString(36) + Math.random().toString(36).slice(2) + Math.random().toString(36).slice(2));
      if (k.length < 16) k += "0000000000000000";
      localStorage.setItem("agy_device_key", k);
    }
    return k;
  } catch (_) {
    return "";
  }
}

async function pairWithCode(code) {
  const resp = await originalFetch("/api/v1/auth/pair", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      pairing_code: code,
      device_name: `Web Browser (${navigator.userAgent.includes("iPhone") ? "iPhone Safari" : "Desktop/PWA"})`,
      platform: "pwa",
      device_key: getDeviceKey()
    })
  });

  const data = await resp.json().catch(() => ({}));
  if (!resp.ok) {
    const serverMsg = String(data.error || "");
    if (/invalid or expired/i.test(serverMsg)) {
      throw new Error("配对码无效或已过期，请在电脑上重新生成配对二维码（mgy pair）");
    }
    throw new Error(serverMsg || `配对失败 (HTTP ${resp.status})`);
  }

  // C-1: Token is securely set as HttpOnly Cookie by the gateway response.
  // We only track pairing state and public device_id in localStorage.
  localStorage.setItem("agy_paired", "1");
  localStorage.setItem("agy_device_id", data.device_id);
  localStorage.removeItem("agy_device_token");
  updateAuthUI();
  return data;
}

function openPairingSheet(errorMsg = "") {
  const sheet = document.getElementById("sheet-pairing");
  const errEl = document.getElementById("pairing-error-msg");
  const inputEl = document.getElementById("input-pairing-code");
  if (errEl) {
    if (errorMsg) {
      errEl.textContent = errorMsg;
      errEl.classList.remove("hidden");
    } else {
      errEl.textContent = "";
      errEl.classList.add("hidden");
    }
  }
  if (inputEl) {
    if (!inputEl.value) {
      inputEl.value = "";
    }
    if (window.matchMedia && window.matchMedia("(pointer: fine)").matches) {
      setTimeout(() => inputEl.focus(), 150);
    }
  }
  if (sheet) {
    if (window.AgySheet) window.AgySheet.open(sheet);
    else sheet.classList.remove("hidden");
  }
}

function closePairingSheet() {
  const sheet = document.getElementById("sheet-pairing");
  if (sheet) {
    if (window.AgySheet) window.AgySheet.close(sheet);
    else sheet.classList.add("hidden");
  }
}

async function submitPairing() {
  const inputEl = document.getElementById("input-pairing-code");
  const errEl = document.getElementById("pairing-error-msg");
  const submitBtn = document.getElementById("btn-sheet-pairing-submit");
  const raw = inputEl ? inputEl.value : "";
  const code = parsePairingInput(raw);

  if (!code) {
    if (errEl) {
      errEl.textContent = "请输入有效的配对码或配对链接";
      errEl.classList.remove("hidden");
    }
    return;
  }

  if (submitBtn) submitBtn.disabled = true;
  if (errEl) errEl.classList.add("hidden");

  try {
    await pairWithCode(code);
    closePairingSheet();
    if (window.innerWidth >= 768) {
      setTimeout(() => {
        window.location.href = "/?view=desktop";
      }, 400);
      return;
    }
    loadConversations();
    checkGatewayStatus();
  } catch (err) {
    if (errEl) {
      errEl.textContent = err.message || "配对失败，请检查配对码是否过期或失效";
      errEl.classList.remove("hidden");
    }
  } finally {
    if (submitBtn) submitBtn.disabled = false;
  }
}

async function unpairDevice() {
  const confirmed = await window.AgyModal.confirm({
    title: typeof t === "function" ? t("解除设备配对？") : "解除设备配对？",
    message: typeof t === "function" ? t("解除后需重新输入配对码或扫码才可连接网关。") : "解除后需重新输入配对码或扫码才可连接网关。",
    confirmLabel: typeof t === "function" ? t("确认解除") : "确认解除",
    cancelLabel: typeof t === "function" ? t("取消") : "取消",
    danger: true,
  });
  if (confirmed) {
    try {
      await fetch("/api/v1/auth/logout", { method: "POST" });
    } catch (_) {
    } finally {
      localStorage.removeItem("agy_paired");
      localStorage.removeItem("agy_device_token");
      localStorage.removeItem("agy_device_id");
      document.cookie = "agy_dt=; Path=/; Expires=Thu, 01 Jan 1970 00:00:01 GMT;";
      if (typeof purgeAuthSessionData === "function") {
        await purgeAuthSessionData(true).catch(() => {});
      }
      if (activeCascadeId) {
        navigateTo("#");
      } else {
        updateAuthUI();
        loadConversations();
      }
    }
  }
}

let clearCacheConfirmTimer = 0;

async function clearWebCache() {
  const btn = document.getElementById("btn-clear-web-cache");
  // Avoid native confirm()/alert() modals: in iOS Home Screen Standalone PWAs,
  // dismissing UIAlertController can break WKContentView's software-keyboard responder.
  if (btn && btn.dataset.confirming !== "1") {
    triggerHaptic("light");
    btn.dataset.confirming = "1";
    btn.dataset.originalText = btn.textContent || "清空本地会话与文档缓存";
    btn.textContent = "再次点击确认清空缓存";
    clearTimeout(clearCacheConfirmTimer);
    clearCacheConfirmTimer = setTimeout(() => {
      delete btn.dataset.confirming;
      if (btn.dataset.originalText) btn.textContent = btn.dataset.originalText;
    }, 3500);
    return;
  }

  clearTimeout(clearCacheConfirmTimer);
  if (btn) {
    delete btn.dataset.confirming;
    btn.disabled = true;
    btn.textContent = "正在清理缓存...";
  }
  triggerHaptic("medium");

  sessionStepsCache = {};
  sessionStepsLRU.length = 0;
  currentTrajectories = {};
  discoveredProjects = [];
  mdContentCache.clear();
  if (typeof clearChatScrollBookmarks === "function") {
    clearChatScrollBookmarks();
  }

  try {
    const paired = localStorage.getItem("agy_paired");
    const deviceId = localStorage.getItem("agy_device_id");
    const deviceKey = localStorage.getItem("agy_device_key");
    const savedLang = localStorage.getItem("antigravity_language");
    const savedTheme = localStorage.getItem("antigravity_theme");
    localStorage.clear();
    if (deviceKey) localStorage.setItem("agy_device_key", deviceKey);
    if (paired) localStorage.setItem("agy_paired", paired);
    if (deviceId) localStorage.setItem("agy_device_id", deviceId);
    if (savedLang) localStorage.setItem("antigravity_language", savedLang);
    if (savedTheme) localStorage.setItem("antigravity_theme", savedTheme);
  } catch (_) {}

  try {
    await PersistentStepsCache.clearAll();
  } catch (_) {}

  try {
    if ("caches" in window) {
      const keys = await caches.keys();
      await Promise.all(keys.map((k) => caches.delete(k)));
    }
  } catch (_) {}

  try {
    if ("serviceWorker" in navigator) {
      const regs = await navigator.serviceWorker.getRegistrations();
      await Promise.all(regs.map((r) => r.unregister()));
    }
  } catch (_) {}

  if (btn) {
    btn.disabled = false;
    btn.textContent = "已清空缓存";
  }
  setTimeout(() => {
    if (btn && btn.dataset.originalText) btn.textContent = btn.dataset.originalText;
    closeSettingsSheet();
    loadConversations();
  }, 450);
}

function openSettingsSheet() {
  window.V233?.openSettingsSubpage?.(null);
  checkGatewayStatus();
  updateAuthUI();
  window.Phase3?.fetchGlobalPermissions?.();
  if (typeof loadModelCatalog === "function") loadModelCatalog(false);
  const sheet = document.getElementById("sheet-settings");
  if (sheet) {
    if (window.AgySheet) {
      window.AgySheet.open(sheet, { onClose: () => window.V233?.openSettingsSubpage?.(null) });
    } else {
      sheet.classList.remove("hidden");
    }
  }
}

function closeSettingsSheet() {
  window.V233?.openSettingsSubpage?.(null);
  const sheet = document.getElementById("sheet-settings");
  if (sheet) {
    if (window.AgySheet) window.AgySheet.close(sheet, { silent: true });
    else sheet.classList.add("hidden");
  }
}

async function createConversation() {
  const ws = document.getElementById("new-workspace").value.trim();
  const model = document.getElementById("new-model")?.value || activeModel;
  const prompt = document.getElementById("new-prompt").value.trim();

  if (!ws) {
    window.AgyModal?.notice(typeof t === "function" ? t("请选择或输入目标工作区路径") : "请选择或输入目标工作区路径");
    return;
  }

  if (!prompt) {
    window.AgyModal?.notice(typeof t === "function" ? t("请输入首条指令") : "请输入首条指令");
    return;
  }

  const createBtn = document.getElementById("btn-sheet-new-create");
  if (createBtn) {
    createBtn.textContent = "创建中...";
    createBtn.disabled = true;
  }

  try {
    const isPure = ws === "outside-of-project" || ws.toLowerCase() === "chat";
    const res = await fetch("/gateway/cascade/new", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        workspaceUri: isPure ? "" : ws,
        projectId: isPure ? "outside-of-project" : undefined,
        prompt: prompt,
        model: model || undefined
      })
    });

    const data = await res.json().catch(() => ({}));
    if (!res.ok || data.status === "error" || !data.cascadeId) {
      throw new Error(data.error || (!res.ok ? `创建会话失败 (HTTP ${res.status})` : "创建会话失败"));
    }

    const cascadeId = data.cascadeId;
    closeNewSheet();
    document.getElementById("new-prompt").value = "";
    navigateTo("#c=" + cascadeId);
    await loadConversations();
  } catch (err) {
    window.AgyModal?.notice(typeof t === "function" ? t("创建会话失败: " + err.message) : "创建会话失败: " + err.message, { tone: "error" });
  } finally {
    if (createBtn) {
      createBtn.textContent = "开始执行";
      createBtn.disabled = false;
    }
  }
}
