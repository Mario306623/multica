import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { configStore } from "@multica/core/config";
import {
  CLI_INSTALL_COMMANDS,
  CliInstallCommand,
  cliInstallCommands,
} from "./cli-install-command";

const LABELS = {
  group: "Choose your platform",
  macosLinux: "macOS / Linux",
  windows: "Windows",
};

function renderSwitch() {
  return render(
    <CliInstallCommand labels={LABELS}>
      {(command) => <code>{command}</code>}
    </CliInstallCommand>,
  );
}

describe("CliInstallCommand", () => {
  beforeEach(() => {
    configStore.setState({ daemonAppUrl: "" });
  });
  afterEach(() => {
    configStore.setState({ daemonAppUrl: "" });
  });

  it("defaults to the macOS / Linux installer", () => {
    renderSwitch();

    expect(
      screen.getByRole("tablist", { name: LABELS.group }),
    ).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "macOS / Linux" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(
      screen.getByText(CLI_INSTALL_COMMANDS.macosLinux),
    ).toBeInTheDocument();
    expect(screen.queryByText(CLI_INSTALL_COMMANDS.windows)).toBeNull();
  });

  it("hands the Windows command to the row when that tab is picked", async () => {
    const user = userEvent.setup();
    renderSwitch();

    await user.click(screen.getByRole("tab", { name: "Windows" }));

    expect(screen.getByRole("tab", { name: "Windows" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.getByText(CLI_INSTALL_COMMANDS.windows)).toBeInTheDocument();
    expect(screen.queryByText(CLI_INSTALL_COMMANDS.macosLinux)).toBeNull();
  });

  // A real tablist: arrow keys move between platforms without a click.
  it("switches platform with the arrow keys", async () => {
    const user = userEvent.setup();
    renderSwitch();

    await user.click(screen.getByRole("tab", { name: "macOS / Linux" }));
    await user.keyboard("{ArrowRight}");

    expect(screen.getByText(CLI_INSTALL_COMMANDS.windows)).toBeInTheDocument();
  });

  // Self-hosted instances serve the installer themselves, so machines on a
  // network without github.com reachability can still connect.
  it("points at the instance when a self-host app URL is configured", async () => {
    configStore.setState({ daemonAppUrl: "http://192.168.1.51:3000/" });
    const user = userEvent.setup();
    renderSwitch();

    expect(
      screen.getByText(
        "curl -fsSL http://192.168.1.51:3000/downloads/cli/install.sh | bash",
      ),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("tab", { name: "Windows" }));
    expect(
      screen.getByText(
        "irm http://192.168.1.51:3000/downloads/cli/install.ps1 | iex",
      ),
    ).toBeInTheDocument();
  });
});

describe("cliInstallCommands", () => {
  it("falls back to the GitHub commands without an app URL", () => {
    expect(cliInstallCommands(undefined)).toBe(CLI_INSTALL_COMMANDS);
    expect(cliInstallCommands("  ")).toBe(CLI_INSTALL_COMMANDS);
  });

  it("strips trailing slashes from the app URL", () => {
    expect(cliInstallCommands("https://app.example.test///").windows).toBe(
      "irm https://app.example.test/downloads/cli/install.ps1 | iex",
    );
  });
});
