import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { z } from "zod";

import { Page } from "@components/Page";
import { ButtonLink } from "@components/ui/Button";
import { STATS_RANGES } from "@features/requests/statsRanges";
import { RangePicker, UsageStats } from "@features/requests/UsageStats";

const searchSchema = z.object({
  days: z.literal(STATS_RANGES).optional().catch(undefined),
});

export const Route = createFileRoute("/_shell/request-log_/stats")({
  component: UsageStatsPage,
  validateSearch: searchSchema,
});

function UsageStatsPage() {
  const { t } = useTranslation("requests");
  const search = Route.useSearch();
  const navigate = useNavigate({ from: Route.fullPath });
  const days = search.days ?? 7;
  return (
    <Page
      title={t("stats.title")}
      description={t("stats.description")}
      actions={<ButtonLink to="/request-log">{t("title")}</ButtonLink>}
    >
      <RangePicker days={days} onChange={(next) => navigate({ replace: true, search: { days: next } })} />
      <UsageStats days={days} />
    </Page>
  );
}
