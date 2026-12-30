import { useTranslation } from "react-i18next";

import type { RequestSummary } from "@api/generated/model";

/** What Alexa heard for a request, quoted; requests without a title (e.g. "what's playing") show their intent instead. */
export function Heard({ request }: { request: Pick<RequestSummary, "heard" | "intent"> }) {
  const { t } = useTranslation("common");
  if (request.heard) return <>{t("heard.quoted", { text: request.heard })}</>;

  return <span className="font-mono text-[13px] text-muted">{request.intent}</span>;
}
