import React from 'react';
import { Stack, Text } from '@grafana/ui';

import { Section } from '../../components/Section';

/**
 * The Cause box of a "can't read" card's drawer, in place of the Handle box (there is nothing to mute or resolve): the
 * cause in a sentence, then what the drawer has to say under it (an open card: that it closes by itself; a closed one:
 * how it ended).
 */
export function ReadErrorCause({ cause, children }: { cause?: string; children?: React.ReactNode }) {
  return (
    <Section title="Cause">
      <Stack direction="column" gap={1}>
        {cause && <Text>{cause}</Text>}
        {children}
      </Stack>
    </Section>
  );
}
