import { useCallback } from 'react';
import { ModeConfig } from '../mode';
import { mix } from '../useTween';
import { DIMMED } from './Outlines';

/**
 * How dim a card is (`dim`: the focus dims the rest, a nested model's cards are context) and how strong its selection
 * ring is (`ringOf`), both easing with the view's tween between two picks.
 */
export function useDimming({
  mode,
  focusDim,
  tween,
  settled,
  focused,
  focusEntity,
  inNestedModel,
}: {
  mode: ModeConfig;
  focusDim?: boolean;
  tween: number;
  settled: { focused: Set<string>; focusEntity: string };
  focused: Set<string>;
  focusEntity: string;
  inNestedModel: Set<string>;
}) {
  // (the model page's cards are never dimmed by a pick, so a view tween does not change them)
  const dimTween = mode.dimsOnPick ? tween : 1;
  const dim = useCallback(
    (...ids: string[]) => {
      const dimIn = (set: Set<string>) =>
        focusDim !== false && mode.dimsOnPick && set.size && !ids.every((i) => set.has(i)) ? DIMMED : 1;
      return (
        (dimTween < 1 ? mix(dimIn(settled.focused), dimIn(focused), dimTween) : dimIn(focused)) *
        (mode.dimsContext && ids.some((i) => inNestedModel.has(i)) ? DIMMED : 1)
      );
    },
    [dimTween, settled.focused, focused, mode.dimsOnPick, mode.dimsContext, inNestedModel, focusDim]
  );
  // The selection ring: the opened card's at once, the picked entity's faded between two picks
  const ringOf = (id: string, opened: boolean) => {
    const was = tween < 1 && !!id && settled.focusEntity === id ? 1 : 0;
    return opened ? 1 : mix(was, focusEntity === id && !!id ? 1 : 0, tween);
  };
  return { dim, ringOf };
}
