"use client";

import { useState, type FormEvent } from "react";
import { Plus } from "lucide-react";
import { cn } from "@/lib/utils";
import type { TagItem } from "@/lib/ledger-meta";

interface TagPickerProps {
  tags: TagItem[];
  selectedIds: string[];
  onChange: (nextIds: string[]) => void;
  onQuickCreate?: (name: string) => Promise<TagItem | void>;
}

export function TagPicker({ tags, selectedIds, onChange, onQuickCreate }: TagPickerProps) {
  const [newTagName, setNewTagName] = useState("");
  const [creating, setCreating] = useState(false);

  const toggleTag = (id: string) => {
    if (selectedIds.includes(id)) {
      onChange(selectedIds.filter((item) => item !== id));
    } else {
      onChange([...selectedIds, id]);
    }
  };

  const handleQuickCreate = async (e: FormEvent) => {
    e.preventDefault();
    const trimmed = newTagName.trim();
    if (!trimmed || !onQuickCreate) return;
    setCreating(true);
    try {
      const created = await onQuickCreate(trimmed);
      if (created?.id && !selectedIds.includes(created.id)) {
        onChange([...selectedIds, created.id]);
      }
      setNewTagName("");
    } finally {
      setCreating(false);
    }
  };

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap gap-2">
        {tags.map((tag) => {
          const selected = selectedIds.includes(tag.id);
          return (
            <button
              key={tag.id}
              type="button"
              onClick={() => toggleTag(tag.id)}
              aria-pressed={selected}
              className={cn(
                "rounded-full border px-3 py-1 text-xs font-medium transition-colors",
                selected
                  ? "border-amber-400 bg-amber-500/20 text-amber-200"
                  : "border-slate-700 bg-slate-900 text-slate-300 hover:border-slate-500",
              )}
            >
              #{tag.name}
            </button>
          );
        })}
      </div>

      {onQuickCreate && (
        <form onSubmit={handleQuickCreate} className="flex gap-2">
          <input
            type="text"
            value={newTagName}
            onChange={(e) => setNewTagName(e.target.value)}
            placeholder="快速新增標籤..."
            aria-label="快速新增標籤"
            className="flex-1 rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-xs text-slate-100 focus:border-amber-400 focus:outline-none"
          />
          <button
            type="submit"
            disabled={creating || !newTagName.trim()}
            className="inline-flex items-center gap-1 rounded-lg border border-slate-700 px-3 py-1.5 text-xs text-slate-200 hover:border-amber-400 hover:text-amber-300 disabled:opacity-40"
          >
            <Plus className="h-3.5 w-3.5" />
            新增
          </button>
        </form>
      )}
    </div>
  );
}
