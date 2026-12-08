import Foundation

public struct GetAllCascadeTrajectoriesResponse: Codable, Sendable {
    public let trajectorySummaries: [String: TrajectorySummary]?
}

public struct TrajectorySummary: Codable, Sendable {
    public let summary: String?
    public let stepCount: Int?
    public let createdTime: String?
    public let lastModifiedTime: String?
    public let lastUserInputTime: String?
    public let completedTime: String?
    public let completedFirstViewedTime: String?
    public let trajectoryId: String?
    public let status: String?
    public let workspaces: [WorkspaceItem]?
    public let annotations: Annotations?
    public let trajectoryMetadata: TrajectoryMetadata?
    public let needsInput: Bool?
    public let hasError: Bool?
    public let errorMessage: String?
    public let parentConversationId: String?
    public let nestingDepth: Int?
    public let hasRunningTasks: Bool?
    public let runningTaskCount: Int?
    public let hasRunningSubagents: Bool?
    public let hasSwarm: Bool?
    public let swarmWorkingCount: Int?
    public let swarmTotalMembers: Int?
    public let notFullyIdle: Bool?
    public let backgroundTaskCount: Int?
    public let workspaceName: String?
    public let isScheduledTask: Bool?
    public let currentBranch: String?
    public let pullRequest: GitPullRequestItem?
    public let isSideQuestion: Bool?
    public let branchParentId: String?
    public let branchParentTitle: String?
    public let forkStepIndex: Int?
    
    public var isSubagent: Bool {
        if isSideQuestion == true {
            return false
        }
        if let parent = parentConversationId, !parent.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            return true
        }
        if let depth = nestingDepth, depth > 0 {
            return true
        }
        if let meta = trajectoryMetadata {
            if let parent = meta.parentConversationId, !parent.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                return true
            }
            if meta.isBattleModeFork == true {
                return true
            }
            if let depth = meta.nestingDepth, depth > 0 {
                return true
            }
            if meta.hasSubagentSpec == true {
                return true
            }
        }
        return false
    }
}

public struct WorkspaceItem: Codable, Sendable {
    public let workspaceFolderAbsoluteUri: String?
}

public struct Annotations: Codable, Sendable {
    public let title: String?
    public let lastUserViewTime: String?
    public let markedAsUnread: Bool?
    public let archived: Bool?
    public let pinned: Bool?
    public let starred: Bool?
}

public struct TrajectoryMetadata: Codable, Sendable {
    public let workspaceUris: [String]?
    public let projectId: String?
    public let createdAt: String?
    public let parentConversationId: String?
    public let rootConversationId: String?
    public let nestingDepth: Int?
    public let hasSubagentSpec: Bool?
    public let isBattleModeFork: Bool?
    
    enum CodingKeys: String, CodingKey {
        case workspaceUris
        case projectId
        case createdAt
        case parentConversationId
        case rootConversationId
        case nestingDepth
        case subagentSpec
        case agentScript
        case isBattleModeFork
    }
    
    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        self.workspaceUris = try container.decodeIfPresent([String].self, forKey: .workspaceUris)
        self.projectId = try container.decodeIfPresent(String.self, forKey: .projectId)
        self.createdAt = try container.decodeIfPresent(String.self, forKey: .createdAt)
        self.parentConversationId = try container.decodeIfPresent(String.self, forKey: .parentConversationId)
        self.rootConversationId = try container.decodeIfPresent(String.self, forKey: .rootConversationId)
        self.nestingDepth = try container.decodeIfPresent(Int.self, forKey: .nestingDepth)
        self.isBattleModeFork = try container.decodeIfPresent(Bool.self, forKey: .isBattleModeFork)
        
        let hasSpec = container.contains(.subagentSpec)
        let hasScript = container.contains(.agentScript)
        self.hasSubagentSpec = hasSpec || hasScript
    }
    
    public func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encodeIfPresent(workspaceUris, forKey: .workspaceUris)
        try container.encodeIfPresent(projectId, forKey: .projectId)
        try container.encodeIfPresent(createdAt, forKey: .createdAt)
        try container.encodeIfPresent(parentConversationId, forKey: .parentConversationId)
        try container.encodeIfPresent(rootConversationId, forKey: .rootConversationId)
        try container.encodeIfPresent(nestingDepth, forKey: .nestingDepth)
        try container.encodeIfPresent(isBattleModeFork, forKey: .isBattleModeFork)
    }
    
    public init(
        workspaceUris: [String]? = nil,
        projectId: String? = nil,
        createdAt: String? = nil,
        parentConversationId: String? = nil,
        rootConversationId: String? = nil,
        nestingDepth: Int? = nil,
        hasSubagentSpec: Bool? = nil,
        isBattleModeFork: Bool? = nil
    ) {
        self.workspaceUris = workspaceUris
        self.projectId = projectId
        self.createdAt = createdAt
        self.parentConversationId = parentConversationId
        self.rootConversationId = rootConversationId
        self.nestingDepth = nestingDepth
        self.hasSubagentSpec = hasSubagentSpec
        self.isBattleModeFork = isBattleModeFork
    }
}

public struct ConversationItem: Identifiable, Hashable, Sendable, Codable {
    public let id: String
    public let title: String
    public let status: ConversationStatus
    public let stepCount: Int
    public let workspaceName: String
    public let projectId: String?
    public let isScheduledTask: Bool
    public let createdAt: Date?
    public let lastModified: Date?
    public let lastUserInputTime: String?
    public let completedTime: String?
    public let completedFirstViewedTime: String?
    public let isSubagent: Bool
    public let isUnread: Bool
    public let markedAsUnread: Bool
    public let lastUserViewTime: Date?
    public let draftProject: ProjectItem?
    public let parentConversationId: String?
    public let nestingDepth: Int
    public let isPinned: Bool
    public let isArchived: Bool
    public let isStarred: Bool
    public let hasRunningTasks: Bool
    public let hasRunningSubagents: Bool
    public let hasSwarm: Bool
    public let swarmWorkingCount: Int
    public let swarmTotalMembers: Int
    public let currentBranch: String?
    public let pullRequest: GitPullRequestItem?
    public let isSideQuestion: Bool
    public let branchParentId: String?
    public let branchParentTitle: String?
    public let forkStepIndex: Int?
    
