// Package mailsync pulls mail from connected IMAP accounts into Postgres and
// classifies new inbox mail with the organization's LLM.
package mailsync

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/google/uuid"

	"montara-mail-agent/api/internal/app"
	"montara-mail-agent/api/internal/lib"
	"montara-mail-agent/api/internal/lib/constant"
	"montara-mail-agent/api/internal/lib/mailoauth"
	"montara-mail-agent/api/internal/mailai"
	"montara-mail-agent/api/internal/models"
	"montara-mail-agent/api/internal/repositories"
)

const (
	// A first sync takes only the newest messages of each folder; later
	// runs take everything new, up to perRunLimit.
	initialSyncLimit = 50
	perRunLimit      = 200
	// insertBatch is how many fetched mails pullNew stores at a time.
	insertBatch = 20
	// syncWorkers is how many accounts Run syncs at once.
	syncWorkers = 8
	// maxMessageBytes caps how much of a message is downloaded; the text
	// part comes first in almost every message, attachments after it.
	maxMessageBytes = 512 << 10
	syncTimeout     = 2 * time.Minute
	// classifyRounds bounds the LLM calls per sync; the rest waits for the next run.
	classifyRounds = 3
	// backfillLimit is how many old mails per folder get their HTML re-read per run.
	backfillLimit = 50
)

// bodySection is the start of the whole message; Peek leaves it unread on
// the server.
var bodySection = &imap.FetchItemBodySection{Peek: true, Partial: &imap.SectionPartial{Size: maxMessageBytes}}

// Syncer syncs accounts of one application.
type Syncer struct {
	app *app.Application
	// RootCAs verifies IMAP servers; nil means the system roots.
	RootCAs *x509.CertPool
}

func New(app *app.Application) *Syncer {
	return &Syncer{app: app}
}

// dial opens a TLS IMAP connection through the guarded dialer; ctx's
// deadline bounds every later read and write too. Proton Mail Bridge uses
// STARTTLS on non-993 ports (default 1143) with a self-signed certificate.
func (s *Syncer) dial(ctx context.Context, provider, host string, port int) (*imapclient.Client, error) {
	conn, err := lib.GuardedDialer(s.app.Config.App.AllowPrivateHosts).DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	isProton := provider == constant.ProviderProton
	tlsConfig := &tls.Config{
		ServerName:         host,
		MinVersion:         tls.VersionTLS12,
		RootCAs:            s.RootCAs,
		InsecureSkipVerify: isProton,
	}
	if isProton && port != 993 {
		c, err := imapclient.NewStartTLS(conn, &imapclient.Options{TLSConfig: tlsConfig})
		if err != nil {
			conn.Close()
			return nil, err
		}
		return c, nil
	}
	tlsConn := tls.Client(conn, tlsConfig)
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		conn.Close()
		return nil, err
	}
	return imapclient.New(tlsConn, nil), nil
}

// login dials and signs in; the caller closes the client.
func (s *Syncer) login(ctx context.Context, provider, host string, port int, username, password string) (*imapclient.Client, error) {
	c, err := s.dial(ctx, provider, host, port)
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", host, err)
	}
	if err := c.Login(username, password).Wait(); err != nil {
		c.Close()
		return nil, fmt.Errorf("sign in: %w", err)
	}
	return c, nil
}

// xoauth2Client answers IMAP's XOAUTH2 SASL mechanism with the user and the
// bearer token (see Google's "SASL XOAUTH2" mechanism document).
type xoauth2Client struct {
	username string
	token    string
}

func (c xoauth2Client) Start() (string, []byte, error) {
	return "XOAUTH2", []byte("user=" + c.username + "\x01auth=Bearer " + c.token + "\x01\x01"), nil
}

// Next answers the failure notice a refusing server sends as a challenge
// with an empty client response, which ends the exchange with that error.
func (c xoauth2Client) Next(challenge []byte) ([]byte, error) {
	return nil, nil
}

