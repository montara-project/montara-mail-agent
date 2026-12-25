package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"mime/multipart"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"montara-mail-agent/api/internal/app"
	"montara-mail-agent/api/internal/lib/constant"
	"montara-mail-agent/api/internal/lib/llm"
)

// applicationFake answers the job application prompt with one canned email.
type applicationFake struct{ prompt string }

func (f *applicationFake) Complete(_ context.Context, _, prompt string, _ int64) (string, error) {
	f.prompt = prompt
	return "Subject: Backend Engineer - Plain User\n\nHello Acme,\n\nI have written Go for <five> years.\n\nPlain User", nil
}

func (*applicationFake) Chat(context.Context, llm.ChatRequest) (llm.ChatResult, error) {
	return llm.ChatResult{}, errors.New("chat not supported by this fake")
}

// startTLSServer accepts one mail over STARTTLS on loopback and hands over its
// envelope and data. A Proton account may use it: its bridge signs its own
// certificate, so that provider's is not verified.
func startTLSServer(t *testing.T) (port int, received <-chan string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })

	mails := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { conn.Close() }()
		r := bufio.NewReader(conn)
		reply := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		reply("220 fake ESMTP")
		var got strings.Builder
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			switch strings.ToUpper(strings.Fields(line + " x")[0]) {
			case "EHLO":
				reply("250-fake\r\n250-STARTTLS\r\n250 AUTH PLAIN")
			case "STARTTLS":
				reply("220 go")
				conn = tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}})
				r = bufio.NewReader(conn)
			case "AUTH":
				reply("235 ok")
			case "DATA":
				reply("354 go on")
				for {
					l, err := r.ReadString('\n')
					if err != nil || l == ".\r\n" {
						break
					}
					got.WriteString(l)
				}
				mails <- got.String()
				reply("250 queued")
			case "QUIT":
				reply("221 bye")
				return
			default:
				got.WriteString(line)
				reply("250 ok")
			}
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, mails
}

