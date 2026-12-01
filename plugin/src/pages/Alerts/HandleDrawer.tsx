import React, { useEffect, useState } from 'react';
import { dateTimeFormat } from '@grafana/data';
import { SkeletonDetails } from '../../components/Skeleton';
import { Alert, Button, Drawer, Field, Icon, Input, RadioButtonGroup, Stack, Text, useTheme2 } from '@grafana/ui';

import { errorMessage } from '../../backend';
import { DrawerClickThrough } from '../../components/DrawerClickThrough';
import { Section } from '../../components/Section';
import { listTeams, TeamRow } from '../../teams';
import { modelUrl, pickedFor } from '../../routes';
import { overviewUrlOf } from '../Models/models';
import { Duration, durationOptions, mutedText, MuteState } from '../Mute/muteResource';
import { FiringAlert } from '../HealthModels/firing';
import { HandleOption, HandleState, muteAlert, readHandle, resolveAlert, unmuteAlert } from './handleResource';
import { AlertTimeline } from './AlertTimeline';
import { Timeline } from './timelineResource';
import { AlertDrawerTitle, AlertFacts } from './AlertDrawerHeader';
import { ReadErrorCause } from './ReadErrorCause';
import { closedLine, closedStatus } from './timelineText';
import { userTimeZone } from '../../userTime';
import { AlertStatus, alertStatus, isEnded } from './AlertStatusBadge';

interface Props {
  /** The alert's open card (the key of one of its teams): its Handle box. None: no card, or a past alert. */
  card?: string;
  /** The alert as its row lists it; none when a card's link opened the drawer (the card says what it needs). */
  alert?: FiringAlert;
  /** The open "can't read" card (an Open cards row): its title and cause. It has no alert to handle, so only its timeline shows. */
  readError?: { title: string; cause?: string };
  /** An alert of the History view: the facts only. */
  readOnly?: boolean;
  /** The status of an alert with no card to read it from (a past alert of the History view). */
  status?: AlertStatus;
  /** The option a link preselected. */
  option: HandleOption;
  /** The incident a card's Timeline link names (when it opened, ms): an old card shows its own incident's timeline. */
  incident?: number;
  /** The section a link scrolls to (`timeline`). */
  section?: string;
  /** The model's page (a link in the title row) and its dashboard. */
  /** The model's page for the alert (its entity picked, none for the model's root). */
  modelHref?: (modelId: string, entity?: string) => string;
  onOpenModel?: (modelId: string, entity?: string) => void;
  /** The tenant's name next to the model button (a model's ID to it); none: the models share one tenant. */
  tenantOf?: (modelId: string) => string | undefined;
  /** A model's type (its source's label), for the model's own icon. */
  typeOf?: (modelId: string) => string | undefined;
  dashboardHref?: (modelId: string) => string | undefined;
  onClose: () => void;
  /** Something was muted or resolved: the page reads its lists again. */
  onChanged: () => void;
}

/**
 * An alert's drawer on the Alerts page (a click on a row: `?alert=<model>|<entity>|<fired>`; the card's Mute and Resolve
 * links open it with `?handle=<card key>&option=mute|resolve`). Its title is the alert and its severity, with the model
 * (its drawer) and Open in dashboard beside it; the Alert box has the facts and, for an Azure alert,
 * Acknowledge. An alert with an open card has the Handle box too: Mute (a team that got the card and the user may
 * change, For; the mute resource) or Resolve (for every team; the handle resource), each with an optional Reason. An
 * option the user can't use is disabled, its tooltip says who can. An alert without a card says why. A click outside
 * closes the drawer while nothing is typed.
 */
