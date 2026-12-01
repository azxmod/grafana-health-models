# Resource types: names and icons

How the graph's cards name an entity's resource type and which icon they draw for it, for Azure resources, AWS, GCP
and anything else, with the organization's own changes. Icons are the Unicons-style icons Grafana ships (170), which the panel inlines; uploaded icons
are not planned (the providers' icon sets allow diagrams and documentation, not a product).

## Today

- The package `pkg/engine/healthmodels/resourcetypes` holds the shipped catalogs, `azure.yaml`, `aws.yaml` and `gcp.yaml`
  in its `catalogs/` folder (embedded in the backend), the layers (`Effective`, `Diff`, `Changes`), `Build` (the
  effective catalogs as one `Set`) and `Lookup(type, set)`: the effective rows first (the type compared ignoring
  case), then the type's last segment as words ("…/publicIPAddresses" → "Public IP address") and no icon. Its JSON
  Schema is `plugin/schemas/resourcetypes-v1.json`.
- The graph frame has `resourceType` (the name) and `typeIcon` (a Grafana icon name, "" without one) next to the
  kind's `icon`. The card draws `typeIcon` when the panel has it inline, else the kind's icon as the portal names it
  (Resource, UserFlow, SystemComponent, Database, SQLDatabase) mapped to a few Unicons (`src/panel/icons.ts`), else the
  cube; roots and nested entities get the heart. Every icon a catalog may name is inline (all 170: the Unicons-style icons Grafana bundles, generated), so the panel and the images
  have it on first paint (a Jest test holds the two together). The model timeline's rows carry `meta.custom.typeIcon`
  the same way.
- The datasource reads the organization's changes from the app's operations (`appdata`, `TypeSet`) and builds the
  effective set for each graph query.
- Settings > Resource types (Admins) edits the catalogs: a tab each for Azure, AWS, GCP and Custom, Download, Upload
  and Reset, and an Icons tab with every icon.

## Design

### Catalogs and layers

A **catalog** is a list of resource types, each with a name and an icon, under a name: `azure`, `aws`, `gcp` (the
providers) and `custom` (the organization's own types). Each provider catalog has three layers:

| Layer | What | Changes how |
| --- | --- | --- |
| Shipped | the embedded YAML, the default | a plugin update |
| Your changes | the rows edited, added or hidden, one document per catalog in the operations | row edits, a YAML upload, Reset |
| Effective | the shipped rows with your changes on top, plus your added rows, hidden rows marked | what the cards use and what Download gives |

`custom` has no shipped layer: its effective rows are your rows.

**A type belongs to exactly one catalog, decided by the identifier's shape** (`CatalogOf`, mirrored in
`src/resourceTypes.ts`; both have the same test cases):

| Shape | Catalog |
| --- | --- |
| `Publisher.Service/type[/subtype]` (a dot in the first segment, before the first slash), e.g. `Microsoft.Web/sites`, `Datadog.Observability/monitors` | `azure` |
| `AWS::Service::Resource` | `aws` |
| `<service>.googleapis.com/<Type>` | `gcp` |
| anything else, e.g. `shop/basket`, `queue-worker` | `custom` |

So an organization's type written with a dot in its first segment, such as `contoso.shop/basket`, is ARM-shaped and
lands on Azure; `shop/basket` is the custom form. The rule is kept simple and said on the page and in the docs.

The catalogs are disjoint, so the lookup is one merged map over the effective rows with no precedence between
tabs. An unshipped provider type is an added row on its provider's tab. Save and Upload refuse a row whose type
belongs to another tab, with a hint naming the right one ("an Azure type: edit it on the Azure tab"); the file's
`name` must match the shape of every row. A hidden shipped row gets the fallback name and no icon.

Upgrades keep your changes on top of a newer shipped list: a row you edited keeps your name and icon even if the
shipped row changed; a change equal to the new shipped row drops out when read; a tombstone for a shipped row that
disappeared is dropped at read time, and an edited row whose shipped row disappeared stays as an added row. The next
save tidies the stored document.

### The file

The same format for the shipped files, Download and Upload, the custom models' conventions (`apiVersion`, `kind`, a
JSON Schema generated from the types, `check.sh` fails when it differs):

