import React, { useEffect, useState } from 'react';
import { lastValueFrom } from 'rxjs';
import { AppPluginMeta, PluginConfigPageProps, PluginMeta } from '@grafana/data';
import { getBackendSrv, locationService } from '@grafana/runtime';
import { Alert, Tab, TabContent, TabsBar } from '@grafana/ui';

import { errorMessage } from '../../backend';
import {
  AppSettings,
  customIntervalError,
  CUSTOM_INTERVAL_DEFAULT,
  getStateStatus,
  imageThemeOf,
  imagesOf,
  renderingOn,
  settingsOnly,
  StateStatus,
} from '../../settings';
import {
  botIncomplete,
  connectionsDraft,
  databaseError,
  directoryError,
  secretIsSet,
  flappingChangesError,
  historyRetentionError,
  nestingDepthError,
  recordsRetentionError,
  reopenWithinError,
  smtpError,
  timelineRetentionError,
} from './connections';
import { AdvancedTab } from './AdvancedTab';
import { CustomTab } from './CustomTab';
import { CustomStatus, readCustomStatus } from './customStatus';
import { DatabaseTab } from './DatabaseTab';
import { DirectoryTab } from './DirectoryTab';
import { EmailTab } from './EmailTab';
import { ImagesTab } from './ImagesTab';
import { SlackTab } from './SlackTab';
import { ConnectionStatus, readConnectionStatus } from './posting';
import { GeneralDraft, settingsJson, settingsPayload } from './settingsPayload';
import { TabProps } from './tabProps';
import { TeamsTab } from './TeamsTab';
import { SaveFooter } from '../SaveFooter';

export interface AppConfigProps extends PluginConfigPageProps<AppPluginMeta<AppSettings>> {}

/** The tabs, in order; the URL's `tab` parameter names one. */
export type TabId = 'teams' | 'email' | 'slack' | 'directory' | 'images' | 'database' | 'custom' | 'advanced';
const TAB_LABELS: Record<TabId, string> = {
  teams: 'Teams',
  email: 'Email',
  slack: 'Slack',
  directory: 'Directory',
  images: 'Images',
  database: 'Database',
  custom: 'Custom models',
  advanced: 'Advanced',
};

/** The tab the URL asks for (`?page=configuration&tab=images`), Teams for none or an unknown one. */
export function tabFromUrl(search: Record<string, unknown> = locationService.getSearchObject()): TabId {
  const t = String(search.tab ?? '');
  return t in TAB_LABELS ? (t as TabId) : 'teams';
}

/**
 * The app plugin's configuration page (Grafana's plugin page, under Administration > Plugins): the plugin settings
 * only, in jsonData and secureJsonData (src/settings.ts), in tabs by task: Teams (the bot, the cards' images and the
 * state encryption key), Email (the SMTP server), Slack (the app's bot token), Directory (the Entra ID tenant of the groups and how the plugin signs in to Microsoft Graph), Images (Draw images, the theme, the image storage), Database (the
 * engine, its connection, the retentions, and why there is none), Custom models (the evaluation interval; shown when a
 * models folder is configured) and Advanced (Grafana's internal address, the flapping rules). Each tab is a few Section
 * boxes of Grafana Fields; a box has at most one live check by its title (the bot signs in, the email server answers,
 * the image storage is set, the database answers). The operations are on the app's pages. The selected tab is in the
 * URL; a tab with an unsaved change or a setting that can't be saved is marked. The one Save settings button is there
 * only in an editable page and enabled when something changed; the page reloads after a save, since the datasource and
 * panel read the settings once per page load. With `managed` in the settings (provisioning owns them) every setting is
 * a read-only row of its value and the environment variable that sets it, and nothing is saved here.
 */
