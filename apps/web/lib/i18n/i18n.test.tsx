import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import ts from "typescript";
import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Chart, Timeline } from "@/components/ui/feedback";
import { Dropdown } from "@/components/ui/dropdown";
import { ErrorState, LoadingState } from "@/components/ui/states";
import { PendingScreen } from "@/components/patterns/PendingScreen";
import { LOCALE_COOKIE } from "./config";
import { I18nProvider, useI18n } from "./provider";
import { interpolate, translate } from "./messages";
import { idCatalog } from "./catalog/id";

describe("message catalog", () => {
  it("returns the English source string for en", () => {
    expect(translate("en", "Sign in")).toBe("Sign in");
  });

  it("returns Indonesian for a translated key", () => {
    expect(translate("id", "Sign in")).toBe("Masuk");
    expect(translate("id", "Interface language")).toBe("Bahasa antarmuka");
  });

  it("falls back to English when a key is not translated", () => {
    expect(translate("id", "This phrase is intentionally not in the catalog")).toBe(
      "This phrase is intentionally not in the catalog",
    );
  });

  it("interpolates named placeholders", () => {
    expect(interpolate("Open {id} · page {page}", { id: "row_1", page: 2 })).toBe("Open row_1 · page 2");
    expect(translate("id", "Open {id}", { id: "row_1" })).toBe("Buka row_1");
  });

  it("keeps unknown placeholders instead of rendering undefined", () => {
    expect(interpolate("Hello {name}", {})).toBe("Hello {name}");
  });

  it("does not contain an empty translation", () => {
    for (const [key, value] of Object.entries(idCatalog)) {
      expect(key.trim().length, `empty key with value ${value}`).toBeGreaterThan(0);
      expect(value.trim().length, `empty translation for key: ${key}`).toBeGreaterThan(0);
    }
  });

  it("preserves matching named placeholders across all Indonesian translations", () => {
    const extractVars = (text: string): string =>
      Array.from(new Set(text.match(/\{(\w+)\}/g) ?? []))
        .sort()
        .join(",");
    const mismatches: string[] = [];
    for (const [key, value] of Object.entries(idCatalog)) {
      if (extractVars(key) !== extractVars(value)) {
        mismatches.push(`${key} -> ${value}`);
      }
    }
    expect(mismatches, `Placeholder mismatches:\n${mismatches.join("\n")}`).toEqual([]);
  });
});

function LocaleProbe() {
  const { locale, setLocale, t } = useI18n();
  return (
    <div>
      <span data-testid="locale">{locale}</span>
      <span data-testid="copy">{t("Sign in")}</span>
      <button type="button" onClick={() => setLocale("id")}>
        switch
      </button>
    </div>
  );
}

describe("I18nProvider", () => {
  it("persists the selected locale in the lms.locale cookie and updates document lang", async () => {
    document.cookie = `${LOCALE_COOKIE}=; Path=/; Max-Age=0`;
    const user = userEvent.setup();
    render(
      <I18nProvider initialLocale="en">
        <LocaleProbe />
      </I18nProvider>,
    );
    expect(screen.getByTestId("locale")).toHaveTextContent("en");
    expect(screen.getByTestId("copy")).toHaveTextContent("Sign in");

    await user.click(screen.getByRole("button", { name: "switch" }));

    expect(screen.getByTestId("locale")).toHaveTextContent("id");
    expect(screen.getByTestId("copy")).toHaveTextContent("Masuk");
    expect(document.cookie).toContain(`${LOCALE_COOKIE}=id`);
    expect(document.documentElement.lang).toBe("id");
    document.cookie = `${LOCALE_COOKIE}=; Path=/; Max-Age=0`;
    document.documentElement.lang = "en";
  });

  it("renders English copy outside a provider instead of crashing", () => {
    render(<LocaleProbe />);
    expect(screen.getByTestId("locale")).toHaveTextContent("en");
    expect(screen.getByTestId("copy")).toHaveTextContent("Sign in");
  });
});

function sourceFiles(dir: string): string[] {
  const output: string[] = [];
  for (const entry of readdirSync(dir)) {
    if (["node_modules", ".next", "e2e", "test-results", "playwright-report"].includes(entry)) continue;
    const path = join(dir, entry);
    const stat = statSync(path);
    if (stat.isDirectory()) output.push(...sourceFiles(path));
    else if (/\.(tsx|ts)$/.test(entry) && !/\.test\.tsx?$/.test(entry)) output.push(path);
  }
  return output;
}

