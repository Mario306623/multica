import { redirect } from "next/navigation";

/**
 * The marketing homepage is retired: the root path is the app entry point and
 * serves the login page. `/login` already resolves a visitor who arrives
 * authenticated against their workspace list (including pending invitations),
 * so no separate redirect is needed here.
 */
export default function RootPage() {
  redirect("/login");
}
