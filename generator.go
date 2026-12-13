package main

import (
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"time"

	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"

	"cantilune/catalog"
)

const (
	markerPrefix  = "#cl:"
	archivePrefix = "#cla:"
	// Marker used during development under the name NaviBeat; such playlists
	// are still recognized, replaced and cleaned up.
	oldMarkerPrefix = "#nb:"
	// On startup, an unchanged playlist younger than this is considered current.
	freshFor = 23 * time.Hour
)

type generator struct {
	cat *catalog.Catalog
	cfg Settings
	rng *rand.Rand
	// startup: only create missing, changed or outdated playlists.
	startup bool

	allowedUsers map[string]string // lower(username) -> username; nil = unknown
	genreCache   map[string][]libraryGenre
}

// managedPlaylist is a playlist created by Cantilune.
type managedPlaylist struct {
	playlist
	situationID string
	fingerprint string
}

// archivedPlaylist is a replaced playlist kept as private archive.
type archivedPlaylist struct {
	playlist
	situationID string
	date        time.Time
}

// playlistIndex holds the Cantilune playlists found on the server.
type playlistIndex struct {
	managed  map[string][]managedPlaylist // by situation ID
	archived []archivedPlaylist
	// unreadable holds the users (lowercase) whose playlists could not be read.
	unreadable map[string]bool
}

func (idx playlistIndex) forOwner(situationID, owner string) []managedPlaylist {
	var out []managedPlaylist
	for _, pl := range idx.managed[situationID] {
		if equalFold(pl.Owner, owner) {
			out = append(out, pl)
		}
	}
	return out
}

func newGenerator(cat *catalog.Catalog, cfg Settings, startup bool) *generator {
	return &generator{
		cat:        cat,
		cfg:        cfg,
		rng:        rand.New(rand.NewSource(nowFn().UnixNano())),
		startup:    startup,
		genreCache: map[string][]libraryGenre{},
	}
}

func (g *generator) run() error {
	start := time.Now()
	g.loadAllowedUsers()

	base := buildJobs(g.cat, g.cfg)
	keepSituation := map[string]bool{} // situations whose playlists must not be removed at all
	jobs := base
	if g.cfg.Personal() {
		users := g.permittedUsers()
		if len(users) == 0 {
			return errors.New("personal playlists need at least one permitted user (plugin settings → user access)")
		}
		jobs = personalJobs(base, users)
	}

	var ready []Job
	keepOwner := map[string]bool{} // situation ID + owner of playlists that are still wanted
	failed := 0
	for _, j := range jobs {
		user, err := g.resolveUser(j.User)
		if err != nil {
			logf(pdk.LogError, "%s skipped: %v", j.Name, err)
			keepSituation[j.ID] = true
			failed++
			continue
		}
		j.User = user
		j.Fingerprint = fingerprint(j, g.cfg)
		keepOwner[ownerKey(j.ID, user)] = true
		ready = append(ready, j)
	}

	owners := make([]string, 0, len(ready))
	for _, j := range ready {
		owners = append(owners, j.User)
	}
	idx := g.scanPlaylists(owners)
	logf(pdk.LogInfo, "starting generation (%s): %d playlists, %d existing Cantilune playlists",
		g.modeLabel(), len(ready), countManaged(idx.managed))

	// empty: no matching songs; the previous playlist is kept, which is not an error.
	created, updated, unchanged, previewed, empty := 0, 0, 0, 0, 0
	for _, j := range ready {
		// An existing playlist would look missing and be created a second time.
		if idx.unreadable[strings.ToLower(j.User)] {
			logf(pdk.LogError, "%s for %s skipped: existing playlists could not be read", j.Name, j.User)
			failed++
			continue
		}
		existing := idx.forOwner(j.ID, j.User)
		if g.startup && !g.cfg.DryRun && isUpToDate(existing, j) {
			unchanged++
			continue
		}

		current, readable := g.playlistSongs(existing)
		if readable && g.cfg.LearnFromEdits && !g.cfg.DryRun && len(existing) > 0 {
			if removed, added := g.learnFromEdits(j.ID, j.User, existing, current); removed+added > 0 {
				logf(pdk.LogInfo, "%s for %s: learned from playlist edits (%d removed, %d added)", j.Name, j.User, removed, added)
			}
		}
		ctx := songContext{Recent: g.loadHistory(j.ID, j.User), Feedback: g.loadFeedback(j.ID, j.User)}
		for id := range current {
			ctx.Recent[id] = 0
		}

		ids, st, err := g.selectSongs(j, ctx)
		if err != nil {
			logf(pdk.LogError, "%s: could not load songs: %v", j.Name, err)
			failed++
			continue
		}
		if len(ids) == 0 {
			hint := ""
			if len(st.Similar) > 0 {
				hint = "; similar genres in your library: " + strings.Join(st.Similar, ", ")
			}
			logf(pdk.LogWarn, "%s: no matching songs (%s)%s. The previous playlist is kept.", j.Name, st.summary(0), hint)
			empty++
			continue
		}

		if g.cfg.DryRun {
			logf(pdk.LogInfo, "preview %s for %s (no changes made): %s", j.Name, j.User, st.summary(len(ids)))
			g.logDetails(j, st)
			previewed++
			continue
		}

		id, replaced, err := g.writePlaylist(j, existing, ids)
		if err != nil {
			logf(pdk.LogError, "could not create %s: %v", j.Name, err)
			failed++
			continue
		}
		g.saveHistory(j.ID, j.User, ids)
		g.saveGenerated(j.ID, j.User, id, ids)
		if replaced {
			updated++
		} else {
			created++
		}
		logf(pdk.LogInfo, "%s for %s: %s", j.Name, j.User, st.summary(len(ids)))
		g.logDetails(j, st)
	}

	if g.cfg.DryRun {
		logf(pdk.LogInfo, "preview finished: %d playlists previewed, %d without matching songs, %d failed in %s. Disable \"Preview only\" to create them.", previewed, empty, failed, elapsed(start))
		return nil
	}

	removed := g.deleteOldPlaylists(idx, keepSituation, keepOwner)
	expired := g.expireArchives(idx.archived)

	logf(pdk.LogInfo, "generation finished: %d created, %d updated, %d unchanged, %d without matching songs, %d removed, %d archives expired, %d failed in %s",
		created, updated, unchanged, empty, removed, expired, failed, elapsed(start))
	if created+updated == 0 && failed > 0 {
		return fmt.Errorf("no playlist created, %d errors (see log)", failed)
	}
	return nil
}

