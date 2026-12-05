import React from 'react';
import { css } from '@emotion/css';
import { Badge, Icon, Stack, Text, useStyles2 } from '@grafana/ui';

import { ModelStatus } from '../../components/AppConfig/status';
import { CrossFade } from '../../components/CrossFade';
import { NestedInChip } from '../../components/NestedInChip';
import { TenantBadge } from '../../components/TenantBadge';
import { STATE_COLORS } from '../../panel/data';
import { typeIcon } from '../HealthModels/ModelRow';
import type { Row } from './row';

/**
 * The model page's title: the model's type icon, name, state, owner, tenant and the "Nested in" chip. They crossfade
 * to the next model's, so the title doesn't shift. The name is never the ID while it loads (`name` is from modelNames).
 */
export function ModelPageTitle({
  id,
  row,
  status,
  name,
}: {
  id: string;
  row?: Row;
  status?: ModelStatus;
  name: string;
}) {
  const s = useStyles2(getStyles);
  const state = row?.status.state;
  return (
    <Stack gap={1.5} alignItems="center" wrap="nowrap" minWidth={0}>
      {/* The name, state and owner crossfade to the next model's (the old ones leave over the new place: no shift) */}
      <CrossFade id={id}>
        {/* No icon until the type is known; its room is kept so the title doesn't shift when it appears */}
        {(row?.status.type ?? status?.type) ? (
          <Icon name={typeIcon(row?.status.type ?? status?.type ?? '')} size="xl" />
        ) : (
          <span style={{ width: 32, height: 32, flex: 'none' }} aria-hidden />
        )}
        <span className={s.name} title={name}>
          <Text element="h1" variant="h1" data-testid="model-page-title">
            {name}
          </Text>
        </span>
        {state && (
          <span
            className={s.chip}
            data-testid="model-page-state"
            style={{ color: STATE_COLORS[state as keyof typeof STATE_COLORS] ?? STATE_COLORS.Unknown }}
          >
            ● {state}
          </span>
        )}
        {state && (
          <span className={s.chip} data-testid="model-page-owner">
            <Badge color={row?.owner ? 'blue' : 'orange'} text={row?.owner ? row.owner.name : 'No owner'} />
          </span>
        )}
        {row?.tenantShown && (
          <span className={s.tenant} title={row.tenantName}>
            <TenantBadge name={row.tenantName} scopeLabel={row.status.scopeLabel} scope={row.status.scope} />
          </span>
        )}
        <span className={s.chip}>
          <NestedInChip models={row?.status.usedByModels} />
        </span>
      </CrossFade>
    </Stack>
  );
}

const getStyles = () => ({
  // The name stays on one line, cut with an ellipsis (the whole name is its title); the chips after it keep their size
  name: css({
    minWidth: 0,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
    '& h1': { margin: 0, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' },
  }),
  chip: css({ flex: 'none', whiteSpace: 'nowrap' }),
  // A long tenant name is cut with an ellipsis (the whole name is the tooltip), never wrapping the title
  tenant: css({
    minWidth: 0,
    maxWidth: 260,
    display: 'inline-flex',
    '& div, & span': { minWidth: 0, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' },
  }),
});
