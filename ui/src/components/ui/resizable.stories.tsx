import type { Meta, StoryObj } from "@storybook/react-vite";
import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from "./resizable";

const meta: Meta<typeof ResizablePanelGroup> = {
  title: "UI/Resizable",
  component: ResizablePanelGroup,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <div className="h-48 max-w-xl rounded-md border border-border bg-background text-foreground">
        <Story />
      </div>
    ),
  ],
};

export default meta;
type Story = StoryObj<typeof ResizablePanelGroup>;

function Pane({ label }: { label: string }) {
  return <div className="flex h-full items-center justify-center p-6 text-sm text-muted-foreground">{label}</div>;
}

export const Horizontal: Story = {
  render: () => (
    <ResizablePanelGroup orientation="horizontal">
      <ResizablePanel defaultSize="50%" minSize="20%">
        <Pane label="Left" />
      </ResizablePanel>
      <ResizableHandle withHandle />
      <ResizablePanel defaultSize="50%" minSize="20%">
        <Pane label="Right" />
      </ResizablePanel>
    </ResizablePanelGroup>
  ),
};

export const Vertical: Story = {
  render: () => (
    <ResizablePanelGroup orientation="vertical">
      <ResizablePanel defaultSize="40%">
        <Pane label="Top" />
      </ResizablePanel>
      <ResizableHandle />
      <ResizablePanel defaultSize="60%">
        <Pane label="Bottom" />
      </ResizablePanel>
    </ResizablePanelGroup>
  ),
};
