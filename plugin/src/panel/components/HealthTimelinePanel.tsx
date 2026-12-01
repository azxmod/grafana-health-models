import React, { useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { PanelProps } from '@grafana/data';
import { NoDataView } from './NoDataView';
import { useStyles2 } from '@grafana/ui';

import { HealthGraphOptions, GraphNode } from '../types';
import { EntityDrawer } from './drawer/EntityDrawer';
import { cardLinks, drawerSourceOf } from './drawer/links';
import { TimelineRows, Row } from './TimelineRows';
import { useNested } from './useNested';

/**
 * The panel's timeline view, like the portal's Timeline: every entity of the model under its parents (the
 * modelTimeline query), collapsible, each a bar of its states; an entity's name opens its drawer.
 */
export function HealthTimelinePanel({
  options,
  data,
  width,
  height,
  fieldConfig,
  id,
  replaceVariables,
  timeZone,
}: PanelProps<HealthGraphOptions>) {
  const s = useStyles2(getStyles);
  // The selection belongs to its model: a link to another model (a nested one) closes the drawer
  const [selection, setSelection] = useState<{ modelId: string; node: GraphNode }>();
  const source = drawerSourceOf(options, data, replaceVariables);
  const selected = selection && source && selection.modelId === source.modelId ? selection.node : undefined;
  const setSelected = (node?: GraphNode) =>
    setSelection(node && source ? { modelId: source.modelId, node } : undefined);
  const target = data.request?.targets[0] as { datasource?: { uid?: string }; modelId?: string } | undefined;
  const ownModel = replaceVariables(target?.modelId ?? '');
  const range = useMemo(
    () => ({ from: String(data.timeRange.from.valueOf()), to: String(data.timeRange.to.valueOf()) }),
    [data.timeRange]
  );
  const nested = useNested(replaceVariables(target?.datasource?.uid ?? ''), range);
  const { entityLink, nestedLink } = cardLinks(options, replaceVariables);
  if (!data.series.length) {
    return <NoDataView fieldConfig={fieldConfig} id={id} data={data} />;
  }
  // The drawer's node from the row: its state now is the row's last
  const select = (r: Row) =>
    r.entity &&
    setSelected({
      id: r.entity.name,
      title: r.entity.title,
      state: r.segments[r.segments.length - 1]?.state ?? 'Unknown',
      icon: r.entity.icon,
      nestedModel: r.entity.nestedModel,
      nestedModelName: r.entity.nestedModelName,
      nestedEntity: r.entity.nestedEntity,
      root: r.depth === 0,
    });
  return (
    <div className={s.container} style={{ width, height }}>
      <TimelineRows
        frames={data.series}
        timeRange={data.timeRange}
        timeZone={timeZone}
        annotations={data.annotations}
        onSelect={source ? select : undefined}
        {...nested}
        scope={`${ownModel}|${String(data.timeRange.raw.from)}|${String(data.timeRange.raw.to)}`}
        own={ownModel ? { modelId: ownModel } : undefined}
      />
      {selected && source && (
        <EntityDrawer
          key={selected.id}
          entity={selected}
          {...source}
          timeRange={data.timeRange}
          timeZone={timeZone}
          entityUrl={entityLink(selected) || undefined}
          nestedUrl={nestedLink(selected) || undefined}
          onClose={() => setSelected(undefined)}
        />
      )}
    </div>
  );
}

const getStyles = () => ({
  container: css`
    overflow: auto;
  `,
});
