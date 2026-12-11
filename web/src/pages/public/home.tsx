import { useSearchParams } from "react-router";
import { cldImage } from "@/lib/cld-image";
import {
  THEME_IDS,
  type LandingContent,
  type ThemeId,
} from "@/lib/landing-content";
import { LandingPage } from "@/components/landing/landing-page";
import { AiChat } from "@/components/ai-chat";
import type { PlanView } from "@/lib/plan-price";
import { usePage, Loading, PageError } from "@/runtime/page";
import { useEffect } from "react";

// Padanan app/page.tsx: halaman utama (company profile). Isi diatur Super Admin di /admin/landing.
type Data = {
  landing: LandingContent;
  brand: { name: string; logoUrl: string | null };
  plans: PlanView[];
  user: { role: string; home: string; platform: boolean } | null;
  appsAvailable: boolean;
  stores: { play: string | null; appStore: string | null };
  queueProductUrl: string | null;
  ai: { name: string } | null;
  trialDays?: number;
};

// Gambar Cloudinary diperkecil dan dikonversi otomatis (WebP/AVIF) supaya halaman cepat dimuat.

export default function Home() {
  const { data, error } = usePage<Data>("home");
  const [sp] = useSearchParams();
  useEffect(() => {
    if (!data) return;
    const fill = (s: string) => s.replaceAll("{brand}", data.brand.name);
    document.title = fill(data.landing.seo.title) || data.brand.name;
  }, [data]);
  if (error) return <PageError message={error} />;
  if (!data) return <Loading />;
  const content = data.landing;
  const asked = sp.get("tema") ?? "";
  const preview =
    data.user?.platform && (THEME_IDS as string[]).includes(asked)
      ? (asked as ThemeId)
      : null;
  return (
    <>
      <LandingPage
        content={content}
        theme={preview ?? content.theme}
        brand={data.brand}
        plans={data.plans}
        trialDays={data.trialDays ?? 14}
        appHref={data.user ? data.user.home : null}
        image={cldImage}
        androidHref={data.appsAvailable ? "/unduh" : null}
        stores={data.stores}
        queueProductUrl={data.queueProductUrl}
      />
      {!data.user && data.ai ? (
        <AiChat mode="public" name={data.ai.name} />
      ) : null}
    </>
  );
}
