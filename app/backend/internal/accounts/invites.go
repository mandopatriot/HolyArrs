package accounts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Invites.
const (
	InviteDays    = 7    // default life of an invite link
	maxInviteDays = 30   // longest an invite with an end may last
	maxInviteUses = 1000 // most people a counted invite may take
	invitePath    = "/invite/"
)

// noEnd is the expires_at of a link that never runs out. It is a real time
// far away, so every "not ended yet" check reads the link as open.
var noEnd = database.FormatTime(time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC))

var errInviteGone = errors.New("invite gone")

var errNameTaken = errors.New("name taken")

// InviteView is an invite without its link.
type InviteView struct {
	ID        string           `json:"id"`
	Role      string           `json:"role"`
	Perms     []webserver.Perm `json:"perms"`
	Note      string           `json:"note"`
	CreatedBy string           `json:"created_by"`
	CreatedAt string           `json:"created_at"`
	ExpiresAt string           `json:"expires_at"`
	UsedAt    *string          `json:"used_at,omitempty"`
	UsedBy    *string          `json:"used_by,omitempty"`
	// MaxRating is the age-rating limit the new person gets ("" for none).
	MaxRating     string `json:"max_rating"`
	RatingCountry string `json:"rating_country"`
	// HiddenParts are the Library parts the new people never see (#1346).
	HiddenParts []string `json:"hidden_parts"`
	// MaxUses is how many people may join through the link (0 for no limit),
	// Uses how many have, and Joined their names, oldest first.
	MaxUses int      `json:"max_uses"`
	Uses    int      `json:"uses"`
	Joined  []string `json:"joined"`
	// NeverExpires says the link has no end date; ExpiresAt is then far away.
	NeverExpires bool `json:"never_expires"`
	// MediaServer is the Jellyfin or Emby server the link makes an account
	// on (0 for none); MediaServerName names it while it is connected.
	MediaServer     int64  `json:"media_server"`
	MediaServerName string `json:"media_server_name,omitempty"`
	// MediaAccounts counts the accounts and Plex shares the link made that
	// are still on.
	MediaAccounts int `json:"media_accounts"`
}

func (a *Auth) listInvites(w http.ResponseWriter, r *http.Request) {
	out, err := listInviteViews(r.Context(), a.s.Read())
	if err != nil {
		serverError(w, "invites", err)
		return
	}
	for i := range out {
		out[i].CreatedBy = webserver.NameFor(r.Context(), out[i].CreatedBy)
		if out[i].UsedBy != nil {
			n := webserver.NameFor(r.Context(), *out[i].UsedBy)
			out[i].UsedBy = &n
		}
		for j := range out[i].Joined {
			out[i].Joined[j] = webserver.NameFor(r.Context(), out[i].Joined[j])
		}
	}
	made, err := madeAccountCounts(r.Context(), a.s.Read())
	if err != nil {
		serverError(w, "invites", err)
		return
	}
	var names map[int64]string
	for i := range out {
		out[i].MediaAccounts = made[out[i].ID]
		if out[i].MediaServer != 0 {
			if names == nil {
				names = a.mediaServerNames(r.Context())
			}
			out[i].MediaServerName = names[out[i].MediaServer]
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"invites": out})
}

