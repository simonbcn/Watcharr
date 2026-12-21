package plex

import (
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/sbondCo/Watcharr/activity"
	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/domain"
	"github.com/sbondCo/Watcharr/job"
	"github.com/sbondCo/Watcharr/media/tmdb"
	"github.com/sbondCo/Watcharr/util"
	"gorm.io/gorm"
)

type PlexSyncResponse struct {
	JobId string `json:"jobId"`
}

type WatchedProvider interface {
	AddWatched(userId uint, ar domain.WatchedAddRequest, extraProps domain.WatchedAddExtraProps) (entity.Watched, error)
}

type SyncService struct {
	db   *gorm.DB
	s    *Service
	wp   WatchedProvider
	wsp  domain.SetWatchedSeasonProvider
	wep  domain.SetWatchedEpisodeProvider
	tmdb *tmdb.TMDB
}

func NewSyncService(
	db *gorm.DB,
	s *Service,
	wp WatchedProvider,
	wsp domain.SetWatchedSeasonProvider,
	wep domain.SetWatchedEpisodeProvider,
	tmdb *tmdb.TMDB,
) *SyncService {
	return &SyncService{
		db,
		s,
		wp,
		wsp,
		wep,
		tmdb,
	}
}

// What TMDB knows about the seasons of a show, used to tell a season that
// is really finished from one that is still airing: Plex reports a season
// as fully watched as soon as every episode *it has* is watched, which is
// always the case when following a show week by week.
type tmdbSeasonsInfo struct {
	// Total episodes per season number.
	episodeCount map[int]int
	// Season of the next episode to air (-1 if there is none).
	nextEpisodeSeason int
}

// Returns nil if TMDB can't be asked, in which case what Plex says is
// trusted (same as before this check existed).
func (s *SyncService) getTMDBSeasonsInfo(tmdbId int) *tmdbSeasonsInfo {
	if s.tmdb == nil {
		return nil
	}
	details, err := s.tmdb.ShowDetails(tmdb.ShowDetailsOptions{
		ID:             strconv.Itoa(tmdbId),
		DontRunDBCache: true,
	})
	if err != nil {
		slog.Warn("plexSyncWatched: Failed to get show details from tmdb, trusting plex season counts.", "tmdb_id", tmdbId, "error", err)
		return nil
	}
	info := &tmdbSeasonsInfo{
		episodeCount:      map[int]int{},
		nextEpisodeSeason: -1,
	}
	for _, v := range details.Seasons {
		info.episodeCount[v.SeasonNumber] = v.EpisodeCount
	}
	if next, ok := details.NextEpisodeToAir.(map[string]any); ok {
		if sn, ok := next["season_number"].(float64); ok {
			info.nextEpisodeSeason = int(sn)
		}
	}
	return info
}

// If the season still has episodes to be watched according to TMDB,
// no matter how many of them Plex has. Specials (season 0) are never
// checked: TMDB lists far more of them than anyone has.
func (i *tmdbSeasonsInfo) seasonIncomplete(seasonNum int, viewedEpisodes int) bool {
	if i == nil || seasonNum <= 0 {
		return false
	}
	if i.nextEpisodeSeason == seasonNum {
		return true
	}
	total, ok := i.episodeCount[seasonNum]
	return ok && viewedEpisodes < total
}

// If the season is the one currently airing according to TMDB.
func (i *tmdbSeasonsInfo) seasonAiring(seasonNum int) bool {
	return i != nil && seasonNum > 0 && i.nextEpisodeSeason == seasonNum
}

