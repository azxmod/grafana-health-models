import { DataFrame } from '@grafana/data';
import { InlineIconName } from './icons';
import { HealthState, GraphEdge, GraphNode } from './types';
import { custom } from '../frames';

export const STATE_COLORS: Record<HealthState, string> = {
  Healthy: '#73BF69',
  Degraded: '#FFBF00',
  Unhealthy: '#F2495C',
  Unknown: '#8E8E8E',
};

// The state badge's glyphs, Grafana's icons drawn inline (a white check, exclamation mark, cross; Unknown a question mark)
export const STATE_GLYPHS: Record<HealthState, InlineIconName | undefined> = {
  Healthy: 'check',
  Degraded: 'exclamation',
  Unhealthy: 'times',
  Unknown: undefined,
};

/** The state badge as the portal's cards show it (graph cards, the home page): a circle with a white glyph. */
export const STATE_BADGE = { radius: 8, color: '#fff', unknown: '?', unknownSize: 11, unknownWeight: 700 };

export const toState = (v: unknown): HealthState =>
  typeof v === 'string' && v in STATE_COLORS ? (v as HealthState) : 'Unknown';

const toKind = (v: unknown): GraphNode['kind'] => (v === 'nested' || v === 'parent' ? v : 'own');

function rows(frame: DataFrame): Array<Record<string, unknown>> {
  return Array.from({ length: frame.length }, (_, i) =>
    Object.fromEntries(frame.fields.map((f) => [f.name, f.values[i]]))
  );
}

const hasField = (frame: DataFrame, name: string) => frame.fields.some((f) => f.name === name);

const toNumber = (v: unknown) => (typeof v === 'number' && isFinite(v) ? v : undefined);

/** Tags arrive as a JSON object string (or an object); anything else is no tags. */
function toTags(v: unknown): Record<string, string> | undefined {
  try {
    const t = typeof v === 'string' ? JSON.parse(v) : v;
    return t && typeof t === 'object' && !Array.isArray(t) ? (t as Record<string, string>) : undefined;
  } catch {
    return undefined;
  }
}

/**
 * Edges frame: has `source` and `target` fields. Nodes frame: any other frame with an `id` field.
 * Node fields: kind (own, nested, parent), parentKey, name, sharedWith (the card that holds the full copy of the nested model this closed card nests; the datasource says where a card comes from; an id is never read) and sharedBy (on that card, the closed cards that nest the same model, one key per line), folds (the key of the nested entity a card stands for: a nesting entity with nothing of its own is one card with the entity it nests) and shows (the nesting entity's own title when it differs), id, title (defaults to id), state, subtitle, icon, alerts, activeAlerts, tags (JSON object), commitment, objective, achieved, issues (one per line),
 * issueState, signalError (the first signal error text), nestedModel, nestedModelName, nestedEntity, model and modelId (the nested model an entity of an expanded graph belongs to), resourceType, typeIcon (the resource type's catalog icon), maintenance (the end of the maintenance window the entity is in, ms; 0 or none outside one).
 */
export function parseFrames(series: DataFrame[]): { nodes: GraphNode[]; edges: GraphEdge[] } {
  const edgeFrames = series.filter((f) => hasField(f, 'source') && hasField(f, 'target'));
  const nodeFrames = series.filter((f) => !edgeFrames.includes(f) && hasField(f, 'id'));
  const rowsOf = nodeFrames.flatMap(rows);
  const titleOf = new Map(rowsOf.map((r) => [String(r.id), r.title != null ? String(r.title) : String(r.id)]));
  const titlesOf = (keys: unknown) =>
    typeof keys === 'string' && keys
      ? keys
          .split('\n')
          .map((k) => titleOf.get(k))
          .filter((t): t is string => !!t)
      : [];
  const nodes = rowsOf.map((r) => ({
    id: String(r.id),
    title: r.title != null ? String(r.title) : String(r.id),
    state: toState(r.state),
    subtitle: r.subtitle != null ? String(r.subtitle) : undefined,
    icon: r.icon ? String(r.icon) : undefined,
    alerts: Number(r.alerts) || 0,
    activeAlerts: Number(r.activeAlerts) || 0,
    tags: toTags(r.tags),
    commitment: r.commitment === true,
    objective: toNumber(r.objective),
    achieved: toNumber(r.achieved),
    issues: typeof r.issues === 'string' && r.issues ? r.issues.split('\n') : undefined,
    issueState: r.issueState ? toState(r.issueState) : undefined,
    signalError: r.signalError ? String(r.signalError) : undefined,
    nestedModel: r.nestedModel ? String(r.nestedModel) : undefined,
    nestedModelName: r.nestedModelName ? String(r.nestedModelName) : undefined,
    nestedEntity: r.nestedEntity ? String(r.nestedEntity) : undefined,
    resourceType: r.resourceType ? String(r.resourceType) : undefined,
    typeIcon: r.typeIcon ? String(r.typeIcon) : undefined,
    maintenance: toNumber(r.maintenance) || undefined,
    leftOut: toNumber(r.leftOut) || undefined,
    model: r.model ? String(r.model) : undefined,
    modelId: r.modelId ? String(r.modelId) : undefined,
    kind: toKind(r.kind),
    parentKey: r.parentKey ? String(r.parentKey) : undefined,
    name: r.name ? String(r.name) : undefined,
    sharedWith: r.sharedWith ? String(r.sharedWith) : undefined,
    sharedWithTitle: r.sharedWith ? titleOf.get(String(r.sharedWith)) : undefined,
    sharedBy: titlesOf(r.sharedBy).length ? titlesOf(r.sharedBy) : undefined,
    folds: r.folds ? String(r.folds) : undefined,
    shows: r.shows ? String(r.shows) : undefined,
  }));
  const edges = edgeFrames.flatMap(rows).map((r) => ({ source: String(r.source), target: String(r.target) }));
  return { nodes, edges };
}

/**
 * Whether the frames are another model's than the one asked for: the graph frame names its model (meta.custom.modelId,
 * set by the datasource). Unknown on either side is not another model.
 */
export function ofAnotherModel(series: DataFrame[], askedModel: string): boolean {
  const dataModel = String(series.map((f) => custom(f).modelId).find(Boolean) ?? '');
  return !!askedModel && !!dataModel && askedModel.toLowerCase() !== dataModel.toLowerCase();
}
