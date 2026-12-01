import React from 'react';
import { FieldConfigSource, LoadingState, PanelData } from '@grafana/data';
import { PanelDataErrorView } from '@grafana/runtime';
import { SkeletonGraph } from '../../components/Skeleton';

/**
 * What a panel shows when its data has no frames: Grafana's "Cannot visualize data" view, except while the data is
 * still read (a model switch empties the series until the new answer arrives), when it is the loading placeholder.
 */
export function NoDataView({ data, fieldConfig, id }: { data: PanelData; fieldConfig: FieldConfigSource; id: number }) {
  if (data.state === LoadingState.Loading || data.state === LoadingState.NotStarted) {
    return <SkeletonGraph />;
  }
  return <PanelDataErrorView fieldConfig={fieldConfig} panelId={id} data={data} />;
}
