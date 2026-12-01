import React, { useState } from 'react';
import { Button, ConfirmModal, Input, Stack, TextArea } from '@grafana/ui';

import { ConnectionsDraft, secretIsSet, SecretKey } from './connections';
import { Setting, WIDTH } from './Setting';

/** What a set secret shows instead of its value. */
const MASK = '••••••••';

interface Common {
  label: string;
  description?: string;
  env?: string;
  managed: boolean;
  error?: string;
}

interface TextProps extends Common {
  /** The control's accessible name. */
  aria: string;
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  width?: number;
  /** The default, for a provisioned page that has no value. */
  fallback?: string;
}

/** A text setting: an Input in an editable page, a read-only row in a provisioned one. */
export function TextSetting({ aria, value, onChange, placeholder, width = WIDTH.id, ...c }: TextProps) {
  return (
    <Setting {...c} value={value}>
      <Input
        width={width}
        aria-label={aria}
        placeholder={placeholder}
        value={value}
        onChange={(e) => onChange(e.currentTarget.value)}
      />
    </Setting>
  );
}

interface SecretProps extends Common {
  aria: string;
  secretKey: SecretKey;
  draft: ConnectionsDraft;
  /** Which secrets the running plugin has (else Grafana's secureJsonFields). */
  fields?: Record<string, boolean>;
  onChange: (patch: Partial<ConnectionsDraft>) => void;
  /** A multi-line value, such as a PEM: a text area instead of a password field. */
  multiline?: boolean;
  /** Makes a new value (the Generate button). */
  generate?: () => string;
  /** Resetting a set secret asks first, with this. */
  confirmReset?: { title: string; body: string; confirmText: string };
}

/**
 * A secret: dots when it is set (with Reset), a password field when it isn't (with Generate where it can be made);
 * provisioned, Set or Not set. A secret is typed here and never shown again.
 */
export function SecretSetting({
  aria,
  secretKey,
  draft,
  fields,
  onChange,
  generate,
  confirmReset,
  multiline,
  ...c
}: SecretProps) {
  const [confirming, setConfirming] = useState(false);
  const set = secretIsSet(draft, secretKey, fields);
  const typed = draft.secrets[secretKey];
  const put = (v: string) => onChange({ secrets: { ...draft.secrets, [secretKey]: v } });
  const stored = set && typed === undefined;
  return (
    <Setting {...c} value={set ? 'Set' : 'Not set'}>
      {stored ? (
        <Stack gap={1}>
          <Input width={WIDTH.short} aria-label={aria} disabled value={MASK} />
          <Button variant="secondary" onClick={() => (confirmReset ? setConfirming(true) : put(''))}>
            Reset
          </Button>
          {confirmReset && (
            <ConfirmModal
              isOpen={confirming}
              title={confirmReset.title}
              body={confirmReset.body}
              confirmText={confirmReset.confirmText}
              onConfirm={() => {
                setConfirming(false);
                put('');
              }}
              onDismiss={() => setConfirming(false)}
            />
          )}
        </Stack>
      ) : (
        <Stack gap={1}>
          {multiline ? (
            <TextArea
              rows={6}
              cols={WIDTH.id}
              aria-label={aria}
              value={typed ?? ''}
              onChange={(e) => put(e.currentTarget.value)}
            />
          ) : (
            <Input
              width={WIDTH.id}
              type="password"
              aria-label={aria}
              value={typed ?? ''}
              onChange={(e) => put(e.currentTarget.value)}
            />
          )}
          {generate && (
            <Button variant="secondary" onClick={() => put(generate())}>
              Generate
            </Button>
          )}
        </Stack>
      )}
    </Setting>
  );
}
