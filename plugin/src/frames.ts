import type { DataFrame } from '@grafana/data';

// The one reader of the query answers' frames: a column by name, its values as strings, and the frame's
// `meta.custom`. Every decoder of a frame goes through it, so a missing column is an empty one in every place.
// Code that reads a field's config (DetailsSection's detailRows, historyRows' Value and annotation fields) keeps the Field.

/** The values of the column called `name`; none when the frame has no such column (or no frame). */
export function column(frame: DataFrame | undefined, name: string): unknown[] {
  return frame?.fields.find((f) => f.name === name)?.values ?? [];
}

/** Whether the frame has a column called `name`. */
export const hasColumn = (frame: DataFrame | undefined, name: string): boolean =>
  !!frame?.fields.some((f) => f.name === name);

/** The columns called `names`, in that order (an empty one for a name the frame lacks). */
export const columns = (frame: DataFrame | undefined, ...names: string[]): unknown[][] =>
  names.map((n) => column(frame, n));

/** The column's values as strings; a missing value is the empty string. */
export const strings = (frame: DataFrame | undefined, name: string): string[] =>
  column(frame, name).map((v) => String(v ?? ''));

/** The frame's `meta.custom` (the answer's source-neutral side data); an empty object when it has none. */
export const custom = (frame: DataFrame | undefined): Record<string, unknown> =>
  (frame?.meta?.custom as Record<string, unknown> | undefined) ?? {};
