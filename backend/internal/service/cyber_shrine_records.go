package service

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	apperrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
)

type ShrineRecordFilters struct {
	Guardian string
	FromDay  string
	ToDay    string
	UserID   int64
}

type ShrineRecord struct {
	ShrineOffering
	UserID    int64     `json:"user_id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Day       string    `json:"day"`
	CreatedAt time.Time `json:"created_at"`
}

type ShrineRecords struct {
	Items          []ShrineRecord `json:"items"`
	Total          int64          `json:"total"`
	TotalAmountUSD float64        `json:"total_amount_usd"`
}

func (s *CyberShrineService) ListOfferings(ctx context.Context, filters ShrineRecordFilters, page pagination.PaginationParams) (*ShrineRecords, error) {
	if filters.Guardian != "" && !validShrineGuardian(filters.Guardian) {
		return nil, apperrors.BadRequest("INVALID_GUARDIAN", "Unknown shrine guardian")
	}
	for _, day := range []string{filters.FromDay, filters.ToDay} {
		if day == "" {
			continue
		}
		date, err := time.Parse(time.DateOnly, day)
		if err != nil || date.Year() < 1 {
			return nil, apperrors.BadRequest("INVALID_SHRINE_DATE", "Use YYYY-MM-DD for offering dates")
		}
	}
	if filters.FromDay != "" && filters.ToDay != "" && filters.FromDay > filters.ToDay {
		return nil, apperrors.BadRequest("INVALID_SHRINE_DATE_RANGE", "Start day must be on or before end day")
	}

	var conditions []string
	var args []any
	add := func(condition string, value any) {
		args = append(args, value)
		conditions = append(conditions, fmt.Sprintf(condition, len(args)))
	}
	if filters.Guardian != "" {
		add("o.guardian = $%d", filters.Guardian)
	}
	if filters.FromDay != "" {
		add("o.reward_day >= $%d::date", filters.FromDay)
	}
	if filters.ToDay != "" {
		add("o.reward_day <= $%d::date", filters.ToDay)
	}
	if filters.UserID > 0 {
		add("o.user_id = $%d", filters.UserID)
	}
	from := ` FROM cyber_shrine_offerings o`
	where := ""
	if len(conditions) > 0 {
		where = " WHERE " + strings.Join(conditions, " AND ")
	}

	// Keep the totals and page on the same ledger snapshot while offerings arrive.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	result := &ShrineRecords{Items: make([]ShrineRecord, 0)}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(o.amount), 0)`+from+where, args...).Scan(&result.Total, &result.TotalAmountUSD); err != nil {
		return nil, err
	}
	if int64(page.Offset()) >= result.Total {
		return result, nil
	}
	query := `SELECT o.user_id, u.username, u.email, TO_CHAR(o.reward_day, 'YYYY-MM-DD'), o.guardian, o.fortune, o.amount, o.created_at` +
		from + ` JOIN users u ON u.id = o.user_id` + where + ` ORDER BY o.reward_day DESC, o.created_at DESC, o.user_id DESC` +
		fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	rows, err := tx.QueryContext(ctx, query, append(args, page.Limit(), page.Offset())...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item ShrineRecord
		if err := rows.Scan(&item.UserID, &item.Username, &item.Email, &item.Day, &item.Guardian, &item.Fortune, &item.Amount, &item.CreatedAt); err != nil {
			return nil, err
		}
		result.Items = append(result.Items, item)
	}
	return result, rows.Err()
}
