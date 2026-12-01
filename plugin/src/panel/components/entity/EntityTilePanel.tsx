import React from 'react';
import { PanelProps } from '@grafana/data';
import { locationService } from '@grafana/runtime';

import { HealthGraphOptions } from '../../types';
import { EntityTile } from './EntityTile';

/**
 * The panel's Entity view: the picked entity as one tile (EntityTile) on the dashboard. The panel's one query (the
 * entity header) names the datasource and the model, and its request is what Refresh and the time range move; the tile
 * reads its tabs' queries itself. The × and Open model set the dashboard's variables.
 */
export function EntityTilePanel({ data, width, height, replaceVariables, timeZone }: PanelProps<HealthGraphOptions>) {
  const query = data.request?.targets[0] as { datasource?: { uid?: string }; modelId?: string } | undefined;
  const dsUid = replaceVariables(query?.datasource?.uid ?? '');
  const modelId = replaceVariables(query?.modelId ?? '');
  const entity = replaceVariables('${entity}');
  if (!dsUid || !modelId || !entity || entity === '*') {
    return null;
  }
  return (
    <div style={{ width, height }}>
      <EntityTile
        dsUid={dsUid}
        modelId={modelId}
        entity={entity}
        timeRange={data.timeRange}
        timeZone={timeZone}
        run={data.request?.requestId}
        height={height}
        onClose={() => locationService.partial({ 'var-entity': '$__all' }, false)}
      />
    </div>
  );
}
