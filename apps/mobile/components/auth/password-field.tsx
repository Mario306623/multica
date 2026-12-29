import { useState } from "react";
import { View } from "react-native";
import { IconButton } from "@/components/ui/icon-button";
import { TextField, type TextFieldProps } from "@/components/ui/text-field";
import { useT } from "@/lib/i18n";
import { cn } from "@/lib/utils";

/**
 * Password input with a reveal toggle. The toggle overlays the field's
 * trailing edge instead of sitting beside it, so revealing the password never
 * changes the row height or the alignment of the fields above it.
 */
export function PasswordField({ className, ...rest }: TextFieldProps) {
  const [visible, setVisible] = useState(false);
  const { t } = useT("auth");

  return (
    <View className="w-full justify-center">
      <TextField
        {...rest}
        secureTextEntry={!visible}
        className={cn("pr-11", className)}
      />
      <IconButton
        name={visible ? "eye-off-outline" : "eye-outline"}
        iconSize={18}
        accessibilityLabel={
          visible ? t("common.hide_password") : t("common.show_password")
        }
        onPress={() => setVisible((v) => !v)}
        className="absolute right-1 h-8 w-8"
      />
    </View>
  );
}
