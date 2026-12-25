package alerts

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// ReaderPerson is somebody with an account, as far as the readers of what
// plugins send need them.
type ReaderPerson struct {
	ID          int64
	Name, Email string // Email is their own from My account, "" for none
	AgeLimit    bool
}

// Reader is one line of the owner's list of who gets emails from plugins.
type Reader struct {
	ID       int64      `json:"id"` // 0 for a person who was never turned on
	UserID   int64      `json:"user_id"`
	Name     string     `json:"name"`
	Address  string     `json:"address"`
	On       bool       `json:"on"`
	LeftAt   *time.Time `json:"left_at"` // they switched it off themselves
	AgeLimit bool       `json:"age_limit"`
}

var (
	errReaderAddress = errors.New("that email address does not look right")
	errReaderTaken   = errors.New("that address is in the list already")
	errReaderNoEmail = errors.New("this person has no email address yet; they add it in My account")
	errReaderGone    = errors.New("no such reader; load the list again")
)

// readerList is everybody who has an account or whose address the owner
// added: people first, by name.
func (s *Sender) readerList(ctx context.Context) ([]Reader, error) {
	people := []ReaderPerson{}
	if s.People != nil {
		var err error
		if people, err = s.People(ctx); err != nil {
			return nil, err
		}
	}
	rows, err := readerRows(ctx, s.Store.Read())
	if err != nil {
		return nil, err
	}
	out := []Reader{}
	for _, p := range people {
		x := Reader{UserID: p.ID, Name: p.Name, Address: strings.TrimSpace(p.Email), AgeLimit: p.AgeLimit}
		if i := slices.IndexFunc(rows, func(r readerRow) bool { return r.userID == p.ID }); i >= 0 {
			x.ID, x.On, x.LeftAt = rows[i].id, rows[i].on, rows[i].leftAt
		}
		out = append(out, x)
	}
	for _, r := range rows {
		if r.userID == 0 {
			out = append(out, Reader{ID: r.id, Address: r.address, On: r.on, LeftAt: r.leftAt})
		}
	}
	return out, nil
}

// reader is one person a plugin may write to. The plugin only sees the id.
type reader struct {
	id, addr string
	row      int64
	alert    domain.Alert
}

// readers lists who is turned on, each address once, and says whether an
// email Alert sends for plugins at all. Of several, the first one does.
func (s *Sender) readers(ctx context.Context, plugin string) (out []reader, ready bool, err error) {
	as, err := listEnabled(ctx, s.Store.Read())
	if err != nil {
		return nil, false, err
	}
	i := slices.IndexFunc(as, func(a domain.Alert) bool {
		return a.Kind == "email" && slices.Contains(a.Moments, MomentPluginEmail)
	})
	if i < 0 {
		return nil, false, nil
	}
	list, err := s.readerList(ctx)
	if err != nil {
		return nil, false, err
	}
	key, err := s.readerKey(ctx)
	if err != nil {
		return nil, false, err
	}
	seen := map[string]bool{}
	for _, x := range list {
		low := strings.ToLower(x.Address)
		if !x.On || seen[low] || !CheckAddress(x.Address) {
			continue
		}
		seen[low] = true
		h := hmac.New(sha256.New, key)
		h.Write([]byte(plugin + "\x00" + strconv.FormatInt(x.ID, 10)))
		out = append(out, reader{id: hex.EncodeToString(h.Sum(nil))[:16], addr: x.Address, row: x.ID, alert: as[i]})
	}
	return out, true, nil
}

// readerChange is what the owner does to one reader: a person (UserID), an
// address in the list (ID), or a new one (Address).
type readerChange struct {
	UserID  int64   `json:"user_id"`
	ID      int64   `json:"id"`
	Address *string `json:"address"`
	On      bool    `json:"on"`
}

func (s *Sender) changeReader(ctx context.Context, c readerChange) error {
	list, err := s.readerList(ctx)
	if err != nil {
		return err
	}
	address := ""
	switch {
	case c.UserID != 0:
		i := slices.IndexFunc(list, func(x Reader) bool { return x.UserID == c.UserID })
		if i < 0 {
			return errReaderGone
		}
		if c.On && list[i].Address == "" {
			return errReaderNoEmail
		}
	case c.Address != nil:
		address = strings.TrimSpace(*c.Address)
		if !CheckAddress(address) {
			return errReaderAddress
		}
		if slices.ContainsFunc(list, func(x Reader) bool { return strings.EqualFold(x.Address, address) }) {
			return errReaderTaken
		}
	}
	return s.Store.Write(ctx, func(tx *sql.Tx) error {
		switch {
		case c.UserID != 0:
			return setPersonReader(tx, c.UserID, c.On)
		case c.Address != nil:
			return addReader(tx, address)
		}
		found, err := setReader(tx, c.ID, c.On)
		if err == nil && !found {
			err = errReaderGone
		}
		return err
	})
}
