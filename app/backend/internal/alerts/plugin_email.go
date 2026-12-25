package alerts

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/textproto"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

const (
	pluginEmailPeople   = 50
	pluginEmailPictures = 50
	pluginPictureMax    = 500 << 10
	pluginHTMLMax       = 500 << 10
	pluginTextMax       = 100 << 10
	pluginEmailTime     = 2 * time.Minute
)

// pluginEmail is one email to one person, written by a plugin.
type pluginEmail struct {
	SendID   string `json:"send_id"`
	To       string `json:"to"`
	FromName string `json:"from_name"`
	Subject  string `json:"subject"`
	Text     string `json:"text"`
	HTML     string `json:"html"`
	// Address is where the owner's HolyArrs opens from outside, for the link
	// that unsubscribes.
	Address  string          `json:"address"`
	Pictures []pluginPicture `json:"pictures"`
	// leave is that link for the one reader the email goes to.
	leave string
}

type pluginPicture struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Data []byte `json:"data"`
}

// emailResult is what the plugin hears about one email.
type emailResult struct {
	Result string `json:"result"`
	Why    string `json:"why,omitempty"`
}

var emailWord = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// check says what is wrong with e, in words for the plugin's maker.
func (e *pluginEmail) check() error {
	switch {
	case !emailWord.MatchString(e.SendID):
		return errors.New("send_id must be 1 to 64 letters, digits, dots, dashes or underscores")
	case strings.TrimSpace(e.Subject) == "" || utf8.RuneCountInString(e.Subject) > subjectMax || strings.Contains(e.Subject, "=?") || strings.ContainsFunc(e.Subject, unicode.IsControl):
		return errors.New("subject must be 1 to 200 characters on one line, without =?")
	case strings.TrimSpace(e.FromName) == "" || utf8.RuneCountInString(e.FromName) > 60 || strings.ContainsAny(e.FromName, "@<>") || strings.Contains(e.FromName, "=?") || strings.ContainsFunc(e.FromName, unicode.IsControl):
		return errors.New("from_name must be 1 to 60 characters on one line, without @, <, > or =?")
	case strings.TrimSpace(e.Text) == "" || len(e.Text) > pluginTextMax:
		return errors.New("text is needed, up to 100 KB")
	case len(e.HTML) > pluginHTMLMax:
		return errors.New("html may be up to 500 KB")
	case len(e.Pictures) > pluginEmailPictures || (len(e.Pictures) > 0 && e.HTML == ""):
		return errors.New("up to 50 pictures, and only with html")
	case e.Address != "" && !leaveAddress(e.Address):
		return errors.New("address must be the http or https address HolyArrs opens at, up to 200 characters, with nothing after a ? or #")
	case e.Address == "" && strings.Contains(e.Text+e.HTML, leaveSlot):
		return errors.New("{unsubscribe} needs address, where HolyArrs opens from outside")
	case strings.Count(e.Text+e.HTML, leaveSlot) > leaveSlots:
		return errors.New("{unsubscribe} up to 10 times in text and html together")
	}
	seen := map[string]bool{}
	for _, p := range e.Pictures {
		if !emailWord.MatchString(p.ID) || seen[p.ID] {
			return errors.New("each picture needs its own id of 1 to 64 letters, digits, dots, dashes or underscores")
		}
		seen[p.ID] = true
		if (p.Type != "image/png" && p.Type != "image/jpeg") || http.DetectContentType(p.Data) != p.Type || len(p.Data) > pluginPictureMax {
			return errors.New("each picture must be the image/png or image/jpeg it says it is, up to 500 KB")
		}
	}
	return nil
}

// readerKey keys the ids plugins get, so a plugin can't find an address by
// hashing guesses. It is made once and kept with the other secrets.
func (s *Sender) readerKey(ctx context.Context) ([]byte, error) {
	if s.Vault == nil {
		return nil, errors.New("no secrets vault")
	}
	s.keyMu.Lock()
	defer s.keyMu.Unlock()
	v, err := s.Vault.Setting(ctx, "alerts", "plugin_email_key")
	if err != nil {
		return nil, err
	}
	if v == "" {
		k := make([]byte, 32)
		_, _ = rand.Read(k)
		v = hex.EncodeToString(k)
		if err := s.Vault.SetSetting(ctx, "alerts", "plugin_email_key", v, domain.System); err != nil {
			return nil, err
		}
	}
	return hex.DecodeString(v)
}

