// Command layoutcorpus turns the answer of a graph query into a corpus fixture for the layout score
// (pkg/engine/healthmodels/graphlayout/layoutscore): every name replaced by a neutral one, titles and labels keeping their
// length and order. It reads a file, calls nothing.
//
//	go run ./tools/layoutcorpus -in answer.json -name s01 -view page|dash [-label "<model name>"] \
//	    [-out pkg/engine/healthmodels/graphlayout/testdata/corpus]
//
// The answer is the body of POST /api/ds/query for one graph query (refId A; for the page: "parents": true, "nestingDepth": "1" and
// "expandNested": "all"; for the dashboard: "expandNested": "all"). -label is the model's own name on the page: only its
// length is kept. The fixture is written as <name>-<view>.json.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout/layoutscore"
)

func main() {
	in := flag.String("in", "", "the graph query's answer (required)")
	name := flag.String("name", "", "the shape's neutral name, e.g. s01 (required)")
	view := flag.String("view", "dash", "page or dash")
	label := flag.String("label", "", "the model's own name on the page (only its length is kept)")
	out := flag.String("out", "pkg/engine/healthmodels/graphlayout/testdata/corpus", "the corpus folder")
	flag.Parse()
	if *in == "" || *name == "" {
		flag.Usage()
		os.Exit(2)
	}
	raw, err := os.ReadFile(*in)
	if err != nil {
		fail(err)
	}
	f, err := layoutscore.Anonymize(raw, *name, *view, *label)
	if err != nil {
		fail(err)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fail(err)
	}
	path := filepath.Join(*out, fmt.Sprintf("%s-%s.json", *name, *view))
	if err := os.WriteFile(path, f.Marshal(), 0o644); err != nil {
		fail(err)
	}
	fmt.Println(path, len(f.Nodes), "cards", len(f.Edges), "links")
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
