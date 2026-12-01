import type { IconName } from '@grafana/data';

import { queryDatasource } from '../../backend';
import { column } from '../../frames';

/** One entity of a model as the datasource's entityList query gives it. */
export interface EntityRow {
  /** The entity's name (what a window stores) and its title. */
  name: string;
  title: string;
  /** The resource type's icon name; none: no type. */
  icon: string;
  /** The parent's title; none for the root. */
  parent: string;
  /** The root is the model: not offered as an entity. */
  root: boolean;
}

/** The entities of a model, in the order the datasource gives them. */
export async function readEntities(dsUid: string, modelId: string): Promise<EntityRow[]> {
  const frames = await queryDatasource(dsUid, { queryType: 'entityList', modelId }, { from: 'now-1h', to: 'now' });
  const f = frames[0];
  const col = (name: string) => column(f, name);
  const [text, value, icon, parent, root] = ['text', 'value', 'icon', 'parent', 'root'].map(col);
  return value.map((v, i) => ({
    name: String(v),
    title: String(text[i] ?? v),
    icon: String(icon[i] ?? ''),
    parent: String(parent[i] ?? ''),
    root: !!root[i],
  }));
}

/** An option of the entity select: the entity with its resource type's icon, and its parent when names repeat. */
export interface EntityOption {
  label: string;
  value: string;
  icon?: IconName;
  description?: string;
}

/**
 * The entity select's options: every entity but the root, by title; an entity whose title another has too says
 * what it is under ("under Web"), so two "Database" can be told apart.
 */
export function entityOptions(rows: EntityRow[]): EntityOption[] {
  const entities = rows.filter((r) => !r.root);
  const count = new Map<string, number>();
  entities.forEach((r) => count.set(r.title, (count.get(r.title) ?? 0) + 1));
  return entities
    .map((r) => ({
      label: r.title,
      value: r.name,
      icon: (r.icon || undefined) as IconName | undefined,
      description: (count.get(r.title) ?? 0) > 1 && r.parent ? `under ${r.parent}` : undefined,
    }))
    .sort((a, b) => a.label.localeCompare(b.label) || (a.description ?? '').localeCompare(b.description ?? ''));
}
