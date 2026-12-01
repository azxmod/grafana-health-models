import { appResource, getResource } from '../../resource';

/** What the app's resource GET /custom/status says that the Custom models tab shows. */
export interface CustomStatus {
  /** The models folder; '' when none is configured. */
  dir: string;
  /** The models that loaded, each with where it comes from: a file of the folder or the custom models API. */
  models?: Array<{ name: string; file: string; source: 'folder' | 'api' }>;
}

export function readCustomStatus(): Promise<CustomStatus> {
  return getResource<CustomStatus>(appResource('custom/status'));
}
