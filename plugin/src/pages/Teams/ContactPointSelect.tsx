import React, { useEffect, useState } from 'react';
import { Combobox } from '@grafana/ui';

import { listContactPoints } from '../../teams';

interface Props {
  /** The contact point's name. */
  value: string;
  onChange: (name: string) => void;
  disabled?: boolean;
}

/** Grafana's contact points, by name, as the app lists them (a team admin can't list them in Grafana). */
export function ContactPointSelect({ value, onChange, disabled }: Props) {
  const options = useContactPoints(value);
  return (
    <Combobox
      width={28}
      disabled={disabled}
      aria-label="Contact point"
      options={options}
      value={value || null}
      placeholder="None"
      isClearable
      onChange={(o) => onChange(o?.value ?? '')}
    />
  );
}

function useContactPoints(current: string): Array<{ value: string; label: string }> {
  const [names, setNames] = useState<string[]>([]);
  useEffect(() => {
    listContactPoints()
      .then(setNames)
      .catch(() => setNames([]));
  }, []);
  // A saved contact point the list doesn't show (not readable, or deleted) stays visible
  const all = Array.from(new Set(current ? [...names, current] : names)).sort();
  return all.map((n) => ({ value: n, label: n }));
}
