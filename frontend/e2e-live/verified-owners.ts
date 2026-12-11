export const verifiedOwner = {
  email: process.env.PW_VERIFIED_OWNER_EMAIL,
  password: process.env.PW_VERIFIED_OWNER_PASSWORD,
};

export const secondVerifiedOwner = {
  email: process.env.PW_SECOND_VERIFIED_OWNER_EMAIL,
  password: process.env.PW_SECOND_VERIFIED_OWNER_PASSWORD,
};

type Credentials = { email?: string; password?: string };

export function hasCredentials(account: Credentials) {
  return Boolean(account.email && account.password);
}

export function requireCredentials(account: Credentials) {
  if (!account.email || !account.password) throw new Error("A verified test account is required.");
  return { email: account.email, password: account.password };
}

export function requireLocalTestURL(value: string) {
  const url = new URL(value);
  if (url.protocol !== "http:" || !["127.0.0.1", "localhost", "[::1]"].includes(url.hostname)) {
    throw new Error("This test writes fixtures and requires a disposable local stack.");
  }
  return url.href.replace(/\/$/, "");
}

export const verifiedOwnerPrerequisite = "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD for a verified owner on the disposable local stack.";
export const secondVerifiedOwnerPrerequisite = "Set PW_SECOND_VERIFIED_OWNER_EMAIL and PW_SECOND_VERIFIED_OWNER_PASSWORD for a distinct verified account on the disposable local stack.";
