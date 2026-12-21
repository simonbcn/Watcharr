package watchedutil

import (
	"log/slog"
	"strconv"
	"time"

	"github.com/sbondCo/Watcharr/database/entity"
	"gorm.io/gorm"
)

// Move a watched entry's UpdatedAt ("Last Changed" sort) forward to `at`,
// for changes that don't write to the watched row itself (season/episode
// added or edited). Pass a zero `at` to use the current time; imports pass
// the date the thing was actually watched.
// Never moves the date backwards. Failures are only logged, since this is
// never important enough to fail the change that triggered it.
func TouchWatched(db *gorm.DB, userID uint, watchedID uint, at time.Time) {
	if at.IsZero() {
		at = time.Now()
	}
	at = at.UTC()
	err := db.
		Model(&entity.Watched{}).
		Where("id = ? AND user_id = ? AND updated_at < ?", watchedID, userID, at).
		UpdateColumn("updated_at", at).
		Error
	if err != nil {
		slog.Error("TouchWatched: Failed to update updated_at.",
			"watched_id", watchedID, "error", err)
	}
}

// Get biggest season watching or biggest season watched.
func GetLatestWatchedInTv(
	ws []entity.WatchedSeason,
	we []entity.WatchedEpisode,
) string {
	if len(ws) <= 0 && len(we) <= 0 {
		return ""
	}

	seasonNum := getLatestWatchedSeasonInTv(ws)
	episode := getLatestWatchedEpisodeInTv(we, seasonNum)

	if seasonNum > -1 && episode.ID != 0 {
		// If we have a season num and an episode
		return SeasonAndEpToReadable(seasonNum, episode.EpisodeNumber)
	} else if seasonNum > -1 {
		// If we only have a season num
		return "Season " + strconv.Itoa(seasonNum)
	} else if episode.ID != 0 {
		// If we only have an episode
		return SeasonAndEpToReadable(episode.SeasonNumber, episode.EpisodeNumber)
	}

	return ""
}

func getLatestWatchedSeasonInTv(ws []entity.WatchedSeason) int {
	if len(ws) <= 0 {
		return -1
	}

	biggestWatched := -1
	biggestWatching := -1

	for i := range ws {
		v := &ws[i]
		switch v.Status {
		case entity.WATCHING:
			if v.SeasonNumber > biggestWatching {
				biggestWatching = v.SeasonNumber
			}
		case entity.FINISHED:
			if v.SeasonNumber > biggestWatched {
				biggestWatched = v.SeasonNumber
			}
		}
	}

	if biggestWatching >= 0 {
		return biggestWatching
	}

	return biggestWatched
}

func getLatestWatchedEpisodeInTv(
	we []entity.WatchedEpisode,
	seasonNum int,
) entity.WatchedEpisode {
	if len(we) <= 0 {
		return entity.WatchedEpisode{}
	}

	biggestWatchedIdx := -1
	biggestWatchingIdx := -1

	for i := range we {
		v := &we[i]

		if seasonNum >= 0 && v.SeasonNumber != seasonNum {
			// If we have a seasonNum, ensure the episode we find is in
			// that season.
			continue
		}

		switch v.Status {
		case entity.WATCHING:
			if biggestWatchingIdx == -1 {
				biggestWatchingIdx = i
				continue
			}
			if v.EpisodeNumber > we[biggestWatchingIdx].EpisodeNumber ||
				v.SeasonNumber > we[biggestWatchingIdx].SeasonNumber {
				biggestWatchingIdx = i
			}
		case entity.FINISHED:
			if biggestWatchedIdx == -1 {
				biggestWatchedIdx = i
				continue
			}
			if v.EpisodeNumber > we[biggestWatchedIdx].EpisodeNumber ||
				v.SeasonNumber > we[biggestWatchedIdx].SeasonNumber {
				biggestWatchedIdx = i
			}
		}
	}

	if biggestWatchingIdx > -1 {
		return we[biggestWatchingIdx]
	} else if biggestWatchedIdx > -1 {
		return we[biggestWatchedIdx]
	}

	return entity.WatchedEpisode{}
}

func SeasonAndEpToReadable(
	seasonNum int,
	episodeNum int,
) string {
	return "S" + strconv.Itoa(seasonNum) + "E" + strconv.Itoa(episodeNum)
}
