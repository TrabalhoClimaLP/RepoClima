import { useRef } from "react";
import { ChevronDown, ChevronUp } from "lucide-react";

export function SheetHandle({
  collapsed,
  onChange,
  controls,
  label,
}: {
  collapsed: boolean;
  onChange: (collapsed: boolean) => void;
  controls: string;
  label: string;
}) {
  const start = useRef<number | null>(null);
  const swiped = useRef(false);
  return (
    <button
      type="button"
      className="sheet-toggle"
      aria-label={`${collapsed ? "Expandir" : "Recolher"} ${label}`}
      aria-expanded={!collapsed}
      aria-controls={controls}
      onClick={() => {
        if (!swiped.current) onChange(!collapsed);
        swiped.current = false;
      }}
      onPointerDown={(e) => {
        if (!e.isPrimary || e.button !== 0) return;
        start.current = e.clientY;
        swiped.current = false;
        e.currentTarget.setPointerCapture(e.pointerId);
      }}
      onPointerUp={(e) => {
        if (
          start.current !== null &&
          Math.abs(e.clientY - start.current) >= 24
        ) {
          onChange(e.clientY > start.current);
          swiped.current = true;
        }
        start.current = null;
      }}
      onPointerCancel={() => {
        start.current = null;
        swiped.current = false;
      }}
    >
      <span className="sheet-grip" />
      {collapsed ? <ChevronUp size={16} /> : <ChevronDown size={16} />}
    </button>
  );
}
