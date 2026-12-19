import XCTest
@testable import SkillAtlasCore

final class GraphAndConditionsTests: XCTestCase {
    func skill(_ id: String, parent: String? = nil, order: Int = 0) -> SkillRecord {
        .init(id: id, treeId: "tree", parentSkillId: parent, name: id, description: "", iconKey: "star", sortOrder: order, archivedAt: nil, version: 1, createdAt: .distantPast, updatedAt: .distantPast)
    }
    func testSkillBranchesStayTogetherAndParentsCenterOnTheirChildren() throws {
        let skills = [
            skill("前端"), skill("后端"),
            skill("TypeScript", parent: "前端"), skill("react", parent: "前端"), skill("vue", parent: "前端"),
            skill("java", parent: "后端"), skill("sql", parent: "后端"),
            skill("postgresql", parent: "sql")
        ]
        let layout = SkillGraphLayout(skills: skills)
        let points = layout.positions
        func y(_ id: String) throws -> Double { try XCTUnwrap(points[id]).y }
        let column = ["TypeScript", "react", "vue", "java", "sql"]
        let rows = try column.map(y)
        XCTAssertEqual(rows, rows.sorted())
        XCTAssertEqual(try y("前端"), (try y("TypeScript") + y("vue")) / 2)
        XCTAssertEqual(try y("后端"), (try y("java") + y("sql")) / 2)
        XCTAssertEqual(try y("postgresql"), try y("sql"))
        XCTAssertEqual(points, SkillGraphLayout(skills: skills.reversed()).positions)
    }
    func testNestedBranchesRespectSiblingOrderEvenWhenDescendantsSortDifferently() throws {
        let skills = [
            skill("root"), skill("z", parent: "root", order: -1), skill("a", parent: "root"),
            skill("zz", parent: "z"), skill("aa", parent: "a"),
            skill("last", parent: "zz"), skill("first", parent: "aa")
        ]
        let layout = SkillGraphLayout(skills: skills)
        for (above, below) in [("z", "a"), ("zz", "aa"), ("last", "first")] {
            let top = try XCTUnwrap(layout.positions[above])
            let bottom = try XCTUnwrap(layout.positions[below])
            XCTAssertEqual(top.x, bottom.x)
            XCTAssertGreaterThanOrEqual(bottom.y - top.y, 140)
        }
    }
    func testLayoutIsStableNonOverlappingAndToleratesInvalidHierarchy() throws {
        let values = [skill("c", parent: "a"), skill("b", parent: "a"), skill("a"), skill("d", parent: "b"), skill("orphan", parent: "missing")]
        let layout = SkillGraphLayout(skills: values)
        XCTAssertEqual(layout.positions, SkillGraphLayout(skills: values.reversed()).positions)
        XCTAssertGreaterThan(try XCTUnwrap(layout.positions["b"]).x, try XCTUnwrap(layout.positions["a"]).x)
        XCTAssertNotEqual(layout.positions["b"], layout.positions["c"])
        XCTAssertEqual(layout.positions.count, values.count)
        XCTAssertEqual(layout.edges.count, 3)
        let cycle = SkillGraphLayout(skills: [skill("a", parent: "b"), skill("b", parent: "a")])
        XCTAssertEqual(cycle.positions.count, 2)
        XCTAssertEqual(cycle.edges, [.init(parent: "a", child: "b")])
        XCTAssertTrue(SkillGraphLayout(skills: []).positions.isEmpty)
    }
    func testFourConditionTypesAndInvalidReferences() throws {
        let skill = UUID().uuidString; let task = UUID().uuidString
        let valid = AchievementConditions(all: [
            .init(type: .skillLevel, skillId: skill, gte: 2),
            .init(type: .focusMinutes, skillId: skill, gte: 60),
            .init(type: .taskSuccessCount, gte: 3),
            .init(type: .specificTaskSuccess, taskId: task, gte: nil)
        ])
        XCTAssertNoThrow(try valid.validate())
        XCTAssertThrowsError(try AchievementConditions().validate())
        XCTAssertThrowsError(try AchievementConditions(all: [.init(type: .skillLevel, gte: 1)]).validate())
        XCTAssertThrowsError(try AchievementConditions(all: [.init(type: .specificTaskSuccess, taskId: task, gte: 1)]).validate())
        XCTAssertThrowsError(try AchievementConditions(all: [valid.all[0], valid.all[0]]).validate())
        XCTAssertThrowsError(try AchievementConditions(all: [.init(type: .taskSuccessCount, gte: 0)]).validate())
    }
}
