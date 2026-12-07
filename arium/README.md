# Frontend (`arium/`)

The React single-page app for Arium: a news hub for DevOps, SRE, GitOps, DevSecOps and Networking, and a forum to discuss it.
News comes from the API's `GET /api/v1/news`, which serves the articles gathered by the
[news collector](../backend#news-collector).

## Running against the API

The app calls the API at relative `/api/...` URLs, and both `npm run dev` and `npm run preview` proxy `/api` to
`API_PROXY_TARGET` (default `http://localhost:8080`). Nothing about the API's location is baked into the build,
and the browser never makes a cross-origin request. Start the backend (`cd ../backend && go run ./cmd/api`)
before `npm run dev`. In Docker Compose the `app` service sets `API_PROXY_TARGET=http://backend:8080`.
If Mongo has no articles yet, the News Hub shows "No stories for this topic yet"; see the
[collector](../backend#news-collector) for a one-off run.

## Software stack

| | |
|---|---|
| UI | [React 19](https://react.dev) (function components and hooks, `StrictMode`) |
| Build / dev server | [Vite 8](https://vite.dev) with `@vitejs/plugin-react` |
| Routing | [React Router 7](https://reactrouter.com) (`BrowserRouter`, nested routes) |
| Styling | [Tailwind CSS v4](https://tailwindcss.com) via `@tailwindcss/vite`, with theme tokens in `src/index.css` |
| Fonts | Inter and JetBrains Mono, self-hosted via `@fontsource` (no external font requests) |
| Linting | ESLint 10 flat config with `react-hooks` and `react-refresh` rules |
| Language | JavaScript (JSX); no TypeScript yet |

## Layout

```text
arium/
├── index.html                  # Vite entry HTML
├── vite.config.js              # React + Tailwind plugins, /api proxy for dev and preview
├── eslint.config.js
└── src/
    ├── main.jsx                # Mounts <App/> inside ThemeProvider and BrowserRouter
    ├── App.jsx                 # Route table
    ├── index.css               # Tailwind import, @theme tokens, light/dark palettes, ticker animation
    ├── components/
    │   ├── Layout.jsx          # Header with nav and theme toggle, <Outlet/>, footer
    │   ├── NewsCard.jsx        # One story: tags, title link, summary, source, bookmark button
    │   ├── NewsTicker.jsx      # Scrolling "breaking-news.feed" of the 5 latest headlines
    │   ├── ThemeToggle.jsx
    │   ├── auth/               # Turnstile widget, shared form helpers
    │   └── forum/              # Markdown body (lazy-loaded), votes, composer, sign-in prompt
    ├── pages/
    │   ├── Home.jsx            # Hero, calls to action, ticker
    │   ├── NewsHub.jsx         # Topic filter + infinitely scrolling news list
    │   ├── Forum.jsx           # Categories, sort tabs and the thread list
    │   ├── ForumThread.jsx     # A thread and its replies: votes, edit, delete, admin pin/lock
    │   ├── ForumNewThread.jsx  # New thread form
    │   ├── ForumArticle.jsx    # A news article's discussion before its first reply
    │   ├── About.jsx
    │   ├── Login.jsx, Register.jsx                 # Sign-in; sign-up with a Turnstile check
    │   ├── VerifyEmail.jsx                         # Redeems the emailed confirmation link
    │   ├── ForgotPassword.jsx, ResetPassword.jsx   # Password reset by emailed link
    │   └── Admin.jsx           # Ops console: Grafana dashboards and Prometheus targets
    ├── api/news.js             # TOPICS and fetchNews (GET /api/v1/news)
    ├── api/auth.js             # /users calls: login, register, verify, password reset
    ├── api/forum.js            # Forum API client
    ├── auth/                   # AuthProvider: {token, user} in localStorage
    ├── hooks/
    │   ├── useNews.js          # Cursor paging over the news API for one topic
    │   ├── usePaged.js         # Generic cursor paging, used by the forum
    │   ├── useSignupConfig.js  # Turnstile site key from GET /api/v1/users/config
    │   └── useBookmarks.js     # Saved story IDs, persisted to localStorage
    └── theme/                  # ThemeContext provider, context object, useTheme hook
```

## How it works

```mermaid
flowchart TB
    main["main.jsx"] --> theme["ThemeProvider<br/>light / dark / follow system"]
    theme --> router["BrowserRouter"]
    router --> layout["Layout<br/>header · nav · footer"]
    layout --> home["/ Home<br/>hero + NewsTicker"]
    layout --> news["/news NewsHub<br/>filter + infinite scroll"]
    layout --> forum["/forum Forum<br/>threads · replies · votes"]
    layout --> about["/about About"]

    api[("GET /api/v1/news<br/>via api/news.js")] --> home
    api -- "useNews" --> news
    news --> card["NewsCard ×N"]
    bookmarks["useBookmarks<br/>localStorage: arium-bookmarks"] --> news
    theme -. "localStorage: arium-theme<br/>data-theme on html" .-> css["index.css tokens"]
```

- **Routing:** every page renders inside `Layout` through a nested route, so the header and footer stay mounted
  while the `<Outlet/>` changes.
- **News Hub:** `useNews` fetches stories newest first, 6 per request, filtered by topic tag (`devops`, `sre`,
  `gitops`, `devsecops`, `networking`) on the server. An `IntersectionObserver` on a sentinel element requests the next page
  with the API's `nextCursor` when you scroll near the bottom. Changing the filter starts over from the first page
  and aborts any request still in flight. A failed request shows a retry button.
- **Ticker:** fetches the 5 newest stories once on mount, and shows a static line while loading or if the API is
  unreachable.
- **Bookmarks:** `useBookmarks` keeps a `Set` of story IDs in `localStorage`. It still works for the current
  session if storage is blocked, for example in private browsing.
- **Accounts:** `/register` creates an account (with a Cloudflare Turnstile check when the API has a site key,
  read from `GET /api/v1/users/config`) and signs you in; the API emails a confirmation link to `/verify-email`,
  and `Layout` shows a banner with "Resend link" until it's used. `/forgot-password` emails a link to
  `/reset-password`. Those pages remove `?token=` from the address bar once read. Turnstile's script is loaded
  only on the pages that show the widget.
- **Forum:** `/forum` lists threads by category (General, then the news topics) and sort (`active`, `new`, `top`), with pinned
  threads first. `/forum/t/:id` shows a thread and its flat replies; authors can edit for 15 minutes and delete
  any time, and admins can pin, lock and delete. A news card's "Discuss on forum" opens `/forum/news/:articleId`,
  which forwards to the article's thread or, before anyone has replied, offers to start it. Posts are Markdown,
  rendered by `react-markdown` without raw HTML or images; the renderer is a separate chunk loaded with the first
  post. Reading needs no account; posting and voting need a confirmed email.
- **Theme:** with no saved choice, the app follows `prefers-color-scheme`. Toggling saves an explicit
  `light`/`dark` choice and sets `data-theme` on `<html>`. The palettes are CSS variables in `index.css`, and
  Tailwind v4's `@theme` block exposes them as utilities (`bg-bg`, `text-accent`, …).
- **Data shape:** each news item is `{id, title, summary, source, url, tags, publishedAt}`, plus `fetchedAt` and
  `origin` (the collector source), which the UI doesn't use.

## Running

```sh
cd arium
npm ci
npm run dev        # dev server with hot reload
npm run lint
npm run build      # production build to dist/
npm run preview    # serve the production build (port 4173)
```

In Docker the app is built and served with `vite preview` on container port 4173, published as host port 3000.
See [`devops/docker`](../devops/docker).
