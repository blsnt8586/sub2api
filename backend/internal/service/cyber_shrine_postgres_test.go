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
	_, err = db.Exec(`CREATE TABLE users (id bigint PRIMARY KEY, username text NOT NULL DEFAULT '', email text NOT NULL DEFAULT '', balance numeric NOT NULL DEFAULT 0, total_recharged numeric DEFAULT 0, status text DEFAULT 'active', updated_at timestamptz, deleted_at timestamptz); INSERT INTO users(id) VALUES(1),(2)`)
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
	require.Equal(t, 49, first.dailyFortune(13)) // Shared example with the old-server UI fallback.
	for _, userID := range []int64{1, 39, 123456789} {
		initial := first.dailyFortune(userID)
		require.NotEqual(t, initial, first.dailyFortune(userID+1))
		seen := make(map[int]bool)
		lastNew := -1
		for i := 0; i < 39; i++ {
			day := start.AddDate(0, 0, i).Format(time.DateOnly)
			status := shrineForDay(t, nil, nil, day).today(policy)
			id := status.dailyFortune(userID)
			require.GreaterOrEqual(t, id, 12)
			require.LessOrEqual(t, id, 50)
			require.False(t, seen[id], "repeated fortune %d on %s", id, day)
			seen[id] = true
			if id >= 43 {
				if lastNew >= 0 {
					require.Contains(t, []int{4, 5}, i-lastNew)
				}
				lastNew = i
			}
		}
		next := shrineForDay(t, nil, nil, start.AddDate(0, 0, 39).Format(time.DateOnly)).today(policy)
		require.Equal(t, initial, next.dailyFortune(userID))
	}
}

func TestCyberShrinePostgresWeeklyCapConcurrentInstances(t *testing.T) {
	db := newShrinePostgresTestDB(t)
	type outcome struct {
		status *ShrineStatus
		err    error
	}
	results := make(chan outcome, 28)
	start := make(chan struct{})
	for day := 0; day < 7; day++ {
		date := time.Date(2026, 11, 30+day, 0, 0, 0, 0, shrineTimezone).Format(time.DateOnly)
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
		require.LessOrEqual(t, result.status.WeeklyEarnedUSD, 3.0)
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
	require.True(t, status.WeeklyCapReached)
	require.Zero(t, status.WeeklyRemainingUSD)
	other, err := svc.Offer(context.Background(), 2, "claude", "2026-12-06")
	require.NoError(t, err)
	require.Equal(t, 0.5, other.Offering.Amount, "budgets belong to users, not the whole site")
	nextWeek := shrineForDay(t, db, nil, "2026-12-07")
	status, err = nextWeek.Offer(context.Background(), 1, "deepseek", "2026-12-07")
	require.NoError(t, err)
	require.Equal(t, 0.5, status.Offering.Amount)
	require.Equal(t, 0.5, status.WeeklyEarnedUSD)
	require.Equal(t, 2.5, status.WeeklyRemainingUSD)
}

func TestCyberShrinePostgresRemainingBelowMinimumAndReplay(t *testing.T) {
	db := newShrinePostgresTestDB(t)
	_, err := db.Exec(`INSERT INTO cyber_shrine_offerings(user_id,reward_day,guardian,fortune,amount) VALUES(1,'2026-11-30','gpt',0,2.95); UPDATE users SET balance=2.95 WHERE id=1`)
	require.NoError(t, err)
	svc := shrineForDay(t, db, nil, "2026-12-01")
	status, err := svc.Offer(context.Background(), 1, "claude", "2026-12-01")
	require.NoError(t, err)
	require.Equal(t, 0.05, status.Offering.Amount)
	require.Equal(t, 3.0, status.WeeklyEarnedUSD)
	require.True(t, status.WeeklyCapReached)
	svc.drawReward = func(_, _ int64) (int64, error) { panic("a replay cannot draw again") }
	replay, err := svc.Offer(context.Background(), 1, "deepseek", "2026-12-01")
	require.NoError(t, err)
	require.Equal(t, status, replay)
	nextDay := shrineForDay(t, db, nil, "2026-12-02")
	status, err = nextDay.Offer(context.Background(), 1, "gpt", "2026-12-02")
	require.NoError(t, err)
	require.Nil(t, status.Offering)
	require.True(t, status.WeeklyCapReached)
	var balance float64
	require.NoError(t, db.QueryRow(`SELECT balance FROM users WHERE id=1`).Scan(&balance))
	require.Equal(t, 3.0, balance)
}

func TestCyberShrinePostgresPolicyChangesDoNotResetBudget(t *testing.T) {
	db := newShrinePostgresTestDB(t)
	repo := &shrineSettingsRepo{policy: CyberShrineRewardPolicy{0.2, 0.8, 3}}
	settings := &SettingService{settingRepo: repo}
	svc := shrineForDay(t, db, settings, "2026-11-30")
	status, err := svc.Offer(context.Background(), 1, "gpt", "2026-11-30")
	require.NoError(t, err)
	require.Equal(t, 0.8, status.Offering.Amount)
	repo.policy = CyberShrineRewardPolicy{0.2, 0.3, 0.5}
	svc = shrineForDay(t, db, settings, "2026-12-01")
	status, err = svc.Offer(context.Background(), 1, "gpt", "2026-12-01")
	require.NoError(t, err)
	require.True(t, status.WeeklyCapReached)
	require.Equal(t, 0.8, status.WeeklyEarnedUSD)
	require.Nil(t, status.Offering)
	readOnly, err := svc.Status(context.Background(), 1)
	require.NoError(t, err)
	require.NotZero(t, readOnly.ReadOnlyFortune)
	require.Equal(t, status.ReadOnlyFortune, readOnly.ReadOnlyFortune)
	repo.policy.WeeklyCapUSD = 1
	status, err = svc.Offer(context.Background(), 1, "gpt", "2026-12-01")
	require.NoError(t, err)
	require.Equal(t, 0.2, status.Offering.Amount)
	require.Equal(t, readOnly.ReadOnlyFortune, status.Offering.Fortune)
	require.Zero(t, status.ReadOnlyFortune)
	repo.policy.WeeklyCapUSD = 0
	svc = shrineForDay(t, db, settings, "2026-12-02")
	status, err = svc.Offer(context.Background(), 2, "gpt", "2026-12-02")
	require.NoError(t, err)
	require.True(t, status.WeeklyCapReached)
	require.Nil(t, status.Offering)
	repo.err = errors.New("settings unavailable")
	_, err = svc.Offer(context.Background(), 2, "gpt", "2026-12-02")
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
	require.Zero(t, status.WeeklyEarnedUSD)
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
	require.LessOrEqual(t, receipt.Fortune, 50)
	require.GreaterOrEqual(t, balance, 0.10)
	require.LessOrEqual(t, balance, 0.50)
	require.Zero(t, recharged)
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
	require.Zero(t, recharged)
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
