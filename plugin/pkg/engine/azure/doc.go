// Package azure is the Azure Resource Manager client: it signs in through a Signer (the plugin's comes from the
// datasource's settings, pkg/datasource/azureauth; another program gives its own, e.g. azidentity), retries 429s and
// marks Azure's failures as RemoteError.
//
// Start here: client.go (New from a Signer and the cloud's Endpoints; Do, which retries 429; Error, ARM's errors),
// remote.go (RemoteError, IsRemote: what the plugin's datasource answers as downstream), sdk.go (ARMOptions: the
// options for Microsoft's SDK clients, which send through this client's authenticated HTTP client with no credential
// of their own; SDKError; ResourceGraph), logs.go (the Log Analytics query API, its own audience; none when the cloud
// names no Log Analytics endpoint), count.go (every request counted and logged at debug level), observe.go (the classes of request, the background's places, slow and failed reads logged and counted by kind), breaker.go (when Azure counts as unreachable), graphquota.go (the Resource Graph quota: page requests one at a time, waiting for the quota's reset, the rules' reads never held back), tokengate.go (the sign-in's bounded, shared token attempt and its remembered failure). alerts/ is the
// Azure Monitor alerts API.
//
// Must not import: anything of ours; it knows nothing about health models (pkg/engine/sources/azure reads them).
package azure
