//go:build unit

package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	apperrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func newShrinePostgresTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("CYBER_SHRINE_TEST_DSN")
	if dsn == "" {
		t.Skip("set CYBER_SHRINE_TEST_DSN to a local PostgreSQL keyword DSN")
	}
	base, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	schema := fmt.Sprintf("shrine_test_%d", time.Now().UnixNano())
	_, err = base.Exec(`CREATE SCHEMA ` + schema)
	require.NoError(t, err)
	db, err := sql.Open("postgres", dsn+" search_path="+schema)
	require.NoError(t, err)
	db.SetMaxOpenConns(24)
	t.Cleanup(func() { db.Close(); base.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); base.Close() })
	_, err = db.Exec(`CREATE TABLE users (id bigint PRIMARY KEY, username text NOT NULL DEFAULT '', email text NOT NULL DEFAULT '', balance numeric NOT NULL DEFAULT 0, total_recharged numeric DEFAULT 0, status text DEFAULT 'active', updated_at timestamptz, deleted_at timestamptz); INSERT INTO users(id,total_recharged) VALUES(1,10),(2,10);
		CREATE TABLE redeem_codes (used_by bigint, value numeric, type text)`)
	require.NoError(t, err)
	ddl, err := os.ReadFile("../../migrations/275_cyber_shrine_offerings.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(ddl))
	require.NoError(t, err)
	return db
}

func shrineForDay(t *testing.T, db *sql.DB, settings *SettingService, day string) *CyberShrineService {
	t.Helper()
	now, err := time.ParseInLocation(time.DateOnly, day, shrineTimezone)
	require.NoError(t, err)
	svc := NewCyberShrineService(db, nil, nil, settings)
	svc.now = func() time.Time { return now.Add(12 * time.Hour) }
	svc.drawReward = func(_, max int64) (int64, error) { return max, nil }
	return svc
}

func TestCyberShrineMixedFortuneRotation(t *testing.T) {
	start := time.Date(2026, 12, 16, 0, 0, 0, 0, shrineTimezone)
	svc := shrineForDay(t, nil, nil, start.Format(time.DateOnly))
	policy := defaultCyberShrineRewardPolicy()
	first := svc.today(policy)
	// Shared with the old-server UI fallback, including the end of the collection.
	for i, want := range []int{71, 32, 72, 33, 73, 34, 74, 35} {
		s := shrineForDay(t, nil, nil, start.AddDate(0, 0, i).Format(time.DateOnly)).today(policy)
		require.Equal(t, want, s.dailyFortune(13))
	}
	for _, userID := range []int64{1, 79, 123456789} {
		initial := first.dailyFortune(userID)
		require.NotEqual(t, initial, first.dailyFortune(userID+1))
		seen := make(map[int]bool)
		previous := 0
		for i := 0; i < 79; i++ {
			day := start.AddDate(0, 0, i).Format(time.DateOnly)
			status := shrineForDay(t, nil, nil, day).today(policy)
			id := status.dailyFortune(userID)
			require.GreaterOrEqual(t, id, 12)
			require.LessOrEqual(t, id, 90)
			require.False(t, seen[id], "repeated fortune %d on %s", id, day)
			seen[id] = true
			if previous != 0 && previous <= 50 {
				require.Greater(t, id, 50, "expected a modern reading on %s", day)
			}
			previous = id
		}
		next := shrineForDay(t, nil, nil, start.AddDate(0, 0, 79).Format(time.DateOnly)).today(policy)
		require.Equal(t, initial, next.dailyFortune(userID))
	}
}

