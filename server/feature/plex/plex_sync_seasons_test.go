package plex

import "testing"

func TestTMDBSeasonsInfoSeasonIncomplete(t *testing.T) {
	info := &tmdbSeasonsInfo{
		episodeCount:      map[int]int{0: 30, 1: 10, 2: 8, 3: 4},
		nextEpisodeSeason: 3,
	}
	tests := []struct {
		name   string
		info   *tmdbSeasonsInfo
		season int
		viewed int
		want   bool
	}{
		{"all episodes watched", info, 1, 10, false},
		{"plex has more episodes than tmdb", info, 1, 12, false},
		{"plex is missing episodes", info, 2, 6, true},
		// TMDB only lists the episodes aired so far, but one more is coming.
		{"season still airing", info, 3, 4, true},
		{"specials are never checked", info, 0, 2, false},
		{"season unknown to tmdb", info, 7, 3, false},
		{"tmdb unavailable", nil, 2, 1, false},
	}
	for _, tt := range tests {
		if got := tt.info.seasonIncomplete(tt.season, tt.viewed); got != tt.want {
			t.Errorf("%s: seasonIncomplete(%d, %d) = %v, want %v",
				tt.name, tt.season, tt.viewed, got, tt.want)
		}
	}
	if !info.seasonAiring(3) || info.seasonAiring(2) || (*tmdbSeasonsInfo)(nil).seasonAiring(3) {
		t.Error("seasonAiring: wrong result")
	}
}
