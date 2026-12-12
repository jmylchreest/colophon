(() => {
  const menu = document.querySelector(".paper-menu");
  if (!menu) return;
  const summary = menu.querySelector("summary");
  const group = menu.previousElementSibling;
  if (!group?.matches(".appearance[data-choice]")) return;

  // Use buttons for the available actions. The shared radios still own the preference.
  const options = document.createElement("div");
  options.className = "paper-options";
  menu.append(options);
  for (const input of group.querySelectorAll("input")) {
    const button = document.createElement("button");
    button.type = "button";
    button.dataset.mode = input.value;
    button.textContent = input.getAttribute("aria-label");
    button.addEventListener("click", () => {
      input.click();
      close();
    });
    options.append(button);
  }

  // Mirror the shared selector, including preference changes in another tab.
  function sync() {
    const current = group.querySelector("input:checked");
    if (!current) return;
    const label = current.getAttribute("aria-label");
    for (const button of options.children) {
      button.hidden = button.dataset.mode === current.value;
    }
    summary.dataset.mode = current.value;
    summary.querySelector("span").textContent = label;
    summary.setAttribute("aria-label", "Colour theme, " + label);
  }
  sync();
  group.hidden = true;
  menu.hidden = false;
  new MutationObserver(sync).observe(group, {
    attributes: true, attributeFilter: ["data-choice"]
  });

  // A closed disclosure can retain its children's completed CSS animations.
  // Reset before paint and stagger only the two visible pages in reading order.
  const reduced = matchMedia("(prefers-reduced-motion: reduce)");
  function resetPages() {
    for (const animation of options.getAnimations({ subtree: true })) {
      animation.cancel();
    }
  }
  if (options.getAnimations && options.animate) {
    reduced.addEventListener("change", resetPages);
    new MutationObserver(() => {
      resetPages();
      if (!menu.open || reduced.matches) return;
      sync();
      options.querySelectorAll("button:not([hidden])").forEach((button, index) => {
        button.animate([
          { opacity: 0, transform: "perspective(28rem) rotateX(-80deg)" },
          { opacity: 1, transform: "none" }
        ], {
          duration: 230, delay: index * 115, fill: "backwards",
          easing: "cubic-bezier(.2,.75,.3,1)"
        });
      });
    }).observe(menu, { attributes: true, attributeFilter: ["open"] });
  }

  function close() {
    menu.open = false;
    summary.focus({ preventScroll: true });
  }
  menu.addEventListener("keydown", event => {
    if (!menu.open) return;
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      close();
    } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const buttons = [...options.querySelectorAll("button:not([hidden])")];
      const i = buttons.indexOf(event.target);
      const step = event.key === "ArrowDown" ? 1 : -1;
      const start = step === 1 ? 0 : buttons.length - 1;
      buttons[i < 0 ? start : (i + step + buttons.length) % buttons.length].focus();
    }
  });
  document.addEventListener("pointerdown", event => {
    if (!menu.contains(event.target)) menu.open = false;
  });
  document.addEventListener("focusin", event => {
    if (!menu.contains(event.target)) menu.open = false;
  });
})();
