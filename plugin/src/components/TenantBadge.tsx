import React from 'react';
import { Badge } from '@grafana/ui';

/**
 * The tenant in a drawer's title row, after the owner or status badge: neutral, a small icon, the hint "Tenant" (an
 * Azure model's also names its scope, e.g. "Subscription <id>"). Callers show it only when the models have two or more
 * tenants.
 */
export function TenantBadge({ name, scopeLabel, scope }: { name?: string; scopeLabel?: string; scope?: string }) {
  if (!name) {
    return null;
  }
  const hint = scope ? `Tenant · ${scopeLabel || 'Scope'} ${scope}` : 'Tenant';
  return (
    <span data-testid="tenant-badge">
      <Badge color="darkgrey" icon="cloud" text={name} tooltip={hint} />
    </span>
  );
}
