package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"strings"
	"time"

	"trongcon-api/internal/entity"
	"trongcon-api/internal/repository"
)

const (
	ContentTypeArticle  = "article"
	ContentTypeWorkout  = "workout"
	ContentTypeRoutine  = "routine"
	ContentTypeMealPlan = "meal_plan"
)

// PTGrowthTracker records content → profile → booking funnel for trainers.
type PTGrowthTracker interface {
	// LogContentView stores who opened the content and returns a token for LogContentLeave ("" when not logged).
	LogContentView(ctx context.Context, contentType string, contentID, authorUserID uint, viewer ContentViewer) string
	LogContentLeave(ctx context.Context, contentType string, contentID uint, token string, visibleSeconds int64) error
	TrackContentView(ctx context.Context, contentType string, contentID uint, title string, authorUserID, viewerUserID uint)
	TrackContentSave(ctx context.Context, contentType string, contentID uint, title string, authorUserID, viewerUserID uint)
	TrackContentLike(ctx context.Context, contentType string, contentID uint, title string, authorUserID, viewerUserID uint)
	TrackProfileVisit(ctx context.Context, trainerProfileID, viewerUserID uint, contentType string, contentID uint, title string)
	TrackBooking(ctx context.Context, trainerProfileID, studentUserID uint, contentType string, contentID uint, title string)
}

// ContentViewer identifies who is viewing; UserID is 0 for guests.
type ContentViewer struct {
	UserID    uint
	VisitorID string
	UserAgent string
}

type ptGrowthTracker struct {
	trainerRepo repository.TrainerProfileRepository
	statRepo    repository.PTContentStatRepository
	attrRepo    repository.PTAttributionRepository
	viewLogRepo repository.ContentViewLogRepository
}

func NewPTGrowthTracker(
	trainerRepo repository.TrainerProfileRepository,
	statRepo repository.PTContentStatRepository,
	attrRepo repository.PTAttributionRepository,
	viewLogRepo repository.ContentViewLogRepository,
) PTGrowthTracker {
	return &ptGrowthTracker{trainerRepo: trainerRepo, statRepo: statRepo, attrRepo: attrRepo, viewLogRepo: viewLogRepo}
}

func (t *ptGrowthTracker) LogContentView(ctx context.Context, contentType string, contentID, authorUserID uint, viewer ContentViewer) string {
	if t == nil || t.viewLogRepo == nil {
		return ""
	}
	tr := t.resolveTrainer(ctx, authorUserID)
	if tr == nil {
		return ""
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	row := &entity.ContentViewLog{
		TrainerProfileID: tr.ID,
		ContentType:      contentType,
		ContentID:        contentID,
		ViewerUserID:     viewer.UserID,
		VisitorID:        clipText(viewer.VisitorID, 64),
		UserAgent:        clipText(viewer.UserAgent, 400),
		Token:            hex.EncodeToString(buf),
	}
	if err := t.viewLogRepo.Create(ctx, row); err != nil {
		log.Printf("content view log: %v", err)
		return ""
	}
	return row.Token
}

func (t *ptGrowthTracker) LogContentLeave(ctx context.Context, contentType string, contentID uint, token string, visibleSeconds int64) error {
	if t == nil || t.viewLogRepo == nil || token == "" {
		return nil
	}
	if visibleSeconds < 0 {
		visibleSeconds = 0
	}
	return t.viewLogRepo.MarkLeft(ctx, contentType, contentID, token, visibleSeconds, time.Now())
}

// clipText drops bytes Postgres rejects and limits the length in characters.
func clipText(s string, limit int) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(strings.TrimSpace(s), ""), "\x00", "")
	if r := []rune(s); len(r) > limit {
		return string(r[:limit])
	}
	return s
}

func (t *ptGrowthTracker) resolveTrainer(ctx context.Context, authorUserID uint) *entity.TrainerProfile {
	if t == nil || t.trainerRepo == nil || authorUserID == 0 {
		return nil
	}
	tr, err := t.trainerRepo.GetByUserID(ctx, authorUserID)
	if err != nil || tr == nil {
		return nil
	}
	return tr
}

