import type { DataFrame } from '@grafana/data';

import { column } from '../../frames';
import type { HistoryAlert } from './AlertList';

/** The model an alerts row belongs to, as the page lists it. */
export interface AlertModel {
  dsUid: string;
  id: string;
  name: string;
}

/**
 * The one decoder of the alerts query's table (Fired, Entity, entityName, Severity, Incident, Resolved, Ending and, for a
 * query over several models, modelId columns). `modelOf` says which model a row's `modelId` is; a row it answers
 * nothing for is left out. A table without the Resolved and Ending columns (the active alerts) gives 0 and none.
 */
export function decodeAlerts(
  frames: DataFrame[],
  modelOf: (modelId: string) => AlertModel | undefined
): HistoryAlert[] {
  const out: HistoryAlert[] = [];
  for (const f of frames) {
    const [fired, entity, entityName, severity, incident, resolved, ending, modelId] = [
      'Fired',
      'Entity',
      'entityName',
      'Severity',
      'Incident',
      'Resolved',
      'Ending',
      'modelId',
    ].map((name) => column(f, name));
    for (let i = 0; i < f.length; i++) {
      const model = modelOf(String(modelId[i] ?? ''));
      if (!model) {
        continue;
      }
      out.push({
        dsUid: model.dsUid,
        modelId: model.id,
        modelName: model.name,
        entity: String(entity[i] ?? ''),
        entityName: String(entityName[i] ?? ''),
        severity: String(severity[i] ?? ''),
        fired: Number(fired[i]) || 0,
        incident: Number(incident[i]) || 0,
        resolved: Number(resolved[i]) || 0,
        ending: String(ending[i] ?? '') || undefined,
      });
    }
  }
  return out;
}
