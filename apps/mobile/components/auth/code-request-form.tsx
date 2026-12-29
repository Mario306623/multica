import { useState } from "react";
import { KeyboardAvoidingView, Platform, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { router } from "expo-router";
import * as Haptics from "expo-haptics";
import { Text } from "@/components/ui/text";
import { TextField } from "@/components/ui/text-field";
import { Button } from "@/components/ui/button";
import { MulticaLogo } from "@/components/brand/multica-logo";
import { useAuthStore } from "@/data/auth-store";
import { i18n, useT } from "@/lib/i18n";
import { mapAuthError } from "@/lib/auth-error";

/** The two flows that begin by emailing a code. */
export type CodeFlow = "signup" | "password_reset";

/**
 * Email step shared by registration and password reset. The two differ only in
 * copy and in which endpoint issues the code, so the screens stay thin and the
 * flow that redeems it (`/verify`) reads `flow` back off the route params.
 */
export function CodeRequestForm({ flow }: { flow: CodeFlow }) {
  const { t } = useT("auth");
  const sendSignupCode = useAuthStore((s) => s.sendSignupCode);
  const sendPasswordResetCode = useAuthStore((s) => s.sendPasswordResetCode);
  const [email, setEmail] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const isSignup = flow === "signup";

  const onSubmit = async () => {
    const trimmed = email.trim();
    if (!trimmed || submitting) return;
    void Haptics.selectionAsync();
    setSubmitting(true);
    setError(null);
    try {
      await (isSignup
        ? sendSignupCode(trimmed)
        : sendPasswordResetCode(trimmed));
      router.push({ pathname: "/verify", params: { email: trimmed, flow } });
    } catch (err) {
      void Haptics.notificationAsync(Haptics.NotificationFeedbackType.Error);
      setError(
        mapAuthError(err, t("verify.send_failed"), (key) =>
          i18n.t(`auth:${key}`),
        ),
      );
    } finally {
      setSubmitting(false);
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
                {isSignup ? t("signup.title") : t("reset.title")}
              </Text>
              <Text className="text-sm text-muted-foreground text-center">
                {isSignup ? t("signup.subtitle") : t("reset.subtitle")}
              </Text>
            </View>
          </View>

          <View className="gap-3">
            <TextField
              autoCapitalize="none"
              autoComplete="email"
              autoFocus
              keyboardType="email-address"
              placeholder={t("login.email_placeholder")}
              value={email}
              onChangeText={setEmail}
              onSubmitEditing={onSubmit}
              returnKeyType="send"
              editable={!submitting}
              invalid={!!error}
            />
            {error ? (
              <Text className="text-sm text-destructive">{error}</Text>
            ) : null}
          </View>

          <View className="gap-3">
            <Button
              size="lg"
              disabled={submitting || !email.trim()}
              onPress={onSubmit}
            >
              <Text>
                {submitting
                  ? t("common.sending")
                  : isSignup
                    ? t("signup.continue")
                    : t("reset.continue")}
              </Text>
            </Button>

            <Button
              variant="ghost"
              disabled={submitting}
              onPress={() => router.back()}
            >
              <Text>{t("common.back")}</Text>
            </Button>
          </View>
        </View>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}
