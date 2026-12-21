package watchedutil_test

import (
	"testing"
	"time"

	"github.com/sbondCo/Watcharr/database/dbmodel"
	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/feature/watched/watchedutil"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestTouchWatched(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE watcheds (id integer primary key, created_at datetime, updated_at datetime, deleted_at datetime, user_id integer, last_viewed_season integer)").Error; err != nil {
		t.Fatal(err)
	}
	orig := time.Date(2025, 1, 2, 15, 4, 7, 389861491, time.UTC)
	w := entity.Watched{
		GormModel: dbmodel.GormModel{ID: 1, CreatedAt: orig, UpdatedAt: orig},
		UserID:    1,
	}
	if err := db.Select("ID", "CreatedAt", "UpdatedAt", "UserID").Create(&w).Error; err != nil {
		t.Fatal(err)
	}
	get := func() time.Time {
		var got entity.Watched
		if err := db.Select("id", "updated_at").First(&got, 1).Error; err != nil {
			t.Fatal(err)
		}
		return got.UpdatedAt
	}

	// Older date: must not move backwards.
	watchedutil.TouchWatched(db, 1, 1, orig.Add(-time.Hour))
	if got := get(); !got.Equal(orig) {
		t.Fatalf("moved backwards: %v", got)
	}

	// Wrong user: no change.
	watched := time.Date(2026, 12, 13, 21, 39, 3, 0, time.UTC)
	watchedutil.TouchWatched(db, 2, 1, watched)
	if got := get(); !got.Equal(orig) {
		t.Fatalf("changed for wrong user: %v", got)
	}

	// Import with the real watched date (in a non UTC zone).
	watchedutil.TouchWatched(db, 1, 1, watched.In(time.FixedZone("CET", 3600)))
	if got := get(); !got.Equal(watched) {
		t.Fatalf("want %v, got %v", watched, got)
	}

	// Zero date: now.
	before := time.Now().Add(-time.Second)
	watchedutil.TouchWatched(db, 1, 1, time.Time{})
	if got := get(); got.Before(before) {
		t.Fatalf("zero date should use now, got %v", got)
	}
}
