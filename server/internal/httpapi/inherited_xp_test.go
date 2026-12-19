package httpapi

import (
	"context"
	"testing"

	"skillatlas/internal/achievement/state"
	"skillatlas/internal/achievement/title"
	"skillatlas/internal/apiutil"
	"skillatlas/internal/focus"
	"skillatlas/internal/growth"
	"skillatlas/internal/skill"
	"skillatlas/internal/skill/link"
	"skillatlas/internal/stats"
	"skillatlas/internal/task"
	"skillatlas/internal/task/attempt"
	"skillatlas/internal/testdb"
)

func TestInheritedXPHistoryAndMovingBranches(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t)
	s := New(db)
	user := account(t, s, "historical@example.invalid")
	token := user.Token
	treeID := tree(t, s, token, "开发").ID
	root := node(t, s, token, treeID, "后端")
	parent := node(t, s, token, treeID, "SQL")
	leaf := node(t, s, token, treeID, "PostgreSQL")
	other := node(t, s, token, treeID, "其他")
	get := func(id string) growth.Progress {
		return decodeData[growth.Progress](t, call(t, s, "GET", "/v1/skills/"+id+"/progress", token, nil, 200))
	}
	badge := title.Input{Config: state.Config{ID: apiutil.ID(), Name: "数据库", Conditions: levelCondition(parent.ID, 2)}, IconKey: "star"}
	call(t, s, "POST", "/v1/titles", token, badge, 201)
	call(t, s, "POST", "/v1/skill-links", token, link.Input{ID: apiutil.ID(), FromSkillID: other.ID, ToSkillID: parent.ID, LinkType: "prerequisite", RequiredLevel: new(int64(2))}, 201)
	input := focusInput(leaf.ID, 7200)
	call(t, s, "POST", "/v1/focus-sessions", token, input, 201)
	if get(other.ID).Unlocked {
		t.Fatal("前置提前满足")
	}
	// 模拟旧库已有层级、专注流水和未解锁的称号，没有任何父级经验流水。
	if _, err := db.Exec(ctx, `UPDATE skills SET parent_skill_id=CASE WHEN id=$1 THEN $2::uuid ELSE $3::uuid END WHERE id IN ($1,$2)`, leaf.ID, parent.ID, root.ID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := state.ReconcileInheritedTitles(ctx, db); err != nil {
			t.Fatal(err)
		}
		call(t, s, "POST", "/v1/focus-sessions", token, input, 201)
		if p := get(parent.ID); p.Level != 2 || p.InheritedXP != 60 || p.TotalXP != 60 || p.TotalFocusSeconds != 0 || p.TimeXP != 0 || p.TaskBonusXP != 0 {
			t.Fatalf("历史父级进度错误 %+v", p)
		}
		if p := get(root.ID); p.InheritedXP != 30 || p.TotalXP != 30 {
			t.Fatalf("历史祖先贡献错误 %+v", p)
		}
		if p := get(other.ID); !p.Unlocked || p.TotalXP != 0 {
			t.Fatal("前置未刷新或错误传递经验")
		}
	}
	catalog := decodeData[title.Catalog](t, call(t, s, "GET", "/v1/titles", token, nil, 200))
	entry := catalog.Items[0]
	if entry.UnlockedAt == nil || !entry.Evaluation.Eligible || len(entry.Evaluation.Evidence[0].SourceIDs) != 1 {
		t.Fatal("缺失历史解锁或经验来源")
	}
	call(t, s, "POST", "/v1/titles/"+badge.ID+"/equip", token, title.EquipInput{ID: apiutil.ID(), Version: 1}, 200)
	move := skillInput(leaf)
	move.ParentSkillID = &other.ID
	call(t, s, "PATCH", "/v1/skills/"+leaf.ID, token, move, 200)
	if get(parent.ID).InheritedXP != 0 || get(root.ID).TotalXP != 0 || get(other.ID).TotalXP != 60 || get(other.ID).Unlocked {
		t.Fatal("移动后贡献或前置未重算")
	}
	catalog = decodeData[title.Catalog](t, call(t, s, "GET", "/v1/titles", token, nil, 200))
	if catalog.EquippedTitleID != nil || catalog.Items[0].UnlockedAt == nil || catalog.Items[0].Evaluation.Eligible {
		t.Fatal("改父级后称号状态错误")
	}
	var events, unlocks int
	if err := db.QueryRow(ctx, `SELECT (SELECT count(*) FROM growth_events),(SELECT count(*) FROM activity_events WHERE type='title.unlocked')`).Scan(&events, &unlocks); err != nil || events != 1 || unlocks != 1 {
		t.Fatalf("重复入账或解锁 %d %d %v", events, unlocks, err)
	}
	if _, err := db.Exec(ctx, `UPDATE focus_sessions SET invalidated_at=now() WHERE id=$1`, input.ID); err != nil {
		t.Fatal(err)
	}
	if get(other.ID).TotalXP != 0 || get(leaf.ID).TimeXP != 0 {
		t.Fatal("失效专注仍在贡献")
	}
}

