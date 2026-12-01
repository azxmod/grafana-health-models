import React from 'react';
import { NavModelItem } from '@grafana/data';
import { locationService } from '@grafana/runtime';
import { Tab, TabsBar, ToolbarButton } from '@grafana/ui';

import { APP_PAGE_URLS, AppPage, diagnosticsUrl, settingsUrl } from '../routes';

/** The page tabs, in order. */
const TABS: Array<{ value: Exclude<AppPage, 'settings' | 'diagnostics'>; label: string }> = [
  { value: 'overview', label: 'Commitments' },
  { value: 'models', label: 'Models' },
  { value: 'alerts', label: 'Alerts' },
  { value: 'maintenance', label: 'Maintenance' },
];

/** A page's name, which the breadcrumb and the browser tab show. */
export const PAGE_NAMES: Record<AppPage, string> = {
  overview: 'Commitments',
  models: 'Models',
  alerts: 'Alerts',
  maintenance: 'Maintenance',
  diagnostics: 'Diagnostics',
  settings: 'Settings',
};

/** A step of a page's breadcrumb above it. */
export interface Crumb {
  label: string;
  href: string;
}

/**
 * The page navigation of every app page: `pageNav` names the page (the breadcrumb and the browser tab show it; the
 * title itself is AppFrame's, the app's logo and name). The page tabs are not its children: Grafana would name the
 * page a second time from the active tab, in the breadcrumb and the title. Settings is a menu entry, so its own node
 * names it.
 */
export function appPageNav(o: { page?: AppPage; name?: string; crumbs?: Crumb[] }): NavModelItem {
  // The breadcrumb's way down to the page, outermost first: each one's parent is the one before
  let parent: NavModelItem | undefined;
  for (const c of o.crumbs ?? []) {
    parent = { text: c.label, url: c.href, ...(parent ? { parentItem: parent } : {}) };
  }
  return {
    ...(parent ? { parentItem: parent } : {}),
    text: o.name ?? (o.page ? PAGE_NAMES[o.page] : 'AzX Health Models'),
    ...(o.page === 'settings' ? { icon: 'cog' as const, hideFromBreadcrumbs: true } : {}),
    ...(o.page === 'diagnostics' ? { icon: 'heart-rate' as const, hideFromBreadcrumbs: true } : {}),
  };
}

/**
 * The page tabs under the title, in Grafana's underlined look (TabsBar): Commitments, Models, Alerts and Maintenance. A tab opens its page; the current page's is active.
 */
export function AppTabs({ page }: { page?: AppPage }) {
  return (
    <TabsBar>
      {TABS.map((t) => (
        <Tab
          key={t.value}
          label={t.label}
          active={t.value === page}
          onChangeTab={() => locationService.push(APP_PAGE_URLS[t.value])}
        />
      ))}
    </TabsBar>
  );
}

/** The Settings page's tabs under its title: Teams, Tenants (`?tab=tenants`) and Resource types (`?tab=resource-types`). */
export function SettingsTabs({ tab }: { tab: 'teams' | 'resource-types' | 'tenants' }) {
  return (
    <TabsBar>
      <Tab label="Teams" active={tab === 'teams'} onChangeTab={() => locationService.push(APP_PAGE_URLS.settings)} />
      <Tab
        label="Tenants"
        active={tab === 'tenants'}
        onChangeTab={() => locationService.push(settingsUrl('tenants'))}
      />
      <Tab
        label="Resource types"
        active={tab === 'resource-types'}
        onChangeTab={() => locationService.push(settingsUrl('resource-types'))}
      />
    </TabsBar>
  );
}

/** The Diagnostics page's tabs under its title: Diagnostics and Rendering (`?tab=rendering`). */
export function DiagnosticsTabs({ tab }: { tab: 'diagnostics' | 'rendering' }) {
  return (
    <TabsBar>
      <Tab
        label="Diagnostics"
        active={tab === 'diagnostics'}
        onChangeTab={() => locationService.push(APP_PAGE_URLS.diagnostics)}
      />
      <Tab
        label="Rendering"
        active={tab === 'rendering'}
        onChangeTab={() => locationService.push(diagnosticsUrl('rendering'))}
      />
    </TabsBar>
  );
}

/**
 * The Dashboard button of a list page's toolbar, left of Settings: it opens the Health model dashboard (`href`: the
 * viewer's default model, else the first model; see useDashboardLink).
 */
export function DashboardButton({ href }: { href: string }) {
  return (
    <ToolbarButton
      icon="apps"
      tooltip="Opens the Health model dashboard"
      data-nav-link
      onClick={() => locationService.push(href)}
    >
      Dashboard
    </ToolbarButton>
  );
}

/** The Settings button of the toolbar, right of Dashboards: the cog opens the Settings page (a shortcut: it is a menu entry too). */
export function SettingsButton() {
  return (
    <ToolbarButton
      icon="cog"
      tooltip="Settings"
      data-nav-link
      onClick={() => locationService.push(APP_PAGE_URLS.settings)}
    >
      Settings
    </ToolbarButton>
  );
}
