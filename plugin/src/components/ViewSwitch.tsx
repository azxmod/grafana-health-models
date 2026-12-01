import React from 'react';
import { RadioButtonGroup } from '@grafana/ui';

/**
 * The views of a page as a small segmented control at the left of the content row (Models: All | Favorites, Alerts:
 * Firing | History, Maintenance: Scheduled | Past, Settings: Teams | Resource types), so that nothing looks like a
 * second row of tabs. The value is a `?tab=` in the URL, the first option has none.
 */
export function ViewSwitch<T extends string>({
  options,
  value,
  onChange,
  label,
}: {
  options: Array<{ value: T; label: string }>;
  value: T;
  onChange: (value: T) => void;
  label: string;
}) {
  return <RadioButtonGroup size="sm" aria-label={label} options={options} value={value} onChange={onChange} />;
}
