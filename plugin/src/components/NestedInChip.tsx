import React from 'react';
import { css } from '@emotion/css';
import { Badge, Dropdown, Menu } from '@grafana/ui';

import { modelUrl } from '../routes';
import { lastSegment, type UsedByModel } from './AppConfig/status';

/**
 * "Nested in N" in a model page's title row after the tenant, for a shared model (two or more models reference it): a
 * quiet chip that opens the list of those models, each a link to its page with the nesting entity picked. A main
 * model, and one only one model nests (the graph's row above says it), have none.
 */
export function NestedInChip({ models }: { models: UsedByModel[] | undefined }) {
  const list = models ?? [];
  if (list.length < 2) {
    return null;
  }
  const menu = (
    <Menu>
      {list.map((m) => (
        <Menu.Item
          key={m.model}
          label={m.name || lastSegment(m.model)}
          description={m.entities.length === 1 ? m.entities[0] : `${m.entities.length} entities`}
          url={modelUrl(m.model, undefined, m.entities[0])}
        />
      ))}
    </Menu>
  );
  return (
    <Dropdown overlay={menu} placement="bottom-start">
      <button
        type="button"
        className={styles}
        data-testid="nested-in-chip"
        aria-label={`Nested in ${list.length} models`}
      >
        <Badge color="darkgrey" icon="angle-down" text={`Nested in ${list.length}`} />
      </button>
    </Dropdown>
  );
}

const styles = css({ background: 'none', border: 0, padding: 0, cursor: 'pointer' });
