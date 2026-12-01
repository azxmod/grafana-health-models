//go:build mage
// +build mage

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"

	sdk "github.com/grafana/grafana-plugin-sdk-go/build"
)

// Two backends: the app's (src/plugin.json, pkg/cmd/app, into dist/) and the nested datasource's
// (src/datasource/plugin.json, pkg/cmd/datasource, into dist/datasource/). The SDK's build targets build one
// plugin, chosen by the before-build callback, so each target runs the SDK's build once per plugin.
var backends = []sdk.Config{
	{PluginJSONPath: "src", RootPackagePath: "./pkg/cmd/app", OutputBinaryPath: "dist"},
	{PluginJSONPath: "src/datasource", RootPackagePath: "./pkg/cmd/datasource", OutputBinaryPath: "dist/datasource"},
}

var platforms = [][2]string{
	{"linux", "amd64"}, {"linux", "arm64"}, {"linux", "arm"}, {"windows", "amd64"}, {"darwin", "amd64"}, {"darwin", "arm64"},
}

// schema writes the custom health model files' JSON Schema (plugin/schemas/), the resource type catalogs' and the field reference
// (docs/health-models/custom/reference.md), which the repo commits, after the icons (the Go list and src/panel/iconPaths.gen.ts).
// It runs once per mage invocation, with absolute paths from the Magefile's directory.
func schema() error {
	schemaOnce.Do(func() {
		_, file, _, _ := runtime.Caller(0)
		dir := filepath.Dir(file)
		root := filepath.Dir(dir)
		// the icons (src/panel/iconPaths.gen.ts, icons.gen.go) come from Grafana's bundle in node_modules, and the
		// resource types schema lists them; a build without node_modules uses the committed files
		if _, err := os.Stat(filepath.Join(dir, "node_modules", "@grafana", "ui")); err == nil {
			schemaErr = sh.RunV("go", "-C", dir, "run", "./pkg/engine/healthmodels/resourcetypes/cmd/icons")
		}
		if schemaErr == nil {
			schemaErr = sh.RunV("go", "-C", dir, "run", "./pkg/engine/sources/custom/cmd/schema",
				"-o", filepath.Join(dir, "schemas", "healthmodel-v1.json"),
				"-doc", filepath.Join(root, "docs", "health-models", "custom", "reference.md"),
				"-openapi", filepath.Join(dir, "schemas", "custom-models-api-v1.json"))
		}
		if schemaErr == nil {
			schemaErr = sh.RunV("go", "-C", dir, "run", "./pkg/engine/healthmodels/resourcetypes/cmd/schema",
				"-o", filepath.Join(dir, "schemas", "resourcetypes-v1.json"))
		}
		if schemaErr == nil {
			schemaErr = sh.RunV("go", "-C", dir, "run", "./pkg/engine/settingsfile/cmd/schema",
				"-o", filepath.Join(dir, "schemas", "settings-v1.json"))
		}
		if schemaErr == nil {
			schemaErr = sh.RunV("go", "-C", dir, "run", "./pkg/engine/settingsfile/cmd/openapi",
				"-o", filepath.Join(dir, "schemas", "settings-api-v1.json"))
		}
	})
	return schemaErr
}

var (
	schemaOnce sync.Once
	schemaErr  error
)

func buildFor(os, arch string) error {
	if err := schema(); err != nil {
		return err
	}
	for _, b := range backends {
		b := b
		if err := sdk.SetBeforeBuildCallback(func(cfg sdk.Config) (sdk.Config, error) {
			cfg.PluginJSONPath, cfg.RootPackagePath, cfg.OutputBinaryPath = b.PluginJSONPath, b.RootPackagePath, b.OutputBinaryPath
			return cfg, nil
		}); err != nil {
			return err
		}
		if err := (sdk.Build{}).Custom(os, arch); err != nil {
			return fmt.Errorf("%s for %s/%s: %w", b.PluginJSONPath, os, arch, err)
		}
	}
	return nil
}

// Build is a namespace.
type Build mg.Namespace

// All builds both backends for every supported platform.
func (Build) All() error {
	for _, p := range platforms {
		if err := buildFor(p[0], p[1]); err != nil {
			return err
		}
	}
	return nil
}

// LinuxARM64 builds both backends for Linux on ARM64 (Docker on Apple silicon).
func (Build) LinuxARM64() error { return buildFor("linux", "arm64") }

// Linux builds both backends for Linux on AMD64.
func (Build) Linux() error { return buildFor("linux", "amd64") }

// Backend builds both backends for the current platform.
func (Build) Backend() error { return buildFor(runtime.GOOS, runtime.GOARCH) }

// Test runs the backend tests.
func Test() error { return sh.RunV("go", "test", "./pkg/...") }

// Default builds every platform.
var Default = Build.All
