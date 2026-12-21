package watched

import (
	"testing"
	"time"

	"github.com/sbondCo/Watcharr/database/entity"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Viewing a season saves it as the last viewed one, which must not count as
// a change for the "Last Changed" sort (updated_at).
func TestUpdateWatchedLastViewedSeasonKeepsUpdatedAt(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE watcheds (id integer primary key, created_at datetime, updated_at datetime, deleted_at datetime, user_id integer, last_viewed_season integer)").Error; err != nil {
		t.Fatal(err)
	}
	orig := time.Date(2025, 1, 2, 15, 4, 7, 0, time.UTC)
	if err := db.Exec("INSERT INTO watcheds (id, created_at, updated_at, user_id) VALUES (1, ?, ?, 1)", orig, orig).Error; err != nil {
		t.Fatal(err)
	}

	s := &Service{db: db}
	if err := s.UpdateWatchedLastViewedSeason(1, 1, 2); err != nil {
		t.Fatal(err)
	}

	var got entity.Watched
	if err := db.Select("id", "updated_at", "last_viewed_season").First(&got, 1).Error; err != nil {
		t.Fatal(err)
	}
	if got.LastViewedSeason == nil || *got.LastViewedSeason != 2 {
		t.Fatalf("last viewed season not saved: %v", got.LastViewedSeason)
	}
	if !got.UpdatedAt.Equal(orig) {
		t.Fatalf("updated_at changed by viewing a season: %v", got.UpdatedAt)
	}
}
