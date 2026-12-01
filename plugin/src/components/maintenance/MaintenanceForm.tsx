import React, { useEffect, useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Alert, Button, Field, Input, Text, TextArea, useStyles2 } from '@grafana/ui';

import { useSave } from '../useSave';
import { useModelName } from '../../modelNames';
import { useTargetData } from './useTargetData';
import {
  createWindow,
  DEFAULT_WHEN,
  formOf,
  MAX_NAME,
  MAX_REASON,
  MaintenanceWindow,
  updateWindow,
  validateForm,
  WindowForm,
} from './maintenanceResource';
import { browserZone } from './repeat';
import { FieldLabel } from '../FieldLabel';
import { Section } from '../Section';
import { RepeatRow } from './RepeatRow';
import { ZoneControl } from './ZoneControl';
import { TargetRows } from './TargetRows';

interface Props {
  /** The window to edit (upcoming or running: a running one keeps its start); none: a new one. */
  window?: MaintenanceWindow;
  /** The model and entity the first target of a new window starts with. */
  initialModel?: string;
  initialEntity?: string;
  /** The datasource to read the models and entities from; default: the first of ours. */
  dsUid?: string;
  /** Called with the window the app saved (it may carry a warning about the timeline's band). */
  onSaved: (w: MaintenanceWindow, edited: boolean) => void;
  onCancel: () => void;
  /** Told whether the form differs from how it opened (unsaved changes). */
  onDirty?: (dirty: boolean) => void;
}

/**
 * The form to schedule maintenance, or to edit a window that has not ended, in three boxes (components/Section): Details
 * (Name and Reason, required, with their counters), Schedule (RepeatRow: Once, or Every N days, weeks or
 * months) and Targets (a card per model: all entities, or the chosen ones). A running window keeps its start
 * ("Started 18:47"); only "for" changes, and a running repeating window keeps its running occurrence and changes the rule
 * from the next. Shared by the Maintenance
 * page and the model page (MaintenanceDrawer) and the graph's entity drawer, which show it inside themselves; it calls
 * the app's maintenance resource itself. A new window's first target is the model (and entity) it was opened for. A
 * save that lost against another edit (409) shows who changed the window and fills the form with what they saved.
 */
