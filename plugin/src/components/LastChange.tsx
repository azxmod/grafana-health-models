import React from 'react';
import { Text } from '@grafana/ui';

import { Change, lastChangeText } from '../models';

/**
 * "Last change: notifications off by admin, 1 Nov 19:58" under a box of the Model and team drawers; nothing without one.
 * The record is one per model or team, so a box says `about` its own fields: the change shows only where its text
 * names one of them.
 */
export function LastChange({ change, about }: { change?: Change; about?: RegExp }) {
  const text = about && change && !about.test(change.what) ? undefined : lastChangeText(change);
  return text ? (
    <Text color="secondary" variant="bodySmall">
      Last change: {text}
    </Text>
  ) : null;
}