func (g *generator) modeLabel() string {
	switch {
	case g.cfg.DryRun:
		return "preview"
	case g.startup:
		return "missing or changed only"
	}
	return "daily"
}

func (g *generator) logDetails(j Job, st selectionStats) {
	if !g.cfg.LogDetails {
		return
	}
	for i, d := range st.Details {
		logf(pdk.LogInfo, "%s for %s #%d: %s", j.Name, j.User, i+1, d.explain())
	}
}

// removeAll deletes all Cantilune playlists, archives and stored data (cleanup before uninstalling).
func (g *generator) removeAll() error {
	g.loadAllowedUsers()
	var extra []string
	if u, err := g.resolveUser(g.cfg.DefaultUser); err == nil {
		extra = append(extra, u)
	}
	idx := g.scanPlaylists(extra)
	removed := g.deleteOldPlaylists(idx, nil, nil)
	for _, a := range idx.archived {
		if g.deleteManaged(a.playlist) {
			removed++
		}
	}
	for _, prefix := range storePrefixes {
		if _, err := kvDeletePrefix(prefix); err != nil {
			logf(pdk.LogWarn, "could not delete stored data %q: %v", prefix, err)
		}
	}
	logf(pdk.LogInfo, "cleanup finished: %d Cantilune playlists deleted. Cantilune is paused and can now be uninstalled.", removed)
	return nil
}

// permittedUsers returns the users the plugin may act for, sorted by name.
func (g *generator) permittedUsers() []string {
	users := make([]string, 0, len(g.allowedUsers))
	for _, u := range g.allowedUsers {
		users = append(users, u)
	}
	sort.Strings(users)
	return users
}

