// Replaces an animated diagram image (<img data-diagram>, set by site.py) with the same SVG in the page,
// and adds play, one button per scene and full screen. Without JavaScript, or if anything fails, the image stays.
(function () {
  "use strict";

  const ICONS = { pause: "M14 19h4V5h-4M6 19h4V5H6z", play: "M8 5.14v14l11-7z", full: "M5 5h5v2H7v3H5zm9 0h5v5h-2V7h-3zM5 14h2v3h3v2H5zm12 0h2v5h-5v-2h3z" };

  function button(className, label, icon) {
    const node = document.createElement("button");
    node.type = "button";
    node.className = className;
    if (icon) {
      node.setAttribute("aria-label", label);
      node.innerHTML = `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="${icon}"/></svg>`;
    } else node.textContent = label;
    return node;
  }

  function controls(root, svg) {
    const scenes = JSON.parse(svg.dataset.scenes);
    const animations = svg.getAnimations({ subtree: true });
    if (!animations.length) return;
    const length = animations[0].effect.getTiming().duration;
    const bar = document.createElement("div");
    bar.className = "diagram__controls";
    const caption = document.createElement("p");
    caption.className = "diagram__caption";
    let toggle = button("diagram__icon", "Pause", ICONS.pause);
    let paused = false;

    function pause(value) {
      paused = value;
      animations.forEach((animation) => (paused ? animation.pause() : animation.play()));
      const next = button("diagram__icon", paused ? "Play" : "Pause", paused ? ICONS.play : ICONS.pause);
      toggle.innerHTML = next.innerHTML;
      toggle.setAttribute("aria-label", next.getAttribute("aria-label"));
    }
    function seek(seconds) {
      animations.forEach((animation) => (animation.currentTime = seconds * 1000));
    }
    toggle.addEventListener("click", () => pause(!paused));

    const buttons = scenes.map((scene) => {
      const node = button("diagram__scene", scene.label);
      node.addEventListener("click", () => (pause(false), seek(scene.at + 0.05), update()));
      return node;
    });
    function update() {
      const time = (animations[0].currentTime % length) / 1000;
      const current = scenes.findLastIndex((scene) => time >= scene.at);
      if (caption.textContent !== scenes[current].caption) caption.textContent = scenes[current].caption;
      buttons.forEach((node, n) => {
        const end = n + 1 < scenes.length ? scenes[n + 1].at : length / 1000;
        node.toggleAttribute("aria-current", n === current);
        node.style.setProperty("--progress", n === current ? (time - scenes[n].at) / (end - scenes[n].at) : 0);
      });
    }

    bar.append(toggle, ...buttons);
    if (root.requestFullscreen) {
      const full = button("diagram__icon diagram__full", "Full screen", ICONS.full);
      full.addEventListener("click", () => (document.fullscreenElement ? document.exitFullscreen() : root.requestFullscreen()));
      bar.append(full);
    }
    root.append(bar, caption);
    seek(0);
    const timer = setInterval(() => (root.isConnected ? update() : clearInterval(timer)), 100);
  }

  async function start() {
    for (const image of document.querySelectorAll("img[data-diagram]")) {
      image.removeAttribute("data-diagram");
      try {
        const response = await fetch(image.src);
        if (!response.ok) throw new Error("diagram: " + response.status);
        const svg = new DOMParser().parseFromString(await response.text(), "image/svg+xml").documentElement;
        if (svg.nodeName !== "svg") throw new Error("diagram: not an SVG");
        const root = document.createElement("div");
        root.className = "diagram";
        const view = document.createElement("div");
        view.className = "diagram__view";
        const drawing = document.importNode(svg, true);
        // Below this width the text is too small to read, and the drawing scrolls.
        drawing.style.minWidth = `${drawing.viewBox.baseVal.width / 32}rem`;
        view.append(drawing);
        root.append(view);
        image.replaceWith(root);
        controls(root, view.firstElementChild);
      } catch (error) {
        console.warn("The diagram stays an image:", error);
      }
    }
  }

  // document$ emits on every page the theme loads without a full reload.
  if (window.document$) window.document$.subscribe(start);
  else if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start);
  else start();
})();
