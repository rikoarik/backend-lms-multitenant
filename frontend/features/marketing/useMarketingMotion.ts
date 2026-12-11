"use client";

import { useEffect, type RefObject } from "react";
import { gsap } from "gsap";
import { ScrollTrigger } from "gsap/ScrollTrigger";
import Lenis from "lenis";

gsap.registerPlugin(ScrollTrigger);

const REDUCE_QUERY = "(prefers-reduced-motion: reduce)";

/**
 * One clock for the marketing landing page: Lenis drives natively-smooth scroll,
 * ScrollTrigger reveals below-the-fold sections once, and the reading-progress
 * bar follows the same scroll. Motion is entrance-only: nothing drifts, floats or
 * loops while the page stands still. Reduced motion skips all of it and keeps a
 * plain scroll-progress bar.
 */
export function useMarketingMotion(rootRef: RefObject<HTMLDivElement | null>) {
  useEffect(() => {
    const root = rootRef.current;
    if (!root || typeof window === "undefined") return;

    const prefersReduced = window.matchMedia(REDUCE_QUERY).matches;
    const progressEl = document.querySelector<HTMLElement>("[data-scroll-progress]");

    const updateProgress = (ratio: number) => {
      if (progressEl) {
        progressEl.style.transform = `scaleX(${Math.min(1, Math.max(0, ratio))})`;
      }
    };

    const updateProgressFromWindow = () => {
      const max = document.documentElement.scrollHeight - window.innerHeight;
      updateProgress(max > 0 ? window.scrollY / max : 0);
    };

    if (prefersReduced) {
      updateProgressFromWindow();
      window.addEventListener("scroll", updateProgressFromWindow, { passive: true });
      return () => window.removeEventListener("scroll", updateProgressFromWindow);
    }

    const lenis = new Lenis({
      lerp: 0.1,
      wheelMultiplier: 1,
      touchMultiplier: 1.15,
      anchors: true,
    });

    let armedBelowFold = false;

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

      // Reveal below-the-fold blocks once they approach the viewport. Elements that
      // are already visible on first paint stay visible, so static captures work.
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

    const onTick = (time: number) => {
      lenis.raf(time * 1000);
    };

    gsap.ticker.add(onTick);
    gsap.ticker.lagSmoothing(0);

    return () => {
      gsap.ticker.remove(onTick);
      ctx.revert();
      lenis.destroy();
      updateProgress(0);
    };
  }, [rootRef]);
}
