export type { AppPorts, AppRuntime, ScreenId, ScreenQuery } from "./ports";
import type { AppRuntime } from "./ports";

export type RuntimeFactory = () => AppRuntime;
