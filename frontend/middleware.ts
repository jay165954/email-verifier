import { NextResponse, type NextRequest } from "next/server";

// Define protected route prefixes
const PROTECTED_ROUTES = [
  "/dashboard",
  "/verify",
  "/bulk",
  "/history",
  "/domains",
  "/campaign",
  "/api",
  "/webhooks",
  "/credits",
  "/settings",
  "/admin",
];

// Routes that require the "admin" role in addition to authentication
const ADMIN_ROUTES = ["/admin"];

const AUTH_ROUTES = ["/login", "/signup", "/forgot-password", "/reset-password"];

export function middleware(request: NextRequest) {
  const { pathname } = request.nextUrl;

  // In mock / prototype UI demonstration mode, permit browsing
  const isMockMode = process.env.NEXT_PUBLIC_MOCK_MODE !== "false";
  if (isMockMode) {
    return NextResponse.next();
  }

  const authCookie = request.cookies.getAll().find(
    (c) => c.name.startsWith("sb-") && c.name.endsWith("-auth-token")
  );
  const hasSession = Boolean(authCookie?.value);

  // Guard protected routes in production
  const isProtectedRoute = PROTECTED_ROUTES.some((prefix) => pathname.startsWith(prefix));
  if (isProtectedRoute && !hasSession) {
    const loginUrl = new URL("/login", request.url);
    loginUrl.searchParams.set("redirectTo", pathname);
    return NextResponse.redirect(loginUrl);
  }

  // Guard admin routes — require role=admin in the session cookie claims
  // The x-user-role header is set by the backend or Supabase Edge Function
  const isAdminRoute = ADMIN_ROUTES.some((prefix) => pathname.startsWith(prefix));
  if (isAdminRoute && hasSession) {
    const userRole = request.cookies.get("x-user-role")?.value ||
      request.headers.get("x-user-role") ||
      "user";
    if (userRole !== "admin") {
      const dashboardUrl = new URL("/dashboard", request.url);
      dashboardUrl.searchParams.set("unauthorized", "true");
      return NextResponse.redirect(dashboardUrl);
    }
  }

  // Redirect away from auth routes if already authenticated
  const isAuthRoute = AUTH_ROUTES.some((route) => pathname.startsWith(route));
  if (isAuthRoute && hasSession) {
    return NextResponse.redirect(new URL("/dashboard", request.url));
  }

  return NextResponse.next();
}

export const config = {
  matcher: [
    "/dashboard/:path*",
    "/verify/:path*",
    "/bulk/:path*",
    "/history/:path*",
    "/domains/:path*",
    "/campaign/:path*",
    "/api/:path*",
    "/webhooks/:path*",
    "/credits/:path*",
    "/settings/:path*",
    "/admin/:path*",
    "/login",
    "/signup",
    "/forgot-password",
    "/reset-password",
  ],
};