// Verify checks that the credentials sign in, before an account is saved.
func (s *Syncer) Verify(ctx context.Context, provider, host string, port int, username, password string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	c, err := s.login(ctx, provider, host, port, username, password)
	if err != nil {
		return err
	}
	_ = c.Logout().Wait()
	return c.Close()
}

// VerifyOAuth checks that a fresh access token signs in, before an
// OAuth-connected account is saved.
func (s *Syncer) VerifyOAuth(ctx context.Context, host string, port int, username, accessToken string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	c, err := s.dial(ctx, "", host, port)
	if err != nil {
		return fmt.Errorf("connect to %s: %w", host, err)
	}
	if err := c.Authenticate(xoauth2Client{username: username, token: accessToken}); err != nil {
		c.Close()
		return fmt.Errorf("sign in: %w", err)
	}
	_ = c.Logout().Wait()
	return c.Close()
}

// Sync pulls an account's new mail and records the outcome on the account.
// A successful pull is followed by classification, whose failures are only
// logged: the mail is there either way.
func (s *Syncer) Sync(ctx context.Context, account models.EmailAccount) error {
	ctx, cancel := context.WithTimeout(ctx, syncTimeout)
	defer cancel()

	err := s.pull(ctx, account)
	var syncErr *string
	if err != nil {
		msg := err.Error()
		syncErr = &msg
	}
	// Recorded even when ctx ran out, so a timeout shows on the account.
	if serr := s.app.Repositories.EmailAccount.SetSynced(context.WithoutCancel(ctx), account.ID, syncErr); serr != nil {
		s.app.Logger.Error("mail sync: record outcome", "account", account.ID, "error", serr)
	}
	if err != nil {
		return err
	}

	s.classify(ctx, account)
	return nil
}

// connect signs in to an account's IMAP server — with its saved password, or
// with its OAuth token for the providers connected over OAuth; the caller
// closes the client.
func (s *Syncer) connect(ctx context.Context, account models.EmailAccount) (*imapclient.Client, error) {
	if len(account.OAuthAccessToken) > 0 || len(account.OAuthRefreshToken) > 0 {
		return s.connectOAuth(ctx, account)
	}
	password, err := s.app.Secrets.Open(account.Password)
	if err != nil {
		return nil, errors.New("the saved password can't be read, connect the account again")
	}
	return s.login(ctx, account.Provider, account.IMAPHost, account.IMAPPort, account.Username, password)
}

// connectOAuth signs in with the account's access token, refreshed first
// when it has expired; a fresh pair is stored on the account.
func (s *Syncer) connectOAuth(ctx context.Context, account models.EmailAccount) (*imapclient.Client, error) {
	token, err := mailoauth.AccessToken(ctx, s.app.MailOAuth, s.app.Secrets, &s.app.Repositories.EmailAccount, account)
	if err != nil {
		return nil, err
	}
	c, err := s.dial(ctx, account.Provider, account.IMAPHost, account.IMAPPort)
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", account.IMAPHost, err)
	}
	if err := c.Authenticate(xoauth2Client{username: account.Username, token: token}); err != nil {
		c.Close()
		return nil, fmt.Errorf("sign in: %w", err)
	}
	return c, nil
}

// mailboxes returns the server's mailbox name of each folder (see folderMailboxes).
func mailboxes(c *imapclient.Client) (map[string]string, error) {
	var opts *imap.ListOptions
	if c.Caps().Has(imap.CapSpecialUse) {
		opts = &imap.ListOptions{ReturnSpecialUse: true}
	}
	list, err := c.List("", "*", opts).Collect()
	if err != nil {
		return nil, fmt.Errorf("list folders: %w", err)
	}
	return folderMailboxes(list), nil
}

func (s *Syncer) pull(ctx context.Context, account models.EmailAccount) error {
	c, err := s.connect(ctx, account)
	if err != nil {
		return err
	}
	defer c.Close()
	defer c.Logout()

	mailboxes, err := mailboxes(c)
	if err != nil {
		return err
	}
	for _, folder := range constant.Folders {
		if mailbox, ok := mailboxes[folder]; ok {
			if err := s.pullFolder(ctx, c, account, folder, mailbox); err != nil {
				return fmt.Errorf("%s: %w", folder, err)
			}
		}
	}
	return nil
}

