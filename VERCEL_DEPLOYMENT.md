# VerifyPro - Vercel Deployment Guide

This guide outlines the production deployment of the **VerifyPro Next.js 14 Frontend** to [Vercel](https://vercel.com).

---

## 1. Architecture & Vercel Overview

```
                          ┌──────────────────────────┐
                          │   Vercel Edge Network    │
                          │   (Next.js 14 App Router) │
                          └────────────┬─────────────┘
                                       │
                 ┌─────────────────────┴─────────────────────┐
                 │                                           │
                 ▼                                           ▼
       ┌──────────────────┐                        ┌──────────────────┐
       │   Browser Client │                        │  Supabase Auth   │
       │  (Static/SSR UI) │                        │ (Session Cookie) │
       └─────────┬────────┘                        └──────────────────┘
                 │
                 │ /api/v1/* (Rewrites / Direct)
                 ▼
       ┌────────────────────────┐
       │ Go Backend API (EC2)   │
       │ https://api.domain.com │
       └────────────────────────┘
```

- **Frontend Framework**: Next.js 14 (App Router, TypeScript, Tailwind CSS)
- **Deployment Platform**: Vercel Edge & Serverless Network
- **Build Output**: Optimized Static Pages, Dynamic Server Components, Edge Middleware
- **Security Boundary**: Strictly client-safe public keys (`NEXT_PUBLIC_`) only.

---

## 2. Pre-Deployment Configuration

### Step 1: Vercel Project Settings

When importing the Git repository in the Vercel Dashboard:

| Setting | Value |
| :--- | :--- |
| **Framework Preset** | `Next.js` |
| **Root Directory** | `frontend` |
| **Build Command** | `next build` (default) |
| **Output Directory** | `.next` (default) |
| **Install Command** | `npm install` (default) |
| **Node.js Version** | `20.x` |

---

## 3. Environment Variables

Configure these variables in **Vercel Project Settings $\rightarrow$ Environment Variables**:

### Production & Preview Environments

| Variable | Required | Description | Example |
| :--- | :---: | :--- | :--- |
| `NEXT_PUBLIC_APP_URL` | **Yes** | Public frontend URL | `https://app.emailverifierpro.com` |
| `NEXT_PUBLIC_API_URL` | **Yes** | Go Backend API endpoint | `https://api.emailverifierpro.com` |
| `NEXT_PUBLIC_SUPABASE_URL` | **Yes** | Supabase Project API URL | `https://xyzcompany.supabase.co` |
| `NEXT_PUBLIC_SUPABASE_ANON_KEY` | **Yes** | Public Supabase Anonymous Key | `eyJhbGciOi...` |
| `NEXT_PUBLIC_MOCK_MODE` | **Yes** | Disable demo mode in prod | `false` |

> [!CAUTION]
> **Zero Exposure Rule for Server Secrets:**
> - **DO NOT** add `SUPABASE_SERVICE_ROLE_KEY`, `JWT_SECRET`, `DATABASE_URL`, or `REDIS_PASSWORD` to Vercel environment variables.
> - Any environment variable with the prefix `NEXT_PUBLIC_` is included in the client JavaScript bundle sent to users' browsers.

---

## 4. API Proxying & Rewrites

In `frontend/next.config.mjs`, reverse proxy rewrites forward browser requests from `/api/v1/*` to the backend:

```javascript
/** @type {import('next').NextConfig} */
const nextConfig = {
  reactStrictMode: true,
  poweredByHeader: false,
  async rewrites() {
    const backendUrl = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";
    return [
      {
        source: "/api/v1/:path*",
        destination: `${backendUrl}/api/v1/:path*`,
      },
    ];
  },
};

export default nextConfig;
```

---

## 5. Authentication & Session Handling

1. **Supabase Client**: Initialized with `createClient` using `NEXT_PUBLIC_SUPABASE_URL` and `NEXT_PUBLIC_SUPABASE_ANON_KEY`.
2. **Session Cookies**: Handled automatically by Supabase Auth with secure `SameSite=Lax` / `Secure` cookies (`sb-*-auth-token`).
3. **Route Guard Middleware**: `frontend/middleware.ts` intercepts protected routes (`/dashboard`, `/admin`, `/verify`, `/credits`) and redirects unauthenticated users to `/login`.
4. **Role-Based Access Control**: Admin routes (`/admin/*`) require `x-user-role=admin` verified via cookies/headers.

---

## 6. SEO, Error Handling & Loading States

- **Dynamic Sitemap**: Automatically generated at `https://app.emailverifierpro.com/sitemap.xml` via `frontend/app/sitemap.ts`.
- **Robots Policy**: Configured in `frontend/app/robots.ts` to allow public landing pages while disallowing private dashboard and admin routes.
- **Custom 404 Page**: `frontend/app/not-found.tsx` with user-friendly return actions.
- **Error Boundaries**: `frontend/app/error.tsx` (page-level) and `frontend/app/global-error.tsx` (root-level).
- **Loading Skeletons**: `frontend/app/loading.tsx` and `frontend/app/(dashboard)/loading.tsx` provide smooth transitions.

---

## 7. Custom Domain & DNS Configuration

### Production Custom Domain Setup:

1. In Vercel Project $\rightarrow$ **Settings** $\rightarrow$ **Domains**:
   - Add `app.emailverifierpro.com`
   - Add `emailverifierpro.com` (optional, redirects to `app.emailverifierpro.com` or marketing site).

2. In your DNS Provider (Route 53, Cloudflare, etc.):

| Type | Name | Target / Value | TTL |
| :--- | :--- | :--- | :--- |
| `CNAME` | `app` | `cname.vercel-dns.com.` | Auto / 300 |
| `A` | `@` | `76.76.21.21` | Auto / 300 |

---

## 8. Build & Deployment Verification

### Local Build Test:
```bash
cd frontend
npm install
npm run build
```

Expected Output:
```
✓ Compiled successfully
✓ Generating static pages (10/10)
✓ Finalizing page optimization
```

### Automated Deployments:
- Push to `main` branch $\rightarrow$ Deploys automatically to Production.
- Pull Requests $\rightarrow$ Deploy automatic Preview URLs with isolated preview builds.
