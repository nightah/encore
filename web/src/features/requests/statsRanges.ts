/** The ranges offered, in days: the log keeps a week. */
export const STATS_RANGES = [1, 3, 7] as const;

export type StatsRange = (typeof STATS_RANGES)[number];
