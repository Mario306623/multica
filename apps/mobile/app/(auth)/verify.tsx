import { useEffect, useRef, useState } from "react";
import { KeyboardAvoidingView, Platform, Pressable, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { router, useLocalSearchParams } from "expo-router";
import * as Haptics from "expo-haptics";
import { Text } from "@/components/ui/text";
import { OtpInput, type OtpInputRef } from "@/components/ui/otp-input";
import { Button } from "@/components/ui/button";
import { PasswordField } from "@/components/auth/password-field";
import type { CodeFlow } from "@/components/auth/code-request-form";
import { MulticaLogo } from "@/components/brand/multica-logo";
import { useAuthStore } from "@/data/auth-store";
import { i18n, useT } from "@/lib/i18n";
import { mapAuthError } from "@/lib/auth-error";

const CODE_LENGTH = 6;
const RESEND_COOLDOWN_SECONDS = 60;
// Mirrors auth.MinPasswordLength on the server.
const MIN_PASSWORD_LENGTH = 8;

export default function Verify() {
  const sendSignupCode = useAuthStore((s) => s.sendSignupCode);
  const sendPasswordResetCode = useAuthStore((s) => s.sendPasswordResetCode);
  const signup = useAuthStore((s) => s.signup);
  const resetPassword = useAuthStore((s) => s.resetPassword);
  const { email = "", flow: flowParam } = useLocalSearchParams<{
    email?: string;
    flow?: string;
  }>();
  // An unknown flow falls back to signup, whose code endpoint is the only one
  // that can still redeem an email this screen was opened with.
  const flow: CodeFlow = flowParam === "password_reset" ? "password_reset" : "signup";
  const isSignup = flow === "signup";
  const [code, setCode] = useState("");
  const [password, setPassword] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [cooldown, setCooldown] = useState(RESEND_COOLDOWN_SECONDS);
  const [resending, setResending] = useState(false);
  const otpRef = useRef<OtpInputRef>(null);
  const { t } = useT("auth");

  useEffect(() => {
    if (cooldown <= 0) return;
    const timer = setInterval(() => {
      setCooldown((c) => (c <= 1 ? 0 : c - 1));
    }, 1000);
    return () => clearInterval(timer);
  }, [cooldown]);

  const submit = async () => {
    if (submitting || !email || code.length < CODE_LENGTH) return;
    // The server counts runes, so an accented or emoji password must not be
    // judged by UTF-16 code units here.
    if (Array.from(password).length < MIN_PASSWORD_LENGTH) {
      setError(t("common.password_too_short", { min: MIN_PASSWORD_LENGTH }));
      return;
    }
    void Haptics.selectionAsync();
    setSubmitting(true);
    setError(null);
    try {
      if (isSignup) await signup({ email, code, password });
      else await resetPassword({ email, code, password });
      void Haptics.notificationAsync(Haptics.NotificationFeedbackType.Success);
      router.replace("/");
    } catch (err) {
      void Haptics.notificationAsync(Haptics.NotificationFeedbackType.Error);
      setError(
        mapAuthError(err, t("verify.submit_failed"), (key) =>
          i18n.t(`auth:${key}`),
        ),
      );
      otpRef.current?.clear();
      setCode("");
    } finally {
      setSubmitting(false);
    }
  };

  const onResend = async () => {
    if (cooldown > 0 || resending || !email) return;
    void Haptics.selectionAsync();
    setResending(true);
    setError(null);
    try {
      await (isSignup ? sendSignupCode(email) : sendPasswordResetCode(email));
      setCooldown(RESEND_COOLDOWN_SECONDS);
      otpRef.current?.clear();
      setCode("");
    } catch (err) {
      void Haptics.notificationAsync(Haptics.NotificationFeedbackType.Error);
      setError(
        mapAuthError(err, t("verify.resend_failed"), (key) =>
          i18n.t(`auth:${key}`),
        ),
      );
    } finally {
      setResending(false);
    }
  };

  return (
    <SafeAreaView className="flex-1 bg-background">
      <KeyboardAvoidingView
        className="flex-1"
        behavior={Platform.OS === "ios" ? "padding" : undefined}
      >
        <View className="flex-1 justify-center px-6 gap-6">
          <View className="items-center gap-3">
            <MulticaLogo size={30} />
            <View className="gap-1 items-center">
              <Text className="text-2xl font-semibold text-foreground">
                {isSignup ? t("signup.verify_title") : t("reset.verify_title")}
              </Text>
              <Text className="text-sm text-muted-foreground text-center">
                {t("verify.sent_to", { email })}
              </Text>
            </View>
          </View>

          <View className="gap-3 items-center">
            <OtpInput
              ref={otpRef}
              numberOfDigits={CODE_LENGTH}
              value={code}
              onChange={setCode}
              autoFocus
              editable={!submitting}
            />
            <PasswordField
              autoCapitalize="none"
              autoComplete="new-password"
              placeholder={t("verify.new_password_placeholder")}
              value={password}
              onChangeText={setPassword}
              onSubmitEditing={submit}
              returnKeyType="go"
              editable={!submitting}
              className="w-full"
              invalid={!!error}
            />
            {error ? (
              <Text className="text-sm text-destructive">{error}</Text>
            ) : null}
          </View>

          <View className="gap-3">
            <Button
              size="lg"
              disabled={submitting || code.length < CODE_LENGTH || !password}
              onPress={submit}
            >
              <Text>
                {submitting
                  ? isSignup
                    ? t("signup.submitting")
                    : t("reset.submitting")
                  : isSignup
                    ? t("signup.submit")
                    : t("reset.submit")}
              </Text>
            </Button>

            <Pressable
              onPress={onResend}
              disabled={cooldown > 0 || resending}
              className="py-2 items-center"
            >
              <Text
                className={
                  cooldown > 0 || resending
                    ? "text-sm text-muted-foreground"
                    : "text-sm text-primary"
                }
              >
                {resending
                  ? t("common.sending")
                  : cooldown > 0
                    ? t("verify.resend_in", { seconds: cooldown })
                    : t("verify.resend")}
              </Text>
            </Pressable>

            <Button
              variant="ghost"
              disabled={submitting}
              onPress={() => router.back()}
            >
              <Text>{t("verify.different_email")}</Text>
            </Button>
          </View>
        </View>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}
