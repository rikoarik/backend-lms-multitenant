"use client";

import Link from "next/link";
import { useParams, usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { SidebarSimple } from "@phosphor-icons/react/dist/ssr";
import { useApp } from "@/lib/api/context";
import { isPortError, PortError } from "@/lib/api/errors";
import { MODE_LABEL, accountGroups, crumbs, platformGroups, tenantNavigation, type NavGroup } from "@/lib/navigation";
import type { MembershipVM, WorkspaceMode } from "@/lib/api/types";
import { Avatar, Badge, Segmented } from "@/components/ui/controls";
import { Dropdown } from "@/components/ui/dropdown";
import { ErrorState, LoadingState } from "@/components/ui/states";
import { Icon } from "@/components/ui/icons";
import { LanguageSwitcher } from "@/components/ui/LanguageSwitcher";
import { CommandPalette } from "./CommandPalette";
import { useT } from "@/lib/i18n/provider";
import { cx } from "@/lib/ui/cx";
import styles from "./shell.module.css";

type ShellVariant = "tenant" | "platform" | "account";

const SIDEBAR_STORAGE_KEY = "lms.sidebar.state";

function NavList({
  groups,
  pathname,
  onNavigate,
  collapsed,
}: {
  groups: NavGroup[];
  pathname: string;
  onNavigate: () => void;
  collapsed: boolean;
}) {
  const t = useT();
  const allHrefs = groups.flatMap((group) => group.items.map((item) => item.href));
  const isActive = (href: string) =>
    pathname === href ||
    (pathname.startsWith(`${href}/`) &&
      !allHrefs.some(
        (other) =>
          other !== href &&
          other.startsWith(`${href}/`) &&
          (pathname === other || pathname.startsWith(`${other}/`)),
      ));
  return (
    <>
      {groups.map((group) => (
        <div key={group.label} className={styles.navGroup}>
          <p className={styles.navLabel}>{t(group.label)}</p>
          <ul className={styles.navList}>
            {group.items.map((item) => {
              const active = isActive(item.href);
              return (
                <li key={item.href + item.label}>
                  <Link
                    href={item.href}
                    className={cx(styles.navItem, active && styles.navItemActive)}
                    aria-current={active ? "page" : undefined}
                    title={collapsed ? t(item.label) : undefined}
                    onClick={onNavigate}
                  >
                    <Icon name={item.icon} size={16} className={styles.navIcon} />
                    <span className={styles.navText}>{t(item.label)}</span>
                  </Link>
                </li>
              );
            })}
          </ul>
        </div>
      ))}
    </>
  );
}

const LIFECYCLE_LABEL: Record<MembershipVM["lifecycle"], string> = {
  provisioning: "Provisioning",
  trial: "Trial",
  active: "Active",
  past_due: "Past due",
  restricted: "Restricted",
  suspended: "Suspended",
  archived: "Archived",
};

function TenantSwitcher() {
  const t = useT();
  const { session, activeMembership, switchTenant, busy } = useApp();
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);
  if (!session || !activeMembership) return null;
  return (
    <details className={styles.tenantSwitcher}>
      <summary
        className={styles.tenantSummary}
        aria-label={t("Switch workspace: {name}", { name: activeMembership.tenantName })}
      >
        <span className={styles.brandLogo} style={{ background: activeMembership.brand.accent ?? undefined, color: activeMembership.brand.foreground }}>
          {activeMembership.brand.logoInitials}
        </span>
        <span className={styles.tenantText}>
          <span className={styles.tenantName}>{activeMembership.tenantName}</span>
          <span className={styles.brandSub}>
            {t(activeMembership.planName)} · {t(LIFECYCLE_LABEL[activeMembership.lifecycle])}
          </span>
        </span>
        <Icon name="chevron-down" size={16} />
      </summary>
      <div className={styles.tenantMenu}>
        <p className={styles.menuLabel}>{t("Your workspaces")}</p>
        {session.memberships.map((membership) => (
          <button
            key={membership.tenantId}
            type="button"
            className={cx(styles.tenantOption, membership.tenantId === activeMembership.tenantId && styles.tenantOptionActive)}
            onClick={async () => {
              setError(null);
              try {
                await switchTenant(membership.tenantId);
                const route = membership.modes.includes("manage")
                  ? "overview"
                  : membership.modes.includes("teach")
                    ? "teach"
                    : "learn";
                router.push(`/t/${membership.slug}/${route}`);
              } catch {
                setError(t("That workspace could not be opened. Your current scope is unchanged."));
              }
            }}
            disabled={busy}
            aria-current={membership.tenantId === activeMembership.tenantId ? "true" : undefined}
          >
            <span className={styles.brandLogo} style={{ background: membership.brand.accent ?? undefined, color: membership.brand.foreground }}>
              {membership.brand.logoInitials}
            </span>
            <span className={styles.tenantText}>
              <span className={styles.tenantName}>{membership.tenantName}</span>
              <span className={styles.brandSub}>
                {membership.roles.map((role) => t(role)).join(", ")} · {membership.branches.length}{" "}
                {membership.branches.length === 1 ? t("branch") : t("branches")}
              </span>
            </span>
          </button>
        ))}
        {error ? <p className={styles.menuError}>{error}</p> : null}
        <Link href="/account/workspaces" className={styles.menuLink}>
          {t("Manage workspaces & invitations")}
        </Link>
      </div>
    </details>
  );
}

