// The signalData query type: a signal's own query on its own datasource (docs/contributing/design/signal-charts.md). The
// backend only resolves it (the signal-query resource: datasource, query, unit, thresholds); the browser runs it
// with the viewer's own permissions, and the result's number fields get the signal's unit and thresholds.
import { DataQuery } from '@grafana/schema';
import { DataFrame, DataQueryResponse, FieldType, LoadingState, ThresholdsConfig, ThresholdsMode } from '@grafana/data';

/** The signal-query resource's reply (pkg/datasource/history/signalquery.go). */
export interface SignalQueryReply {
  title: string;
  datasource?: { type?: string; uid: string };
  query?: Record<string, unknown>;
  unit?: string;
  thresholds?: ThresholdsConfig;
  /** The source reads the signal's data itself: the backend answers the signalData query. */
  reads?: boolean;
  /** The recorded values go next to the datasource's line. */
  recorded?: boolean;
  note?: string;
}

/** Whether a frame has a number: the note answer for a signal with no recorded values (one null row) has none. */
export function hasValues(frame: DataFrame): boolean {
  return frame.fields.some((f) => f.type === FieldType.number && f.values.some((v) => v != null));
}

/** The target for the nested datasource: the signal's query model under the panel target's refId. */
export function nestedTarget(reply: SignalQueryReply, refId: string): DataQuery & Record<string, unknown> {
  const t: DataQuery & Record<string, unknown> = { ...reply.query, refId, datasource: reply.datasource };
  // Prometheus' frontend runs an instant query unless told to chart a range
  if (reply.datasource?.type === 'prometheus' && t.instant === undefined && t.range === undefined) {
    t.range = true;
  }
  return t;
}

/** The frames with the signal's name, unit and thresholds (state colors) on every number field. */
export function withSignalConfig(frames: DataFrame[], reply: SignalQueryReply): DataFrame[] {
  return frames.map((frame) => ({
    ...frame,
    fields: frame.fields.map((field) => {
      if (field.type !== FieldType.number) {
        return field;
      }
      return {
        ...field,
        config: {
          ...field.config,
          ...(reply.unit ? { unit: reply.unit } : {}),
          // The legend says the signal, not the query (the series' name is its PromQL or KQL)
          ...(reply.title ? { displayName: reply.title } : {}),
          thresholds: reply.thresholds ?? { mode: ThresholdsMode.Absolute, steps: [] },
          color: { mode: 'thresholds' },
        },
      };
    }),
  }));
}

/**
 * The answer for a signal with no chart: a series with no value, named by the note, so the panel's legend reads it,
 * and the note as a notice. (An empty frame draws an empty axis, and a frame has no text of its own.)
 */
export function noteResponse(refId: string, note: string, at = Date.now()): DataQueryResponse {
  return {
    state: LoadingState.Done,
    data: [
      {
        refId,
        length: 1,
        fields: [
          { name: 'Time', type: FieldType.time, config: {}, values: [at] },
          { name: 'Value', type: FieldType.number, config: { displayNameFromDS: note }, values: [null] },
        ],
        meta: { notices: [{ severity: 'info', text: note }] },
      },
    ],
  };
}
