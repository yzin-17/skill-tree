package growth

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"skillatlas/internal/skill"
)

// 按当前层级从原始时间经验推导贡献，历史和新增专注使用同一算法。
// 先按来源技能汇总，再逐层乘精确的 0.5。仅在接收方合计后取整，
// 避免短专注或不同分支的小数贡献丢失。任务奖励、撤销不参与递归。
const progressCTE = `
WITH RECURSIVE owned AS (
    SELECT id, tree_id, parent_skill_id, name FROM skills WHERE user_id=$1
), events AS (
    SELECT g.id, g.skill_id, g.delta_xp, g.event_type
    FROM growth_events g
    LEFT JOIN focus_sessions f ON g.event_type='focus_accrual' AND f.id=g.source_id AND f.user_id=g.user_id
    WHERE g.user_id=$1 AND f.invalidated_at IS NULL
), earned AS (
    SELECT skill_id,
        COALESCE(sum(delta_xp) FILTER (WHERE event_type='focus_accrual'),0) AS time_xp,
        COALESCE(sum(delta_xp) FILTER (WHERE event_type IN ('task_success','reversal')),0) AS task_bonus_xp
    FROM events GROUP BY skill_id
), contributions(origin, recipient, xp, path) AS (
    SELECT s.id, s.id, e.time_xp, ARRAY[s.id]
    FROM owned s JOIN earned e ON e.skill_id=s.id WHERE e.time_xp>0
    UNION ALL
    SELECT c.origin, p.id, c.xp * 0.5, c.path || p.id
    FROM contributions c
    JOIN owned s ON s.id=c.recipient
    JOIN owned p ON p.id=s.parent_skill_id AND p.tree_id=s.tree_id
    WHERE NOT p.id=ANY(c.path)
), inherited AS (
    SELECT recipient, floor(sum(xp)) AS inherited_xp FROM contributions
    WHERE origin<>recipient GROUP BY recipient
), totals AS (
    SELECT s.id AS skill_id, COALESCE(e.time_xp,0) AS time_xp,
        COALESCE(e.task_bonus_xp,0) AS task_bonus_xp, COALESCE(i.inherited_xp,0) AS inherited_xp
    FROM owned s LEFT JOIN earned e ON e.skill_id=s.id LEFT JOIN inherited i ON i.recipient=s.id
)
`

type Snapshot struct {
	Items []Progress
	index map[string]int
}

func (s Snapshot) Get(id string) (Progress, error) {
	i, ok := s.index[strings.ToLower(id)]
	if !ok {
		return Progress{}, pgx.ErrNoRows
	}
	return s.Items[i], nil
}

// 同一条查询读取进度与前置，避免按技能数重复遍历整棵树。
func Load(ctx context.Context, q skill.Queryer, user string) (Snapshot, error) {
	var data Snapshot
	var links []struct {
		Target   string
		Name     string
		Required int64
		Skill    string
	}
	err := q.QueryRow(ctx, progressCTE+`
    , durations AS (
        SELECT skill_id, sum(effective_seconds) AS total_focus_seconds
        FROM focus_sessions WHERE user_id=$1 AND invalidated_at IS NULL GROUP BY skill_id
    )
    SELECT (SELECT COALESCE(jsonb_agg(to_jsonb(t) || jsonb_build_object('total_focus_seconds',COALESCE(d.total_focus_seconds,0)) ORDER BY t.skill_id),'[]'::jsonb)
            FROM totals t LEFT JOIN durations d USING(skill_id)),
           (SELECT COALESCE(jsonb_agg(jsonb_build_object('target',s.id,'name',s.name,'required',l.required_level,'skill',l.from_skill_id) ORDER BY s.id),'[]'::jsonb)
            FROM skill_links l JOIN owned s ON l.to_skill_id=s.id
            WHERE l.user_id=$1 AND l.link_type='prerequisite' AND l.deleted_at IS NULL)`, user).Scan(&data.Items, &links)
	if err != nil {
		return Snapshot{}, err
	}
	data.index = make(map[string]int, len(data.Items))
	for i, p := range data.Items {
		data.index[p.SkillID] = i
		data.Items[i] = Calculate(p.SkillID, p.TotalFocusSeconds, p.TimeXP, p.TaskBonusXP, p.InheritedXP)
	}
	for _, l := range links {
		current := data.Items[data.index[l.Target]].Level
		if current < l.Required {
			p := &data.Items[data.index[l.Skill]]
			p.Unlocked = false
			p.MissingPrerequisites = append(p.MissingPrerequisites, MissingPrerequisite{SkillID: l.Target, Name: l.Name, RequiredLevel: l.Required, CurrentLevel: current})
		}
	}
	return data, nil
}

func Read(ctx context.Context, q skill.Queryer, user, id string) (Progress, error) {
	snapshot, err := Load(ctx, q, user)
	if err != nil {
		return Progress{}, err
	}
	return snapshot.Get(id)
}

// 等级条件引用原始流水，子孙技能只提供实际贡献的时间经验来源。
func LevelEvidence(ctx context.Context, q skill.Queryer, user, id string) (int64, []string, bool, error) {
	var direct, bonus, inherited int64
	var ids []string
	err := q.QueryRow(ctx, progressCTE+`
    SELECT time_xp, task_bonus_xp, inherited_xp, ARRAY(
        SELECT e.id::text FROM events e
        WHERE e.skill_id=$2 OR (e.event_type='focus_accrual' AND e.delta_xp>0 AND e.skill_id IN (
            SELECT origin FROM contributions WHERE recipient=$2 AND origin<>recipient
        ))
        ORDER BY e.id LIMIT 201
    ) FROM totals WHERE skill_id=$2`, user, id).Scan(&direct, &bonus, &inherited, &ids)
	if err != nil {
		return 0, nil, false, err
	}
	return Calculate(id, 0, direct, bonus, inherited).Level, ids[:min(len(ids), 200)], len(ids) > 200, nil
}
