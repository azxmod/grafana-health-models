import React, { useEffect, useState } from 'react';
import { Alert, Combobox, ComboboxOption, ConfirmModal, RadioButtonGroup, Stack, Switch } from '@grafana/ui';

import { Section } from '../../components/Section';
import { SettingRow } from '../../components/AppConfig/SettingRow';
import { SaveFooter } from '../../components/SaveFooter';
import { useSave } from '../../components/useSave';
import { LastChange } from '../../components/LastChange';
import { useSavedNote } from '../../components/SavedNote';
import { Change, effective, ModelDetails, ModelSave, ownerAction, saveModel } from '../../models';
import { ALERTS_SOURCES, AlertsSource } from '../../settings';
import { TeamRow } from '../../teams';

/** The change of the box's own fields, if the model's record says it. */
const settingsChange = (c?: Change) => (c && /notifications|alerts source/.test(c.what) ? c : undefined);

/** The later of two changes. */
const latest = (a?: Change, b?: Change) => (a && b ? (Date.parse(a.at) >= Date.parse(b.at) ? a : b) : (a ?? b));

/** The model settings the settings file can set, as the rows name them. */
const MODEL_FIELDS: Record<string, string> = {
  owner: 'Owner',
  notifications: 'Post alert cards',
  alertsSource: 'Alerts source',
};

/**
 * The Notifications box of the model's Settings: Owner (the team that answers for the model, a team picker), Post alert
 * cards (a switch, on by default, owner or not; without an owner only a Grafana Admin changes it), the alerts source
 * of an Azure Monitor health model (who raises the alerts: Azure alerts or Grafana alerts; which entities alert is
 * each entity's own alert setting, in Azure or in the custom model's file). One Save at the bottom
 * sets what changed: the owner first (Take it: a team's admin takes the model for the team; Set: a Grafana Admin names
 * any team; clearing the picker removes the owner, after a confirmation), then the settings, with the revision the
 * first answered. A conflict shows the model as the other person left it and what was typed stays.
 */
