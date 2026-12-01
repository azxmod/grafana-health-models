import React, { useEffect, useState } from 'react';
import { SkeletonText } from '../../components/Skeleton';
import { Navigate, useSearchParams } from 'react-router-dom';
import { Alert, Box, Button, Field, Input, LinkButton, Stack, Text } from '@grafana/ui';

import { errorMessage } from '../../backend';
import { acknowledgeUrl, handleUrl, muteUrl } from '../../routes';
import { Details } from '../Details';
import { actResolve, CardRef, readResolve, resolveHelp, ResolveState, resolveTitle } from './resolveResource';
import { AppFrame } from '../../components/AppFrame';
import { HomeBox } from '../../components/HomeBox';

/**
 * Where the card's Resolve button lands, /a/<app>/resolve?c=<token>: reads the app's resolve resource, which checks
 * the link's signature, the user and whether the card's alert still fires, and offers what fits: Resolve (the alert
 * has stopped), Acknowledge and Mute (it fires, Grafana has the card) or Reconnect (it fires, Grafana lost the card).
 * Without a token the page asks for a Teams message link ("Copy link" on the card): the same page for the card that
 * link points at, and for a message Grafana has no record of, Close only, for org Admins and the admins of the team
 * whose channel it is.
 */
export function ResolvePage() {
  const [params] = useSearchParams();
  const token = params.get('c') ?? '';
  const [pasted, setPasted] = useState('');
  const [link, setLink] = useState('');
  const [lookups, setLookups] = useState(0);
  const ref: CardRef | undefined = token ? { token } : link ? { link } : undefined;
  const [state, setState] = useState<ResolveState>();
  const [failure, setFailure] = useState<string>();
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!token && !link) {
      return;
    }
    readResolve(token ? { token } : { link }).then(setState, (e) => setFailure(errorMessage(e)));
  }, [token, link, lookups]);

  // A new look-up starts from nothing: the last card's answer and error are not this one's
  const lookUp = () => {
    setState(undefined);
    setFailure(undefined);
    setLink(pasted.trim());
    setLookups((n) => n + 1);
  };

  const act = async (r: CardRef, action: 'resolve' | 'reconnect') => {
    setBusy(true);
    try {
      setState(await actResolve(r, action));
      setFailure(undefined);
    } catch (e) {
      setFailure(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  // The card's alert still fires and Grafana has the card: its Handle drawer on the Alerts page, Resolve preselected
  if (token && state?.outcome === 'keep' && !state.done && state.muteKey) {
    return <Navigate to={handleUrl(state.muteKey, 'resolve')} replace />;
  }
  return (
    <AppFrame name="Resolve">
      <HomeBox padded>
        <Box maxWidth="640px">
          <Stack direction="column" gap={2}>
            {!token && (
              <>
                <Text color="secondary">
                  Paste the link of the card: in Teams, open the card&apos;s menu and choose Copy link.
                </Text>
                <Field label="Teams message link" noMargin>
                  <Input
                    value={pasted}
                    placeholder="https://teams.microsoft.com/l/message/…"
                    onChange={(e) => setPasted(e.currentTarget.value)}
                  />
                </Field>
                <div>
                  <Button icon="search" variant="secondary" disabled={!pasted.trim()} onClick={lookUp}>
                    Look up the card
                  </Button>
                </div>
              </>
            )}
            {failure && (
              <Alert severity="error" title="Can't use this card">
                {failure}
              </Alert>
            )}
            {state?.done && state.message && (
              <Alert severity="success" title={state.outcome === 'closed' ? 'Closed' : 'Connected'}>
                {state.message}
              </Alert>
            )}
            {state?.warning && (
              <Alert severity="warning" title="">
                {state.warning}
              </Alert>
            )}
            {ref && !state && !failure && <SkeletonText lines={4} />}
            {state && !state.canResolve && (
              <Text color="secondary">
                {token
                  ? "Only the members of the card's team and org Admins can use this link."
                  : "Only the members of the card's team and org Admins can close a card Grafana knows. For a card it has no record of, org Admins and the admins of the team whose channel it is can."}
              </Text>
            )}
            {ref && state?.canResolve && state.outcome && (
              <>
                <Text element="h3" variant="h4">
                  {resolveTitle(state)}
                </Text>
                <Details
                  rows={[
                    ['Commitment', state.commitment],
                    ['Health model', state.model],
                  ]}
                />
                <Text color="secondary">{resolveHelp(state)}</Text>
                {(state.outcome === 'resolve' || state.outcome === 'orphan') && !state.done && (
                  <div>
                    <Button
                      icon="check"
                      variant={state.outcome === 'orphan' ? 'destructive' : 'primary'}
                      onClick={() => act(ref, 'resolve')}
                      disabled={busy}
                    >
                      {state.outcome === 'orphan' ? 'Close' : 'Resolve'}
                    </Button>
                  </div>
                )}
                {state.outcome === 'reconnect' && (
                  <div>
                    <Button icon="link" onClick={() => act(ref, 'reconnect')} disabled={busy}>
                      Reconnect
                    </Button>
                  </div>
                )}
                {state.outcome === 'keep' && (
                  <Stack gap={1}>
                    {state.azureAlertId && (
                      <LinkButton icon="check" href={acknowledgeUrl(state.azureAlertId)}>
                        Acknowledge
                      </LinkButton>
                    )}
                    {state.muteKey && (
                      <LinkButton icon="bell-slash" variant="secondary" href={muteUrl(state.muteKey)}>
                        Mute
                      </LinkButton>
                    )}
                  </Stack>
                )}
              </>
            )}
          </Stack>
        </Box>
      </HomeBox>
    </AppFrame>
  );
}