// Perform a Plex sync.
// Errors are added silently to the job.
func (s *SyncService) startPlexSync(
	jobId string,
	userId uint,
	userPlexLocalAuth string,
) {
	job.UpdateJobCurrentTask(jobId, userId, "fetching libraries")
	libraries, err := s.s.GetPlexLibraries(userPlexLocalAuth)
	if err != nil {
		slog.Error("plexSyncWatched: Failed to fetch libraries", "user_id", userId, "error", err)
		job.AddJobError(jobId, userId, "failed to get plex libraries")
		job.UpdateJobStatus(jobId, userId, job.JOB_DONE)
		return
	}
	for _, library := range libraries.MediaContainer.Directory {
		slog.Debug("plexSyncWatched: Processing a library", "library_title", library.Title, "library_type", library.Type, "user_id", userId)
		if library.Type == "movie" {
			job.UpdateJobCurrentTask(jobId, userId, "importing movies from "+library.Title)
			movies, err := s.s.GetPlexLibraryItems(userPlexLocalAuth, library.Key)
			if err != nil {
				slog.Error("plexSyncWatched: Failed to fetch movies from library", "library", library.Key, "user_id", userId, "error", err)
				job.AddJobError(jobId, userId, "failed to fetch movies from library "+library.Key)
				continue
			}
			for _, movie := range movies.MediaContainer.Metadata {
				if movie.ViewCount == 0 {
					// Not viewed and not rated, skip importing
					slog.Debug("plexSyncWatched: Skipping unwatched movie:", "movie_name", movie.Title, "user_id", userId)
					continue
				}
				job.UpdateJobCurrentTask(jobId, userId, "importing movie "+movie.Title)
				slog.Info("plexSyncWatched: Importing movie.", "movie_name", movie.Title, "user_id", userId)

				// Find tmdb id
				if len(movie.Guid) <= 0 {
					slog.Error("plexSyncWatched: Movie to import does not have any external guids.", "movie_name", movie.Title, "movie_id", movie.GUID, "user_id", userId)
					job.AddJobError(jobId, userId, "movie could not be imported (no external ids present): "+movie.Title)
					continue
				}
				tmdbIdStr := ""
				for _, v := range movie.Guid {
					if strings.HasPrefix(v.ID, "tmdb://") {
						tmdbIdStr = v.ID[7:]
						break
					}
				}
				if tmdbIdStr == "" {
					slog.Error("plexSyncWatched: Movie to import does not have a tmdb id.", "movie_name", movie.Title, "tmdb_id_str", tmdbIdStr, "movie_id", movie.GUID, "user_id", userId)
					job.AddJobError(jobId, userId, "movie could not be imported (no tmdbId present): "+movie.Title)
					continue
				}
				tmdbId, err := strconv.Atoi(tmdbIdStr)
				if err != nil {
					slog.Error("plexSyncWatched: Movie to import does not have a parseable (to int) tmdb id.", "movie_name", movie.Title, "tmdb_id_str", tmdbIdStr, "movie_id", movie.GUID, "user_id", userId)
					job.AddJobError(jobId, userId, "movie could not be imported (tmdbId was not parseable): "+movie.Title)
					continue
				}

				lastViewedAt := time.Unix(movie.LastViewedAt, 0)
				w, err := s.wp.AddWatched(
					userId,
					domain.WatchedAddRequest{
						Status:      entity.FINISHED,
						TMDBID:      tmdbId,
						ContentType: util.SupportedMediaMovie,
						Rating:      float64(movie.UserRating),
						WatchedDate: lastViewedAt,
					},
					domain.WatchedAddExtraProps{
						ActivityCreatedBy: entity.ActivityCreatedByPlexImport,
						DontRestore:       true,
					})
				if err != nil {
					if errors.Is(err, domain.ErrWatchedExists) {
						slog.Info("plexSyncWatched: Movie already exists on list.")
						continue
					}
					if errors.Is(err, domain.ErrWatchedExistsSoftDeleted) {
						// Entry was manually soft deleted by user at another point,
						// we DontRestore these automatically.
						slog.Warn("plexSyncWatched: Movie exists on list soft deleted.")
						job.AddJobError(
							jobId,
							userId,
							"failed to add movie "+
								movie.Title+
								". You have previously deleted it from your list!")
						continue
					}
					slog.Error("plexSyncWatched: Failed to add movie as watched", "error", err)
					job.AddJobError(jobId, userId, "failed to add movie "+movie.Title)
				} else {
					// 3. Add IMPORTED_ADDED_WATCHED activity
					if !lastViewedAt.IsZero() {
						_, err := activity.
							NewCreator(
								s.db,
								userId,
								w.ID,
								entity.IMPORTED_ADDED_WATCHED,
								false,
								entity.ActivityCreatedByPlexImport,
							).
							SetCustomDate(&lastViewedAt).
							Create()
						if err != nil {
							slog.Error("plexSyncWatched: Failed to add dateswatched activity.", "movie_name", movie.Title,
								"movie_id", movie.GUID, "user_id", userId, "date", lastViewedAt, "unparsed_date", movie.LastViewedAt, "error", err)
						}
					}
				}
			}
		} else if library.Type == "show" {
			job.UpdateJobCurrentTask(jobId, userId, "importing tv shows from "+library.Title)
			shows, err := s.s.GetPlexLibraryItems(userPlexLocalAuth, library.Key)
			if err != nil {
				slog.Error("plexSyncWatched: Failed to fetch shows from library", "library", library.Key, "error", err)
				job.AddJobError(jobId, userId, "failed to fetch shows from library "+library.Key)
				continue
			}
			for _, show := range shows.MediaContainer.Metadata {
				if show.ViewedLeafCount <= 0 {
					// Nothing viewed, skip importing
					slog.Debug("plexSyncWatched: Skipping unwatched show:", "show_name", show.Title, "leaf_count", show.LeafCount, "viewed_leaf_count", show.ViewedLeafCount, "user_id", userId)
					continue
				}
				// A show is imported season by season: every fully watched
				// season is synced, even if other seasons are not watched yet.
				// Episodes of seasons that are still in progress are not synced,
				// unless it is a season that is still airing (see below).
				showCompleted := show.ViewedLeafCount == show.LeafCount
				seriesSeasons, seasonsErr := s.s.GetPlexLibraryItemSeasons(userPlexLocalAuth, show.RatingKey)

				tmdbIdStr := ""
				for _, v := range show.Guid {
					if strings.HasPrefix(v.ID, "tmdb://") {
						tmdbIdStr = v.ID[7:]
						break
					}
				}
				tmdbId, tmdbIdErr := strconv.Atoi(tmdbIdStr)

				// Plex says a season is fully watched when every episode it
				// has is watched, so a season being followed as it airs looks
				// finished after each new episode. TMDB knows how many
				// episodes the season really has, so it has the last word.
				// Seasons being followed like that are synced as WATCHING,
				// along with their watched episodes.
				completedSeasons := map[int]bool{}
				watchingSeasons := map[int]bool{}
				if seasonsErr == nil {
					var tmdbSeasons *tmdbSeasonsInfo
					if tmdbIdStr != "" && tmdbIdErr == nil {
						tmdbSeasons = s.getTMDBSeasonsInfo(tmdbId)
					}
					for _, vs := range seriesSeasons.MediaContainer.Metadata {
						if vs.ViewedLeafCount <= 0 {
							continue
						}
						plexCompleted := vs.ViewedLeafCount == vs.LeafCount
						if tmdbSeasons.seasonIncomplete(vs.Index, vs.ViewedLeafCount) {
							showCompleted = false
							if plexCompleted || tmdbSeasons.seasonAiring(vs.Index) {
								slog.Debug("plexSyncWatched: Season is not finished according to tmdb, syncing as watching.", "series_name", show.Title, "season_num", vs.Index, "leaf_count", vs.LeafCount, "viewed_leaf_count", vs.ViewedLeafCount, "user_id", userId)
								watchingSeasons[vs.Index] = true
							}
						} else if plexCompleted {
							completedSeasons[vs.Index] = true
						}
					}
				}
				if !showCompleted && len(completedSeasons) == 0 && len(watchingSeasons) == 0 {
					if seasonsErr != nil {
						slog.Error("plexSyncWatched: Failed to fetch series seasons.", "series_name", show.Title, "series_id", show.GUID, "user_id", userId, "error", seasonsErr)
						job.AddJobError(jobId, userId, "series seasons could not be imported (request failed): "+show.Title)
					} else {
						slog.Debug("plexSyncWatched: Skipping show with no fully watched season:", "show_name", show.Title, "leaf_count", show.LeafCount, "viewed_leaf_count", show.ViewedLeafCount, "user_id", userId)
					}
					continue
				}
				job.UpdateJobCurrentTask(jobId, userId, "importing show "+show.Title)
				slog.Info("plexSyncWatched: Importing show.", "show_name", show.Title, "user_id", userId)

				if tmdbIdStr == "" {
					slog.Error("plexSyncWatched: Show to import does not have a tmdb id.", "show_name", show.Title, "tmdb_id_str", tmdbIdStr, "show_id", show.GUID, "user_id", userId)
					job.AddJobError(jobId, userId, "movie could not be imported (no tmdbId present): "+show.Title)
					continue
				}
				if tmdbIdErr != nil {
					slog.Error("plexSyncWatched: Show to import does not have a parseable (to int) tmdb id.", "show_name", show.Title, "tmdb_id_str", tmdbIdStr, "show_id", show.GUID, "user_id", userId)
					job.AddJobError(jobId, userId, "show could not be imported (tmdbId was not parseable): "+show.Title)
					continue
				}

				// Only used if the show is not on the list yet. Season status
				// change hooks keep the show status right from there.
				showStatus := entity.WATCHING
				if showCompleted {
					showStatus = entity.FINISHED
				}
				lastViewedAt := time.Unix(show.LastViewedAt, 0)
				w, err := s.wp.AddWatched(
					userId,
					domain.WatchedAddRequest{
						Status:      showStatus,
						ContentType: util.SupportedMediaShow,
						TMDBID:      tmdbId,
						Rating:      float64(show.UserRating),
						WatchedDate: lastViewedAt,
					},
					domain.WatchedAddExtraProps{
						ActivityCreatedBy: entity.ActivityCreatedByPlexImport,
						DontRestore:       true,
					})
				if err != nil {
					if errors.Is(err, domain.ErrWatchedExists) {
						slog.Info("plexSyncWatched: Show already exists on list.")
						// In this case, we allow continuing below to start syncing seasons/episodes
					} else if errors.Is(err, domain.ErrWatchedExistsSoftDeleted) {
						// Entry was manually soft deleted by user at another point,
						// we DontRestore these automatically. We also don't continue
						// because eps/seasons cant be synced.
						slog.Warn("plexSyncWatched: Show exists on list soft deleted.")
						job.AddJobError(
							jobId,
							userId,
							"failed to add show "+
								show.Title+
								". You have previously deleted it from your list!")
						continue
					} else {
						slog.Error("plexSyncWatched: Failed to add show as watched", "error", err)
						job.AddJobError(jobId, userId, "failed to add show "+show.Title)
						// Seasons/episodes can't be synced without an entry.
						continue
					}
				} else {
					// 3. Add IMPORTED_ADDED_WATCHED activity
					// (only when the whole show has been watched)
					if showCompleted && !lastViewedAt.IsZero() {
						_, err := activity.
							NewCreator(
								s.db,
								userId,
								w.ID,
								entity.IMPORTED_ADDED_WATCHED,
								false,
								entity.ActivityCreatedByPlexImport,
							).
							SetCustomDate(&lastViewedAt).
							Create()
						if err != nil {
							slog.Error("plexSyncWatched: Failed to add dateswatched activity.", "movie_name", show.Title,
								"movie_id", show.GUID, "user_id", userId, "date", lastViewedAt, "unparsed_date", show.LastViewedAt, "error", err)
						}
					}
				}

				// Import watched seasons for this serie
				if seasonsErr != nil {
					slog.Error("plexSyncWatched: Failed to fetch series seasons.", "series_name", show.Title, "series_id", show.GUID, "user_id", userId, "error", seasonsErr)
					job.AddJobError(jobId, userId, "series seasons could not be imported (request failed): "+show.Title)
				} else if len(seriesSeasons.MediaContainer.Metadata) <= 0 {
					slog.Info("plexSyncWatched: Series has no seasons.", "series_name", show.Title, "serie_ids", show.GUID, "user_id", userId)
				} else {
					for _, vs := range seriesSeasons.MediaContainer.Metadata {
						slog.Debug("plexSyncWatched: Processing a season.", "full_item", vs, "user_id", userId)
						if !completedSeasons[vs.Index] {
							slog.Debug("plexSyncWatched: Skipping import of unplayed season.", "series_name", show.Title, "season_num", vs.Index, "user_id", userId)
							continue
						}
						job.UpdateJobCurrentTask(jobId, userId, "syncing "+show.Title+" season "+strconv.Itoa(vs.Index))
						var seasonLastViewedAt time.Time
						if vs.LastViewedAt != 0 {
							seasonLastViewedAt = time.Unix(vs.LastViewedAt, 0)
						}
						_, err = s.wsp.SetWatchedSeason(userId, domain.WatchedSeasonSetRequest{
							WatchedID:    w.ID,
							SeasonNumber: vs.Index,
							Status:       entity.FINISHED,

							AddActivityDate:   seasonLastViewedAt,
							ActivityCreatedBy: entity.ActivityCreatedByPlexImport,
						})
						if err != nil {
							slog.Error("plexSyncWatched: Failed to fetch series seasons.", "series_name", show.Title, "series_id", show.GUID, "user_id", userId, "error", err)
							job.AddJobError(jobId, userId, "series season could not be imported (addWatchedSeason request failed): "+show.Title+" season "+strconv.Itoa(vs.Index))
						}
					}
				}

				// Import watched episodes for this serie
				seriesEpisodes, err := s.s.GetPlexLibraryItemEpisodes(userPlexLocalAuth, show.RatingKey)
				if err != nil {
					slog.Error("plexSyncWatched: Failed to fetch series episodes.", "series_name", show.Title, "series_id", show.GUID, "user_id", userId, "error", err)
					job.AddJobError(jobId, userId, "series episodes could not be imported (request failed): "+show.Title)
				} else if len(seriesEpisodes.MediaContainer.Metadata) <= 0 {
					slog.Info("plexSyncWatched: Series has no episodes.", "series_name", show.Title, "series_id", show.GUID, "user_id", userId)
				} else {
					for _, vs := range seriesEpisodes.MediaContainer.Metadata {
						slog.Debug("plexSyncWatched: Processing an episode.", "full_item", vs, "user_id", userId)
						if vs.ViewCount <= 0 {
							slog.Debug("plexSyncWatched: Skipping import of unplayed episode.", "series_name", show.Title, "season_num", vs.ParentIndex, "episode_num", vs.Index, "user_id", userId)
							continue
						}
						if !showCompleted && !completedSeasons[vs.ParentIndex] && !watchingSeasons[vs.ParentIndex] {
							slog.Debug("plexSyncWatched: Skipping import of episode from a season still in progress.", "series_name", show.Title, "season_num", vs.ParentIndex, "episode_num", vs.Index, "user_id", userId)
							continue
						}
						job.UpdateJobCurrentTask(jobId, userId, "syncing "+show.Title+" season "+strconv.Itoa(vs.ParentIndex)+" episode "+strconv.Itoa(vs.Index))
						var episodeLastViewedAt time.Time
						if vs.LastViewedAt != 0 {
							episodeLastViewedAt = time.Unix(vs.LastViewedAt, 0)
						}
						_, err = s.wep.SetWatchedEpisode(userId, domain.WatchedEpisodeSetRequest{
							WatchedID:     w.ID,
							SeasonNumber:  vs.ParentIndex,
							EpisodeNumber: vs.Index,
							Status:        entity.FINISHED,

							ActivityCreatedBy: entity.ActivityCreatedByPlexImport,
							AddActivityDate:   episodeLastViewedAt,
						})
						if err != nil {
							slog.Error("plexSyncWatched: Failed to import series episode.", "series_name", show.Title, "season_num", vs.ParentIndex, "episode_num", vs.Index, "user_id", userId, "error", err)
							job.AddJobError(jobId, userId, "series episode could not be imported (addWatchedEpisode request failed): "+show.Title+" "+vs.Title)
						}
					}
				}

				// Seasons still airing: make sure they are on the list as
				// WATCHING. Done after the episodes so it also corrects a
				// season marked as FINISHED by mistake (by a previous sync or
				// by the episode hook when TMDB doesn't list the episodes yet
				// to air). Any other status the user chose is left alone.
				if seasonsErr == nil {
					for _, vs := range seriesSeasons.MediaContainer.Metadata {
						if !watchingSeasons[vs.Index] {
							continue
						}
						var existing []entity.WatchedSeason
						err := s.db.
							Where("watched_id = ? AND user_id = ? AND season_number = ?", w.ID, userId, vs.Index).
							Limit(1).
							Find(&existing).
							Error
						if err != nil {
							slog.Error("plexSyncWatched: Failed to look up watched season.", "series_name", show.Title, "season_num", vs.Index, "user_id", userId, "error", err)
							continue
						}
						if len(existing) > 0 && existing[0].Status != entity.FINISHED {
							continue
						}
						var seasonLastViewedAt time.Time
						if vs.LastViewedAt != 0 {
							seasonLastViewedAt = time.Unix(vs.LastViewedAt, 0)
						}
						_, err = s.wsp.SetWatchedSeason(userId, domain.WatchedSeasonSetRequest{
							WatchedID:    w.ID,
							SeasonNumber: vs.Index,
							Status:       entity.WATCHING,

							AddActivityDate:   seasonLastViewedAt,
							ActivityCreatedBy: entity.ActivityCreatedByPlexImport,
						})
						if err != nil {
							slog.Error("plexSyncWatched: Failed to set airing season as watching.", "series_name", show.Title, "season_num", vs.Index, "user_id", userId, "error", err)
							job.AddJobError(jobId, userId, "series season could not be imported (addWatchedSeason request failed): "+show.Title+" season "+strconv.Itoa(vs.Index))
						}
					}
				}
			}
		}
	}
	job.UpdateJobStatus(jobId, userId, job.JOB_DONE)
}

