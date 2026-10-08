import type { Metadata, Viewport } from "next";
import "./globals.css";

const siteUrl = process.env.NEXT_PUBLIC_APP_URL || "https://app.emailverifierpro.com";

export const viewport: Viewport = {
  themeColor: "#020617",
  colorScheme: "dark",
  width: "device-width",
  initialScale: 1,
};

export const metadata: Metadata = {
  metadataBase: new URL(siteUrl),
  title: {
    default: "Email Verifier Pro | Enterprise Email Intelligence Platform",
    template: "%s | Email Verifier Pro",
  },
  description:
    "Enterprise-grade email verification and deliverability intelligence SaaS. Real-time DNS/MX lookups, disposable domain filters, controlled SMTP mailbox probing, and deterministic risk scoring.",
  keywords: [
    "email verification",
    "email verifier",
    "deliverability intelligence",
    "smtp verify",
    "disposable email detector",
    "mx lookup",
    "catch-all domain detection",
    "email bounce prevention",
  ],
  authors: [{ name: "Email Verifier Pro Team" }],
  creator: "Email Verifier Pro",
  publisher: "Email Verifier Pro",
  formatDetection: {
    email: false,
    address: false,
    telephone: false,
  },
  openGraph: {
    type: "website",
    locale: "en_US",
    url: siteUrl,
    siteName: "Email Verifier Pro",
    title: "Email Verifier Pro | Enterprise Email Intelligence Platform",
    description:
      "Enterprise-grade email verification and deliverability intelligence. Reduce bounces, protect sender reputation, and verify mailboxes with zero false claims.",
    images: [
      {
        url: "/og-image.png",
        width: 1200,
        height: 630,
        alt: "Email Verifier Pro Dashboard & Verification Engine",
      },
    ],
  },
  twitter: {
    card: "summary_large_image",
    title: "Email Verifier Pro | Enterprise Email Intelligence Platform",
    description:
      "Enterprise email verification, controlled SMTP probing, and domain deliverability scoring.",
    creator: "@emailverifierpro",
    images: ["/og-image.png"],
  },
  robots: {
    index: true,
    follow: true,
    googleBot: {
      index: true,
      follow: true,
      "max-video-preview": -1,
      "max-image-preview": "large",
      "max-snippet": -1,
    },
  },
  icons: {
    icon: "/favicon.ico",
  },
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en" className="dark scroll-smooth">
      <body className="antialiased bg-slate-950 text-slate-100 min-h-screen selection:bg-indigo-500/30 selection:text-indigo-200">
        {children}
      </body>
    </html>
  );
}