// sendPluginEmail sends e to one reader, unless it went to them already or
// may have. The caller sends one at a time. A plugin that hangs up doesn't
// stop it half way.
func (s *Sender) sendPluginEmail(ctx context.Context, plugin string, to reader, e pluginEmail) (emailResult, error) {
	ctx = context.WithoutCancel(ctx)
	link, err := s.leaveLink(ctx, e.Address, to.row)
	if err != nil {
		return emailResult{}, err
	}
	if state, err := claimEmail(ctx, s.Store, plugin, e.SendID, to.id, time.Now()); err != nil || state != "" {
		return emailResult{Result: state}, err
	}
	res := s.pluginEmailOnce(ctx, plugin, to, e.withLeave(link))
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		return putEmailState(tx, plugin, e.SendID, to.id, res.Result, time.Now())
	})
	if err != nil {
		// The row stays as being sent, so it isn't sent again.
		log.Printf("alerts: record a plugin's email: %v", err)
	}
	return res, nil
}

// pluginEmailOnce makes one try and records it on the Alert. While the mail
// server rests there is no try, and what went wrong before stays there.
func (s *Sender) pluginEmailOnce(ctx context.Context, plugin string, to reader, e pluginEmail) emailResult {
	op, err := outbound.Begin(ctx, alertTarget(to.alert))
	if err != nil {
		return emailResult{Result: mailAgain}
	}
	ctx, cancel := op.AttemptContext(ctx, pluginEmailTime)
	defer cancel()
	step, err := s.deliver(ctx, to.alert, []string{to.addr}, pluginEmailTime, func() string {
		return formattedMail(plugin, to.alert.SMTPFrom, to.addr, e, time.Now(), newMessageID())
	})
	res := emailAnswer(step, err)
	switch {
	case res.Result == mailSent:
		op.Finish(outbound.Success)
		err = nil
	case res.Why == "sign_in" || res.Why == "security":
		// No reader gets past that. With a rest after a few, a plugin doesn't
		// sign in wrongly once for each of them, which can lock the account.
		op.Finish(outbound.TransientFailure)
	case res.Result == mailRefused:
		op.Finish(outbound.TerminalFailure)
	default:
		op.Finish(againOutcome(step, err))
	}
	if err != nil {
		// Without its detail: a mail server's answer often names the address.
		err = fail(err.Error(), nil)
	}
	s.record(ctx, to.alert, Message{Moment: MomentPluginEmail}, err)
	return res
}

// againOutcome is what a mail to try again, or one with no answer, says about
// the mail server, which rests for every mail of the Alert after a few
// failures. "Later" for one address or one mail means that it works; 421 is
// the server itself closing.
func againOutcome(step mailStep, err error) outbound.Outcome {
	var said *textproto.Error
	if step >= stepTo && errors.As(err, &said) && said.Code != 421 {
		return outbound.TerminalFailure
	}
	return outbound.TransientFailure
}

// emailAnswer turns how far a mail got into the plugin's answer.
func emailAnswer(step mailStep, err error) emailResult {
	if err == nil || step == stepTaken {
		return emailResult{Result: mailSent}
	}
	if errors.Is(err, outbound.ErrMetadataRefused) || errors.Is(err, outbound.ErrAddressRefused) {
		return emailResult{Result: mailRefused, Why: "local_network"}
	}
	var said *textproto.Error
	var lost net.Error
	var badCert *tls.CertificateVerificationError
	answered := errors.As(err, &said)
	switch {
	case errors.As(err, &badCert):
		return emailResult{Result: mailRefused, Why: "security"}
	case step == stepHanded && !answered:
		return emailResult{Result: mailUnclear}
	case retryable(err), answered && said.Code/100 == 4,
		!answered && (errors.As(err, &lost) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed)):
		return emailResult{Result: mailAgain}
	}
	why := map[mailStep]string{stepConnect: "sign_in", stepSecure: "security", stepSignIn: "sign_in", stepFrom: "from", stepTo: "address"}[step]
	if why == "" {
		why = "message"
	}
	return emailResult{Result: mailRefused, Why: why}
}

