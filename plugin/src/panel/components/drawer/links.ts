import { PanelData } from '@grafana/data';

import { HealthGraphOptions } from '../../types';

/**
 * The datasource and model the drawer queries: the panel's query's (the graph or the model timeline), when the
 * drawer option is on and the panel isn't rendered as an image.
 */
export function drawerSourceOf(
  options: HealthGraphOptions,
  data: PanelData,
  replaceVariables: (s: string) => string
): { datasource: string; modelId: string } | undefined {
  const query = data.request?.targets[0] as { datasource?: { uid?: string }; modelId?: string } | undefined;
  const rendering = new URLSearchParams(window.location.search).get('render') === '1';
  return options.drawer && !rendering && query?.datasource?.uid && query.modelId
    ? { datasource: replaceVariables(query.datasource.uid), modelId: replaceVariables(query.modelId) }
    : undefined;
}

/** The card link and the nested model link for an entity, dashboard variables interpolated; "" without one. */
export function cardLinks(options: HealthGraphOptions, replaceVariables: (s: string) => string) {
  return {
    entityLink: (n: { id: string }) =>
      options.linkUrl ? replaceVariables(options.linkUrl.split('${__entity}').join(encodeURIComponent(n.id))) : '',
    nestedLink: (n: { nestedModel?: string }) =>
      n.nestedModel && options.nestedLinkUrl
        ? replaceVariables(options.nestedLinkUrl.split('${__model}').join(encodeURIComponent(n.nestedModel)))
        : '',
  };
}
