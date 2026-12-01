/**
 * The width of the names' column (px): the time track starts after it. The entity drawer's details and tables line
 * their second column up with the track by it.
 */
export const LABEL_WIDTH = 240;

/** The time range the rows draw over, and where a time falls on it. */
export interface Scale {
  from: number;
  to: number;
  timeZone: string;
  /** A time (ms) as a CSS left offset (percent of the track's width). */
  at: (t: number) => string;
}