function BranchAndMode({ onNavigate }: { onNavigate: () => void }) {
  const t = useT();
  const { activeMembership, session, switchBranch, switchMode, busy } = useApp();
  const router = useRouter();
  const pathname = usePathname();
  if (!activeMembership || !session) return null;
  const handleModeChange = async (mode: WorkspaceMode) => {
    await switchMode(mode);
    const target =
      mode === "manage"
        ? `/t/${activeMembership.slug}/overview`
        : mode === "teach"
          ? `/t/${activeMembership.slug}/teach`
          : `/t/${activeMembership.slug}/learn`;
    onNavigate();
    if (pathname !== target) {
      router.push(target);
    }
  };
  return (
    <div className={styles.scopeControls}>
      {activeMembership.branches.length > 1 ? (
        <div className={styles.branchRow}>
          <Dropdown<string>
            id="branch-switch"
            size="sm"
            ariaLabel={t("Branch")}
            value={session.activeBranchId}
            disabled={busy}
            onValueChange={(next) => void switchBranch(next === "all" ? "all" : next)}
            options={[
              { value: "all", label: t("All branches") },
              ...activeMembership.branches.map((branch) => ({
                value: branch.id,
                label: branch.name,
              })),
            ]}
          />
        </div>
      ) : null}
      {activeMembership.modes.length > 1 ? (
        <div className={styles.modeRow}>
          <Segmented<WorkspaceMode>
            label={t("Workspace mode")}
            value={session.mode}
            onChange={(mode) => void handleModeChange(mode)}
            disabled={busy}
            options={activeMembership.modes.map((mode) => ({ value: mode, label: t(MODE_LABEL[mode]) }))}
          />
        </div>
      ) : null}
    </div>
  );
}

function Topbar({
  onMenu,
  onOpenSearch,
  variant,
  menuButtonRef,
  searchButtonRef,
  menuOpen,
}: {
  onMenu: () => void;
  onOpenSearch: () => void;
  variant: ShellVariant;
  menuButtonRef: RefObject<HTMLButtonElement | null>;
  searchButtonRef: RefObject<HTMLButtonElement | null>;
  menuOpen: boolean;
}) {
  const t = useT();
  const { activeMembership, session } = useApp();
  const pathname = usePathname();
  const trail = crumbs(pathname, activeMembership?.slug).filter(
    (crumb, index) =>
      !(index === 0 && (crumb.label === "Account" || crumb.label === "Platform")),
  );
  return (
    <header className={styles.topbar}>
      <button
        type="button"
        ref={menuButtonRef}
        className={styles.menuButton}
        aria-label={t("Open navigation")}
        aria-controls="app-sidebar"
        aria-expanded={menuOpen}
        onClick={onMenu}
      >
        <Icon name="menu" size={20} />
      </button>
      <nav className={styles.crumbs} aria-label={t("Breadcrumb")}>
        {variant === "tenant" && activeMembership ? (
          <Link href={`/t/${activeMembership.slug}/overview`} className={cx(styles.crumb, styles.crumbRoot)}>
            {activeMembership.tenantName}
          </Link>
        ) : (
          <span className={cx(styles.crumb, styles.crumbRoot)}>{t(variant === "platform" ? "Platform" : "Account")}</span>
        )}
        {trail.map((crumb, index) => (
          <span key={crumb.label} className={styles.crumbWrap}>
            <span className={cx(styles.crumbSep, index === 0 && styles.crumbRootSep)} aria-hidden="true">
              /
            </span>
            <span className={styles.crumb} aria-current="page">
              {t(crumb.label)}
            </span>
          </span>
        ))}
      </nav>
      <div className={styles.topActions}>
        <button
          type="button"
          ref={searchButtonRef}
          className={styles.searchTrigger}
          aria-label={t("Search menus, settings, and actions")}
          aria-keyshortcuts="Meta+K Control+K"
          onClick={onOpenSearch}
        >
          <Icon name="search" size={16} />
          <span className={styles.searchTriggerText}>{t("Search…")}</span>
          <kbd className={styles.searchTriggerKbd}>⌘K</kbd>
        </button>
        <LanguageSwitcher />
        {variant === "tenant" && activeMembership ? (
          <Link
            href={`/t/${activeMembership.slug}/learn/notifications`}
            className={styles.bell}
            aria-label={t("Notifications ({count} unread)", { count: activeMembership.unreadNotifications })}
          >
            <Icon name="bell" size={20} />
            {activeMembership.unreadNotifications > 0 ? (
              <span className={styles.bellCount}>{activeMembership.unreadNotifications}</span>
            ) : null}
          </Link>
        ) : null}
        <Link href="/account/profile" className={styles.profileLink} aria-label={t("Account and preferences")}>
          <Avatar initials={session?.user.initials ?? "DS"} size="sm" />
          <span className={styles.profileName}>{session?.user.name ?? t("Account")}</span>
          <Icon name="chevron-down" size={16} className={styles.profileChevron} />
        </Link>
      </div>
    </header>
  );
}

