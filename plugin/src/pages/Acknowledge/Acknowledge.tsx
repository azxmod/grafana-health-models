import React, { useEffect, useState } from 'react';
import { SkeletonText } from '../../components/Skeleton';
import { useSearchParams } from 'react-router-dom';
import { Alert, Box, Button, Stack, Text } from '@grafana/ui';

import { Details } from '../Details';
import {
  acknowledgeAlert,
  AckResult,
  failedResult,
  noteAcknowledged,
  notAcknowledgeable,
  readAlert,
} from './ackResource';
import { AppFrame } from '../../components/AppFrame';
import { HomeBox } from '../../components/HomeBox';

/**
 * The page the card's Acknowledge button opens, /a/<app>/acknowledge?alert=<Azure alert ID> (the ID the only
 * parameter: Teams drops links with encoded slashes and "&"): the alert, then Acknowledge in Azure. Reads and acts
 * through the datasource's acknowledge resource (Editors and Admins; the datasource's identity acknowledges).
 */
export function AcknowledgePage() {
  const [params] = useSearchParams();
  const id = params.get('alert') ?? '';
  const [read, setResult] = useState<AckResult>();
  const [failure, setFailed] = useState(false);
  const result = id ? read : { message: 'The link has no alert.' };
  const failed = failure || !id;
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!id) {
      return;
    }
    readAlert(id).then(setResult, (e) => {
      setResult(failedResult(e));
      setFailed(true);
    });
  }, [id]);

  const onAcknowledge = async () => {
    setBusy(true);
    try {
      setResult({ ...(await acknowledgeAlert(id, read?.dsUid ?? '')), dsUid: read?.dsUid });
      void noteAcknowledged(id);
      setFailed(false);
      setDone(true);
    } catch (e) {
      // A refusal still names the alert; keep what was read when it doesn't
      const r = failedResult(e);
      setResult((prev) => ({ ...prev, ...r, alert: r.alert ?? prev?.alert, model: r.model || prev?.model }));
      setFailed(true);
    } finally {
      setBusy(false);
    }
  };

  const a = result?.alert;
  const why = notAcknowledgeable(a?.state);
  return (
    <AppFrame name="Acknowledge">
      <HomeBox padded>
        <Box maxWidth="640px">
          <Stack direction="column" gap={2}>
            {!result && <SkeletonText lines={4} />}
            {failed && result?.message && (
              <Alert severity="error" title={a ? 'Not acknowledged' : "Can't acknowledge this alert"}>
                {result.message}
              </Alert>
            )}
            {done && result?.message && (
              <Alert severity="success" title="Acknowledged">
                {result.message}
              </Alert>
            )}
            {a && (
              <>
                <Text element="h2" variant="h3">
                  {a.description || 'Alert'}
                </Text>
                <Details
                  rows={[
                    ['Health model', result?.model],
                    ['Severity', a.severity],
                    ['State in Azure', a.condition ? `${a.state} (${a.condition})` : a.state],
                  ]}
                />
                {why && !done ? (
                  <Alert severity="info" title={why}>
                    Nothing to do here.
                  </Alert>
                ) : (
                  !done && (
                    <div>
                      <Button icon="check" onClick={onAcknowledge} disabled={busy}>
                        Acknowledge in Azure
                      </Button>
                    </div>
                  )
                )}
              </>
            )}
          </Stack>
        </Box>
      </HomeBox>
    </AppFrame>
  );
}