// formattedMail writes e as a mail: the text, the HTML beside it, and the
// pictures the HTML shows as cid:<id>.
func formattedMail(plugin, from, to string, e pluginEmail, at time.Time, id string) string {
	var b bytes.Buffer
	name := (&mail.Address{Name: e.FromName, Address: from}).String()
	fmt.Fprintf(&b, "From: %s\r\n", strings.ReplaceAll(name, "?= =?", "?=\r\n =?"))
	fmt.Fprintf(&b, "To: %s\r\n", to)
	fmt.Fprintf(&b, "Subject: %s\r\n", subjectHeader(e.Subject))
	fmt.Fprintf(&b, "Date: %s\r\n", at.UTC().Format(time.RFC1123Z))
	fmt.Fprintf(&b, "Message-ID: <%s@holyarrs>\r\n", id)
	mailto := "<mailto:" + url.PathEscape(from) + "?subject=Unsubscribe>"
	if strings.HasPrefix(strings.ToLower(e.leave), "https://") {
		// Mail apps show a button of their own with these two (RFC 8058).
		fmt.Fprintf(&b, "List-Unsubscribe: <%s>,\r\n %s\r\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n", e.leave, mailto)
	} else {
		fmt.Fprintf(&b, "List-Unsubscribe: %s\r\n", mailto)
	}
	fmt.Fprintf(&b, "X-HolyArrs-Plugin: %s\r\n", plugin)
	b.WriteString("MIME-Version: 1.0\r\n")
	if e.HTML == "" {
		b.WriteString("Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
		quoted(&b, e.Text)
		return b.String()
	}
	all := multipart.NewWriter(&b)
	fmt.Fprintf(&b, "Content-Type: multipart/related; type=\"multipart/alternative\"; boundary=%s\r\n\r\n", all.Boundary())
	var words bytes.Buffer
	alt := multipart.NewWriter(&words)
	for _, x := range [][2]string{{"text/plain", e.Text}, {"text/html", e.HTML}} {
		w, _ := alt.CreatePart(textproto.MIMEHeader{"Content-Type": {x[0] + "; charset=utf-8"}, "Content-Transfer-Encoding": {"quoted-printable"}})
		quoted(w, x[1])
	}
	_ = alt.Close()
	w, _ := all.CreatePart(textproto.MIMEHeader{"Content-Type": {"multipart/alternative; boundary=" + alt.Boundary()}})
	_, _ = words.WriteTo(w)
	for _, p := range e.Pictures {
		file := p.ID + "." + strings.TrimPrefix(p.Type, "image/")
		w, _ := all.CreatePart(textproto.MIMEHeader{"Content-Type": {p.Type}, "Content-Transfer-Encoding": {"base64"},
			"Content-Id": {"<" + p.ID + ">"}, "Content-Disposition": {`inline; filename="` + file + `"`}})
		for s := base64.StdEncoding.EncodeToString(p.Data); s != ""; {
			n := min(76, len(s))
			_, _ = io.WriteString(w, s[:n]+"\r\n")
			s = s[n:]
		}
	}
	_ = all.Close()
	return b.String()
}

// quoted writes s as quoted-printable: mail lines may be 998 bytes at most,
// and HTML often has longer ones.
func quoted(w io.Writer, s string) {
	q := quotedprintable.NewWriter(w)
	_, _ = io.WriteString(q, strings.ReplaceAll(s, "\r\n", "\n"))
	_ = q.Close()
}

func (s *Sender) emailsLeft(ctx context.Context, plugin string) (int, error) {
	n, err := emailsToday(ctx, s.Store.Read(), plugin, time.Now())
	return max(0, pluginEmailsPerDay-n), err
}
