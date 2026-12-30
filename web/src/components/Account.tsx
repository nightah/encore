import { Trans, useTranslation } from "react-i18next";

export function SignedInAs({ name }: { name: string }) {
  const { t } = useTranslation("common");
  return (
    // data-sensitive: screenshots show "admin" instead of the real name.
    <Trans t={t} i18nKey="shell.signedInAs" values={{ name }} components={{ name: <span data-sensitive="admin" /> }} />
  );
}
