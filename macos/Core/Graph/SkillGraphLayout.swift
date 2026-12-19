public struct SkillGraphLayout: Sendable {
    public let positions: [String: GraphPosition]
    public let edges: [TreeEdge]
    public let width: Double
    public let height: Double

    public init(skills: [SkillRecord]) {
        let tree = TreeLayout(
            nodes: skills.map { .init(id: $0.id, parentID: $0.parentSkillId, name: $0.name, order: $0.sortOrder) },
            origin: .init(x: 166, y: 110),
            columnStep: 260, rowStep: 148, rootGap: 20
        )
        positions = tree.positions
        edges = tree.edges
        width = tree.width
        height = tree.height
    }
}
