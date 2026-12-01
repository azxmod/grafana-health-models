// Package notifyinbox keeps the alert notifications that reach a Grafana replica which doesn't hold the plugin's state
// (docs/install/replicas.md): the replica stores the webhook's body in the plugin's database and answers 204, and the
// instance that holds the state takes them in order, handles each as if it had arrived there, and deletes it.
//
// Why: every replica's contact point posts to its own plugin (the address the plugin calls Grafana at is the
// replica's own), and with Grafana's alerting HA over Redis the replica at position 0 sends first. Refusing there
// (503) would delay every card until another replica's Alertmanager takes over after ha_peer_timeout.
//
// Start here: inbox.go (Inbox: Add, Drain, Run).
//
// Must not import: pkg/app, pkg/datasource, another feature, pkg/engine/notify (the handler is given).
//
// Invariants:
//   - A notification is stored before it is answered: a 204 means it is in the database, whatever stops the replica
//     after. A store that fails answers 503, which Grafana sends again.
//   - The holder handles the rows oldest first, one at a time, and deletes a row after its handler answered: a stop
//     in between handles it again, which the notifier's card keys make a no-op update. A handler that answers 5xx (the
//     card's images still rendering, Grafana's next flush would send it again) leaves the row and the rows after it
//     for the next round, up to maxAge, then the row is dropped with a log line.
//   - Rows not handled stay when the holder changes: the next holder drains them.
//   - Only the instance that holds the state runs Run (the app's whileHolding), so one drain runs at a time.
package notifyinbox
