import React, { ReactNode, useCallback, useEffect, useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Icon, IconName, useStyles2 } from '@grafana/ui';

const SHOWN_MS = 4000;

/**
 * useSavedNote is the confirmation of what was just done, on every page and in every drawer (no toast, which would
 * cover a drawer's header): `show(word)` makes a one-word note ("Saved", "Sent"), `note` renders it and `status(changed)`
 * renders "Unsaved changes" while `changed`, else the note, in the same spot and style. Put it next to the button that
 * was clicked, or, where that button goes away (a drawer that closes, a row that is removed), at the top row of the
 * page. The note fades out by itself after about 4 s and has nothing to close.
 */
export function useSavedNote(): {
  note: ReactNode;
  show: (text: string) => void;
  status: (changed: boolean) => ReactNode;
} {
  const [shown, setShown] = useState<{ text: string; id: number }>();
  const show = useCallback((text: string) => setShown({ text, id: Date.now() }), []);
  useEffect(() => {
    if (!shown) {
      return;
    }
    const t = setTimeout(() => setShown(undefined), SHOWN_MS);
    return () => clearTimeout(t);
  }, [shown]);
  const note = shown && <NoteText key={shown.id} tone="success" icon="check" text={shown.text} fades />;
  return { note, show, status: (changed) => (changed ? <UnsavedNote /> : note) };
}

/** UnsavedNote is "Unsaved changes", in the note's size and style, warning color. */
export function UnsavedNote() {
  return <NoteText tone="warning" text="Unsaved changes" />;
}

function NoteText({
  tone,
  icon,
  text,
  fades,
}: {
  tone: 'success' | 'warning';
  icon?: IconName;
  text: string;
  fades?: boolean;
}) {
  const s = useStyles2(getStyles);
  return (
    <span
      className={`${s.note} ${tone === 'success' ? s.success : s.warning} ${fades ? s.fade : ''}`}
      role={fades ? 'status' : undefined}
      data-testid={fades ? 'saved-note' : 'unsaved-note'}
    >
      {icon && <Icon name={icon} size="sm" />} {text}
    </span>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  note: css({ fontSize: theme.typography.bodySmall.fontSize }),
  success: css({ color: theme.colors.success.text }),
  warning: css({ color: theme.colors.warning.text }),
  fade: css({
    '@media (prefers-reduced-motion: no-preference)': {
      animation: 'saved-note-fade 4s ease-in forwards',
    },
    '@keyframes saved-note-fade': {
      '0%, 70%': { opacity: 1 },
      '100%': { opacity: 0 },
    },
  }),
});
