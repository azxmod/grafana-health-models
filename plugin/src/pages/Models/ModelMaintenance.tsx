import React, { useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Button, Text, useStyles2 } from '@grafana/ui';

import { HomeBox } from '../../components/HomeBox';
import { ViewSwitch } from '../../components/ViewSwitch';
import { sortRows } from '../../components/listTable';
import { MaintenanceWindow, PAST_DAYS } from '../../components/maintenance/maintenanceResource';
import { useLocalSort } from '../../components/useSort';
import { WindowList } from '../Maintenance/WindowList';
import { TabId, tabWindows, windowSortBy } from '../Maintenance/windows';

/** The buttons of a maintenance row on the model page. */
export interface WindowActions {
  busy: boolean;
  onEdit: (w: MaintenanceWindow) => void;
  onEnd: (w: MaintenanceWindow) => void;
  onDelete: (w: MaintenanceWindow) => void;
  onRemove: (w: MaintenanceWindow) => void;
}

interface Props {
  id: string;
  name: string;
  /** This model's windows (undefined while they are read). */
  windows?: MaintenanceWindow[];
  actions: WindowActions;
  /** Opens the maintenance drawer to schedule a window on the model. */
  onSchedule: () => void;
}

/**
 * The Maintenance tab of a model's page: this model's windows in the Maintenance page's rows (WindowList), the views
 * Scheduled (running first, then upcoming) and Past, and Schedule maintenance for the model, which opens the same
 * drawer. A window of several models has Remove from this window in place of End now and Delete.
 */
export function ModelMaintenance({ id, name, windows, actions, onSchedule }: Props) {
  const s = useStyles2(getStyles);
  const [view, setView] = useState<TabId>('scheduled');
  const sorting = useLocalSort();
  const [now] = useState(() => Date.now());
  const list = sortRows(tabWindows(windows ?? [], view, now, PAST_DAYS), sorting.sort, windowSortBy(now));
  const header = (
    <>
      <ViewSwitch
        label="View"
        options={[
          { value: 'scheduled', label: 'Scheduled' },
          { value: 'past', label: 'Past' },
        ]}
        value={view}
        onChange={setView}
      />
      <div className={s.action}>
        <Button size="sm" variant="secondary" icon="wrench" onClick={onSchedule}>
          Schedule maintenance
        </Button>
      </div>
    </>
  );
  return (
    <HomeBox testId="model-maintenance" header={header}>
      {windows && list.length === 0 ? (
        <div className={s.empty}>
          <Text color="secondary">
            {view === 'past' ? `No window ended in the last ${PAST_DAYS} days.` : 'Nothing is scheduled.'}
          </Text>
        </div>
      ) : (
        <WindowList
          windows={list}
          now={now}
          loading={!windows}
          sorting={sorting}
          modelId={id}
          modelName={name}
          busy={actions.busy}
          onEdit={actions.onEdit}
          onEnd={actions.onEnd}
          onDelete={actions.onDelete}
          onRemove={actions.onRemove}
        />
      )}
    </HomeBox>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  action: css({ marginLeft: 'auto' }),
  empty: css({ padding: theme.spacing(2.5) }),
});