func TestInheritedXPFractionsRewardsAndReplay(t *testing.T) {
	db := testdb.Open(t)
	s := New(db)
	user := account(t, s, "growth@example.invalid")
	token := user.Token
	tr := tree(t, s, token, "技能")
	root := node(t, s, token, tr.ID, "后端")
	child := func(name, parent string) skill.Skill {
		return decodeData[skill.Skill](t, call(t, s, "POST", "/v1/skills", token, skill.SkillInput{ID: apiutil.ID(), TreeID: tr.ID, ParentSkillID: &parent, Name: name, IconKey: "star"}, 201))
	}
	sql := child("SQL", root.ID)
	pg := child("PostgreSQL", sql.ID)
	mysql := child("MySQL", sql.ID)
	get := func(id string) growth.Progress {
		return decodeData[growth.Progress](t, call(t, s, "GET", "/v1/skills/"+id+"/progress", token, nil, 200))
	}
	upload := func(id string, minutes int64) focus.Settlement {
		input := focusInput(id, minutes*60)
		result := decodeData[focus.Settlement](t, call(t, s, "POST", "/v1/focus-sessions", token, input, 201))
		call(t, s, "POST", "/v1/focus-sessions", token, input, 201)
		return result
	}
	upload(pg.ID, 60)
	if get(pg.ID).TotalXP != 60 || get(sql.ID).TotalXP != 30 || get(root.ID).TotalXP != 15 {
		t.Fatal("60/30/15 传递错误")
	}
	upload(pg.ID, 1)
	if get(sql.ID).InheritedXP != 30 {
		t.Fatal("小数被提前进位")
	}
	upload(mysql.ID, 1)
	if get(sql.ID).InheritedXP != 31 {
		t.Fatal("跨分支余数丢失")
	}
	upload(pg.ID, 1)
	settlement := upload(sql.ID, 29)
	if p := settlement.SettledProgress; p.InheritedXP != 31 || p.TimeXP != 29 || p.TotalXP != 60 || p.Level != 2 || p.TotalFocusSeconds != 1740 || settlement.AwardedXP != 29 {
		t.Fatalf("父级独立练习错误 %+v", p)
	}
	if get(root.ID).TotalXP != 30 {
		t.Fatal("祖先重复计分")
	}
	upload(mysql.ID, 56)
	upload(mysql.ID, 1)
	upload(sql.ID, 31)
	if p := get(root.ID); p.Level != 2 || p.TotalXP != 60 {
		t.Fatalf("祖先升级错误 %+v", p)
	}
	var upgrades int
	if err := db.QueryRow(context.Background(), `SELECT count(*) FROM activity_events WHERE type='skill.level_up' AND entity_id=$1`, root.ID).Scan(&upgrades); err != nil || upgrades != 1 {
		t.Fatalf("祖先升级事件 %d %v", upgrades, err)
	}
	item := configuredTask(t, s, token, task.Binding{SkillID: pg.ID, RewardLevels: 2}, task.Binding{SkillID: sql.ID, RewardLevels: 1})
	award := decodeData[attempt.Settlement](t, call(t, s, "POST", "/v1/tasks/"+item.ID+"/attempts", token, concludeInput(item, "success"), 201))
	if get(root.ID).TotalXP != 60 || get(sql.ID).TotalXP != 180 || get(pg.ID).TotalXP != 182 {
		t.Fatal("任务奖励错误传递")
	}
	call(t, s, "POST", "/v1/task-attempts/"+award.Attempt.ID+"/reverse", token, attempt.ReverseInput{ID: apiutil.ID()}, 200)
	if get(root.ID).TotalXP != 60 || get(sql.ID).TotalXP != 120 || get(pg.ID).TotalXP != 62 {
		t.Fatal("撤销影响了专注贡献")
	}
	summary := decodeData[stats.Summary](t, call(t, s, "GET", "/v1/stats/summary", token, nil, 200))
	if summary.AllTime.FocusSeconds != 180*60 || summary.AllTime.TotalXP != 180 || summary.AllTime.TaskBonusXP != 0 {
		t.Fatalf("统计重复 %+v", summary.AllTime)
	}
	list := decodeData[[]growth.Progress](t, call(t, s, "GET", "/v1/progress", token, nil, 200))
	if len(list) != 4 {
		t.Fatal("进度列表不完整")
	}
	for _, p := range list {
		if p.TotalXP != get(p.SkillID).TotalXP {
			t.Fatal("列表与单个技能进度不一致")
		}
	}
}