// testJobApplications walks a job application from the saved CV to the sent
// mail: drafted into the review queue, edited, kept when the mail server
// refuses it, and sent as the user left it.
func testJobApplications(t *testing.T, call callFunc, application *app.Application, db *sql.DB, userToken, userOrg, superToken, superOrg string) {
	t.Helper()
	resume := testResumes(t, call, application, userToken, superToken)
	ctx := context.Background()
	must := func(what string, status, want int, out map[string]any) {
		t.Helper()
		if status != want {
			t.Fatalf("%s: %d %v, want %d", what, status, out, want)
		}
	}

	fake := &applicationFake{}
	application.AI = fake
	defer func() { application.AI = nil }()

	account := seedAccount(t, application, userOrg)
	path := "/v1/email-accounts/" + account.ID.String() + "/application-drafts"
	request := map[string]string{"to": "hr@acme.example", "resume_id": resume, "job_post": "Backend engineer, Go.", "notes": "I can start in January."}

	// Nothing is written without a CV of the caller's own to write from.
	status, out := call(http.MethodPost, path, userToken, map[string]string{"to": "hr@acme.example", "job_post": "Go"})
	must("draft without a CV", status, http.StatusUnprocessableEntity, out)
	superResume := uploadResume(t, call, superToken, "super.pdf", "%PDF-1.7 super")
	status, out = call(http.MethodPost, path, userToken, map[string]string{"to": "hr@acme.example", "job_post": "Go", "resume_id": superResume})
	must("draft from another user's CV", status, http.StatusNotFound, out)
	if fake.prompt != "" {
		t.Fatal("the model was called without a CV")
	}

	for name, body := range map[string]map[string]string{
		"bad address": {"to": "hr at acme", "resume_id": resume, "job_post": "Go"},
		"no job post": {"to": "hr@acme.example", "resume_id": resume},
	} {
		status, out = call(http.MethodPost, path, userToken, body)
		must(name, status, http.StatusUnprocessableEntity, out)
	}

	// The automation's daily cap does not count what a user asked for.
	since := time.Now().Add(-24 * time.Hour)
	org := uuid.MustParse(userOrg)
	before, err := application.Repositories.Agent.CountDraftsCreatedSince(ctx, org, since)
	if err != nil {
		t.Fatal(err)
	}
	status, out = call(http.MethodPost, path, userToken, request)
	must("draft the application", status, http.StatusCreated, out)
	draft := data(out)
	id := draft["id"].(string)
	_, me := call(http.MethodGet, "/v1/auth/me", userToken, nil)
	if draft["status"] != "pending" || draft["resume_id"] != resume || draft["created_by"] != me["user"].(map[string]any)["id"] || draft["subject"] != "Backend Engineer - Plain User" ||
		draft["html"] != "<p>Hello Acme,</p><p>I have written Go for &lt;five&gt; years.</p><p>Plain User</p>" {
		t.Fatalf("application draft: %v", draft)
	}
	for _, want := range []string{"Applicant: Plain User", "# Five years of Go", "Backend engineer, Go.", "I can start in January."} {
		if !strings.Contains(fake.prompt, want) {
			t.Fatalf("application prompt lacks %q:\n%s", want, fake.prompt)
		}
	}
	if after, err := application.Repositories.Agent.CountDraftsCreatedSince(ctx, org, since); err != nil || after != before {
		t.Fatalf("daily cap count: %d, was %d, err=%v", after, before, err)
	}
	pending := func() []any {
		t.Helper()
		_, out := call(http.MethodGet, "/v1/agent/drafts?organization_id="+userOrg+"&status=pending", userToken, nil)
		return list(out)
	}
	if rows := pending(); len(rows) != 1 || rows[0].(map[string]any)["id"] != id {
		t.Fatalf("queue with the application: %v", rows)
	}

	// Editing: kept in the queue, and only valid mail.
	draftPath := "/v1/agent/drafts/" + id
	edited := map[string]any{"to": []string{"jobs@acme.example"}, "cc": []string{"cto@acme.example"}, "subject": "Go role", "text": "Edited", "html": "<p>Edited</p>"}
	status, out = call(http.MethodPut, draftPath, userToken, map[string]any{"to": []string{}, "text": "x"})
	must("edit without a recipient", status, http.StatusUnprocessableEntity, out)
	status, out = call(http.MethodPut, draftPath, userToken, edited)
	must("edit the draft", status, http.StatusOK, out)

	// Two people have the same version open: the second to save, or to send,
	// does not overwrite the first.
	edited["updated_at"] = data(out)["updated_at"]
	status, out = call(http.MethodPut, draftPath, userToken, edited)
	must("edit the version just saved", status, http.StatusOK, out)
	status, out = call(http.MethodPut, draftPath, userToken, edited)
	must("edit an older version", status, http.StatusConflict, out)
	status, out = call(http.MethodPost, draftPath+"/approve", userToken, edited)
	must("send an older version", status, http.StatusConflict, out)
	delete(edited, "updated_at")

	// The refused SMTP host: the draft goes back to the queue with its edits.
	edited["text"], edited["html"] = "Edited twice", "<p>Edited twice</p>"
	status, out = call(http.MethodPost, draftPath+"/approve", userToken, edited)
	must("send through a refused server", status, http.StatusBadGateway, out)
	rows := pending()
	if len(rows) != 1 {
		t.Fatalf("queue after a failed send: %v", rows)
	}
	// Exactly as sent: the web app takes the new version for its own only then.
	for _, field := range []string{"to", "cc", "subject", "text", "html"} {
		if got, want := fmt.Sprint(rows[0].(map[string]any)[field]), fmt.Sprint(edited[field]); got != want {
			t.Fatalf("%s after a failed send: %s, want %s", field, got, want)
		}
	}

	// Sending for real: the edited mail, with the CV attached.
	port, received := startTLSServer(t)
	application.Config.App.AllowPrivateHosts = true
	defer func() { application.Config.App.AllowPrivateHosts = false }()
	if _, err := db.Exec(`UPDATE email_accounts SET provider = $2, smtp_port = $3 WHERE id = $1`, account.ID, constant.ProviderProton, port); err != nil {
		t.Fatal(err)
	}
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	_ = w.WriteField("payload", `{"to":["jobs@acme.example"],"cc":["cto@acme.example"],"subject":"Go role, final","text":"Final text","html":"<p>Final text</p>"}`)
	file, _ := w.CreateFormFile("attachments", "cv.pdf")
	_, _ = file.Write([]byte("%PDF-1.7 cv"))
	w.Close()
	status, out = call(http.MethodPost, draftPath+"/approve", userToken, form.Bytes(), "Content-Type", w.FormDataContentType())
	must("send the application", status, http.StatusOK, out)
	select {
	case mail := <-received:
		for _, want := range []string{
			"RCPT TO:<jobs@acme.example>", "RCPT TO:<cto@acme.example>", "Subject: Go role, final",
			"<p>Final text</p>", "filename=cv.pdf", base64.StdEncoding.EncodeToString([]byte("%PDF-1.7 cv")),
		} {
			if !strings.Contains(mail, want) {
				t.Errorf("sent application lacks %q:\n%s", want, mail)
			}
		}
		if strings.Contains(mail, "In-Reply-To") {
			t.Errorf("the application went out as a reply:\n%s", mail)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the mail server got no application")
	}
	if data(out)["status"] != "sent" || len(pending()) != 0 {
		t.Fatalf("queue after sending: %v, %v", out, pending())
	}

	// Decided once: neither edited nor sent again.
	status, out = call(http.MethodPut, draftPath, userToken, edited)
	must("edit a sent draft", status, http.StatusConflict, out)
	status, out = call(http.MethodPost, draftPath+"/approve", userToken, edited)
	must("send a sent draft", status, http.StatusConflict, out)

	// Another organization's mailbox and drafts stay out of reach.
	foreign := seedAccount(t, application, superOrg)
	status, out = call(http.MethodPost, "/v1/email-accounts/"+foreign.ID.String()+"/application-drafts", userToken, request)
	must("draft from a foreign mailbox", status, http.StatusNotFound, out)
	var foreignDraft string
	if err := db.QueryRow(`INSERT INTO agent_drafts (organization_id, email_account_id, "to", subject, text, created_by)
		SELECT $1, $2, '["hr@acme.example"]', 'Private', 'Private', id FROM users ORDER BY created_at LIMIT 1 RETURNING id`,
		superOrg, foreign.ID).Scan(&foreignDraft); err != nil {
		t.Fatal(err)
	}
	for _, request := range [][2]string{{http.MethodPut, ""}, {http.MethodPost, "/approve"}, {http.MethodPost, "/discard"}} {
		if status, out = call(request[0], "/v1/agent/drafts/"+foreignDraft+request[1], userToken, edited); status != http.StatusNotFound && status != http.StatusForbidden {
			t.Fatalf("%s a foreign draft%s: %d %v", request[0], request[1], status, out)
		}
	}
	if status, out = call(http.MethodGet, "/v1/agent/drafts?organization_id="+superOrg, userToken, nil); status != http.StatusNotFound && status != http.StatusForbidden {
		t.Fatalf("list a foreign queue: %d %v", status, out)
	}

	// Deleting the CV keeps the application that was written from it.
	status, out = call(http.MethodDelete, "/v1/me/resumes/"+resume, userToken, nil)
	must("delete the CV", status, http.StatusOK, out)
	var orphaned bool
	if err := db.QueryRow(`SELECT resume_id IS NULL FROM agent_drafts WHERE id = $1`, id).Scan(&orphaned); err != nil || !orphaned {
		t.Fatalf("application after its CV was deleted: orphaned=%v, err=%v", orphaned, err)
	}
	if _, err := db.Exec(`DELETE FROM email_accounts WHERE id IN ($1, $2)`, account.ID, foreign.ID); err != nil {
		t.Fatal(err)
	}
}
