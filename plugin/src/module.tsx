import React, { Suspense, lazy } from 'react';
import { AppPlugin, AppRootProps } from '@grafana/data';
import { LoadingPlaceholder } from '@grafana/ui';
import type { AppConfigProps } from './components/AppConfig/AppConfig';
import { APP_PAGE_URLS } from './routes';
import { AppSettings, getDashboardStatus } from './settings';

const LANDING_CARDS = 'grafana/dynamic/nav-landing-page/nav-id-observability/cards/v1';

const LazyAppConfig = lazy(() => import('./components/AppConfig/AppConfig'));
const LazyApp = lazy(() => import('./pages/App'));

const App = (props: AppRootProps<AppSettings>) => (
  <Suspense fallback={<LoadingPlaceholder text="" />}>
    <LazyApp {...props} />
  </Suspense>
);

const AppConfig = (props: AppConfigProps) => (
  <Suspense fallback={<LoadingPlaceholder text="" />}>
    <LazyAppConfig {...props} />
  </Suspense>
);

// Starts the app's backend, which installs the app's dashboards (see getDashboardStatus)
void getDashboardStatus();

// The app brings the datasource and panel (nested plugins), holds their settings and has its own pages (src/pages).
export const plugin = new AppPlugin<AppSettings>()
  .setRootPage(App)
  .addConfigPage({
    title: 'Configuration',
    icon: 'cog',
    body: AppConfig,
    id: 'configuration',
  })
  // Cards for Settings and Diagnostics on the Observability section's landing page, which draws a card per child of
  // the section and none for the app's own sub-pages; they are the plugin.json's addedLinks of the same titles
  .addLink({
    title: 'AzX Health Models: Settings',
    description: "Teams' channels and subscriptions, and the names and icons of the resource types.",
    targets: [LANDING_CARDS],
    path: APP_PAGE_URLS.settings,
  })
  .addLink({
    title: 'AzX Health Models: Diagnostics',
    description: 'What AzX Health Models finds wrong or odd: its database, its integrations and the models.',
    targets: [LANDING_CARDS],
    path: APP_PAGE_URLS.diagnostics,
  });
