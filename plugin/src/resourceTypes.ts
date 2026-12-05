/**
 * The resource type catalogs as the Resource types page reads and changes them (docs/contributing/design/resource-types.md): the
 * app's resource GET resource-types (every catalog with its shipped rows, your changes and the effective rows), PUT,
 * POST upload and DELETE resource-types/<name>, and the YAML downloads. Mirrors pkg/engine/healthmodels/resourcetypes: the
 * shape rule that says which catalog a type belongs to (catalogOf; a Jest test holds it to the Go cases).
 */
import { appResource, deleteResource, getResource, postResource, putResource } from './resource';

import type { Change } from './models';

export type CatalogName = 'azure' | 'aws' | 'gcp' | 'custom';

/** The catalogs in the order of the tabs, with the tab's label. */
export const CATALOGS: Array<{ name: CatalogName; label: string }> = [
  { name: 'azure', label: 'Azure' },
  { name: 'aws', label: 'AWS' },
  { name: 'gcp', label: 'GCP' },
  { name: 'custom', label: 'Custom' },
];

/** One row of a catalog; a hidden row has only its type. */
export interface TypeRow {
  type: string;
  name?: string;
  icon?: string;
  hidden?: boolean;
}

/** One catalog in GET resource-types. */
export interface Catalog {
  name: CatalogName;
  /** The revision of the catalog's stored changes (0: none): a save, an upload or a reset sends it back. */
  rev: number;
  /** The plugin's rows (none for custom). */
  shipped: TypeRow[];
  /** Your changes: edited, added and hidden rows (custom: all its rows). */
  changes: TypeRow[];
  /** What the cards use; a hidden shipped row is there as {type, hidden}. */
  effective: TypeRow[];
  lastChange?: Change;
}

export interface CatalogsReply {
  catalogs: Catalog[];
  /** The icon names a row may use. */
  icons: string[];
}

/** What a file would change against the shipped rows (the upload preview). */
export interface UploadCounts {
  renamed: number;
  added: number;
  hidden: number;
  equal: number;
}

/**
 * The catalog a type belongs to, by the identifier's shape: Publisher.Service/type[/subtype] is Azure,
 * AWS::Service::Resource is AWS, <service>.googleapis.com/Type is GCP, anything else is Custom.
 */
export function catalogOf(typeId: string): CatalogName {
  const t = typeId.trim();
  if (t.length > 5 && t.slice(0, 5).toLowerCase() === 'aws::') {
    return 'aws';
  }
  const slash = t.indexOf('/');
  if (slash < 0 || slash === t.length - 1) {
    return 'custom';
  }
  const first = t.slice(0, slash);
  if (first.toLowerCase().endsWith('.googleapis.com')) {
    return 'gcp';
  }
  if (first.includes('.') && !first.startsWith('.') && !first.endsWith('.') && !/[ \t]/.test(first)) {
    return 'azure';
  }
  return 'custom';
}

/** Says on which tab a type belongs ("an Azure type: edit it in the Azure catalog"). */
export function tabHint(typeId: string): string {
  const own = catalogOf(typeId);
  const label = CATALOGS.find((c) => c.name === own)!.label;
  return `${own === 'azure' || own === 'aws' ? 'an' : 'a'} ${own === 'custom' ? 'custom' : label} type: edit it in the ${label} catalog`;
}

const base = appResource('resource-types');

export function readCatalogs(): Promise<CatalogsReply> {
  return getResource<CatalogsReply>(base);
}

/** Saves the catalog's rows (the effective ones; the backend stores the difference from the shipped rows). */
export function saveCatalog(
  name: CatalogName,
  types: TypeRow[],
  read: { rev: number; base: TypeRow[] }
): Promise<Catalog> {
  return putResource<Catalog>(`${base}/${name}?rev=${read.rev}`, { types, base: read.base });
}

/** Back to the shipped rows (not for custom). */
export function resetCatalog(name: CatalogName, rev: number): Promise<Catalog> {
  return deleteResource<Catalog>(`${base}/${name}?rev=${rev}`);
}

const yamlBody = { headers: { 'Content-Type': 'application/yaml' } };

/** What a catalog file would change, without storing anything. */
export function previewUpload(name: CatalogName, yaml: string): Promise<{ counts: UploadCounts; changes: number }> {
  return postResource(`${base}/${name}/upload?preview=1`, yaml, yamlBody);
}

/** Replaces your changes with the file's differences from the shipped rows (custom: all its rows). */
export function uploadCatalog(name: CatalogName, yaml: string, rev: number): Promise<Catalog> {
  return postResource<Catalog>(`${base}/${name}/upload?rev=${rev}`, yaml, yamlBody);
}

/** The download link: the effective catalog, or only your changes. */
export const downloadUrl = (name: CatalogName, changes: boolean) =>
  `${base}/${name}.yaml${changes ? '?changes=1' : ''}`;
