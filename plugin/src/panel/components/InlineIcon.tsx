import React, { CSSProperties } from 'react';
import { iconShape, InlineIconName } from '../icons';

// Grafana's icon sizes (getSvgSize) for the ones the cards use
const SIZES = { xs: 12, lg: 18 };

/** An inline icon of any pixel size: the icon's path, or its elements when it has several shapes or another viewBox. */
export const IconSvg = ({
  name,
  px,
  x,
  y,
  style,
}: {
  name: InlineIconName;
  px: number;
  x?: number;
  y?: number;
  style?: CSSProperties;
}) => {
  const shape = iconShape(name);
  return (
    <svg
      x={x}
      y={y}
      width={px}
      height={px}
      viewBox={shape.viewBox}
      fill="currentColor"
      aria-hidden
      data-testid={`icon-${name}`}
      style={{ display: 'inline-block', flexShrink: 0, lineHeight: 0, verticalAlign: 'middle', ...style }}
    >
      {shape.path !== undefined ? (
        <path d={shape.path} />
      ) : (
        <g dangerouslySetInnerHTML={{ __html: shape.markup ?? '' }} />
      )}
    </svg>
  );
};

/** One of the cards' icons as Grafana's Icon draws it (same SVG, size and styling), but inline: nothing to load. `x`/`y` place it inside the card's SVG. */
export const InlineIcon = ({
  name,
  size,
  x,
  y,
  style,
}: {
  name: InlineIconName;
  size: keyof typeof SIZES;
  x?: number;
  y?: number;
  style?: CSSProperties;
}) => <IconSvg name={name} px={SIZES[size]} x={x} y={y} style={style} />;
