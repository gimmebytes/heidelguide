# Frontend and Dark Mode

The frontend is server-rendered HTML from Go templates. Three JavaScript libraries, served from `static/js/`, add the rest: HTMX for the one partial page update, Alpine.js for client state and the Tailwind CSS CDN script for styling. The `/docs` pages also load Mermaid for diagrams. There is no Node.js build; Node is only needed for the Playwright tests.

## Templates

| File | Role |
| --- | --- |
| `templates/base.html` | Layout for every page: head with scripts, navigation bar (logo, Docs link, dark mode toggle, DE/EN switch), `<main>` with the page content, footer |
| `templates/landing.html` | Hero image and the landmark grid (one column on small screens, two from `md`, four from `lg`) |
| `templates/detail.html` | One landmark: image, category and highlight badges, years, rating widget, description and history |
| `templates/partials/rating_widget.html` | The star rating widget, also returned on its own by the rating endpoint |
| `templates/404.html` | The not-found page |
| `templates/docs.html` | The `/docs` viewer |

How the files are parsed and executed is described in [Architecture](architecture.md#templates).

## JavaScript libraries

All of these libraries are downloaded by `make deps` from the URLs in the `Makefile` (listed in [Development](development.md#dependencies)) and committed under `static/js/`, so the app makes no CDN requests at runtime.

| File | Loaded by | Used for |
| --- | --- | --- |
| `static/js/htmx.min.js` | `templates/base.html` | Only the rating widget: the star buttons post the score and swap in the returned widget |
| `static/js/alpine.min.js` | `templates/base.html` (with `defer`) | The `darkMode` state on `<body>` and the hover and score state of the rating widget |
| `static/js/tailwind-cdn.js` | `templates/base.html` | Generates the Tailwind CSS in the browser |
| `static/js/mermaid.min.js` | `templates/docs.html` only | Draws the diagrams in `/docs` |

The HTMX and Alpine.js URLs have no version in them, so `make deps` fetches whatever version is current and can change the committed files. Tailwind (3.4.17) and Mermaid (11.17.2) are pinned in their URLs.

## Tailwind CSS

`static/js/tailwind-cdn.js` is the Tailwind Play CDN build. It scans the page in the browser and generates the CSS for the classes it finds, so there is no CSS build step, and arbitrary variants such as `[&_h2]:font-serif` in `templates/docs.html` work without configuration. `static/css/tailwind.min.css` is in the repository, but no template loads it.

All styling uses Tailwind classes. The only hand-written CSS is the `.font-serif-accent` class (Georgia) in a `<style>` block in `templates/base.html`, used for headings and the logo. It is a plain CSS class, so Tailwind variants such as `dark:` or `hover:` cannot be applied to it; `templates/docs.html` uses Tailwind's `font-serif` instead.

The palette follows the sandstone theme from `.kiro/steering/design.md`: stone and amber for surfaces and accents, emerald for the light-mode navigation bar and footer. The steering file asks for `dark:` variants on every new UI component.

## Dark mode

Dark mode uses Tailwind's class strategy: dark styles apply when `<html>` has the class `dark`. Three pieces in `templates/base.html` make it work:

1. **An inline script in `<head>`, before the other scripts,** adds `dark` to `<html>` before anything renders, so the page does not flash in the wrong theme. It uses the `theme` value in `localStorage` and, if there is none, the `prefers-color-scheme` media query.
2. **The Tailwind configuration** `darkMode: 'class'`. It is set before `static/js/tailwind-cdn.js` loads and set again after it, because the CDN script replaces `window.tailwind` when it loads; without the second assignment Tailwind would follow the operating system setting instead of the class. [.kiro/steering/tailwind-dark-mode.md](../.kiro/steering/tailwind-dark-mode.md) documents this quirk.
3. **Alpine state and the toggle.** `<body>` has `x-data` with a `darkMode` flag computed by the same rule as the inline script. The toggle button's `@click` handler flips the flag, writes `theme` (`dark` or `light`) to `localStorage` and toggles the `dark` class on `<html>`. The steering file explains why all of this sits in the click handler instead of `x-effect` or `$watch`.

```mermaid
flowchart TD
    load["Page load: inline script in head"] --> stored{"localStorage theme"}
    stored -->|"dark"| dark["html gets class dark"]
    stored -->|"another value"| light["html has no dark class"]
    stored -->|"not set"| media{"prefers-color-scheme: dark?"}
    media -->|"yes"| dark
    media -->|"no"| light
    dark --> initial["On /docs pages only: first Mermaid render reads the class"]
    light --> initial
    toggle["Click on the toggle button"] --> flip["darkMode = !darkMode, save theme, toggle class dark on html"]
    flip --> observer["On /docs pages only: MutationObserver sees the class change"]
    observer --> rerender["Mermaid diagrams re-rendered with the dark or light theme"]
```

## The /docs viewer

`/docs` shows the Markdown files from `docs/` inside the app:

- At startup `docs.Load` reads every file listed in `docs.Order` and renders it with `docs.Render`, which uses goldmark with GitHub Flavored Markdown (tables) and heading IDs. Raw HTML in the Markdown is not passed through, so the generated-section marker comments do not show up. The first H1 of each file becomes its title in the sidebar.
- Relative links are rewritten: a link to another page in `docs/` goes to its `/docs` URL, and a link to any other file in the repository goes to that file on GitHub (`docs.RepoURL`). Each page ends with a "View source on GitHub" link.
- `handler.Handler.DocsPage` serves `/docs` (from `docs/README.md`) and `/docs/{page}`, and renders `templates/docs.html` with the page in `handler.PageData.Doc` and the sidebar entries in `handler.PageData.DocNav`.
- `templates/docs.html` styles the rendered HTML through Tailwind arbitrary variants on the `<article>` element (for example `[&_h2]:font-serif`), without a typography plugin.
- A script at the end of `templates/docs.html` loads `static/js/mermaid.min.js`, replaces each `mermaid` code block with a diagram container that keeps the source, and renders it with Mermaid's `base` theme and sandstone colours. A `MutationObserver` on the `class` attribute of `<html>` renders the diagrams again with the dark or light colours whenever the `dark` class appears or disappears; the toggle's click handler itself is unchanged.

## Navigation bar buttons

`.kiro/steering/navbar-buttons.md` sets the conventions for buttons in the navigation bar: `px-2 py-1` padding, `text-sm` for text, `h-4 w-4` icons, `rounded` corners, and `bg-emerald-800 hover:bg-emerald-700` for inactive buttons. The Docs link and the DE/EN buttons use these classes. The dark mode toggle currently uses `p-2 rounded-lg` and `h-5 w-5` icons.