func (t *ptGrowthTracker) TrackContentView(ctx context.Context, contentType string, contentID uint, title string, authorUserID, viewerUserID uint) {
	if t == nil || t.statRepo == nil {
		return
	}
	tr := t.resolveTrainer(ctx, authorUserID)
	if tr == nil {
		return
	}
	ct := strings.TrimSpace(contentType)
	_ = t.statRepo.UpsertTouch(ctx, tr.ID, ct, contentID, strings.TrimSpace(title), 1, 0, 0, 0, 0)
	if viewerUserID > 0 && t.attrRepo != nil {
		_ = t.attrRepo.Upsert(ctx, &entity.PTAttribution{
			UserID:           viewerUserID,
			TrainerProfileID: tr.ID,
			ContentType:      ct,
			ContentID:        contentID,
			Title:            strings.TrimSpace(title),
		})
	}
}

func (t *ptGrowthTracker) TrackContentSave(ctx context.Context, contentType string, contentID uint, title string, authorUserID, viewerUserID uint) {
	if t == nil || t.statRepo == nil {
		return
	}
	tr := t.resolveTrainer(ctx, authorUserID)
	if tr == nil {
		return
	}
	ct := strings.TrimSpace(contentType)
	_ = t.statRepo.UpsertTouch(ctx, tr.ID, ct, contentID, strings.TrimSpace(title), 0, 0, 1, 0, 0)
	if viewerUserID > 0 && t.attrRepo != nil {
		_ = t.attrRepo.Upsert(ctx, &entity.PTAttribution{
			UserID:           viewerUserID,
			TrainerProfileID: tr.ID,
			ContentType:      ct,
			ContentID:        contentID,
			Title:            strings.TrimSpace(title),
		})
	}
}

func (t *ptGrowthTracker) TrackContentLike(ctx context.Context, contentType string, contentID uint, title string, authorUserID, viewerUserID uint) {
	if t == nil || t.statRepo == nil {
		return
	}
	tr := t.resolveTrainer(ctx, authorUserID)
	if tr == nil {
		return
	}
	ct := strings.TrimSpace(contentType)
	_ = t.statRepo.UpsertTouch(ctx, tr.ID, ct, contentID, strings.TrimSpace(title), 0, 1, 0, 0, 0)
}

func (t *ptGrowthTracker) TrackProfileVisit(ctx context.Context, trainerProfileID, viewerUserID uint, contentType string, contentID uint, title string) {
	if t == nil || t.statRepo == nil || trainerProfileID == 0 {
		return
	}
	ct := strings.TrimSpace(contentType)
	if ct == "" || contentID == 0 {
		if viewerUserID > 0 && t.attrRepo != nil {
			if attr, err := t.attrRepo.Get(ctx, viewerUserID, trainerProfileID); err == nil && attr != nil {
				ct, contentID, title = attr.ContentType, attr.ContentID, attr.Title
			}
		}
	}
	if ct == "" || contentID == 0 {
		return
	}
	_ = t.statRepo.UpsertTouch(ctx, trainerProfileID, ct, contentID, strings.TrimSpace(title), 0, 0, 0, 1, 0)
}

func (t *ptGrowthTracker) TrackBooking(ctx context.Context, trainerProfileID, studentUserID uint, contentType string, contentID uint, title string) {
	if t == nil || t.statRepo == nil || trainerProfileID == 0 {
		return
	}
	ct := strings.TrimSpace(contentType)
	if (ct == "" || contentID == 0) && studentUserID > 0 && t.attrRepo != nil {
		if attr, err := t.attrRepo.Get(ctx, studentUserID, trainerProfileID); err == nil && attr != nil {
			ct, contentID, title = attr.ContentType, attr.ContentID, attr.Title
		}
	}
	if ct == "" || contentID == 0 {
		return
	}
	_ = t.statRepo.UpsertTouch(ctx, trainerProfileID, ct, contentID, strings.TrimSpace(title), 0, 0, 0, 0, 1)
}
