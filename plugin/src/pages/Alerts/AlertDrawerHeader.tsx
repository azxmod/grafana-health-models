import React from 'react';
import { IconName } from '@grafana/data';
import { Badge, Icon, LinkButton, Stack, Text } from '@grafana/ui';

import { TenantBadge } from '../../components/TenantBadge';
import { DrawerTitle } from '../../components/DrawerTitle';
import { acknowledgeUrl } from '../../routes';
import { typeIcon, typeLabel } from '../HealthModels/ModelRow';
import { severityColor } from './AlertList';
import { AlertStatus, AlertStatusBadge } from './AlertStatusBadge';

/** The alert drawer's title: the bell, the commitment, the severity and the status as badges. */
export function AlertDrawerTitle({
  title,
  severity,
  status,
  incident,
  tenant,
  icon = 'bell',
}: {
  title: string;
  /** The icon before the title (the bell). */
  icon?: IconName;
  severity?: string;
  status?: AlertStatus;
  /** The incident's running number, said before the name. */
  incident?: number;
  /** The model's tenant, only when the models have two or more. */
  tenant?: string;
}) {
  return (
    <DrawerTitle icon={icon} title={incident ? `#${incident} ${title}` : title}>
      {severity && <Badge color={severityColor(severity)} text={severity} />}
      {status && <AlertStatusBadge status={status} />}
      <TenantBadge name={tenant} />
    </DrawerTitle>
  );
}

interface FactsProps {
  /** The commitment, only when it differs from the entity the title names (empty: say nothing). */
  commitment?: string;
  /** The health model, its drawer, and its dashboard. */
  model?: string;
  /** Its type (its source's label): the button wears the model's own icon. */
  modelType?: string;
  modelLink?: string;
  onOpenModel?: () => void;
  dashboardLink?: string;
  /** The Azure alert Acknowledge acts on, when it can be acknowledged. */
  azureAlertId?: string;
}

/**
 * The row under the title, buttons like the model page's Open in dashboard: the health model (its page), Open in dashboard (its
 * dashboard, in a new tab) and Acknowledge for an Azure alert; the commitment when it isn't the entity the title names;
 * and why there is no card.
 */
export function AlertFacts({
  commitment,
  model,
  modelType,
  modelLink,
  onOpenModel,
  dashboardLink,
  azureAlertId,
}: FactsProps) {
  return (
    <Stack direction="column" gap={1}>
      <Stack gap={1} alignItems="center" wrap="wrap">
        {commitment && (
          <Text color="secondary">
            Commitment <Text color="primary">{commitment}</Text>
          </Text>
        )}
        {model && modelLink && (
          <LinkButton
            href={modelLink}
            variant="secondary"
            icon={typeIcon(modelType ?? '')}
            tooltip={typeLabel(modelType ?? '')}
            onClick={(e) => {
              if (onOpenModel && !e.metaKey && !e.ctrlKey && e.button === 0) {
                e.preventDefault();
                onOpenModel();
              }
            }}
          >
            {model}
          </LinkButton>
        )}
        {model && !modelLink && <Text>{model}</Text>}
        {dashboardLink && (
          <LinkButton
            href={dashboardLink}
            target="_blank"
            rel="noopener noreferrer"
            variant="secondary"
            icon="sitemap"
            tooltip="Opens the dashboard in a new tab"
          >
            Open in dashboard <Icon name="external-link-alt" size="sm" style={{ marginLeft: 4 }} />
          </LinkButton>
        )}
        {azureAlertId && (
          <LinkButton variant="secondary" icon="check" href={acknowledgeUrl(azureAlertId)}>
            Acknowledge
          </LinkButton>
        )}
      </Stack>
    </Stack>
  );
}
