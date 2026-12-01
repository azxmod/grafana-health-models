import React from 'react';
import { css } from '@emotion/css';
import { DataFrame, GrafanaTheme2 } from '@grafana/data';
import { useStyles2 } from '@grafana/ui';

import { format, marksByEntity } from '../historyRows';

/** The entity's data annotations in the time range, newest first (the annotations query's frames). */
export const notesOf = (frames: DataFrame[] | undefined) =>
  [...marksByEntity(frames).values()].flat().sort((a, b) => b.at - a.at);

/** The drawer's Data annotations tab: a sentence, then a table of time, text and tags. */
export function AnnotationNotes({ frames, timeZone }: { frames: DataFrame[] | undefined; timeZone: string }) {
  const s = useStyles2(getStyles);
  const notes = notesOf(frames);
  return (
    <>
      <p className={s.none}>This entity&apos;s data annotations in the selected time range.</p>
      {notes.length > 0 && (
        <table className={s.notes}>
          <thead>
            <tr>
              <th>Time</th>
              <th>Text</th>
              <th>Tags</th>
            </tr>
          </thead>
          <tbody>
            {notes.map((n, i) => (
              <tr key={`${n.at}-${i}`}>
                <td className={s.time}>{format(n.at, timeZone)}</td>
                <td>{n.text}</td>
                <td>{n.tags.join(', ')}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  notes: css`
    width: 100%;
    border-collapse: collapse;
    th,
    td {
      padding: ${theme.spacing(0.5, 1)};
      text-align: left;
      vertical-align: top;
      border-bottom: 1px solid ${theme.colors.border.weak};
    }
  `,
  time: css`
    white-space: nowrap;
  `,
  none: css`
    color: ${theme.colors.text.secondary};
  `,
});
