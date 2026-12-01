import React from 'react';
import { DataFrame } from '@grafana/data';

import { Section } from '../../../components/Section';
import { SkeletonRows } from '../../../components/Skeleton';
import { SignalsList, signalRows } from '../entity/SignalsList';

interface Props {
  /** The signals answer (refId signals). */
  data: DataFrame[];
  timeZone: string;
}

/**
 * Each signal's state and current value: the tile's Signals list without Type and the query icon; no section for an
 * entity without signals.
 */
export function SignalsSection({ data, timeZone }: Props) {
  const frames = data.filter((f) => f.refId === 'signals');
  if (signalRows(frames).length === 0) {
    return null;
  }
  return (
    <Section title="Signals">
      <SignalsList frames={frames} timeZone={timeZone} compact />
    </Section>
  );
}

/** The Signals box while the entity is read. */
export function SignalsSkeleton() {
  return (
    <Section title="Signals">
      <SkeletonRows count={1} />
    </Section>
  );
}
