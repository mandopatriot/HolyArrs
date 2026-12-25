package alerts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

var leaveHref = regexp.MustCompile(`https?://[^ "<>]*/plugin-emails/leave/[0-9]+\.[0-9a-f]{32}`)

// mailLink sends one email to id and gives the link in its text and headers.
func (r *mailRig) mailLink(got func() []mailGot, sendID, id, address string) (link string, head mail.Header) {
	r.t.Helper()
	r.snd.wg.Wait() // the owner's Alert about somebody who left is a mail too
	b, _ := json.Marshal(map[string]any{"send_id": sendID, "to": id, "from_name": "News", "subject": "New", "address": address, "text": "Leave: {unsubscribe}"})
	if code, out := r.plugin("POST", string(b)); code != 200 || out != `{"result":"sent"}` {
		r.t.Fatalf("send: %d %s", code, out)
	}
	g := got()
	m, err := mail.ReadMessage(strings.NewReader(g[len(g)-1].data))
	if err != nil {
		r.t.Fatal(err)
	}
	raw, _ := io.ReadAll(m.Body)
	return leaveHref.FindString(strings.ReplaceAll(strings.ReplaceAll(string(raw), "=\r\n", ""), "=\n", "")), m.Header
}

// visit opens a link without a sign-in.
func (r *mailRig) visit(method, link string) (int, string, http.Header) {
	w := httptest.NewRecorder()
	r.m.ServeHTTP(w, httptest.NewRequest(method, link[strings.Index(link, "/api/"):], strings.NewReader("List-Unsubscribe=One-Click")))
	return w.Code, w.Body.String(), w.Header()
}

func (r *mailRig) leftEvents() []string {
	r.t.Helper()
	evs, err := r.s.EventsAfter(context.Background(), 0, []string{"account_changed"}, 100)
	if err != nil {
		r.t.Fatal(err)
	}
	var out []string
	for _, e := range evs {
		out = append(out, e.Summary)
	}
	return out
}

