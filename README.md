# Watcharr (personal fork)

This is a personal fork of [sbondCo/Watcharr](https://github.com/sbondCo/Watcharr), kept for my own use. All I want from this project is a database of the movies and TV shows I have watched.

It is not affiliated with the Watcharr project, and **no support is offered**. For the official version, its documentation and its screenshots, use the [upstream repository](https://github.com/sbondCo/Watcharr).

## Why a fork

The original project keeps adding features I have no interest in (games, books and so on). In my opinion they mostly make the codebase grow, while errors and gaps that were reported long ago stay open. The one that matters most to me is language support, requested in [#442](https://github.com/sbondCo/Watcharr/issues/442) back in 2024. Another is the Plex integration, which is still very basic.

## What this fork is

It is frozen on upstream v4.5.0 and does not follow new releases. When upstream publishes one, I look at what it adds or fixes and port only what I need.

Versions look like `4.5.0-fork.4.6.0`: the first number is the upstream release the code is based on, and the one after `fork` is the last upstream release reviewed, with its relevant fixes ported. A trailing counter (`4.5.0-fork.4.6.0.2`) marks further changes of my own made before upstream publishes again.

Added on top of v4.5.0:

- A **TMDB Language** server setting: titles, overviews and posters are fetched from TMDB in the language you choose, with English as fallback for untranslated fields.
- Posters load from TMDB when the locally cached copy is missing.
- Plex sync works season by season: every fully watched season is imported, even when the rest of the show is not watched yet, and a season that is still airing is not marked as finished early.
- Marking a season or an episode counts as a change to the show for the "Last Changed" sort.
- The fix for searching your own list, backported from v4.6.0 without the rest of that release.

Switched off or hidden:

- Game support, the Sonarr/Radarr integration and trusted header authentication: their settings are gone from the server settings page and their configuration is never loaded.
- The multi-user parts of the interface (user management, sharing and following lists, user search, privacy settings). Signing up is always off; the first user is still created by the setup flow.

The pages and components of the interface that nothing reaches any more have been deleted, and so have the upstream documentation site, changelog, GitHub workflows and compose files. The server code behind what is switched off is left in place.

## Credit

The idea and the design of the language setting come from [fjacques-2025](https://github.com/fjacques-2025), author of the upstream pull request [feat: configurable metadata language (TMDB_LANG) with English fallback](https://github.com/sbondCo/Watcharr/pull/1079). This fork reimplements that work after the TMDB code moved to `server/media/tmdb`.

Everything else is the work of the [Watcharr](https://github.com/sbondCo/Watcharr) authors and contributors.

## Running it

No Docker image is published for this fork. Build and run it from source with [docker-compose.tmdb-lang.yml](./docker-compose.tmdb-lang.yml):

```bash
docker compose -f docker-compose.tmdb-lang.yml up -d --build
```

## Things to know

- Content already on your lists keeps its previous language until you open its page again.
- Search and discover results have no English fallback.

## License

This project is licensed under the GPLv3 license, like the original. See the [LICENSE](LICENSE) file.
