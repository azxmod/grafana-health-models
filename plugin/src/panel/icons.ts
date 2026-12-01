import { ICON_PATHS, ICON_SHAPES } from './iconPaths.gen';

export { ICON_PATHS, ICON_SHAPES };

// The Unicons-style icons Grafana bundles (the SVGs in @grafana/ui, generated into iconPaths.gen.ts, Apache-2.0, and
// four manually kept paths; THIRD-PARTY-NOTICES.md) is drawn inline: the graph's cards, the badges, and every icon a resource
// type catalog may name (the Go list `Icons` in pkg/engine/healthmodels/resourcetypes is generated from the same SVGs).
// Grafana's Icon fetches each SVG after the panel has rendered, so the paths are in the bundle (and the Go images
// draw the same ones).
export type InlineIconName = keyof typeof ICON_PATHS | keyof typeof ICON_SHAPES;

/** What draws an icon: a path on the 24 x 24 grid, or the elements of an icon with another viewBox or several shapes. */
export type IconShape = { viewBox: string; path?: string; markup?: string };

/** The icon's drawing, for an inline svg with fill currentColor. */
export const iconShape = (name: InlineIconName): IconShape =>
  name in ICON_PATHS
    ? { viewBox: '0 0 24 24', path: ICON_PATHS[name as keyof typeof ICON_PATHS] }
    : ICON_SHAPES[name as keyof typeof ICON_SHAPES];

/** Every inline icon name, sorted. */
export const ICON_NAMES = [...Object.keys(ICON_PATHS), ...Object.keys(ICON_SHAPES)].sort() as InlineIconName[];

// Health model icon names (as in the portal) to Grafana icons; roots get the model's heart icon.
const ICONS: Record<string, InlineIconName> = {
  Resource: 'cube',
  UserFlow: 'user',
  SystemComponent: 'apps', // the portal's puzzle piece; Grafana has none
  Database: 'database',
  SQLDatabase: 'database',
};
// The health model's heart on every health model: the root, a nested model's signal and its Azure resource. An
// entity that nests a model is drawn like any entity.
export const HEALTH_MODEL_ICON: InlineIconName = 'heart-rate';
export const iconFor = (name: string | undefined, isRoot: boolean): InlineIconName =>
  isRoot ? HEALTH_MODEL_ICON : (name && ICONS[name]) || 'cube';

/** Whether an icon name from a resource type catalog (the graph frame's typeIcon) is one drawn inline. */
export const isInlineIcon = (name: string | undefined): name is InlineIconName =>
  !!name &&
  (Object.prototype.hasOwnProperty.call(ICON_PATHS, name) || Object.prototype.hasOwnProperty.call(ICON_SHAPES, name));

/** The icon on a graph card: the heart for a root, else the resource type's catalog icon, else the kind's. */
export const cardIcon = (typeIcon: string | undefined, kind: string | undefined, isRoot: boolean): InlineIconName =>
  !isRoot && isInlineIcon(typeIcon) ? typeIcon : iconFor(kind, isRoot);