    public var isDraft: Bool {
        id.hasPrefix("local_draft_") || id.hasPrefix("draft_") || draftProject != nil
    }
    
    public var isPureChat: Bool {
        workspaceName == "Chat" || workspaceName.isEmpty || draftProject?.isPureChat == true
    }

    public var isWorking: Bool {
        status.isRunning || hasRunningTasks
    }

    public var isSwarmWorking: Bool {
        hasSwarm && (swarmWorkingCount > 0 || status.isRunning)
    }

    public static func parseRFC3339Date(_ raw: String?) -> Date? {
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !trimmed.isEmpty else {
            return nil
        }
        let withFrac = Date.ISO8601FormatStyle(includingFractionalSeconds: true)
        if let date = try? withFrac.parse(trimmed) {
            return date
        }
        let basic = Date.ISO8601FormatStyle(includingFractionalSeconds: false)
        return try? basic.parse(trimmed)
    }

    public static func parseRFC3339EpochMs(_ raw: String?) -> Int64? {
        guard let date = parseRFC3339Date(raw) else { return nil }
        return Int64((date.timeIntervalSince1970 * 1000.0).rounded())
    }

    public var lastUserInputDate: Date? {
        Self.parseRFC3339Date(lastUserInputTime)
    }

    public var completedDate: Date? {
        Self.parseRFC3339Date(completedTime)
    }

    public var lastUserInputEpochMs: Int64? {
        Self.parseRFC3339EpochMs(lastUserInputTime)
    }

    public var completedEpochMs: Int64? {
        Self.parseRFC3339EpochMs(completedTime)
    }

    public var completedFirstViewedEpochMs: Int64? {
        Self.parseRFC3339EpochMs(completedFirstViewedTime)
    }

    public var createdEpochMs: Int64? {
        createdAt.map { Int64(($0.timeIntervalSince1970 * 1000.0).rounded()) }
    }

    public var lastModifiedEpochMs: Int64? {
        lastModified.map { Int64(($0.timeIntervalSince1970 * 1000.0).rounded()) }
    }

    /// 四端统一「进行中」任务判定：待审批/待输入，或非错误态下的运行中/后台任务/活跃子代理/活跃蜂群。
    public var isInProgressTask: Bool {
        if status.needsAction { return true }
        if status.isError { return false }
        return status.isRunning || hasRunningTasks || hasRunningSubagents || swarmWorkingCount > 0
    }

    /// 四端统一「已完成（未查看）」任务判定：非进行中、非归档、非子代理、非旁路提问、非草稿且未读。
    public var isCompletedUnreadTask: Bool {
        !isSubagent && !isSideQuestion && !isArchived && !isDraft && !isInProgressTask && isUnread
    }

    /// 四端统一「任务 -> 已完成」展示状态（支持点击后延时消失 / 立即消失 / 不自动消失）。
    public enum CompletedTaskDisplayState: Equatable, Sendable {
        case hidden
        case unread
        case readRetained
    }

    /// 跨端统一的已完成任务显示判定公式：
    /// - 未读已完成 (`markedAsUnread || lastModMs > effectiveViewMs`) -> `.unread`（带未读蓝点）
    /// - 已读已完成 (`!markedAsUnread && effectiveViewMs > 0 && effectiveViewMs >= lastModMs`):
    ///   - `isRecentCompletion = clickedCompletedAt[id] != nil || (lastModMs > 0 && (effectiveViewMs - lastModMs) <= 24h)`
    ///   - `dismissMinutes == 0` -> `.hidden`
    ///   - `dismissMinutes > 0` -> `isRecentCompletion && (nowMs - effectiveViewMs) < dismissMinutes * 60_000` -> `.readRetained`（无蓝点）
    ///   - `dismissMinutes < 0` -> `isRecentCompletion` -> `.readRetained`（无蓝点）
    public func completedTaskDisplayState(
        dismissMinutes: Int,
        nowMs: Int64,
        clickedCompletedAtMs: Int64?,
        localViewDate: Date? = nil
    ) -> CompletedTaskDisplayState {
        guard !isSubagent && !isSideQuestion && !isArchived && !isDraft && !isInProgressTask else {
            return .hidden
        }
        let lastModMs: Int64 = lastModified.map { Int64(($0.timeIntervalSince1970 * 1000.0).rounded()) } ?? 0
        let completionRefMs: Int64 = completedEpochMs ?? lastModMs
        let serverViewMs: Int64 = lastUserViewTime.map { Int64(($0.timeIntervalSince1970 * 1000.0).rounded()) } ?? 0
        let resolvedLocalView = localViewDate ?? CacheManager.shared.getLastViewDate(for: id)
        let localViewMs: Int64 = resolvedLocalView.map { Int64(($0.timeIntervalSince1970 * 1000.0).rounded()) } ?? 0
        let rawClickMs: Int64 = clickedCompletedAtMs ?? 0
        let effectiveViewMs: Int64 = max(serverViewMs, max(localViewMs, rawClickMs))

        if markedAsUnread || (lastModMs > 0 && lastModMs > effectiveViewMs) || (effectiveViewMs == 0 && isUnread) {
            return .unread
        }

        guard effectiveViewMs > 0 && effectiveViewMs >= lastModMs else {
            return .hidden
        }

        if dismissMinutes == 0 {
            return .hidden
        }

        let toleranceMs: Int64 = 5_000
        let coldStartAutoViewGraceMs: Int64 = 10 * 60 * 1000
        let dayMs: Int64 = 24 * 3600 * 1000
        let serverFirstViewedMs: Int64 = completedFirstViewedEpochMs ?? 0
        let lockedClickMs: Int64 = (rawClickMs > 0 && (completionRefMs <= 0 || rawClickMs + toleranceMs >= completionRefMs)) ? rawClickMs : 0

        if dismissMinutes < 0 {
            let isRecentForNeverDismiss = (lockedClickMs > 0) ||
                (serverFirstViewedMs > 0 && (completionRefMs <= 0 || (serverFirstViewedMs - completionRefMs) <= dayMs)) ||
                (completionRefMs > 0 && effectiveViewMs >= completionRefMs && (effectiveViewMs - completionRefMs) <= dayMs)
            return isRecentForNeverDismiss ? .readRetained : .hidden
        }

        let anchorViewMs: Int64
        if serverFirstViewedMs > 0 {
            anchorViewMs = serverFirstViewedMs
        } else if lockedClickMs > 0 {
            anchorViewMs = lockedClickMs
        } else if completionRefMs > 0 && effectiveViewMs >= completionRefMs && (effectiveViewMs - completionRefMs) <= coldStartAutoViewGraceMs {
            anchorViewMs = effectiveViewMs
        } else {
            return .hidden
        }

        let elapsedMs = max(0, nowMs - anchorViewMs)
        let windowMs = Int64(dismissMinutes) * 60_000
        return elapsedMs < windowMs ? .readRetained : .hidden
    }
    
