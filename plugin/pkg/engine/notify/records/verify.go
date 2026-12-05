package records

import (
	"bytes"
	"fmt"
)

// VerifyFlushes is for tests: from then on every flush checks that the documents it left are the ones the records stand
// for, and panics when they are not, so a change that forgot to touch its record fails where it is made. A package
// that tests code which changes records calls it from its TestMain.
func VerifyFlushes() {
	verifyFlush = func(s *Records) {
		want, err := s.desired()
		if err != nil {
			panic(err)
		}
		for kind, docs := range want {
			if len(docs) != len(s.snap[kind]) {
				panic(fmt.Sprintf("the %s documents written (%d) are not the records (%d): a change forgot to touch its record", kind, len(s.snap[kind]), len(docs)))
			}
			for key, b := range docs {
				if !bytes.Equal(b, s.snap[kind][key]) {
					panic(fmt.Sprintf("the %s document %q written is not the record: a change forgot to touch it", kind, key))
				}
			}
		}
	}
}
