package main

import (
	"database/sql"
	"sync"
)

// A mail notification is deliberately only a refresh signal. The client
// still fetches the mailbox over its account-authenticated HTTP endpoint.
var mailPush = struct {
	sync.Mutex
	inboxes map[uint64]map[chan struct{}]struct{}
}{inboxes: make(map[uint64]map[chan struct{}]struct{})}

// Subscribe only after authenticating the recipient's lobby connection.
// The one-slot buffer coalesces signals for slow clients without blocking
// the writer or mail delivery; the socket's lifetime owns cancellation.
func mailPushSubscribe(accountID uint64) (<-chan struct{}, func()) {
	if accountID == 0 {
		return nil, func() {}
	}
	inbox := make(chan struct{}, 1)
	mailPush.Lock()
	if mailPush.inboxes[accountID] == nil {
		mailPush.inboxes[accountID] = make(map[chan struct{}]struct{})
	}
	mailPush.inboxes[accountID][inbox] = struct{}{}
	mailPush.Unlock()

	return inbox, func() {
		mailPush.Lock()
		defer mailPush.Unlock()
		delete(mailPush.inboxes[accountID], inbox)
		if len(mailPush.inboxes[accountID]) == 0 {
			delete(mailPush.inboxes, accountID)
		}
		// The socket writer exits with its own connection; leaving this
		// channel open avoids a closed channel becoming perpetually ready.
	}
}

// Commit the mailbox transaction before publishing to actual recipients.
// Callers pass only accounts for which a fresh row was inserted, not accounts
// that merely retried or had previously earned the same award.
func mailCommitDelivered(tx *sql.Tx, recipients ...uint64) error {
	if err := tx.Commit(); err != nil {
		return err
	}
	if len(recipients) == 0 {
		return nil
	}
	mailPush.Lock()
	defer mailPush.Unlock()
	for _, id := range recipients {
		for inbox := range mailPush.inboxes[id] {
			select {
			case inbox <- struct{}{}:
			default:
			}
		}
	}
	return nil
}
