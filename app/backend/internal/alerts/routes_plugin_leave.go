package alerts

import (
	"html"
	"net/http"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// leaveRoutes need no sign-in: the signed link is the key. Opening it changes
// nothing, since mail filters open links too.
func (h *Handlers) leaveRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/plugin-emails/leave/{link}", h.leaveAsk)
	m.HandleFunc("POST /api/v1/plugin-emails/leave/{link}", h.leaveNow)
}

func (h *Handlers) leaveAsk(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.leaveRow(w, r); ok {
		h.leavePage(w, r, http.StatusOK, "leave_ask", true)
	}
}

// leaveNow is the page's own button and the one-click button of a mail app.
func (h *Handlers) leaveNow(w http.ResponseWriter, r *http.Request) {
	row, ok := h.leaveRow(w, r)
	if !ok {
		return
	}
	if err := h.Sender.leave(r.Context(), row); err != nil {
		webserver.Internal(w, "alerts", err)
		return
	}
	h.leavePage(w, r, http.StatusOK, "leave_done", false)
}

// leaveRow answers a wrong link itself. Only wrong ones count toward the limit
// and are held up by it: behind a proxy everybody can seem to be one visitor.
func (h *Handlers) leaveRow(w http.ResponseWriter, r *http.Request) (int64, bool) {
	row, ok, err := h.Sender.leaveRow(r.Context(), r.PathValue("link"))
	if err != nil {
		webserver.Internal(w, "alerts", err)
		return 0, false
	}
	if !ok {
		if h.Guess != nil {
			wrong, more := h.Guess(w, r)
			if !more {
				return 0, false
			}
			wrong()
		}
		h.leavePage(w, r, http.StatusNotFound, "leave_wrong", false)
	}
	return row, ok
}

// leavePage is a page of one sentence, in the owner's language. It never says
// who the link is for.
func (h *Handlers) leavePage(w http.ResponseWriter, r *http.Request, code int, line string, button bool) {
	lang := h.Sender.lang(r.Context())
	if _, ok := words[strings.ToLower(lang)]; !ok && lang != "es-419" {
		lang = "en"
	}
	dir := "ltr"
	if lang == "ar" {
		dir = "rtl"
	}
	word := func(key string) string { return html.EscapeString(say(lang, key)) }
	form := ""
	if button {
		form = `<form method="post"><button style="font:inherit;font-weight:600;padding:12px 20px;border:0;border-radius:8px;background:#ca2f26;color:#fff;cursor:pointer">` + word("leave_button") + `</button></form>`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	// With no-referrer the button would send "Origin: null", which HolyArrs
	// refuses on plain http. This still tells other sites nothing.
	w.Header().Set("Referrer-Policy", "same-origin")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(`<!doctype html><html lang="` + html.EscapeString(lang) + `" dir="` + dir + `"><meta charset="utf-8"><meta name="viewport" content="width=device-width">` +
		`<meta name="robots" content="noindex"><title>` + word("leave_title") + `</title>` +
		`<body style="font:16px/1.5 system-ui;background:#111;color:#eee;margin:0 auto;max-width:32em;padding:48px 24px"><h1 style="font-size:20px">` + word("leave_title") + `</h1><p>` +
		word(line) + `</p>` + form + `</body></html>`))
}