// scanPlaylists collects the Cantilune playlists of all permitted and the given users.
func (g *generator) scanPlaylists(extraUsers []string) playlistIndex {
	users := map[string]string{}
	for _, u := range g.allowedUsers {
		users[strings.ToLower(u)] = u
	}
	for _, u := range extraUsers {
		if u != "" {
			users[strings.ToLower(u)] = u
		}
	}

	idx := playlistIndex{managed: map[string][]managedPlaylist{}, unreadable: map[string]bool{}}
	seen := map[string]bool{}
	for _, user := range users {
		lists, err := fetchOwnPlaylists(user)
		if err != nil {
			logf(pdk.LogWarn, "could not read playlists of %q: %v", user, err)
			idx.unreadable[strings.ToLower(user)] = true
			continue
		}
		for _, pl := range lists {
			if seen[pl.ID] {
				continue
			}
			seen[pl.ID] = true
			if id, date, ok := parseArchiveMarker(pl.Comment); ok {
				idx.archived = append(idx.archived, archivedPlaylist{playlist: pl, situationID: id, date: date})
			} else if id, fp, ok := parseMarker(pl.Comment); ok {
				idx.managed[id] = append(idx.managed[id], managedPlaylist{playlist: pl, situationID: id, fingerprint: fp})
			}
		}
	}
	return idx
}

// deleteOldPlaylists removes playlists of disabled or deleted situations and of
// owners that no longer get the playlist (e.g. after switching the audience).
func (g *generator) deleteOldPlaylists(idx playlistIndex, keepSituation, keepOwner map[string]bool) int {
	removed := 0
	for id, lists := range idx.managed {
		if keepSituation[id] {
			continue
		}
		for _, pl := range lists {
			if keepOwner[ownerKey(id, pl.Owner)] {
				continue
			}
			if g.deleteManaged(pl.playlist) {
				logf(pdk.LogInfo, "removed %q of %s (situation disabled, deleted or no longer assigned)", pl.Name, pl.Owner)
				removed++
			}
		}
	}
	return removed
}

// writePlaylist puts the new songs into the playlist of the job. If the
// playlist exists, its songs are replaced in place, so it keeps its ID: clients
// that cache playlists by ID (for example Symfonium) would otherwise keep every
// day's playlist as a separate entry. The previous songs are copied into an
// archive first if archiving is enabled. Duplicates are retired. Only if the
// playlist cannot be updated is a new one created and the old one retired.
// replaced reports whether an existing playlist was updated.
func (g *generator) writePlaylist(j Job, existing []managedPlaylist, ids []string) (id string, replaced bool, err error) {
	comment := playlistComment(j, g.cfg.Language)
	if len(existing) > 0 {
		keep := newestPlaylist(existing)
		var previous []string
		if g.cfg.ArchiveDays > 0 {
			previous, err = fetchPlaylistSongIDs(g.ownerFor(keep.Owner), keep.ID)
			if err != nil {
				logf(pdk.LogWarn, "%s: could not read the previous songs for the archive: %v", j.Name, err)
			}
		}
		replaceErr := replacePlaylistSongs(j.User, keep.ID, ids)
		if replaceErr == nil {
			// The playlist still has its previous marker, so the next run can retry.
			if err := updatePlaylistMeta(j.User, keep.ID, j.Name, j.Public, comment); err != nil {
				logf(pdk.LogWarn, "%s: could not set name, visibility or comment: %v", j.Name, err)
			}
			if len(previous) > 0 {
				g.archiveCopy(keep, previous)
			}
			for _, old := range existing {
				if old.ID != keep.ID {
					g.retire(old)
				}
			}
			return keep.ID, true, nil
		}
		logf(pdk.LogWarn, "%s: could not update the existing playlist, creating a new one: %v", j.Name, replaceErr)
	}

	id, err = createMarkedPlaylist(j.User, j.Name, ids, j.Public, comment)
	if err != nil {
		return "", false, err
	}
	// The new playlist exists, so retire the previous versions right away.
	for _, old := range existing {
		if old.ID != id {
			g.retire(old)
		}
	}
	return id, false, nil
}

// createMarkedPlaylist creates a playlist and sets its comment, which holds the
// marker. Without it, Cantilune would never recognize the playlist again, so the
// playlist is deleted if the comment cannot be set.
func createMarkedPlaylist(user, name string, songIDs []string, public bool, comment string) (string, error) {
	id, err := createPlaylist(user, name, songIDs)
	if err != nil {
		return "", err
	}
	if err := updatePlaylistMeta(user, id, name, public, comment); err != nil {
		if delErr := deletePlaylist(user, id); delErr != nil {
			logf(pdk.LogWarn, "playlist %q (ID %s) of %s was created incompletely and has to be deleted manually: %v", name, id, user, delErr)
		}
		return "", err
	}
	return id, nil
}

