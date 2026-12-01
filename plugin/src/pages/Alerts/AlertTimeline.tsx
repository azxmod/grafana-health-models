import React, { useEffect, useRef, useState } from 'react';
import { css } from '@emotion/css';
import { dateTimeFormat, GrafanaTheme2 } from '@grafana/data';
import { Alert, Icon, Modal, Text, useStyles2 } from '@grafana/ui';

import { errorMessage } from '../../backend';
import { Section } from '../../components/Section';
import { SkeletonTimeline } from '../../components/Skeleton';
import { tableEmpty, tableGrid, tableList, tableRow } from '../../components/listTable';
import { formatShortTime, formatUserTime, userTimeZone } from '../../userTime';
import { imageUrl, readTimeline, Timeline, TimelineOf } from './timelineResource';
import { foldReleased, spanEnd, timelineLine } from './timelineText';

interface Props {
  /** The alert: one of its cards, or its model, entity and when it fired. */
  of: TimelineOf;
  /** A team's name by its ID. */
  teamName: (id: string) => string;
  /** Scroll to the section once it has loaded (the card's Timeline link). */
  scrollTo?: boolean;
  /** Read again when this changes (something was muted or resolved). */
  version?: number;
  /** The alert is still open: the span in the box's header runs to now. */
  open?: boolean;
  /** The timeline was read: the alert's facts it carries (a drawer with no open card shows them). */
  onLoaded?: (t: Timeline) => void;
}

/** A time of day in the user's time zone, with the date when the span crosses midnight. */
const clock = (ms: number, withDate: boolean) =>
  dateTimeFormat(ms, { timeZone: userTimeZone(), format: withDate ? 'MMM D, HH:mm' : 'HH:mm' });

/** What an empty timeline says: an alert from before the events were recorded says from when they are. */
function emptyText(t: Timeline): string {
  if (t.recordedFrom > 0 && (!t.alert.fired || t.alert.fired < t.recordedFrom)) {
    return `Events are recorded from ${formatShortTime(t.recordedFrom)}.`;
  }
  return 'No events were recorded for this alert.';
}

/**
 * The Timeline box of an alert's drawer: one row per event from fired to closed, oldest first, as time | icon and name |
 * what happened (timelineLine), with the tree's image of the moment under the text of the rows that have one. The
 * box's header says the span, "12:20 – 12:45", or "12:20 – now" while the alert is open. Events are recorded from the
 * day the plugin began to write them.
 */
