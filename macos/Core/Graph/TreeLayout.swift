public struct GraphPosition: Sendable, Equatable {
    public let x: Double
    public let y: Double
}

public struct TreeNode: Sendable {
    public let id: String
    public let parentID: String?
    public let name: String
    public let order: Int

    public init(id: String, parentID: String? = nil, name: String, order: Int = 0) {
        self.id = id
        self.parentID = parentID
        self.name = name
        self.order = order
    }
}

public struct TreeEdge: Sendable, Equatable {
    public let parent: String
    public let child: String
}

struct TreeLayout {
    let positions: [String: GraphPosition]
    let orderedIDs: [String]
    let edges: [TreeEdge]
    let width: Double
    let height: Double

    init(nodes: [TreeNode], origin: GraphPosition, columnStep: Double, rowStep: Double, rootGap: Double) {
        let byID = Dictionary(nodes.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        let sorted = byID.values.sorted { ($0.order, $0.name, $0.id) < ($1.order, $1.name, $1.id) }
        var roots: [TreeNode] = []
        var children: [String: [TreeNode]] = [:]
        for node in sorted {
            if let parent = node.parentID, parent != node.id, byID[parent] != nil {
                children[parent, default: []].append(node)
            } else {
                roots.append(node)
            }
        }

        var visited = Set<String>()
        var positions: [String: GraphPosition] = [:]
        var ids: [String] = []
        var edges: [TreeEdge] = []
        var nextRow = origin.y

        // 每棵子树连续占用若干行。只有叶子消耗行，父节点对齐首尾子节点的中点。
        func place(_ node: TreeNode, depth: Int) {
            visited.insert(node.id)
            ids.append(node.id)
            var childRows: [Double] = []
            for child in children[node.id] ?? [] where !visited.contains(child.id) {
                edges.append(.init(parent: node.id, child: child.id))
                place(child, depth: depth + 1)
                if let position = positions[child.id] { childRows.append(position.y) }
            }
            let y: Double
            if let first = childRows.first, let last = childRows.last {
                y = (first + last) / 2
            } else {
                y = nextRow
                nextRow += rowStep
            }
            positions[node.id] = .init(x: origin.x + Double(depth) * columnStep, y: y)
        }

        // 正常根节点排完后，按稳定顺序补上无根的环，跳过回边。
        for node in roots + sorted where !visited.contains(node.id) {
            place(node, depth: 0)
            nextRow += rootGap
        }
        self.positions = positions
        orderedIDs = ids
        self.edges = edges
        width = positions.values.map(\.x).max().map { $0 + origin.x } ?? 0
        height = positions.values.map(\.y).max().map { $0 + origin.y } ?? 0
    }
}
