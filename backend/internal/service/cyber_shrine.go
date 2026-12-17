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
	Day                  string          `json:"day"`
	NextReset            time.Time       `json:"next_reset"`
	MinUSD               float64         `json:"min_usd"`
	MaxUSD               float64         `json:"max_usd"`
	UnlockRechargeUSD    float64         `json:"unlock_recharge_usd"`
	RechargeRemainingUSD float64         `json:"recharge_remaining_usd"`
	Unlocked             bool            `json:"unlocked"`
	MonthlyCapUSD        float64         `json:"monthly_cap_usd"`
	MonthlyEarnedUSD     float64         `json:"monthly_earned_usd"`
	MonthlyRemainingUSD  float64         `json:"monthly_remaining_usd"`
	MonthlyReset         time.Time       `json:"monthly_reset"`
	MonthlyCapReached    bool            `json:"monthly_cap_reached"`
	ReadOnlyFortune      int             `json:"read_only_fortune,omitempty"`
	Offering             *ShrineOffering `json:"offering"`
}

// IDs 0–11 belong to earlier collections and must still resolve on old receipts.
// Keep in sync with anthology.ts. Two steps advance one ID (80 mod 79),
// interleaving the original collection (12–50) with modern readings (51–90).
// The UTC day containing the next Beijing midnight (16:00 UTC) is the reward day.
func (s *ShrineStatus) dailyFortune(userID int64) int {
	const first, count, stride = 12, 79, 40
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
	return &ShrineStatus{
		Day: now.Format(time.DateOnly), NextReset: reset,
		MinUSD: policy.MinUSD, MaxUSD: policy.MaxUSD, UnlockRechargeUSD: policy.UnlockRechargeUSD,
		MonthlyCapUSD: policy.MonthlyCapUSD,
		MonthlyReset:  time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, shrineTimezone),
	}
}

// Keep the comparison in NUMERIC: a fractional cent short is still locked.
const shrineCumulativeRechargeSQL = `GREATEST(u.total_recharged, COALESCE((
	SELECT SUM(rc.value)
	FROM redeem_codes rc
	WHERE rc.used_by = u.id AND rc.value > 0 AND rc.type IN ('balance', 'admin_balance')
), 0))`

const shrineRechargeSQL = `SELECT CEIL(GREATEST($2::numeric - ` + shrineCumulativeRechargeSQL + `, 0) * 100) / 100
	FROM users u WHERE u.id=$1 AND u.deleted_at IS NULL`

// Read the month's budget and today's receipt from the same snapshot. The
// aggregate always produces a row, even before a user's first offering.
const shrineLedgerSQL = `SELECT m.earned, COALESCE(r.guardian,''), COALESCE(r.fortune,0), COALESCE(r.amount,0)
	FROM (SELECT CEIL(COALESCE(SUM(amount),0)*100)::bigint AS earned
		FROM cyber_shrine_offerings WHERE user_id=$1 AND reward_day >= $2::date AND reward_day < $3::date) m
	LEFT JOIN cyber_shrine_offerings r ON r.user_id=$1 AND r.reward_day=$4::date`

func (s *ShrineStatus) setMonthlyCents(earned int64) int64 {
	cap, _ := shrineCents(s.MonthlyCapUSD)
	remaining := cap - earned
	if remaining < 0 {
		remaining = 0
	}
	s.MonthlyEarnedUSD = float64(earned) / 100
	s.MonthlyRemainingUSD = float64(remaining) / 100
	s.MonthlyCapReached = remaining == 0
	return remaining
}

func (s *ShrineStatus) monthDates() (string, string) {
	return s.MonthlyReset.AddDate(0, -1, 0).Format(time.DateOnly), s.MonthlyReset.Format(time.DateOnly)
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
	if err := s.db.QueryRowContext(ctx, shrineRechargeSQL, userID, policy.UnlockRechargeUSD).Scan(&status.RechargeRemainingUSD); err != nil {
		return nil, err
	}
	if _, err := status.readLedger(ctx, s.db, userID); err != nil {
		return nil, err
	}
	return status, nil
}

func (s *ShrineStatus) readLedger(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, userID int64) (int64, error) {
	start, end := s.monthDates()
	var earned int64
	var receipt ShrineOffering
	err := db.QueryRowContext(ctx, shrineLedgerSQL, userID, start, end, s.Day).Scan(&earned, &receipt.Guardian, &receipt.Fortune, &receipt.Amount)
	if err != nil {
		return 0, err
	}
	s.Unlocked = s.RechargeRemainingUSD == 0
	remaining := s.setMonthlyCents(earned)
	if receipt.Guardian != "" {
		s.Offering = &receipt
	} else if s.Unlocked && s.MonthlyCapReached {
		s.ReadOnlyFortune = s.dailyFortune(userID)
	}
	return remaining, nil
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
	var rechargeRemaining float64
	err = tx.QueryRowContext(ctx, shrineRechargeSQL+` AND u.status='active' FOR UPDATE`, userID, policy.UnlockRechargeUSD).Scan(&rechargeRemaining)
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
	status.RechargeRemainingUSD = rechargeRemaining
	remaining, err := status.readLedger(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	if status.Offering != nil {
		return status, nil // A replay returns the original receipt even if the gate was raised.
	}
	if !status.Unlocked {
		return nil, apperrors.Forbidden("SHRINE_RECHARGE_REQUIRED", "Cumulative recharge is below the shrine unlock threshold")
	}
	if remaining == 0 {
		return status, nil // No zero-dollar ledger entry.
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
	receipt := ShrineOffering{Guardian: guardian, Fortune: status.dailyFortune(userID), Amount: float64(amountCents) / 100}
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
	capCents, _ := shrineCents(status.MonthlyCapUSD)
	status.setMonthlyCents(capCents - remaining + amountCents)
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