// Opening the link changes nothing; the button, or a mail app's own, leaves.
//
// route: GET /api/v1/plugin-emails/leave/{link}
// route: POST /api/v1/plugin-emails/leave/{link}
func TestLeaveByLink(t *testing.T) {
	r := newMailRig(t)
	port, got := fakeSMTP(t)
	r.alert("News", port, "cy@example.test, dee@example.test", MomentPluginEmail)
	r.alert("Owner", port, "owner@example.test", MomentPlugin)
	ana, bo := r.person("Ana", "ana@example.test", false), r.person("Bo", "bo@example.test", false)
	for _, id := range []int64{ana, bo} {
		body, _ := json.Marshal(map[string]any{"user_id": id, "on": true})
		if code, out := r.owner("PUT", "", string(body)); code != 200 {
			t.Fatalf("%d %s", code, out)
		}
	}
	link, head := r.mailLink(got, "w1", r.ids()[0], "https://arrs.example.test/base/")
	if !strings.HasPrefix(link, "https://arrs.example.test/base/api/v1/plugin-emails/leave/") {
		t.Fatalf("link %q", link)
	}
	if u := head.Get("List-Unsubscribe"); u != "<"+link+">, <mailto:news@example.test?subject=Unsubscribe>" || head.Get("List-Unsubscribe-Post") != "List-Unsubscribe=One-Click" {
		t.Errorf("headers %q, %q", u, head.Get("List-Unsubscribe-Post"))
	}
	// Without https a mail app gets no button of its own.
	plain, head := r.mailLink(got, "w2", r.ids()[0], "http://arrs.example.test")
	if head.Get("List-Unsubscribe-Post") != "" || head.Get("List-Unsubscribe") != "<mailto:news@example.test?subject=Unsubscribe>" || plain[len(plain)-32:] != link[len(link)-32:] {
		t.Errorf("http: %v, %s", head, plain)
	}
	for range 2 {
		code, page, h := r.visit("GET", link)
		if code != 200 || !strings.Contains(page, `<form method="post">`) || strings.Contains(page, "Ana") || strings.Contains(page, "ana@") {
			t.Fatalf("open: %d %s", code, page)
		}
		if h.Get("Referrer-Policy") != "same-origin" || h.Get("Cache-Control") != "no-store" {
			t.Errorf("headers %v", h)
		}
		// Nothing on the page may tell another server its address.
		for _, x := range []string{"src=", "href=", "url(", "action=", "<script", "<link", "http://", "https://"} {
			if strings.Contains(page, x) {
				t.Errorf("the page has %s in it: %s", x, page)
			}
		}
	}
	if who := r.who(); !strings.HasPrefix(who, "ana@example.test ") {
		t.Fatalf("opening the link changed the readers: %s", who)
	}
	before := len(got())
	for range 2 {
		if code, page, _ := r.visit("POST", link); code != 200 || !strings.Contains(page, "any more") || strings.Contains(page, "<form") {
			t.Fatalf("leave: %d %s", code, page)
		}
	}
	r.snd.wg.Wait()
	if who := r.who(); who != "bo@example.test cy@example.test dee@example.test" {
		t.Errorf("left, but %s", who)
	}
	if l := r.list(); l[0].LeftAt == nil || l[1].LeftAt != nil {
		t.Errorf("%+v", l)
	}
	if ev := r.leftEvents(); !slices.Equal(ev, []string{"Ana left the emails from plugins"}) {
		t.Errorf("History %q", ev)
	}
	if g := got(); len(g) != before+1 || g[before].to[0] != "owner@example.test" || !strings.Contains(g[before].data, "Subject: Ana left the emails from plugins") || !strings.Contains(g[before].data, "The list of who gets them") {
		t.Errorf("the owner hears it once: %+v", g[before:])
	}
	// An address without an account: History and the Alert don't name it.
	link, _ = r.mailLink(got, "w3", r.ids()[1], "https://arrs.example.test")
	if code, _, _ := r.visit("POST", link); code != 200 || r.who() != "bo@example.test dee@example.test" {
		t.Fatalf("%d, %s", code, r.who())
	}
	if ev := r.leftEvents(); len(ev) != 2 || ev[1] != "One of your other addresses left the emails from plugins" {
		t.Errorf("History %q", ev)
	}
	// The owner takes an address out: its link is a wrong one from then on.
	link, _ = r.mailLink(got, "w4", r.ids()[1], "https://arrs.example.test")
	l := r.list()
	if code, _ := r.owner("DELETE", "/"+link[strings.Index(link, "/leave/")+7:strings.LastIndex(link, ".")], ""); code != 200 || len(r.list()) != len(l)-1 {
		t.Fatalf("delete: %d", code)
	}
	if code, _, _ := r.visit("POST", link); code != 404 || len(r.leftEvents()) != 2 || r.who() != "bo@example.test" {
		t.Errorf("gone: %d, %s", code, r.who())
	}
	r.snd.wg.Wait()
}

