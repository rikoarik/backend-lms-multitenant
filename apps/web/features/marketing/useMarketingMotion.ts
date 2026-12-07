"use client";

import { useEffect, type RefObject } from "react";
import { gsap } from "gsap";
import { ScrollTrigger } from "gsap/ScrollTrigger";
import Lenis from "lenis";

gsap.registerPlugin(ScrollTrigger);

const REDUCE_QUERY = "(prefers-reduced-motion: reduce)";

/**
 * One-clock GSAP + Lenis motion driver scoped strictly to the marketing landing page.
 *
 * - Single clock: gsap.ticker drives Lenis, ScrollTrigger, scroll progress, and subtle
 *   optical idle sheen (paused off-screen and disabled under prefers-reduced-motion).
 * - First frame is immediately readable (no hidden hero LCP).
 * - Below-the-fold reveals arm only after scrolling begins while still below the viewport,
 *   so full-page static captures and reduced-motion views never hide content.
 */
export function useMarketingMotion(rootRef: RefObject<HTMLDivElement | null>) {
  useEffect(() => {
    const root = rootRef.current;
    if (!root || typeof window === "undefined") return;

    const prefersReduced = window.matchMedia(REDUCE_QUERY).matches;
    const isTouch = window.matchMedia("(hover: none), (pointer: coarse)").matches;
    const progressEl = document.querySelector<HTMLElement>("[data-scroll-progress]");

    const updateProgress = (ratio: number) => {
      if (progressEl) {
        progressEl.style.transform = `scaleX(${Math.min(1, Math.max(0, ratio))})`;
      }
    };

    if (prefersReduced) {
      updateProgress(0);
      return;
    }

    const lenis = new Lenis({
      lerp: 0.1,
      wheelMultiplier: 1,
      touchMultiplier: 1.15,
      anchors: true,
    });

    let armedBelowFold = false;
    const aim = { x: 0, y: 0 };
    const pointer = { x: 0, y: 0 };
    let heroActive = true;
    let obsidianActive = false;

    const heroSheen = root.querySelector<HTMLElement>("[data-stage-sheen]");
    const obsidianSheen = root.querySelector<HTMLElement>("[data-obsidian-sheen]");
    const heroStage = root.querySelector<HTMLElement>("[data-hero-stage]");

    const onPointerMove = (event: PointerEvent) => {
      aim.x = event.clientX / window.innerWidth - 0.5;
      aim.y = event.clientY / window.innerHeight - 0.5;
    };

    if (!isTouch) {
      window.addEventListener("pointermove", onPointerMove, { passive: true });
    }

    const ctx = gsap.context(() => {
      // Crisp, fast optical settle on hero elements (never hides LCP text at opacity 0).
      const heroItems = root.querySelectorAll<HTMLElement>("[data-hero-settle]");
      if (heroItems.length > 0) {
        gsap.from(heroItems, {
          y: 16,
          duration: 0.65,
          stagger: 0.045,
          ease: "expo.out",
          clearProps: "transform",
        });
      }

      // Subtle Apple keynote depth lift on the interactive hardware stage during scroll.
      if (heroStage && !isTouch) {
        gsap.to(heroStage, {
          y: -14,
          ease: "none",
          scrollTrigger: {
            trigger: heroStage,
            start: "top 75%",
            end: "bottom top",
            scrub: 0.6,
          },
        });

        ScrollTrigger.create({
          trigger: heroStage,
          start: "top bottom",
          end: "bottom top",
          onToggle: (self) => {
            heroActive = self.isActive;
          },
        });
      }

      const obsidianSection = root.querySelector<HTMLElement>("[data-obsidian-stage]");
      if (obsidianSection) {
        ScrollTrigger.create({
          trigger: obsidianSection,
          start: "top bottom",
          end: "bottom top",
          onToggle: (self) => {
            obsidianActive = self.isActive;
          },
        });
      }

      const armReveals = () => {
        if (armedBelowFold) return;
        armedBelowFold = true;
        const targets = root.querySelectorAll<HTMLElement>("[data-reveal-item]");
        targets.forEach((el) => {
          const rect = el.getBoundingClientRect();
          if (rect.top > window.innerHeight * 0.96) {
            gsap.set(el, { y: 28, autoAlpha: 0 });
            gsap.to(el, {
              y: 0,
              autoAlpha: 1,
              duration: 0.8,
              ease: "expo.out",
              clearProps: "transform,opacity,visibility",
              scrollTrigger: {
                trigger: el,
                start: "top 90%",
                once: true,
              },
            });
          }
        });
        ScrollTrigger.refresh();
      };

      lenis.on("scroll", (instance: Lenis) => {
        const progress = instance.limit > 0 ? instance.scroll / instance.limit : 0;
        updateProgress(progress);
        if (instance.scroll > 6 && !armedBelowFold) {
          armReveals();
        }
        ScrollTrigger.update();
      });
    }, root);

    // One-clock ticker driving Lenis + subtle ambient optical sheen (pauses off-screen).
    const onTick = (time: number) => {
      lenis.raf(time * 1000);
      const ratio = gsap.ticker.deltaRatio();
      const k = 1 - Math.pow(0.92, ratio);
      pointer.x += (aim.x - pointer.x) * k;
      pointer.y += (aim.y - pointer.y) * k;

      if (heroSheen && heroActive) {
        const driftX = Math.sin(time * 0.42) * 24 + pointer.x * 40;
        heroSheen.style.transform = `translate3d(${driftX.toFixed(2)}%, 0, 0)`;
      }

      if (obsidianSheen && obsidianActive) {
        const driftX = Math.sin(time * 0.36) * 32 + pointer.x * 90;
        const driftY = Math.cos(time * 0.28) * 18 + pointer.y * 56;
        obsidianSheen.style.transform = `translate3d(${driftX.toFixed(1)}px, ${driftY.toFixed(1)}px, 0)`;
      }
    };

    gsap.ticker.add(onTick);
    gsap.ticker.lagSmoothing(0);

    return () => {
      gsap.ticker.remove(onTick);
      if (!isTouch) {
        window.removeEventListener("pointermove", onPointerMove);
      }
      ctx.revert();
      lenis.destroy();
      updateProgress(0);
    };
  }, [rootRef]);
}