    enum CodingKeys: String, CodingKey {
        case id
        case title
        case status
        case stepCount
        case workspaceName
        case projectId
        case isScheduledTask
        case createdAt
        case lastModified
        case lastUserInputTime
        case completedTime
        case completedFirstViewedTime
        case isSubagent
        case isUnread
        case markedAsUnread
        case lastUserViewTime
        case draftProject
        case parentConversationId
        case nestingDepth
        case isPinned
        case isArchived
        case isStarred
        case hasRunningTasks
        case hasRunningSubagents
        case hasSwarm
        case swarmWorkingCount
        case swarmTotalMembers
        case currentBranch
        case pullRequest
        case isSideQuestion
        case branchParentId
        case branchParentTitle
        case forkStepIndex
    }
    
    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        self.id = try container.decode(String.self, forKey: .id)
        self.title = try container.decode(String.self, forKey: .title)
        self.status = try container.decodeIfPresent(ConversationStatus.self, forKey: .status) ?? .unknown
        self.stepCount = try container.decodeIfPresent(Int.self, forKey: .stepCount) ?? 0
        self.workspaceName = try container.decodeIfPresent(String.self, forKey: .workspaceName) ?? "Chat"
        self.projectId = try container.decodeIfPresent(String.self, forKey: .projectId)
        self.isScheduledTask = try container.decodeIfPresent(Bool.self, forKey: .isScheduledTask) ?? false
        self.createdAt = try container.decodeIfPresent(Date.self, forKey: .createdAt)
        self.lastModified = try container.decodeIfPresent(Date.self, forKey: .lastModified)
        self.lastUserInputTime = try container.decodeIfPresent(String.self, forKey: .lastUserInputTime)
        self.completedTime = try container.decodeIfPresent(String.self, forKey: .completedTime)
        self.completedFirstViewedTime = try container.decodeIfPresent(String.self, forKey: .completedFirstViewedTime)
        self.isSubagent = try container.decodeIfPresent(Bool.self, forKey: .isSubagent) ?? false
        self.isUnread = try container.decodeIfPresent(Bool.self, forKey: .isUnread) ?? false
        self.markedAsUnread = try container.decodeIfPresent(Bool.self, forKey: .markedAsUnread) ?? false
        self.lastUserViewTime = try container.decodeIfPresent(Date.self, forKey: .lastUserViewTime)
        self.draftProject = try container.decodeIfPresent(ProjectItem.self, forKey: .draftProject)
        self.parentConversationId = try container.decodeIfPresent(String.self, forKey: .parentConversationId)
        self.nestingDepth = try container.decodeIfPresent(Int.self, forKey: .nestingDepth) ?? 0
        let decodedSideQuestion = try container.decodeIfPresent(Bool.self, forKey: .isSideQuestion) ?? false
        self.isPinned = decodedSideQuestion ? false : (try container.decodeIfPresent(Bool.self, forKey: .isPinned) ?? false)
        self.isArchived = decodedSideQuestion ? false : (try container.decodeIfPresent(Bool.self, forKey: .isArchived) ?? false)
        self.isStarred = try container.decodeIfPresent(Bool.self, forKey: .isStarred) ?? false
        self.hasRunningTasks = try container.decodeIfPresent(Bool.self, forKey: .hasRunningTasks) ?? false
        self.hasRunningSubagents = try container.decodeIfPresent(Bool.self, forKey: .hasRunningSubagents) ?? false
        self.hasSwarm = try container.decodeIfPresent(Bool.self, forKey: .hasSwarm) ?? false
        self.swarmWorkingCount = try container.decodeIfPresent(Int.self, forKey: .swarmWorkingCount) ?? 0
        self.swarmTotalMembers = try container.decodeIfPresent(Int.self, forKey: .swarmTotalMembers) ?? 0
        self.currentBranch = try container.decodeIfPresent(String.self, forKey: .currentBranch)
        self.pullRequest = try container.decodeIfPresent(GitPullRequestItem.self, forKey: .pullRequest)
        self.isSideQuestion = decodedSideQuestion
        self.branchParentId = try container.decodeIfPresent(String.self, forKey: .branchParentId)
        self.branchParentTitle = try container.decodeIfPresent(String.self, forKey: .branchParentTitle)
        self.forkStepIndex = try container.decodeIfPresent(Int.self, forKey: .forkStepIndex)
    }
    
    public func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(id, forKey: .id)
        try container.encode(title, forKey: .title)
        try container.encode(status, forKey: .status)
        try container.encode(stepCount, forKey: .stepCount)
        try container.encode(workspaceName, forKey: .workspaceName)
        try container.encodeIfPresent(projectId, forKey: .projectId)
        if isScheduledTask { try container.encode(isScheduledTask, forKey: .isScheduledTask) }
        try container.encodeIfPresent(createdAt, forKey: .createdAt)
        try container.encodeIfPresent(lastModified, forKey: .lastModified)
        try container.encodeIfPresent(lastUserInputTime, forKey: .lastUserInputTime)
        try container.encodeIfPresent(completedTime, forKey: .completedTime)
        try container.encodeIfPresent(completedFirstViewedTime, forKey: .completedFirstViewedTime)
        try container.encode(isSubagent, forKey: .isSubagent)
        try container.encode(isUnread, forKey: .isUnread)
        if markedAsUnread { try container.encode(markedAsUnread, forKey: .markedAsUnread) }
        try container.encodeIfPresent(lastUserViewTime, forKey: .lastUserViewTime)
        try container.encodeIfPresent(draftProject, forKey: .draftProject)
        try container.encodeIfPresent(parentConversationId, forKey: .parentConversationId)
        try container.encode(nestingDepth, forKey: .nestingDepth)
        try container.encode(isPinned, forKey: .isPinned)
        if isArchived { try container.encode(isArchived, forKey: .isArchived) }
        if isStarred { try container.encode(isStarred, forKey: .isStarred) }
        try container.encode(hasRunningTasks, forKey: .hasRunningTasks)
        try container.encode(hasRunningSubagents, forKey: .hasRunningSubagents)
        if hasSwarm { try container.encode(hasSwarm, forKey: .hasSwarm) }
        if swarmWorkingCount > 0 { try container.encode(swarmWorkingCount, forKey: .swarmWorkingCount) }
        if swarmTotalMembers > 0 { try container.encode(swarmTotalMembers, forKey: .swarmTotalMembers) }
        try container.encodeIfPresent(currentBranch, forKey: .currentBranch)
        try container.encodeIfPresent(pullRequest, forKey: .pullRequest)
        if isSideQuestion { try container.encode(isSideQuestion, forKey: .isSideQuestion) }
        try container.encodeIfPresent(branchParentId, forKey: .branchParentId)
        try container.encodeIfPresent(branchParentTitle, forKey: .branchParentTitle)
        try container.encodeIfPresent(forkStepIndex, forKey: .forkStepIndex)
    }
    
    public enum ConversationStatus: String, Sendable, Codable {
        case running = "RUNNING"
        case action = "ACTION"
        case idle = "IDLE"
        case unknown = "UNKNOWN"
        case error = "ERROR"
        
        public var isRunning: Bool {
            self == .running
        }
        
        public var needsAction: Bool {
            self == .action
        }
        
        public var isError: Bool {
            self == .error
        }
    }
    
    public func withTitle(_ newTitle: String) -> ConversationItem {
        ConversationItem(
            id: self.id,
            title: newTitle,
            status: self.status,
            stepCount: self.stepCount,
            workspaceName: self.workspaceName,
            projectId: self.projectId,
            isScheduledTask: self.isScheduledTask,
            createdAt: self.createdAt,
            lastModified: self.lastModified,
            lastUserInputTime: self.lastUserInputTime,
            completedTime: self.completedTime,
            completedFirstViewedTime: self.completedFirstViewedTime,
            isSubagent: self.isSubagent,
            isUnread: self.isUnread,
            markedAsUnread: self.markedAsUnread,
            lastUserViewTime: self.lastUserViewTime,
            draftProject: self.draftProject,
            parentConversationId: self.parentConversationId,
            nestingDepth: self.nestingDepth,
            isPinned: self.isPinned,
            isArchived: self.isArchived,
            isStarred: self.isStarred,
            hasRunningTasks: self.hasRunningTasks,
            hasRunningSubagents: self.hasRunningSubagents,
            hasSwarm: self.hasSwarm,
            swarmWorkingCount: self.swarmWorkingCount,
            swarmTotalMembers: self.swarmTotalMembers,
            currentBranch: self.currentBranch,
            pullRequest: self.pullRequest,
            isSideQuestion: self.isSideQuestion,
            branchParentId: self.branchParentId,
            branchParentTitle: self.branchParentTitle,
            forkStepIndex: self.forkStepIndex
        )
    }

    public func withPinned(_ pinned: Bool) -> ConversationItem {
        ConversationItem(
            id: self.id,
            title: self.title,
            status: self.status,
            stepCount: self.stepCount,
            workspaceName: self.workspaceName,
            projectId: self.projectId,
            isScheduledTask: self.isScheduledTask,
            createdAt: self.createdAt,
            lastModified: self.lastModified,
            lastUserInputTime: self.lastUserInputTime,
            completedTime: self.completedTime,
            completedFirstViewedTime: self.completedFirstViewedTime,
            isSubagent: self.isSubagent,
            isUnread: self.isUnread,
            markedAsUnread: self.markedAsUnread,
            lastUserViewTime: self.lastUserViewTime,
            draftProject: self.draftProject,
            parentConversationId: self.parentConversationId,
            nestingDepth: self.nestingDepth,
            isPinned: self.isSideQuestion ? false : pinned,
            isArchived: self.isArchived,
            isStarred: self.isStarred,
            hasRunningTasks: self.hasRunningTasks,
            hasRunningSubagents: self.hasRunningSubagents,
            hasSwarm: self.hasSwarm,
            swarmWorkingCount: self.swarmWorkingCount,
            swarmTotalMembers: self.swarmTotalMembers,
            currentBranch: self.currentBranch,
            pullRequest: self.pullRequest,
            isSideQuestion: self.isSideQuestion,
            branchParentId: self.branchParentId,
            branchParentTitle: self.branchParentTitle,
            forkStepIndex: self.forkStepIndex
        )
    }

    public func withArchived(_ archived: Bool) -> ConversationItem {
        let effectiveArchived = self.isSideQuestion ? false : archived
        return ConversationItem(
            id: self.id,
            title: self.title,
            status: self.status,
            stepCount: self.stepCount,
            workspaceName: self.workspaceName,
            projectId: self.projectId,
            isScheduledTask: self.isScheduledTask,
            createdAt: self.createdAt,
            lastModified: self.lastModified,
            lastUserInputTime: self.lastUserInputTime,
            completedTime: self.completedTime,
            completedFirstViewedTime: self.completedFirstViewedTime,
            isSubagent: self.isSubagent,
            isUnread: effectiveArchived ? false : self.isUnread,
            markedAsUnread: effectiveArchived ? false : self.markedAsUnread,
            lastUserViewTime: self.lastUserViewTime,
            draftProject: self.draftProject,
            parentConversationId: self.parentConversationId,
            nestingDepth: self.nestingDepth,
            isPinned: self.isPinned,
            isArchived: effectiveArchived,
            isStarred: self.isStarred,
            hasRunningTasks: self.hasRunningTasks,
            hasRunningSubagents: self.hasRunningSubagents,
            hasSwarm: self.hasSwarm,
            swarmWorkingCount: self.swarmWorkingCount,
            swarmTotalMembers: self.swarmTotalMembers,
            currentBranch: self.currentBranch,
            pullRequest: self.pullRequest,
            isSideQuestion: self.isSideQuestion,
            branchParentId: self.branchParentId,
            branchParentTitle: self.branchParentTitle,
            forkStepIndex: self.forkStepIndex
        )
    }

    public func withStarred(_ starred: Bool) -> ConversationItem {
        ConversationItem(
            id: self.id,
            title: self.title,
            status: self.status,
            stepCount: self.stepCount,
            workspaceName: self.workspaceName,
            projectId: self.projectId,
            isScheduledTask: self.isScheduledTask,
            createdAt: self.createdAt,
            lastModified: self.lastModified,
            lastUserInputTime: self.lastUserInputTime,
            completedTime: self.completedTime,
            completedFirstViewedTime: self.completedFirstViewedTime,
            isSubagent: self.isSubagent,
            isUnread: self.isUnread,
            markedAsUnread: self.markedAsUnread,
            lastUserViewTime: self.lastUserViewTime,
            draftProject: self.draftProject,
            parentConversationId: self.parentConversationId,
            nestingDepth: self.nestingDepth,
            isPinned: self.isPinned,
            isArchived: self.isArchived,
            isStarred: starred,
            hasRunningTasks: self.hasRunningTasks,
            hasRunningSubagents: self.hasRunningSubagents,
            hasSwarm: self.hasSwarm,
            swarmWorkingCount: self.swarmWorkingCount,
            swarmTotalMembers: self.swarmTotalMembers,
            currentBranch: self.currentBranch,
            pullRequest: self.pullRequest,
            isSideQuestion: self.isSideQuestion,
            branchParentId: self.branchParentId,
            branchParentTitle: self.branchParentTitle,
            forkStepIndex: self.forkStepIndex
        )
    }

    public func withUnread(_ unread: Bool) -> ConversationItem {
        ConversationItem(
            id: self.id,
            title: self.title,
            status: self.status,
            stepCount: self.stepCount,
            workspaceName: self.workspaceName,
            projectId: self.projectId,
            isScheduledTask: self.isScheduledTask,
            createdAt: self.createdAt,
            lastModified: self.lastModified,
            lastUserInputTime: self.lastUserInputTime,
            completedTime: self.completedTime,
            completedFirstViewedTime: self.completedFirstViewedTime,
            isSubagent: self.isSubagent,
            isUnread: unread,
            markedAsUnread: unread ? self.markedAsUnread : false,
            lastUserViewTime: self.lastUserViewTime,
            draftProject: self.draftProject,
            parentConversationId: self.parentConversationId,
            nestingDepth: self.nestingDepth,
            isPinned: self.isPinned,
            isArchived: self.isArchived,
            isStarred: self.isStarred,
            hasRunningTasks: self.hasRunningTasks,
            hasRunningSubagents: self.hasRunningSubagents,
            hasSwarm: self.hasSwarm,
            swarmWorkingCount: self.swarmWorkingCount,
            swarmTotalMembers: self.swarmTotalMembers,
            currentBranch: self.currentBranch,
            pullRequest: self.pullRequest,
            isSideQuestion: self.isSideQuestion,
            branchParentId: self.branchParentId,
            branchParentTitle: self.branchParentTitle,
            forkStepIndex: self.forkStepIndex
        )
    }

    public func withMarkedRead(at viewedAt: Date) -> ConversationItem {
        let resolvedView = [self.lastUserViewTime, viewedAt].compactMap { $0 }.max() ?? viewedAt
        return ConversationItem(
            id: self.id,
            title: self.title,
            status: self.status,
            stepCount: self.stepCount,
            workspaceName: self.workspaceName,
            projectId: self.projectId,
            isScheduledTask: self.isScheduledTask,
            createdAt: self.createdAt,
            lastModified: self.lastModified,
            lastUserInputTime: self.lastUserInputTime,
            completedTime: self.completedTime,
            completedFirstViewedTime: self.completedFirstViewedTime,
            isSubagent: self.isSubagent,
            isUnread: false,
            markedAsUnread: false,
            lastUserViewTime: resolvedView,
            draftProject: self.draftProject,
            parentConversationId: self.parentConversationId,
            nestingDepth: self.nestingDepth,
            isPinned: self.isPinned,
            isArchived: self.isArchived,
            isStarred: self.isStarred,
            hasRunningTasks: self.hasRunningTasks,
            hasRunningSubagents: self.hasRunningSubagents,
            hasSwarm: self.hasSwarm,
            swarmWorkingCount: self.swarmWorkingCount,
            swarmTotalMembers: self.swarmTotalMembers,
            currentBranch: self.currentBranch,
            pullRequest: self.pullRequest,
            isSideQuestion: self.isSideQuestion,
            branchParentId: self.branchParentId,
            branchParentTitle: self.branchParentTitle,
            forkStepIndex: self.forkStepIndex
        )
    }

    public func withWorkspace(name: String, projectId: String?) -> ConversationItem {
        let trimmed = name.trimmingCharacters(in: .whitespacesAndNewlines)
        let resolvedName = trimmed.isEmpty ? "Chat" : trimmed
        let trimmedPid = projectId?.trimmingCharacters(in: .whitespacesAndNewlines)
        let resolvedPid = (trimmedPid?.isEmpty == false) ? trimmedPid : nil
        return ConversationItem(
            id: self.id,
            title: self.title,
            status: self.status,
            stepCount: self.stepCount,
            workspaceName: resolvedName,
            projectId: resolvedPid,
            isScheduledTask: self.isScheduledTask,
            createdAt: self.createdAt,
            lastModified: self.lastModified,
            lastUserInputTime: self.lastUserInputTime,
            completedTime: self.completedTime,
            completedFirstViewedTime: self.completedFirstViewedTime,
            isSubagent: self.isSubagent,
            isUnread: self.isUnread,
            markedAsUnread: self.markedAsUnread,
            lastUserViewTime: self.lastUserViewTime,
            draftProject: self.draftProject,
            parentConversationId: self.parentConversationId,
            nestingDepth: self.nestingDepth,
            isPinned: self.isPinned,
            isArchived: self.isArchived,
            isStarred: self.isStarred,
            hasRunningTasks: self.hasRunningTasks,
            hasRunningSubagents: self.hasRunningSubagents,
            hasSwarm: self.hasSwarm,
            swarmWorkingCount: self.swarmWorkingCount,
            swarmTotalMembers: self.swarmTotalMembers,
            currentBranch: self.currentBranch,
            pullRequest: self.pullRequest,
            isSideQuestion: self.isSideQuestion,
            branchParentId: self.branchParentId,
            branchParentTitle: self.branchParentTitle,
            forkStepIndex: self.forkStepIndex
        )
    }
    
    public static func sanitizeTitle(_ raw: String) -> String {
        let s = raw.replacingOccurrences(of: "<[^>]+>", with: "", options: .regularExpression)
            .trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
        if let firstLine = s.components(separatedBy: CharacterSet.newlines).first(where: { !$0.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).isEmpty }) {
            let trimmed = firstLine.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
            if trimmed.count > 36 {
                return String(trimmed.prefix(36)) + "..."
            }
            return trimmed
        }
        return String(localized: "未命名会话")
    }

    public init(id: String, summary: TrajectorySummary) {
        self.id = id
        self.draftProject = nil
        
        var resolvedTitle = ""
        if let t = summary.annotations?.title?.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines), !t.isEmpty && t != "未命名会话" {
            resolvedTitle = ConversationItem.sanitizeTitle(t)
        } else if let s = summary.summary?.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines), !s.isEmpty && s != "未命名会话" {
            resolvedTitle = ConversationItem.sanitizeTitle(s)
        } else {
            if let cached = CacheManager.shared.loadSession(for: id) {
                if let t = cached.title?.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines), !t.isEmpty && t != "未命名会话" {
                    resolvedTitle = ConversationItem.sanitizeTitle(t)
                } else if let firstUserMsg = cached.messages.first(where: { $0.isUser }),
                          let prompt = firstUserMsg.content.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).components(separatedBy: CharacterSet.newlines).first(where: { !$0.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).isEmpty }) {
                    resolvedTitle = ConversationItem.sanitizeTitle(prompt)
                }
            }
        }
        let untitledLocalized = String(localized: "未命名会话")
        self.title = (resolvedTitle.isEmpty || resolvedTitle == untitledLocalized) ? untitledLocalized : resolvedTitle
        
        self.hasRunningTasks = summary.hasRunningTasks == true ||
            (summary.runningTaskCount ?? 0) > 0 ||
            (summary.backgroundTaskCount ?? 0) > 0 ||
            summary.notFullyIdle == true
        self.hasRunningSubagents = summary.hasRunningSubagents == true
        self.hasSwarm = summary.hasSwarm == true
        self.swarmWorkingCount = max(0, summary.swarmWorkingCount ?? 0)
        self.swarmTotalMembers = max(0, summary.swarmTotalMembers ?? 0)
        
        let upperStatus = (summary.status ?? "").uppercased()
        if summary.needsInput == true || upperStatus.contains("WAITING") {
            self.status = .action
        } else if summary.hasError == true || upperStatus == "CASCADE_RUN_STATUS_ERROR" {
            self.status = .error
        } else if upperStatus == "CASCADE_RUN_STATUS_RUNNING" || self.hasRunningSubagents || self.swarmWorkingCount > 0 {
            self.status = .running
        } else if upperStatus == "CASCADE_RUN_STATUS_IDLE" {
            self.status = .idle
        } else {
            self.status = .unknown
        }
        
        self.stepCount = summary.stepCount ?? 0
        
        let rawProjectId = summary.trajectoryMetadata?.projectId?.trimmingCharacters(in: .whitespacesAndNewlines)
        self.projectId = (rawProjectId?.isEmpty == false) ? rawProjectId : nil

        let wsUri = summary.trajectoryMetadata?.workspaceUris?.first
            ?? summary.workspaces?.first?.workspaceFolderAbsoluteUri
            ?? ""
        let parts = wsUri.split(separator: "/").filter { !$0.isEmpty }
        if rawProjectId == "outside-of-project" && wsUri.isEmpty {
            self.workspaceName = "Chat"
        } else if let explicitWsName = summary.workspaceName?.trimmingCharacters(in: .whitespacesAndNewlines),
           !explicitWsName.isEmpty {
            self.workspaceName = explicitWsName
        } else {
            self.workspaceName = parts.last.map(String.init) ?? "Chat"
        }
        self.isScheduledTask = summary.isScheduledTask == true
        
        self.lastModified = Self.parseRFC3339Date(summary.lastModifiedTime)
        let rawCreated = summary.createdTime ?? summary.trajectoryMetadata?.createdAt
        self.createdAt = Self.parseRFC3339Date(rawCreated)
        let trimmedInput = summary.lastUserInputTime?.trimmingCharacters(in: .whitespacesAndNewlines)
        self.lastUserInputTime = (trimmedInput?.isEmpty == false) ? trimmedInput : nil
        let trimmedCompleted = summary.completedTime?.trimmingCharacters(in: .whitespacesAndNewlines)
        self.completedTime = (trimmedCompleted?.isEmpty == false) ? trimmedCompleted : nil
        let trimmedFirstViewed = summary.completedFirstViewedTime?.trimmingCharacters(in: .whitespacesAndNewlines)
        self.completedFirstViewedTime = (trimmedFirstViewed?.isEmpty == false) ? trimmedFirstViewed : nil
        
        self.isSubagent = summary.isSubagent
        
        let isSideQ = summary.isSideQuestion == true
        let effectiveArchived = isSideQ ? false : (summary.annotations?.archived == true)
        
        // 未读状态计算：排除进行中（运行中/待审批/后台任务/活跃子代理/活跃蜂群）及归档会话
        let serverViewDate = Self.parseRFC3339Date(summary.annotations?.lastUserViewTime)
        self.lastUserViewTime = serverViewDate
        let rawMarkedAsUnread = summary.annotations?.markedAsUnread == true
        self.markedAsUnread = effectiveArchived ? false : rawMarkedAsUnread

        let isInProgress = self.status.needsAction ||
            (!self.status.isError && (self.status.isRunning || self.hasRunningTasks || self.hasRunningSubagents || self.swarmWorkingCount > 0))
        var unread = false
        if !isInProgress && !effectiveArchived {
            if rawMarkedAsUnread {
                unread = true
            } else if let modDate = self.lastModified {
                let localViewDate = CacheManager.shared.getLastViewDate(for: id)
                let effectiveDate = [serverViewDate, localViewDate].compactMap { $0 }.max()
                if let eff = effectiveDate {
                    unread = modDate > eff
                } else {
                    unread = true
                }
            }
        }
        self.isUnread = unread
        self.parentConversationId = summary.parentConversationId ?? summary.trajectoryMetadata?.parentConversationId
        self.nestingDepth = summary.nestingDepth ?? summary.trajectoryMetadata?.nestingDepth ?? 0
        if isSideQ {
            self.isPinned = false
        } else if let serverPinned = summary.annotations?.pinned {
            self.isPinned = serverPinned
            CacheManager.shared.setPinned(cascadeId: id, pinned: serverPinned)
        } else {
            self.isPinned = CacheManager.shared.isPinned(cascadeId: id)
        }
        self.isArchived = effectiveArchived
        self.isStarred = summary.annotations?.starred == true
        self.currentBranch = summary.currentBranch
        self.pullRequest = summary.pullRequest
        self.isSideQuestion = isSideQ
        self.branchParentId = summary.branchParentId
        self.branchParentTitle = summary.branchParentTitle
        self.forkStepIndex = summary.forkStepIndex
    }
    
    public init(
        id: String,
        title: String,
        status: ConversationStatus = .idle,
        stepCount: Int = 0,
        workspaceName: String = "workspace",
        projectId: String? = nil,
        isScheduledTask: Bool = false,
        createdAt: Date? = nil,
        lastModified: Date? = Date(),
        lastUserInputTime: String? = nil,
        completedTime: String? = nil,
        completedFirstViewedTime: String? = nil,
        isSubagent: Bool = false,
        isUnread: Bool = false,
        markedAsUnread: Bool = false,
        lastUserViewTime: Date? = nil,
        draftProject: ProjectItem? = nil,
        parentConversationId: String? = nil,
        nestingDepth: Int = 0,
        isPinned: Bool = false,
        isArchived: Bool = false,
        isStarred: Bool = false,
        hasRunningTasks: Bool = false,
        hasRunningSubagents: Bool = false,
        hasSwarm: Bool = false,
        swarmWorkingCount: Int = 0,
        swarmTotalMembers: Int = 0,
        currentBranch: String? = nil,
        pullRequest: GitPullRequestItem? = nil,
        isSideQuestion: Bool = false,
        branchParentId: String? = nil,
        branchParentTitle: String? = nil,
        forkStepIndex: Int? = nil
    ) {
        self.id = id
        self.title = title
        self.status = status
        self.stepCount = stepCount
        self.workspaceName = workspaceName
        self.projectId = projectId
        self.isScheduledTask = isScheduledTask
        self.createdAt = createdAt
        self.lastModified = lastModified
        self.lastUserInputTime = lastUserInputTime
        self.completedTime = completedTime
        self.completedFirstViewedTime = completedFirstViewedTime
        self.isSubagent = isSubagent
        self.isUnread = isUnread
        self.markedAsUnread = markedAsUnread
        self.lastUserViewTime = lastUserViewTime
        self.draftProject = draftProject
        self.parentConversationId = parentConversationId
        self.nestingDepth = nestingDepth
        self.isPinned = isPinned
        self.isArchived = isArchived
        self.isStarred = isStarred
        self.hasRunningTasks = hasRunningTasks
        self.hasRunningSubagents = hasRunningSubagents
        self.hasSwarm = hasSwarm
        self.swarmWorkingCount = swarmWorkingCount
        self.swarmTotalMembers = swarmTotalMembers
        self.currentBranch = currentBranch
        self.pullRequest = pullRequest
        self.isSideQuestion = isSideQuestion
        self.branchParentId = branchParentId
        self.branchParentTitle = branchParentTitle
        self.forkStepIndex = forkStepIndex
    }
    
    public var effectiveCreatedAt: Date {
        createdAt ?? effectiveLastModified
    }

    public var effectiveLastModified: Date {
        var newest = lastModified ?? .distantPast
        if let touch = CacheManager.shared.getTouchDate(for: id), touch > newest {
            newest = touch
        }
        if CacheManager.shared.hasDraft(for: id), let draftDate = CacheManager.shared.getDraftDate(for: id), draftDate > newest {
            newest = draftDate
        }
        return newest
    }
    
    public var relativeTimeString: String {
        let date = effectiveLastModified
        guard date != .distantPast else { return "" }
        let diff = Date().timeIntervalSince(date)
        if diff < 60 { return String(localized: "刚刚") }
        if diff < 3600 { return String(localized: "\(Int(diff / 60))分钟前") }
        if diff < 86400 { return String(localized: "\(Int(diff / 3600))小时前") }
        return String(localized: "\(Int(diff / 86400))天前")
    }
}

