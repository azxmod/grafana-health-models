import { config, getBackendSrv } from '@grafana/runtime';

import { copyText } from './clipboard';
import { modelPath } from './routes';

/** What the model page's Copy link copied: a Grafana short link, or the full address when Grafana would not make one (`why`). */
export interface CopiedLink {
  url: string;
  short: boolean;
  /** The short link failed: what Grafana answered. */
  why?: string;
  /** Neither the clipboard API nor the fallback worked: the page shows the address to copy by hand. */
  manual: boolean;
}

/**
 * The path of a model's page as Grafana's short links want it, relative to its sub-URL (no leading slash): the model,
 * the open tab, the picked entity and the Alerts tab's view and filters, whatever the address has, but not the trail
 * (`from`): a shared link opens the model on its own.
 */
export function sharePath(modelId: string, params: URLSearchParams): string {
  const q = new URLSearchParams(params);
  q.delete('from');
  return `${modelPath(modelId)}${q.size ? `?${q}` : ''}`;
}

/** The address of a page path (as `sharePath`) in this Grafana, the sub-URL included. */
export function fullAddress(path: string): string {
  return `${window.location.origin}${config.appSubUrl}/${path}`;
}

/**
 * Asks Grafana for a short link (`<root>/goto/<key>`) to the path, through the app platform's Short URL API (any
 * signed-in user may create one; the older `POST /api/short-urls` is deprecated). The key is the created object's name.
 */
export async function createShortLink(path: string): Promise<string> {
  const created = await getBackendSrv().post<{ metadata: { name: string } }>(
    `/apis/shorturl.grafana.app/v1beta1/namespaces/${config.namespace}/shorturls`,
    {
      apiVersion: 'shorturl.grafana.app/v1beta1',
      kind: 'ShortURL',
      metadata: { generateName: 's' },
      spec: { path },
    }
  );
  const root = config.appUrl.endsWith('/') ? config.appUrl : `${config.appUrl}/`;
  return `${root}goto/${created.metadata.name}?orgId=${config.bootData.user.orgId}`;
}

/**
 * Copies a short link to the path; when Grafana can't make one (the call fails, the viewer lacks the right, an old
 * Grafana) the full address is copied instead and `why` says what happened.
 */
export async function copyShareLink(path: string, create = createShortLink): Promise<CopiedLink> {
  let url: string;
  let why: string | undefined;
  try {
    url = await create(path);
  } catch (e) {
    url = fullAddress(path);
    const err = e as { status?: number; statusText?: string; data?: { message?: string }; message?: string };
    why = err.data?.message ?? err.message ?? err.statusText ?? (err.status ? `HTTP ${err.status}` : 'unknown error');
  }
  return { url, short: !why, why, manual: !(await copyText(url)) };
}
