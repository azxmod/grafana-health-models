import React from 'react';
import { PluginPage } from '@grafana/runtime';
import { RefreshPicker, Stack, Text } from '@grafana/ui';

import { appPageNav, Crumb, AppTabs, DashboardButton, DiagnosticsTabs, SettingsButton, SettingsTabs } from './AppNav';
import { AppPage } from '../routes';
import { APP_ID } from '../settings';
import { NoDatabaseBanner } from './NoDatabaseBanner';
import { REFRESH_INTERVALS, useRefresh } from '../pages/Models/useModelRows';

interface Props {
  /** The current page: its tab is active (Settings has its own header). */
  page?: AppPage;
  /** On Settings: the open view, which is the page's tab. */
  settingsTab?: 'teams' | 'resource-types' | 'tenants';
  /** On Diagnostics: the open view, which is the page's tab. */
  diagnosticsTab?: 'diagnostics' | 'rendering';
  /** Names a page that is not one of them (Mute, Resolve, Acknowledge). */
  name?: string;
  /** The page's Refresh button (the pages with data); the others have none. */
  refresh?: { state: ReturnType<typeof useRefresh>; loading: boolean };
  /** The Dashboard button's address (list pages: useDashboardLink); a page without one has no button. */
  dashboard?: string;
  /** Buttons left of Refresh (a model page's Copy link). */
  beforeRefresh?: React.ReactNode;
  /** More buttons (Maintenance's Schedule maintenance). */
  actions?: React.ReactNode;
  /** A page of one thing (a model): its title in place of the app's logo and name, and the steps above it in the breadcrumb (`back`: the list it belongs to, the models it was reached through). */
  title?: React.ReactNode;
  back?: Crumb[];
  /** A model's page leaves the app-wide Settings button out (the model has its own Settings tab). */
  noSettings?: boolean;
  children: React.ReactNode;
}

/**
 * The frame of every app page (Settings has its own header: its cog, its name and its tabs), so the pages differ only in what is in them: the app's logo and name as the title, the
 * page tabs under it (Commitments, Models, Alerts, Maintenance: `AppTabs`), the toolbar at the top
 * right (the same on every page: Dashboards, Settings, Refresh where the page has data, the page's own buttons; every
 * toolbar button is 32 px) and the content in a column with one gap. The content is a HomeBox, whose top row (a view
 * switch or a sentence at the left, the filters at the right) has one height everywhere.
 */
export function AppFrame({
  page,
  settingsTab,
  diagnosticsTab,
  name,
  refresh,
  dashboard,
  beforeRefresh,
  actions,
  title,
  back,
  noSettings,
  children,
}: Props) {
  if (page === 'settings' || page === 'diagnostics') {
    // Settings and Diagnostics have their own header, as a menu entry has: the icon and the name; Settings has its views as tabs
    return (
      <PluginPage pageNav={appPageNav({ page })}>
        <Stack direction="column" gap={2}>
          <NoDatabaseBanner />
          {page === 'settings' && <SettingsTabs tab={settingsTab ?? 'teams'} />}
          {page === 'diagnostics' && <DiagnosticsTabs tab={diagnosticsTab ?? 'diagnostics'} />}
          {children}
        </Stack>
      </PluginPage>
    );
  }
  return (
    <PluginPage
      pageNav={appPageNav({ page, name, crumbs: back })}
      renderTitle={() =>
        title ?? (
          <Stack gap={1.5} alignItems="center">
            <img src={`/public/plugins/${APP_ID}/img/logo.svg`} alt="" width={32} height={32} />
            <Text element="h1" variant="h1">
              AzX Health Models
            </Text>
          </Stack>
        )
      }
      actions={
        <Stack gap={1} wrap="nowrap" alignItems="center">
          {dashboard && <DashboardButton href={dashboard} />}
          {!noSettings && <SettingsButton />}
          {beforeRefresh}
          {refresh && (
            <RefreshPicker
              text="Refresh"
              isOnCanvas
              value={refresh.state.interval === 'off' ? '' : refresh.state.interval}
              intervals={REFRESH_INTERVALS}
              isLoading={refresh.loading}
              onRefresh={refresh.state.reloadNow}
              onIntervalChanged={refresh.state.setInterval}
            />
          )}
          {actions}
        </Stack>
      }
    >
      <Stack direction="column" gap={2}>
        <NoDatabaseBanner />
        {/* The tabs are the first thing of the content, not of the header, so their line runs the page's full width */}
        {page && <AppTabs page={page} />}
        {children}
      </Stack>
    </PluginPage>
  );
}
