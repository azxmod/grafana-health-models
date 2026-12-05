// Package seal encrypts the secrets the plugin keeps in its state (today the teams' Workflow links), with a key
// from the app plugin's secure settings (stateEncryptionKey).
//
// Start here: seal.go. ParseKey checks the key (32 bytes, base64); Key.Seal and Key.Open turn a value into
// "enc:v1:<base64(nonce|ciphertext)>" (AES-256-GCM, a random nonce per call, the caller's associated data authenticated: a value opens only where it was
// sealed, e.g. for one team) and back. A value without the prefix is
// plain: Open hands it back as it is, with sealed false, so a field can hold either and no state version changes.
//
// Invariants: a sealed value is never returned as plain; Open fails for a sealed value with no key (ErrNoKey), with a
// key that doesn't fit it, or when the value was changed after it was sealed (ErrCantOpen); errors never carry the
// value or the key.
//
// Must not import: any other package of the plugin.
package seal
