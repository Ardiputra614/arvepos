import { WithPage, useTitle } from "@/runtime/page";
import { GuideEditor } from "@/components/guide-editor";
import { PageHeader } from "@/components/ui";
// Editor artikel panduan (/panduan). Hanya Super Admin.

/* eslint-disable @typescript-eslint/no-explicit-any */
export default function GuideAdminPage() {
  useTitle("Editor panduan");
  return (
    <WithPage<any> name="admin-guide">
      {(data) => {


  return (
    <div>
      <PageHeader title="Editor panduan" />
      <GuideEditor initial={data.guide} uploadEnabled={data.uploadEnabled} brandName={data.brandName} />
    </div>
  );
      }}
    </WithPage>
  );
}
