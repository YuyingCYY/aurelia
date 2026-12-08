"use client";

import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import { Check, ChevronDown } from "lucide-react";
import { cn } from "@/lib/utils";

export interface SelectOption {
  value: string;
  label: string;
  disabled?: boolean;
}

interface SelectProps {
  value: string;
  onChange: (value: string) => void;
  options: readonly SelectOption[];
  placeholder?: string;
  ariaLabel?: string;
  disabled?: boolean;
  className?: string;
  buttonClassName?: string;
}

export function Select({
  value,
  onChange,
  options,
  placeholder = "請選擇",
  ariaLabel,
  disabled = false,
  className,
  buttonClassName,
}: SelectProps) {
  const [open, setOpen] = useState(false);
  const [highlightedIdx, setHighlightedIdx] = useState<number>(-1);
  const rootRef = useRef<HTMLDivElement | null>(null);
  const listboxId = useId();

  const selectedOption = options.find((o) => o.value === value);

  useEffect(() => {
    if (!open) return;
    const handleClickOutside = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const handleEsc = (e: globalThis.KeyboardEvent) => {
      if (e.key === "Escape") {
        setOpen(false);
      }
    };
    document.addEventListener("mousedown", handleClickOutside);
    document.addEventListener("keydown", handleEsc);
    return () => {
      document.removeEventListener("mousedown", handleClickOutside);
      document.removeEventListener("keydown", handleEsc);
    };
  }, [open]);

  const toggleOpen = () => {
    if (disabled) return;
    setOpen((prev) => {
      const next = !prev;
      if (next) {
        const idx = options.findIndex((o) => o.value === value && !o.disabled);
        setHighlightedIdx(idx >= 0 ? idx : options.findIndex((o) => !o.disabled));
      }
      return next;
    });
  };

  const selectOption = (opt: SelectOption) => {
    if (opt.disabled) return;
    onChange(opt.value);
    setOpen(false);
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLButtonElement>) => {
    if (disabled) return;
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      if (!open) {
        toggleOpen();
        return;
      }
      const dir = e.key === "ArrowDown" ? 1 : -1;
      let nextIdx = highlightedIdx;
      for (let i = 0; i < options.length; i++) {
        nextIdx = (nextIdx + dir + options.length) % options.length;
        if (!options[nextIdx]?.disabled) {
          setHighlightedIdx(nextIdx);
          break;
        }
      }
    } else if (e.key === "Enter" || e.key === " ") {
      if (open && highlightedIdx >= 0) {
        e.preventDefault();
        const opt = options[highlightedIdx];
        if (opt) selectOption(opt);
      }
    }
  };

  return (
    <div ref={rootRef} className={cn("relative", className)}>
      <button
        type="button"
        disabled={disabled}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={listboxId}
        aria-label={ariaLabel}
        onClick={toggleOpen}
        onKeyDown={handleKeyDown}
        className={cn(
          "flex w-full items-center justify-between gap-2 rounded-xl border border-slate-700/90 bg-slate-950/95 px-3 py-2 text-left text-sm text-slate-100 transition-all duration-150",
          "hover:border-slate-600 focus:border-amber-400/80 focus:outline-none focus:ring-2 focus:ring-amber-500/20",
          "disabled:cursor-not-allowed disabled:opacity-50",
          open && "border-amber-400/80 ring-2 ring-amber-500/20",
          buttonClassName,
        )}
      >
        <span className={cn("truncate", !selectedOption && "text-slate-400")}>
          {selectedOption ? selectedOption.label : placeholder}
        </span>
        <ChevronDown
          className={cn(
            "h-4 w-4 shrink-0 text-slate-400 transition-transform duration-200 ease-out",
            open && "rotate-180 text-amber-400",
          )}
        />
      </button>

      <div
        id={listboxId}
        role="listbox"
        aria-hidden={!open}
        className={cn(
          "absolute left-0 right-0 z-50 mt-1.5 max-h-60 origin-top overflow-y-auto rounded-xl border border-slate-700/80 bg-[#0f172a]/95 p-1.5 shadow-2xl shadow-black/50 backdrop-blur-md transition-all duration-150 ease-out",
          open
            ? "pointer-events-auto translate-y-0 scale-100 opacity-100"
            : "pointer-events-none -translate-y-1 scale-[0.98] opacity-0",
        )}
      >
        {options.length === 0 ? (
          <div className="px-3 py-2 text-xs text-slate-500">無可選項目</div>
        ) : (
          options.map((opt, idx) => {
            const isSelected = opt.value === value;
            const isHighlighted = idx === highlightedIdx;
            return (
              <button
                key={`${opt.value}-${idx}`}
                type="button"
                role="option"
                aria-selected={isSelected}
                disabled={opt.disabled}
                tabIndex={open ? 0 : -1}
                onMouseEnter={() => setHighlightedIdx(idx)}
                onClick={() => selectOption(opt)}
                className={cn(
                  "flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-sm transition-colors duration-100",
                  opt.disabled && "cursor-not-allowed opacity-40",
                  !opt.disabled && isSelected && "bg-amber-500/15 font-medium text-amber-300",
                  !opt.disabled && !isSelected && isHighlighted && "bg-slate-800/90 text-slate-50",
                  !opt.disabled && !isSelected && !isHighlighted && "text-slate-200 hover:bg-slate-800/80 hover:text-slate-50",
                )}
              >
                <span className="truncate">{opt.label}</span>
                {isSelected && <Check className="h-3.5 w-3.5 shrink-0 text-amber-400" />}
              </button>
            );
          })
        )}
      </div>
    </div>
  );
}
