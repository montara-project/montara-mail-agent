package main

import (
	"database/sql"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"montara-mail-agent/api/internal/app"
	"montara-mail-agent/api/internal/lib/constant"
)

// testMailPrune exercises the mail clean-up: off by default, the
// organization's days, a mailbox's own, what is always kept, and who may
// change it. It works on its own organization and removes it at the end.
func testMailPrune(t *testing.T, call callFunc, application *app.Application, db *sql.DB, userToken string) {
	t.Helper()
	ctx := t.Context()

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	org, first, second := uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO organizations (id, name) VALUES ($1, 'Prune Org')`, org)
	exec(`INSERT INTO organization_members (organization_id, user_id, role)
		SELECT $1, id, 'owner' FROM users WHERE email = 'user@example.com'`, org)
	for id, email := range map[uuid.UUID]string{first: "first@example.com", second: "second@example.com"} {
		exec(`INSERT INTO email_accounts (id, organization_id, provider, label, email, imap_host, imap_port, username, password, smtp_host, smtp_port)
			VALUES ($1, $2, 'imap', $3, $3, 'imap.example.com', 993, $3, '\x00', 'smtp.example.com', 465)`, id, org, email)
	}
	defer func() {
		exec(`DELETE FROM activity_logs WHERE organization_id = $1`, org)
		exec(`DELETE FROM email_accounts WHERE organization_id = $1`, org)
		exec(`DELETE FROM organizations WHERE id = $1`, org)
	}()

	// Every mail is read and unstarred unless its row says otherwise. The last
	// of each folder is its newest uid, the sync's cursor.
	mails := []struct {
		subject, folder  string
		uid, age         int
		unread, starred  bool
		importance       any
		at90, at30, kept bool // gone at 90 days, gone at 30 days, always kept
	}{
		{subject: "old", folder: "inbox", uid: 1, age: 100, at90: true, at30: true},
		{subject: "low", folder: "inbox", uid: 2, age: 100, importance: "low_priority", at90: true, at30: true},
		{subject: "month", folder: "inbox", uid: 3, age: 40, at30: true},
		{subject: "unread", folder: "inbox", uid: 4, age: 100, unread: true, kept: true},
		{subject: "starred", folder: "inbox", uid: 5, age: 100, starred: true, kept: true},
		{subject: "important", folder: "inbox", uid: 6, age: 100, importance: "important", kept: true},
		{subject: "recent", folder: "inbox", uid: 7, age: 1, kept: true},
		{subject: "archived", folder: "archive", uid: 1, age: 100, at90: true, at30: true},
		{subject: "archive cursor", folder: "archive", uid: 9, age: 100, kept: true},
		{subject: "spam", folder: "spam", uid: 1, age: 100, at90: true, at30: true},
		{subject: "spam cursor", folder: "spam", uid: 2, age: 100, kept: true},
		{subject: "trash", folder: "trash", uid: 1, age: 100, at90: true, at30: true},
		{subject: "trash cursor", folder: "trash", uid: 2, age: 100, kept: true},
		{subject: "sent", folder: "sent", uid: 1, age: 100, kept: true},
		{subject: "sent cursor", folder: "sent", uid: 2, age: 100, kept: true},
		{subject: "draft", folder: "drafts", uid: 1, age: 100, kept: true},
		{subject: "draft cursor", folder: "drafts", uid: 2, age: 100, kept: true},
	}
	// left lists what each run should leave: days is 0 (all of it), 90 or 30.
	left := func(days int) []string {
		var subjects []string
		for _, m := range mails {
			if days == 0 || m.kept || (days == 90 && !m.at90) || (days == 30 && !m.at30) {
				subjects = append(subjects, m.subject)
			}
		}
		slices.Sort(subjects)
		return subjects
	}
	fill := func() {
		t.Helper()
		for _, account := range []uuid.UUID{first, second} {
			exec(`DELETE FROM mails WHERE email_account_id = $1`, account)
			for _, m := range mails {
				exec(`INSERT INTO mails (email_account_id, folder, uid_validity, uid, subject, received_at, is_read, is_starred, importance)
					VALUES ($1, $2, 1, $3, $4, now() - make_interval(days => $5), $6, $7, $8)`,
					account, m.folder, m.uid, m.subject, m.age, !m.unread, m.starred, m.importance)
			}
		}
	}
	check := func(when string, account uuid.UUID, days int) {
		t.Helper()
		var got string
		if err := db.QueryRow(`SELECT COALESCE(string_agg(subject, ',' ORDER BY subject COLLATE "C"), '')
			FROM mails WHERE email_account_id = $1`, account).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if want := strings.Join(left(days), ","); got != want {
			t.Fatalf("%s: left %q, want %q", when, got, want)
		}
	}
	sweep := func() {
		t.Helper()
		pruneMail(ctx, application)
	}
	set := func(path string, days any, want int) {
		t.Helper()
		if status, out := call(http.MethodPut, path, userToken, map[string]any{"prune_days": days},
			"X-Idempotency-Key", uuid.NewString()); status != want {
			t.Fatalf("PUT %s %v: %d %v, want %d", path, days, status, out, want)
		}
	}
	prune := func(account uuid.UUID, want int) map[string]any {
		t.Helper()
		status, out := call(http.MethodPost, "/v1/email-accounts/"+account.String()+"/prune", userToken, nil,
			"X-Idempotency-Key", uuid.NewString())
		if status != want {
			t.Fatalf("prune now: %d %v, want %d", status, out, want)
		}
		return out
	}
	orgPath := "/v1/organizations/" + org.String() + "/prune"
	firstPath := "/v1/email-accounts/" + first.String() + "/prune"

	// Off by default.
	fill()
	sweep()
	check("off", first, 0)
	prune(first, http.StatusBadRequest)

	// The organization's days cover each mailbox without its own.
	set(orgPath, 90, http.StatusOK)
	set(firstPath, 30, http.StatusOK)
	sweep()
	check("own days", first, 30)
	check("organization days", second, 90)
	cursor := func(when string, want uint32) {
		t.Helper()
		if uid, err := application.Repositories.Mail.MaxUID(ctx, first, constant.FolderArchive); err != nil || uid != want {
			t.Fatalf("sync cursor %s: %d %v, want %d", when, uid, err, want)
		}
	}
	cursor("after the prune", 9)
	// The newest mail leaves too: the sync still continues after the pruned
	// one, until the server renumbers the folder.
	exec(`DELETE FROM mails WHERE email_account_id = $1 AND folder = 'archive'`, first)
	cursor("of an emptied folder", 1)
	if err := application.Repositories.Mail.DropStale(ctx, first, constant.FolderArchive, 2); err != nil {
		t.Fatal(err)
	}
	cursor("of a renumbered folder", 0)

	// A pending agent draft keeps the mail it answers.
	fill()
	exec(`INSERT INTO agent_drafts (organization_id, email_account_id, mail_id, "to", subject, text)
		SELECT $1, email_account_id, id, '["a@example.com"]', 'Re: old', 'Hi' FROM mails
		WHERE email_account_id = $2 AND subject = 'old'`, org, second)
	sweep()
	var kept int
	if err := db.QueryRow(`SELECT count(*) FROM mails WHERE email_account_id = $1 AND subject = 'old'`, second).Scan(&kept); err != nil || kept != 1 {
		t.Fatalf("mail with a pending draft: %d left %v, want 1", kept, err)
	}
	exec(`DELETE FROM agent_drafts WHERE organization_id = $1`, org)

	// Never, although the organization prunes.
	set(firstPath, 0, http.StatusOK)
	fill()
	sweep()
	check("never", first, 0)
	prune(first, http.StatusBadRequest)

	// Prune now takes one mailbox and leaves the others alone.
	set(firstPath, nil, http.StatusOK)
	fill()
	out := prune(first, http.StatusOK)
	if deleted := out["data"].(map[string]any)["deleted"]; deleted != float64(len(mails)-len(left(90))) {
		t.Fatalf("prune now deleted %v", deleted)
	}
	check("prune now", first, 90)
	check("the other mailbox", second, 0)

	// A trashed organization's mail waits for its restore.
	exec(`UPDATE organizations SET deleted_at = now() WHERE id = $1`, org)
	sweep()
	check("trashed organization", second, 0)
	exec(`UPDATE organizations SET deleted_at = NULL WHERE id = $1`, org)

	for _, days := range []any{0, -1, 3651, 1.5, "90"} {
		set(orgPath, days, http.StatusUnprocessableEntity)
	}
	// A body without the key is not a null.
	for _, path := range []string{orgPath, firstPath} {
		if status, out := call(http.MethodPut, path, userToken, map[string]any{"days": 1},
			"X-Idempotency-Key", uuid.NewString()); status != http.StatusBadRequest {
			t.Fatalf("PUT %s without prune_days: %d %v, want 400", path, status, out)
		}
	}
	set(firstPath, -1, http.StatusUnprocessableEntity)
	set(firstPath, 3651, http.StatusUnprocessableEntity)

	// A plain member may not change it or run it.
	exec(`UPDATE organization_members SET role = 'member' WHERE organization_id = $1`, org)
	set(orgPath, 90, http.StatusForbidden)
	set(firstPath, 90, http.StatusForbidden)
	prune(first, http.StatusForbidden)
	exec(`UPDATE organization_members SET role = 'owner' WHERE organization_id = $1`, org)

	// Turned off again.
	set(orgPath, nil, http.StatusOK)
	sweep()
	check("turned off", second, 0)
}
