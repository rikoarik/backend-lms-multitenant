import { AuthScreen } from "@/features/auth/AuthScreen";
import { workspaceReturnPath } from "@/lib/auth-entry";

export default async function SignInPage({ searchParams }: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const { intent, returnTo } = await searchParams;
  return <AuthScreen returnToSetup={intent === "setup"} returnTo={workspaceReturnPath(returnTo)} />;
}
