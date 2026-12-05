# Diagnostics

The Diagnostics page ([user page](../../administration/diagnostics.md)) lists what AzX Health Models sees is wrong or odd. It is facts
(what was seen, where, since when, how often), not judgements, in three areas: Plugin, Models (the model itself, no owner, a team without a channel) and Entities (an entity's health: Unknown, flapping). The page has a second tab, Open cards (`GET cards`, `pkg/features/diagnostics/cards.go`): every card still open in a channel, one row per card, a click opens the alert drawer.

## How the lines are made

The backend resource `GET diagnostics[?model=<id>]` (`pkg/features/diagnostics`) computes the lines on each read from
what the app already has. Nothing is stored. It reads:

- the models' status (the datasource's `modelStatus` query as the app's service account: names, IDs, errors and the
  custom model files that don't validate, as rows without an ID). For one model (`?model=`) the cheap `modelList`
  query gives the name, unless the status is still kept;
- the operations (owners, subscriptions, the teams' destinations) through `ownership.ProblemsOf`, the one rule the
  model page also uses;
- the connections (the bot's sign-in, which is the Configuration page's last check when it is under 5 minutes old, so a
  read doesn't ask Entra; the state key; the Grafana address), the render ring (`rendering.Stats`) and the
  last delivery per team (`notify` records);
- the plugin's database: `db.Flapping` (transitions per entity after a time: first, last and count, through the index on
  `occurred_at` of migration 0005, which SQLite is told to use), `db.OldestHistory`, the entities as last
  seen, read once per model and the last state of each entity and signal (`LastStates`, `LastSignalStates`);
- the recorder's failing models (`recorder.Failing`: the first failure of the rounds in a row, the count, the last error).

The history tables hold the transitions of Azure Monitor health models (the recorder) and of custom models (the
evaluator), so one query serves both.

## Rules

- Who sees what: everyone who can use the plugin gets the Models lines; Editors and Admins also get Plugin,
  which carry connection errors. `restricted` in the reply says the others were left out. With `?model=`
  the reply has that model's lines only (the model page's box).
- An entity counts only when the record saw it within 10 minutes, so entities that left a model never show.
- Unknown counts after 30 minutes. Flapping uses a one-hour window and `jsonData.flappingChanges` (default 6, 2 or
  more; provisioning sends the value as text, the parser accepts both).
- A line has a `link`: a kind and an ID (`model`, `model-settings`, `team`, `connections`); the frontend makes the
  address, so the backend knows no routes.
- Model IDs stay opaque; names come from the status rows (or the list), and an unlisted model shows its ID.
- The reply and the models' status are kept 30 seconds (one read at a time, the Viewers' and the Editors' replies apart):
  the page and every open drawer ask, and a read signs in nowhere and queries every model once.
- The error text of a model, a definition or a source is for Editors and Admins; a Viewer's line says what is wrong
  and to ask them. It can name hosts and files.
- Without a database (or with one whose settings were refused) the lines that need none are still made.
- A status read that fails is a `problems` entry in the reply, not an error of the resource.

## Where it lives

The page is a menu entry under the app (`plugin.json` includes), like Settings: the header with its icon and name, one
HomeBox with the filters. The Observability landing page draws a card per child of the section and none for the app's
sub-pages, so the app adds two cards through the link extension point
`grafana/dynamic/nav-landing-page/nav-id-observability/cards/v1` (`extensions.addedLinks` in `plugin.json`, `addLink` in
`module.tsx`).
