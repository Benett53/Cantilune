# Changelog

All notable changes to Cantilune. The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project follows [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [1.5.0] – 2026-12-14

### Changed
- Plainer playlist names without emoji, in English and German. Existing playlists are renamed at the next run and keep their ID, songs you edited and learned preferences.
- The prefix is empty by default. A saved prefix is kept: if you have saved the settings before, `🎧` is stored there, so clear the *Prefix* field to remove it.
- Custom situations keep the emoji you set for them.

| Before | After |
|---|---|
| `🎧 Gym Hardstyle ⚡` (format of all playlists) | `Gym Hardstyle` |
| `🎧 Driving 🚗` (Mix) | `Driving` |
| Waking Up Good Mood / Aufwachen Gute Laune | Waking Up Upbeat / Aufwachen Fröhlich |
| Waking Up Gentle / Aufwachen Sanft | Waking Up Calm / Aufwachen Ruhig |
| Waking Up Power / Aufwachen Power | Waking Up Energetic / Aufwachen Energiegeladen |
| Road Trip Sing-Along / Roadtrip Mitsingen | Road Trip Pop / Roadtrip Pop |
| Shower Sing-Along / Duschen Mitsingen | Shower Pop / Duschen Pop |
| Cleaning Pop Hits / Putzen Pop-Hits | Cleaning Pop / Putzen Pop |
| With Kids Feel-Good Pop / Mit Kindern Gute-Laune-Pop | With Kids Pop / Mit Kindern Pop |
| Motivation Epic / Motivation Episch | Motivation Orchestral |
| Party Schlager & Party Hits / Party Schlager & Partyhits | Party Schlager & Party |
| BBQ & Summer / Grillen & Sommer | BBQ / Grillen |
| Date Night / Date & Romantik | Romantic / Romantik |
| Dinner mit Gästen | Abendessen mit Gästen |

The preset dropdown in the settings is unchanged, so saved selections stay valid.

## [1.4.3] – 2026-12-13

### Fixed
- Comparing genres took seconds to minutes if a genre tag contained thousands of words. The time now stays short for any tag length; the results are the same.

## [1.4.2] – 2026-12-13

### Fixed
- If setting the comment of a newly created playlist or archive copy failed, it stayed without the Cantilune marker and was never updated or removed, and the next run created another one. Such a playlist is now deleted again, and the previous one is kept until its replacement is complete.
- Custom situations with repeated names could share one playlist with another situation, for example "Rock", "Rock" and "Rock 2". Every custom situation now has its own.

## [1.4.1] – 2026-12-13

### Fixed
- *Learn from playlist edits*: if Navidrome could not return the songs of a playlist, every song counted as removed by the user and was avoided for 60 days. Cantilune now learns nothing from a playlist it could not read.
- *Avoid repeats*: with several runs on one day, for example with a custom schedule, only the songs of the last run were remembered. All playlists of a day now count, up to 1,000 songs per day.
- If Navidrome could not return the playlists of a user, Cantilune created a second playlist for every situation, and the next run deleted the original, so the playlist ID changed. Playlists of that user are now left unchanged until the next run and counted as failed.

## [1.4.0] – 2026-10-18

### Changed
- Playlists are now updated in place: every run replaces the songs of the existing playlist instead of creating a new playlist and deleting the old one. The playlist keeps its ID, so apps that sync playlists, such as Symfonium, no longer keep a copy of every previous day. Playlists left behind in such apps by earlier versions disappear after a full sync of the app.
- With *Archive* enabled, the previous songs are saved as a private, dated copy; the current playlist itself is no longer renamed.
- The summary line counts created and updated playlists separately.

### Tests
- End-to-end tests check that regenerated playlists keep their IDs and run against Navidrome 0.64.2.

## [1.3.3] – 2026-10-05

### Fixed
- *Learn from playlist edits* could record dozens of false edits: after the option had been off for a while, or when the stored songs belonged to another playlist, every difference to the current playlist counted as removed or added by the user. Cantilune now stores the playlist ID with the generated songs, keeps them up to date even while learning is off, and only learns from the playlist they belong to.
- A playlist whose comment merely mentioned `#cl:` could be treated as a Cantilune playlist and deleted. Markers are now only recognized with the fingerprint Cantilune writes.

### Changed
- Situations without matching songs are counted as "without matching songs" in the summary line instead of "failed", and no longer make the run end with an error.

## [1.3.2] – 2026-09-24

### Added
- The log line at the end of a run shows how long the run took.
- End-to-end tests now update from the previous release to the new build and use a library of 1,590 songs; Navidrome 0.64.1 is tested.

### Changed
- The package is built by a small Go program (`cmd/buildndp`) instead of `zip` and `jq`, so it can be built and reproduced on any platform with Go and TinyGo.
- The manifest names "Cantilune contributors" as author.
- Updated GitHub Actions and the Navidrome plugin PDK.

### Documentation
- Updating: Navidrome disables a plugin whose file has changed. Settings are kept; enable Cantilune again after replacing the file.
- How Windows builds differ from Linux builds; reproducibility is only promised for Linux.

## [1.3.1] – 2026-09-19

### Fixed
- Settings saved by version 1.0.0 contained German preset and selection values. The web UI marked them as invalid, did not fill in defaults and could not be saved until every field was changed by hand. Preset and selection are now stored under new field names, so the form starts from valid defaults. Old values are still used until the settings are saved again.

### Changed
- After updating, the preset and selection of every situation show their defaults in the web UI. Choices that differ from the defaults need to be selected again once; enabled situations, track counts and users are kept.

## [1.3.0] – 2026-09-15

### Added
- *Playlists for*: one shared playlist per situation, or a private playlist for every permitted user based on that user's own favorites and listening history. Stored data is kept separately per user.
- *Learn from playlist edits*: songs removed from a Cantilune playlist are avoided for 60 days, songs added are preferred.
- *Log why each song was chosen*: one log line per song with its weight and factor groups.
- *Preview only*: runs the selection and logs the result without changing playlists.
- Adjustable weights for genre fit, tempo/energy/mood, favorites/ratings and variety.
- *Archive*: replaced playlists can be kept as private, dated copies for up to 30 days.
- *Playlist language*: situation and preset names in English or German.
- Quality metrics in the log: exact genre share, artist variety, repeats and coherence.
- Security policy with threat model and permission overview, contribution guidelines, code of conduct.
- Documentation of the algorithm, performance measurements and test strategy in `docs/`.
- Releases include `SHA256SUMS`, an SPDX SBOM and a signed build provenance attestation; the build is reproducible.
- CI: golangci-lint, CodeQL, govulncheck, fuzzing, a load profile with 100,000 songs and end-to-end tests against Navidrome 0.63.2 and 0.64.0. Dependabot keeps dependencies and actions up to date.

### Changed
- Songs follow each other by similarity in genre, year and energy instead of pure random order when a playlist has no rising or falling flow.
- Every candidate's genre tags are verified, because Navidrome filters genres with SQL `LIKE`.
- At most 40 genre queries per playlist.
- Releases are built with the latest Go 1.26 patch release instead of Go 1.25.0.

### Fixed
- Genre normalization created a string replacer on every comparison; generating a playlist from 100,000 songs is now about nine times faster and allocates about 40 times less memory.

## [1.2.0] – 2026-09-14

### Fixed
- Genre matching compared parts of words, so presets picked up unrelated genres: `Dance` matched `Dancehall`, `Reggae` matched `Reggaeton`, `Hardcore` matched `Hardcore Punk`, `Classical` matched `Neoclassical Metal`, `Folk` and `Drone` matched their metal variants. Genres are now compared as whole words; only real sub-genres such as `Deep House` or `Euphoric Hardstyle` count.
- A genre with many sub-genres in the library (e.g. House) could dominate a preset. Every genre of a preset now gets an equal share of the candidates and of the final playlist.
- Excluded genres are also matched as whole words (`Christmas` excludes `Christmas Pop`).

### Changed
- Genre fit is part of the song weight: songs tagged exactly with a wanted genre, and songs without many unrelated genre tags, are preferred.
- BPM and energy estimates have less influence, so missing or inaccurate tags no longer push songs out of a playlist.

## [1.1.0] – 2026-09-14

### Changed
- The plugin is now fully in English: settings page, situation and preset names, playlist names, playlist comments and log messages
- Code comments and tests are in English

### Compatibility
- Settings saved with 1.0.0 keep working: German preset names, selection modes, energy and flow values are mapped to the new English values
- Existing playlists are renamed automatically the next time the settings are saved or at the next scheduled run

## [1.0.0] – 2026-09-14

First public release.

### Features
- 30 situations in six categories, each with several presets, defined in `catalog/presets.json`
- One playlist per situation, replaced every day
- Selection modes: balanced, favorites, discover, recently added
- Weighted selection based on genre, year, BPM (including half and double values), ReplayGain, mood, rating, play count and date added
- Tolerant genre matching with suggestions for missing genres in the log
- Per-artist limit and filters for duration, intros and explicit content
- Energy flow per situation: random, rising or falling
- History of recent days in the key-value store to reduce repeats
- Custom situations with user-defined filters
- Schedule by time of day or cron expression, with immediate update after saving
- Option to delete all generated playlists before uninstalling

[1.4.0]: https://github.com/Benett53/Cantilune/releases/tag/v1.4.0
[1.3.3]: https://github.com/Benett53/Cantilune/releases/tag/v1.3.3
[1.3.2]: https://github.com/Benett53/Cantilune/releases/tag/v1.3.2
[1.3.1]: https://github.com/Benett53/Cantilune/releases/tag/v1.3.1
[1.3.0]: https://github.com/Benett53/Cantilune/releases/tag/v1.3.0
[1.2.0]: https://github.com/Benett53/Cantilune/releases/tag/v1.2.0
[1.1.0]: https://github.com/Benett53/Cantilune/releases/tag/v1.1.0
[1.0.0]: https://github.com/Benett53/Cantilune/releases/tag/v1.0.0
