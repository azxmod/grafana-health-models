import React, { useEffect, useState } from 'react';
import { SkeletonText } from '../../components/Skeleton';
import { Navigate, useSearchParams } from 'react-router-dom';
import { Alert, Box, Button, Field, Input, RadioButtonGroup, Stack, Text } from '@grafana/ui';

import { conflictOf, errorMessage } from '../../backend';
import { handleUrl } from '../../routes';
import { readHandle } from '../Alerts/handleResource';
import { Details } from '../Details';
import { Duration, durationOptions, mutedText, MuteState, muteTitle, readMute, setMute } from './muteResource';
import { AppFrame } from '../../components/AppFrame';
import { HomeBox } from '../../components/HomeBox';

/**
 * Where the card's Mute (or Unmute) button lands, /a/<app>/mute?card=<key>: the card of an alert that is open goes to the
 * Alerts page's Handle drawer (alerts?handle=<key>&option=mute); the card of one that has recovered is muted here
 * (MuteCard). Reads and acts through the app's mute resource (everyone reads; the card's team members and org Admins mute).
 */
export function MutePage() {
  const [params] = useSearchParams();
  const card = params.get('card') ?? '';
  const [handle, setHandle] = useState(false);
  const [read, setRead] = useState(!card);

  useEffect(() => {
    if (!card) {
      return;
    }
    // An open card goes on to its alert's Handle drawer; a card that has recovered is muted on this page
    readHandle(card)
      .then(() => setHandle(true))
      .catch(() => undefined)
      .finally(() => setRead(true));
  }, [card]);

  if (handle) {
    return <Navigate to={handleUrl(card, 'mute')} replace />;
  }
  return (
    <AppFrame name="Mute">
      <HomeBox padded>
        <Box maxWidth="640px">{read ? <MuteCard card={card} /> : <SkeletonText lines={4} />}</Box>
      </HomeBox>
    </AppFrame>
  );
}

interface Props {
  /** The card's key, from its Mute link. */
  card: string;
}

/** One card's commitment, then how long and why to mute it, or its mute and Unmute (the Mute page). */
export function MuteCard({ card }: Props) {
  const [state, setState] = useState<MuteState>();
  const [failure, setError] = useState<string>();
  const error = card ? failure : 'The link has no card.';
  const [busy, setBusy] = useState(false);
  const [duration, setDuration] = useState<Duration>('1h');
  const [reason, setReason] = useState('');

  useEffect(() => {
    if (!card) {
      return;
    }
    readMute(card).then(setState, (e) => setError(errorMessage(e)));
  }, [card]);

  const act = async (d?: Duration) => {
    setBusy(true);
    try {
      setState(await setMute(card, d, reason, state?.mute?.at));
      setError(undefined);
    } catch (e) {
      // Someone else muted or unmuted meanwhile: the page shows the mute as it is now
      const c = conflictOf<MuteState>(e);
      if (c) {
        setState(c.current);
      }
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Stack direction="column" gap={2}>
      {error && (
        <Alert severity="error" title={state ? "Couldn't change the mute" : "Can't mute this card"}>
          {error}
        </Alert>
      )}
      {state?.message && (
        <Alert severity="success" title={state.mute ? 'Muted' : 'Unmuted'}>
          {state.message}
        </Alert>
      )}
      {state?.warning && (
        <Alert severity="warning" title="">
          {state.warning}
        </Alert>
      )}
      {!state && !error && <SkeletonText lines={4} />}
      {state && (
        <>
          <Text element="h3" variant="h4">
            {muteTitle(state)}
          </Text>
          <Details
            rows={[
              ['Commitment', state.commitment],
              ['Health model', state.model],
              ['Muted', mutedText(state)],
              ['Reason', state.mute?.reason],
            ]}
          />
          {!state.canMute ? (
            <Text color="secondary">Only the members of the card&apos;s team and org Admins can mute it.</Text>
          ) : state.mute ? (
            <div>
              <Button icon="bell" onClick={() => act()} disabled={busy}>
                Unmute
              </Button>
            </div>
          ) : (
            <>
              {state.recovered && (
                <Text color="secondary">
                  Its card has recovered: a mute keeps the next incident from posting a new card.
                </Text>
              )}
              <Text color="secondary">
                While it&apos;s muted, no new card and no thread replies are posted for this commitment in this
                team&apos;s channel. Its card still updates in place and says it&apos;s muted.
              </Text>
              <Field label="For" noMargin>
                <RadioButtonGroup options={durationOptions(state.recovered)} value={duration} onChange={setDuration} />
              </Field>
              <Field label="Reason" description="Optional, shown on the card" noMargin>
                <Input
                  value={reason}
                  maxLength={200}
                  placeholder="Deploying a fix"
                  onChange={(e) => setReason(e.currentTarget.value)}
                />
              </Field>
              <div>
                <Button icon="bell-slash" onClick={() => act(duration)} disabled={busy}>
                  Mute
                </Button>
              </div>
            </>
          )}
        </>
      )}
    </Stack>
  );
}
