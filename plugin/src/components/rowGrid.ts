import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';

// The columns of the model list, shared by its header, its rows and its placeholder rows so every row lines up. The
// cells say which column they are in with data-col; the rows, header and placeholders carry data-grid.

/**
 * The buttons column's width, the same on every list: the Default toggle (the Favorites tab) and the star (its place
 * stays empty on the lists without stars) are right-aligned in it, so the columns are where they are everywhere.
 */
export const ACTIONS_WIDTH = '176px';

/** The columns, left to right: model, state, 24 h strip, the actions' icons. */
const template = (actions: string) => ['minmax(120px, 1fr)', '88px', '160px', actions].join(' ');

/** The list's wrapper and the template every row of it uses; every column but Model has a fixed width. */
export const getGridStyles = (_theme: GrafanaTheme2, actions = ACTIONS_WIDTH) => ({
  list: css({
    '[data-grid]': { gridTemplateColumns: template(actions) },
  }),
});
