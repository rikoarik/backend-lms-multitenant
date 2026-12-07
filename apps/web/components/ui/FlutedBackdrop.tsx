"use client";

import { Component, type ReactNode, useEffect, useState } from "react";
import { FlutedGlass } from "@paper-design/shaders-react";
import { tokenValues } from "@lms/design-tokens/values";

interface BoundaryState {
  failed: boolean;
}

class ShaderBoundary extends Component<{ children: ReactNode }, BoundaryState> {
  override state: BoundaryState = { failed: false };

  static getDerivedStateFromError(): BoundaryState {
    return { failed: true };
  }

  override render() {
    if (this.state.failed) return null;
    return this.props.children;
  }
}

function hasWebGL2(): boolean {
  if (typeof window === "undefined" || typeof document === "undefined") return false;
  try {
    const canvas = document.createElement("canvas");
    const gl = canvas.getContext("webgl2");
    return Boolean(gl);
  } catch {
    return false;
  }
}

export function FlutedBackdrop({ className }: { className?: string }) {
  const [ready, setReady] = useState(false);

  useEffect(() => {
    if (!hasWebGL2()) return;
    const frame = window.requestAnimationFrame(() => setReady(true));
    return () => window.cancelAnimationFrame(frame);
  }, []);

  if (!ready) return null;

  return (
    <ShaderBoundary>
      <FlutedGlass
        size={0.89}
        shape="lines"
        angle={0}
        distortionShape="prism"
        distortion={0.5}
        shift={0}
        blur={0}
        edges={0.25}
        stretch={0}
        scale={1.11}
        fit="cover"
        highlights={0.1}
        shadows={0.2}
        grainMixer={0.1}
        grainOverlay={0.1}
        colorBack={tokenValues.color.primitive.transparent}
        colorHighlight={tokenValues.color.primitive["neutral-0"]}
        colorShadow={tokenValues.color.primitive["pure-black"]}
        className={className}
      />
    </ShaderBoundary>
  );
}
