import React from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { IconButton, Text, useStyles2 } from '@grafana/ui';

/** What is selected for one model: the topmost picks with their titles, none for all its entities. */
export interface SelectedEntry {
  id: string;
  modelId: string;
  label: string;
  items: Array<{ id: string; title: string }>;
}

/** One model's pick in the targets modal: chosen entities, none for the Model (all its entities). */
export interface Pick {
  modelId: string;
  entities: string[];
}

interface Props {
  list: SelectedEntry[];
  /** How many picks: a model that is all its entities counts one, a narrowed model one per entity. */
  count: number;
  /** Changes a model's pick (key: the lower-case model ID); none removes the model from the targets. */
  onSet: (id: string, pick: Pick | undefined) => void;
}

/**
 * The right pane of the targets modal, "Selected (N)": the picks by model, "All entities" or the entities, each line with
 * an x that removes it (the last entity of a model, or "All entities", takes the model out), in step with the tree.
 */
export function SelectedPane({ list, count, onSet }: Props) {
  const s = useStyles2(getStyles);
  return (
    <div className={s.right} data-testid="selected-pane">
      <Text weight="medium">Selected ({count})</Text>
      {count === 0 && <Text color="secondary">Nothing selected</Text>}
      <ul className={s.selected}>
        {list.map((p) => (
          <li key={p.id} className={s.group}>
            <div className={s.groupHead}>
              <strong>{p.label}</strong>
            </div>
            <ul className={s.items}>
              {p.items.length === 0 ? (
                <li className={s.item}>
                  <span>All entities</span>
                  <IconButton
                    name="times"
                    size="sm"
                    tooltip={`Remove ${p.label}`}
                    aria-label={`Remove ${p.label}`}
                    onClick={() => onSet(p.id, undefined)}
                  />
                </li>
              ) : (
                p.items.map((e) => (
                  <li key={e.id} className={s.item}>
                    <span>{e.title}</span>
                    <IconButton
                      name="times"
                      size="sm"
                      tooltip={`Remove ${p.label}: ${e.title}`}
                      aria-label={`Remove ${p.label}: ${e.title}`}
                      onClick={() => {
                        const left = p.items.map((x) => x.id).filter((x) => x !== e.id);
                        onSet(p.id, left.length > 0 ? { modelId: p.modelId, entities: left } : undefined);
                      }}
                    />
                  </li>
                ))
              )}
            </ul>
          </li>
        ))}
      </ul>
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  right: css({
    flex: '1 1 40%',
    minWidth: 0,
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
    padding: theme.spacing(1.5),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    maxHeight: 'calc(55vh + 48px)',
    overflowY: 'auto',
  }),
  selected: css({
    margin: 0,
    padding: 0,
    listStyle: 'none',
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
  }),
  group: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5) }),
  groupHead: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
  items: css({ margin: 0, padding: theme.spacing(0, 0, 0, 1.5), listStyle: 'none' }),
  item: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    minHeight: 26,
  }),
});