const AppConfig = ({ plugin }: AppConfigProps) => {
  const { enabled, pinned, jsonData, secureJsonFields } = plugin.meta;
  const saved: AppSettings = settingsOnly(jsonData);
  const managed = !!saved.managed;
  const [saveError, setSaveError] = useState<string>();
  const [general, setGeneral] = useState<GeneralDraft>(() => ({
    rendering: renderingOn(saved),
    imageTheme: imageThemeOf(saved),
    teamsImages: imagesOf(saved.teamsImages),
    emailImages: imagesOf(saved.emailImages),
    slackImages: imagesOf(saved.slackImages),
    customInterval: saved.customDefaultInterval ?? CUSTOM_INTERVAL_DEFAULT,
  }));
  const [conn, setConn] = useState(() => connectionsDraft(saved));
  const [savedDraft] = useState(() => connectionsDraft(saved));
  const [saving, setSaving] = useState(false);
  const [tab, setTab] = useState<TabId>(() => tabFromUrl());
  const [state, setState] = useState<StateStatus>();
  const [status, setStatus] = useState<ConnectionStatus>();
  useEffect(() => {
    getStateStatus().then(setState);
    readConnectionStatus().then(setStatus, () => undefined);
  }, []);
  const custom = useCustomStatus();

  // What each tab edits, as a string, to tell an unsaved change from what was loaded
  const snapshot = (): Record<TabId, string> => ({
    teams: JSON.stringify([
      conn.teamsBotAppId,
      conn.teamsBotTenantId,
      conn.teamsTenantId,
      conn.secrets.teamsBotAppSecret,
      conn.secrets.stateEncryptionKey,
      general.teamsImages,
    ]),
    email: JSON.stringify([conn.smtp, conn.secrets.smtpPassword, general.emailImages]),
    slack: JSON.stringify([conn.secrets.slackBotToken, general.slackImages]),
    directory: JSON.stringify([
      conn.directory,
      conn.secrets.directoryClientSecret,
      conn.secrets.directoryClientCertificate,
    ]),
    images: JSON.stringify([
      general.rendering,
      general.imageTheme,
      conn.nestingDepth,
      conn.imagesAccount,
      conn.imagesContainer,
      conn.secrets.imagesAccountKey,
    ]),
    database: JSON.stringify([
      conn.database,
      conn.historyRetention,
      conn.recordsRetention,
      conn.timelineRetention,
      conn.secrets.databasePassword,
    ]),
    custom: JSON.stringify(general.customInterval),
    advanced: JSON.stringify([conn.grafanaUrl, conn.flappingChanges, conn.reopenWithin]),
  });
  const [loaded] = useState(snapshot);
  const now = snapshot();
  const dirty: Record<TabId, boolean> = {
    teams: now.teams !== loaded.teams,
    email: now.email !== loaded.email,
    slack: now.slack !== loaded.slack,
    directory: now.directory !== loaded.directory,
    images: now.images !== loaded.images,
    database: now.database !== loaded.database,
    custom: now.custom !== loaded.custom,
    advanced: now.advanced !== loaded.advanced,
  };
  const noStorage = !conn.imagesAccount.trim();
  const invalid: Record<TabId, boolean> = {
    // Linked needs the image storage
    teams: !!botIncomplete(conn, secureJsonFields) || (general.teamsImages === 'linked' && noStorage),
    email: !!smtpError(conn.smtp) || (general.emailImages === 'linked' && noStorage),
    slack: general.slackImages === 'linked' && noStorage,
    directory: !!directoryError(
      conn.directory,
      secretIsSet(conn, 'directoryClientSecret', secureJsonFields),
      secretIsSet(conn, 'directoryClientCertificate', secureJsonFields)
    ),
    images: !!nestingDepthError(conn.nestingDepth),
    database:
      !!databaseError(conn.database) ||
      !!historyRetentionError(conn.historyRetention) ||
      !!recordsRetentionError(conn.recordsRetention) ||
      !!timelineRetentionError(conn.timelineRetention),
    custom: !!customIntervalError(general.customInterval),
    advanced: !!flappingChangesError(conn.flappingChanges) || !!reopenWithinError(conn.reopenWithin),
  };

  // The Custom models tab needs a folder
  const tabs: TabId[] = [
    'teams',
    'email',
    'slack',
    'directory',
    'images',
    'database',
    ...(custom.status?.dir || custom.status?.models?.length ? (['custom'] as const) : []),
    'advanced',
  ];
  // A tab that isn't there (a link to Custom models without a folder) falls back to Teams
  const current: TabId = tabs.includes(tab) ? tab : 'teams';
  const select = (t: TabId) => {
    setTab(t);
    locationService.partial({ tab: t === 'teams' ? null : t }, true);
  };
  const marker = (t: TabId) =>
    invalid[t] ? ('exclamation-triangle' as const) : dirty[t] ? ('pen' as const) : undefined;

  const onSave = async () => {
    setSaving(true);
    setSaveError(undefined);
    try {
      // The settings (jsonData) and the secrets, only when they changed
      const payload = settingsPayload(jsonData, settingsJson(jsonData, general, conn), conn);
      if (payload) {
        await updatePlugin(plugin.meta.id, { enabled, pinned, ...payload });
      }
      // The datasource and panel read the settings once per page load
      window.location.reload();
    } catch (e) {
      console.error('Error while updating the plugin', e);
      setSaveError(errorMessage(e));
      setSaving(false);
    }
  };

  const props: TabProps = {
    conn,
    onConn: (patch) => setConn((d) => ({ ...d, ...patch })),
    general,
    onGeneral: (patch) => setGeneral((d) => ({ ...d, ...patch })),
    managed,
    secretFields: status?.secrets ?? secureJsonFields,
    status,
    saved: savedDraft,
  };

  return (
    <div>
      {!enabled && (
        <Alert severity="info" title="AzX Health Models is disabled">
          Enable it to use these settings in dashboards.
        </Alert>
      )}
      {managed && (
        <Alert severity="info" title="Set by provisioning: change these in the environment and restart Grafana." />
      )}
      {saveError && (
        <Alert severity="error" title="Saving failed">
          {saveError}
        </Alert>
      )}

      <TabsBar>
        {tabs.map((t) => (
          <Tab
            key={t}
            label={TAB_LABELS[t]}
            active={current === t}
            icon={managed ? undefined : marker(t)}
            tooltip={marker(t) === 'pen' ? 'Unsaved changes' : marker(t) ? "A setting here can't be saved" : undefined}
            onChangeTab={() => select(t)}
          />
        ))}
      </TabsBar>
      <TabContent>
        <div style={{ display: 'flex', flexDirection: 'column', gap: 16, paddingTop: 16 }}>
          {current === 'teams' && <TeamsTab {...props} />}
          {current === 'email' && <EmailTab {...props} />}
          {current === 'slack' && <SlackTab {...props} />}
          {current === 'directory' && <DirectoryTab {...props} />}
          {current === 'images' && <ImagesTab {...props} />}
          {current === 'database' && <DatabaseTab {...props} state={state} />}
          {current === 'advanced' && <AdvancedTab {...props} />}
          {current === 'custom' && custom.status && (
            <CustomTab
              status={custom.status}
              interval={general.customInterval}
              onInterval={(customInterval) => props.onGeneral({ customInterval })}
              managed={managed}
            />
          )}
        </div>
      </TabContent>

      {!managed && (
        <div style={{ marginTop: 16 }}>
          <SaveFooter
            label="Save settings"
            onSave={onSave}
            disabled={saving || !Object.values(dirty).some(Boolean) || Object.values(invalid).some(Boolean)}
          />
        </div>
      )}
    </div>
  );
};

export default AppConfig;

/** Reads the custom models' evaluator status from the app's backend; no folder, or no answer: no tab. */
function useCustomStatus(): { status?: CustomStatus; error?: string } {
  const [state, setState] = useState<{ status?: CustomStatus; error?: string }>({});
  useEffect(() => {
    let live = true;
    readCustomStatus().then(
      (status) => live && setState({ status }),
      (e) => live && setState({ error: errorMessage(e) })
    );
    return () => {
      live = false;
    };
  }, []);
  return state;
}

const updatePlugin = (pluginId: string, data: Partial<PluginMeta<AppSettings>>) =>
  lastValueFrom(getBackendSrv().fetch({ url: `/api/plugins/${pluginId}/settings`, method: 'POST', data }));