func TestCyberShrinePostgresRechargeGate(t *testing.T) {
	ctx := context.Background()
	db := newShrinePostgresTestDB(t)
	repo := &shrineSettingsRepo{policy: defaultCyberShrineRewardPolicy()}
	settings := &SettingService{settingRepo: repo}
	const day = "2026-12-15"
	svc := shrineForDay(t, db, settings, day)
	_, err := db.Exec(`UPDATE users SET total_recharged=9.99999999, balance=100 WHERE id=1`)
	require.NoError(t, err)
	status, err := svc.Status(ctx, 1)
	require.NoError(t, err)
	require.False(t, status.Unlocked)
	require.Equal(t, 10.0, status.UnlockRechargeUSD)
	require.Equal(t, 0.01, status.RechargeRemainingUSD)
	_, err = svc.Offer(ctx, 1, "gpt", day)
	require.Equal(t, "SHRINE_RECHARGE_REQUIRED", apperrors.Reason(err))
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM cyber_shrine_offerings`).Scan(&count))
	require.Zero(t, count)

	_, err = db.Exec(`UPDATE users SET total_recharged=10, balance=0 WHERE id=1`)
	require.NoError(t, err)
	status, err = svc.Status(ctx, 1)
	require.NoError(t, err)
	require.True(t, status.Unlocked)
	require.Zero(t, status.RechargeRemainingUSD)
	repo.policy.UnlockRechargeUSD = 10.01 // Settings changed while the dialog was open.
	_, err = svc.Offer(ctx, 1, "claude", day)
	require.True(t, apperrors.IsForbidden(err))
	repo.policy.UnlockRechargeUSD = 10
	paid, err := svc.Offer(ctx, 1, "claude", day)
	require.NoError(t, err)
	require.True(t, paid.Unlocked)
	require.Equal(t, 0.5, paid.Offering.Amount)
	repo.policy.UnlockRechargeUSD = 10.01
	replay, err := svc.Offer(ctx, 1, "gemini", day)
	require.NoError(t, err)
	require.False(t, replay.Unlocked)
	require.Equal(t, paid.Offering, replay.Offering)
	repo.policy.MonthlyCapUSD = 0
	next := shrineForDay(t, db, settings, "2026-12-16")
	status, err = next.Status(ctx, 1)
	require.NoError(t, err)
	require.False(t, status.Unlocked)
	require.Zero(t, status.ReadOnlyFortune, "a paused budget cannot bypass the gate")
	var balance, recharged float64
	require.NoError(t, db.QueryRow(`SELECT balance,total_recharged FROM users WHERE id=1`).Scan(&balance, &recharged))
	require.Equal(t, 0.5, balance)
	require.Equal(t, 10.0, recharged)
}

func TestCyberShrinePostgresLegacyRechargeAndZeroThreshold(t *testing.T) {
	ctx := context.Background()
	db := newShrinePostgresTestDB(t)
	_, err := db.Exec(`UPDATE users SET total_recharged=0;
		UPDATE users SET total_recharged=6 WHERE id=1;
		INSERT INTO redeem_codes VALUES (1,6,'balance'),(1,10,'concurrency'),(1,-2,'admin_balance')`)
	require.NoError(t, err)
	repo := &shrineSettingsRepo{policy: defaultCyberShrineRewardPolicy()}
	svc := shrineForDay(t, db, &SettingService{settingRepo: repo}, "2026-12-01")
	status, err := svc.Status(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 4.0, status.RechargeRemainingUSD, "do not double-count historical credits and the counter")
	_, err = db.Exec(`INSERT INTO redeem_codes VALUES (1,4,'admin_balance')`)
	require.NoError(t, err)
	status, err = svc.Offer(ctx, 1, "gpt", status.Day)
	require.NoError(t, err)
	require.NotNil(t, status.Offering)
	repo.policy.UnlockRechargeUSD = 0
	status, err = svc.Offer(ctx, 2, "gpt", status.Day)
	require.NoError(t, err)
	require.True(t, status.Unlocked)
	require.NotNil(t, status.Offering)
}

func TestCyberShrinePostgresMonthlyCapConcurrentInstances(t *testing.T) {
	db := newShrinePostgresTestDB(t)
	type outcome struct {
		status *ShrineStatus
		err    error
	}
	results := make(chan outcome, 28)
	start := make(chan struct{})
	for day := 0; day < 7; day++ {
		date := time.Date(2026, 12, 1+day*5, 0, 0, 0, 0, shrineTimezone).Format(time.DateOnly)
		svc := shrineForDay(t, db, nil, date)
		for range 4 {
			go func() {
				<-start
				status, err := svc.Offer(context.Background(), 1, "gpt", date)
				results <- outcome{status, err}
			}()
		}
	}
	close(start)
	for range cap(results) {
		result := <-results
		require.NoError(t, result.err)
		require.LessOrEqual(t, result.status.MonthlyEarnedUSD, 3.0)
	}
	var balance float64
	var count int
	require.NoError(t, db.QueryRow(`SELECT balance FROM users WHERE id=1`).Scan(&balance))
	require.Equal(t, 3.0, balance)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM cyber_shrine_offerings WHERE user_id=1`).Scan(&count))
	require.Equal(t, 6, count, "six fifty-cent awards; the seventh day must not create an award")
	svc := shrineForDay(t, db, nil, "2026-12-06")
	status, err := svc.Status(context.Background(), 1)
	require.NoError(t, err)
	require.True(t, status.MonthlyCapReached)
	require.Zero(t, status.MonthlyRemainingUSD)
	other, err := svc.Offer(context.Background(), 2, "claude", "2026-12-06")
	require.NoError(t, err)
	require.Equal(t, 0.5, other.Offering.Amount, "budgets belong to users, not the whole site")
	nextMonth := shrineForDay(t, db, nil, "2027-01-01")
	status, err = nextMonth.Offer(context.Background(), 1, "deepseek", "2027-01-01")
	require.NoError(t, err)
	require.Equal(t, 0.5, status.Offering.Amount)
	require.Equal(t, 0.5, status.MonthlyEarnedUSD)
	require.Equal(t, 2.5, status.MonthlyRemainingUSD)
}

