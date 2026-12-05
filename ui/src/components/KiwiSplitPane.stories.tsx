import type { Meta, StoryObj } from "@storybook/react-vite";
import { action } from "storybook/actions";
import { expect, userEvent, within } from "storybook/test";
import { DEFAULT_KEYBINDINGS } from "@kw/lib/kiwiKeybindings";
import { KiwiPage } from "./KiwiPage";
import { KiwiSplitLayout, KiwiSplitPane } from "./KiwiSplitPane";
import { MockApiProvider } from "./__mocks__/apiMock";
import { mockMarkdownRich, mockMarkdownSimple, mockTree } from "./__mocks__/data";

const files = {
  "welcome.md": mockMarkdownSimple,
  "pages/frontmatter.md": mockMarkdownRich,
};

const meta: Meta<typeof KiwiSplitPane> = {
  title: "Pages/KiwiSplitPane",
  component: KiwiSplitPane,
  parameters: { layout: "fullscreen" },
};

export default meta;
type Story = StoryObj<typeof KiwiSplitPane>;

function renderSplit({ version, unavailable = false }: { version?: string; unavailable?: boolean } = {}) {
  return (
    <MockApiProvider overrides={{ fileContents: files }}>
      <div className="h-screen bg-background text-foreground">
        <KiwiSplitLayout
          size={50}
          onResize={action("resize")}
          unavailable={unavailable}
          onCloseSplit={action("close-split")}
          secondary={
            unavailable ? null : (
              <KiwiSplitPane
                path="pages/frontmatter.md"
                version={version}
                tree={mockTree}
                bindings={DEFAULT_KEYBINDINGS}
                onNavigate={action("navigate-split")}
                onClose={action("close-split")}
              />
            )
          }
        >
          <KiwiPage path="welcome.md" tree={mockTree} onNavigate={action("navigate")} />
        </KiwiSplitLayout>
      </div>
    </MockApiProvider>
  );
}

export const SideBySide: Story = {
  render: () => renderSplit(),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByText("Welcome to KiwiFS")).toBeInTheDocument();
    const pane = within(await canvas.findByRole("region", { name: "Split view" }));
    await expect(await pane.findByText("Frontmatter Guide")).toBeInTheDocument();
    await expect(pane.getByRole("button", { name: "Close split view" })).toBeInTheDocument();
    await expect(canvas.getByRole("separator")).toBeInTheDocument();
  },
};

export const EditInPane: Story = {
  render: () => renderSplit(),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const region = await canvas.findByRole("region", { name: "Split view" });
    await within(region).findByText("Frontmatter Guide");
    region.focus();
    await userEvent.keyboard("{Control>}e{/Control}");
    await expect(await within(region).findByRole("button", { name: "Save and close editor" })).toBeInTheDocument();
    // The shortcut belongs to the pane with focus; the main page stays as it was.
    await expect(canvas.getAllByRole("button", { name: "Save and close editor" })).toHaveLength(1);
    await expect(canvas.getByText("Welcome to KiwiFS")).toBeInTheDocument();
  },
};

export const CompareWithCurrent: Story = {
  render: () => renderSplit({ version: "e4f5g6h" }),
  play: async ({ canvasElement }) => {
    const pane = within(await within(canvasElement).findByRole("region", { name: "Split view" }));
    await expect(await pane.findByText(/read-only/)).toBeInTheDocument();
    await expect(pane.getByText("e4f5g6h")).toBeInTheDocument();
    await expect(pane.getByRole("button", { name: "Show current" })).toBeInTheDocument();
  },
};

export const SmallScreen: Story = {
  render: () => renderSplit({ unavailable: true }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByRole("status")).toHaveTextContent("not available on small screens");
    await expect(canvas.queryByRole("region", { name: "Split view" })).toBeNull();
  },
};
