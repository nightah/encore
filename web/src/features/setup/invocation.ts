import type { LocaleInvocation } from "@api/generated/model";

export type Invocation = "encore" | "kodi";

/** The enabled locales that say the chosen invocation differently (French says kodi for both, Japanese writes it in katakana), grouped by what they say, in locale order. */
export function spokenElsewhere(
  invocations: readonly LocaleInvocation[],
  enabled: readonly string[],
  choice: Invocation,
): { name: string; locales: string[] }[] {
  const out: { name: string; locales: string[] }[] = [];
  for (const entry of invocations) {
    const name = entry[choice];
    if (!enabled.includes(entry.locale) || name === choice) continue;
    const group = out.find((g) => g.name === name);
    if (group) group.locales.push(entry.locale);
    else out.push({ locales: [entry.locale], name });
  }
  return out;
}
