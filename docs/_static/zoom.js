// Screenshots are stored larger than the page shows them. A click (or Enter when focused) on such an image opens the
// same file in an overlay, as large as the window allows; a click, Escape, Enter or Space closes it. No naming
// convention: the displayed file is the big one. Without JavaScript the link opens the file in the tab.
(function () {
  var overlay = null;
  var opener = null;

  function close() {
    if (!overlay) return;
    overlay.remove();
    overlay = null;
    document.documentElement.classList.remove("cs-zoom-open");
    if (opener) opener.focus();
  }

  function open(img, link) {
    opener = link;
    overlay = document.createElement("div");
    overlay.className = "cs-zoom-overlay";
    overlay.setAttribute("role", "dialog");
    overlay.setAttribute("aria-modal", "true");
    overlay.setAttribute("aria-label", img.alt || "Image");
    overlay.tabIndex = -1;
    var big = document.createElement("img");
    big.src = img.currentSrc || img.src;
    big.alt = img.alt;
    overlay.appendChild(big);
    overlay.addEventListener("click", close);
    document.body.appendChild(overlay);
    document.documentElement.classList.add("cs-zoom-open");
    overlay.focus();
  }

  // Sphinx links an image that has a width (`{width="100%"}`) to its file; that link is what a click opens without
  // JavaScript, and what this script turns into the overlay. Images in other links keep their link.
  function wire(img) {
    var link = img.parentElement;
    if (!link || link.tagName !== "A" || link.href !== img.src) return;
    link.classList.add("cs-zoomable");
    link.title = "Show at full size";
    link.addEventListener("click", function (e) {
      if (e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
      e.preventDefault();
      open(img, link);
    });
  }

  document.addEventListener("keydown", function (e) {
    if (overlay && (e.key === "Escape" || e.key === "Enter" || e.key === " ")) {
      e.preventDefault();
      close();
    }
  });

  document.addEventListener("DOMContentLoaded", function () {
    // Furo puts the page's content into article[role=main].
    document.querySelectorAll("article[role=main] a > img").forEach(wire);
  });
})();
