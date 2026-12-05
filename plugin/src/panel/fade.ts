/** How long the graph's content takes to fade out when the page leaves for another model's (the view stays where it is). */
export const FADE_OUT_MS = 150;
/** How long it takes to fade in when the page arrives from another model's. */
export const FADE_IN_MS = 200;
/** An arriving graph that has not laid out by now (an error, too large) ends the arrival anyway: its content, or its error, shows. */
export const FADE_FALLBACK_MS = 1000;