func TestCyberShrinePostgresRemainingBelowMinimumAndReplay(t *testing.T) {
	db := newShrinePostgresTestDB(t)
	_, err := db.Exec(`INSERT INTO cyber_shrine_offerings(user_id,reward_day,guardian,fortune,amount) VALUES(1,'2026-12-01','gpt',0,2.95); UPDATE users SET balance=2.95 WHERE id=1`)
	require.NoError(t, err)
	svc := shrineForDay(t, db, nil, "2026-12-21")
	status, err := svc.Offer(context.Background(), 1, "claude", "2026-12-21")
	require.NoError(t, err)
	require.Equal(t, 0.05, status.Offering.Amount)
	require.Equal(t, 3.0, status.MonthlyEarnedUSD)
	require.True(t, status.MonthlyCapReached)
	svc.drawReward = func(_, _ int64) (int64, error) { panic("a replay cannot draw again") }
	replay, err := svc.Offer(context.Background(), 1, "deepseek", "2026-12-21")
	require.NoError(t, err)
	require.Equal(t, status, replay)
	nextDay := shrineForDay(t, db, nil, "2026-12-22")
	status, err = nextDay.Offer(context.Background(), 1, "gpt", "2026-12-22")
	require.NoError(t, err)
	require.Nil(t, status.Offering)
	require.True(t, status.MonthlyCapReached)
	var balance float64
	require.NoError(t, db.QueryRow(`SELECT balance FROM users WHERE id=1`).Scan(&balance))
	require.Equal(t, 3.0, balance)
}

