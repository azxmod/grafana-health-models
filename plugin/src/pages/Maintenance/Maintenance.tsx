import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Alert, Button, Stack, Text, useStyles2 } from '@grafana/ui';
import { useSearchParams } from 'react-router-dom';

import { errorMessage } from '../../backend';
import { AppFrame } from '../../components/AppFrame';
import { useSavedNote } from '../../components/SavedNote';
import { ViewSwitch } from '../../components/ViewSwitch';
import { MaintenanceDrawer } from '../../components/maintenance/MaintenanceDrawer';
import {
  deleteWindow,
  endWindow,
  listWindows,
  MaintenanceWindow,
  PAST_DAYS,
} from '../../components/maintenance/maintenanceResource';
import { HomeBox } from '../../components/HomeBox';
import { FilterRow } from '../../components/ListStates';
import { usePaging, withoutPage } from '../../components/paging';
import { ModelFilters, SearchBox } from '../HealthModels/ModelFilters';
import { useListPage } from '../useListPage';
import { parseTab, tabWindows, filterWindows, TabId, WINDOW_SORT_KEYS, windowSortBy } from './windows';
import { sortRows } from '../../components/listTable';
import { useSort } from '../../components/useSort';
import { WindowList } from './WindowList';

/**
 * The Maintenance page, /a/<app>/maintenance (anyone reads; a save without the right is refused), in the look of the Health models page: one box
 * (HomeBox) with the tabs Scheduled (running windows first, then the upcoming, soonest first; the default) and Past
 * (ended in the last 30 days, latest first; `?tab=past`), the Team filter beside them (the root page's, with its
 * stored value: it keeps the windows that cover a model the team owns or acts on or follows), and the list (WindowList). Schedule
 * maintenance and Edit open the shared drawer (components/maintenance). The URL ?schedule=1&model=<id>[&entity=<name>]
 * opens the page with the drawer open and filled in, for links from dashboards. The page and box are there at once,
 * with placeholder rows until the windows and the filter are read. Reads and acts through the app's maintenance resource.
 */
export function MaintenancePage() {
  const s = useStyles2(getStyles);
  const [params, setParams] = useSearchParams();
  const tab = parseTab(params.get('tab'));
  const [windows, setWindows] = useState<MaintenanceWindow[]>();
  const [readAt, setReadAt] = useState(0);
  const [error, setError] = useState<string>();
  const [notice, setNotice] = useState<string>();
  const [busy, setBusy] = useState(false);
  const note = useSavedNote();
  // The drawer: scheduling (from the URL or the button) or editing a window
  const [drawer, setDrawer] = useState<{ edit?: MaintenanceWindow }>();
  const scheduling = params.get('schedule') === '1';

  // The models give the Team filter its owners and teams
  const { refresh, rows, teamRows, tenants, dashboard, myIds, f, filtersReady } = useListPage({
    readOnRefresh: false,
  });
  const reload = useCallback(() => {
    listWindows().then(
      (w) => {
        setWindows(w);
        setReadAt(Date.now());
        setError(undefined);
      },
      (e) => setError(errorMessage(e))
    );
  }, []);
  // Read again when the page refreshes (the Refresh button, its interval)
  useEffect(() => {
    reload();
  }, [reload, refresh.reload]);

  const act = async (what: string, run: () => Promise<MaintenanceWindow>) => {
    setBusy(true);
    try {
      const w = await run();
      if (w.warning) {
        setNotice(w.warning);
      } else {
        setNotice(undefined);
        note.show(what);
      }
      setError(undefined);
      reload();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const closeDrawer = () => {
    setDrawer(undefined);
    if (scheduling) {
      setParams((p) => {
        const next = new URLSearchParams(p);
        ['schedule', 'model', 'entity'].forEach((k) => next.delete(k));
        return next;
      });
    }
  };
  const all = useMemo(() => tabWindows(windows ?? [], tab, readAt, PAST_DAYS), [windows, tab, readAt]);
  const listed = useMemo(
    () => filterWindows(all, rows, f.filters.team, myIds, f.filters.tenant, f.filters.q),
    [all, rows, f.filters.team, myIds, f.filters.tenant, f.filters.q]
  );
  const open = drawer !== undefined || scheduling;
  const ready = !!windows && filtersReady;
  const sorting = useSort(WINDOW_SORT_KEYS);
  const sorted = useMemo(() => sortRows(listed, sorting.sort, windowSortBy(readAt)), [listed, sorting.sort, readAt]);
  const paging = usePaging(sorted, ready);

  const header = (
    <>
      <ViewSwitch
        label="View"
        options={[
          { value: 'scheduled', label: 'Scheduled' },
          { value: 'past', label: 'Past' },
        ]}
        value={tab}
        onChange={(v) =>
          setParams((p) => {
            const next = withoutPage(p);
            if (v === 'past') {
              next.set('tab', 'past');
            } else {
              next.delete('tab');
            }
            return next;
          })
        }
      />
      <Button variant="secondary" icon="wrench" onClick={() => setDrawer({})}>
        Schedule maintenance
      </Button>
      <SearchBox f={f} placeholder="Search windows" />
      <FilterRow>
        <ModelFilters
          rows={rows}
          myIds={myIds}
          teams={teamRows}
          tenants={tenants.options}
          withState={false}
          teamOnly
          f={f}
        />
      </FilterRow>
    </>
  );

  return (
    <AppFrame
      page="maintenance"
      dashboard={dashboard}
      refresh={{ state: refresh, loading: !windows }}
      actions={note.note}
    >
      <Stack direction="column" gap={2}>
        {error && (
          <Alert severity="error" title="Maintenance">
            {error}
          </Alert>
        )}
        {notice && (
          <Alert severity="warning" title="Almost done" onRemove={() => setNotice(undefined)}>
            {notice}
          </Alert>
        )}
        <HomeBox testId="maintenance-box" header={header} footer={paging.pager}>
          {!ready && !error ? (
            <WindowList windows={[]} now={readAt} busy={false} loading />
          ) : listed.length > 0 ? (
            <WindowList
              windows={paging.rows}
              sorting={sorting}
              now={readAt}
              busy={busy}
              onEnd={(w) => act('Ended', () => endWindow(w.id))}
              onEdit={(w) => setDrawer({ edit: w })}
              onDelete={(w) => act('Deleted', () => deleteWindow(w.id))}
            />
          ) : (
            ready && (
              <div className={s.empty}>
                <Text color="secondary">
                  {all.length ? 'No window matches the filters. Clear them to see every window.' : emptyText(tab)}
                </Text>
              </div>
            )
          )}
        </HomeBox>
      </Stack>
      {open && (
        <MaintenanceDrawer
          // A new form for each window, so a window's edit never starts from another's values
          key={drawer?.edit?.id ?? 'new'}
          window={drawer?.edit}
          initialModel={drawer?.edit ? undefined : (params.get('model') ?? undefined)}
          initialEntity={drawer?.edit ? undefined : (params.get('entity') ?? undefined)}
          onClose={closeDrawer}
          onSaved={(w, edited) => {
            if (w.warning) {
              setNotice(w.warning);
            } else {
              setNotice(undefined);
              note.show('Saved');
            }
            closeDrawer();
            reload();
          }}
        />
      )}
    </AppFrame>
  );
}

const emptyText = (tab: TabId) =>
  tab === 'past' ? `No window ended in the last ${PAST_DAYS} days.` : 'Nothing is scheduled.';

const getStyles = (theme: GrafanaTheme2) => ({
  empty: css({ padding: theme.spacing(2.5) }),
});