const AUTO_TRANSLATED_PROPS = new Map<string, Set<string>>([
  ["Card", new Set(["title", "description"])],
  ["PageHeader", new Set(["eyebrow", "title", "description"])],
  ["SectionHeader", new Set(["title", "description"])],
  ["MetricCard", new Set(["label", "unit", "definition", "period", "value", "delta"])],
  ["Metric", new Set(["label", "unit", "definition", "period", "value", "delta"])],
  ["Field", new Set(["label", "hint", "error"])],
  ["Input", new Set(["placeholder", "aria-label"])],
  ["Textarea", new Set(["placeholder", "aria-label"])],
  ["Checkbox", new Set(["label", "description"])],
  ["SearchInput", new Set(["label", "placeholder"])],
  ["IconButton", new Set(["label"])],
  ["Progress", new Set(["label", "valueLabel"])],
  ["SegmentedProgress", new Set(["label"])],
  ["Segmented", new Set(["label"])],
  ["Alert", new Set(["title"])],
  ["EmptyState", new Set(["title", "description"])],
  ["LoadingState", new Set(["label"])],
  ["Loading", new Set(["label"])],
  ["ErrorState", new Set(["message", "context"])],
  ["ConfirmDialog", new Set(["title", "confirmLabel"])],
  ["KeyValue", new Set(["label"])],
  ["MinimalShell", new Set(["title", "exitLabel"])],
  ["Dropdown", new Set(["placeholder", "ariaLabel"])],
  ["ScrollableRegion", new Set(["label"])],
  ["BulletList", new Set(["label"])],
  ["Button", new Set(["disabledReason"])],
  ["ButtonLink", new Set(["disabledReason"])],
  ["DataTable", new Set(["caption", "emptyTitle", "emptyDescription"])],
  ["PendingScreen", new Set(["eyebrow", "title", "description", "meta"])],
  ["Shell", new Set(["title", "eyebrow", "description"])],
  ["Page", new Set(["eyebrow", "title", "description"])],
  ["TableCard", new Set(["title", "description", "caption", "emptyTitle", "emptyDescription"])],
  ["Checklist", new Set(["label"])],
]);

const AUTO_TRANSLATED_CHILD_COMPONENTS = new Set([
  "Button",
  "ButtonLink",
  "Badge",
  "Alert",
  "ConfirmDialog",
  "option",
]);

function readStringLiteral(node: ts.Node | undefined): string | null {
  if (!node) return null;
  if (ts.isStringLiteral(node) || ts.isNoSubstitutionTemplateLiteral(node)) {
    return node.text;
  }
  if (ts.isJsxExpression(node) && node.expression) {
    return readStringLiteral(node.expression);
  }
  return null;
}

function isNonTranslatableToken(text: string): boolean {
  const clean = text.trim();
  if (!clean) return true;
  if (/^[\d\s.,:%+\-–—/·()]+$/.test(clean)) return true;
  if (/^https?:\/\//.test(clean)) return true;
  if (/^[\w.+-]+@[\w.-]+\.\w+$/.test(clean)) return true;
  if (/^\/[a-z0-9\-_/{}[\].]*$/i.test(clean)) return true;
  if (/^[A-Z0-9_-]{2,}$/.test(clean)) return true;
  if (["DexSkill", "Dexotic", "Universal LMS", "Nusantara Institute", "Google"].includes(clean)) return true;
  return false;
}

describe("catalog coverage", () => {
  it("translates every t(\"…\") literal and auto-translated component prop in authored source", () => {
    const files = [
      ...sourceFiles(join(process.cwd(), "app")),
      ...sourceFiles(join(process.cwd(), "components")),
      ...sourceFiles(join(process.cwd(), "features")),
      ...sourceFiles(join(process.cwd(), "lib")),
    ];
    const missing: string[] = [];

    const checkKey = (key: string | null, origin: string) => {
      if (key === null || isNonTranslatableToken(key)) return;
      if (!(key in idCatalog) || !idCatalog[key]?.trim()) {
        missing.push(`${origin}: ${key}`);
      }
    };

    for (const file of files) {
      const rel = relative(process.cwd(), file);
      const source = readFileSync(file, "utf8");
      const sf = ts.createSourceFile(
        file,
        source,
        ts.ScriptTarget.Latest,
        true,
        file.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS,
      );

      const visit = (node: ts.Node) => {
        if (ts.isCallExpression(node)) {
          const callee = node.expression.getText(sf);
          if (callee === "t" || callee === "tFn") {
            checkKey(readStringLiteral(node.arguments[0]), rel);
          } else if (callee === "translate" && node.arguments.length >= 2) {
            checkKey(readStringLiteral(node.arguments[1]), rel);
          }
        }

        if (!rel.startsWith("lib/") && (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node))) {
          const tag = node.tagName.getText(sf);
          const allowedProps = AUTO_TRANSLATED_PROPS.get(tag);
          if (allowedProps) {
            for (const attr of node.attributes.properties) {
              if (ts.isJsxAttribute(attr) && allowedProps.has(attr.name.getText(sf))) {
                checkKey(readStringLiteral(attr.initializer), `${rel}#<${tag} ${attr.name.getText(sf)}>`);
              }
            }
          }
        }

        if (!rel.startsWith("lib/") && ts.isJsxElement(node)) {
          const tag = node.openingElement.tagName.getText(sf);
          if (AUTO_TRANSLATED_CHILD_COMPONENTS.has(tag)) {
            const meaningfulChildren = node.children.filter((child) =>
              ts.isJsxText(child) ? child.getText(sf).trim().length > 0 : true,
            );
            if (meaningfulChildren.length === 1) {
              const only = meaningfulChildren[0];
              if (only && ts.isJsxText(only)) {
                checkKey(only.getText(sf).replace(/\s+/g, " ").trim(), `${rel}#<${tag}>text`);
              } else if (only && ts.isJsxExpression(only)) {
                checkKey(readStringLiteral(only), `${rel}#<${tag}>{str}`);
              }
            }
          }
        }

        ts.forEachChild(node, visit);
      };
      visit(sf);
    }
    expect(missing, `Missing Indonesian translations:\n${missing.join("\n")}`).toEqual([]);
  });
});

