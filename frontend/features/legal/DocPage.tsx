"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { useT } from "@/lib/i18n/provider";
import styles from "./legal.module.css";

export function DocBreadcrumb({ current }: { current: string }) {
  const t = useT();
  return (
    <nav className={styles.crumbs} aria-label={t("Breadcrumb")}>
      <Link href="/">{t("Home")}</Link>
      <span aria-hidden="true">/</span>
      <span aria-current="page">{current}</span>
    </nav>
  );
}

export function DocPage({
  current,
  title,
  lead,
  sections,
  notice,
  children,
}: {
  current: string;
  title: string;
  lead: string;
  sections: { id: string; label: string }[];
  notice: string;
  children: ReactNode;
}) {
  const t = useT();
  return (
    <article className={styles.doc}>
      <DocBreadcrumb current={current} />
      <header className={styles.head}>
        <h1>{title}</h1>
        <p>{lead}</p>
      </header>
      <div className={styles.body}>
        <nav className={styles.rail} aria-labelledby="contents-title">
          <h2 id="contents-title">{t("On this page")}</h2>
          <ol>
            {sections.map((section) => (
              <li key={section.id}><a href={`#${section.id}`}>{section.label}</a></li>
            ))}
          </ol>
        </nav>
        <div className={styles.content}>
          <p className={styles.notice}>{notice}</p>
          {children}
        </div>
      </div>
    </article>
  );
}

export function DocSection({ id, index, title, children }: { id: string; index: string; title: string; children: ReactNode }) {
  return (
    <section className={styles.section} aria-labelledby={id}>
      <h2 id={id} tabIndex={-1}><span className={styles.sectionNumber} aria-hidden="true">{index}</span>{title}</h2>
      {children}
    </section>
  );
}
