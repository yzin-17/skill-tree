public struct GrowthPathLayout: Sendable {
    public typealias Node = TreeNode
    public typealias Edge = TreeEdge
    public static let nodeWidth = 220.0
    public static let nodeHeight = 144.0
    public let positions: [String: GraphPosition]
    public let orderedIDs: [String]
    public let edges: [Edge]
    public let width: Double
    public let height: Double

    public init(nodes: [Node]) {
        let tree = TreeLayout(
            nodes: nodes,
            origin: .init(x: 16 + Self.nodeWidth / 2, y: 16 + Self.nodeHeight / 2),
            columnStep: Self.nodeWidth + 56, rowStep: Self.nodeHeight + 32, rootGap: 16
        )
        positions = tree.positions
        orderedIDs = tree.orderedIDs
        edges = tree.edges
        width = tree.width
        height = tree.height
    }
}
