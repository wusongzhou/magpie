import type { Transition } from "motion/react";

export const EDITORIAL_EASE: [number, number, number, number] = [0.22, 1, 0.36, 1];

export const PAGE_TRANSITION: Transition = {
  duration: 0.2,
  ease: EDITORIAL_EASE,
};

export const PILL_SPRING: Transition = {
  type: "spring",
  stiffness: 420,
  damping: 36,
  mass: 0.8,
};

export const SUBTLE_FADE: Transition = {
  duration: 0.18,
  ease: EDITORIAL_EASE,
};