// The link is for one line of the list. Ana can type Cy's address in My
// account, so hers must not stop Cy's emails.
func TestLeaveOnlyThemselves(t *testing.T) {
	r := newMailRig(t)
	r.alert("News", 25, "cy@example.test", MomentPluginEmail)
	for _, name := range []string{"Ana", "Bo", "Dee", "Eve"} {
		r.person(name, name+"@example.test", false)
	}
	for _, p := range r.people {
		body, _ := json.Marshal(map[string]any{"user_id": p.ID, "on": true})
		if code, out := r.owner("PUT", "", string(body)); code != 200 {
			t.Fatalf("%d %s", code, out)
		}
	}
	r.people[0].Email, r.people[2].Email, r.people[3].Email = "CY@example.test", "", ""
	l := r.list()
	for _, i := range []int{0, 2} { // Ana, who has Cy's address now, and Dee without one
		if err := r.snd.leave(context.Background(), l[i].ID); err != nil {
			t.Fatal(err)
		}
	}
	if l = r.list(); l[0].On || !l[1].On || l[2].On || !l[3].On || !l[4].On {
		t.Errorf("%+v", l)
	}
	r.snd.wg.Wait()
	// Somebody turned off as a user is in no list. Their link still works, and
	// the owner isn't told of "another address".
	id, told := l[1].ID, len(r.leftEvents())
	r.people = r.people[:1]
	if err := r.snd.leave(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	r.snd.wg.Wait()
	on := true
	if err := r.s.Read().QueryRow("SELECT active FROM plugin_readers WHERE id = ?", id).Scan(&on); err != nil || on {
		t.Errorf("still on: %v %v", on, err)
	}
	if ev := r.leftEvents(); len(ev) != told {
		t.Errorf("History %q", ev[told:])
	}
}

// A restored backup can give the id in an old link to somebody else.
func TestLeaveLinkIsForOneReader(t *testing.T) {
	r := newMailRig(t)
	r.alert("News", 25, "cy@example.test", MomentPluginEmail)
	cy := r.list()[0].ID
	link, err := r.snd.leaveLink(context.Background(), "https://arrs.example.test", cy)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM plugin_readers")
		if err == nil {
			_, err = tx.Exec("DELETE FROM sqlite_sequence WHERE name = 'plugin_readers'")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	r.alert("More news", 25, "dee@example.test", MomentPluginEmail)
	if dee := r.list()[0].ID; dee != cy {
		t.Fatalf("row %d, not %d again", dee, cy)
	}
	if code, _, _ := r.visit("POST", link); code != 404 || r.who() != "dee@example.test" {
		t.Errorf("%d, %s", code, r.who())
	}
	// Whoever is taken out while an email to them is on its way gets none.
	e := pluginEmail{SendID: "w1", FromName: "News", Subject: "New", Address: "https://arrs.example.test", Text: "Leave: {unsubscribe}"}
	if res, err := r.snd.sendPluginEmail(context.Background(), "news", reader{id: "x", addr: "cy@example.test", row: cy + 100}, e); !errors.Is(err, errReaderGone) || res.Result != "" {
		t.Errorf("%+v, %v", res, err)
	}
}

// Somebody who switches off and on again and again fills History, but not the
// owner's phone.
func TestLeavingTellsTheAlertsOnceAnHour(t *testing.T) {
	r := newMailRig(t)
	port, got := fakeSMTP(t)
	r.alert("Owner", port, "owner@example.test", MomentPlugin)
	for _, id := range []int64{7, 7, 8, 7} {
		r.snd.TellLeft(context.Background(), id, "Somebody", domain.System)
	}
	r.snd.wg.Wait()
	if n, ev := len(got()), r.leftEvents(); n != 2 || len(ev) != 4 {
		t.Errorf("%d mails, History %q", n, ev)
	}
	if now := time.Now(); r.snd.mayTellLeft(7, now.Add(59*time.Minute)) || !r.snd.mayTellLeft(7, now.Add(61*time.Minute)) {
		t.Error("not an hour")
	}
}

func TestLeaveWrongLink(t *testing.T) {
	r := newMailRig(t)
	r.alert("News", 25, "cy@example.test, dee@example.test", MomentPluginEmail)
	good, err := r.snd.leaveLink(context.Background(), "https://arrs.example.test", 1)
	if err != nil {
		t.Fatal(err)
	}
	wrongs, shut := 0, false
	r.h.Guess = func(w http.ResponseWriter, _ *http.Request) (func(), bool) {
		if shut {
			webserver.Fail(w, http.StatusTooManyRequests, "wait")
		}
		return func() { wrongs++ }, !shut
	}
	sig := good[strings.LastIndex(good, ".")+1:]
	bad := []string{"2." + sig, "1." + strings.Repeat("0", 32), "1.", "1", "01." + sig, "+1." + sig, "-1." + sig, "x." + sig, "1." + sig[:16], "1." + sig + ".1", "1." + r.ids()[0]}
	for _, link := range bad {
		for _, method := range []string{"GET", "POST"} {
			if code, page, _ := r.visit(method, leavePath+link); code != 404 || strings.Contains(page, "<form") {
				t.Errorf("%s %s: %d %s", method, link, code, page)
			}
		}
	}
	if wrongs != 2*len(bad) || r.who() != "cy@example.test dee@example.test" {
		t.Errorf("%d wrong tries counted, %s", wrongs, r.who())
	}
	if code, _, _ := r.visit("GET", good); code != 200 || wrongs != 2*len(bad) {
		t.Errorf("the right link counted as a wrong try, or %d", code)
	}
	shut = true
	if code, _, _ := r.visit("POST", leavePath+bad[0]); code != 429 || r.who() != "cy@example.test dee@example.test" {
		t.Errorf("after too many tries: %d, %s", code, r.who())
	}
	// Somebody else's wrong tries from the same address don't hold up a right link.
	if code, _, _ := r.visit("POST", good); code != 200 || r.who() != "dee@example.test" {
		t.Errorf("the right link after too many wrong ones: %d, %s", code, r.who())
	}
}

func TestLeaveAddress(t *testing.T) {
	r := newMailRig(t)
	r.alert("News", 25, "cy@example.test", MomentPluginEmail)
	id := r.ids()[0]
	for _, a := range []string{"arrs.example.test", "ftp://arrs.example.test", "https://", "https://me:pw@arrs.example.test", "https://arrs.example.test/?a=1", "https://arrs.example.test/#a",
		"https://arrs.example.test/\"><b>", "https://arrs.example.test/a b", "https://arrs.example.test\r\nBcc: x@example.test", "javascript:alert(1)", "https://" + strings.Repeat("a", 200) + ".test"} {
		b, _ := json.Marshal(map[string]any{"send_id": "a", "to": id, "from_name": "News", "subject": "New", "address": a, "text": "x"})
		if code, out := r.plugin("POST", string(b)); code != 400 || !strings.Contains(out, "address") {
			t.Errorf("%q: %d %s", a, code, out)
		}
	}
	for _, field := range []string{"text", "html"} {
		v := map[string]any{"send_id": "a", "to": id, "from_name": "News", "subject": "New", "text": "x"}
		v[field] = "{unsubscribe}"
		b, _ := json.Marshal(v)
		if code, out := r.plugin("POST", string(b)); code != 400 || !strings.Contains(out, "needs address") {
			t.Errorf("%s without address: %d %s", field, code, out)
		}
	}
	for n, want := range map[int]string{10: "404", 11: "up to 10 times"} {
		b, _ := json.Marshal(map[string]any{"send_id": "a", "to": "nobody", "from_name": "News", "subject": "New", "address": "https://arrs.example.test", "text": strings.Repeat("{unsubscribe}", 5), "html": strings.Repeat("{unsubscribe}", n-5)})
		if code, out := r.plugin("POST", string(b)); !strings.Contains(strconv.Itoa(code)+out, want) {
			t.Errorf("%d links: %d %s", n, code, out)
		}
	}
	for _, a := range []string{"http://192.0.2.7:6262", "https://arrs.example.test/base/", "http://[2001:db8::1]:6262"} {
		if !leaveAddress(a) {
			t.Errorf("%q refused", a)
		}
	}
	e := pluginEmail{Text: "a {unsubscribe}", HTML: `<a href="{unsubscribe}">x</a>`}.withLeave("https://a.test/?x&y")
	if e.Text != "a https://a.test/?x&y" || e.HTML != `<a href="https://a.test/?x&amp;y">x</a>` {
		t.Errorf("%+v", e)
	}
}

// The page is in the owner's language, and Arabic runs from right to left.
func TestLeavePageLanguage(t *testing.T) {
	r := newMailRig(t)
	for lang, want := range map[string]string{"": `lang="en" dir="ltr"`, "de": `lang="de" dir="ltr"`, "ar": `lang="ar" dir="rtl"`, "es-419": `lang="es-419" dir="ltr"`, "pt-BR": `lang="pt-BR" dir="ltr"`, "xx": `lang="en" dir="ltr"`} {
		r.snd.Lang = func(context.Context) string { return lang }
		if _, page, _ := r.visit("GET", leavePath+"1.x"); !strings.Contains(page, want) || strings.Contains(page, "{") {
			t.Errorf("%s: %s", lang, page)
		}
	}
	for lang := range words {
		r.snd.Lang = func(context.Context) string { return lang }
		if _, page, _ := r.visit("GET", leavePath+"1.x"); !strings.Contains(page, html.EscapeString(say(lang, "leave_title"))) || !strings.Contains(page, html.EscapeString(say(lang, "leave_wrong"))) {
			t.Errorf("%s: %s", lang, page)
		}
	}
}
