import React, { useEffect, useState } from 'react';
import { Input, Stack, Text, Toggletip, Button } from '@grafana/ui';

import { CopiedLink, copyShareLink } from '../shareLink';

/**
 * The page's Copy link button: copies a Grafana short link to the page's view (`path`, see `sharePath`) and says
 * "Copied" for 2 s. When Grafana can't make a short link the full address is copied and the tooltip says why; when
 * the browser blocks the clipboard too, a small popover shows the address selected, to copy by hand.
 */
export function CopyLinkButton({ path }: { path: string }) {
  const [result, setResult] = useState<CopiedLink>();
  const [busy, setBusy] = useState(false);
  const [manual, setManual] = useState(false);
  useEffect(() => {
    if (!result || result.manual) {
      return;
    }
    const t = setTimeout(() => setResult(undefined), 2000);
    return () => clearTimeout(t);
  }, [result]);
  const copy = async () => {
    setBusy(true);
    const r = await copyShareLink(path);
    setBusy(false);
    setResult(r);
    setManual(r.manual);
  };
  const copied = !!result && !result.manual;
  const tooltip = result?.why
    ? `Grafana could not make a short link (${result.why}): the full address is copied`
    : 'Copies a short link to this view (the model, tab and entity), without the way here';
  const button = (
    <Button
      variant="secondary"
      icon={copied ? 'check' : 'link'}
      tooltip={tooltip}
      disabled={busy}
      onClick={copy}
      data-testid="model-copy-link"
    >
      {copied ? 'Copied' : 'Copy link'}
    </Button>
  );
  // The popover wraps the button only while it is needed: it takes the button's click for its own
  return manual ? (
    <Toggletip
      show
      onClose={() => setManual(false)}
      closeButton
      title="Copy the link"
      placement="bottom-end"
      content={
        <Stack direction="column" gap={1}>
          <Text variant="bodySmall">The browser blocked the clipboard. Copy the address:</Text>
          <Input
            readOnly
            autoFocus
            width={50}
            aria-label="Link to copy"
            value={result?.url ?? ''}
            onFocus={(e) => e.currentTarget.select()}
          />
        </Stack>
      }
    >
      {button}
    </Toggletip>
  ) : (
    button
  );
}
