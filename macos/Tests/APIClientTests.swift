import XCTest
@testable import SkillAtlasCore

final class APIClientTests: XCTestCase {
    func testSkillProgressAcceptsInheritedXPAndLegacySnapshots() throws {
        let legacy = #"{"skill_id":"sql","total_focus_seconds":1800,"time_xp":30,"task_bonus_xp":0,"total_xp":30,"level":1,"xp_current":30,"xp_required":60,"unlocked":true,"missing_prerequisites":[]}"#
        let current = #"{"skill_id":"sql","total_focus_seconds":1800,"time_xp":30,"task_bonus_xp":0,"inherited_xp":30,"total_xp":60,"level":2,"xp_current":0,"xp_required":60,"unlocked":true,"missing_prerequisites":[]}"#
        let decoder = APIClient.decoder()
        XCTAssertNil(try decoder.decode(SkillProgress.self, from: Data(legacy.utf8)).inheritedXp)
        let progress = try decoder.decode(SkillProgress.self, from: Data(current.utf8))
        XCTAssertEqual(progress.inheritedXp, 30)
        XCTAssertEqual(progress.level, 2)
        XCTAssertEqual(try decoder.decode(SkillProgress.self, from: APIClient.body(progress)), progress)
    }

    func testDatesAcceptServerPrecision() throws {
        struct Value: Decodable { let date: Date }
        for value in ["2026-10-29T04:00:01Z", "2026-10-29T04:00:01.123456Z"] {
            XCTAssertNoThrow(try APIClient.decoder().decode(Value.self, from: Data("{\"date\":\"\(value)\"}".utf8)))
        }
        XCTAssertThrowsError(try APIClient.decoder().decode(Value.self, from: Data("{\"date\":\"invalid\"}".utf8)))
    }

    func testRejectsInsecureTransport() async {
        let client = APIClient(baseURL: URL(string: "http://localhost:8447")!, session: .shared)
        do {
            let _: Health = try await client.request("/health")
            XCTFail("不应允许明文连接")
        } catch let error as APIError { XCTAssertEqual(error.code, "invalid_url") }
        catch { XCTFail("应在发送前拒绝 HTTP") }
    }
}