// newestPlaylist returns the most recently changed playlist.
func newestPlaylist(lists []managedPlaylist) managedPlaylist {
	newest := lists[0]
	for _, pl := range lists[1:] {
		if lastChange(pl.playlist).After(lastChange(newest.playlist)) {
			newest = pl
		}
	}
	return newest
}

// lastChange is the time the songs of a playlist were last written.
func lastChange(pl playlist) time.Time {
	if pl.Changed.After(pl.Created) {
		return pl.Changed
	}
	return pl.Created
}

// archiveName and archiveComment describe the archive of a playlist whose songs
// date from the given day.
func archiveName(name string, date time.Time) string {
	return fmt.Sprintf("%s (%s)", name, date.Format(dateLayout))
}

func archiveComment(situationID string, date time.Time) string {
	return "Archived by Cantilune · " + archivePrefix + situationID + ":" + date.Format(dateLayout)
}

// archiveDate is the day the songs of a playlist were generated.
func archiveDate(pl playlist) time.Time {
	date := lastChange(pl).UTC()
	if date.IsZero() {
		date = nowFn().UTC()
	}
	return date
}

// archiveCopy keeps the previous songs of a playlist that was updated in place
// as a private, dated copy.
func (g *generator) archiveCopy(old managedPlaylist, songIDs []string) {
	owner := g.ownerFor(old.Owner)
	date := archiveDate(old.playlist)
	if _, err := createMarkedPlaylist(owner, archiveName(old.Name, date), songIDs, false, archiveComment(old.situationID, date)); err != nil {
		logf(pdk.LogWarn, "could not archive %q: %v", old.Name, err)
	}
}

// retire archives or deletes a replaced playlist.
func (g *generator) retire(old managedPlaylist) {
	if g.cfg.ArchiveDays <= 0 {
		g.deleteManaged(old.playlist)
		return
	}
	date := archiveDate(old.playlist)
	if err := archivePlaylist(g.ownerFor(old.Owner), old.ID, archiveName(old.Name, date), archiveComment(old.situationID, date)); err != nil {
		logf(pdk.LogWarn, "could not archive %q: %v", old.Name, err)
	}
}

// expireArchives deletes archived playlists older than the archive period.
func (g *generator) expireArchives(archived []archivedPlaylist) int {
	cutoff := truncateDay(nowFn()).AddDate(0, 0, -g.cfg.ArchiveDays)
	expired := 0
	for _, a := range archived {
		if g.cfg.ArchiveDays > 0 && !a.date.Before(cutoff) {
			continue
		}
		if g.deleteManaged(a.playlist) {
			expired++
		}
	}
	return expired
}

func (g *generator) ownerFor(owner string) string {
	if actual, ok := g.allowedUsers[strings.ToLower(owner)]; ok {
		return actual
	}
	return owner
}

func (g *generator) deleteManaged(pl playlist) bool {
	owner := pl.Owner
	if g.allowedUsers != nil {
		actual, ok := g.allowedUsers[strings.ToLower(owner)]
		if !ok {
			logf(pdk.LogWarn, "cannot delete %q: owner %q is not permitted for the plugin", pl.Name, owner)
			return false
		}
		owner = actual
	}
	if err := deletePlaylist(owner, pl.ID); err != nil {
		logf(pdk.LogWarn, "could not delete %q: %v", pl.Name, err)
		return false
	}
	return true
}

// playlistSongs returns the songs currently in the given playlists. complete is
// false if a playlist could not be read; songs missing from the result were then
// not necessarily removed by the user.
func (g *generator) playlistSongs(existing []managedPlaylist) (songs map[string]bool, complete bool) {
	songs, complete = map[string]bool{}, true
	for _, pl := range existing {
		ids, err := fetchPlaylistSongIDs(g.ownerFor(pl.Owner), pl.ID)
		if err != nil {
			logf(pdk.LogWarn, "could not read songs of %q, edits are not learned: %v", pl.Name, err)
			complete = false
			continue
		}
		for _, id := range ids {
			songs[id] = true
		}
	}
	return songs, complete
}

