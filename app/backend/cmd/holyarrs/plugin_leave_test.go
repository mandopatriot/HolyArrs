package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/alerts"
)

// oneMail is a mail server that keeps what it is told.
func oneMail(t *testing.T) (port int, got chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	got = make(chan string, 8)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			in := bufio.NewReader(c)
			mail, data := "", false
			_, _ = io.WriteString(c, "220 ready\r\n")
			for {
				line, err := in.ReadString('\n')
				if err != nil {
					break
				}
				answer := "250 ok\r\n"
				switch {
				case data && line != ".\r\n":
					mail += line
					continue
				case data:
					got <- mail
					data = false
				case line == "DATA\r\n":
					data, answer = true, "354 go on\r\n"
				case line == "QUIT\r\n":
					answer = "221 bye\r\n"
				}
				_, _ = io.WriteString(c, answer)
			}
			_ = c.Close()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, got
}

// The link of a real email works through the whole server without a sign-in,
// also through a name that isn't under Allowed host names: the owner may let
// only this path through a proxy. Every other change from that name is refused.
//
// route: GET /api/v1/plugin-emails/leave/{link}
// route: POST /api/v1/plugin-emails/leave/{link}
func TestLeaveLinkThroughAnotherName(t *testing.T) {
	r := newAskRig(t)
	port, got := oneMail(t)
	r.owner.call("POST", "/api/v1/alerts", `{"name":"News","kind":"email","allow_local_network":true,"smtp_host":"127.0.0.1","smtp_port":`+itoa(int64(port))+`,"smtp_security":"none","smtp_from":"news@example.test","moments":["`+alerts.MomentPluginEmail+`"]}`, 201)
	r.ana.call("PUT", "/api/v1/my/alerts", `{"email":"ana@example.test"}`, 200)
	r.owner.call("PUT", "/api/v1/plugin-readers", `{"user_id":`+itoa(r.ana.id)+`,"on":true}`, 200)

	tok := accounts.IssuePluginToken("news", []string{"alerts.email"})
	t.Cleanup(func() { accounts.RevokePluginToken("news") })
	call := func(method, path, host, bearer, body string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(method, r.srv.URL+path, strings.NewReader(body))
		if host != "" {
			req.Host = host
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		resp, err := (&http.Client{}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	var to struct {
		Recipients []string `json:"recipients"`
	}
	code, out := call("GET", alerts.PluginEmailPath, "", tok, "")
	if _ = json.Unmarshal([]byte(out), &to); code != 200 || len(to.Recipients) != 1 {
		t.Fatalf("%d %s", code, out)
	}
	body, _ := json.Marshal(map[string]any{"send_id": "w1", "to": to.Recipients[0], "from_name": "News", "subject": "New", "address": "https://arrs.example.com", "text": "Leave: {unsubscribe}"})
	if code, out := call("POST", alerts.PluginEmailPath, "", tok, string(body)); code != 200 || !strings.Contains(out, "sent") {
		t.Fatalf("%d %s", code, out)
	}
	link := regexp.MustCompile(`/api/v1/plugin-emails/leave/[0-9]+\.[0-9a-f]{32}`).FindString(strings.ReplaceAll(<-got, "=\r\n", ""))
	if link == "" {
		t.Fatal("no link in the email")
	}
	const name = "arrs.example.com"
	on := func() bool {
		return strings.Contains(string(r.ana.call("GET", "/api/v1/my/alerts", "", 200)), `"plugin_email":true`)
	}
	if code, page := call("GET", link, name, "", ""); code != 200 || !strings.Contains(page, "<form") || !on() {
		t.Fatalf("open: %d %s", code, page)
	}
	if code, page := call("POST", link, name, "", "List-Unsubscribe=One-Click"); code != 200 || on() {
		t.Errorf("leave: %d %s", code, page)
	}
	if code, page := call("POST", "/api/v1/auth/login", name, "", `{}`); code != 403 {
		t.Errorf("signing in through that name: %d %s", code, page)
	}
}
