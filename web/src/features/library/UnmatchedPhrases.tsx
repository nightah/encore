import { useState } from "react";

import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";

import { errorMessage } from "@api/client";
import type {
  Candidate,
  CreateAliasRequestKind,
  UnmatchedPhrase,
  UnmatchedPhraseReasonsItem,
} from "@api/generated/model";
import { useCreateAlias, useMatch } from "@api/library";
import { useDismissUnmatched, useUnmatched } from "@api/requests";
import { Button } from "@components/ui/Button";
import { Chip, type Tone } from "@components/ui/Chip";
import { Field, Select } from "@components/ui/Field";
import { ErrorState, Skeleton } from "@components/ui/States";
import { aliasKind, titleWithYear } from "@features/library/labels";
import { formatRelative } from "@lib/format";

const REASON_TONES: Record<UnmatchedPhraseReasonsItem, Tone> = {
  fallback: "warn",
  low_confidence: "ask",
  not_found: "bad",
  reprompts: "warn",
};

/** Candidates an alias can point at: the server named their kind and ID. */
function aliasable(candidates: Candidate[]): Candidate[] {
  return candidates.filter((c) => c.media_id > 0 && aliasKind(c.kind));
}

/** Recent requests that went wrong for this library, grouped by phrase, each offering an alias or a dismissal (GET /requests/unmatched). */
export function UnmatchedPhrases({ libraryId }: { libraryId: number }) {
  const { t } = useTranslation("library");
  const { data, error, isPending, refetch, fetchNextPage, hasNextPage, isFetchingNextPage } = useUnmatched(libraryId);
  // A phrase that goes wrong between pages moves the rest down, so the next page can repeat the last one.
  const seen = new Set<string>();
  const items = (data?.pages.flatMap((page) => page.items) ?? []).filter(
    (p) => !seen.has(p.phrase) && Boolean(seen.add(p.phrase)),
  );
  return (
    <section
      aria-labelledby="um-h"
      className="flex w-full min-w-0 flex-col gap-3 rounded-xl border border-line bg-surface px-5 py-4.5"
    >
      <h2 id="um-h" className="font-display font-semibold text-lg">
        {t("unmatched.title")}
      </h2>
      <p className="text-[13px] text-muted">{t("unmatched.body")}</p>
      {isPending ? <Skeleton className="h-24" /> : null}
      {error ? <ErrorState error={error} onRetry={() => refetch()} /> : null}
      {data && items.length === 0 ? <p className="text-muted">{t("unmatched.nothing")}</p> : null}
      {items.length ? (
        <ul aria-labelledby="um-h" className="flex flex-col">
          {items.map((phrase) => (
            <PhraseRow key={phrase.phrase} phrase={phrase} libraryId={libraryId} />
          ))}
        </ul>
      ) : null}
      {hasNextPage ? (
        <div className="flex justify-center">
          <Button onClick={() => fetchNextPage()} pending={isFetchingNextPage}>
            {t("unmatched.more")}
          </Button>
        </div>
      ) : null}
    </section>
  );
}

