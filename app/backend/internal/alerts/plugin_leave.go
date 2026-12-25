package alerts

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"html"
	"log"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// leaveSlot is where a plugin wants the link that unsubscribes the reader.
const leaveSlot = "{unsubscribe}"

// leaveSlots is how often one email may ask for it: a link is much longer
// than the slot, and the email's size is checked before.
const leaveSlots = 10

const leavePath = "/api/v1/plugin-emails/leave/"

// leaveAddress says whether HolyArrs can put its links after s.
func leaveAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && len(s) <= 200 &&
		!strings.ContainsAny(s, "?#\"'<>\\` ") && strings.IndexFunc(s, func(c rune) bool { return c <= ' ' || c > '~' }) < 0
}

// leaveLink is one reader's own link, "" without an address. Nothing is stored
// for it: the row is signed with a key only this server has.
func (s *Sender) leaveLink(ctx context.Context, address string, row int64) (string, error) {
	if address == "" {
		return "", nil
	}
	sig, err := s.leaveSig(ctx, row)
	if err == nil && sig == "" {
		err = errReaderGone
	}
	if err != nil {
		return "", err
	}
	return strings.TrimRight(address, "/") + leavePath + strconv.FormatInt(row, 10) + "." + sig, nil
}

// leaveSig signs a row together with who it stands for, since a restored
// backup can give a row's id to somebody else. It is "" for a row that is gone.
func (s *Sender) leaveSig(ctx context.Context, row int64) (string, error) {
	userID, address, err := readerWho(ctx, s.Store.Read(), row)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	key, err := s.readerKey(ctx)
	if err != nil {
		return "", err
	}
	// The NUL keeps it apart from the ids plugins get, made with the same key:
	// a plugin's id has none.
	h := hmac.New(sha256.New, key)
	h.Write([]byte("\x00leave\x00" + strconv.FormatInt(row, 10) + "\x00" + strconv.FormatInt(userID, 10) + "\x00" + address))
	return hex.EncodeToString(h.Sum(nil))[:32], nil
}

// leaveRow reads which reader a link is for.
func (s *Sender) leaveRow(ctx context.Context, link string) (row int64, ok bool, err error) {
	id, sig, _ := strings.Cut(link, ".")
	row, bad := strconv.ParseInt(id, 10, 64)
	if bad != nil || row <= 0 || strconv.FormatInt(row, 10) != id {
		return 0, false, nil
	}
	want, err := s.leaveSig(ctx, row)
	return row, err == nil && want != "" && hmac.Equal([]byte(sig), []byte(want)), err
}

// withLeave puts the reader's link where the plugin asked for it.
func (e pluginEmail) withLeave(link string) pluginEmail {
	e.leave = link
	e.Text = strings.ReplaceAll(e.Text, leaveSlot, link)
	e.HTML = strings.ReplaceAll(e.HTML, leaveSlot, html.EscapeString(link))
	return e
}

// leave switches a reader off. A reader who is off or gone already stays so.
// It counts for their own line only: a person can type any email in My
// account, so another line with the same one may be somebody else's.
func (s *Sender) leave(ctx context.Context, row int64) error {
	list, err := s.readerList(ctx)
	if err != nil {
		return err
	}
	left := false
	err = s.Store.Write(ctx, func(tx *sql.Tx) (err error) {
		left, err = leaveReader(tx, row, time.Now())
		return err
	})
	// Somebody whose account is off is in no list and gets no emails, so the
	// owner has nothing to hear.
	if i := slices.IndexFunc(list, func(x Reader) bool { return x.ID == row }); err == nil && left && i >= 0 {
		s.TellLeft(ctx, list[i].UserID, list[i].Name, domain.System)
	}
	return err
}

// TellLeft tells the owner that somebody left the emails from plugins, in
// History and through every Alert with plugin messages ticked. name is "" for
// an address without an account: the list in the settings says which. A person
// can switch it on and off as they like, so the Alerts speak at most once an
// hour for each.
func (s *Sender) TellLeft(ctx context.Context, userID int64, name string, by domain.Actor) {
	ctx = context.WithoutCancel(ctx)
	key := "left_emails"
	if name == "" {
		key = "left_other"
	}
	data := map[string]any{"action": "plugin_emails_left"}
	if userID != 0 {
		data["user_id"] = userID
	}
	if err := s.Store.AddEvent(ctx, &domain.Event{Kind: "account_changed", Actor: by, Summary: say("en", key, "name", name), Data: data}); err != nil {
		log.Printf("alerts: record who left the plugins' emails: %v", err)
	}
	if userID != 0 && !s.mayTellLeft(userID, time.Now()) {
		return
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		jobs.Guard("alerts", func() {
			ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
			defer cancel()
			lang := s.lang(ctx)
			if err := s.Send(ctx, Message{lang: lang, Moment: MomentPlugin, Subject: say(lang, key, "name", name), Text: say(lang, "left_where")}); err != nil {
				log.Printf("alerts: tell who left the plugins' emails: %s", redact(err.Error()))
			}
		})
	}()
}

// mayTellLeft says whether an hour has passed since the Alerts last told that
// this person left, and counts now as told if so.
func (s *Sender) mayTellLeft(userID int64, now time.Time) bool {
	s.toldMu.Lock()
	defer s.toldMu.Unlock()
	if at, ok := s.toldLeft[userID]; ok && now.Sub(at) < time.Hour {
		return false
	}
	if s.toldLeft == nil {
		s.toldLeft = map[int64]time.Time{}
	}
	s.toldLeft[userID] = now
	return true
}