func (s *Syncer) pullFolder(ctx context.Context, c *imapclient.Client, account models.EmailAccount, folder, mailbox string) error {
	sel, err := c.Select(mailbox, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	if err := s.app.Repositories.Mail.DropStale(ctx, account.ID, folder, sel.UIDValidity); err != nil {
		return err
	}
	if err := s.pullNew(ctx, c, account, folder, sel); err != nil {
		return err
	}
	return s.backfill(ctx, c, account, folder)
}

// pullNew stores the folder's messages that arrived since the last sync.
func (s *Syncer) pullNew(ctx context.Context, c *imapclient.Client, account models.EmailAccount, folder string, sel *imap.SelectData) error {
	repo := &s.app.Repositories.Mail
	last, err := repo.MaxUID(ctx, account.ID, folder)
	if err != nil {
		return err
	}
	if sel.NumMessages == 0 || (sel.UIDNext != 0 && uint32(sel.UIDNext) <= last+1) {
		return nil
	}

	// "last+1:*" always matches the newest message, even an old one, so the
	// result is filtered again.
	var newer imap.UIDSet
	newer.AddRange(imap.UID(last+1), 0)
	found, err := c.UIDSearch(&imap.SearchCriteria{UID: []imap.UIDSet{newer}}, nil).Wait()
	if err != nil {
		return fmt.Errorf("search: %w", err)
	}
	uids := newUIDs(found.AllUIDs(), last, last == 0)
	if len(uids) == 0 {
		return nil
	}

	// Stream the messages and store them in small batches, so a run holds a
	// few bodies in memory rather than all of them at once.
	fetch := c.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{
		UID:          true,
		Flags:        true,
		Envelope:     true,
		InternalDate: true,
		BodySection:  []*imap.FetchItemBodySection{bodySection},
	})
	defer fetch.Close()

	mails := make([]models.Mail, 0, insertBatch)
	for data := fetch.Next(); data != nil; data = fetch.Next() {
		msg, err := data.Collect()
		if err != nil {
			return fmt.Errorf("fetch: %w", err)
		}
		m := toMail(msg.Envelope, msg.Flags, msg.InternalDate, msg.FindBodySection(bodySection))
		if m.ID, err = uuid.NewV7(); err != nil {
			return err
		}
		m.EmailAccountID, m.Folder, m.UIDValidity, m.UID = account.ID, folder, sel.UIDValidity, uint32(msg.UID)
		mails = append(mails, m)
		if len(mails) == insertBatch {
			if err := repo.InsertMany(ctx, mails); err != nil {
				return err
			}
			mails = mails[:0]
		}
	}
	if err := fetch.Close(); err != nil {
		return fmt.Errorf("fetch: %w", err)
	}
	return repo.InsertMany(ctx, mails)
}

// backfill re-reads the bodies of mail synced before the HTML part was kept,
// a batch per run, so it renders like newly synced mail.
func (s *Syncer) backfill(ctx context.Context, c *imapclient.Client, account models.EmailAccount, folder string) error {
	repo := &s.app.Repositories.Mail
	missing, err := repo.MissingHTML(ctx, account.ID, folder, backfillLimit)
	if err != nil || len(missing) == 0 {
		return err
	}

	uids := make([]imap.UID, len(missing))
	for i, uid := range missing {
		uids[i] = imap.UID(uid)
	}
	msgs, err := c.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{
		UID:         true,
		BodySection: []*imap.FetchItemBodySection{bodySection},
	}).Collect()
	if err != nil {
		return fmt.Errorf("fetch bodies: %w", err)
	}
	for _, msg := range msgs {
		text, htmlBody := messageBodies(msg.FindBodySection(bodySection))
		if err := repo.SetBodies(ctx, account.ID, folder, uint32(msg.UID), clean(text), clean(htmlBody)); err != nil {
			return err
		}
	}
	// What the server no longer has keeps its old body.
	return repo.MarkNoHTML(ctx, account.ID, folder, missing)
}