```yaml
apiVersion: healthmodels.azxmod.github.io/v1
kind: ResourceTypes
name: azure                 # the catalog: azure, aws, gcp or custom
types:
  - type: Microsoft.Web/sites
    name: App Service
    icon: cloud             # one of the inline Grafana icons (the schema's enum)
  - type: Microsoft.Cache/redisEnterprise
    hidden: true            # a shipped row hidden: the fallback name and the cube
```

`gcp.yaml` uses the Cloud Asset Inventory asset type names, `<service>.googleapis.com/<Type>`.

### Handling

- **Row by row** (the page): editing a shipped row writes that one row into your changes; the row shows `edited · Revert`
  (Revert puts the shipped name and icon back). Added rows show `added · Delete`. **Hide** on a shipped row writes a
  tombstone (`hidden: true`); the row stays grayed with Unhide. Shipped rows have no Delete. Nothing is saved until
  Save, which sends the effective rows and the backend stores the difference from shipped.
- **Download YAML** gives the effective catalog, hidden rows as tombstones, so uploading it back is a no-op.
  **Download my changes** gives only your rows (edited, added, hidden), ready for a pull request against the shipped
  file; once a change is shipped, your row equals the shipped one and drops out on its own.
- **Upload YAML** is the bulk path: it replaces your changes with the file's differences from shipped. Rows equal to a
  shipped row are dropped, rows that differ or are new are kept, `hidden: true` rows are kept as tombstones; rows missing
  from the file change nothing, since the shipped row still applies. The page shows a preview (how many renamed, added,
  hidden, dropped as equal; `POST …/upload?preview=1`) before Replace my changes. For `custom` the file's rows replace
  all rows.
