// Reference only (from the mock's component). In the site, implement as a small client hook/component.
// The mock picks targets by DOM heuristics; in the site, mark targets explicitly (see TASK.md).
  _setupReveal() {
    const root = document.querySelector('.tl-root'); if (!root) return;
    const mark = (el, dir, delay) => { if (!el || el.dataset.rv) return; el.dataset.rv = dir; el.style.setProperty('--rv-d', (delay || 0) + 'ms'); };
    const text = root.querySelector('.tl-htext');
    if (text) { let i = 0; const kids = [text.children[0], ...(root.querySelector('.tl-hmid') || { children: [] }).children, root.querySelector('.tl-hfoot')]; kids.forEach((k) => mark(k, 'up', 100 * i++)); }
    const stage = root.querySelector('.tl-herocard > [role="region"]'); mark(stage, 'fade', 250);
    root.querySelectorAll('section').forEach((sec) => {
      if (sec.querySelector('.tl-herocard')) return;
      const inner = sec.querySelector('.tl-sec') || sec.firstElementChild; if (!inner) return;
      if (!sec.querySelector('.tl-sec')) { mark(inner, 'up', 0); return; }
      [...inner.children].forEach((c) => {
        if (c.matches('svg, [aria-hidden="true"]')) return;
        if (c.querySelector('h2') || c.matches('h2')) { mark(c, 'right', 0); return; }
        const st = getComputedStyle(c);
        if (c.children.length >= 3 && (st.display === 'grid' || (st.display === 'flex' && st.flexDirection === 'row'))) { [...c.children].forEach((g, i) => mark(g, 'up', 120 + Math.min(i, 5) * 100)); return; }
        mark(c, 'up', 150);
      });
    });
    root.querySelectorAll('#faq .tl-sec > *:not(:first-child)').forEach((el, i) => { el.style.setProperty('--rv-d', (100 + Math.min(i, 5) * 80) + 'ms'); });
    this._rvEls = [...root.querySelectorAll('[data-rv]')];
    if (this._reduce || typeof IntersectionObserver !== 'function') { this._rvEls.forEach((e) => e.classList.add('rv-in')); return; }
    this._rvIO = new IntersectionObserver((es) => es.forEach((x) => { if (x.isIntersecting) { x.target.classList.add('rv-in'); this._rvIO.unobserve(x.target); } }), { threshold: 0.12, rootMargin: '0px 0px -60px 0px' });
    requestAnimationFrame(() => this._rvEls.forEach((e) => this._rvIO.observe(e)));
  }
  _replay() {
    if (!this._rvEls || !this._rvIO) return;
    this._rvEls.forEach((e) => { e.classList.remove('rv-in'); this._rvIO.unobserve(e); });
    setTimeout(() => this._rvEls.forEach((e) => this._rvIO.observe(e)), 80);
  }
