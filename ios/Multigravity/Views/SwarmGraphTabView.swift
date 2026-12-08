import SwiftUI

struct SwarmGraphTabView: View {
    @Environment(\.colorScheme) private var colorScheme
    @ObservedObject private var uiPrefs = OnyxUIPrefs.shared

    let snapshot: SwarmSnapshot
    let onSelectConversation: ((String) -> Void)?
    let onDismissSheet: () -> Void

    private enum GraphSubMode: String {
        case hive
        case mentions
    }

    @State private var subMode: GraphSubMode = .hive
    @State private var selectedHiveCellId: String? = nil
    @State private var selectedNodeId: String? = nil
    @State private var hideInactive: Bool = false

    private var cardSurface: Color {
        colorScheme == .dark ? OnyxTheme.elevated : OnyxTheme.surface
    }

    // MARK: - Graph Data Models

    private struct GraphNode: Identifiable, Equatable {
        let id: String
        let name: String
        let isHub: Bool
        let dotColor: Color
        let conversationId: String
        let isCurrent: Bool
        let interactionDegree: Int
    }

    private struct DirectedEdge: Identifiable, Equatable {
        var id: String { "\(from)->\(to)" }
        let from: String
        let to: String
        let count: Int
    }

    private struct CanvasEdge: Identifiable, Equatable {
        var id: String { "\(nodeA)--\(nodeB)" }
        let nodeA: String
        let nodeB: String
        let count: Int
        let isPeerHorizontal: Bool
    }

    private struct GraphDataset {
        let nodes: [GraphNode]
        let directedEdges: [DirectedEdge]
        let canvasEdges: [CanvasEdge]
        let totalInteractions: Int
    }

    private struct PositionedNode: Identifiable {
        var id: String { node.id }
        let node: GraphNode
        let point: CGPoint
        let maxWidth: CGFloat
    }

    private func buildDataset() -> GraphDataset {
        let synth = SwarmHiveEngine.synthesize(snapshot)
        let leadName = snapshot.members.first(where: { $0.role == "coordinator" || $0.name == "coordinator" })?.name ?? "coordinator"
        func norm(_ raw: String) -> String {
            raw == leadName ? "coordinator" : raw
        }

        let memberInfoByKey: [String: SwarmMemberInfo] = {
            var map: [String: SwarmMemberInfo] = [:]
            for m in snapshot.members where !m.roleWorker && !SwarmHelpers.isRoleWorker(name: m.name, role: m.role) {
                map[norm(m.name)] = m
            }
            return map
        }()

        let messages = snapshot.messages.filter { msg in
            !msg.text.hasPrefix("[channel]") && !SwarmHelpers.isRoleWorker(name: msg.agent)
        }

        // Count directed interactions (sender -> target)
        var directedCounts: [String: (from: String, to: String, count: Int)] = [:]
        var undirectedCounts: [String: (a: String, b: String, count: Int)] = [:]
        var degreeMap: [String: Int] = [:]
        var knownNames = Set(memberInfoByKey.keys)
        knownNames.insert("coordinator")

        for msg in messages {
            let sender = norm(msg.agent)
            knownNames.insert(sender)

            let rawTargets = SwarmHelpers.targets(of: msg)
                .filter { !SwarmHelpers.isRoleWorker(name: $0) }
            let directTargets = rawTargets
                .filter { $0.caseInsensitiveCompare("all") != .orderedSame }
                .map(norm)
                .filter { $0 != sender }

            if !directTargets.isEmpty {
                for target in directTargets {
                    knownNames.insert(target)
                    let dKey = "\(sender)->\(target)"
                    directedCounts[dKey, default: (sender, target, 0)].count += 1

                    let pair = sender < target ? (sender, target) : (target, sender)
                    let uKey = "\(pair.0)--\(pair.1)"
                    undirectedCounts[uKey, default: (pair.0, pair.1, 0)].count += 1

                    degreeMap[sender, default: 0] += 1
                    degreeMap[target, default: 0] += 1
                }
            } else if rawTargets.contains(where: { $0.caseInsensitiveCompare("all") == .orderedSame }) {
                let dKey = "\(sender)->@all"
                directedCounts[dKey, default: (sender, "@all", 0)].count += 1
                degreeMap[sender, default: 0] += 1
            }
        }

        let directedEdges = directedCounts.values
            .map { DirectedEdge(from: $0.from, to: $0.to, count: $0.count) }
            .sorted { a, b in
                if a.count != b.count { return a.count > b.count }
                if a.from != b.from { return a.from < b.from }
                return a.to < b.to
            }

        func dotColor(for key: String) -> Color {
            if let info = memberInfoByKey[key] {
                let lower = info.status.lowercased()
                if !info.killed && (lower == "error" || lower == "stuck") { return OnyxTheme.error }
                if !info.killed && !synth.finished && lower == "working" { return OnyxTheme.primary }
                if info.killed || (synth.finished && key != "coordinator") { return OnyxTheme.success }
                let owned = synth.tasks.filter { $0.owners.contains(key) }
                if key != "coordinator" && !owned.isEmpty && owned.allSatisfy({ $0.state == .done }) {
                    return OnyxTheme.success
                }
                if synth.members[key]?.status == "waiting_on" { return OnyxTheme.warning }
                return OnyxTheme.inkMuted
            }
            if key == "coordinator" {
                return synth.finished ? OnyxTheme.success : OnyxTheme.primary
            }
            return OnyxTheme.inkMuted
        }

        let sortedNonHubNames = knownNames
            .filter { $0 != "coordinator" }
            .sorted { a, b in
                let da = degreeMap[a] ?? 0
                let db = degreeMap[b] ?? 0
                if da != db { return da > db }
                return a < b
            }

        let filteredNonHubNames: [String] = hideInactive
            ? sortedNonHubNames.filter { name in
                if let info = memberInfoByKey[name] { return !info.killed }
                return false
            }
            : sortedNonHubNames
        let visibleNames = Set(["coordinator"] + filteredNonHubNames)

        var nodes: [GraphNode] = []
        let coordInfo = memberInfoByKey["coordinator"]
        nodes.append(GraphNode(
            id: "coordinator",
            name: "coordinator",
            isHub: true,
            dotColor: dotColor(for: "coordinator"),
            conversationId: coordInfo?.conversationId ?? snapshot.coordinatorId,
            isCurrent: coordInfo?.isCurrent ?? false,
            interactionDegree: degreeMap["coordinator"] ?? 0
        ))
        for worker in filteredNonHubNames {
            let info = memberInfoByKey[worker]
            nodes.append(GraphNode(
                id: worker,
                name: worker,
                isHub: false,
                dotColor: dotColor(for: worker),
                conversationId: info?.conversationId ?? "",
                isCurrent: info?.isCurrent ?? false,
                interactionDegree: degreeMap[worker] ?? 0
            ))
        }

        let canvasEdges = undirectedCounts.values
            .filter { visibleNames.contains($0.a) && visibleNames.contains($0.b) }
            .map { item in
                CanvasEdge(
                    nodeA: item.a,
                    nodeB: item.b,
                    count: item.count,
                    isPeerHorizontal: item.a != "coordinator" && item.b != "coordinator"
                )
            }
            .sorted { a, b in
                if a.count != b.count { return a.count > b.count }
                return a.id < b.id
            }

        let totalInteractions = directedEdges.reduce(0) { $0 + $1.count }

        return GraphDataset(
            nodes: nodes,
            directedEdges: directedEdges,
            canvasEdges: canvasEdges,
            totalInteractions: totalInteractions
        )
    }