// newUIDs keeps the uids after last, ascending as the server sent them. When
// there are too many, a first sync keeps the newest (older history is not
// wanted); a later one keeps the oldest, so the MaxUID cursor advances
// without skipping any and the next run picks up the rest.
func newUIDs(found []imap.UID, last uint32, initial bool) []imap.UID {
	uids := make([]imap.UID, 0, len(found))
	for _, uid := range found {
		if uint32(uid) > last {
			uids = append(uids, uid)
		}
	}
	limit := perRunLimit
	if initial {
		limit = initialSyncLimit
	}
	if len(uids) > limit {
		if initial {
			uids = uids[len(uids)-limit:]
		} else {
			uids = uids[:limit]
		}
	}
	return uids
}

// classify labels the account's unclassified inbox mail, a batch per LLM call.
func (s *Syncer) classify(ctx context.Context, account models.EmailAccount) {
	// Background work draws from the organization owner's quota.
	ownerID, err := s.app.Repositories.Organization.FirstOwnerID(ctx, account.OrganizationID)
	if err != nil {
		return
	}

	repo := &s.app.Repositories.Mail
	for range classifyRounds {
		mails, err := repo.Unclassified(ctx, account.ID, mailai.ClassifyBatch)
		if err != nil || len(mails) == 0 {
			return
		}
		// Every round asks again: the last one may have spent the quota.
		client, err := s.app.LLMFor(ctx, account.OrganizationID, ownerID)
		if err != nil {
			// No provider or no quota: the mail stays unclassified until there is.
			return
		}
		labels, err := mailai.Classify(ctx, client, mails)
		if err != nil {
			s.app.Logger.Warn("mail sync: classify", "account", account.ID, "error", err)
			return
		}
		// A model that labels nothing would loop on the same batch.
		if len(labels) == 0 {
			return
		}
		for i, label := range labels {
			if err := repo.SetAIImportance(ctx, mails[i].ID, label); err != nil {
				s.app.Logger.Warn("mail sync: store importance", "mail", mails[i].ID, "error", err)
			}
		}
		if len(mails) < mailai.ClassifyBatch {
			return
		}
	}
}

// Run syncs every account now and then every interval, until ctx ends.
// syncWorkers accounts sync at once, so a few slow mailboxes do not hold up
// the rest; each takes a Postgres advisory lock first, so with several
// replicas only one syncs a given account at a time.
func (s *Syncer) Run(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		accounts, err := s.app.Repositories.EmailAccount.All(ctx)
		if err != nil && ctx.Err() == nil {
			s.app.Logger.Error("mail sync: list accounts", "error", err)
		}
		queue := make(chan models.EmailAccount)
		var wg sync.WaitGroup
		for range s.workers() {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for account := range queue {
					s.syncLocked(ctx, account)
				}
			}()
		}
	feed:
		for _, account := range accounts {
			select {
			case queue <- account:
			case <-ctx.Done():
				break feed
			}
		}
		close(queue)
		wg.Wait()

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// workers is how many accounts sync at once: syncWorkers, but at most a
// third of the connection pool. Each worker holds one connection for its
// lock and borrows more to sync, so a pool no bigger than the worker count
// would leave every worker waiting on a connection, and requests too.
func (s *Syncer) workers() int {
	if pool := s.app.DB.Stats().MaxOpenConnections; pool > 0 {
		return max(1, min(syncWorkers, pool/3))
	}
	return syncWorkers
}

// syncLocked syncs one account unless another replica is syncing it.
func (s *Syncer) syncLocked(ctx context.Context, account models.EmailAccount) {
	release, ok, err := repositories.TryLock(ctx, s.app.DB, "mailsync:"+account.ID.String())
	if err != nil {
		if ctx.Err() == nil {
			s.app.Logger.Warn("mail sync: lock account", "account", account.ID, "error", err)
		}
		return
	}
	if !ok {
		return
	}
	defer release()
	if err := s.Sync(ctx, account); err != nil {
		s.app.Logger.Warn("mail sync failed", "account", account.ID, "error", err)
	}
}
