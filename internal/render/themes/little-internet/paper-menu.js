(() => {
  const menu = document.querySelector(".paper-picker .paper-menu");
  if (!menu) return;
  const summary = menu.querySelector("summary");
  const picker = menu.closest(".paper-picker");
  const system = picker.querySelector(".paper-system");
  const device = matchMedia("(prefers-color-scheme: dark)");
  const group = picker.previousElementSibling;
  if (!group?.matches(".appearance[data-choice]")) return;

  // Use buttons for the available actions. The shared radios still own the preference.
  const options = document.createElement("div");
  options.className = "paper-options";
  menu.append(options);
  for (const input of group.querySelectorAll("input")) {
    if (input.value === "system") {
      system.addEventListener("click", () => {
        menu.open = false;
        input.click();
        summary.focus({ preventScroll: true });
      });
      continue;
    }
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
    // Hide the displayed colour even when the saved preference is system.
    const mode = document.documentElement.dataset.theme;
    const label = group.querySelector('input[value="' + mode + '"]').getAttribute("aria-label");
    const preferred = device.matches ? "dark" : "light";
    system.disabled = mode === preferred;
    const action = system.disabled
      ? (current.value === "system" ? "Following system theme" : "Selected theme matches system")
      : "Follow system theme (" + preferred + ")";
    system.title = action;
    system.setAttribute("aria-label", action);
    for (const button of options.children) {
      button.hidden = button.dataset.mode === mode;
    }
    summary.dataset.mode = mode;
    summary.querySelector("span").textContent = label;
    summary.setAttribute("aria-label", "Colour theme, " + label);
  }
  // A pinned colour stays fixed when the device changes, so data-theme alone
  // cannot tell us when the reset action becomes available.
  device.addEventListener("change", sync);
  sync();
  group.hidden = true;
  picker.hidden = false;
  new MutationObserver(sync).observe(document.documentElement, {
    attributes: true, attributeFilter: ["data-theme"]
  });
  new MutationObserver(sync).observe(group, {
    attributes: true, attributeFilter: ["data-choice"]
  });

  // A closed disclosure can retain its children's completed CSS animations.
  // Reset before paint and stagger the available pages in reading order.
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
