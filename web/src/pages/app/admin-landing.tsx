import { WithPage, useTitle } from "@/runtime/page";
import { LandingEditor } from "@/components/landing-editor";
import { PageHeader } from "@/components/ui";
// Editor company profile (halaman utama). Hanya Super Admin.

/* eslint-disable @typescript-eslint/no-explicit-any */
export default function LandingAdminPage() {
  useTitle("Halaman utama");
  return (
    <WithPage<any> name="admin-landing">
      {(data) => {
  const planCount = data.planCount;

  return (
    <div className="max-w-4xl">
      <PageHeader title="Halaman utama" />
      <LandingEditor initial={data.landing} uploadEnabled={data.uploadEnabled} planCount={planCount} />
    </div>
  );
      }}
    </WithPage>
  );
}
