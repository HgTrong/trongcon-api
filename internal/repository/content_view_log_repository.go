package repository

import (
	"context"
	"time"

	"trongcon-api/internal/entity"

	"gorm.io/gorm"
)

// ContentViewLogRow is a view log joined with the viewer's account (empty for guests).
type ContentViewLogRow struct {
	entity.ContentViewLog
	ViewerName  string
	ViewerEmail string
}

type ContentViewLogRepository interface {
	Create(ctx context.Context, row *entity.ContentViewLog) error
	MarkLeft(ctx context.Context, contentType string, contentID uint, token string, visibleSeconds int64, at time.Time) error
	List(ctx context.Context, trainerProfileID uint, contentType string, contentID uint, page, limit int) ([]ContentViewLogRow, int64, error)
}

type contentViewLogRepository struct{ db *gorm.DB }

func NewContentViewLogRepository(db *gorm.DB) ContentViewLogRepository {
	return &contentViewLogRepository{db: db}
}

func (r *contentViewLogRepository) Create(ctx context.Context, row *entity.ContentViewLog) error {
	return r.db.WithContext(ctx).Create(row).Error
}

// MarkLeft may run several times per visit (tab hidden, then closed); the latest wins.
// The client-reported duration is clamped to the real elapsed time.
func (r *contentViewLogRepository) MarkLeft(ctx context.Context, contentType string, contentID uint, token string, visibleSeconds int64, at time.Time) error {
	return r.db.WithContext(ctx).Model(&entity.ContentViewLog{}).
		Where("token = ? AND content_type = ? AND content_id = ?", token, contentType, contentID).
		Updates(map[string]interface{}{
			"left_at": at,
			"duration_seconds": gorm.Expr(
				"GREATEST(duration_seconds, LEAST(?::bigint, CEIL(EXTRACT(EPOCH FROM (?::timestamptz - created_at)))::bigint))",
				visibleSeconds, at),
		}).Error
}

func (r *contentViewLogRepository) List(ctx context.Context, trainerProfileID uint, contentType string, contentID uint, page, limit int) ([]ContentViewLogRow, int64, error) {
	base := func() *gorm.DB {
		return r.db.WithContext(ctx).Model(&entity.ContentViewLog{}).
			Where("content_view_logs.trainer_profile_id = ? AND content_view_logs.content_type = ? AND content_view_logs.content_id = ?",
				trainerProfileID, contentType, contentID)
	}
	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []ContentViewLogRow
	err := base().
		Select("content_view_logs.*, users.name AS viewer_name, users.email AS viewer_email").
		Joins("LEFT JOIN users ON users.id = content_view_logs.viewer_user_id").
		Order("content_view_logs.id DESC").
		Offset((page - 1) * limit).Limit(limit).
		Scan(&rows).Error
	return rows, total, err
}
