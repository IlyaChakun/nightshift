import { SegmentedControl } from "@radix-ui/themes";

/** The period switch of the screens that look back: 7 or 30 days. */
export function Days({ value, onChange }: { value: number; onChange: (days: number) => void }) {
  return (
    <SegmentedControl.Root
      value={String(value)}
      aria-label="Period"
      onValueChange={(v) => onChange(Number(v))}
    >
      <SegmentedControl.Item value="7">7 days</SegmentedControl.Item>
      <SegmentedControl.Item value="30">30 days</SegmentedControl.Item>
    </SegmentedControl.Root>
  );
}