func TestCyberShrinePostgresPolicyChangesDoNotResetBudget(t *testing.T) {
	db := newShrinePostgresTestDB(t)
	repo := &shrineSettingsRepo{policy: CyberShrineRewardPolicy{MinUSD: 0.2, MaxUSD: 0.8, MonthlyCapUSD: 3, UnlockRechargeUSD: 10}}
	settings := &SettingService{settingRepo: repo}
	svc := shrineForDay(t, db, settings, "2026-12-01")
	status, err := svc.Offer(context.Background(), 1, "gpt", "2026-12-01")
	require.NoError(t, err)
	require.Equal(t, 0.8, status.Offering.Amount)
	repo.policy = CyberShrineRewardPolicy{MinUSD: 0.2, MaxUSD: 0.3, MonthlyCapUSD: 0.5, UnlockRechargeUSD: 10}
	svc = shrineForDay(t, db, settings, "2026-12-21")
	status, err = svc.Offer(context.Background(), 1, "gpt", "2026-12-21")
	require.NoError(t, err)
	require.True(t, status.MonthlyCapReached)
	require.Equal(t, 0.8, status.MonthlyEarnedUSD)
	require.Nil(t, status.Offering)
	readOnly, err := svc.Status(context.Background(), 1)
	require.NoError(t, err)
	require.NotZero(t, readOnly.ReadOnlyFortune)
	require.Equal(t, status.ReadOnlyFortune, readOnly.ReadOnlyFortune)
	repo.policy.MonthlyCapUSD = 1
	status, err = svc.Offer(context.Background(), 1, "gpt", "2026-12-21")
	require.NoError(t, err)
	require.Equal(t, 0.2, status.Offering.Amount)
	require.Equal(t, readOnly.ReadOnlyFortune, status.Offering.Fortune)
	require.Zero(t, status.ReadOnlyFortune)
	repo.policy.MonthlyCapUSD = 0
	svc = shrineForDay(t, db, settings, "2026-12-22")
	status, err = svc.Offer(context.Background(), 2, "gpt", "2026-12-22")
	require.NoError(t, err)
	require.True(t, status.MonthlyCapReached)
	require.Nil(t, status.Offering)
	repo.err = errors.New("settings unavailable")
	_, err = svc.Offer(context.Background(), 2, "gpt", "2026-12-22")
	require.Error(t, err)
}

func TestCyberShrinePostgresCreditFailureRollsBackAward(t *testing.T) {
	db := newShrinePostgresTestDB(t)
	_, err := db.Exec(`ALTER TABLE users ADD CHECK (balance <= 0)`)
	require.NoError(t, err)
	svc := shrineForDay(t, db, nil, "2026-11-30")
	_, err = svc.Offer(context.Background(), 1, "gpt", "2026-11-30")
	require.Error(t, err)
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM cyber_shrine_offerings`).Scan(&count))
	require.Zero(t, count)
	status, err := svc.Status(context.Background(), 1)
	require.NoError(t, err)
	require.Zero(t, status.MonthlyEarnedUSD)
}

func TestCyberShrinePostgresRejectsDayChangedWhileWaiting(t *testing.T) {
	db := newShrinePostgresTestDB(t)
	svc := shrineForDay(t, db, nil, "2026-12-06")
	now := time.Date(2026, 12, 6, 23, 59, 59, 0, shrineTimezone)
	reads := 0
	svc.now = func() time.Time {
		reads++
		if reads == 1 {
			return now
		}
		return now.Add(time.Second)
	}
	_, err := svc.Offer(context.Background(), 1, "gpt", "2026-12-06")
	require.ErrorContains(t, err, "Refresh the shrine for the new day")
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM cyber_shrine_offerings`).Scan(&count))
	require.Zero(t, count)
}

