// Google Analytics for the public Pages site only, and only after the reader accepts. pages/inject-analytics.mjs adds
// this script to dist/pages; the page teams host (dist/site, the release zip) never has it.
//
// Playground addresses carry schedules (#doc=) and flags (?arg=). Google's tag reads the address, the referrer, clicked
// links and form fields itself, as the GA console's settings say and whatever gtag("config") sets (seen 2026-12-22). So
// it runs in a hidden frame (analytics-frame.html) whose address is the page's without query and fragment, and never
// in the page. Removing the frame stops it.
(function () {
  "use strict";
  const script = document.currentScript;
  const id = script.dataset.measurementId;
  const site = new URL(".", script.src);
  // "granted" or "denied"; localStorage is shared by all of the origin. The number goes up when the banner asks for more
  // than before, so everyone is asked again (2: clicks on project links).
  const KEY = "canned-schedules-analytics-2";
  let choice = null; // Also kept here, for browsers that block localStorage.
  try { choice = localStorage.getItem(KEY); } catch (_) {}

  const withoutQuery = (address) => {
    try {
      const url = new URL(address);
      return url.origin + url.pathname;
    } catch (_) {
      return "";
    }
  };

  function load() {
    const frame = document.createElement("iframe");
    frame.id = "analytics-frame";
    frame.hidden = true;
    frame.title = "Analytics";
    frame.referrerPolicy = "no-referrer";
    frame.dataset.measurementId = id;
    frame.dataset.address = withoutQuery(location.href);
    frame.dataset.referrer = withoutQuery(document.referrer);
    frame.dataset.pageTitle = document.title;
    frame.src = new URL("analytics-frame.html", site).href;
    document.body.append(frame);
  }

  // Clicks on links to the project's other places, as events named after the place and nothing else. Separate names, so
  // GA needs no custom dimension to tell them apart and each can be a key event.
  const PLACES = [
    ["repo_click", /^https:\/\/github\.com\/iilei\/canned-schedules(?:[/?#]|$)/],
    ["companion_click", /^https:\/\/(?:github\.com\/iilei|iilei\.github\.io)\/canned-schedules-companion(?:[/?#]|$)/],
    ["demo_click", /^https:\/\/(?:github\.com\/iilei|iilei\.github\.io)\/canned-schedules-demo(?:[/?#]|$)/],
  ];
  function onClick(event) {
    if (event.type === "auxclick" && event.button !== 1) return; // Middle click opens a tab; right click doesn't.
    const link = event.target instanceof Element && event.target.closest("a[href]");
    if (!link) return;
    // In the playground only its own header and footer count: other links can come from the reader's schedule.
    if (document.getElementById("rendered") && !link.closest(".topbar, .footer")) return;
    const place = PLACES.find(([, address]) => address.test(link.href));
    if (place) document.getElementById("analytics-frame")?.contentWindow.sendEvent?.(place[0]);
  }
  document.addEventListener("click", onClick, true);
  document.addEventListener("auxclick", onClick, true);

  function removeCookies() {
    for (const cookie of document.cookie.split(";")) {
      const name = cookie.split("=")[0].trim();
      if (/^_ga(_|$)/.test(name)) {
        document.cookie = `${name}=; path=/; max-age=0`;
        document.cookie = `${name}=; path=/; domain=${location.hostname}; max-age=0`;
      }
    }
  }

  function choose(value) {
    const before = choice;
    choice = value;
    try { localStorage.setItem(KEY, value); } catch (_) {}
    document.getElementById("analytics-banner")?.remove();
    if (value === before) return;
    if (value === "granted") {
      load();
    } else {
      document.getElementById("analytics-frame")?.remove();
      removeCookies();
    }
  }

  function button(label, onClick) {
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = label;
    b.addEventListener("click", onClick);
    return b;
  }

  function privacyLink(label) {
    const a = document.createElement("a");
    a.href = new URL("privacy.html", site).href;
    a.textContent = label;
    return a;
  }

  function ask(focus) {
    document.getElementById("analytics-banner")?.remove();
    const banner = document.createElement("section");
    banner.id = "analytics-banner";
    banner.setAttribute("aria-label", "Analytics cookies");
    const text = document.createElement("p");
    text.append("May this site use Google Analytics cookies to count visits and clicks on links to this project's other pages? Your schedules are never sent. ",
      privacyLink("Privacy"));
    const decline = button("Decline", () => choose("denied"));
    banner.append(text, decline, button("Accept", () => choose("granted")));
    document.body.append(banner);
    if (focus) decline.focus();
  }

  const style = document.createElement("style");
  // Furo's variables in the docs, the playground's own there.
  style.textContent = `
#analytics-banner {
  position: fixed; z-index: 1000; right: 1rem; bottom: 1rem; box-sizing: border-box;
  width: min(26rem, calc(100vw - 2rem)); padding: 1rem;
  display: flex; flex-wrap: wrap; gap: .5rem;
  font-size: .9rem; line-height: 1.45;
  color: var(--color-foreground-primary, var(--text, #1d2129));
  background: var(--color-background-primary, var(--surface, #fff));
  border: 1px solid var(--color-background-border, var(--border, #dde1e7)); border-radius: .5rem;
  box-shadow: 0 .25rem 1.25rem rgba(0, 0, 0, .2);
}
#analytics-banner p { flex: 1 0 100%; margin: 0 0 .25rem; }
#analytics-banner a, .analytics-links a { color: var(--color-brand-content, var(--accent, #0b7a68)); }
#analytics-banner button {
  flex: 1; padding: .45rem .75rem; font: inherit; cursor: pointer; color: inherit; background: transparent;
  border: 1px solid currentColor; border-radius: .35rem;
}
.left-details .analytics-links { display: block; }
.analytics-links button {
  padding: 0; font: inherit; cursor: pointer; background: none; border: 0; text-decoration: underline;
  color: var(--color-brand-content, var(--accent, #0b7a68));
}
@media print { #analytics-banner, .analytics-links { display: none; } }
`;
  document.head.append(style);

  // The way back to the choice, on every page: in the playground's footer or the docs'.
  const links = document.createElement("span");
  links.className = "analytics-links";
  links.append(privacyLink("Privacy"), " · ", button("Cookie settings", () => ask(true)));
  (document.querySelector("footer.footer, .bottom-of-page .left-details") || document.body).append(links);

  if (choice === "granted") load();
  else if (choice !== "denied") ask(false);
})();
