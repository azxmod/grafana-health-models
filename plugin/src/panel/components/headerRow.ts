import { DataFrame } from '@grafana/data';
import { column } from '../../frames';

/** The one row of the entityHeader query. */
export interface Header {
  name: string;
  state: string;
  type: string;
  /** Percent; commitments only. */
  objective?: number;
  achieved?: number;
  incidents: number;
  /** The model the entity is in (a nested entity's own) and its name there, for the links. */
  modelId?: string;
  entityName?: string;
  /** A nested entity: it is in another model than the one the dashboard shows. */
  nested: boolean;
  /** The entity's Azure resource in the portal. */
  resourceUrl?: string;
  /** The model the entity nests and its name; none when it nests none. */
  nestedModel?: string;
  nestedModelName?: string;
  /** The entity's icons as its card picks them. */
  icon?: string;
  typeIcon?: string;
  /** It has a health objective that counts (healthmodels.IsCommitment). */
  commitment: boolean;
  /** The model's source ties entities to resources (Azure); a custom model's header has no resource facts. */
  resources: boolean;
}

/** The header of the first frame of an entityHeader answer; undefined for no frame or no row. */
export function headerOf(series: DataFrame[]): Header | undefined {
  const frame = series.find((f) => f.name === 'header') ?? series[0];
  if (!frame || frame.length === 0) {
    return undefined;
  }
  const value = (name: string) => column(frame, name)[0];
  const num = (name: string) => {
    const v = value(name);
    return typeof v === 'number' ? v : undefined;
  };
  return {
    name: String(value('Name') ?? ''),
    state: String(value('State') ?? 'Unknown'),
    type: String(value('Type') ?? ''),
    objective: num('Objective'),
    achieved: num('Achieved'),
    incidents: num('Incidents') ?? 0,
    modelId: String(value('Model') ?? '') || undefined,
    entityName: String(value('EntityName') ?? '') || undefined,
    nested: value('Nested') === true,
    resourceUrl: String(value('ResourceURL') ?? '') || undefined,
    nestedModel: String(value('NestedModel') ?? '') || undefined,
    nestedModelName: String(value('NestedModelName') ?? '') || undefined,
    icon: String(value('Icon') ?? '') || undefined,
    typeIcon: String(value('TypeIcon') ?? '') || undefined,
    commitment: value('Commitment') === true,
    resources: value('Resources') === true,
  };
}
