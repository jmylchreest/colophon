// Keep the page outline available without JavaScript.
const guideOutline = document.querySelector('.guide-outline');
if (guideOutline) {
  const narrow = matchMedia('(max-width: 70rem)');
  const fit = () => { guideOutline.open = !narrow.matches; };
  fit();
  narrow.addEventListener('change', fit);

  const rail = guideOutline.closest('.rail');
  const sections = [...guideOutline.querySelectorAll('.toc a[href^="#"]')]
    .map(link => ({ link, heading: document.getElementById(link.getAttribute('href').slice(1)) }))
    .filter(({ heading }) => heading);
  let current;
  let pending = false;
  let refresh = false;

  function updateOutline() {
    pending = false;
    if (!sections.length) return;

    // Match the heading offset used by fragment links. The final section
    // may be too short for its heading to reach that line.
    const offset = parseFloat(getComputedStyle(sections[0].heading).scrollMarginTop) + 1;
    const atEnd = window.scrollY > 0 && window.scrollY + window.innerHeight >= document.documentElement.scrollHeight - 1;
    let start = atEnd ? sections.length : 0;
    let end = sections.length;
    while (start < end) {
      const mid = Math.floor((start + end) / 2);
      if (sections[mid].heading.getBoundingClientRect().top <= offset) start = mid + 1;
      else end = mid;
    }
    const next = sections[Math.max(0, start - 1)].link;
    if (next === current && !refresh) return;
    refresh = false;
    if (next !== current) {
      current?.removeAttribute('aria-current');
      current = next;
      current.setAttribute('aria-current', 'location');
    }

    // Scroll only the outline. Leave keyboard navigation and mobile layout alone.
    if (narrow.matches || !guideOutline.open || rail.contains(document.activeElement)) return;
    const bounds = rail.getBoundingClientRect();
    const item = current.getBoundingClientRect();
    // Show the title with the first link if both fit in the panel.
    if (current === sections[0].link && item.bottom - bounds.top + rail.scrollTop <= rail.clientHeight) {
      rail.scrollTop = 0;
      return;
    }
    if (item.top < bounds.top) rail.scrollTop += item.top - bounds.top;
    else if (item.bottom > bounds.bottom) rail.scrollTop += item.bottom - bounds.bottom;
  }

  function scheduleOutline(event) {
    // Let readers browse the outline independently within a section.
    if (event?.type !== 'scroll') refresh = true;
    if (pending) return;
    pending = true;
    requestAnimationFrame(updateOutline);
  }

  window.addEventListener('scroll', scheduleOutline, { passive: true });
  window.addEventListener('resize', scheduleOutline);
  window.addEventListener('pageshow', scheduleOutline);
  guideOutline.addEventListener('toggle', scheduleOutline);
  if (window.ResizeObserver) new ResizeObserver(scheduleOutline).observe(document.querySelector('main'));
  scheduleOutline();
}

// Without popover support the navigation stays in the document.
const manualNav = document.getElementById('manual-nav');
const menuButton = document.querySelector('[popovertarget="manual-nav"]');
if (manualNav && menuButton && 'popover' in manualNav) {
  const compact = matchMedia('(max-width: 52rem)');
  const layout = () => {
    manualNav.popover = compact.matches ? 'auto' : null;
    menuButton.hidden = !compact.matches;
  };
  layout();
  compact.addEventListener('change', layout);
}

// Keep the prompt selectable on hosts without clipboard access.
if (navigator.clipboard?.writeText) {
  for (const box of document.querySelectorAll('.callout-assistant .callout-body')) {
    const prompt = box.querySelector('p:first-child');
    const actions = box.querySelector('p:last-child');
    if (!prompt || !actions || actions === prompt) continue;
    const copy = document.createElement('button');
    copy.type = 'button';
    copy.textContent = 'Copy prompt';
    copy.setAttribute('aria-live', 'polite');
    let reset;
    copy.addEventListener('click', async () => {
      clearTimeout(reset);
      try {
        await navigator.clipboard.writeText(prompt.textContent.trim().replace(/^“|”$/g, ''));
        copy.textContent = 'Copied';
      } catch {
        const range = document.createRange();
        range.selectNodeContents(prompt);
        const selection = window.getSelection();
        selection.removeAllRanges();
        selection.addRange(range);
        copy.textContent = 'Copy selected text manually';
      }
      reset = setTimeout(() => { copy.textContent = 'Copy prompt'; }, 3000);
    });
    actions.append(copy);
  }
}

const versions = document.querySelector('.versions');
if (versions) {
  const list = versions.querySelector('.version-list');
  const more = list.querySelector('.all-versions');
  const browser = document.querySelector('.version-browser');
  const summary = versions.querySelector('summary');
  if (browser?.showModal) {
    const links = [...list.querySelectorAll('a')];
    const choices = links.filter(link => !link.hasAttribute('aria-current'));
    const directory = browser.querySelector('nav');

    // Keep the complete static list available in the dialog.
    for (const link of links) {
      const copy = link.cloneNode(true);
      if (copy.hasAttribute('aria-current')) copy.append(' · Current');
      directory.append(copy);
      link.hidden = true;
    }

    function fitVersions() {
      if (!versions.open) return;
      const focused = document.activeElement;
      // Measure at most six choices, allowing for wrapped labels and zoom.
      const candidates = choices.slice(0, 6);
      for (const link of candidates) link.hidden = false;
      more.hidden = false;
      const space = window.innerHeight - list.getBoundingClientRect().top - 16;
      const heights = candidates.map(link => link.offsetHeight);
      const total = heights.reduce((sum, h) => sum + h, 0);
      more.hidden = choices.length <= candidates.length && total <= space;
      let remaining = space - more.offsetHeight;
      candidates.forEach((link, index) => {
        remaining -= heights[index];
        link.hidden = remaining < 0;
      });
      if (list.contains(focused) && focused.hidden) summary.focus();
    }
    versions.addEventListener('toggle', fitVersions);
    window.addEventListener('resize', fitVersions);
    document.fonts.ready.then(fitVersions);
    fitVersions();
    more.addEventListener('click', () => {
      versions.open = false;
      summary.focus({ preventScroll: true });
      browser.showModal();
    });
  }

  const dismiss = event => {
    if (!versions.contains(event.target)) versions.open = false;
  };
  document.addEventListener('click', dismiss);
  document.addEventListener('focusin', dismiss);
  versions.addEventListener('keydown', event => {
    if (event.key === 'Escape') {
      versions.open = false;
      versions.querySelector('summary').focus();
    }
  });
}
