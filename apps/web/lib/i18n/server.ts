import { cookies } from "next/headers";
import { LOCALE_COOKIE, resolveLocale } from "./config";
import { translate, type MessageVars } from "./messages";

/** Server-side locale for the document shell and server-rendered copy. */
export async function getRequestLocale() {
  const store = await cookies();
  return resolveLocale(store.get(LOCALE_COOKIE)?.value);
}

export async function getServerTranslator(): Promise<(message: string, vars?: MessageVars) => string> {
  const locale = await getRequestLocale();
  return (message, vars) => translate(locale, message, vars);
}
