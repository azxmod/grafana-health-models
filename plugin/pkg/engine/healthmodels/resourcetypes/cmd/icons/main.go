// Command icons writes the icons the panel draws inline and the names a resource type catalog may use, from the
// SVGs Grafana bundles (@grafana/ui, public/img/icons/unicons): src/panel/iconPaths.gen.ts and
// pkg/engine/healthmodels/resourcetypes/icons.gen.go (the names) and iconpaths.gen.go (the path data, for the images). Run from plugin/: go run ./pkg/engine/healthmodels/resourcetypes/cmd/icons
// (mage runs it before the backend builds, check.sh checks both files are current, so a Grafana upgrade that adds
// icons fails the check until regenerated).
//
// An icon that is one plain path on the 24 x 24 grid becomes its path data (ICON_PATHS). Any other (several paths,
// strokes, transforms, another viewBox) keeps its elements, re-written with the attributes that draw (ICON_SHAPES),
// since joining several paths into one is not exact when they overlap. A few icons the graph draws that the bundle
// has no file for are kept in extras.go. skip.go lists what is left out: only the Unicons set is offered.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
)

const defaultSrc = "node_modules/@grafana/ui/dist/public/img/icons/unicons"

func main() {
	src := flag.String("src", defaultSrc, "the folder of Grafana's SVG icons")
	tsOut := flag.String("ts", "src/panel/iconPaths.gen.ts", "the TypeScript file")
	goOut := flag.String("go", "pkg/engine/healthmodels/resourcetypes/icons.gen.go", "the Go file")
	pathsOut := flag.String("paths", "pkg/engine/healthmodels/resourcetypes/iconpaths.gen.go", "the Go file with the path data")
	flag.Parse()
	if err := run(*src, *tsOut, *goOut, *pathsOut); err != nil {
		fmt.Fprintln(os.Stderr, "icons:", err)
		os.Exit(1)
	}
}

func run(src, tsOut, goOut, pathsOut string) error {
	icons, err := read(src)
	if err != nil {
		return err
	}
	if err := write(tsOut, renderTS(icons)); err != nil {
		return err
	}
	if err := write(goOut, renderGo(icons)); err != nil {
		return err
	}
	return write(pathsOut, renderGoPaths(icons))
}

func write(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	return os.WriteFile(path, data, 0o644)
}

// icon is one SVG: Path is set for a plain path, else Markup (the elements inside the svg) with its ViewBox.
type icon struct {
	Name    string
	Path    string
	ViewBox string
	Markup  string
}
