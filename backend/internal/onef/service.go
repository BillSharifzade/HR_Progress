package onef

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"hrprogress/internal/accounts"
	"hrprogress/internal/auth"
	"hrprogress/internal/workers"
)

type Service struct {
	repo        *Repository
	client      *Client
	workersRepo *workers.Repository
	merger      *accounts.Merger // nil: duplicate cards are left alone
	log         *slog.Logger

	mu      sync.Mutex // serialize concurrent RunSync calls (manual + cron overlap)
	running bool
}

func NewService(repo *Repository, client *Client, workersRepo *workers.Repository, merger *accounts.Merger, log *slog.Logger) *Service {
	return &Service{repo: repo, client: client, workersRepo: workersRepo, merger: merger, log: log}
}

// Configured reports whether the underlying 1F client has a base URL.
func (s *Service) Configured() bool { return s.client.Configured() }

// RunSync polls 1F once, reconciles workers, and records a sync_run row.
// triggeredBy may be nil for cron-driven runs.
func (s *Service) RunSync(ctx context.Context, trigger string, triggeredBy *uuid.UUID) (*SyncResult, error) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil, errors.New("sync already in progress")
	}
	s.running = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()

	if !s.client.Configured() {
		return nil, errors.New("1F endpoint not configured (set ONEF_BASE_URL)")
	}

	started := time.Now()
	runID, err := s.repo.StartRun(ctx, trigger, triggeredBy)
	if err != nil {
		return nil, fmt.Errorf("start run: %w", err)
	}

	res := SyncResult{RunID: runID, Status: StatusRunning}

	users, err := s.client.FetchUsers(ctx)
	if err != nil {
		res.DurationMS = int(time.Since(started).Milliseconds())
		res.Status = StatusFailed
		res.Error = err.Error()
		_ = s.repo.FinishRun(ctx, runID, res, err.Error())
		return &res, err
	}
	res.FetchedCount = len(users)

	// keep: every 1F UserID whose card should stay active. A person listed in
	// 1F with a blank department stays — that is a data gap upstream, not a
	// dismissal. A person now in an ignored department does not: they have
	// left the part of the holding this platform covers.
	keep := make([]int64, 0, len(users))
	for _, u := range users {
		if u.UserID <= 0 {
			res.SkippedCount++
			s.log.Warn("1F user missing UserID", slog.Any("user", u))
			continue
		}
		if isIgnoredDepartment(u.Department) {
			// Out-of-scope department per product policy. Don't touch the DB,
			// don't log — just tally it so admins see the filter is working.
			res.SkippedCount++
			continue
		}
		keep = append(keep, u.UserID)
		action, issues, err := s.reconcileOne(ctx, u)
		res.Issues = append(res.Issues, issues...)
		if err != nil {
			res.SkippedCount++
			if errors.Is(err, errMissingDepartment) {
				res.Issues = append(res.Issues, Issue{
					OneFUserID: u.UserID, FullName: displayName(u),
					Kind: IssueMissingDepartment, Severity: "info",
					Message: "В 1Ф не указан департамент — запись пропущена",
				})
				continue
			}
			res.Issues = append(res.Issues, Issue{
				OneFUserID: u.UserID, FullName: displayName(u),
				Kind: IssueFailed, Severity: "error",
				Message: err.Error(),
			})
			s.log.Error("1F reconcile failed",
				slog.Int64("one_f_user_id", u.UserID),
				slog.String("err", err.Error()))
			continue
		}
		switch action {
		case "created":
			res.CreatedCount++
		case "reactivated":
			res.ReactivatedCount++
			res.UpdatedCount++
			res.Issues = append(res.Issues, Issue{
				OneFUserID: u.UserID, FullName: displayName(u),
				Kind: IssueReactivated, Severity: "info",
				Message: "Снова есть в 1Ф — карточка активирована",
			})
		default:
			res.UpdatedCount++
		}
	}

	// Only a feed that actually returned people may switch cards off; an empty
	// array is far more likely an upstream fault than everyone resigning.
	if len(keep) > 0 {
		gone, would, tripped, err := s.repo.DeactivateAbsent(ctx, keep, maxDeactivateShare, minDeactivateAlways)
		switch {
		case err != nil:
			s.log.Error("1F deactivate absent", slog.String("err", err.Error()))
			res.Issues = append(res.Issues, Issue{
				Kind: IssueFailed, Severity: "error",
				Message: "Не удалось деактивировать отсутствующих в 1Ф: " + err.Error(),
			})
		case tripped:
			res.Issues = append(res.Issues, Issue{
				Kind: IssueDeactivationGuard, Severity: "warning",
				Message: fmt.Sprintf("В 1Ф отсутствуют %d активных сотрудников — больше допустимой доли (%.0f%%). "+
					"Деактивация не выполнена: проверьте выгрузку 1Ф.", would, maxDeactivateShare*100),
			})
		default:
			res.DeactivatedCount = len(gone)
			for _, d := range gone {
				res.Issues = append(res.Issues, Issue{
					OneFUserID: d.OneFUserID, FullName: d.FullName,
					Kind: IssueDeactivated, Severity: "info",
					Message: "Нет в 1Ф (или переведён в департамент вне платформы) — карточка деактивирована, история сохранена",
				})
			}
		}
	}

	// With the feed applied, cards made outside 1F that turn out to be one of
	// its people are merged into the 1F card.
	if s.merger != nil {
		res.Issues = append(res.Issues, s.mergeDuplicates(ctx)...)
	}

	res.DurationMS = int(time.Since(started).Milliseconds())
	res.Status = StatusSuccess
	if err := s.repo.FinishRun(ctx, runID, res, ""); err != nil {
		s.log.Error("1F finish run", slog.String("err", err.Error()))
	}
	return &res, nil
}