    // MARK: - Body

    var body: some View {
        let synth = SwarmHiveEngine.synthesize(snapshot)
        let hive = SwarmHiveEngine.buildHiveMap(snap: snapshot, synth: synth, replaySeq: nil)
        let dataset = buildDataset()
        let filteredEdges: [DirectedEdge] = {
            guard let sel = selectedNodeId else { return dataset.directedEdges }
            return dataset.directedEdges.filter { $0.from == sel || $0.to == sel }
        }()
        let selectedNode = selectedNodeId.flatMap { id in dataset.nodes.first(where: { $0.id == id }) }

        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                // Top Segmented Switcher: [蜂巢 (Default) | 关系图] + right meta / filter
                HStack(alignment: .center, spacing: 10) {
                    HStack(spacing: 2) {
                        subModeButton(mode: .hive, icon: "hexagon", title: String(localized: "蜂巢"))
                        subModeButton(mode: .mentions, icon: "point.3.connected.trianglepath.dotted", title: String(localized: "关系图"))
                    }
                    .padding(3)
                    .background(OnyxTheme.frame)
                    .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous)
                            .stroke(OnyxTheme.border, lineWidth: 0.75)
                    )

                    Spacer(minLength: 6)

                    if subMode == .hive {
                        Text(String(localized: "\(hive.cells.count + 1) 蜂房 · \(hive.beeStates.count) 成员"))
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .regular).monospacedDigit())
                            .foregroundColor(OnyxTheme.inkMuted)
                    } else {
                        HStack(spacing: 8) {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                withAnimation(.easeInOut(duration: 0.16)) {
                                    hideInactive.toggle()
                                    selectedNodeId = nil
                                }
                            } label: {
                                Text(String(localized: "仅活跃"))
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                    .foregroundColor(hideInactive ? OnyxTheme.actionFg : OnyxTheme.inkSecondary)
                                    .padding(.horizontal, 8)
                                    .padding(.vertical, 4)
                                    .background(hideInactive ? OnyxTheme.actionBg : cardSurface)
                                    .clipShape(uiPrefs.fieldShape)
                                    .overlay(
                                        uiPrefs.fieldShape
                                            .stroke(hideInactive ? Color.clear : OnyxTheme.border, lineWidth: 0.75)
                                    )
                            }
                            .buttonStyle(.plain)

                            Text(String(localized: "\(dataset.totalInteractions) 次交互"))
                                .font(OnyxFont.sans(OnyxFont.sm, weight: .regular).monospacedDigit())
                                .foregroundColor(OnyxTheme.inkMuted)
                        }
                    }
                }

                if subMode == .hive {
                    hiveHoneycombCard(hive: hive, synth: synth)
                } else {
                    // Unified Onyx Topology + Edge Details Card
                    VStack(alignment: .leading, spacing: 0) {
                        topologyCanvasSection(dataset: dataset)
                            .padding(.horizontal, 12)
                            .padding(.top, 14)
                            .padding(.bottom, 12)

                        if let selNode = selectedNode {
                            selectedNodeBar(selNode)
                                .padding(.horizontal, 16)
                                .padding(.bottom, 10)
                        }

                        Rectangle()
                            .fill(OnyxTheme.border)
                            .frame(height: 0.5)
                            .padding(.horizontal, 16)

                        edgeDetailsList(edges: filteredEdges)
                            .padding(.horizontal, 16)
                            .padding(.vertical, 12)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(cardSurface)
                    .clipShape(RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous)
                            .stroke(OnyxTheme.border, lineWidth: 0.75)
                    )
                }
            }
            .padding(.horizontal, 16)
            .padding(.top, 14)
            .padding(.bottom, 26)
        }
        .modifier(DisableScrollEdgeEffectIfAvailable(edges: .all))
        .background(OnyxTheme.shell)
    }

    private func subModeButton(mode: GraphSubMode, icon: String, title: String) -> some View {
        let active = subMode == mode
        return Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            withAnimation(.easeInOut(duration: 0.16)) {
                subMode = mode
            }
        } label: {
            HStack(spacing: 4) {
                Image(systemName: icon)
                    .font(.system(size: 11, weight: .semibold))
                Text(title)
                    .font(OnyxFont.sans(OnyxFont.sm, weight: active ? .semibold : .medium))
            }
            .foregroundColor(active ? OnyxTheme.ink : OnyxTheme.inkMuted)
            .padding(.horizontal, 10)
            .padding(.vertical, 5)
            .background(active ? cardSurface : Color.clear)
            .clipShape(uiPrefs.innerFieldShape)
        }
        .buttonStyle(.plain)
    }

    // MARK: - Hive Honeycomb Map (Default View)

    private func hivePose(for state: SwarmHiveBeeState) -> PixelBeePose {
        switch state {
        case .working: return .working
        case .idle: return .asleep
        default: return .landed
        }
    }

    private func hiveStateBadge(for state: SwarmHiveBeeState) -> (label: String, color: Color) {
        switch state {
        case .working: return (String(localized: "工作中"), OnyxTheme.primary)
        case .wait: return (String(localized: "等待中"), OnyxTheme.warning)
        case .needs: return (String(localized: "待确认"), OnyxTheme.warning)
        case .issue: return (String(localized: "异常"), OnyxTheme.error)
        case .done: return (String(localized: "已完成"), OnyxTheme.success)
        case .retired: return (String(localized: "已归档"), OnyxTheme.inkMuted)
        default: return (String(localized: "待命中"), OnyxTheme.inkMuted)
        }
    }

    private func hexPath(center: CGPoint, radius: CGFloat, startDeg: CGFloat = 0) -> Path {
        var path = Path()
        for k in 0..<6 {
            let rad = (startDeg + CGFloat(k) * 60) * .pi / 180
            let pt = CGPoint(x: center.x + radius * cos(rad), y: center.y + radius * sin(rad))
            if k == 0 { path.move(to: pt) } else { path.addLine(to: pt) }
        }
        path.closeSubpath()
        return path
    }

    @ViewBuilder
    private func hiveHoneycombCard(hive: SwarmHiveMapModel, synth: SwarmSynthesizedModel) -> some View {
        let cells = hive.cells
        let K: CGFloat = sqrt(3) / 2
        let ux: (Int) -> CGFloat = { q in 1.5 * CGFloat(q) }
        let uy: (Int, Int) -> CGFloat = { q, r in 2 * K * (CGFloat(r) + CGFloat(q) / 2) }
        let xs = [CGFloat(0)] + cells.map { ux($0.q) }
        let ys = [CGFloat(0)] + cells.map { uy($0.q, $0.r) }
        let minX = xs.min() ?? 0
        let maxX = xs.max() ?? 0
        let minY = ys.min() ?? 0
        let maxY = ys.max() ?? 0
        let spanX = maxX - minX + 2
        let spanY = maxY - minY + 2 * K

        let selectedCell: SwarmHiveCell? = {
            if selectedHiveCellId == "_coordinator" {
                return SwarmHiveCell(
                    id: "_coordinator",
                    title: String(localized: "协调员"),
                    goal: String(localized: "统筹蜂群目标、分配任务与汇总进度"),
                    bees: ["coordinator"],
                    done: hive.allDone,
                    total: hive.allTotal,
                    countOnly: nil,
                    q: 0,
                    r: 0
                )
            }
            return cells.first(where: { $0.id == selectedHiveCellId })
        }()

        VStack(alignment: .leading, spacing: 0) {
            GeometryReader { geo in
                let stageW = max(260, geo.size.width)
                let gap: CGFloat = cells.count > 6 ? 4 : 7
                let R = max(30, min(68, (stageW - 12) / spanX - gap / 2))
                let G = R + gap / 2
                let stageH = max(210, spanY * G + 16)
                let ox = stageW / 2 - ((maxX + minX) / 2) * G
                let oy = 8 + K * R - minY * G
                let isFull = R >= 54

                let cellCenters: [(id: String, center: CGPoint, cell: SwarmHiveCell?)] = {
                    var list: [(String, CGPoint, SwarmHiveCell?)] = [("_coordinator", CGPoint(x: ox, y: oy), nil)]
                    for c in cells {
                        list.append((c.id, CGPoint(x: ox + ux(c.q) * G, y: oy + uy(c.q, c.r) * G), c))
                    }
                    return list
                }()

                let beePosMap: [String: CGPoint] = {
                    var map: [String: CGPoint] = [:]
                    map["coordinator"] = CGPoint(x: ox, y: isFull ? oy - R * 0.14 : oy - 7)
                    for c in cells {
                        let cx = ox + ux(c.q) * G
                        let cy = oy + uy(c.q, c.r) * G
                        let maxVis = isFull ? 4 : 3
                        let shown = c.bees.count > maxVis ? Array(c.bees.prefix(max(1, maxVis - 1))) : c.bees
                        let overflow = c.bees.count > shown.count
                        let totalSlots = shown.count + (overflow ? 1 : 0)
                        let spacing: CGFloat = isFull ? 25 : 21
                        let by = cy + R * 0.24
                        for (idx, bName) in shown.enumerated() {
                            let bx = cx + (CGFloat(idx) - CGFloat(totalSlots - 1) / 2) * spacing
                            map[bName] = CGPoint(x: bx, y: by)
                        }
                        for hiddenName in c.bees.dropFirst(shown.count) {
                            map[hiddenName] = CGPoint(x: cx, y: by)
                        }
                    }
                    return map
                }()

                ZStack {
                    // 1. Hex cells + progress arcs + wait/beam links
                    Canvas { ctx, _ in
                        let coordFrac = hive.allTotal > 0 ? CGFloat(hive.allDone) / CGFloat(hive.allTotal) : 0
                        let coordPath = hexPath(center: CGPoint(x: ox, y: oy), radius: R)
                        ctx.fill(coordPath, with: .color(colorScheme == .dark ? Color.white.opacity(0.08) : Color.black.opacity(0.05)))
                        ctx.stroke(coordPath, with: .color(OnyxTheme.border), lineWidth: 1.2)
                        if coordFrac > 0 {
                            let prog = hexPath(center: CGPoint(x: ox, y: oy), radius: R - 2.2, startDeg: -120)
                                .trimmedPath(from: 0, to: min(1, coordFrac))
                            ctx.stroke(prog, with: .color(OnyxTheme.success), style: StrokeStyle(lineWidth: 2.2, lineCap: .round))
                        }
                        if selectedHiveCellId == "_coordinator" {
                            ctx.stroke(hexPath(center: CGPoint(x: ox, y: oy), radius: R + 1.8), with: .color(OnyxTheme.ink), lineWidth: 1.8)
                        }

                        for c in cells {
                            let pt = CGPoint(x: ox + ux(c.q) * G, y: oy + uy(c.q, c.r) * G)
                            let frac = c.total > 0 ? CGFloat(c.done) / CGFloat(c.total) : 0
                            let states = c.bees.compactMap { hive.beeStates[$0] }
                            let fillCol: Color = {
                                if states.contains(.issue) { return OnyxTheme.error.opacity(0.11) }
                                if states.contains(.wait) { return OnyxTheme.warning.opacity(0.11) }
                                if states.contains(.working) { return OnyxTheme.primary.opacity(0.10) }
                                if frac >= 1 { return OnyxTheme.success.opacity(0.09) }
                                return OnyxTheme.frame
                            }()
                            let hp = hexPath(center: pt, radius: R)
                            ctx.fill(hp, with: .color(fillCol))
                            ctx.stroke(hp, with: .color(OnyxTheme.border), lineWidth: 1.1)
                            if frac > 0 {
                                let prog = hexPath(center: pt, radius: R - 2.2, startDeg: -120)
                                    .trimmedPath(from: 0, to: min(1, frac))
                                ctx.stroke(prog, with: .color(OnyxTheme.success), style: StrokeStyle(lineWidth: 2.2, lineCap: .round))
                            }
                            if selectedHiveCellId == c.id {
                                ctx.stroke(hexPath(center: pt, radius: R + 1.8), with: .color(OnyxTheme.ink), lineWidth: 1.8)
                            }
                        }

                        // Wait links (amber dashed)
                        for link in hive.waitLinks {
                            guard let p1 = beePosMap[link.from], let p2 = beePosMap[link.to] else { continue }
                            var lp = Path()
                            lp.move(to: p1)
                            lp.addQuadCurve(to: p2, control: CGPoint(x: (p1.x + p2.x) / 2, y: (p1.y + p2.y) / 2 - 14))
                            ctx.stroke(lp, with: .color(OnyxTheme.warning), style: StrokeStyle(lineWidth: 1.4, lineCap: .round, dash: [4, 3]))
                        }

                        // Recent message beam (blue line + dot)
                        if let from = hive.beamFrom, let p1 = beePosMap[from] {
                            for tName in hive.beamTargets {
                                guard let p2 = beePosMap[tName] else { continue }
                                let ctrl = CGPoint(x: (p1.x + p2.x) / 2, y: (p1.y + p2.y) / 2 - 12)
                                var bp = Path()
                                bp.move(to: p1)
                                bp.addQuadCurve(to: p2, control: ctrl)
                                ctx.stroke(bp, with: .color(OnyxTheme.primary.opacity(0.75)), style: StrokeStyle(lineWidth: 1.5, lineCap: .round))
                                let dotPt = quadPoint(p0: p1, p1: ctrl, p2: p2, t: 0.5)
                                ctx.fill(Path(ellipseIn: CGRect(x: dotPt.x - 3, y: dotPt.y - 3, width: 6, height: 6)), with: .color(OnyxTheme.primary))
                            }
                        }
                    }
                    .allowsHitTesting(false)

                    // 2. Interactive tap targets + labels + pixel bees per hex
                    ForEach(cellCenters, id: \.id) { item in
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            withAnimation(.easeInOut(duration: 0.16)) {
                                selectedHiveCellId = (selectedHiveCellId == item.id) ? nil : item.id
                            }
                        } label: {
                            Color.clear
                                .frame(width: R * 1.75, height: R * 1.55)
                                .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .position(item.center)

                        if let c = item.cell {
                            let maxVis = isFull ? 4 : 3
                            let shown = c.bees.count > maxVis ? Array(c.bees.prefix(max(1, maxVis - 1))) : c.bees
                            let overflow = c.bees.count - shown.count
                            let countLabel = c.countOnly != nil ? String(localized: "\(c.countOnly!) 位") : "\(c.done)/\(c.total)"

                            VStack(spacing: 1) {
                                Text(c.title)
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                    .foregroundColor(OnyxTheme.ink)
                                    .lineLimit(1)
                                    .frame(maxWidth: R * 1.45)
                                Text(countLabel)
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .medium).monospacedDigit())
                                    .foregroundColor(OnyxTheme.inkMuted)
                            }
                            .position(x: item.center.x, y: item.center.y - K * R + (isFull ? 24 : 20))
                            .allowsHitTesting(false)

                            ForEach(shown, id: \.self) { bName in
                                let st = hive.beeStates[bName] ?? .idle
                                let badge = hiveStateBadge(for: st)
                                let showDot = (st == .wait || st == .issue || st == .done || st == .needs)
                                if let pt = beePosMap[bName] {
                                    SwarmPixelBeeSpriteView(
                                        name: bName,
                                        pose: hivePose(for: st),
                                        width: isFull ? 24 : 20,
                                        height: isFull ? 20 : 16,
                                        statusDotColor: showDot ? badge.color : nil,
                                        dotBorderColor: cardSurface,
                                        isTilted: st == .wait,
                                        isRetired: st == .retired,
                                        bobbing: st == .working
                                    )
                                    .position(pt)
                                    .allowsHitTesting(false)
                                }
                            }

                            if overflow > 0 {
                                let spacing: CGFloat = isFull ? 25 : 21
                                let totalSlots = shown.count + 1
                                let bx = item.center.x + (CGFloat(shown.count) - CGFloat(totalSlots - 1) / 2) * spacing
                                Text("+\(overflow)")
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold).monospacedDigit())
                                    .foregroundColor(OnyxTheme.inkSecondary)
                                    .position(x: bx, y: item.center.y + R * 0.24)
                                    .allowsHitTesting(false)
                            }
                        } else {
                            let cState = hive.beeStates["coordinator"] ?? .idle
                            let cBadge = hiveStateBadge(for: cState)
                            if let pt = beePosMap["coordinator"] {
                                SwarmPixelBeeSpriteView(
                                    name: "coordinator",
                                    pose: hivePose(for: cState),
                                    width: isFull ? 34 : 28,
                                    height: isFull ? 28 : 23,
                                    statusDotColor: hive.coordinatorNeedsYou ? cBadge.color : nil,
                                    dotBorderColor: cardSurface,
                                    isRetired: cState == .retired,
                                    bobbing: cState == .working
                                )
                                .position(pt)
                                .allowsHitTesting(false)
                            }
                            VStack(spacing: 1) {
                                if isFull {
                                    Text(String(localized: "协调员"))
                                        .font(OnyxFont.sans(OnyxFont.xs, weight: .semibold))
                                        .foregroundColor(OnyxTheme.ink)
                                }
                                Text(hive.coordinatorNeedsYou ? String(localized: "待确认") : "\(hive.allDone)/\(hive.allTotal)")
                                    .font(OnyxFont.sans(OnyxFont.xs, weight: .medium).monospacedDigit())
                                    .foregroundColor(hive.coordinatorNeedsYou ? OnyxTheme.warning : OnyxTheme.inkMuted)
                            }
                            .position(x: item.center.x, y: item.center.y + R * 0.48)
                            .allowsHitTesting(false)
                        }
                    }
                }
                .frame(width: stageW, height: stageH)
            }
            .frame(height: max(220, CGFloat(spanY * min(68, max(30, 320 / spanX))) + 24))
            .padding(.horizontal, 12)
            .padding(.top, 12)

            // Compact Legend
            HStack(spacing: 14) {
                hiveLegendDot(color: OnyxTheme.primary, label: String(localized: "工作中"))
                hiveLegendDot(color: OnyxTheme.warning, label: String(localized: "等待中"))
                hiveLegendDot(color: OnyxTheme.success, label: String(localized: "已完成"))
                hiveLegendDot(color: OnyxTheme.inkMuted, label: String(localized: "待命/归档"))
            }
            .frame(maxWidth: .infinity)
            .padding(.top, 6)
            .padding(.bottom, 10)

            Rectangle()
                .fill(OnyxTheme.border)
                .frame(height: 0.5)
                .padding(.horizontal, 16)

            if let sel = selectedCell {
                hiveDetailSection(cell: sel, hive: hive, synth: synth)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 12)
            } else {
                Text(String(localized: "点击任意六边形蜂房，查看对应工作线与成员动态"))
                    .font(OnyxFont.sans(OnyxFont.sm))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .frame(maxWidth: .infinity, alignment: .center)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 12)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(cardSurface)
        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous)
                .stroke(OnyxTheme.border, lineWidth: 0.75)
        )
    }

    private func hiveLegendDot(color: Color, label: String) -> some View {
        HStack(spacing: 5) {
            Circle().fill(color).frame(width: 6.5, height: 6.5)
            Text(label)
                .font(OnyxFont.sans(OnyxFont.xs))
                .foregroundColor(OnyxTheme.inkMuted)
        }
    }

    @ViewBuilder
    private func hiveDetailSection(cell: SwarmHiveCell, hive: SwarmHiveMapModel, synth: SwarmSynthesizedModel) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .top, spacing: 8) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(cell.title)
                        .font(OnyxFont.sans(OnyxFont.md, weight: .semibold))
                        .foregroundColor(OnyxTheme.ink)
                    if !cell.goal.isEmpty {
                        Text(cell.goal)
                            .font(OnyxFont.sans(OnyxFont.sm))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .lineLimit(2)
                    }
                }
                Spacer(minLength: 8)
                Button {
                    withAnimation(.easeInOut(duration: 0.16)) {
                        selectedHiveCellId = nil
                    }
                } label: {
                    Text(String(localized: "收起"))
                        .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                        .foregroundColor(OnyxTheme.inkSecondary)
                        .padding(.horizontal, 8)
                        .padding(.vertical, 4)
                        .background(OnyxTheme.frame)
                        .clipShape(uiPrefs.fieldShape)
                        .overlay(
                            uiPrefs.fieldShape
                                .stroke(OnyxTheme.border, lineWidth: 0.7)
                        )
                }
                .buttonStyle(.plain)
            }

            if cell.bees.isEmpty {
                Text(String(localized: "该工作线暂未分配成员"))
                    .font(OnyxFont.sans(OnyxFont.sm))
                    .foregroundColor(OnyxTheme.inkMuted)
            } else {
                VStack(spacing: 8) {
                    ForEach(cell.bees, id: \.self) { bName in
                        let st = hive.beeStates[bName] ?? .idle
                        let badge = hiveStateBadge(for: st)
                        let sm = synth.members[bName]
                        let convId = sm?.conversationId ?? (bName == "coordinator" ? snapshot.coordinatorId : "")
                        HStack(spacing: 10) {
                            SwarmPixelBeeSpriteView(
                                name: bName,
                                pose: hivePose(for: st),
                                width: 26,
                                height: 21,
                                isRetired: st == .retired,
                                bobbing: st == .working
                            )
                            VStack(alignment: .leading, spacing: 2) {
                                HStack(spacing: 6) {
                                    Text(bName)
                                        .font(OnyxFont.mono(OnyxFont.sm, weight: .semibold))
                                        .foregroundColor(OnyxTheme.ink)
                                        .lineLimit(1)
                                    Text(badge.label)
                                        .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                        .foregroundColor(badge.color)
                                        .padding(.horizontal, 6)
                                        .padding(.vertical, 1.5)
                                        .background(cardSurface)
                                        .clipShape(uiPrefs.microShape)
                                        .overlay(uiPrefs.microShape.stroke(OnyxTheme.border, lineWidth: 0.6))
                                }
                                if let note = sm?.now, !note.isEmpty {
                                    Text(note)
                                        .font(OnyxFont.sans(OnyxFont.xs))
                                        .foregroundColor(OnyxTheme.inkMuted)
                                        .lineLimit(1)
                                }
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)

                            if !convId.isEmpty && onSelectConversation != nil {
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    onDismissSheet()
                                    onSelectConversation?(convId)
                                } label: {
                                    HStack(spacing: 2) {
                                        Text(String(localized: "查看"))
                                            .font(OnyxFont.sans(OnyxFont.xs, weight: .medium))
                                        Image(systemName: "chevron.right")
                                            .font(.system(size: 10, weight: .semibold))
                                    }
                                    .foregroundColor(OnyxTheme.inkSecondary)
                                    .padding(.horizontal, 8)
                                    .padding(.vertical, 4)
                                    .background(cardSurface)
                                    .clipShape(uiPrefs.fieldShape)
                                    .overlay(
                                        uiPrefs.fieldShape
                                            .stroke(OnyxTheme.border, lineWidth: 0.7)
                                    )
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(.horizontal, 10)
                        .padding(.vertical, 8)
                        .background(OnyxTheme.frame)
                        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
                        .overlay(
                            RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous)
                                .stroke(OnyxTheme.border, lineWidth: 0.7)
                        )
                    }
                }
            }
        }
    }

    // MARK: - Topology Canvas

    private func computePositions(nodes: [GraphNode], width: CGFloat) -> (positions: [PositionedNode], height: CGFloat) {
        let safeW = max(240, width)
        guard let hub = nodes.first(where: { $0.isHub }) else {
            return ([], 160)
        }
        let workers = nodes.filter { !$0.isHub }
        var result: [PositionedNode] = []

        let hubY: CGFloat = 34
        result.append(PositionedNode(
            node: hub,
            point: CGPoint(x: safeW / 2, y: hubY),
            maxWidth: min(170, safeW * 0.55)
        ))

        guard !workers.isEmpty else {
            return (result, 96)
        }

        let perRow: Int = workers.count <= 3 ? workers.count : 3
        let rowCount = Int(ceil(Double(workers.count) / Double(perRow)))
        let firstRowY: CGFloat = workers.count <= 3 ? 162 : 144
        let rowGap: CGFloat = 78

        for rowIdx in 0..<rowCount {
            let start = rowIdx * perRow
            let end = min(workers.count, start + perRow)
            let slice = Array(workers[start..<end])
            let countInRow = slice.count
            let y = firstRowY + CGFloat(rowIdx) * rowGap

            let sideMargin: CGFloat = countInRow == 1 ? safeW / 2 : (countInRow == 2 ? max(64, safeW * 0.24) : max(54, safeW * 0.165))
            let slotMaxW: CGFloat = max(78, (safeW - 24) / CGFloat(max(1, countInRow)) - 10)

            for (colIdx, worker) in slice.enumerated() {
                let x: CGFloat
                if countInRow == 1 {
                    x = safeW / 2
                } else {
                    let span = max(40, safeW - sideMargin * 2)
                    x = sideMargin + span * CGFloat(colIdx) / CGFloat(countInRow - 1)
                }
                result.append(PositionedNode(
                    node: worker,
                    point: CGPoint(x: x, y: y),
                    maxWidth: min(124, slotMaxW)
                ))
            }
        }

        let totalHeight = firstRowY + CGFloat(max(0, rowCount - 1)) * rowGap + 44
        return (result, totalHeight)
    }

    @ViewBuilder
    private func topologyCanvasSection(dataset: GraphDataset) -> some View {
        let workersCount = max(0, dataset.nodes.count - 1)
        let rowCount = workersCount == 0 ? 0 : Int(ceil(Double(workersCount) / 3.0))
        let canvasHeight: CGFloat = {
            if rowCount == 0 { return 96 }
            if workersCount <= 3 { return 206 }
            return 144 + CGFloat(max(0, rowCount - 1)) * 78 + 44
        }()

        GeometryReader { geo in
            let layout = computePositions(nodes: dataset.nodes, width: geo.size.width)
            let posById = Dictionary(uniqueKeysWithValues: layout.positions.map { ($0.id, $0) })

            let defaultLineColor = colorScheme == .dark
                ? Color.white.opacity(0.22)
                : Color(red: 10 / 255, green: 10 / 255, blue: 12 / 255, opacity: 0.18)
            let highlightLineColor = colorScheme == .dark
                ? Color(red: 244 / 255, green: 244 / 255, blue: 245 / 255, opacity: 0.85)
                : Color(red: 10 / 255, green: 10 / 255, blue: 12 / 255, opacity: 0.78)
            let dimLineColor = colorScheme == .dark
                ? Color.white.opacity(0.06)
                : Color(red: 10 / 255, green: 10 / 255, blue: 12 / 255, opacity: 0.06)

            let edgeGeometries: [(edge: CanvasEdge, start: CGPoint, control: CGPoint, end: CGPoint, labelPoint: CGPoint)] = {
                dataset.canvasEdges.compactMap { edge in
                    guard let pA = posById[edge.nodeA]?.point,
                          let pB = posById[edge.nodeB]?.point else { return nil }
                    let mid = CGPoint(x: (pA.x + pB.x) / 2, y: (pA.y + pB.y) / 2)
                    let control: CGPoint
                    let labelPt: CGPoint
                    if edge.isPeerHorizontal && abs(pA.y - pB.y) < 12 {
                        // Gentle arc above or below horizontal peer edges so labels stay crisp
                        let dx = abs(pB.x - pA.x)
                        let lift: CGFloat = dx > geo.size.width * 0.45 ? 26 : -20
                        control = CGPoint(x: mid.x, y: mid.y + lift)
                        labelPt = quadPoint(p0: pA, p1: control, p2: pB, t: 0.5)
                    } else {
                        control = mid
                        // Place hub edge labels slightly past midpoint for clean breathing room
                        labelPt = CGPoint(x: pA.x + (pB.x - pA.x) * 0.52, y: pA.y + (pB.y - pA.y) * 0.52)
                    }
                    return (edge, pA, control, pB, labelPt)
                }
            }()

            ZStack {
                // 1. Monochrome connection lines via Canvas + Path
                Canvas { ctx, _ in
                    // Subtle fallback guide lines from coordinator if no direct edges recorded yet
                    if edgeGeometries.isEmpty, let hubPt = posById["coordinator"]?.point {
                        for pos in layout.positions where !pos.node.isHub {
                            var guide = Path()
                            guide.move(to: hubPt)
                            guide.addLine(to: pos.point)
                            ctx.stroke(
                                guide,
                                with: .color(defaultLineColor.opacity(0.55)),
                                style: StrokeStyle(lineWidth: 1.1, lineCap: .round, dash: [4, 4])
                            )
                        }
                    }

                    for item in edgeGeometries {
                        let isConnectedToSelection: Bool = {
                            guard let sel = selectedNodeId else { return true }
                            return item.edge.nodeA == sel || item.edge.nodeB == sel
                        }()
                        let strokeColor: Color = {
                            if selectedNodeId == nil { return defaultLineColor }
                            return isConnectedToSelection ? highlightLineColor : dimLineColor
                        }()
                        let lineWidth: CGFloat = {
                            let base = min(2.2, 1.2 + CGFloat(item.edge.count) * 0.18)
                            if selectedNodeId != nil && isConnectedToSelection {
                                return max(1.8, base)
                            }
                            return base
                        }()

                        var path = Path()
                        path.move(to: item.start)
                        path.addQuadCurve(to: item.end, control: item.control)
                        ctx.stroke(
                            path,
                            with: .color(strokeColor),
                            style: StrokeStyle(lineWidth: lineWidth, lineCap: .round)
                        )
                    }
                }
                .allowsHitTesting(false)

                // 2. Interaction count pills along edges
                ForEach(edgeGeometries, id: \.edge.id) { item in
                    let dimmed = selectedNodeId != nil
                        && item.edge.nodeA != selectedNodeId
                        && item.edge.nodeB != selectedNodeId

                    Text(String(localized: "\(item.edge.count) 次"))
                        .font(.system(size: 11, weight: .medium).monospacedDigit())
                        .foregroundColor(OnyxTheme.inkSecondary)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 2.5)
                        .background(OnyxTheme.frame)
                        .clipShape(uiPrefs.microShape)
                        .overlay(
                            uiPrefs.microShape
                                .stroke(OnyxTheme.border, lineWidth: 0.7)
                        )
                        .opacity(dimmed ? 0.32 : 1.0)
                        .position(item.labelPoint)
                        .allowsHitTesting(false)
                }

                // 3. Monochrome node capsules (coordinator hub + member nodes)
                ForEach(layout.positions) { pos in
                    let isSelected = (selectedNodeId == pos.id)
                    let isDimmed: Bool = {
                        guard let sel = selectedNodeId, sel != pos.id else { return false }
                        let linked = dataset.canvasEdges.contains {
                            ($0.nodeA == sel && $0.nodeB == pos.id) || ($0.nodeB == sel && $0.nodeA == pos.id)
                        }
                        return !linked
                    }()

                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.easeInOut(duration: 0.16)) {
                            selectedNodeId = (selectedNodeId == pos.id) ? nil : pos.id
                        }
                    } label: {
                        HStack(spacing: 6) {
                            Circle()
                                .fill(pos.node.dotColor)
                                .frame(width: 6.5, height: 6.5)

                            Text(pos.node.name)
                                .font(.system(size: pos.node.isHub ? 13 : 12, weight: .semibold, design: .monospaced))
                                .foregroundColor(pos.node.isHub ? OnyxTheme.actionFg : OnyxTheme.ink)
                                .lineLimit(1)
                                .truncationMode(.tail)
                        }
                        .padding(.horizontal, pos.node.isHub ? 14 : 10)
                        .padding(.vertical, pos.node.isHub ? 8 : 7)
                        .frame(maxWidth: pos.maxWidth)
                        .background(pos.node.isHub ? OnyxTheme.actionBg : OnyxTheme.frame)
                        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
                        .overlay(
                            RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous)
                                .stroke(
                                    isSelected ? OnyxTheme.ink : (pos.node.isHub ? Color.clear : OnyxTheme.border),
                                    lineWidth: isSelected ? 1.5 : 0.75
                                )
                        )
                    }
                    .buttonStyle(.plain)
                    .opacity(isDimmed ? 0.42 : 1.0)
                    .position(pos.point)
                }
            }
            .frame(width: geo.size.width, height: layout.height)
        }
        .frame(height: canvasHeight)
    }

    private func quadPoint(p0: CGPoint, p1: CGPoint, p2: CGPoint, t: CGFloat) -> CGPoint {
        let mt = 1 - t
        let x = mt * mt * p0.x + 2 * mt * t * p1.x + t * t * p2.x
        let y = mt * mt * p0.y + 2 * mt * t * p1.y + t * t * p2.y
        return CGPoint(x: x, y: y)
    }

    private func selectedNodeBar(_ node: GraphNode) -> some View {
        HStack(spacing: 8) {
            Circle()
                .fill(node.dotColor)
                .frame(width: 6.5, height: 6.5)
            Text("@\(node.name)")
                .font(OnyxFont.mono(OnyxFont.compact, weight: .semibold))
                .foregroundColor(OnyxTheme.ink)
                .lineLimit(1)

            Spacer(minLength: 4)

            if !node.conversationId.isEmpty && !node.isCurrent && onSelectConversation != nil {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onDismissSheet()
                    onSelectConversation?(node.conversationId)
                } label: {
                    HStack(spacing: 3) {
                        Text(String(localized: "查看会话"))
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .medium))
                        Image(systemName: "chevron.right")
                            .font(.system(size: 10, weight: .semibold))
                    }
                    .foregroundColor(OnyxTheme.inkSecondary)
                    .padding(.horizontal, 9)
                    .padding(.vertical, 4)
                    .background(OnyxTheme.frame)
                    .clipShape(uiPrefs.fieldShape)
                    .overlay(uiPrefs.fieldShape.stroke(OnyxTheme.border, lineWidth: 0.7))
                }
                .buttonStyle(.plain)
            }

            Button {
                withAnimation(.easeInOut(duration: 0.16)) {
                    selectedNodeId = nil
                }
            } label: {
                Text(String(localized: "全部"))
                    .font(.system(size: 12, weight: .medium))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 4)
            }
            .buttonStyle(.plain)
        }
    }

    // MARK: - Directed Edge Details List

    @ViewBuilder
    private func edgeDetailsList(edges: [DirectedEdge]) -> some View {
        if edges.isEmpty {
            HStack(spacing: 8) {
                Image(systemName: "point.3.connected.trianglepath.dotted")
                    .font(.system(size: 14))
                    .foregroundColor(OnyxTheme.inkMuted)
                Text(String(localized: "暂无成员间交互记录"))
                    .font(OnyxFont.sans(OnyxFont.compact))
                    .foregroundColor(OnyxTheme.inkMuted)
            }
            .padding(.vertical, 6)
        } else {
            VStack(alignment: .leading, spacing: 11) {
                ForEach(edges) { edge in
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        HStack(spacing: 6) {
                            Text(edge.from)
                                .font(OnyxFont.mono(OnyxFont.compact, weight: .medium))
                                .foregroundColor(OnyxTheme.ink)
                                .lineLimit(1)
                                .truncationMode(.tail)

                            Text("→")
                                .font(OnyxFont.sans(OnyxFont.compact))
                                .foregroundColor(OnyxTheme.inkMuted)

                            Text(edge.to)
                                .font(OnyxFont.mono(OnyxFont.compact, weight: .medium))
                                .foregroundColor(OnyxTheme.ink)
                                .lineLimit(1)
                                .truncationMode(.tail)
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)

                        Text(String(localized: "\(edge.count) 次"))
                            .font(OnyxFont.sans(OnyxFont.compact, weight: .regular).monospacedDigit())
                            .foregroundColor(OnyxTheme.inkMuted)
                            .fixedSize(horizontal: true, vertical: false)
                    }
                }
            }
        }
    }
}
