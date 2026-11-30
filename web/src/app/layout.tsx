import "@/styles/globals.css";

import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "TechLatam",
  description: "TechLatam website skeleton.",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>): React.ReactElement {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