// mergeDuplicates runs the duplicate-card merge and reports it as run issues.
// A failure here never fails the sync: the feed itself was applied.
func (s *Service) mergeDuplicates(ctx context.Context) []Issue {
	rep, err := s.merger.Run(ctx, true)
	if err != nil {
		s.log.Error("1F merge duplicates", slog.String("err", err.Error()))
		return []Issue{{Kind: IssueFailed, Severity: "error",
			Message: "Не удалось проверить дубли карточек: " + err.Error()}}
	}
	var issues []Issue
	for _, r := range rep.Merged {
		basis := "совпадает телефон"
		if r.Basis == accounts.BasisName {
			basis = fmt.Sprintf("ФИО совпадает на %.0f%% в том же департаменте", r.Score*100)
		}
		msg := fmt.Sprintf("Объединена с карточкой «%s» (логин %s), созданной вне 1Ф: %s. Данные перенесены, запись — в истории сотрудника",
			r.Dup.FullName, r.Dup.Username, basis)
		if r.LoginMoved {
			msg += fmt.Sprintf("; вход по логину %s сохранён", r.Dup.Username)
		}
		issues = append(issues, Issue{OneFUserID: derefInt64(r.Keep.OneFUserID), FullName: r.Keep.FullName,
			Kind: IssueMerged, Severity: "info", Message: msg})
		s.log.Info("1F merged duplicate card", slog.String("dup", r.Dup.ID.String()), slog.String("keep", r.Keep.ID.String()))
	}
	for _, f := range rep.Failed {
		issues = append(issues, Issue{OneFUserID: derefInt64(f.Keep.OneFUserID), FullName: f.Keep.FullName,
			Kind: IssueFailed, Severity: "error",
			Message: fmt.Sprintf("Не удалось объединить с карточкой «%s»: %s", f.Dup.FullName, f.Err)})
	}
	for _, sp := range rep.Suspects {
		issues = append(issues, Issue{FullName: sp.Dup.FullName, Kind: IssueDuplicateSuspect, Severity: "warning",
			Message: "Возможный дубль карточки (нет в 1Ф): " + sp.Reason})
	}
	return issues
}

