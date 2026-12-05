import React, { useEffect, useState } from 'react';
import { OrgRole } from '@grafana/data';
import { config } from '@grafana/runtime';
import { Alert, Combobox, ComboboxOption, Drawer, FilterInput, Stack, Text, ToolbarButton } from '@grafana/ui';

import { errorMessage } from '../../backend';
import { AppFrame } from '../../components/AppFrame';
import { DrawerTitle } from '../../components/DrawerTitle';
import { DrawerClickThrough } from '../../components/DrawerClickThrough';
import { HomeBox, PlaceholderRows } from '../../components/HomeBox';
import { FilterRow } from '../../components/ListStates';
import { useUrlParams } from '../../components/useUrlParams';
import { ClearFilters, SEARCH_WIDTH } from '../HealthModels/ModelFilters';
import { CatalogName, CatalogsReply, CATALOGS, readCatalogs } from '../../resourceTypes';
import { TeamsTab } from '../Teams/TeamsTab';
import { TenantsTab } from './TenantsTab';
import { CatalogPanel } from './ResourceTypes/CatalogPanel';
import { IconsTab } from './ResourceTypes/Icons';

const CATALOG_OPTIONS = CATALOGS.map((c) => ({ value: c.name, label: c.label }));

/**
 * The Settings page, /a/<app>/settings (the toolbar's Settings button; everyone reads, Grafana Admins change), with its
 * own tabs on the left of the top row: Teams (the default: TeamsTab, `?team=` the open team's drawer), Tenants (`?tab=tenants`: TenantsTab, the names of the tenants the models are in) and Resource types
 * (`?tab=resource-types`). Resource types are the names and icons the graph's cards show, one catalog at a time (Azure,
 * AWS, GCP, Custom), chosen with the Catalog filter on the top row (`?catalog=`, Azure when absent): a catalog edits its
 * rows, downloads and uploads them as YAML and resets to the shipped rows (docs/contributing/design/resource-types.md). The Icons
 * button on the top row opens a drawer with Grafana's Unicons-style icons and a search (`?icons=1`); the list stays
 * editable beside it. Every catalog stays mounted, the inactive ones hidden, so edits survive switching the filter.
 */
export function SettingsPage() {
  const isAdmin = config.bootData.user.orgRole === OrgRole.Admin;
  const [data, setData] = useState<CatalogsReply>();
  const [error, setError] = useState<string>();
  const { params, set: setParam, clear } = useUrlParams();
  const asTab = params.get('tab');
  const tab: 'teams' | 'resource-types' | 'tenants' =
    asTab === 'resource-types' ? 'resource-types' : asTab === 'tenants' ? 'tenants' : 'teams';
  const icons = tab === 'resource-types' && params.get('icons') === '1';
  const asked = params.get('catalog');
  const catalog: CatalogName = CATALOGS.find((c) => c.name === asked)?.name ?? 'azure';
  // The types' search and the icons' search are URL parameters too (`?q=`, `?iq=`)
  const search = params.get('q') ?? '';
  const setSearch = (text: string) => setParam('q', text || undefined);
  useEffect(() => {
    readCatalogs().then(setData, (e) => setError(errorMessage(e)));
  }, []);

  // Teams and Tenants have no filters: no row for them
  const header =
    tab === 'resource-types' ? (
      <>
        <FilterInput
          width={SEARCH_WIDTH}
          value={search}
          placeholder="Search types"
          aria-label="Search types"
          escapeRegex={false}
          onChange={setSearch}
        />
        <FilterRow>
          <Stack gap={1.5} alignItems="center" wrap="nowrap">
            <Stack gap={1} alignItems="center" wrap="nowrap">
              <Text variant="bodySmall" color="secondary">
                Catalog
              </Text>
              <Combobox
                width={22}
                options={CATALOG_OPTIONS}
                value={catalog}
                aria-label="Catalog"
                isClearable={catalog !== 'azure'}
                onChange={(o: ComboboxOption<string> | null) =>
                  setParam('catalog', !o || o.value === 'azure' ? undefined : o.value)
                }
              />
            </Stack>
            <ToolbarButton
              icon="apps"
              aria-label="Icons"
              variant={icons ? 'active' : 'default'}
              onClick={() => setParam('icons', icons ? undefined : '1')}
            >
              Icons
            </ToolbarButton>
            {/* At the end of the row, as on the other pages; hidden at the defaults, its width stays */}
            <ClearFilters disabled={catalog === 'azure' && !search} onClick={() => clear(['catalog', 'q'])} />
          </Stack>
        </FilterRow>
      </>
    ) : null;

  return (
    <AppFrame page="settings" settingsTab={tab}>
      <HomeBox testId="settings-box" header={header} padded={tab === 'resource-types'}>
        {tab === 'teams' && <TeamsTab />}
        {tab === 'tenants' && <TenantsTab />}
        <div hidden={tab !== 'resource-types'}>
          {error && (
            <Alert severity="error" title="Can't read the resource types">
              {error}
            </Alert>
          )}
          {!data && !error && <PlaceholderRows />}
          {data && (
            <div data-testid="types-tab">
              {!isAdmin && <Text color="secondary">Only Grafana Admins can change the resource types.</Text>}
              {data.catalogs.map((c) => (
                <div key={c.name} hidden={catalog !== c.name}>
                  <CatalogPanel
                    catalog={c}
                    icons={data.icons}
                    search={search}
                    onSearch={setSearch}
                    onSaved={(next) =>
                      setData({ ...data, catalogs: data.catalogs.map((o) => (o.name === next.name ? next : o)) })
                    }
                  />
                </div>
              ))}
            </div>
          )}
        </div>
      </HomeBox>
      {icons && (
        <Drawer
          title={<DrawerTitle icon="apps" title="Icons" />}
          subtitle="Grafana's icons for the cards' resource types; select one to copy its name"
          size="md"
          onClose={() => setParam('icons', undefined)}
        >
          <DrawerClickThrough onOutside={() => setParam('icons', undefined)} />
          <div data-testid="icons-tab">
            <IconsTab query={params.get('iq') ?? ''} onQuery={(text) => setParam('iq', text || undefined)} />
          </div>
        </Drawer>
      )}
    </AppFrame>
  );
}
