import React from 'react';
import { Navigate, Route, Routes } from 'react-router-dom';
import { AppRootProps } from '@grafana/data';

import { APP_BASE } from '../routes';
import { AcknowledgePage } from './Acknowledge/Acknowledge';
import { AlertsPage } from './Alerts/AlertsPage';
import { AllModelsPage } from './AllModels/AllModels';
import { DiagnosticsPage } from './Diagnostics/DiagnosticsPage';
import { HealthModelsPage } from './HealthModels/HealthModels';
import { ModelPage } from './Models/ModelPage';
import { MaintenancePage } from './Maintenance/Maintenance';
import { MutePage } from './Mute/Mute';
import { ResolvePage } from './Resolve/Resolve';
import { SettingsPage } from './Settings/Settings';

/**
 * The app's pages under /a/azxmod-healthmodels-app: Commitments (the app's own page), Models, Alerts, Maintenance and
 * Settings, the only entry under the app in Grafana's menu. Every page is built by components/AppFrame: the app's title, the
 * page tabs (AppTabs), the toolbar and a HomeBox; the views of a page are a ViewSwitch (`?tab=`).
 *  - Commitments (HealthModels/, the root): the models with a commitment, filtered by Team (My teams, All,
 *    one team; remembered per viewer), Tenant, Type and State. A click on a row opens the model's page.
 *  - Alerts (Alerts/, alerts): the views Firing and History (`?tab=history`) of the models' alerts, the filters Team, Severity, Model and Entity (`?model=`, `?entity=`), a row opens the alert's drawer (`?alert=`).
 *  - Models (AllModels/, models): the views All (the default) and Favorites (`?tab=favorites`; Favorites: the starred models, each row with the Default toggle; every row has the star), the models of the view in the root page's rows, worst state first, with the same
 *    filters. A click on a row opens the model's page (ModelPage, `models/<model ID>`, `?tab=commitments|maintenance|alerts|settings`, the Graph first with none, `&entity=` on it, `&from=` the way through the context): the graph with its context, the commitments, the maintenance windows, the alerts, and the settings: the owner (Take it, Release, Set owner for Grafana Admins), the notifications and the teams (a row per team). Every box shows its last change (who,
 *    when, what) when it has one.
 *  - Maintenance (Maintenance/, Editors and Admins): the tabs Scheduled and Past (?tab=past), the Team filter, and the shared
 *    drawer (components/maintenance) to schedule and edit; ?schedule=1&model=<id>&entity=<name> opens it filled in.
 *  - Settings (Settings/, everyone reads, Admins change; the plugin's own settings are Grafana's plugin page,
 *    components/AppConfig): the tabs Teams (the default: every Grafana team with its channel, what it owns, its
 *    subscriptions and its last change, Teams/TeamRows; the name opens Models filtered to the team; a team's settings
 *    are a drawer over it, TeamDrawer, `?team=<team ID>`, the row's cog, `teamSettingsUrl`: the Channel first, the
 *    Contact point, the Models (owned, acts on, follows), the Default model) and Resource types
 *    (`?tab=resource-types`: the names and icons of the graph's cards, one catalog at a time, chosen with the Catalog
 *    filter, `?catalog=`; Download, Upload YAML and Reset to shipped; an Icons button opens a drawer of the icons,
 *    `?icons=1`).
 *  - Diagnostics (Diagnostics/): what the app sees is wrong or odd, as lines of facts in three areas (Plugin,
 *    Models, Entities), the view switch All | Plugin | Models | Entities (?area=) and the filter ?model=.
 *  - Mute (Mute/), Resolve (Resolve/: resolve?c=<token>, the card's Resolve link) and Acknowledge (Acknowledge/), the
 *    pages the alert card's buttons open (not in the menu). They read and act through the resource client (`src/resource.ts`) on the app's mute
 *    and the datasource's acknowledge resources, which answer JSON: Grafana serves resource responses sandboxed (a form
 *    there can't submit, scripts don't run), and only its frontend rotates a session.
 * Unknown paths go to the root. The plugin's configuration page (Grafana's plugin
 * page, plugin settings only) is components/AppConfig. A change of plugin.json's pages needs a Grafana restart.
 */
export function App(_: AppRootProps) {
  return (
    <Routes>
      <Route index element={<HealthModelsPage />} />
      <Route path="mute" element={<MutePage />} />
      <Route path="resolve" element={<ResolvePage />} />
      <Route path="models" element={<AllModelsPage />} />
      <Route path="models/*" element={<ModelPage />} />
      <Route path="alerts" element={<AlertsPage />} />
      <Route path="maintenance" element={<MaintenancePage />} />
      <Route path="diagnostics" element={<DiagnosticsPage />} />
      <Route path="acknowledge" element={<AcknowledgePage />} />
      <Route path="settings" element={<SettingsPage />} />
      <Route path="*" element={<Navigate to={APP_BASE} replace />} />
    </Routes>
  );
}

export default App;
