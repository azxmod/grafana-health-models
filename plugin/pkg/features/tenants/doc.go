// Package tenants serves the Tenants tab's resources (docs/contributing/design/state-layout.md, the tenant kind): GET tenants (the
// names people gave the tenants, each with its revision) and PUT tenants?key=&rev= (one tenant's name; an empty name
// removes it). Everyone signed in reads; Grafana Admins write.
//
// A tenant is known by its key: an Azure tenant ID, the key a custom model's file names, or "default". The tenants
// seen, their models and Azure's own names are the page's to put together from the models it reads; this package keeps
// only what people typed. A name is never put in an alert's labels: a rename must not resolve and refire alerts.
//
// Start here: types.go (the reply), resource.go (the handler; the rules are changes.ApplyTenant).
//
// Must not import: pkg/app, pkg/datasource, another feature.
//
// Invariants:
//   - A save sends the revision it read (?rev=) and is refused with 409 and the current names when the tenant's
//     document changed since.
//   - A write that changes nothing leaves the last change as it was.
package tenants
