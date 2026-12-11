import { BrandingScreen } from "@/features/tenant/BrandingScreen";

export default async function Screen({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  return <BrandingScreen tenantSlug={slug} />;
}
