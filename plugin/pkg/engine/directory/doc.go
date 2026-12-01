// Package directory reads the members of Entra ID groups from Microsoft Graph, for the sync of Grafana teams' members
// (pkg/features/groupsync, docs/administration/entra-groups.md). It is the Graph token and the Graph client; who is added to
// which team is the feature's.
//
// Start here: config.go (Config: the four ways to sign in and Token), graph.go (Client: transitive members with
// paging, 429 and Retry-After, the check), graphfake (the fake Graph the tests and the local Grafana use).
//
// Must not import: anything outside the engine; the notifier, sources or channels.
//
// Invariants:
//   - The token is asked for the scope https://graph.microsoft.com/.default. Managed identity: the identity's own;
//     federated: the identity's token for api://AzureADTokenExchange is the assertion of the app registration, asked
//     in the groups' tenant; secret and certificate: the app's own. azidentity keeps the token until it nears its expiry.
//   - Certificate: a PEM with the certificate and an unencrypted RSA key, azidentity's ClientCertificateCredential.
//   - Reads only: GET groups/{id}/transitiveMembers/microsoft.graph.user, GET users?$filter=mail eq … or
//     userPrincipalName eq … (Exists) and GET groups?$top=1.
//   - A throttled request (429, 503, 504) is sent again after its Retry-After (at most 60 s, five times); any other
//     refusal is an error that says what Graph said, and for a 403 which permission is missing.
package directory
