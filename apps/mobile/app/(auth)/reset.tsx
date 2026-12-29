import { CodeRequestForm } from "@/components/auth/code-request-form";

export default function Reset() {
  return <CodeRequestForm flow="password_reset" />;
}