- **Reset to shipped** drops the catalog's rows (provider tabs only).
- **Validation** on save and on upload, every problem listed with its row, nothing saved on a failure: the schema, the
  file's `name` is one of the four and matches the tab, every row's shape belongs to the tab, no duplicate types, icons
  from the inline set, type and name non-empty (a hidden row needs only `type`; custom rows can't be hidden; a hidden row needs a shipped type).
- **Who**: Grafana Admins write; everyone signed in reads. Each catalog has its own `lastChange` line ("2 rows",
  "uploaded", "reset"); a save that stores the rows it already has leaves it.

### Storage

One document per catalog in the operations, `catalogs.<name>`: `types` (your rows only: `type`, `name`, `icon`,
`hidden`), `lastChange`. A few KB at most, so it lives in the state's operations and moves with the rest when the
layout changes ([state-layout.md](state-layout.md): kind `catalog`). No icon bytes anywhere.

### Who uses a type

- The Azure source gives each entity its ARM type (`ResourceTyper`).
- The graph frame's `typeIcon` and the timeline rows' `meta.custom.typeIcon` are a Grafana icon name from the inline
  set. Icon precedence on a card: the entity's explicit icon (custom models), then the resource type's icon, then the
  portal kind's icon, then the cube. Roots and nested entities keep the heart.
- The datasource reads the changes through `appdata` as it reads the other operations (`GET operations`, cached for a
  minute) and builds the effective set with `resourcetypes.Build`.

### Pages

The Settings page (`settings`) is the resource types list under the page's top row, which has the search at the left and, at the right, the **Catalog** filter (`?catalog=azure|aws|gcp|custom`, Azure when absent) and the **Icons** button (`?icons=1`) that opens a drawer. Everyone reads; the backend refuses a change from anyone but an Admin:

```
Settings
 🔍 Search types                                                    Catalog [Azure ▾]  [Icons]  Clear
[+ Add a type]                      [Save] [Download YAML] [Download my changes] [Upload YAML]   [Reset to shipped]
Shipped 31 types, 2 changed by you.
Type                                 Name                 Icon
Microsoft.Web/sites                  [App Service      ]  [☁ cloud       ▾]   (hide)
Microsoft.Storage/storageAccounts    [Blob storage     ]  [🛢 database   ▾]   edited · Revert   (hide)
Microsoft.Cache/redisEnterprise      Redis cache          bolt                hidden · Unhide
Datadog.Observability/monitors       [Datadog monitor  ]  [📈 chart-line ▾]   added · Delete
                                                                              [+ Add a type]
                                                             [Save the Azure catalog]
Last change: 2 rows by admin, 2 Nov 10:14
```

- The search is in the page's filter row, like every list's. The toolbar is one row under it: Add a type (secondary) on the left, the buttons on the right (Save first, the downloads and
  Upload next, Reset to shipped apart, since it is destructive).
- The icon column is a searchable Select drawing each icon with its name; all rows share one options array.
- **Icons** (`?icons=1`): a drawer on the right with every icon in a grid with its name, a search by name, a click
  copies the name, the value of a YAML file's `icon` field ("Copied <name>" confirms); the list stays editable beside it.
- A type typed on a tab whose shape belongs to another shows the hint under the row and disables Save. The same rule,
  `catalogOf`, is in `src/resourceTypes.ts`.
- `Custom`: the same table from empty, every row editable and deletable (`Delete`, no mark), no Hide, no Reset.
- Upload: a file picker, the preview, Replace my changes; an invalid file lists its errors and changes nothing.
- Every tab stays mounted, so edits survive a switch of tab; Save is per tab.

### Code

- `pkg/engine/healthmodels/resourcetypes`: the catalog types and their validation (`catalog.go`, `CatalogOf`), the
  embedded shipped files (`catalogs/`), the layers and `Set` (`layers.go`), `Lookup` (`lookup.go`); no Azure imports.
  `cmd/schema` generates the JSON Schema (`check.sh`).
- `pkg/features/catalogs`: `GET resource-types` (every catalog: shipped, changes, effective, `lastChange`,
  and the icon names), `PUT resource-types/<name>` (rows), `POST resource-types/<name>/upload` (`?preview=1` answers
  the counts only), `DELETE resource-types/<name>` (reset), `GET resource-types/<name>.yaml` (`?changes=1` for your
  rows); `operations.catalogs`.
- `pkg/datasource/appdata` (`TypeSet`), `core` (`TypeIcon`), `graph`, `history`: the effective set, `typeIcon` on the
  graph frame and the timeline rows.
- `src/resourceTypes.ts` (the resources, `catalogOf`), `src/pages/Settings/ResourceTypes/` (`rows.ts` the pure edit
  logic, `CatalogPanel.tsx` a tab, `UploadYaml.tsx`, `Icons.tsx`, `ResourceTypesPage.tsx`), `src/panel/icons.ts` (the kinds' mapping, `iconShape`)
  and `src/panel/iconPaths.gen.ts` the inline icons.
- `cmd/icons` reads the SVGs in `@grafana/ui`'s bundle (`public/img/icons/unicons`, 189 files) and keeps the Unicons-style icons
  (copied from `@grafana/ui`, Apache-2.0, drawn by IconScout): `cmd/icons/skip.go` names the 23 files left out,
  Grafana's own drawings, third-party brand marks (Kubernetes, k6, Slack and the like) and Font Awesome's `vial`, whose
  licenses and trademarks differ, and a test holds that none reaches the outputs. An element or attribute the
  generator does not reproduce (opacity, a line, a root stroke) is an error naming the file, not a silent drop; an
  icon of several shapes is kept as markup, though no kept icon needs it now. It writes `src/panel/iconPaths.gen.ts`, `icons.gen.go` (`Icons`, the
  schema's enum) and `iconpaths.gen.go` (`IconPaths`, for the images); `check.sh` and mage run it, so a Grafana
  upgrade that adds icons fails the check until regenerated. A file that is one plain path on the 24 x 24 grid is kept
  as its path data, any other (several paths, strokes, another viewBox) as its elements, since joining paths is not
  exact when they overlap; four icons the graph used before (`heart-rate`, `exclamation`, `wrench`, `globe`) have no
  file in the bundle and are kept in `cmd/icons/extras.go`. The icons are inline, not fetched, because Grafana's `Icon`
  loads each SVG after the panel renders, and the Go images draw the same paths; the cost is about
  50 KB in the panel bundle.

## Open

- Whether a shipped catalog should also name a default signal template per type (discovery).
