package alerts

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// PluginEmailPath takes larger bodies than the other routes: an email comes
// with its pictures.
const PluginEmailPath = "/api/v1/plugin-hooks/email"

const pluginEmailBody = 5 << 20

func (h *Handlers) pluginEmailRoutes(m *http.ServeMux) {
	h.mailing = make(chan struct{}, 1)
	m.HandleFunc("GET /api/v1/plugin-hooks/email", h.pluginEmailReady)
	m.HandleFunc("POST /api/v1/plugin-hooks/email", h.pluginEmailSend)
}

func emailPlugin(w http.ResponseWriter, r *http.Request) (string, bool) {
	who, ok := webserver.From(r.Context())
	if !ok || who.Via != "plugin" || who.PluginID == "" || who.UserID != 0 {
		webserver.Fail(w, http.StatusForbidden, "only a running plugin calls this")
		return "", false
	}
	return who.PluginID, true
}

// pluginEmailReady tells a plugin whether it can send, and to how many. It
// never names anyone, but says which id is the owner's own, so that a test or
// a preview can go to nobody else.
func (h *Handlers) pluginEmailReady(w http.ResponseWriter, r *http.Request) {
	plugin, ok := emailPlugin(w, r)
	if !ok {
		return
	}
	rs, alert, err := h.Sender.readers(r.Context(), plugin)
	if err != nil {
		webserver.Internal(w, "alerts", err)
		return
	}
	left, err := h.Sender.emailsLeft(r.Context(), plugin)
	if err != nil {
		webserver.Internal(w, "alerts", err)
		return
	}
	own := ""
	if id := h.OwnerID(r.Context()); id != 0 {
		if own, err = h.OwnEmail(r.Context(), id); err != nil {
			webserver.Internal(w, "alerts", err)
			return
		}
	}
	why := ""
	if !alert {
		why = "no_alert"
	} else if len(rs) == 0 {
		why = "no_recipients"
	}
	ids, owner := []string{}, ""
	for _, x := range rs[:min(len(rs), pluginEmailPeople)] {
		ids = append(ids, x.id)
		if strings.EqualFold(x.addr, strings.TrimSpace(own)) {
			owner = x.id
		}
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"ready": why == "", "why": why, "recipients": ids, "owner": owner,
		"left_out": len(rs) - len(ids), "left_today": left, "max_bytes": pluginEmailBody})
}

func (h *Handlers) pluginEmailSend(w http.ResponseWriter, r *http.Request) {
	plugin, ok := emailPlugin(w, r)
	if !ok {
		return
	}
	// One at a time for the whole server: it keeps the memory of large emails
	// down, and the same email asked for twice at once goes out once.
	select {
	case h.mailing <- struct{}{}:
		defer func() { <-h.mailing }()
	default:
		w.Header().Set("Retry-After", "5")
		webserver.Fail(w, http.StatusTooManyRequests, "another email is being sent; try again in a few seconds")
		return
	}
	var e pluginEmail
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, pluginEmailBody)).Decode(&e); err != nil {
		if big := (*http.MaxBytesError)(nil); errors.As(err, &big) {
			webserver.Fail(w, http.StatusRequestEntityTooLarge, "an email may be up to 5 MB with its pictures")
			return
		}
		webserver.Fail(w, http.StatusBadRequest, "send send_id, to, from_name, subject, text, and optionally html, address and pictures (id, type, data as base64)")
		return
	}
	if err := e.check(); err != nil {
		webserver.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	rs, _, err := h.Sender.readers(r.Context(), plugin)
	if err != nil {
		webserver.Internal(w, "alerts", err)
		return
	}
	for _, x := range rs[:min(len(rs), pluginEmailPeople)] {
		if x.id != e.To {
			continue
		}
		res, err := h.Sender.sendPluginEmail(r.Context(), plugin, x, e)
		if errors.Is(err, errReaderGone) {
			break
		}
		if errors.Is(err, errDayFull) {
			w.Header().Set("Retry-After", "3600")
			webserver.Fail(w, http.StatusTooManyRequests, err.Error())
			return
		}
		if err != nil {
			webserver.Internal(w, "alerts", err)
			return
		}
		webserver.WriteJSON(w, http.StatusOK, res)
		return
	}
	webserver.Fail(w, http.StatusNotFound, "no such recipient; ask for the list again")
}
