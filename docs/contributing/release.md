# Release

This page is for maintainers. It shows how to cut a release of AzX Health Models, what a release contains and how to
install it.

## What a release contains

Pushing a tag `v<version>` runs the workflow `.github/workflows/release.yml`. It makes one GitHub release with:

| File | What |
| --- | --- |
| `azxmod-healthmodels-app-<version>.zip` | The plugin: the app, the nested datasource and the graph panel, with the backends for Linux (amd64, arm64, arm), Windows and macOS. Signed when the repository has a signing token, see [Sign the plugin](#sign-the-plugin). |
| `azxmod-healthmodels-app-<version>.zip.sha256`, `.sha1` | The checksums of the ZIP. |
| `azx-health-models-teams-kit-<version>.zip` | The Teams app manifest, the icons and `teams-app/build.sh`, to build the Teams app package manually. |
| `healthmodel-v1.json`, `resourcetypes-v1.json` | The JSON Schemas of the custom model files and the resource type catalogs. |
| `settings-v1.json`, `settings-api-v1.json`, `custom-models-api-v1.json` | The JSON Schema of the settings file and the OpenAPI descriptions of the settings API and the custom models API. |

The release notes are the version's section in `CHANGELOG.md`.

## Cut a release

1. Describe the changes under `## [Unreleased]` in `CHANGELOG.md`.
2. Run `scripts/release/bump.sh <version>`, for example `1.3.0`. It sets the version in `plugin/package.json` and in
   the Teams app's manifest, and moves Unreleased to `## [<version>] - <date>`; it refuses when Unreleased is empty.
   Add `--teams-app` when the Teams app changed: it adds a line under **Changed** in the notes.
3. Run `./scripts/dev/check.sh`.
4. Commit, merge to `main` and tag: `git tag v<version>` and `git push origin v<version>`.
5. Watch the **Release** workflow. It fails before it builds anything when the tagged commit isn't on `main`, or when
   the tag, `plugin/package.json`, the `plugin.json` files, the Teams manifest and `CHANGELOG.md` don't agree:
   `scripts/release/check.sh <version>` shows the same message locally.

The workflow is one job: it checks the version, builds, packages and creates the release from its own
workspace, so it needs no artifact storage. It creates the release once everything is built. A
failed run publishes nothing for the release; tag again after the fix.

To try the workflow without publishing, run it from the **Actions** tab (**Run workflow**). A dry run builds,
packages and validates everything, uses the Unreleased notes and publishes nothing.

## Sign the plugin

A release is signed only when the repository has the secret `GRAFANA_ACCESS_POLICY_TOKEN`. Without it, the workflow
publishes the ZIP unsigned and says so in the release notes.

To sign:

1. Create an access policy token in Grafana Cloud with the scope `plugins:write`
   ([Sign a plugin](https://grafana.com/developers/plugin-tools/publish-a-plugin/sign-a-plugin)).
2. Add it as the repository secret `GRAFANA_ACCESS_POLICY_TOKEN`.

The signature is the community signature, valid on every Grafana. To sign as a private plugin instead, also add the
repository variable `GRAFANA_SIGN_ROOT_URLS`: the root URLs of your Grafana instances, comma-separated. A private
signature is valid for them only.

## Test a release

Cut a release candidate first, and delete it afterwards.

1. Run `scripts/release/bump.sh 1.3.0-rc.1`, commit, merge to `main` and tag `v1.3.0-rc.1`. A tag with `-rc.N`,
   `-beta.N` or `-alpha.N` makes a GitHub pre-release and doesn't move `latest`. For a pre-release, `bump.sh` sets the
   versions and leaves `CHANGELOG.md` alone: the notes are the Unreleased section.
2. Install the ZIP on a clean Grafana 13.3 ([Install the plugin](#install-the-plugin), then [the full install](../install/your-own-grafana.md)) and check the plugin loads.
3. Delete the release and its tag: `gh release delete v1.3.0-rc.1 --cleanup-tag --yes`.
4. Bump the version again for the real release. The test leaves nothing behind.

## Install the plugin

The release's ZIP is unsigned unless its notes say otherwise. An unsigned plugin loads when you allow it:

```ini
[plugins]
allow_loading_unsigned_plugins = azxmod-healthmodels-app,azxmod-healthmodels-datasource,azxmod-healthmodels-panel
```

In the environment, set `GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS` to the same list.

1. Download the ZIP from the release.
2. Install it with Grafana's CLI, then restart Grafana:

   ```sh
   grafana cli --pluginUrl https://github.com/azxmod/grafana-health-models/releases/download/v<version>/azxmod-healthmodels-app-<version>.zip plugins install azxmod-healthmodels-app
   ```

   Or unzip it into Grafana's plugins folder, so that `azxmod-healthmodels-app/plugin.json` is in it.

3. Enable the app and set it up: see [Install on your own Grafana](../install/your-own-grafana.md#4-enable-the-app).

A signed ZIP needs no setting when its signature fits your Grafana.

## The Teams app

A release whose notes say the Teams app changed needs a new Teams app package. Unzip the kit and run
`teams-app/build.sh <bot app ID>`: see [the Teams app](../../teams-app/README.md).

For developers: `scripts/release/` has the scripts (`bump.sh`, `check.sh`, `package.sh`) the workflow runs.
