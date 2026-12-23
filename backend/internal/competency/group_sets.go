package competency

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Sets of learning groups: which campaigns a set is formed from, its groups,
// manual moves, confirmation and journal.

// GroupSetError is a refusal the user can act on; Message is shown as is.
type GroupSetError struct{ Code, Message string }

func (e *GroupSetError) Error() string { return e.Message }

func setErr(code, format string, args ...any) error {
	return &GroupSetError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// groupsReady: groups are formed only from results HR has confirmed.
func groupsReady(status string) bool {
	return status == StatusConfirmed || status == StatusPublished
}

// ── Forming ──────────────────────────────────────────────────────────────────

// FormGroupSet creates a set (setID nil) or forms an existing one again, in
// one transaction. Forming again drops manual moves and the confirmation.
func (r *Repository) FormGroupSet(ctx context.Context, setID *uuid.UUID, title string, size int, periodIDs []uuid.UUID, actorID uuid.UUID) (uuid.UUID, error) {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)

	var id uuid.UUID
	if setID == nil {
		err = tx.QueryRow(ctx, `
			INSERT INTO learning_group_sets (title, group_size, created_by) VALUES ($1, $2, $3) RETURNING id`,
			title, size, actorID).Scan(&id)
	} else {
		err = tx.QueryRow(ctx, `
			UPDATE learning_group_sets
			SET title = $2, group_size = $3, formed_at = now(), confirmed_at = NULL, confirmed_by = NULL
			WHERE id = $1 RETURNING id`, *setID, title, size).Scan(&id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}

	titles, err := lockSetPeriods(ctx, tx, id, periodIDs)
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM learning_group_set_periods WHERE set_id = $1`, id); err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO learning_group_set_periods (set_id, period_id) SELECT $1, unnest($2::uuid[])`,
		id, periodIDs); err != nil {
		return uuid.Nil, err
	}

	marks, err := fetchSetMarks(ctx, tx, id)
	if err != nil {
		return uuid.Nil, err
	}
	people := rankPeople(marks)
	if len(people) == 0 {
		return uuid.Nil, setErr("NO_MARKS", "В выбранных кампаниях нет оценок асессоров: группы формировать не из чего")
	}

	if _, err := tx.Exec(ctx, `DELETE FROM learning_groups WHERE set_id = $1`, id); err != nil {
		return uuid.Nil, err
	}
	groups := cutGroups(people, size)
	position := 0
	for i, g := range groups {
		var groupID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO learning_groups (set_id, group_no) VALUES ($1, $2) RETURNING id`, id, i+1).Scan(&groupID); err != nil {
			return uuid.Nil, err
		}
		for _, p := range g {
			position++
			if _, err := tx.Exec(ctx, `
				INSERT INTO learning_group_members (group_id, set_id, period_id, user_id, avg_score, position)
				VALUES ($1, $2, $3, $4, $5, $6)`, groupID, id, p.PeriodID, p.UserID, p.Avg, position); err != nil {
				return uuid.Nil, err
			}
		}
		if err := storeGroupAnalysis(ctx, tx, groupID, marks); err != nil {
			return uuid.Nil, err
		}
	}

	if err := journalSet(ctx, tx, id, nil, "form_groups", map[string]any{
		"group_size": size, "groups": len(groups), "ranked": len(people), "campaigns": titles,
	}, actorID); err != nil {
		return uuid.Nil, err
	}
	return id, tx.Commit(ctx)
}

// lockSetPeriods checks that every campaign may be in the set and holds its
// status until the groups are written. Returns the campaigns' titles.
func lockSetPeriods(ctx context.Context, tx pgx.Tx, setID uuid.UUID, periodIDs []uuid.UUID) ([]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT title, status FROM assessment_periods WHERE id = ANY($1) ORDER BY title FOR NO KEY UPDATE`, periodIDs)
	if err != nil {
		return nil, err
	}
	var titles, unready []string
	for rows.Next() {
		var title, status string
		if err := rows.Scan(&title, &status); err != nil {
			rows.Close()
			return nil, err
		}
		titles = append(titles, title)
		if !groupsReady(status) {
			unready = append(unready, "«"+title+"»")
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(titles) != len(periodIDs) {
		return nil, setErr("BAD_CAMPAIGN", "Одной из выбранных кампаний больше нет. Обновите страницу")
	}
	if len(unready) > 0 {
		return nil, setErr("NOT_CONFIRMED", "Сначала подтвердите результаты: %s", strings.Join(unready, ", "))
	}

	var campaign, set string
	err = tx.QueryRow(ctx, `
		SELECT p.title, s.title
		FROM learning_group_set_periods sp
		JOIN assessment_periods p ON p.id = sp.period_id
		JOIN learning_group_sets s ON s.id = sp.set_id
		WHERE sp.period_id = ANY($1) AND sp.set_id <> $2
		ORDER BY p.title LIMIT 1`, periodIDs, setID).Scan(&campaign, &set)
	if err == nil {
		return nil, setErr("CAMPAIGN_TAKEN", "Кампания «%s» уже входит в набор «%s»", campaign, set)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return titles, nil
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// fetchSetMarks returns the assessor marks a set is ranked by.
func fetchSetMarks(ctx context.Context, q querier, setID uuid.UUID) ([]assessorMark, error) {
	rows, err := q.Query(ctx, `
		SELECT s.employee_id, s.period_id, s.competency_id, s.score::float8,
		       COALESCE(s.assessed_at, p.period_end::timestamptz)
		FROM learning_group_set_periods sp
		JOIN assessment_periods p ON p.id = sp.period_id
		JOIN assessment_scores s ON s.period_id = sp.period_id
		JOIN assessment_assessees aa ON aa.period_id = s.period_id AND aa.user_id = s.employee_id
		WHERE sp.set_id = $1 AND s.assessor_role = 'ASSESSOR' AND s.score IS NOT NULL`, setID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]assessorMark, 0)
	for rows.Next() {
		var m assessorMark
		if err := rows.Scan(&m.EmployeeID, &m.PeriodID, &m.CompetencyID, &m.Score, &m.On); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return latestOnly(out), rows.Err()
}

// storeGroupAnalysis (re)writes everything derived from who is in the group:
// score range, per-competency figures, strong side and development zones.
func storeGroupAnalysis(ctx context.Context, tx pgx.Tx, groupID uuid.UUID, marks []assessorMark) error {
	rows, err := tx.Query(ctx, `SELECT user_id FROM learning_group_members WHERE group_id = $1`, groupID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	members := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		members[id] = true
	}
	stats := groupStats(marks, members)
	strength, zones := strengthAndZones(stats)

	var strengthID, strengthScore any
	if strength != nil {
		strengthID, strengthScore = strength.CompetencyID, strength.Avg
	}
	// An emptied group keeps its number but has no figures (min of no rows is NULL).
	if _, err := tx.Exec(ctx, `
		UPDATE learning_groups SET
		    score_min = (SELECT min(avg_score) FROM learning_group_members WHERE group_id = $1),
		    score_max = (SELECT max(avg_score) FROM learning_group_members WHERE group_id = $1),
		    strength_competency_id = $2, strength_score = $3
		WHERE id = $1`, groupID, strengthID, strengthScore); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM learning_group_competencies WHERE group_id = $1`, groupID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM learning_group_dev_zones WHERE group_id = $1`, groupID); err != nil {
		return err
	}
	for _, s := range stats {
		if _, err := tx.Exec(ctx, `
			INSERT INTO learning_group_competencies (group_id, competency_id, avg_score, min_score, max_score)
			VALUES ($1, $2, $3, $4, $5)`, groupID, s.CompetencyID, s.Avg, s.Min, s.Max); err != nil {
			return err
		}
	}
	for i, z := range zones {
		if _, err := tx.Exec(ctx, `
			INSERT INTO learning_group_dev_zones (group_id, competency_id, avg_score, rank)
			VALUES ($1, $2, $3, $4)`, groupID, z.CompetencyID, z.Avg, i+1); err != nil {
			return err
		}
	}
	return nil
}

func journalSet(ctx context.Context, tx pgx.Tx, setID uuid.UUID, groupID *uuid.UUID, action string, detail map[string]any, actorID uuid.UUID) error {
	var raw []byte
	if detail != nil {
		raw, _ = json.Marshal(detail)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO learning_group_journal (set_id, group_id, action, detail, actor_id)
		VALUES ($1, $2, $3, $4, $5)`, setID, groupID, action, raw, actorID)
	return err
}

// ── Reading ──────────────────────────────────────────────────────────────────

func (r *Repository) ListGroupSets(ctx context.Context) ([]GroupSetSummary, error) {
	rows, err := r.db.Query(ctx, `
		SELECT s.id, s.title, s.group_size, s.formed_at, s.confirmed_at,
		       (SELECT count(*) FROM learning_groups g WHERE g.set_id = s.id),
		       (SELECT count(*) FROM learning_group_members m WHERE m.set_id = s.id),
		       ARRAY(SELECT p.title FROM learning_group_set_periods sp
		             JOIN assessment_periods p ON p.id = sp.period_id
		             WHERE sp.set_id = s.id ORDER BY p.title)
		FROM learning_group_sets s
		ORDER BY s.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]GroupSetSummary, 0)
	for rows.Next() {
		var s GroupSetSummary
		if err := rows.Scan(&s.ID, &s.Title, &s.GroupSize, &s.FormedAt, &s.ConfirmedAt, &s.Groups, &s.People, &s.Campaigns); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ListGroupCampaigns lists the campaigns a set can be formed from, together
// with those not confirmed yet, so HR sees what is still missing. Matrix-page
// periods (always draft, no assessees) are not campaigns in this sense.
func (r *Repository) ListGroupCampaigns(ctx context.Context) ([]GroupCampaign, error) {
	return r.queryGroupCampaigns(ctx, `p.status <> 'draft'`)
}

func (r *Repository) queryGroupCampaigns(ctx context.Context, where string, args ...any) ([]GroupCampaign, error) {
	rows, err := r.db.Query(ctx, `
		SELECT p.id, p.title, p.status, p.period_start, p.period_end, a.people, a.ranked, s.id, s.title
		FROM assessment_periods p
		JOIN LATERAL (
		    SELECT count(*) AS people,
		           count(*) FILTER (WHERE EXISTS (
		               SELECT 1 FROM assessment_scores x
		               WHERE x.period_id = aa.period_id AND x.employee_id = aa.user_id
		                 AND x.assessor_role = 'ASSESSOR' AND x.score IS NOT NULL)) AS ranked
		    FROM assessment_assessees aa WHERE aa.period_id = p.id) a ON a.people > 0
		LEFT JOIN learning_group_set_periods sp ON sp.period_id = p.id
		LEFT JOIN learning_group_sets s ON s.id = sp.set_id
		WHERE `+where+`
		ORDER BY p.period_start DESC, p.title`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]GroupCampaign, 0)
	for rows.Next() {
		var c GroupCampaign
		if err := rows.Scan(&c.ID, &c.Title, &c.Status, &c.PeriodStart, &c.PeriodEnd, &c.People, &c.Ranked, &c.SetID, &c.SetTitle); err != nil {
			return nil, err
		}
		c.Ready = groupsReady(c.Status)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *Repository) GetGroupSet(ctx context.Context, id uuid.UUID) (GroupSet, error) {
	var s GroupSet
	err := r.db.QueryRow(ctx, `
		SELECT id, title, group_size, formed_at, confirmed_at FROM learning_group_sets WHERE id = $1`, id).
		Scan(&s.ID, &s.Title, &s.GroupSize, &s.FormedAt, &s.ConfirmedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	if err != nil {
		return s, err
	}
	if s.Campaigns, err = r.queryGroupCampaigns(ctx, `sp.set_id = $1`, id); err != nil {
		return s, err
	}
	if s.Groups, err = r.listSetGroups(ctx, id); err != nil {
		return s, err
	}
	if s.Ungrouped, err = r.listUngrouped(ctx, id); err != nil {
		return s, err
	}
	marks, err := fetchSetMarks(ctx, r.db, id)
	if err != nil {
		return s, err
	}
	s.Stale = groupsStale(s.Groups, marks)
	return s, nil
}

func (r *Repository) listSetGroups(ctx context.Context, setID uuid.UUID) ([]LearningGroup, error) {
	rows, err := r.db.Query(ctx, `
		SELECT g.id, g.group_no, g.score_min, g.score_max, g.strength_competency_id, COALESCE(c.name, ''), g.strength_score
		FROM learning_groups g
		LEFT JOIN competencies c ON c.id = g.strength_competency_id
		WHERE g.set_id = $1 ORDER BY g.group_no`, setID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := make([]LearningGroup, 0)
	index := map[uuid.UUID]int{}
	for rows.Next() {
		g := LearningGroup{Members: []GroupMember{}, DevZones: []DevZone{}, Competencies: []GroupCompetency{}}
		if err := rows.Scan(&g.ID, &g.GroupNo, &g.ScoreMin, &g.ScoreMax, &g.StrengthCompetencyID, &g.StrengthName, &g.StrengthScore); err != nil {
			return nil, err
		}
		index[g.ID] = len(groups)
		groups = append(groups, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	mRows, err := r.db.Query(ctx, `
		SELECT m.id, m.group_id, m.user_id, u.full_name, u.is_active, COALESCE(d.code, ''), COALESCE(d.name, ''),
		       m.avg_score, m.position
		FROM learning_group_members m
		JOIN users u ON u.id = m.user_id
		LEFT JOIN departments d ON d.id = u.department_id
		WHERE m.set_id = $1 ORDER BY m.position`, setID)
	if err != nil {
		return nil, err
	}
	defer mRows.Close()
	for mRows.Next() {
		var m GroupMember
		if err := mRows.Scan(&m.ID, &m.GroupID, &m.UserID, &m.FullName, &m.IsActive, &m.DepartmentCode, &m.DepartmentName,
			&m.AvgScore, &m.Position); err != nil {
			return nil, err
		}
		g := &groups[index[m.GroupID]]
		g.Members = append(g.Members, m)
	}
	if err := mRows.Err(); err != nil {
		return nil, err
	}

	zRows, err := r.db.Query(ctx, `
		SELECT z.group_id, z.competency_id, c.name, z.avg_score, z.rank
		FROM learning_group_dev_zones z
		JOIN learning_groups g ON g.id = z.group_id
		JOIN competencies c ON c.id = z.competency_id
		WHERE g.set_id = $1 ORDER BY z.rank`, setID)
	if err != nil {
		return nil, err
	}
	defer zRows.Close()
	for zRows.Next() {
		var groupID uuid.UUID
		var z DevZone
		if err := zRows.Scan(&groupID, &z.CompetencyID, &z.CompetencyName, &z.AvgScore, &z.Rank); err != nil {
			return nil, err
		}
		g := &groups[index[groupID]]
		g.DevZones = append(g.DevZones, z)
	}
	if err := zRows.Err(); err != nil {
		return nil, err
	}

	cRows, err := r.db.Query(ctx, `
		SELECT x.group_id, x.competency_id, c.name, x.avg_score, x.min_score, x.max_score
		FROM learning_group_competencies x
		JOIN learning_groups g ON g.id = x.group_id
		JOIN competencies c ON c.id = x.competency_id
		WHERE g.set_id = $1 ORDER BY x.avg_score, c.name`, setID)
	if err != nil {
		return nil, err
	}
	defer cRows.Close()
	for cRows.Next() {
		var groupID uuid.UUID
		var c GroupCompetency
		if err := cRows.Scan(&groupID, &c.CompetencyID, &c.CompetencyName, &c.AvgScore, &c.MinScore, &c.MaxScore); err != nil {
			return nil, err
		}
		g := &groups[index[groupID]]
		g.Competencies = append(g.Competencies, c)
	}
	return groups, cRows.Err()
}

// listUngrouped names the assessees of the set's campaigns who are in none of
// its groups: nobody has an assessor's mark for them.
func (r *Repository) listUngrouped(ctx context.Context, setID uuid.UUID) ([]UngroupedPerson, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT ON (u.full_name, u.id) u.id, u.full_name, u.is_active, COALESCE(d.code, ''), COALESCE(d.name, ''), p.title
		FROM learning_group_set_periods sp
		JOIN assessment_periods p ON p.id = sp.period_id
		JOIN assessment_assessees aa ON aa.period_id = sp.period_id
		JOIN users u ON u.id = aa.user_id
		LEFT JOIN departments d ON d.id = u.department_id
		WHERE sp.set_id = $1
		  AND NOT EXISTS (SELECT 1 FROM learning_group_members m WHERE m.set_id = $1 AND m.user_id = aa.user_id)
		ORDER BY u.full_name, u.id, p.period_end DESC`, setID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]UngroupedPerson, 0)
	for rows.Next() {
		var p UngroupedPerson
		if err := rows.Scan(&p.UserID, &p.FullName, &p.IsActive, &p.DepartmentCode, &p.DepartmentName, &p.CampaignTitle); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *Repository) ListGroupSetJournal(ctx context.Context, setID uuid.UUID) ([]GroupJournalEntry, error) {
	rows, err := r.db.Query(ctx, `
		SELECT j.id, j.action, j.detail, COALESCE(u.full_name, ''), j.at
		FROM learning_group_journal j
		LEFT JOIN users u ON u.id = j.actor_id
		WHERE j.set_id = $1 ORDER BY j.at DESC LIMIT 500`, setID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]GroupJournalEntry, 0)
	for rows.Next() {
		var e GroupJournalEntry
		var detail []byte
		if err := rows.Scan(&e.ID, &e.Action, &detail, &e.ActorName, &e.At); err != nil {
			return nil, err
		}
		e.Detail = detail
		out = append(out, e)
	}
	return out, rows.Err()
}

// ── Manual work (FR-AS13.11) ─────────────────────────────────────────────────

// MoveGroupMember moves a person to another group of the set and recounts both.
func (r *Repository) MoveGroupMember(ctx context.Context, setID, userID, toGroupID, actorID uuid.UUID) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// One change of a set at a time: a move must not race a new forming.
	if err := tx.QueryRow(ctx, `SELECT id FROM learning_group_sets WHERE id = $1 FOR UPDATE`, setID).Scan(&setID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	var from uuid.UUID
	var fromNo, toNo int
	var name string
	err = tx.QueryRow(ctx, `
		SELECT g.id, g.group_no, u.full_name
		FROM learning_group_members m
		JOIN learning_groups g ON g.id = m.group_id
		JOIN users u ON u.id = m.user_id
		WHERE m.set_id = $1 AND m.user_id = $2`, setID, userID).Scan(&from, &fromNo, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return setErr("NOT_MEMBER", "Этого сотрудника нет в группах набора. Обновите страницу")
	}
	if err != nil {
		return err
	}
	err = tx.QueryRow(ctx, `SELECT group_no FROM learning_groups WHERE id = $1 AND set_id = $2`, toGroupID, setID).Scan(&toNo)
	if errors.Is(err, pgx.ErrNoRows) {
		return setErr("NO_GROUP", "Этой группы больше нет: группы сформированы заново. Обновите страницу")
	}
	if err != nil {
		return err
	}
	if from == toGroupID {
		return nil
	}

	if _, err := tx.Exec(ctx, `
		UPDATE learning_group_members SET group_id = $1 WHERE set_id = $2 AND user_id = $3`, toGroupID, setID, userID); err != nil {
		return err
	}
	marks, err := fetchSetMarks(ctx, tx, setID)
	if err != nil {
		return err
	}
	for _, g := range []uuid.UUID{from, toGroupID} {
		if err := storeGroupAnalysis(ctx, tx, g, marks); err != nil {
			return err
		}
	}
	if err := journalSet(ctx, tx, setID, &toGroupID, "move_member", map[string]any{
		"user_id": userID.String(), "user": name, "from": fromNo, "to": toNo,
	}, actorID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ConfirmGroupSet makes the distribution final. Refused while a campaign of
// the set is back under review: its marks may still change.
func (r *Repository) ConfirmGroupSet(ctx context.Context, setID, actorID uuid.UUID) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		UPDATE learning_group_sets SET confirmed_at = now(), confirmed_by = $2 WHERE id = $1`, setID, actorID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	rows, err := tx.Query(ctx, `
		SELECT p.id FROM learning_group_set_periods sp JOIN assessment_periods p ON p.id = sp.period_id
		WHERE sp.set_id = $1`, setID)
	if err != nil {
		return err
	}
	periods, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	if _, err := lockSetPeriods(ctx, tx, setID, periods); err != nil {
		return err
	}
	if err := journalSet(ctx, tx, setID, nil, "confirm_groups", nil, actorID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// DeleteGroupSet removes an unconfirmed set, freeing its campaigns.
func (r *Repository) DeleteGroupSet(ctx context.Context, setID uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM learning_group_sets WHERE id = $1 AND confirmed_at IS NULL`, setID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM learning_group_sets WHERE id = $1)`, setID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return setErr("CONFIRMED", "Группы подтверждены: такой набор удалить нельзя")
	}
	return ErrNotFound
}

// groupSetOfPeriod names the set a campaign is in, or "".
func (r *Repository) groupSetOfPeriod(ctx context.Context, periodID uuid.UUID) (string, error) {
	var title string
	err := r.db.QueryRow(ctx, `
		SELECT s.title FROM learning_group_set_periods sp JOIN learning_group_sets s ON s.id = sp.set_id
		WHERE sp.period_id = $1`, periodID).Scan(&title)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return title, err
}

// ── Service ──────────────────────────────────────────────────────────────────

func (s *Service) ListGroupSets(ctx context.Context) ([]GroupSetSummary, error) {
	return s.repo.ListGroupSets(ctx)
}

func (s *Service) ListGroupCampaigns(ctx context.Context) ([]GroupCampaign, error) {
	return s.repo.ListGroupCampaigns(ctx)
}

func (s *Service) GetGroupSet(ctx context.Context, id uuid.UUID) (GroupSet, error) {
	return s.repo.GetGroupSet(ctx, id)
}

func (s *Service) ListGroupSetJournal(ctx context.Context, id uuid.UUID) ([]GroupJournalEntry, error) {
	return s.repo.ListGroupSetJournal(ctx, id)
}

// FormGroupSet creates the set (id nil) or forms it again, and returns it.
func (s *Service) FormGroupSet(ctx context.Context, id *uuid.UUID, req FormGroupSetRequest, actorID uuid.UUID) (GroupSet, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return GroupSet{}, setErr("NO_TITLE", "Укажите название")
	}
	size := req.GroupSize
	if size == 0 {
		size = defaultGroupSize
	}
	seen := map[uuid.UUID]bool{}
	periods := make([]uuid.UUID, 0, len(req.PeriodIDs))
	for _, p := range req.PeriodIDs {
		if !seen[p] {
			seen[p] = true
			periods = append(periods, p)
		}
	}
	setID, err := s.repo.FormGroupSet(ctx, id, title, size, periods, actorID)
	if err != nil {
		return GroupSet{}, err
	}
	return s.repo.GetGroupSet(ctx, setID)
}

func (s *Service) MoveGroupMember(ctx context.Context, setID uuid.UUID, req MoveMemberRequest, actorID uuid.UUID) (GroupSet, error) {
	if err := s.repo.MoveGroupMember(ctx, setID, req.UserID, req.ToGroupID, actorID); err != nil {
		return GroupSet{}, err
	}
	return s.repo.GetGroupSet(ctx, setID)
}

func (s *Service) ConfirmGroupSet(ctx context.Context, setID, actorID uuid.UUID) (GroupSet, error) {
	if err := s.repo.ConfirmGroupSet(ctx, setID, actorID); err != nil {
		return GroupSet{}, err
	}
	return s.repo.GetGroupSet(ctx, setID)
}

func (s *Service) DeleteGroupSet(ctx context.Context, setID uuid.UUID) error {
	return s.repo.DeleteGroupSet(ctx, setID)
}
