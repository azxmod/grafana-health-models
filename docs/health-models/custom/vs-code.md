# Edit in VS Code

VS Code can check a model file while you type. It completes field names, shows each field's description when you
hover, lists the allowed values and underlines mistakes.

## Set it up

1. Install the extension **YAML** by Red Hat (`redhat.vscode-yaml`). The repository recommends it, so VS Code offers
   it when you open the folder.
2. Connect your file to the schema in one of two ways:
   - In the repository, every `.yaml` file in `stack/models/custom/` and its subfolders is connected already.
   - Anywhere else, make this the file's first line, with the path or address of the schema:

     ```yaml
     # yaml-language-server: $schema=<path or URL>/healthmodel-v1.json
     ```

The schema is `plugin/schemas/healthmodel-v1.json` in the repository. The example models have the first line
already, with a relative path.

## What the schema checks

The schema catches most mistakes as you type:

- unknown fields and missing required fields;
- values that aren't allowed, such as an unknown operator;
- a health objective above 0 and at most 100;
- the thresholds that each roll-up rule needs;
- the form of names and durations;
- a signal without a datasource, a query or a rule.

Some checks need the loaded model, so only Grafana makes them when it loads the file. See
[Find mistakes in a file](write-a-model.md#find-mistakes-in-a-file).

## For developers

The schema and the [field reference](reference.md) are generated from the parser's types. Don't edit them. To change
a description, edit the generator in `pkg/engine/sources/custom/cmd/schema` and run
`go run ./pkg/engine/sources/custom/cmd/schema` in `plugin/`.
