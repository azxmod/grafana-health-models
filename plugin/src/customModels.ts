/**
 * The client of the custom models API as the pages use it (docs/reference/custom-models-api.md, pkg/features/custommodels):
 * Grafana Admins add, replace, download and delete custom health models from the Models page and the model page. The
 * text is YAML, validated by the parser of the model files; a model made here is the same stored model as one a
 * service account put.
 */
import { getBackendSrv } from '@grafana/runtime';

import { appResource, deleteResource, getResource, putResource } from './resource';
import { Change } from './models';

const base = appResource('custom-models');

/** The ID prefix of a custom model (pkg/engine/sources/custom/format Prefix). */
const PREFIX = 'custom/';

/** One model of GET custom-models: where it is from, and for a stored one its revision and last change. */
export interface ListedModel {
  name: string;
  source: 'folder' | 'api';
  file?: string;
  rev?: number;
  lastChange?: Change;
}

/** A model's name from its ID, or undefined for a model of another source. */
export const customNameOf = (id: string): string | undefined =>
  id.toLowerCase().startsWith(PREFIX) ? id.slice(PREFIX.length) : undefined;

export const listCustomModels = async (): Promise<ListedModel[]> =>
  (await getResource<{ models: ListedModel[] }>(base)).models;

/** The text of a model's file: written from the stored definition, or the folder's file as it is. */
export const readModelYaml = (name: string): Promise<string> =>
  getBackendSrv().get<string>(`${base}/${encodeURIComponent(name)}.yaml`, undefined, undefined, {
    responseType: 'text',
    showErrorAlert: false,
  });

/**
 * Makes or replaces the model; `rev` is the revision read (a stale one is a 409). Without a `rev` the save only creates:
 * a name that is stored by now is a 412 (`isExists`), so a model another person added meanwhile is never overwritten.
 */
export const putModelYaml = (name: string, yaml: string, rev?: number): Promise<unknown> =>
  putResource(`${base}/${encodeURIComponent(name)}${rev !== undefined ? `?rev=${rev}` : ''}`, yaml, {
    headers: { 'Content-Type': 'application/yaml', ...(rev === undefined ? { 'If-None-Match': '*' } : {}) },
  });

/** Whether a save was refused because the model it creates is stored by now. */
export const isExists = (e: unknown): boolean => (e as { status?: number } | undefined)?.status === 412;

export const deleteCustomModel = (name: string, rev?: number): Promise<unknown> =>
  deleteResource(`${base}/${encodeURIComponent(name)}${rev !== undefined ? `?rev=${rev}` : ''}`);

/**
 * The `name:` of the file's top level, which is the model's name; undefined when there is none. A line of a nested
 * mapping is indented, so only a key at the left edge counts.
 */
export function yamlName(text: string): string | undefined {
  const m = /^name:[ \t]*(?:"([^"\n]*)"|'([^'\n]*)'|([^\s#'"][^\n#]*?))[ \t]*(?:#.*)?$/m.exec(text);
  return m ? (m[1] ?? m[2] ?? m[3])?.trim() || undefined : undefined;
}

/** The parser's errors of a refused save, one per line (the answer's `errors`, else its message). */
export function validationErrors(e: unknown): string[] {
  const err = e as { status?: number; data?: { message?: string; errors?: string[] } } | undefined;
  if (err?.status === 400 && err.data?.errors?.length) {
    return err.data.errors;
  }
  return [];
}