export function NotificationsSection({
  model,
  azure,
  teams,
  onSaved,
  onDirty,
}: {
  model: ModelDetails;
  azure: boolean;
  teams: TeamRow[];
  onSaved: (m: ModelDetails) => void;
  /** Whether the box holds changes not saved yet. */
  onDirty: (dirty: boolean) => void;
}) {
  // What the settings file manages is read-only: the control is disabled and marked Provisioned
  const prov = (field: string) => !!model.provisioned?.includes(field);
  const api = (field: string) => !!model.provisionedApi?.includes(field);
  const e = effective(model.settings);
  const saved = {
    owner: model.owner ?? '',
    alertsSource: e.alertsSource as AlertsSource,
    notifications: e.notifications,
  };
  const [values, setValues] = useState(saved);
  const [removing, setRemoving] = useState(false);
  // The page shows what the other person saved; what was typed here stays in the controls
  const { busy, error, setError, run } = useSave<ModelDetails>(onSaved);
  const savedNote = useSavedNote();
  const adminOf = teams.filter((t) => t.admin);
  // Who may name which team: Grafana Admins any, a team's admins their own team while there is no owner
  const ownerChoices = model.canSet ? teams : model.owner ? teams.filter((t) => t.id === model.owner) : adminOf;
  const ownerLocked = !model.canSet && (model.owner ? !model.canEdit : adminOf.length === 0);
  const readOnly = !model.canEdit && !model.canSet && adminOf.length === 0;
  const owner = values.owner;
  // Without an owner only a Grafana Admin changes the switch (the backend refuses the rest)
  const switchLocked = readOnly || busy || (!owner && !model.canSet);
  const changed =
    owner !== saved.owner || values.alertsSource !== saved.alertsSource || values.notifications !== saved.notifications;
  useEffect(() => {
    onDirty(changed);
    // A box that goes (another model's page reuses this one) is no longer unsaved
    return () => onDirty(false);
  }, [changed, onDirty]);
  const set = (patch: Partial<typeof values>) => {
    setValues((v) => ({ ...v, ...patch }));
    setError(undefined);
  };

  const save = async () => {
    setRemoving(false);
    let current = model;
    const done = await run(async () => {
      if (owner !== saved.owner) {
        const action = owner === '' ? 'release' : model.canSet ? 'set' : 'take';
        current = await ownerAction(model.id, {
          action,
          team: owner || undefined,
          rev: model.rev,
          expectOwner: model.owner ?? '',
        });
        onSaved(current);
      }
      // Only the settings that differ are sent, with their values as read: another person's change to another setting
      // stays, and one to the same setting is refused (409)
      const now = effective(current.settings);
      const notifications = values.notifications;
      const patch: ModelSave = { rev: current.rev, expect: {} };
      if (values.alertsSource !== now.alertsSource) {
        patch.alertsSource = values.alertsSource;
        patch.expect!.alertsSource = now.alertsSource;
      }
      if (notifications !== now.notifications) {
        patch.notifications = notifications;
        patch.expect!.notifications = now.notifications;
      }
      if (Object.keys(patch.expect!).length > 0) {
        current = await saveModel(model.id, patch);
        onSaved(current);
      }
    });
    if (done.ok) {
      savedNote.show('Saved');
    }
  };

  return (
    <Section
      title="Notifications"
      provisioned={(model.provisioned ?? []).map((f) => MODEL_FIELDS[f] ?? f)}
      provisionedApi={(model.provisionedApi ?? []).map((f) => MODEL_FIELDS[f] ?? f)}
      description={readOnly ? "Only the owner team's admins and Grafana Admins can change these." : undefined}
    >
      {error && (
        <Alert severity="error" title="Not saved">
          {error}
        </Alert>
      )}
      <div>
        <SettingRow
          label="Owner"
          help="The team that answers for the model"
          provisioned={prov('owner')}
          provisionedApi={api('owner')}
        >
          <Combobox
            width={30}
            disabled={readOnly || ownerLocked || busy}
            isClearable={model.canEdit}
            options={ownerChoices.map((t) => ({ value: t.id, label: t.name }))}
            value={owner || null}
            placeholder="Choose a team"
            aria-label="Owner team"
            onChange={(o: ComboboxOption<string> | null) => set({ owner: o?.value ?? '' })}
          />
        </SettingRow>
        <SettingRow
          label="Post alert cards"
          provisioned={prov('notifications')}
          provisionedApi={api('notifications')}
          help={owner ? undefined : 'Without an owner only Grafana Admins can change this'}
        >
          <Stack gap={2} alignItems="center" wrap="wrap">
            <Switch
              aria-label="Post alert cards"
              disabled={switchLocked}
              value={values.notifications}
              onChange={(ev) => set({ notifications: ev.currentTarget.checked })}
            />
          </Stack>
        </SettingRow>
        {azure && (
          <SettingRow
            label="Alerts source"
            help="Where the model's alerts are defined"
            provisioned={prov('alertsSource')}
            provisionedApi={api('alertsSource')}
          >
            <RadioButtonGroup
              disabled={readOnly || busy}
              options={ALERTS_SOURCES.map((s) => ({ value: s.value, label: s.label, description: s.description }))}
              value={values.alertsSource}
              onChange={(v) => set({ alertsSource: v })}
            />
          </SettingRow>
        )}
      </div>
      <SaveFooter
        change={<LastChange change={latest(model.ownerChange, settingsChange(model.lastChange))} />}
        status={savedNote.status(changed)}
        ariaLabel="Save the notification settings"
        canSave={!readOnly}
        disabled={busy || !changed}
        onSave={() => (owner === '' && saved.owner !== '' ? setRemoving(true) : save())}
      />
      <ConfirmModal
        isOpen={removing}
        title="Remove the owner"
        body="The teams that act on entities keep their cards; nobody else gets them until a team takes the model."
        confirmText="Remove"
        onConfirm={save}
        onDismiss={() => setRemoving(false)}
      />
    </Section>
  );
}
