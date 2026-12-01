package healthmodels

import "time"

// ReadStat is what the last hour's reads of one kind came to: how many, how many took a second or more (Slow), how many
// gave no answer (Failed: a failure, a throttle, the caller's limit), how many answered only after ten seconds
// (Over; never also Failed) and the slowest. Kind names the operation (an API and its action), never a resource.
type ReadStat struct {
	Kind                         string
	Requests, Slow, Failed, Over int
	Slowest                      time.Duration
}

// ReadReporter is a source that counts its reads of the service behind it (Azure: every request to Azure), for
// Diagnostics to say when they are slow or failing and for a check of how often the source asks.
type ReadReporter interface {
	// ReadStats are the last hour's reads by kind, the most troubled first.
	ReadStats() []ReadStat
}

// SignInReporter is a source whose sign-in to its service can fail (Azure: the managed identity endpoint), for
// Diagnostics and the pages to say why its reads fail.
type SignInReporter interface {
	// SignInProblem is why the sign-in has failed lately, "" when it hasn't.
	SignInProblem() string
}
