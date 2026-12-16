package service

import (
	"context"
	cryptorand "crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"time"

	apperrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var shrineTimezone = time.FixedZone("UTC+8", 8*60*60)

type ShrineOffering struct {
	Guardian string  `json:"guardian"`
	Fortune  int     `json:"fortune"`
	Amount   float64 `json:"amount_usd"`
}

type ShrineStatus struct {
	Day                string          `json:"day"`
	NextReset          time.Time       `json:"next_reset"`
	MinUSD             float64         `json:"min_usd"`
	MaxUSD             float64         `json:"max_usd"`
	WeeklyCapUSD       float64         `json:"weekly_cap_usd"`
	WeeklyEarnedUSD    float64         `json:"weekly_earned_usd"`
	WeeklyRemainingUSD float64         `json:"weekly_remaining_usd"`
	WeeklyReset        time.Time       `json:"weekly_reset"`
	WeeklyCapReached   bool            `json:"weekly_cap_reached"`
	ReadOnlyFortune    int             `json:"read_only_fortune,omitempty"`
	Offering           *ShrineOffering `json:"offering"`
}

// IDs 0–11 belong to earlier collections and must still resolve on old receipts.
// Keep in sync with anthology.ts: 8 and 39 are coprime, so all 39 entries
// appear once per cycle, with a novel or quotation (43–50) every 4–5 days.
// The UTC day containing the next Beijing midnight (16:00 UTC) is the reward day.
func (s *ShrineStatus) dailyFortune(userID int64) int {
	const first, count, stride = 12, 39, 8
	day := s.NextReset.Unix() / 86400
	return first + int((day+userID%count)*stride%count)
}

type CyberShrineService struct {
	db         *sql.DB
	billing    *BillingCacheService
	authCache  APIKeyAuthCacheInvalidator
	settings   *SettingService
	now        func() time.Time
	drawReward func(min, max int64) (int64, error)
}

func NewCyberShrineService(db *sql.DB, billing *BillingCacheService, authCache APIKeyAuthCacheInvalidator, settings *SettingService) *CyberShrineService {
	return &CyberShrineService{db: db, billing: billing, authCache: authCache, settings: settings, now: time.Now, drawReward: drawShrineReward}
}

func (s *CyberShrineService) today(policy CyberShrineRewardPolicy) *ShrineStatus {
	now := s.now().In(shrineTimezone)
	reset := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, shrineTimezone)
	daysSinceMonday := (int(now.Weekday()) + 6) % 7
	weekStart := time.Date(now.Year(), now.Month(), now.Day()-daysSinceMonday, 0, 0, 0, 0, shrineTimezone)
	return &ShrineStatus{Day: now.Format(time.DateOnly), NextReset: reset, MinUSD: policy.MinUSD, MaxUSD: policy.MaxUSD, WeeklyCapUSD: policy.WeeklyCapUSD, WeeklyReset: weekStart.AddDate(0, 0, 7)}
}

const shrineReceiptSQL = `SELECT guardian, fortune, amount FROM cyber_shrine_offerings WHERE user_id=$1 AND reward_day=$2`
const shrineWeeklyCentsSQL = `SELECT CEIL(COALESCE(SUM(amount),0)*100)::bigint FROM cyber_shrine_offerings WHERE user_id=$1 AND reward_day >= $2::date AND reward_day < $3::date`

func (s *ShrineStatus) setWeeklyCents(earned int64) int64 {
	cap, _ := shrineCents(s.WeeklyCapUSD)
	remaining := cap - earned
	if remaining < 0 {
		remaining = 0
	}
	s.WeeklyEarnedUSD = float64(earned) / 100
	s.WeeklyRemainingUSD = float64(remaining) / 100
	s.WeeklyCapReached = remaining == 0
	return remaining
}

func (s *ShrineStatus) weekDates() (string, string) {
	return s.WeeklyReset.AddDate(0, 0, -7).Format(time.DateOnly), s.WeeklyReset.Format(time.DateOnly)
}

func drawShrineReward(min, max int64) (int64, error) {
	n, err := cryptorand.Int(cryptorand.Reader, big.NewInt(max-min+1))
	if err != nil {
		return 0, err
	}
	return min + n.Int64(), nil
}

