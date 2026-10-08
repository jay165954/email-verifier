import { MetadataRoute } from "next";

export default function robots(): MetadataRoute.Robots {
  const baseUrl = process.env.NEXT_PUBLIC_APP_URL || "https://app.emailverifierpro.com";

  return {
    rules: [
      {
        userAgent: "*",
        allow: ["/", "/login", "/signup", "/docs", "/privacy", "/terms"],
        disallow: [
          "/dashboard/",
          "/admin/",
          "/api/",
          "/settings/",
          "/history/",
          "/profile/",
          "/campaign/",
          "/webhooks/",
        ],
      },
    ],
    sitemap: `${baseUrl}/sitemap.xml`,
  };
}
