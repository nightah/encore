import { type FormEvent, useState } from "react";

import { useTranslation } from "react-i18next";

import { errorMessage } from "@api/client";
import type { PhraseTrial, SkillInfo as Skill } from "@api/generated/model";
import { useTryPhrase } from "@api/skill";
import { Button } from "@components/ui/Button";
import { Label, Section } from "@components/ui/Card";
import { Field, Input, Select } from "@components/ui/Field";
import { Callout } from "@components/ui/States";
import { ReplayResult } from "@features/requests/RequestDetail";

/** What Alexa heard in a tried phrase: the intent and its slots, or why Encore never hears it. */
function HeardResult({ trial }: { trial: PhraseTrial }) {
  const { t } = useTranslation("skill");
  const { heard } = trial;
  return (
    <section aria-label={t("try.heard")} className="flex flex-col gap-2 rounded-[10px] bg-soft px-3.5 py-3">
      <span className="font-semibold">{t("try.heardIn", { locale: trial.locale })}</span>
      {heard.intent ? (
        <span className="font-mono text-[13px]">{heard.intent}</span>
      ) : (
        <span className="text-[13px]">{t("try.noIntent")}</span>
      )}
      {heard.slots.length ? (
        <ul className="flex flex-col gap-0.5 font-mono text-[13px]">
          {heard.slots.map((slot) => (
            <li key={slot.name}>
              {slot.name} = &ldquo;{slot.value}&rdquo;
              {slot.resolved.length ? <span className="text-muted"> → {slot.resolved.join(", ")}</span> : null}
            </li>
          ))}
        </ul>
      ) : null}
      {heard.session_ended ? <span className="text-[13px]">{t("try.sessionEnded")}</span> : null}
      {heard.considered.length ? (
        <div className="flex flex-col gap-0.5">
          <Label>{t("try.considered")}</Label>
          <span className="wrap-anywhere font-mono text-[13px] text-muted">{heard.considered.join(", ")}</span>
        </div>
      ) : null}
    </section>
  );
}

/** Type a phrase and see what the deployed skill's model hears in it, then what Encore would do, without touching Kodi (POST /skill/try). */
export function TryPhraseCard({ skill }: { skill: Skill }) {
  const { t } = useTranslation("skill");
  const [text, setText] = useState("");
  const [locale, setLocale] = useState("");
  const trial = useTryPhrase();

  let blocked = "";
  if (!skill.amazon.connected) blocked = t("try.notConnected");
  else if (!skill.skill_id) blocked = t("try.notDeployed");

  // Only a submit asks Amazon, so typing never sends anything; editing the phrase or locale clears the last answer, which belonged to the old ones. The button stays disabled while a phrase is on its way, without words, or when the skill can't be asked, which stops Enter submitting too.
  function onSubmit(event: FormEvent) {
    event.preventDefault();
    trial.mutate({ text: text.trim(), ...(locale ? { locale } : {}) });
  }

  return (
    <Section id="try-h" title={t("try.title")}>
      <p className="text-[13px] text-muted">{t("try.description")}</p>
      {blocked ? <Callout tone="soft">{blocked}</Callout> : null}
      <form onSubmit={onSubmit} className="flex flex-wrap items-end gap-2.5">
        <Field label={t("try.phrase")} hideLabel className="flex-[1_1_260px]">
          <Input
            value={text}
            maxLength={500}
            disabled={Boolean(blocked)}
            onChange={(event) => {
              setText(event.target.value);
              trial.reset();
            }}
            placeholder={t("try.placeholder")}
          />
        </Field>
        <Field label={t("try.locale")} hideLabel>
          <Select
            value={locale}
            disabled={Boolean(blocked)}
            onChange={(event) => {
              setLocale(event.target.value);
              trial.reset();
            }}
          >
            <option value="">{t("try.defaultLocale")}</option>
            {skill.locales_enabled.map((name) => (
              <option key={name} value={name}>
                {name}
              </option>
            ))}
          </Select>
        </Field>
        <Button type="submit" variant="primary" pending={trial.isPending} disabled={Boolean(blocked) || !text.trim()}>
          {t("try.submit")}
        </Button>
      </form>
      <div aria-live="polite" className="flex flex-col gap-3 empty:hidden">
        {trial.isPending ? <p className="text-[13px] text-muted">{t("try.asking")}</p> : null}
        {trial.error ? (
          <p role="alert" className="rounded-[10px] bg-bad-bg px-3.5 py-2.5 text-bad">
            {errorMessage(trial.error)}
          </p>
        ) : null}
        {trial.data && !trial.isPending ? (
          <>
            <HeardResult trial={trial.data} />
            {trial.data.dry_run ? (
              <ReplayResult replay={trial.data.dry_run} title={t("try.dryRun")} withoutEcho />
            ) : null}
          </>
        ) : null}
      </div>
    </Section>
  );
}
