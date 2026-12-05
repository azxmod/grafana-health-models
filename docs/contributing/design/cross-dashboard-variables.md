# Cross-dashboard variables (trial)

Findings from a trial on Grafana 13.3.0 (public preview, feature toggle `grafana.dashboardGlobalVariables`) and 13.2.4.
No product code changed; the installed dashboards stay self-contained.

## What Grafana does

- A variable is defined once (Dashboards > Variables) and scoped Global (the organization) or to a folder.
- A dashboard picks variables in edit mode: Add > Variable > "Global or folder variable", one by one or "All global" / "All folder".
- The reference is **not** in the v2 spec. `spec.variables` stays empty (or keeps the dashboard's own). The dashboard's
  metadata carries it as an annotation:

```json
"annotations": {
  "grafana.app/useCrossDashboardVariables": "{\"global\":[\"gtest\"],\"folder\":[\"ds\",\"model\"]}"
}
```

  The value is a JSON string of variable names. Grafana adds `grafana.app/saved-from-ui` as well.
- The variables show up in the dashboard's control bar and answer to `${ds}` and `${model}` as usual (checked: a
  dashboard with only the annotation drew the graph for `example-shop`).
- With local variables of the same names in `spec.variables` plus the annotation, the controls appear once and the
  dashboard works.

## The API

Group `dashboard.grafana.app`, version `v2beta1` only, kind `Variable`, resource `variables`
(`/apis/dashboard.grafana.app/v2beta1/namespaces/default/variables`; verbs create, update, patch, delete, list, watch).

- `spec` is the v2 variable kind: `{"kind": "DatasourceVariable" | "QueryVariable" | "TextVariable" | …, "spec": {…}}`,
  identical to an entry of a dashboard's `spec.variables` (our `ds` and `model` copy over unchanged).
- Scope is the `grafana.app/folder` annotation (absent: global).
- `metadata.name` is fixed by the server: `<spec.name>--<folder uid>` for a folder variable (`ds--azxmod-healthmodels-datasource`),
  `<spec.name>` for a global one. A POST without a name gets it; a wrong one is a 400 that says what it expects.
- Actions: `variables:read|create|write|delete` (fixed roles `fixed:variables:reader` / `writer`). An org Admin user
  can use the API; a service account with role Viewer or Editor gets 403 on list and create.
  A service account's Admin role also got 403 in the trial; so the permissions the app's managed service account
  needs (`iam.permissions` in `plugin.json`) are unverified. The custom roles API isn't in OSS, so a role with only
  these actions couldn't be tried.
- Toggle off: the whole API answers 403 "global dashboard variables feature is not enabled".

## A dashboard that references them, toggle off or on 13.2

Both loaded without an error and **silently dropped the variables**: no controls, `${ds}` and `${model}` stay
unresolved and the panels show "No data". The annotation survives and works again when the toggle is on. Nothing falls
back to a default. 13.2.4 started on the 13.3 database without trouble (the trial's only check of that).

## The Foundation SDK

`dashboardv2` (v0.0.21) has no such reference: it models the spec, and the reference lives in `metadata.annotations`.
The app already writes metadata annotations itself (`install.Dashboards`: folder, hash, manager), so setting
`grafana.app/useCrossDashboardVariables` there needs no SDK support.

## Recommendation

Not worth it yet; keep the dashboards self-contained.

- A dashboard that only references shared variables breaks on 13.2 and without the toggle, which is most Grafanas.
- Local variables plus the annotation would work everywhere, but gain nothing: the dashboards would still define
  `ds` and `model`, and nothing tells which definition wins.
- The API is v2beta1 only, public preview ("breaking changes might occur"), and the app's permission isn't proven.

If people ask for it: an opt-in the app offers only when the toggle is on (`/api/frontend/settings`) and the API
answers, creating folder variables `ds` and `model` (the specs in `plugin/dashboards/main.go`) in the folder with the
managed service account, for people's own dashboards that use the library panels. First verify the managed service
account's permissions, then revisit when the feature leaves preview.
