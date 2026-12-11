"use client";

import { useEffect, useId, useMemo, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { Icon } from "@/components/ui/icons";
import { useLocale, useT } from "@/lib/i18n/provider";
import { buildWhatsAppUrl, SUPPORT_OPEN_EVENT, SUPPORT_WHATSAPP_AVAILABLE } from "@/lib/support";
import { answerProductQuestion, getQuickQuestions } from "./productAssistant";
import styles from "./support.module.css";

interface ChatMessage {
  id: string;
  role: "user" | "assistant";
  text: string;
  link?: { href: string; label: string };
  escalateHref?: string;
}

const MAX_INPUT = 500;
const THINK_MS = 340;
const REDUCE_QUERY = "(prefers-reduced-motion: reduce)";
const FOCUSABLE = 'a[href], button:not([disabled]), textarea:not([disabled]), input:not([disabled]), [tabindex]:not([tabindex="-1"])';

export function SupportChatFab() {
  const t = useT();
  const locale = useLocale();
  const [open, setOpen] = useState(false);
  const [channel, setChannel] = useState<"assistant" | "whatsapp">("assistant");
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [draft, setDraft] = useState("");
  const [pending, setPending] = useState(false);

  const fabRef = useRef<HTMLButtonElement | null>(null);
  const panelRef = useRef<HTMLDivElement | null>(null);
  const inputRef = useRef<HTMLTextAreaElement | null>(null);
  const whatsAppRef = useRef<HTMLAnchorElement | null>(null);
  const listRef = useRef<HTMLDivElement | null>(null);
  const timerRef = useRef<number | null>(null);
  const sequence = useRef(0);
  const wasOpen = useRef(false);
  const openerRef = useRef<HTMLElement | null>(null);

  const panelId = useId();
  const titleId = useId();

  const quickQuestions = useMemo(() => getQuickQuestions(locale), [locale]);
  const whatsAppHref = buildWhatsAppUrl(
    t("Hi DexSkill team, I'd like to ask about the product."),
  );

  const prefersReducedMotion = () =>
    typeof window !== "undefined" &&
    typeof window.matchMedia === "function" &&
    window.matchMedia(REDUCE_QUERY).matches;

  const nextId = () => {
    sequence.current += 1;
    return `support-msg-${sequence.current}`;
  };

  const buildEscalation = (question: string): string | undefined => {
    const base = t("Hi DexSkill team, I'd like to ask about the product.");
    const trimmed = question.trim().slice(0, 180);
    return buildWhatsAppUrl(trimmed ? `${base}\n\n${trimmed}` : base) ?? undefined;
  };

  const send = (raw: string) => {
    const question = raw.replace(/\s+/g, " ").trim().slice(0, MAX_INPUT);
    if (!question || pending || channel !== "assistant") return;

    const reply = answerProductQuestion(question, locale);
    const escalateHref =
      reply.kind === "answer" ? undefined : buildEscalation(question);

    setMessages((current) => [
      ...current,
      { id: nextId(), role: "user", text: question },
    ]);
    setDraft("");
    setPending(true);
    inputRef.current?.focus();

    timerRef.current = window.setTimeout(() => {
      setMessages((current) => [
        ...current,
        {
          id: nextId(),
          role: "assistant",
          text: reply.text,
          ...(reply.kind === "answer" && reply.link ? { link: reply.link } : {}),
          ...(escalateHref ? { escalateHref } : {}),
        },
      ]);
      setPending(false);
      timerRef.current = null;
    }, prefersReducedMotion() ? 0 : THINK_MS);
  };

  useEffect(() => {
    if (!open) {
      if (wasOpen.current) {
        wasOpen.current = false;
        const opener = openerRef.current;
        (opener?.isConnected ? opener : fabRef.current)?.focus();
        openerRef.current = null;
      }
      return;
    }

    wasOpen.current = true;
    if (channel === "whatsapp" && SUPPORT_WHATSAPP_AVAILABLE) {
      whatsAppRef.current?.focus();
    } else {
      inputRef.current?.focus();
    }
  }, [open, channel]);

  useEffect(() => {
    if (!open) return;
    const previous = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = previous;
    };
  }, [open]);

  useEffect(() => {
    const list = listRef.current;
    if (!list) return;
    list.scrollTop = list.scrollHeight;
  }, [messages, pending, channel, open]);

  useEffect(
    () => () => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current);
        timerRef.current = null;
      }
    },
    [],
  );

  useEffect(() => {
    const openFromPage = (event: Event) => {
      openerRef.current = event.target instanceof HTMLElement ? event.target : null;
      setChannel("assistant");
      setOpen(true);
    };
    window.addEventListener(SUPPORT_OPEN_EVENT, openFromPage);
    return () => window.removeEventListener(SUPPORT_OPEN_EVENT, openFromPage);
  }, []);

  const close = () => setOpen(false);

  const handlePanelKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === "Escape") {
      event.preventDefault();
      close();
      return;
    }
    if (event.key !== "Tab") return;
    const focusables = panelRef.current?.querySelectorAll<HTMLElement>(FOCUSABLE);
    if (!focusables || focusables.length === 0) return;
    const first = focusables[0];
    const last = focusables[focusables.length - 1];
    if (!first || !last) return;
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  };

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    send(draft);
  };

  const handleComposerKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key === "Enter" && !event.shiftKey) {
      event.preventDefault();
      send(draft);
    }
  };

  const activeChannel =
    channel === "whatsapp" && SUPPORT_WHATSAPP_AVAILABLE ? "whatsapp" : "assistant";

  const greeting = (
    <div className={`${styles.bubble} ${styles.assistant}`}>
      <p>{t("Hi, I can answer questions about DexSkill.")}</p>
    </div>
  );

  return (
    <>
      {open ? (
        <>
          <div className={styles.overlay} aria-hidden="true" onClick={close} />
          <div
            id={panelId}
            ref={panelRef}
            className={styles.panel}
            role="dialog"
            aria-modal="true"
            aria-labelledby={titleId}
            onKeyDown={handlePanelKeyDown}
          >
            <header className={styles.header}>
              <div className={styles.headerMain}>
                <span className={styles.headerIcon} aria-hidden="true">
                  <Icon name="chat" size={20} />
                </span>
                <div className={styles.headerCopy}>
                  <h2 id={titleId} className={styles.title}>
                    {t("DexSkill help")}
                  </h2>
                  <p className={styles.subtitle}>{t("Product guide")}</p>
                </div>
              </div>
              <button
                type="button"
                className={styles.close}
                onClick={close}
                aria-label={t("Close support chat")}
              >
                <Icon name="close" size={16} />
              </button>
            </header>

            {SUPPORT_WHATSAPP_AVAILABLE ? (
              <div className={styles.channels} role="group" aria-label={t("Switch support channel")}>
                <button
                  type="button"
                  className={styles.channel}
                  aria-pressed={activeChannel === "assistant"}
                  onClick={() => setChannel("assistant")}
                >
                  {t("Assistant")}
                </button>
                <button
                  type="button"
                  className={styles.channel}
                  aria-pressed={activeChannel === "whatsapp"}
                  onClick={() => setChannel("whatsapp")}
                >
                  {t("WhatsApp")}
                </button>
              </div>
            ) : null}

            {activeChannel === "whatsapp" && whatsAppHref ? (
              <div className={styles.waBody}>
                <p className={styles.waTitle}>{t("Talk to the DexSkill team")}</p>
                <p className={styles.waText}>
                  {t("WhatsApp is for anything outside the product guide.")}
                </p>
                <p className={styles.waText}>
                  {t("Use it for onboarding, plans, a demo or a question the guide cannot answer.")}
                </p>
                <a
                  ref={whatsAppRef}
                  className={styles.waCta}
                  href={whatsAppHref}
                  target="_blank"
                  rel="noreferrer"
                >
                  <Icon name="chat" size={16} />
                  {t("Open WhatsApp")}
                </a>
                <button
                  type="button"
                  className={styles.waBack}
                  onClick={() => setChannel("assistant")}
                >
                  {t("Back to the product guide")}
                </button>
              </div>
            ) : (
              <>
                {messages.length === 0 ? (
                  <div className={`${styles.messages} ${styles.messagesStart}`}>
                    {greeting}
                    <div className={styles.quick} role="group" aria-label={t("Quick questions")}>
                      {quickQuestions.map((question) => (
                        <button
                          key={question.id}
                          type="button"
                          className={styles.quickChip}
                          onClick={() => send(question.text)}
                          disabled={pending}
                        >
                          {question.text}
                        </button>
                      ))}
                    </div>
                  </div>
                ) : (
                  <div
                    ref={listRef}
                    className={styles.messages}
                    role="log"
                    aria-live="polite"
                    aria-relevant="additions"
                  >
                    {greeting}
                    {messages.map((message) => (
                      <div
                        key={message.id}
                        className={`${styles.bubble} ${
                          message.role === "user" ? styles.user : styles.assistant
                        }`}
                      >
                        <p>{message.text}</p>
                        {message.link ? (
                          <a className={styles.messageLink} href={message.link.href}>
                            {message.link.label}
                          </a>
                        ) : null}
                        {message.escalateHref ? (
                          <a
                            className={styles.escalate}
                            href={message.escalateHref}
                            target="_blank"
                            rel="noreferrer"
                          >
                            <Icon name="chat" size={16} />
                            {t("Continue on WhatsApp")}
                          </a>
                        ) : null}
                      </div>
                    ))}
                    {pending ? (
                      <div className={styles.typingRow} role="status">
                        <span className="visually-hidden">{t("Assistant is typing")}</span>
                        <span className={styles.typing} aria-hidden="true">
                          <span className={styles.typingDot} />
                          <span className={styles.typingDot} />
                          <span className={styles.typingDot} />
                        </span>
                      </div>
                    ) : null}
                  </div>
                )}

                <form className={styles.composer} onSubmit={handleSubmit}>
                  <textarea
                    ref={inputRef}
                    className={styles.input}
                    value={draft}
                    onChange={(event) => setDraft(event.target.value)}
                    onKeyDown={handleComposerKeyDown}
                    maxLength={MAX_INPUT}
                    rows={1}
                    placeholder={t("Type your question")}
                    aria-label={t("Type your question")}
                  />
                  <button
                    type="submit"
                    className={styles.send}
                    disabled={!draft.trim() || pending}
                    aria-label={t("Send question")}
                  >
                    <Icon name="arrow-right" size={16} />
                  </button>
                </form>
                <p className={styles.note}>{t("Answers come from the DexSkill product guide.")}</p>
              </>
            )}
          </div>
        </>
      ) : null}

      <button
        ref={fabRef}
        type="button"
        className={styles.fab}
        data-open={open ? "true" : "false"}
        aria-label={open ? t("Close support chat") : t("Open support chat")}
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        onClick={() => setOpen((current) => !current)}
      >
        <Icon name="chat" size={24} />
      </button>
    </>
  );
}
