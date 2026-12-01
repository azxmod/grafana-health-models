import React from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { NAME_PLACEHOLDER } from '../../modelNames';
import { Combobox, IconButton, Text, useStyles2 } from '@grafana/ui';

interface Props {
  /** The default models' IDs, in order: the first is what the team's people's dashboards open on. */
  value: string[];
  onChange: (ids: string[]) => void;
  /** The models to choose from (ID and name). */
  models: Array<{ value: string; label: string }>;
  disabled?: boolean;
}

/** The list with the model at `from` moved to `to`. */
export function moved(list: string[], from: number, to: number): string[] {
  if (to < 0 || to >= list.length || from === to) {
    return list;
  }
  const next = [...list];
  next.splice(to, 0, ...next.splice(from, 1));
  return next;
}

/**
 * A team's default models as an ordered list: a row each, with arrows to move it up or down and a button to remove it,
 * and a picker that adds a model at the end (a model already in the list is not offered).
 */
export function DefaultModelsList({ value, onChange, models, disabled }: Props) {
  const s = useStyles2(getStyles);
  // While the models are read their names are not known: the placeholder, never the ID
  const named = (id: string) =>
    models.find((m) => m.value.toLowerCase() === id.toLowerCase())?.label ?? (models.length ? id : NAME_PLACEHOLDER);
  const free = models.filter((m) => !value.some((v) => v.toLowerCase() === m.value.toLowerCase()));
  return (
    <div className={s.list} data-testid="default-models">
      {value.map((id, i) => (
        <div key={id} className={s.row} data-testid="default-model-row">
          <Text truncate>{named(id)}</Text>
          {!disabled && (
            <div className={s.buttons}>
              <IconButton
                name="arrow-up"
                tooltip="Move up"
                disabled={i === 0}
                onClick={() => onChange(moved(value, i, i - 1))}
              />
              <IconButton
                name="arrow-down"
                tooltip="Move down"
                disabled={i === value.length - 1}
                onClick={() => onChange(moved(value, i, i + 1))}
              />
              <IconButton
                name="trash-alt"
                tooltip={`Remove ${named(id)}`}
                onClick={() => onChange(value.filter((_, j) => j !== i))}
              />
            </div>
          )}
        </div>
      ))}
      {!disabled && (
        <Combobox
          width={28}
          options={free}
          value={null}
          placeholder={value.length ? 'Add a model' : 'None: add a model'}
          aria-label="Add a default model"
          onChange={(o) => o?.value && onChange([...value, o.value])}
        />
      )}
      {disabled && value.length === 0 && <Text color="secondary">None</Text>}
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  list: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5), width: 'min(100%, 420px)' }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(1),
    padding: theme.spacing(0.5, 1),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    minWidth: 0,
  }),
  buttons: css({ display: 'flex', gap: theme.spacing(0.5), flex: 'none' }),
});