function PhraseRow({ phrase, libraryId }: { phrase: UnmatchedPhrase; libraryId: number }) {
  const { t } = useTranslation("library");
  const dismiss = useDismissUnmatched(libraryId);
  const match = useMatch();
  const [aliasing, setAliasing] = useState(false);
  const label = (phrase.heard || phrase.phrase).trim();

  function startAlias() {
    setAliasing(true);
    match.mutate({ library_id: libraryId, query: label });
  }

  return (
    <li className="flex flex-col gap-2.5 border-line-soft border-b py-3 last:border-b-0">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <span className="flex min-w-0 flex-[1_1_220px] flex-col gap-0.5">
          <span className={label ? "truncate font-medium" : "truncate text-muted italic"}>
            {label ? `“${label}”` : t("unmatched.noWords")}
          </span>
          <span className="text-[12.5px] text-muted">
            {t("unmatched.seen", { count: phrase.count, when: formatRelative(phrase.last_seen) })}
            {phrase.target ? ` · ${phrase.target}` : ""}
            {" · "}
            <Link
              to="/request-log"
              search={{ id: phrase.last_request_id }}
              className="text-link underline-offset-2 hover:text-ink hover:underline"
            >
              {t("unmatched.viewRequest")}
            </Link>
          </span>
        </span>
        <span className="flex flex-wrap gap-1.5">
          {phrase.reasons.map((reason) => (
            <Chip key={reason} tone={REASON_TONES[reason]}>
              {t(`unmatched.reasons.${reason}`)}
            </Chip>
          ))}
        </span>
        <span className="flex flex-wrap gap-2">
          {label && !aliasing ? (
            <Button aria-label={t("unmatched.aliasLabel", { phrase: label })} onClick={startAlias}>
              {t("unmatched.addAlias")}
            </Button>
          ) : null}
          <Button
            variant="ghost"
            aria-label={label ? t("unmatched.dismissLabel", { phrase: label }) : t("unmatched.dismiss")}
            pending={dismiss.isPending}
            onClick={() => dismiss.mutate(phrase.phrase)}
          >
            {t("unmatched.dismiss")}
          </Button>
        </span>
      </div>
      {aliasing ? (
        <AliasPicker
          phrase={phrase.phrase}
          label={label}
          libraryId={libraryId}
          match={match}
          onDone={() => setAliasing(false)}
        />
      ) : null}
    </li>
  );
}

/** The match tester's candidates for the phrase, the top one picked. */
function AliasPicker({
  phrase,
  label,
  libraryId,
  match,
  onDone,
}: {
  phrase: string;
  label: string;
  libraryId: number;
  match: ReturnType<typeof useMatch>;
  onDone: () => void;
}) {
  const { t } = useTranslation("library");
  const createAlias = useCreateAlias();
  const dismiss = useDismissUnmatched(libraryId);
  const [picked, setPicked] = useState<string | undefined>();

  const candidates = match.data ? aliasable(match.data.candidates) : [];
  const chosen = candidates.find((c) => candidateKey(c) === picked) ?? candidates[0];

  async function save(target: Candidate, kind: CreateAliasRequestKind) {
    try {
      // Saved already when only the dismissal failed: the server refuses the same alias twice.
      if (createAlias.data?.media_id !== target.media_id || createAlias.data.kind !== kind) {
        await createAlias.mutateAsync({
          alias: label.toLowerCase(),
          kind,
          library_id: libraryId,
          media_id: target.media_id,
        });
      }
      // The phrase plays now, so it leaves the list.
      await dismiss.mutateAsync(phrase);
      onDone();
    } catch {
      // The failure is already shown as a toast; the picker stays open to try again.
    }
  }

  const chosenKind = chosen ? aliasKind(chosen.kind) : undefined;

  return (
    <div aria-live="polite" className="flex flex-col gap-2.5 rounded-[10px] bg-soft px-3.5 py-3">
      {match.isPending ? <Skeleton className="h-11" /> : null}
      {match.error ? (
        <p role="alert" className="text-bad">
          {errorMessage(match.error)}
        </p>
      ) : null}
      {match.data && candidates.length === 0 ? <p className="text-muted">{t("unmatched.noCandidates")}</p> : null}
      {chosen && chosenKind ? (
        <div className="flex flex-wrap items-end gap-2.5">
          <Field label={t("unmatched.aliasFor", { phrase: label })} className="flex-[1_1_260px]">
            <Select value={candidateKey(chosen)} onChange={(event) => setPicked(event.target.value)}>
              {candidates.map((c) => (
                <option key={candidateKey(c)} value={candidateKey(c)}>
                  {titleWithYear(c)}
                </option>
              ))}
            </Select>
          </Field>
          <Button
            variant="primary"
            pending={createAlias.isPending || dismiss.isPending}
            onClick={() => void save(chosen, chosenKind)}
          >
            {t("unmatched.save")}
          </Button>
        </div>
      ) : null}
      <div>
        <Button variant="ghost" onClick={onDone}>
          {t("unmatched.cancel")}
        </Button>
      </div>
    </div>
  );
}

function candidateKey(c: Candidate): string {
  return `${c.kind}-${c.media_id}`;
}
