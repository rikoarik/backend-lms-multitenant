import type { Metadata } from "next";
import { GalleryScreen } from "@/features/dev/GalleryScreen";

export const metadata: Metadata = {
  title: "Component gallery",
  robots: { index: false, follow: false },
};

export default function GalleryPage() {
  return <GalleryScreen />;
}