func (s *CyberShrineService) Status(ctx context.Context, userID int64) (*ShrineStatus, error) {
	policy, err := s.settings.GetCyberShrineRewardPolicy(ctx)
	if err != nil {
		return nil, err
	}
	status := s.today(policy)
	start, end := status.weekDates()
	var earned int64
	if err := s.db.QueryRowContext(ctx, shrineWeeklyCentsSQL, userID, start, end).Scan(&earned); err != nil {
		return nil, err
	}
	status.setWeeklyCents(earned)
	var receipt ShrineOffering
	err = s.db.QueryRowContext(ctx, shrineReceiptSQL, userID, status.Day).Scan(&receipt.Guardian, &receipt.Fortune, &receipt.Amount)
	if errors.Is(err, sql.ErrNoRows) {
		if status.WeeklyCapReached {
			status.ReadOnlyFortune = status.dailyFortune(userID)
		}
		return status, nil
	}
	if err != nil {
		return nil, err
	}
	status.Offering = &receipt
	return status, nil
}

func validShrineGuardian(guardian string) bool {
	switch guardian {
	case "gpt", "claude", "gemini", "deepseek":
		return true
	default:
		return false
	}
}

func (s *CyberShrineService) Offer(ctx context.Context, userID int64, guardian, day string) (*ShrineStatus, error) {
	if !validShrineGuardian(guardian) {
		return nil, apperrors.BadRequest("INVALID_GUARDIAN", "Unknown shrine guardian")
	}
	policy, err := s.settings.GetCyberShrineRewardPolicy(ctx)
	if err != nil {
		return nil, err
	}
	status := s.today(policy)
	// Bind the gesture to the day shown. Replaying after midnight must never spend tomorrow's check-in.
	if day != status.Day {
		return nil, apperrors.Conflict("SHRINE_DAY_CHANGED", "Refresh the shrine for the new day")
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Serialize every award for this user across days, processes and instances.
	// The persisted ledger, not browser state or a Redis cache, owns the budget.
	var lockedID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 AND deleted_at IS NULL AND status='active' FOR UPDATE`, userID).Scan(&lockedID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.Forbidden("SHRINE_ACCOUNT_INACTIVE", "An active account is required")
	}
	if err != nil {
		return nil, err
	}
	status = s.today(policy)
	if day != status.Day {
		return nil, apperrors.Conflict("SHRINE_DAY_CHANGED", "Refresh the shrine for the new day")
	}
	start, end := status.weekDates()
	var earned int64
	if err := tx.QueryRowContext(ctx, shrineWeeklyCentsSQL, userID, start, end).Scan(&earned); err != nil {
		return nil, err
	}
	remaining := status.setWeeklyCents(earned)
	var receipt ShrineOffering
	err = tx.QueryRowContext(ctx, shrineReceiptSQL, userID, day).Scan(&receipt.Guardian, &receipt.Fortune, &receipt.Amount)
	if err == nil {
		status.Offering = &receipt
		return status, nil // A replay returns the original amount without drawing again.
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if remaining == 0 {
		status.ReadOnlyFortune = status.dailyFortune(userID)
		return status, nil // No zero-dollar ledger entry; the next week is unaffected.
	}
	minCents, _ := shrineCents(policy.MinUSD)
	maxCents, _ := shrineCents(policy.MaxUSD)
	maxCents = min(maxCents, remaining)
	minCents = min(minCents, maxCents)
	amountCents, err := s.drawReward(minCents, maxCents)
	if err != nil {
		return nil, fmt.Errorf("draw shrine reward: %w", err)
	}
	if amountCents < minCents || amountCents > maxCents {
		return nil, errors.New("shrine reward outside permitted range")
	}
	receipt = ShrineOffering{Guardian: guardian, Fortune: status.dailyFortune(userID), Amount: float64(amountCents) / 100}
	// Send exact decimal cents to PostgreSQL, avoiding float arithmetic in money updates.
	amount := fmt.Sprintf("%d.%02d", amountCents/100, amountCents%100)
	_, err = tx.ExecContext(ctx, `INSERT INTO cyber_shrine_offerings (user_id,reward_day,guardian,fortune,amount) VALUES ($1,$2,$3,$4,$5)`, userID, day, guardian, receipt.Fortune, amount)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE users SET balance=balance+$1, updated_at=NOW() WHERE id=$2`, amount, userID)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	status.Offering = &receipt
	status.setWeeklyCents(earned + amountCents)
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if s.billing != nil {
		_ = s.billing.InvalidateUserBalance(cacheCtx, userID)
	}
	if s.authCache != nil {
		s.authCache.InvalidateAuthCacheByUserID(cacheCtx, userID)
	}
	return status, nil
}
