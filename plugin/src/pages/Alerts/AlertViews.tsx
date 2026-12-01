import React from 'react';
import { useSearchParams } from 'react-router-dom';

import { ViewSwitch } from '../../components/ViewSwitch';
import { withoutPage } from '../../components/paging';

/** The Alerts page's views: Firing (no `?tab=`), History (`?tab=history`) and Open cards (`?tab=open-cards`). */
export type AlertView = 'firing' | 'history' | 'open-cards';

/** The view the address asks for, Firing for none or an unknown one. */
export function alertViewOf(tab: string | null): AlertView {
  return tab === 'history' || tab === 'open-cards' ? tab : 'firing';
}

/** The view switch at the left of the Alerts page's header row, the same on every view. */
export function AlertViews({ view }: { view: AlertView }) {
  const [, setParams] = useSearchParams();
  return (
    <ViewSwitch
      label="View"
      options={[
        { value: 'firing', label: 'Firing' },
        { value: 'history', label: 'History' },
        { value: 'open-cards', label: 'Open cards' },
      ]}
      value={view}
      onChange={(v: AlertView) =>
        setParams((p) => {
          const next = withoutPage(p);
          // An open card's drawer belongs to its view
          next.delete('card');
          if (v === 'firing') {
            next.delete('tab');
          } else {
            next.set('tab', v);
          }
          return next;
        })
      }
    />
  );
}