func isUpToDate(existing []managedPlaylist, j Job) bool {
	if len(existing) != 1 {
		return false
	}
	pl := existing[0]
	return pl.fingerprint == j.Fingerprint &&
		pl.Name == j.Name &&
		equalFold(pl.Owner, j.User) &&
		nowFn().Sub(lastChange(pl.playlist)) < freshFor
}

func playlistComment(j Job, language string) string {
	intro := "Created by Cantilune"
	if language == catalog.LanguageGerman {
		intro = "Erstellt von Cantilune"
	}
	parts := []string{intro, j.Title}
	if j.PresetLabel != "" {
		parts = append(parts, j.PresetLabel)
	}
	parts = append(parts, catalog.ModeName(j.Mode, language), markerPrefix+j.ID+":"+j.Fingerprint)
	return strings.Join(parts, " · ")
}

// parseMarker reads "#cl:<situation>:<fingerprint>" from the playlist comment.
func parseMarker(comment string) (id, fp string, ok bool) {
	prefix := markerPrefix
	i := strings.LastIndex(comment, prefix)
	if i < 0 {
		prefix = oldMarkerPrefix
		if i = strings.LastIndex(comment, prefix); i < 0 {
			return "", "", false
		}
	}
	rest := markerValue(comment[i+len(prefix):])
	if j := strings.LastIndex(rest, ":"); j >= 0 {
		id, fp = rest[:j], rest[j+1:]
	} else {
		id = rest
	}
	// Current markers always carry the fingerprint Cantilune wrote, so a comment
	// that merely mentions "#cl:" does not make a playlist deletable.
	if id == "" || (prefix == markerPrefix && !isFingerprint(fp)) {
		return "", "", false
	}
	return id, fp, true
}

// isFingerprint reports whether s has the format written by fingerprint().
func isFingerprint(s string) bool {
	if len(s) != 8 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

// elapsed formats the time since start for log lines, in milliseconds.
func elapsed(start time.Time) string {
	return fmt.Sprintf("%d ms", time.Since(start).Milliseconds())
}

// parseArchiveMarker reads "#cla:<situation>:<YYYY-MM-DD>" from the playlist comment.
func parseArchiveMarker(comment string) (id string, date time.Time, ok bool) {
	i := strings.LastIndex(comment, archivePrefix)
	if i < 0 {
		return "", time.Time{}, false
	}
	rest := markerValue(comment[i+len(archivePrefix):])
	j := strings.LastIndex(rest, ":")
	if j <= 0 {
		return "", time.Time{}, false
	}
	date, err := time.Parse(dateLayout, rest[j+1:])
	if err != nil {
		return "", time.Time{}, false
	}
	return rest[:j], date, true
}

func markerValue(rest string) string {
	if end := strings.IndexFunc(rest, func(r rune) bool { return r == ' ' || r == '\n' || r == '\t' }); end >= 0 {
		return rest[:end]
	}
	return rest
}

func ownerKey(situationID, owner string) string {
	return situationID + "|" + strings.ToLower(strings.TrimSpace(owner))
}

func countManaged(m map[string][]managedPlaylist) int {
	n := 0
	for _, l := range m {
		n += len(l)
	}
	return n
}

// ---------------------------------------------------------------------------
// Users
// ---------------------------------------------------------------------------

func (g *generator) loadAllowedUsers() {
	users, err := listUsers()
	if err != nil {
		logf(pdk.LogWarn, "could not read permitted users: %v", err)
		return
	}
	g.allowedUsers = map[string]string{}
	for _, u := range users {
		g.allowedUsers[strings.ToLower(u.UserName)] = u.UserName
	}
}

// resolveUser determines the playlist owner: the configured user, otherwise the first admin.
func (g *generator) resolveUser(user string) (string, error) {
	if user != "" {
		if g.allowedUsers == nil {
			return user, nil
		}
		if actual, ok := g.allowedUsers[strings.ToLower(user)]; ok {
			return actual, nil
		}
		return "", fmt.Errorf("user %q is not permitted for the plugin (plugin settings → user access)", user)
	}
	admins, err := listAdmins()
	if err != nil {
		return "", fmt.Errorf("no owner configured and admins could not be read: %w", err)
	}
	if len(admins) == 0 {
		return "", errors.New("no owner configured and no admin permitted for the plugin")
	}
	return admins[0].UserName, nil
}

func equalFold(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}