export function HandleDrawer({
  card,
  alert,
  readError,
  readOnly,
  status: rowStatus,
  option: initial,
  section,
  incident,
  modelHref,
  onOpenModel,
  tenantOf,
  typeOf,
  dashboardHref,
  onClose,
  onChanged,
}: Props) {
  const theme = useTheme2();
  const [state, setState] = useState<HandleState>();
  const [failure, setFailure] = useState<string>();
  // The card is gone (the alert recovered or was resolved and its card was closed): not an error, the timeline is what is left to read
  const [closed, setClosed] = useState(false);
  const [timeline, setTimeline] = useState<Timeline>();
  const facts = timeline?.alert;
  const [names, setNames] = useState<Record<string, string>>({});
  const [option, setOption] = useState<HandleOption>(initial);
  const [duration, setDuration] = useState<Duration>('1h');
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState<{ message: string; warning?: string }>();
  const [error, setError] = useState<string>();

  useEffect(() => {
    if (!card || readError) {
      return;
    }
    readHandle(card).then(setState, (e) =>
      (e as { status?: number })?.status === 404 ? setClosed(true) : setFailure(errorMessage(e))
    );
    listTeams().then(
      (rows: TeamRow[]) => setNames(Object.fromEntries(rows.map((r) => [r.id, r.name]))),
      () => undefined
    );
  }, [card, readError]);

  const teams = state?.teams ?? [];
  const canMute = !!state?.canMute;
  const canResolve = !!state?.canResolve;
  // An option the link preselected that the user can't use falls to the other one
  const active: HandleOption = option === 'mute' && !canMute && canResolve ? 'resolve' : option;
  // Muted when every team that got the alert has it muted; some of them is partly muted (Mute sets the rest)
  const muted = state?.mute;
  const mutedTeams = state?.mutedTeams ?? 0;
  const partly = !muted && mutedTeams > 0;
  const typed = reason.trim() !== '';
  const submit = async (unmute = false) => {
    setBusy(true);
    setError(undefined);
    try {
      if (!card) {
        return;
      }
      if (active === 'mute') {
        const r = unmute ? await unmuteAlert(card, muted?.at) : await muteAlert(card, duration, reason);
        setDone({ message: r.message ?? 'Done.', warning: r.warning });
        // The status badge shows the mute now
        readHandle(card).then(setState, () => undefined);
      } else {
        const r = await resolveAlert(card, reason);
        setDone({ message: r.message ?? 'The card is closed.', warning: r.warning });
        setClosed(true);
      }
      onChanged();
    } catch (e) {
      setError(errorMessage(e));
      // The mute changed meanwhile, or only some teams could be changed: show it as it is now
      readHandle(card!).then(setState, () => undefined);
    } finally {
      setBusy(false);
    }
  };

  // The facts: the card's when there is one, else the row's
  const name = state?.commitment || state?.entity || alert?.entity || facts?.commitment || alert?.entityName || '';
  const model = state?.model || alert?.modelName || facts?.model;
  const severity = state?.severity || alert?.severity || facts?.severity;
  const title = readError?.title || name || model || 'Alert';
  const modelId = state?.modelId || alert?.modelId || facts?.modelId;
  // The same buttons on every path into the drawer: the model's page on the Alerts page, its dashboard
  // The model's page opens with the alert's entity picked, as the card's button does (not for the model's own root)
  const alertEntity = state?.entity || alert?.entityName || '';
  const pick = modelId ? pickedFor(modelId, alertEntity) : undefined;
  const modelLink = modelId ? (modelHref?.(modelId, pick) ?? modelUrl(modelId, undefined, pick)) : undefined;
  const dashboardLink = modelId ? (dashboardHref?.(modelId) ?? overviewUrlOf(modelId)) : undefined;
  // The title names the entity; the commitment is said only when it is another name than that
  const entityName = state?.entity || alert?.entity || '';
  const commitment = state?.commitment || facts?.commitment || '';
  const differing =
    commitment && entityName && commitment.toLowerCase() !== entityName.toLowerCase() ? commitment : undefined;
  const loading = !!card && !readError && !state && !failure && !closed;
  // Resolved when its card is closed; else what the card says (muted, acknowledged), else what the row says
  const status: AlertStatus | undefined = closed
    ? closedStatus(timeline?.events ?? [])
    : state
      ? alertStatus({ muted: !!state.mute, acknowledged: state.acknowledged })
      : rowStatus;
  // How it ended, from its events; none when they say nothing (an alert that never had a card)
  const endedLine = timeline
    ? closedLine(timeline.events, (ms) => dateTimeFormat(ms, { timeZone: userTimeZone(), format: 'HH:mm' }))
    : '';
  // A "can't read" card that has closed: its timeline says what it was
  const closedReadError = !readError && facts?.readError;
  const readCause = timeline?.events.map((e) => e.detail?.readError).find((c) => typeof c === 'string') as
    string | undefined;
  const endedRow = (
    <Stack gap={1} alignItems="center">
      {status === 'Recovered' || status === 'Resolved manually' ? (
        <Icon name="check" style={{ color: theme.colors.success.text }} />
      ) : (
        <Icon name="info-circle" style={{ color: theme.colors.text.secondary }} />
      )}
      <Text>{endedLine}</Text>
    </Stack>
  );
  return (
    <Drawer
      title={
        <AlertDrawerTitle
          title={loading ? 'Alert' : title}
          icon={readError ? 'exclamation-triangle' : undefined}
          severity={readError ? undefined : severity}
          status={status}
          incident={facts?.incident}
          tenant={modelId ? tenantOf?.(modelId) : undefined}
        />
      }
      size="md"
      onClose={onClose}
    >
      <DrawerClickThrough onOutside={onClose} dirty={typed && !done} />
      <Stack direction="column" gap={2}>
        {failure && (
          <Alert severity="error" title="Can't read this alert's card">
            {failure}
          </Alert>
        )}
        {loading && <SkeletonDetails rows={1} />}
        {done && (
          <Alert severity="success" title="Done">
            {done.message}
          </Alert>
        )}
        {done?.warning && (
          <Alert severity="warning" title="">
            {done.warning}
          </Alert>
        )}
        {readError && (
          <ReadErrorCause cause={readError.cause}>
            <Text color="secondary">Nothing to mute or resolve: the card closes when the reads work again.</Text>
          </ReadErrorCause>
        )}
        {!loading && !readError && !facts?.readError && (
          <AlertFacts
            commitment={differing}
            model={model}
            modelType={modelId ? typeOf?.(modelId) : undefined}
            modelLink={modelLink}
            onOpenModel={modelId && onOpenModel ? () => onOpenModel(modelId, pick) : undefined}
            dashboardLink={dashboardLink}
            azureAlertId={state?.azureAlertId}
          />
        )}
        {status &&
          isEnded(status) &&
          endedLine &&
          (closedReadError ? (
            <ReadErrorCause cause={readCause}>{endedRow}</ReadErrorCause>
          ) : (
            <Section title="Handle">{endedRow}</Section>
          ))}
        {state && !done && (
          <Section title="Handle">
            <Stack direction="column" gap={2}>
              <Stack direction="column" gap={1}>
                {/* One row: the switch and, for Mute, its For group (wraps on a narrow drawer); it keeps its height for Resolve */}
                <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 16, minHeight: 32 }}>
                  <RadioButtonGroup<HandleOption>
                    value={active}
                    onChange={setOption}
                    disabledOptions={[
                      ...(canMute ? [] : ['mute' as const]),
                      ...(canResolve ? [] : ['resolve' as const]),
                    ]}
                    options={[
                      {
                        value: 'mute',
                        label: 'Mute',
                        description: canMute ? undefined : 'Members of a team that got the card can mute.',
                      },
                      {
                        value: 'resolve',
                        label: 'Resolve',
                        description: canResolve
                          ? undefined
                          : 'Admins of a team that got the card, and Grafana Admins, can resolve.',
                      },
                    ]}
                  />
                  {active === 'mute' && !muted && (
                    <Stack gap={1} alignItems="center" wrap="wrap">
                      <Text color="secondary">for</Text>
                      <RadioButtonGroup options={durationOptions(false)} value={duration} onChange={setDuration} />
                    </Stack>
                  )}
                </div>
                <Text color="secondary" variant="bodySmall">
                  {active === 'mute'
                    ? "Stops notifications for this alert for a while; its card stays open and says it's muted."
                    : 'Closes the card for every team that got it.'}
                </Text>
              </Stack>
              {active === 'mute' && muted && (
                <Text color="secondary">
                  Muted {mutedText({ card: card ?? '', recovered: false, mute: muted } as MuteState)}.
                </Text>
              )}
              {active === 'mute' && partly && (
                <Text color="secondary">
                  Muted for {mutedTeams} of {teams.length} teams. Mute sets the rest; Unmute ends all.
                </Text>
              )}
              <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'flex-end', gap: 8 }}>
                {!(active === 'mute' && muted) && (
                  <div style={{ flex: '1 1 220px', minWidth: 0 }}>
                    <Field
                      label="Reason"
                      description={
                        active === 'mute'
                          ? 'Optional, shown on the card'
                          : 'Optional, shown on the card and in its thread'
                      }
                      noMargin
                    >
                      <Input
                        value={reason}
                        maxLength={200}
                        placeholder={active === 'mute' ? 'Deploying a fix' : 'Resolved manually'}
                        onChange={(e) => setReason(e.currentTarget.value)}
                      />
                    </Field>
                  </div>
                )}
                <Stack gap={1}>
                  {active === 'mute' && (muted || partly) && (
                    <Button icon="bell" variant="secondary" onClick={() => submit(true)} disabled={busy || !canMute}>
                      Unmute
                    </Button>
                  )}
                  {!(active === 'mute' && muted) && (
                    <Button
                      icon={active === 'mute' ? 'bell-slash' : 'check'}
                      variant="secondary"
                      onClick={() => submit()}
                      disabled={busy || (active === 'mute' ? !canMute : !canResolve)}
                    >
                      {active === 'mute' ? (partly ? 'Mute the rest' : 'Mute') : 'Resolve'}
                    </Button>
                  )}
                </Stack>
              </div>
            </Stack>
          </Section>
        )}
        {error && (
          <Alert severity="error" title="Couldn't do that">
            {error}
          </Alert>
        )}
        {(card || alert) && (
          <AlertTimeline
            of={
              card
                ? { card, ...(incident ? { fired: incident } : {}) }
                : { model: alert!.modelId, entity: alert!.entityName, fired: alert!.fired }
            }
            teamName={(id) => names[id] ?? `Team ${id}`}
            scrollTo={section === 'timeline'}
            open={!status || !isEnded(status)}
            version={done ? 1 : 0}
            onLoaded={setTimeline}
          />
        )}
      </Stack>
    </Drawer>
  );
}