export function MaintenanceForm({
  window: editing,
  initialModel,
  initialEntity,
  dsUid: given,
  onSaved,
  onCancel,
  onDirty,
}: Props) {
  const styles = useStyles2(getStyles);
  const [form, setForm] = useState<WindowForm>(() =>
    editing
      ? formOf(editing)
      : {
          // opened for a model (and entity): it is the first target; else none, chosen in the Select targets modal
          targets: initialModel
            ? [
                {
                  modelId: initialModel,
                  entities: initialEntity ? [initialEntity] : [],
                },
              ]
            : [],
          name: '',
          when: DEFAULT_WHEN,
          reason: '',
        }
  );
  const [opened] = useState(() => JSON.stringify(form));
  const dirty = JSON.stringify(form) !== opened;
  useEffect(() => onDirty?.(dirty), [dirty, onDirty]);
  useEffect(() => () => onDirty?.(false), [onDirty]);
  // The revision the form read (an edit names it)
  const [rev, setRev] = useState(editing?.rev);
  const [problem, setProblem] = useState<string>();
  const { models, entities, trees, need, dsUidOf } = useTargetData(given, setProblem);
  const [errors, setErrors] = useState<string[]>([]);
  const [lost, setLost] = useState<string>();
  const [failure, setFailure] = useState<string>();
  const { busy, run } = useSave<MaintenanceWindow>();
  const set = (patch: Partial<WindowForm>) => setForm((f) => ({ ...f, ...patch }));
  // The time zone of the schedule: the rule's, else the once window's (the browser's by default)
  const zone = form.repeat ? form.repeat.location : (form.zone ?? browserZone());
  // A running window keeps its start
  const running = editing?.status === 'active';
  // Schedule was tried: a field that is missing says so
  const [tried, setTried] = useState(false);

  useEffect(() => {
    form.targets.forEach((t) => t.modelId && need(t.modelId));
  }, [need, form.targets]);

  const submit = async () => {
    setTried(true);
    const found = validateForm(form, Date.now());
    setErrors(found);
    setFailure(undefined);
    if (found.length > 0) {
      return;
    }
    const done = await run(async () => {
      const saved = editing ? await updateWindow(editing.id, form, rev) : await createWindow(form);
      onSaved(saved, !!editing);
    });
    if (!done.ok) {
      const c = done.conflict;
      if (c && editing) {
        // Lost: show what the other saved, and name its revision for the next try
        setLost(done.error);
        setRev(c.current.rev);
        if (c.current.status === 'upcoming' || c.current.status === 'active') {
          setForm(formOf(c.current));
        }
      } else {
        setFailure(done.error);
      }
    }
  };

  // Until the list arrives, a model chosen from outside by its name (never its raw ID; "" while the name loads)
  const initialId = editing?.targets[0]?.modelId ?? initialModel ?? '';
  const initialName = useModelName(dsUidOf(initialId), initialId);
  const nameOf = (id: string) =>
    models?.find((m) => m.value === id)?.label ??
    (id.toLowerCase() === initialId.toLowerCase() ? initialName : '') ??
    '';

  // "now" is when the form opened, moved on every 15 s
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 15_000);
    return () => clearInterval(t);
  }, []);
  return (
    <div className={styles.form}>
      {problem && (
        <Alert severity="warning" title="Couldn't read the models">
          {problem}
        </Alert>
      )}
      {lost && (
        <Alert severity="warning" title="Not saved" onRemove={() => setLost(undefined)}>
          {lost}
        </Alert>
      )}
      <Section title="Details">
        <div>
          <div className={styles.labelRow}>
            <FieldLabel htmlFor="maintenance-name">Name</FieldLabel>
            <Text variant="bodySmall" color="secondary">
              {form.name.length}/{MAX_NAME}
            </Text>
          </div>
          <Field noMargin required invalid={tried && !form.name.trim()} error="Name is required">
            <Input
              id="maintenance-name"
              aria-label="Name"
              value={form.name}
              maxLength={MAX_NAME}
              placeholder="Database upgrade *"
              onChange={(e) => set({ name: e.currentTarget.value })}
            />
          </Field>
        </div>
        <div>
          <div className={styles.labelRow}>
            <FieldLabel htmlFor="maintenance-reason">Reason (shown on the cards)</FieldLabel>
            <Text variant="bodySmall" color="secondary">
              {form.reason.length}/{MAX_REASON}
            </Text>
          </div>
          <Field noMargin required invalid={tried && !form.reason.trim()} error="Reason is required">
            <TextArea
              id="maintenance-reason"
              rows={3}
              value={form.reason}
              maxLength={MAX_REASON}
              placeholder="Why the work is needed *"
              onChange={(e) => set({ reason: e.currentTarget.value })}
            />
          </Field>
        </div>
      </Section>
      <Section
        title="Schedule"
        actions={
          <ZoneControl
            value={zone}
            onChange={(z) => (form.repeat ? set({ repeat: { ...form.repeat, location: z } }) : set({ zone: z }))}
          />
        }
      >
        {running && form.repeat && (
          <Text variant="bodySmall" color="secondary">
            An occurrence is running; a change to the days or times applies from the next one.
          </Text>
        )}
        <RepeatRow
          repeat={form.repeat}
          onRepeat={(repeat) => set({ repeat })}
          when={form.when}
          onWhen={(when) => set({ when })}
          zone={zone}
          now={now}
          running={running}
        />
      </Section>
      <TargetRows
        targets={form.targets}
        onChange={(targets) => set({ targets })}
        models={models}
        nameOf={nameOf}
        entities={entities}
        trees={trees}
        onNeed={need}
        tried={tried}
      />
      {errors.length > 0 && (
        <Alert severity="error" title={editing ? "Can't save yet" : "Can't schedule yet"}>
          {errors.join(' ')}
        </Alert>
      )}
      {failure && (
        <Alert severity="error" title={editing ? "Couldn't save" : "Couldn't schedule"}>
          {failure}
        </Alert>
      )}
      <div className={styles.footer} data-testid="maintenance-footer">
        <Button variant="secondary" onClick={onCancel} disabled={busy}>
          Cancel
        </Button>
        <Button variant="secondary" icon={editing ? 'check' : 'plus'} onClick={submit} disabled={busy}>
          {editing ? 'Save' : 'Schedule'}
        </Button>
      </div>
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  // Starts and Ends: the same width, one row while the drawer is wide enough, stacked on a narrow one
  when: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(2) }),
  timeField: css({ flex: '0 0 240px', width: 240 }),
  // A field's label with its character count at the right end
  labelRow: css({ display: 'flex', alignItems: 'baseline', justifyContent: 'space-between' }),
  form: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2), minHeight: '100%' }),
  // The buttons stay at the bottom of the drawer while the form scrolls, right-aligned (Cancel, then the primary one)
  footer: css({
    position: 'sticky',
    bottom: 0,
    zIndex: 1,
    display: 'flex',
    justifyContent: 'flex-end',
    gap: theme.spacing(1),
    // Edge to edge and flush at the bottom of the drawer (past its 16 px padding), on the drawer's own background, a
    // thin line on top
    margin: theme.spacing(0, -2, -2),
    marginTop: 'auto',
    padding: theme.spacing(1.5, 2),
    background: theme.components.drawer.background,
    borderTop: `1px solid ${theme.colors.border.weak}`,
  }),
});