func derefInt64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// Deactivation safety valve: never switch off more than this share of the
// active 1F-linked cards in one run, unless it is only a handful of people.
const (
	maxDeactivateShare  = 0.15
	minDeactivateAlways = 5
)

var errMissingDepartment = errors.New("missing Department")

func displayName(u OneFUser) string {
	if n := strings.TrimSpace(u.DisplayName); n != "" {
		return n
	}
	return strings.TrimSpace(u.LastName + " " + u.FirstName)
}

// reconcileOne returns "created" | "updated" | "reactivated" on success, plus
// any non-fatal findings for the run's issue list.
func (s *Service) reconcileOne(ctx context.Context, u OneFUser) (string, []Issue, error) {
	var issues []Issue
	// Resolve dept + section (auto-create on first sight).
	deptName := strings.TrimSpace(u.Department)
	if deptName == "" {
		return "", nil, errMissingDepartment
	}
	deptID, err := s.repo.FindOrCreateDepartment(ctx, deptName)
	if err != nil {
		return "", nil, fmt.Errorf("dept %q: %w", deptName, err)
	}

	var sectionIDPtr *uuid.UUID
	if otdel := strings.TrimSpace(u.Otdel); otdel != "" {
		sid, err := s.repo.FindOrCreateSection(ctx, deptID, otdel)
		if err != nil {
			return "", nil, fmt.Errorf("section %q: %w", otdel, err)
		}
		sectionIDPtr = &sid
	}

	gradeID, err := s.repo.GradeIDByLevel(ctx, InferGradeLevel(u.Dolzhnost))
	if err != nil {
		return "", nil, fmt.Errorf("grade lookup: %w", err)
	}

	birthDate := parseISODate(u.BirthDate)
	hiredAt := parseDottedDate(u.DateHired)
	fullName := displayName(u)

	emailPtr, emailOK := normalizeEmail(u.Email)
	if !emailOK {
		issues = append(issues, Issue{
			OneFUserID: u.UserID, FullName: fullName,
			Kind: IssueEmailInvalid, Severity: "warning",
			Message: fmt.Sprintf("Некорректный email в 1Ф («%s») — не сохранён", strings.TrimSpace(u.Email)),
		})
	}
	phonePtr := optionalString(u.PhoneNumber)
	positionPtr := optionalString(u.Dolzhnost)
	var managerPtr *int64
	if u.Manager > 0 {
		m := u.Manager
		managerPtr = &m
	}
	deptIDPtr := &deptID

	emailConflict := func() Issue {
		return Issue{
			OneFUserID: u.UserID, FullName: fullName,
			Kind: IssueEmailConflict, Severity: "warning",
			Message: fmt.Sprintf("Email %s в 1Ф указан и у другого сотрудника — карточка синхронизирована без него. "+
				"Исправьте email в 1Ф.", *emailPtr),
		}
	}

	match, err := s.repo.FindByOneFUserID(ctx, u.UserID)
	if err != nil {
		return "", nil, fmt.Errorf("lookup: %w", err)
	}

	var userID uuid.UUID
	var action string
	if match == nil {
		username, err := s.uniqueUsername(ctx, fullName)
		if err != nil {
			return "", nil, fmt.Errorf("username: %w", err)
		}
		pwd, err := auth.GenerateTempPassword()
		if err != nil {
			return "", nil, fmt.Errorf("password gen: %w", err)
		}
		hash, err := auth.HashPassword(pwd)
		if err != nil {
			return "", nil, fmt.Errorf("password hash: %w", err)
		}
		in := CreateWorkerInput{
			Username:          username,
			PasswordHash:      hash,
			FullName:          fullName,
			Email:             emailPtr,
			PhoneNumber:       phonePtr,
			BirthDate:         birthDate,
			HiredAt:           hiredAt,
			DepartmentID:      deptIDPtr,
			SectionID:         sectionIDPtr,
			GradeID:           gradeID,
			Position:          positionPtr,
			OneFUserID:        u.UserID,
			OneFManagerUserID: managerPtr,
			OneFIsManager:     u.IsManager == 1,
		}
		userID, err = s.repo.InsertWorker(ctx, in)
		if errors.Is(err, ErrEmailTaken) {
			issues = append(issues, emailConflict())
			in.Email = nil
			userID, err = s.repo.InsertWorker(ctx, in)
		}
		if err != nil {
			return "", issues, fmt.Errorf("insert: %w", err)
		}
		action = "created"
	} else {
		in := UpdateWorkerInput{
			FullName:          fullName,
			Email:             emailPtr,
			PhoneNumber:       phonePtr,
			BirthDate:         birthDate,
			HiredAt:           hiredAt,
			DepartmentID:      deptIDPtr,
			SectionID:         sectionIDPtr,
			Position:          positionPtr,
			OneFManagerUserID: managerPtr,
			OneFIsManager:     u.IsManager == 1,
			GradeID:           gradeID,
		}
		reactivated, err := s.repo.UpdateWorker(ctx, match.ID, in)
		if errors.Is(err, ErrEmailTaken) {
			issues = append(issues, emailConflict())
			in.KeepEmail = true
			reactivated, err = s.repo.UpdateWorker(ctx, match.ID, in)
		}
		if err != nil {
			return "", issues, fmt.Errorf("update: %w", err)
		}
		userID = match.ID
		action = "updated"
		if reactivated {
			action = "reactivated"
		}
	}

	// Manager role derivation:
	//   IsManager=1 + Otdel set  → SECTION_HEAD scoped to that section
	//   IsManager=1 + Otdel null → DEPT_HEAD scoped to dept
	// Granted idempotently; never revoked (HR admin owns role removal).
	if u.IsManager == 1 {
		if sectionIDPtr != nil {
			if err := s.repo.GrantSectionHead(ctx, userID, *sectionIDPtr, deptID); err != nil {
				s.log.Error("grant SECTION_HEAD",
					slog.String("user_id", userID.String()),
					slog.String("err", err.Error()))
			}
		} else {
			if err := s.repo.GrantDeptHead(ctx, userID, deptID); err != nil {
				s.log.Error("grant DEPT_HEAD",
					slog.String("user_id", userID.String()),
					slog.String("err", err.Error()))
			}
		}
	}

	return action, issues, nil
}

func (s *Service) ListRuns(ctx context.Context, limit int) ([]SyncRun, error) {
	return s.repo.ListRuns(ctx, limit)
}

// --- helpers ---

func (s *Service) uniqueUsername(ctx context.Context, fullName string) (string, error) {
	base := workers.UsernameBase(fullName)
	if base == "" {
		base = "user"
	}
	return s.workersRepo.UniqueUsername(ctx, base)
}

func parseISODate(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil
	}
	return &t
}

func parseDottedDate(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	t, err := time.Parse("02.01.2006", s)
	if err != nil {
		return nil
	}
	return &t
}

// normalizeEmail turns 1F's email field into something safe to store. 1F
// uses "-" and blanks as placeholders, and a placeholder that reaches the
// unique index locks the next person who carries the same one out of the sync
// entirely (that is exactly what happened to two employees). ok=false flags a
// non-empty value that was dropped, so the run can report it.
func normalizeEmail(raw string) (email *string, ok bool) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil, true
	}
	at := strings.Index(v, "@")
	if at <= 0 || at == len(v)-1 || strings.ContainsAny(v, " \t,;") || strings.Count(v, "@") != 1 {
		return nil, false
	}
	return &v, true
}

func optionalString(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}