export function AlertTimeline({ of, teamName, scrollTo, version, open, onLoaded }: Props) {
  const s = useStyles2(getStyles);
  const [timeline, setTimeline] = useState<Timeline>();
  const [failure, setFailure] = useState<string>();
  const [enlarged, setEnlarged] = useState<string>();
  const loaded = useRef(onLoaded);
  useEffect(() => {
    loaded.current = onLoaded;
  });
  const box = useRef<HTMLDivElement>(null);
  const key = JSON.stringify(of);

  useEffect(() => {
    let live = true;
    readTimeline(JSON.parse(key)).then(
      (t) => {
        if (live) {
          setTimeline(t);
          loaded.current?.(t);
        }
      },
      (e) => live && setFailure(errorMessage(e))
    );
    return () => {
      live = false;
    };
  }, [key, version]);

  useEffect(() => {
    if (scrollTo && timeline) {
      box.current?.scrollIntoView?.({ block: 'start' });
    }
  }, [scrollTo, timeline]);

  const events = foldReleased(timeline?.events ?? []);
  let span: string | undefined;
  if (events.length > 0) {
    const first = events[0].at;
    const last = spanEnd(events, !!open);
    const day = (ms: number) => formatUserTime(ms).slice(0, 10);
    const dates = day(first) !== day(last);
    span = `${clock(first, !!dates)} – ${open ? 'now' : clock(last, !!dates)}`;
  }

  return (
    <div ref={box} data-testid="alert-timeline">
      <Section
        title="Timeline"
        actions={
          span ? (
            <Text color="secondary" variant="bodySmall">
              {span}
            </Text>
          ) : undefined
        }
      >
        {failure && (
          <Alert severity="error" title="Can't read the timeline">
            {failure}
          </Alert>
        )}
        {!failure && !timeline && <SkeletonTimeline count={3} testId="alert-timeline-loading" />}
        {timeline && events.length === 0 && (
          <div className={s.empty}>
            <Text color="secondary">{emptyText(timeline)}</Text>
          </div>
        )}
        {events.length > 0 && (
          <ul className={s.list}>
            {events.map((e, i) => {
              const line = timelineLine(e, teamName);
              const dates = span?.includes(',') ?? false;
              return (
                <li key={`${e.at}-${e.kind}-${i}`} className={s.row} data-kind={e.kind}>
                  <span className={s.time} title={formatUserTime(e.at)}>
                    {clock(e.at, dates)}
                  </span>
                  <span className={s.name}>
                    {line.link ? (
                      <a
                        className={s.postLink}
                        href={line.link}
                        target="_blank"
                        rel="noopener noreferrer"
                        title="Open the message in the chat"
                        aria-label="Open the message in the chat"
                      >
                        <Icon name={line.icon} />
                      </a>
                    ) : line.dot ? (
                      <span className={s.dot} style={{ background: line.dot }} aria-hidden />
                    ) : (
                      <Icon name={line.icon} />
                    )}
                    {line.name}
                  </span>
                  <span className={s.what}>
                    {line.text && <span>{line.text}</span>}
                    {e.image && (
                      <button
                        type="button"
                        className={s.thumb}
                        aria-label="Enlarge the image of the tree at this moment"
                        onClick={() => setEnlarged(e.image)}
                      >
                        <img src={imageUrl(e.image)} alt="The tree at this moment" loading="lazy" />
                      </button>
                    )}
                  </span>
                </li>
              );
            })}
          </ul>
        )}
      </Section>
      {enlarged && (
        <Modal title="The tree at this moment" isOpen onDismiss={() => setEnlarged(undefined)}>
          <img src={imageUrl(enlarged)} alt="The tree at this moment" className={s.full} />
        </Modal>
      )}
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  list: css({ ...tableList(), '--table-x': '0px' }),
  // Rows are top-aligned, so the time and the name sit on the first line of a row that has an image under its text
  row: css({
    ...tableGrid(theme),
    ...tableRow(theme),
    alignItems: 'start',
    padding: theme.spacing(1, 0),
    gridTemplateColumns: '84px 150px minmax(0, 1fr)',
    '@media (max-width: 700px)': {
      gridTemplateColumns: '70px minmax(0, 1fr)',
      '& > :nth-child(3)': { gridColumn: '1 / -1' },
    },
  }),
  time: css({ color: theme.colors.text.secondary, fontVariantNumeric: 'tabular-nums', lineHeight: '20px' }),
  name: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    fontWeight: theme.typography.fontWeightMedium,
    lineHeight: '20px',
  }),
  // The Posted icon that opens the message: in the link color, brighter on hover; a post without a link has the plain icon
  postLink: css({
    display: 'inline-flex',
    color: theme.colors.text.link,
    borderRadius: theme.shape.radius.default,
    '&:hover': { color: theme.colors.text.maxContrast, background: theme.colors.action.hover },
  }),
  what: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.5),
    lineHeight: '20px',
    overflowWrap: 'anywhere',
  }),
  // The state's dot takes the icon's place: the same 16 px box, so the names line up
  dot: css({ width: 8, height: 8, margin: '0 4px', flexShrink: 0, borderRadius: '50%' }),
  thumb: css({
    alignSelf: 'flex-start',
    padding: 0,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: 'none',
    cursor: 'zoom-in',
    lineHeight: 0,
    overflow: 'hidden',
    img: { width: 160, maxWidth: '100%', height: 'auto' },
  }),
  full: css({ maxWidth: '100%', maxHeight: '75vh' }),
  empty: css({ ...tableEmpty(theme), '--table-x': '0px' }),
});