func TestCyberShrinePostgres(t *testing.T) {
	db := newShrinePostgresTestDB(t)

	now := time.Date(2026, 11, 20, 15, 59, 59, 0, time.UTC)
	svc := NewCyberShrineService(db, nil, nil, nil)
	svc.now = func() time.Time { return now }
	ctx := context.Background()
	today, err := svc.Status(ctx, 1)
	require.NoError(t, err)
	require.Nil(t, today.Offering)
	require.Equal(t, "2026-11-20", today.Day)
	require.True(t, today.NextReset.Equal(now.Add(time.Second)))
	_, err = svc.Offer(ctx, 1, "other", today.Day)
	require.Error(t, err)
	type result struct {
		status *ShrineStatus
		err    error
	}
	results := make(chan result, 16)
	start := make(chan struct{})
	for i := range cap(results) {
		go func() {
			<-start
			status, err := svc.Offer(ctx, 1, []string{"gpt", "claude", "gemini", "deepseek"}[i%4], today.Day)
			results <- result{status, err}
		}()
	}
	close(start)
	var receipt *ShrineOffering
	for range cap(results) {
		r := <-results
		require.NoError(t, r.err)
		if receipt == nil {
			receipt = r.status.Offering
		}
		require.Equal(t, receipt, r.status.Offering)
	}
	current, err := svc.Status(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, receipt, current.Offering)
	var balance, recharged float64
	readBalance := func() {
		t.Helper()
		require.NoError(t, db.QueryRow(`SELECT balance,total_recharged FROM users WHERE id=1`).Scan(&balance, &recharged))
	}
	readBalance()
	require.Equal(t, receipt.Amount, balance)
	require.GreaterOrEqual(t, receipt.Fortune, 12)
	require.LessOrEqual(t, receipt.Fortune, 90)
	require.GreaterOrEqual(t, balance, 0.10)
	require.LessOrEqual(t, balance, 0.50)
	require.Equal(t, 10.0, recharged, "shrine credits must not count as recharge")
	_, err = db.Exec(`UPDATE users SET status='disabled' WHERE id=2`)
	require.NoError(t, err)
	_, err = svc.Offer(ctx, 2, "gpt", today.Day)
	require.Error(t, err)
	other, err := svc.Status(ctx, 2)
	require.NoError(t, err)
	require.Nil(t, other.Offering, "failed credit must roll back the receipt")
	now = now.Add(time.Second)
	_, err = svc.Offer(ctx, 1, "gpt", today.Day)
	require.Error(t, err, "yesterday's request cannot claim today")
	tomorrow, err := svc.Status(ctx, 1)
	require.NoError(t, err)
	require.Nil(t, tomorrow.Offering)
	require.Equal(t, "2026-11-21", tomorrow.Day)
	second, err := svc.Offer(ctx, 1, "deepseek", tomorrow.Day)
	require.NoError(t, err)
	readBalance()
	require.InDelta(t, receipt.Amount+second.Offering.Amount, balance, 1e-8)
	require.NotEqual(t, receipt.Fortune, second.Offering.Fortune)
	require.Equal(t, 10.0, recharged, "shrine credits must not count as recharge")
}

func TestCyberShrinePostgresAdminRecordsReuseLedgerAndFilterTotals(t *testing.T) {
	ctx := context.Background()
	db := newShrinePostgresTestDB(t)
	indexSQL, err := os.ReadFile("../../migrations/284_cyber_shrine_records_order_notx.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(indexSQL))
	require.NoError(t, err)
	_, err = db.Exec(`
		UPDATE users SET username='reader', email='reader@example.test' WHERE id=1;
		INSERT INTO cyber_shrine_offerings(user_id,reward_day,guardian,fortune,amount,created_at) VALUES
			(1,'2026-11-30','gpt',3,0.12,'2026-11-30T09:00:00+08:00'),
			(1,'2026-12-01','gemini',0,0.30,'2026-12-01T18:00:00+08:00'),
			(2,'2026-12-01','gemini',2,0.40,'2026-12-01T18:00:00+08:00');
		UPDATE users SET deleted_at=NOW() WHERE id=2;
	`)
	require.NoError(t, err)
	svc := NewCyberShrineService(db, nil, nil, nil)
	filters := ShrineRecordFilters{Guardian: "gemini", FromDay: "2026-12-01", ToDay: "2026-12-01"}
	page := pagination.PaginationParams{Page: 1, PageSize: 1}
	first, err := svc.ListOfferings(ctx, filters, page)
	require.NoError(t, err)
	require.EqualValues(t, 2, first.Total)
	require.Equal(t, 0.70, first.TotalAmountUSD)
	require.Len(t, first.Items, 1)
	require.EqualValues(t, 2, first.Items[0].UserID)
	page.Page = 2
	second, err := svc.ListOfferings(ctx, filters, page)
	require.NoError(t, err)
	require.Len(t, second.Items, 1)
	require.Equal(t, "reader", second.Items[0].Username)
	require.Equal(t, "reader@example.test", second.Items[0].Email)
	require.Equal(t, "2026-12-01", second.Items[0].Day)
	legacy, err := svc.ListOfferings(ctx, ShrineRecordFilters{Guardian: "gpt", UserID: 1}, pagination.DefaultPagination())
	require.NoError(t, err)
	require.EqualValues(t, 1, legacy.Total)
	require.Equal(t, 3, legacy.Items[0].Fortune)
	_, err = svc.ListOfferings(ctx, ShrineRecordFilters{FromDay: "2026-12-02", ToDay: "2026-12-01"}, page)
	require.Error(t, err)
}