public struct LocalDraftSession: Codable, Sendable, Identifiable, Hashable {
    public let id: String
    public let project: ProjectItem
    public var draftText: String
    public var draftImages: [Data]
    public var draftSlashCommands: [SlashCommandOption]
    public var createdAt: Date
    public var updatedAt: Date
    
    enum CodingKeys: String, CodingKey {
        case id
        case project
        case draftText
        case draftImages
        case draftSlashCommands
        case createdAt
        case updatedAt
    }
    
    public init(
        id: String = "local_draft_\(UUID().uuidString)",
        project: ProjectItem,
        draftText: String = "",
        draftImages: [Data] = [],
        draftSlashCommands: [SlashCommandOption] = [],
        createdAt: Date = Date(),
        updatedAt: Date = Date()
    ) {
        self.id = id
        self.project = project
        self.draftText = draftText
        self.draftImages = draftImages
        self.draftSlashCommands = draftSlashCommands
        self.createdAt = createdAt
        self.updatedAt = updatedAt
    }
    
    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        self.id = try container.decode(String.self, forKey: .id)
        self.project = try container.decode(ProjectItem.self, forKey: .project)
        self.draftText = try container.decodeIfPresent(String.self, forKey: .draftText) ?? ""
        self.draftImages = try container.decodeIfPresent([Data].self, forKey: .draftImages) ?? []
        self.draftSlashCommands = try container.decodeIfPresent([SlashCommandOption].self, forKey: .draftSlashCommands) ?? []
        self.createdAt = try container.decodeIfPresent(Date.self, forKey: .createdAt) ?? Date()
        self.updatedAt = try container.decodeIfPresent(Date.self, forKey: .updatedAt) ?? Date()
    }
    
    public func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(id, forKey: .id)
        try container.encode(project, forKey: .project)
        try container.encode(draftText, forKey: .draftText)
        try container.encode(draftImages, forKey: .draftImages)
        if !draftSlashCommands.isEmpty {
            try container.encode(draftSlashCommands, forKey: .draftSlashCommands)
        }
        try container.encode(createdAt, forKey: .createdAt)
        try container.encode(updatedAt, forKey: .updatedAt)
    }
    
    public func toConversationItem() -> ConversationItem {
        let trimmed = draftText.trimmingCharacters(in: .whitespacesAndNewlines)
        let firstLine = trimmed.components(separatedBy: .newlines).first?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let hasImages = !draftImages.isEmpty || CacheManager.shared.hasDraftImages(for: id)
        let hasFiles = DraftFileStore.shared.hasFiles(for: id)
        let isRecording = AudioRecorderManager.shared.isRecording && AudioRecorderManager.shared.currentCascadeId == id
        let isPure = project.isPureChat
        let displayTitle: String
        if !firstLine.isEmpty {
            displayTitle = firstLine
        } else if isRecording {
            displayTitle = isPure ? String(localized: "[录音中] 新对话") : String(localized: "[录音中] \(project.name)")
        } else if hasImages {
            displayTitle = isPure ? String(localized: "[图片] 新对话") : String(localized: "[图片] \(project.name)")
        } else if hasFiles {
            displayTitle = isPure ? String(localized: "[文件] 新对话") : String(localized: "[文件] \(project.name)")
        } else {
            displayTitle = isPure ? String(localized: "新对话") : project.name
        }
        return ConversationItem(
            id: id,
            title: displayTitle,
            status: .idle,
            stepCount: 0,
            workspaceName: isPure ? "Chat" : project.name,
            projectId: isPure ? "outside-of-project" : project.rawId,
            createdAt: createdAt,
            lastModified: updatedAt,
            isSubagent: false,
            isUnread: false,
            draftProject: project
        )
    }
}
