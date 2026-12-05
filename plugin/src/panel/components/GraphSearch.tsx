import React, { useEffect, useMemo, useRef, useState } from 'react';
import { GrafanaTheme2 } from '@grafana/data';
import { Input, useStyles2 } from '@grafana/ui';
import { css } from '@emotion/css';

import { STATE_COLORS } from '../data';
import { findCards } from '../search';
import type { GraphNode } from '../types';

/**
 * The graph's search: type part of an entity's name and the matching cards are listed (the title, and the model for an
 * entity of a nested model); Enter or a click picks the card as a click on it does, which brings it into view. The arrow
 * keys move through the list and Escape closes it.
 */
export function GraphSearch({
  nodes,
  onPick,
  onClose,
}: {
  nodes: GraphNode[];
  onPick: (id: string) => void;
  onClose: () => void;
}) {
  const s = useStyles2(getStyles);
  const [text, setText] = useState('');
  const [active, setActive] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => input.current?.focus(), []);
  const matches = useMemo(() => findCards(nodes, text), [nodes, text]);
  const pick = (i: number) => {
    const m = matches[i];
    if (m) {
      onPick(m.node.id);
      onClose();
    }
  };
  return (
    <div className={s.box} data-testid="graph-search" onClick={(e) => e.stopPropagation()}>
      <Input
        ref={input}
        value={text}
        placeholder="Find an entity"
        aria-label="Find an entity"
        onChange={(e) => {
          setText(e.currentTarget.value);
          setActive(0);
        }}
        onKeyDown={(e) => {
          if (e.key === 'Escape') {
            onClose();
          } else if (e.key === 'Enter') {
            pick(active);
          } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
            e.preventDefault();
            const step = e.key === 'ArrowDown' ? 1 : -1;
            setActive((a) => (matches.length ? (a + step + matches.length) % matches.length : 0));
          }
        }}
      />
      {text.trim() !== '' && (
        <ul className={s.list} role="listbox" aria-label="Matching entities">
          {matches.length === 0 && <li className={s.none}>No entity matches</li>}
          {matches.map((m, i) => (
            <li
              key={m.node.id}
              role="option"
              aria-selected={i === active}
              className={i === active ? `${s.item} ${s.activeItem}` : s.item}
              onMouseEnter={() => setActive(i)}
              onClick={() => pick(i)}
            >
              <span className={s.dot} style={{ background: STATE_COLORS[m.node.state] ?? STATE_COLORS.Unknown }} />
              <span className={s.title}>{m.node.title}</span>
              {m.model && <span className={s.model}>{m.model}</span>}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  box: css({
    position: 'absolute',
    top: theme.spacing(6),
    right: theme.spacing(0.5),
    width: 280,
    maxWidth: 'calc(100% - 16px)',
    padding: theme.spacing(0.5),
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.secondary,
    border: `1px solid ${theme.colors.border.weak}`,
    boxShadow: theme.shadows.z2,
    zIndex: 2,
  }),
  list: css({ listStyle: 'none', margin: theme.spacing(0.5, 0, 0), padding: 0, maxHeight: 280, overflowY: 'auto' }),
  item: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    padding: theme.spacing(0.5, 1),
    borderRadius: theme.shape.radius.default,
    cursor: 'pointer',
  }),
  activeItem: css({ background: theme.colors.action.hover }),
  none: css({ padding: theme.spacing(0.5, 1), color: theme.colors.text.secondary }),
  dot: css({ width: 8, height: 8, borderRadius: '50%', flex: 'none' }),
  title: css({ minWidth: 0, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }),
  model: css({
    marginLeft: 'auto',
    paddingLeft: theme.spacing(1),
    color: theme.colors.text.secondary,
    fontSize: theme.typography.bodySmall.fontSize,
    whiteSpace: 'nowrap',
  }),
});