describe("Indonesian UI rendering", () => {
  it("renders Indonesian copy in Chart (populated and empty) and Timeline", () => {
    render(
      <I18nProvider initialLocale="id">
        <Chart
          chart={{
            title: "Weekly learning activity",
            description: "All metrics are synthetic counts.",
            unit: "learners",
            kind: "bar",
            points: [{ label: "Mon", value: 12 }],
            summary: "Last 7 days",
            tableEquivalent: [{ label: "Mon", value: "12" }],
          }}
        />
        <Chart
          chart={{
            title: "Weekly learning activity",
            description: "All metrics are synthetic counts.",
            unit: "learners",
            kind: "line",
            points: [],
            tableEquivalent: [],
          }}
        />
        <Timeline
          events={[
            {
              id: "ev_1",
              actor: "Rani",
              action: "invited a learner",
              target: "sari@example.org",
              at: "2026-12-03T09:00:00+07:00",
              scope: "branch:JKT",
              reason: "Missing fields",
            },
          ]}
        />
      </I18nProvider>,
    );

    expect(screen.getByText("Lihat aktivitas belajar mingguan sebagai tabel")).toBeInTheDocument();
    expect(screen.getByText("Periode")).toBeInTheDocument();
    expect(screen.getByText("7 hari terakhir")).toBeInTheDocument();
    expect(
      screen.getByText("Tidak ada data pada periode ini. Grafik sengaja dibiarkan kosong, bukan garis estimasi."),
    ).toBeInTheDocument();
    expect(screen.getByText(/mengundang pembelajar/)).toBeInTheDocument();
    expect(screen.getByText(/Des/)).toBeInTheDocument();
    expect(screen.getByText(/Alasan:\s*Kolom belum lengkap/)).toBeInTheDocument();
    expect(screen.getByLabelText("Aktivitas")).toBeInTheDocument();
  });

  it("renders Indonesian copy in Dropdown, LoadingState, ErrorState, and PendingScreen", () => {
    render(
      <I18nProvider initialLocale="id">
        <Dropdown
          value="draft"
          ariaLabel="Status"
          options={[
            { value: "draft", label: "Draft" },
            { value: "published", label: "Published" },
          ]}
          onValueChange={() => {}}
        />
        <LoadingState label="Loading" />
        <ErrorState code="offline" message="No media server is connected." context="Tenant settings" />
        <PendingScreen
          screenId="EX-99"
          title="Pending overview"
          packageId="FE06"
          role="Administrator"
          fr="6.1"
        />
      </I18nProvider>,
    );

    expect(screen.getByRole("combobox", { name: "Status" })).toHaveTextContent("Draf");
    expect(screen.getByText("Memuat")).toBeInTheDocument();
    expect(screen.getByText("Anda sedang offline")).toBeInTheDocument();
    expect(screen.getByText("Tidak ada server media yang terhubung.")).toBeInTheDocument();
    expect(screen.getByText("Pengaturan tenant")).toBeInTheDocument();
    expect(screen.getByText("Implementasi tertunda")).toBeInTheDocument();
    expect(screen.getByText("Kembali ke ruang kerja")).toBeInTheDocument();
    expect(screen.getByText("Buka status sistem")).toBeInTheDocument();
  });
});
