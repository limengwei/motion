(() => {
  const card = document.querySelector('#card');
  const label = document.querySelector('#label');
  const value = document.querySelector('#value');
  const scale = document.querySelector('#scale');
  const state = { progress: 0 };
  const numberFormat = new Intl.NumberFormat('en-US');
  label.textContent = settings.text;
  card.style.color = settings.color;

  function draw() {
    const amount = 1 - (1 - Math.min(1, state.progress / 0.82)) ** 3;
    value.textContent = numberFormat.format(Math.round(settings.value * amount));
    scale.style.clipPath = 'inset(0 ' + (100 * (1 - amount)) + '% 0 0)';
    card.style.opacity = String(Math.min(1, state.progress * 12));
  }
  const timeline = gsap.timeline({ paused: true });
  timeline.to(state, { progress: 1, duration: settings.duration, ease: 'none', onUpdate: draw }, 0);
  window.__timelines = window.__timelines || {};
  window.__timelines.motion = timeline;
  draw();
  const query = new URLSearchParams(location.search);
  if (query.has('poster')) timeline.progress(0.48);
  if (query.has('play')) timeline.repeat(-1).play();
})();