func (a *Auth) makeInvite(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	by, _ := webserver.From(r.Context())
	var body struct {
		Role  string    `json:"role"`
		Perms *[]string `json:"perms"`
		Note  string    `json:"note"`
		// Days is how long the link lasts: left out for the default, 1 to 30,
		// or 0 for a link with no end date.
		Days          *int   `json:"days"`
		MaxRating     string `json:"max_rating"`
		RatingCountry string `json:"rating_country"`
		// MaxUses is how many people the link takes: left out or 1 for one
		// person, 0 for no limit.
		MaxUses *int `json:"max_uses"`
		// MediaServer makes each person's Jellyfin or Emby account on that
		// server, seeing MediaLibraries (left out: every library).
		MediaServer    int64     `json:"media_server"`
		MediaLibraries *[]string `json:"media_libraries"`
		// MediaCopyFrom is an account on MediaServer whose settings each new
		// account starts with, in place of MediaLibraries.
		MediaCopyFrom string `json:"media_copy_from"`
		// HiddenParts are the Library parts (movies, shows, music) the new
		// people never see (#1346).
		HiddenParts []string `json:"hidden_parts"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, `send {"role": "member", "perms": [...], "note": "...", "days": 7}`)
		return
	}
	if body.Role == "" {
		body.Role = webserver.RoleMember
	}
	if body.Role != webserver.RoleAdmin && body.Role != webserver.RoleMember {
		fail(w, http.StatusBadRequest, "role must be admin or member")
		return
	}
	perms := webserver.DefaultPerms(body.Role)
	if body.Perms == nil && body.Role == webserver.RoleMember {
		// Left out: what new people start with, as far as the inviter holds
		// it. A Kid link asks only. Perms the inviter picks always win.
		perms = slices.DeleteFunc(a.newPeoplePerms(r.Context()), func(p webserver.Perm) bool { return !by.Has(p) })
		if metadata.NormRating(body.MaxRating) != "" {
			perms = []webserver.Perm{webserver.PermAsk}
		}
	}
	if body.Perms != nil {
		var err error
		if perms, err = readPerms(*body.Perms); err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	maxRating, country, err := kidLimit(body.Role, body.MaxRating, body.RatingCountry, perms, a.skipBlocksKids(r.Context()))
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.Role == webserver.RoleAdmin && !mayMakeAdmin(w, by) {
		return
	}
	if err := mayGrant(by, body.Role, perms); err != nil {
		fail(w, http.StatusForbidden, err.Error())
		return
	}
	days := InviteDays
	if body.Days != nil {
		days = *body.Days
	}
	never := days == 0
	if days < 0 || days > maxInviteDays {
		fail(w, http.StatusBadRequest, fmt.Sprintf("an invite lasts 1 to %d days", maxInviteDays))
		return
	}
	maxUses := 1
	if body.MaxUses != nil {
		maxUses = *body.MaxUses
	}
	if maxUses < 0 || maxUses > maxInviteUses {
		fail(w, http.StatusBadRequest, fmt.Sprintf("an invite takes 1 to %d people, or 0 for no limit", maxInviteUses))
		return
	}
	// A standing link is easier to pass on than a one-time one, so it never
	// hands out the admin role.
	if body.Role == webserver.RoleAdmin && (maxUses != 1 || never) {
		fail(w, http.StatusBadRequest, "an admin invite works once and has an end date")
		return
	}
	// A link that never ends or takes anyone who has it can spread far beyond
	// the people it was meant for, so only the owner makes one.
	if (maxUses == 0 || never) && by.Role != webserver.RoleOwner {
		fail(w, http.StatusForbidden, "only the owner can make a link with no end date or no limit")
		return
	}
	var mediaLibs any
	if body.MediaServer == 0 {
		body.MediaCopyFrom = ""
	}
	if body.MediaServer != 0 {
		var code int
		if mediaLibs, code, err = a.readInviteMedia(r.Context(), by.Role == webserver.RoleOwner, body.MediaServer, body.MediaLibraries, body.MediaCopyFrom); err != nil {
			if code == http.StatusInternalServerError {
				serverError(w, "invite", err)
			} else {
				fail(w, code, err.Error())
			}
			return
		}
	}
	body.Note = truncate(strings.TrimSpace(body.Note), 100)
	tok := token(32)
	now := a.now()
	expires := database.FormatTime(now.Add(time.Duration(days) * 24 * time.Hour))
	if never {
		expires = noEnd
	}
	hidden, _ := json.Marshal(metadata.CleanHidden(body.HiddenParts))
	err = a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
		if err := insertInvite(r.Context(), tx, sum(tok), database.FormatTime(now), by.UserID, body.Role, permsJSON(perms), body.Note, expires, maxRating, country, maxUses, body.MediaServer, mediaLibs, body.MediaCopyFrom); err != nil {
			return err
		}
		return setInviteHidden(r.Context(), tx, string(hidden), sum(tok))
	})
	if err != nil {
		serverError(w, "invite", err)
		return
	}
	log.Printf("auth: user %d made a %s invite", by.UserID, body.Role)
	a.accountEvent(r, by.UserID, "invite_made", byName(r)+" made an invite for a new "+body.Role,
		map[string]any{"role": body.Role, "days": days, "max_uses": maxUses, "media_server": body.MediaServer})
	note := "This link is shown only now and works once."
	if maxUses != 1 {
		note = "This link is shown only now."
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": sum(tok), "path": invitePath + tok, "role": body.Role, "perms": perms,
		"expires_at": expires, "never_expires": never, "max_uses": maxUses, "note": note,
		"max_rating": maxRating, "rating_country": country, "media_server": body.MediaServer})
}

func (a *Auth) deleteInvite(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	by, _ := webserver.From(r.Context())
	// ?media=off also turns off the accounts the link made.
	off := r.URL.Query().Get("media") == "off"
	if off && !ownerOnly(w, r) {
		return
	}
	hash := r.PathValue("id")
	// An open link people joined through stays listed once ended. Any other
	// is removed, so its accounts are turned off first.
	stays, turnedOff := false, 0
	if off {
		var err error
		if stays, err = inviteStays(r.Context(), a.s.Read(), hash, database.FormatTime(a.now())); err != nil {
			serverError(w, "invite", err)
			return
		}
		if !stays {
			var ok bool
			if turnedOff, ok = a.turnOffBeforeRemoving(w, r, 0, hash); !ok {
				return
			}
		}
	}
	var n int64
	err := a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
		// Admins may take back only their own invites.
		var err error
		n, err = deleteInvite(r.Context(), tx, r.PathValue("id"), database.FormatTime(a.now()), by.Role == webserver.RoleOwner, by.UserID)
		return err
	})
	if err != nil {
		serverError(w, "invite", err)
		return
	}
	if n == 0 && turnedOff == 0 {
		fail(w, http.StatusNotFound, "no such open invite")
		return
	}
	if off {
		// A link that stays is ended first, so nobody joins while its accounts
		// go off; what fails can be tried again from its row.
		failed := []string{}
		if stays {
			if turnedOff, failed, err = a.turnOffMade(r.Context(), 0, hash); err != nil {
				serverError(w, "invite accounts", err)
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"media_off": turnedOff, "media_failed": failed})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// inviteGate applies the sign-in back-off to invite tokens, so links cannot
// be guessed. It returns false after writing 429.
func (a *Auth) inviteGate(w http.ResponseWriter, r *http.Request) (string, bool) {
	key := a.clientKey(r)
	a.mu.Lock()
	wait := a.waitFor(key, freeTries)
	a.mu.Unlock()
	if wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		fail(w, http.StatusTooManyRequests, "too many tries; wait a little and try again")
		return key, false
	}
	return key, true
}

// Guess is the same limit for the links of other parts that work without a
// sign-in. ok is false after it answered 429; wrong counts a wrong try.
func (a *Auth) Guess(w http.ResponseWriter, r *http.Request) (wrong func(), ok bool) {
	key, ok := a.inviteGate(w, r)
	return func() {
		a.mu.Lock()
		a.noteFail(key)
		a.mu.Unlock()
	}, ok
}

func (a *Auth) openInvite(ctx context.Context, q database.Querier, tok string) (role, perms, note, maxRating, country string, ok bool) {
	// The person who made the invite must still be an active owner or admin.
	role, perms, note, expires, maxRating, country, err := openInviteRow(ctx, q, sum(tok))
	if err != nil || !a.now().Before(parseTime(expires)) {
		return "", "", "", "", "", false
	}
	return role, perms, note, maxRating, countryOr(country), true
}

func (a *Auth) lookInvite(w http.ResponseWriter, r *http.Request) {
	key, ok := a.inviteGate(w, r)
	if !ok {
		return
	}
	role, _, note, maxRating, country, ok := a.openInvite(r.Context(), a.s.Read(), r.PathValue("token"))
	if !ok {
		a.mu.Lock()
		a.noteFail(key)
		a.mu.Unlock()
		fail(w, http.StatusNotFound, "this invite link is used up, ended or wrong; ask for a new one")
		return
	}
	out := map[string]any{"role": role, "note": note, "max_rating": maxRating, "rating_country": country}
	// The join page says which account a password join also makes, and where
	// to watch afterwards.
	if m, _, _, found, err := a.inviteMedia(r.Context(), r.PathValue("token")); found && err == nil {
		out["media"] = map[string]string{"kind": m.Kind, "name": m.Name, "web_url": m.WebURL}
	}
	writeJSON(w, http.StatusOK, out)
}

// inviteUser reads an open invite inside a write and returns the new user it
// makes (no name or password yet), or errInviteGone.
func (a *Auth) inviteUser(tx *sql.Tx, tok string) (domain.User, error) {
	role, perms, expires, maxRating, country, byRole, byPerms, err := inviteMakerRow(context.Background(), tx, sum(tok))
	if err != nil || !a.now().Before(parseTime(expires)) {
		return domain.User{}, errInviteGone
	}
	// The link gives only what its maker still holds today.
	perms = permsJSON(slices.DeleteFunc(parsePerms(perms), func(p webserver.Perm) bool {
		return !(webserver.Caller{Role: byRole, Perms: parsePerms(byPerms)}).Has(p)
	}))
	return domain.User{Role: role, State: "active", Perms: perms, MaxRating: maxRating, RatingCountry: countryOr(country)}, nil
}

// useInvite marks an invite used by the new user id, inside the same write.
func (a *Auth) useInvite(tx *sql.Tx, tok string, id int64) error {
	n, err := markInviteUsed(context.Background(), tx, database.FormatTime(a.now()), id, sum(tok))
	if err != nil {
		return err
	}
	if n != 1 {
		return errInviteGone
	}
	// The new person gets the link's Library access (#1346).
	return copyInviteHidden(context.Background(), tx, sum(tok), id)
}

func (a *Auth) acceptInvite(w http.ResponseWriter, r *http.Request) {
	key, ok := a.inviteGate(w, r)
	if !ok {
		return
	}
	c, ok := readCreds(w, r)
	if !ok {
		return
	}
	if msg := typedNameProblem(c.Name); msg != "" {
		fail(w, http.StatusBadRequest, msg)
		return
	}
	if msg := passwordProblem(c.Password, MinPasswordLength(r.Context(), a.s.Read())); msg != "" {
		fail(w, http.StatusBadRequest, msg)
		return
	}
	tok := r.PathValue("token")
	if _, _, _, _, _, ok := a.openInvite(r.Context(), a.s.Read(), tok); !ok {
		a.mu.Lock()
		a.noteFail(key)
		a.mu.Unlock()
		fail(w, http.StatusNotFound, "this invite link is used up, ended or wrong; ask for a new one")
		return
	}
	if !a.inviteJoins.allow(w, sum(tok), a.now()) {
		return
	}
	h, err := hashPassword(c.Password, a.hash)
	if err != nil {
		serverError(w, "invite", err)
		return
	}
	// An invite that makes a media server account makes it first, with the
	// same name and password, once the name is known to be free here too.
	media, libs, copyFrom, makes, err := a.inviteMedia(r.Context(), tok)
	switch {
	case errors.Is(err, errMediaGone):
		fail(w, http.StatusServiceUnavailable, "the media server this invite makes an account on is not connected any more; ask whoever sent the link")
		return
	case err != nil:
		serverError(w, "invite", err)
		return
	}
	// A Plex server's libraries are shared with a Plex account, so such a
	// link is joined with Plex, not with a new password.
	if makes && media.Kind == ProviderPlex {
		fail(w, http.StatusBadRequest, "join this invite with your Plex account")
		return
	}
	extID := ""
	if makes {
		if n, err := countUsersNamed(r.Context(), a.s.Read(), c.Name); err != nil {
			serverError(w, "invite", err)
			return
		} else if n > 0 {
			fail(w, http.StatusConflict, "that name is taken; pick another")
			return
		}
		if extID, ok = a.makeMediaAccount(r.Context(), w, media, c.Name, c.Password, libs, copyFrom); !ok {
			return
		}
	}
	var id int64
	err = a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
		u, err := a.inviteUser(tx, tok)
		if err != nil {
			return err
		}
		n, err := countUsersNamed(r.Context(), tx, c.Name)
		if err != nil {
			return err
		}
		if n > 0 {
			return errNameTaken
		}
		u.Name, u.PasswordHash = c.Name, h
		if id, err = insertUserTx(tx, &u, domain.System); err != nil {
			return err
		}
		if makes {
			if err := a.linkMediaTx(r.Context(), tx, id, media, extID, c.Name); err != nil {
				return err
			}
			if err := insertMadeAccount(r.Context(), tx, id, media.ID, extID, sum(tok)); err != nil {
				return err
			}
		}
		return a.useInvite(tx, tok, id)
	})
	if err != nil && makes {
		a.unmakeMediaAccount(r.Context(), media, extID)
	}
	if err == nil && makes && a.media.Linked != nil {
		a.media.Linked()
	}
	switch {
	case errors.Is(err, errInviteGone):
		fail(w, http.StatusNotFound, "this invite link is used up, ended or wrong; ask for a new one")
		return
	case errors.Is(err, errNameTaken):
		fail(w, http.StatusConflict, "that name is taken; pick another")
		return
	case err != nil:
		serverError(w, "invite", err)
		return
	}
	log.Printf("auth: invite used by new user %q (%d) from %s", c.Name, id, r.RemoteAddr)
	a.startSession(w, r, id, c.Name, http.StatusCreated)
}