export function AppShell({ variant, children }: { variant: ShellVariant; children: ReactNode }) {
  const t = useT();
  const { session, sessionStatus, sessionError, activeMembership, refreshSession, switchTenant, switchMode } = useApp();
  const pathname = usePathname();
  const params = useParams<{ slug?: string }>();
  const slugParam = typeof params.slug === "string" ? params.slug : undefined;
  const [menuOpen, setMenuOpen] = useState(false);
  const [searchOpen, setSearchOpen] = useState(false);
  const [collapsed, setCollapsed] = useState(false);
  const [switchError, setSwitchError] = useState<{ slug: string; error: PortError } | null>(null);
  const [switchAttempt, setSwitchAttempt] = useState(0);
  const menuButtonRef = useRef<HTMLButtonElement>(null);
  const searchButtonRef = useRef<HTMLButtonElement>(null);
  const sidebarRef = useRef<HTMLElement>(null);
  const wasOpen = useRef(false);

  const slugTenantId = session?.memberships.find((membership) => membership.slug === slugParam)?.tenantId;

  useEffect(() => {
    try {
      // One-time hydration of a persisted UI preference; localStorage is not available during SSR.
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setCollapsed(window.localStorage.getItem(SIDEBAR_STORAGE_KEY) === "collapsed");
    } catch {
      setCollapsed(false);
    }
  }, []);

  const toggleCollapsed = () => {
    setCollapsed((previous) => {
      const next = !previous;
      try {
        window.localStorage.setItem(SIDEBAR_STORAGE_KEY, next ? "collapsed" : "expanded");
      } catch {
        /* Storage can be unavailable; the rail still works for this session. */
      }
      return next;
    });
  };

  useEffect(() => {
    if (variant !== "tenant" || !slugParam || sessionStatus !== "ready") return;
    if (!slugTenantId) return;
    if (activeMembership?.slug === slugParam) return;
    let cancelled = false;
    void switchTenant(slugTenantId).catch((error: unknown) => {
      if (!cancelled) {
        setSwitchError({ slug: slugParam, error: isPortError(error) ? error : new PortError("error", "The workspace could not be switched.") });
      }
    });
    return () => { cancelled = true; };
  }, [
    variant,
    slugParam,
    sessionStatus,
    slugTenantId,
    activeMembership?.slug,
    switchTenant,
    switchAttempt,
  ]);

  useEffect(() => {
    if (variant !== "tenant" || !activeMembership || !session || sessionStatus !== "ready") return;
    if (activeMembership.slug !== slugParam) return;
    const base = `/t/${activeMembership.slug}`;
    let expected: WorkspaceMode | null = null;
    if (pathname === `${base}/learn` || pathname.startsWith(`${base}/learn/`)) {
      expected = "learn";
    } else if (pathname === `${base}/teach` || pathname.startsWith(`${base}/teach/`)) {
      expected = "teach";
    } else if (
      pathname === `${base}/overview` ||
      pathname.startsWith(`${base}/organization/`) ||
      pathname.startsWith(`${base}/settings/`) ||
      pathname.startsWith(`${base}/billing`) ||
      pathname === `${base}/modules` ||
      pathname.startsWith(`${base}/integrations`) ||
      pathname.startsWith(`${base}/automation`)
    ) {
      expected = "manage";
    }
    if (expected && expected !== session.mode && activeMembership.modes.includes(expected)) {
      void switchMode(expected).catch(() => undefined);
    }
  }, [variant, activeMembership, session, sessionStatus, slugParam, pathname, switchMode]);

  useEffect(() => {
    const banner = document.querySelector<HTMLElement>('[data-demo-banner="true"]');
    const skip = document.querySelector<HTMLElement>(".skip-link");
    if (menuOpen) {
      wasOpen.current = true;
      banner?.setAttribute("inert", "");
      skip?.setAttribute("inert", "");
      const first = sidebarRef.current?.querySelector<HTMLElement>("nav a, nav button, nav select");
      first?.focus();
    } else if (wasOpen.current) {
      wasOpen.current = false;
      banner?.removeAttribute("inert");
      skip?.removeAttribute("inert");
      menuButtonRef.current?.focus();
    }
    return () => {
      if (!menuOpen) {
        banner?.removeAttribute("inert");
        skip?.removeAttribute("inert");
      }
    };
  }, [menuOpen]);

  useEffect(() => {
    if (!menuOpen) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") setMenuOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [menuOpen]);

  useEffect(() => {
    if (sessionStatus !== "ready" || !session) return;
    const onKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        setMenuOpen(false);
        setSearchOpen((previous) => !previous);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [sessionStatus, session]);

  if (sessionStatus === "loading") {
    return (
      <main id="main-content" className={styles.boot}>
        <div style={{ width: "100%", maxWidth: "var(--size-prose-max)" }}>
          <LoadingState label={t("Loading your workspace")} rows={5} />
        </div>
      </main>
    );
  }

  if (!session && sessionStatus === "ready") {
    return (
      <main id="main-content" className={styles.boot}>
        <div className={styles.stateCard}>
          <h1 className={styles.stateTitle}>{t("Sign in to continue")}</h1>
          <Link href="/auth/sign-in" className={styles.stateLink}>
            {t("Sign in")}
          </Link>
        </div>
      </main>
    );
  }

  if (sessionStatus === "error" || !session) {
    return (
      <main id="main-content" className={styles.boot}>
        <ErrorState
          code={sessionError?.code ?? "error"}
          message={sessionError?.message}
          onRetry={() => void refreshSession().catch(() => undefined)}
        />
      </main>
    );
  }

  if (variant === "tenant" && ((slugParam && !slugTenantId) || (!slugParam && !activeMembership))) {
    return (
      <main id="main-content" className={styles.boot}>
        <div className={styles.stateCard}>
          <h1 className={styles.stateTitle}>{t("No workspace access")}</h1>
          <p className={styles.stateText}>
            {t("Your account has no active membership for this workspace. For privacy, no workspace details are shown.")}
          </p>
          <Link href="/account/workspaces" className={styles.stateLink}>
            {t("Switch workspace")}
          </Link>
        </div>
      </main>
    );
  }

  if (variant === "tenant" && slugParam && activeMembership?.slug !== slugParam) {
    return (
      <main id="main-content" className={styles.boot}>
        {switchError?.slug === slugParam ? (
          <ErrorState code={switchError.error.code} message={switchError.error.message} headingLevel="h1" onRetry={() => {
            setSwitchError(null);
            setSwitchAttempt((attempt) => attempt + 1);
          }} />
        ) : (
          <div style={{ width: "100%", maxWidth: "var(--size-prose-max)" }}>
            <LoadingState label={t("Switching workspace context")} rows={3} />
          </div>
        )}
      </main>
    );
  }

  if (variant === "platform" && !session.user.platformAccess) {
    return (
      <main id="main-content" className={styles.boot}>
        <div className={styles.stateCard}>
          <h1 className={styles.stateTitle}>{t("Platform access is restricted")}</h1>
          <p className={styles.stateText}>{t("Your account is not granted platform administration.")}</p>
          <Link href="/account/workspaces" className={styles.stateLink}>
            {t("Return to your workspaces")}
          </Link>
        </div>
      </main>
    );
  }

  const slug = activeMembership?.slug ?? "";
  const groups =
    variant === "platform"
      ? platformGroups
      : variant === "account"
        ? accountGroups
        : tenantNavigation(activeMembership as NonNullable<typeof activeMembership>, slug, session.mode);

  const brandName =
    variant === "platform" ? t("DexSkill Platform") : variant === "account" ? t("DexSkill Account") : (activeMembership?.tenantName ?? t("Workspace"));
  const brandSub =
    variant === "platform" ? t("Control plane") : variant === "account" ? session.user.email : t(activeMembership?.planName ?? "");

  return (
    <div className={styles.shell}>
      <div className={styles.body}>
        {menuOpen ? (
          <button
            type="button"
            className={styles.backdrop}
            aria-label={t("Dismiss navigation overlay")}
            tabIndex={-1}
            onClick={() => setMenuOpen(false)}
          />
        ) : null}
        <aside
          id="app-sidebar"
          ref={sidebarRef}
          className={cx(styles.sidebar, menuOpen && styles.sidebarOpen, collapsed && styles.sidebarCollapsed)}
          aria-label={t("Primary")}
        >
          {variant === "tenant" ? (
            <>
              <div className={styles.tenantHeaderRow}>
                <TenantSwitcher />
                <button
                  type="button"
                  className={styles.collapseButton}
                  aria-label={collapsed ? t("Expand sidebar") : t("Collapse sidebar")}
                  aria-pressed={collapsed}
                  onClick={toggleCollapsed}
                >
                  {collapsed ? (
                    <SidebarSimple size={16} weight="bold" aria-hidden="true" />
                  ) : (
                    <SidebarSimple size={16} weight="fill" aria-hidden="true" />
                  )}
                </button>
                <button
                  type="button"
                  className={styles.drawerCloseButton}
                  aria-label={t("Close navigation")}
                  onClick={() => setMenuOpen(false)}
                >
                  <Icon name="close" size={16} />
                </button>
              </div>
              <BranchAndMode onNavigate={() => setMenuOpen(false)} />
            </>
          ) : (
            <div className={styles.brand}>
              <span className={styles.brandLogo}>DS</span>
              <span className={styles.brandText}>
                <span className={styles.brandName}>{brandName}</span>
                <span className={styles.brandSub}>{brandSub}</span>
              </span>
              <button
                type="button"
                className={styles.collapseButton}
                aria-label={collapsed ? t("Expand sidebar") : t("Collapse sidebar")}
                aria-pressed={collapsed}
                onClick={toggleCollapsed}
              >
                {collapsed ? (
                  <SidebarSimple size={16} weight="bold" aria-hidden="true" />
                ) : (
                  <SidebarSimple size={16} weight="fill" aria-hidden="true" />
                )}
              </button>
              <button
                type="button"
                className={styles.drawerCloseButton}
                aria-label={t("Close navigation")}
                onClick={() => setMenuOpen(false)}
              >
                <Icon name="close" size={16} />
              </button>
            </div>
          )}
          <div className={styles.sidebarScroll}>
            <nav aria-label={t(variant === "platform" ? "Platform" : "Workspace")}>
              <NavList groups={groups} pathname={pathname} onNavigate={() => setMenuOpen(false)} collapsed={collapsed} />
            </nav>
          </div>
          <div className={styles.sidebarFooter}>
            <Link
              href={variant === "platform" ? "/platform/support" : "/account/profile"}
              className={styles.footerLink}
              aria-label={t("Help and account")}
              title={collapsed ? t("Help and account") : undefined}
              onClick={() => setMenuOpen(false)}
            >
              <Icon name="help" size={16} /> <span className={styles.footerText}>{t("Help & account")}</span>
            </Link>
          </div>
        </aside>
        <div className={styles.content} inert={menuOpen ? true : undefined}>
          <Topbar
            onMenu={() => setMenuOpen(true)}
            onOpenSearch={() => {
              setMenuOpen(false);
              setSearchOpen(true);
            }}
            variant={variant}
            menuButtonRef={menuButtonRef}
            searchButtonRef={searchButtonRef}
            menuOpen={menuOpen}
          />
          <main id="main-content" className={styles.main} tabIndex={-1}>
            {variant === "tenant" && activeMembership?.lifecycle === "past_due" ? (
              <div className={styles.lifecycleBanner} role="status">
                <Badge tone="warning" icon="warning">
                  {t("Past due")}
                </Badge>
                <span>{t("Some publishing and enrollment actions are restricted. Existing learning records remain available.")}</span>
                <Link href={`/t/${slug}/billing`} className={styles.inlineLink}>
                  {t("Review billing")}
                </Link>
              </div>
            ) : null}
            <div key={pathname} className={styles.mainView}>
              {children}
            </div>
          </main>
        </div>
      </div>
      <CommandPalette
        open={searchOpen}
        onClose={() => setSearchOpen(false)}
        variant={variant}
        collapsed={collapsed}
        onToggleCollapsed={toggleCollapsed}
        returnFocusRef={searchButtonRef}
      />
    </div>
  );
}