func (s *SyncService) PlexSyncWatched(
	userId uint,
	userPlexLocalAuth string,
) (PlexSyncResponse, error) {
	jobId, err := job.AddJob("plex_sync", userId)
	if err != nil {
		slog.Error("startPlexSync: Failed to create a job", "error", err)
		return PlexSyncResponse{}, errors.New("failed to create job")
	}

	job.UpdateJobStatus(jobId, userId, job.JOB_RUNNING)

	go s.startPlexSync(
		jobId,
		userId,
		userPlexLocalAuth,
	)

	return PlexSyncResponse{JobId: jobId}, nil
}

// Sync Task.
func (s *SyncService) TaskSync() error {
	slog.Info("TaskSync: Starting.")

	users := []entity.User{}
	err := s.db.
		Model(&entity.User{}).
		Where("type = ?", entity.PLEX_USER).
		Preload("UserServices",
			"name = ? AND auto_sync = ?", entity.UserServiceNamePlex, true).
		Find(&users).
		Error
	if err != nil {
		slog.Error("TaskSync: Failed to get users", "error", err)
		return errors.New("failed to get users")
	}

	slog.Debug("TaskSync: Got plex users.", "count", len(users))

	for i := range users {
		plexUser := &users[i]
		slog.Debug("TaskSync: Processing user.", "name", plexUser.Username)

		for _, v := range plexUser.UserServices {
			slog.Debug("TaskSync: Processing UserService.", "id", v.ID)

			if v.Name != entity.UserServiceNamePlex || !v.AutoSync {
				// our sql query shouldn't allow this, but this defence is nice
				// anyways.
				slog.Warn("TaskSync: Encountered wrong UserService.", "id", v.ID)
				continue
			}

			resp, err := s.PlexSyncWatched(
				v.UserID,
				v.AuthToken2,
			)
			if err != nil {
				slog.Error("TaskSync: Starting sync failed!",
					"user_id", v.UserID, "service_id", v.ID, "error", err)
				continue
			}
			slog.Info("TaskSync: Job started successfully.", "job_id", resp.JobId)
		}
	}

	slog.Info("TaskSync: Done.")

	return nil
}
