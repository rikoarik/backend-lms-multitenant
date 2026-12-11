import { isPortError, portErrorCopy } from "./errors";

/**
 * Mutation failures need the same state vocabulary as reads.
 * Never collapse denial/quota/suspension/timeout into one generic sentence.
 */
export function actionErrorMessage(error: unknown, fallback: string): string {
  if (isPortError(error)) {
    const copy = portErrorCopy[error.code];
    return `${copy.title}. ${copy.description}`;
  }
  return fallback;
}
