//go:build dbintegration

package state

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// The store, lease and fence tests against a server: AZXMOD_TEST_POSTGRES and AZXMOD_TEST_MYSQL are
// "host:port/database/user/password" of an empty database (docs/contributing/design/database.md).
//
//	go test -tags dbintegration -run TestOnServers ./pkg/engine/state
func TestOnServers(t *testing.T) {
	for _, s := range []struct {
		name string
		e    db.Engine
		env  string
	}{{"postgres", db.PostgreSQL, "AZXMOD_TEST_POSTGRES"}, {"mysql", db.MySQL, "AZXMOD_TEST_MYSQL"}} {
		t.Run(s.name, func(t *testing.T) {
			savedDB, savedCases := testDB, backendCases
			t.Cleanup(func() { testDB, backendCases = savedDB, savedCases })
			// Every test starts on empty tables (Server empties them)
			testDB = func(t testing.TB) *db.DB { return statetest.Server(t, s.e, s.env) }
			backendCases = []backendCase{{s.name, func(t *testing.T) Source { return Use(testDB(t)) }}}
			for name, f := range map[string]func(*testing.T){
				"OneWriterTheOtherTakesOver":  TestOneWriterTheOtherTakesOver,
				"EveryWriteRaisesTheRevision": TestEveryWriteRaisesTheRevision,
				"SavesOfDifferentDocuments":   TestSavesOfDifferentDocumentsBothLand,
				"TwoSavesOneConflicts":        TestTwoSavesFromOneRevisionOneConflicts,
				"StaleReadConflicts":          TestASaveFromAnotherStoresStaleReadConflictsInTheDatabase,
				"SaveAcrossAHandover":         TestASaveAcrossAHandoverNeverLosesAWrite,
				"BatchWithAStaleRevision":     TestABatchWithOneStaleRevisionWritesNothing,
				"KeysRoundTrip":               TestKeysWithSlashesAndLongKeysRoundTrip,
				"LateDatabase":                TestADatabaseThatOpensLaterIsUsedOnceItDoes,
				"HolderRenews":                TestTheHolderRenewsAndTheOtherWaits,
				"CrashedHolder":               TestACrashedHolderIsTakenOverOnceItsLeaseExpires,
				"FenceInTheTransaction":       TestAWriteWithoutTheLeaseWritesNothing,
				"TwoContenders":               TestTwoContendersForTheLeaseOneWins,
				"OwnLease":                    TestTheOwnLeaseIsRenewedAndReleasedOnlyByItsHolder,
				"RetakeAfterLoss":             TestAStoreThatLostTheLeaseTakesItBackOnceTheOtherStopsRenewing,
				"ClockAhead":                  TestAHolderWhoseClockIsAheadIsNotTakenOver,
				"HookFindsLeaseGone":          TestAHookThatFindsTheLeaseGoneEndsTheTake,
				"LongExpiredLease":            TestALongExpiredLeaseIsTakenAtOnce,
				"FailedReadAtTheTake":         TestAFailedReadAtTheTakeLetsTheLockGoAndRetries,
				"ReadsAgainAfterConflict":     TestAStoreReadsAgainAfterAConflictOrAnUnclearCommit,
				"NonHolderReads":              TestANonHolderReadsFreshDocumentsAndThrottlesTheTable,
				"Tables":                      TestTheKindsAreInTablesOfTheirOwn,
				"KindsHaveGenerations":        TestEveryKindHasItsTableAndItsGeneration,
				"WritesRaiseGenerations":      TestAWriteRaisesTheGenerationOfItsKindsOnly,
				"ReplicaReloadsChangedKinds":  TestAReplicaReloadsOnlyTheKindsThatChanged,
				"ReplicaFirstLoadFailed":      TestAReplicaThatCouldNotLoadReadsEverythingOnceItCan,
				"RevisionsNeverRepeat":        TestARevisionIsNeverUsedTwice,
			} {
				t.Run(name, f)
			}
		})
	}
}
