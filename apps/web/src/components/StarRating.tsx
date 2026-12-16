"use client";

import { useState } from "react";

interface StarRatingDisplayProps {
  rating: number;
  size?: "sm" | "md" | "lg";
}

const SIZE_CLASSES: Record<"sm" | "md" | "lg", string> = {
  sm: "h-4 w-4",
  md: "h-5 w-5",
  lg: "h-6 w-6",
};

export function StarRatingDisplay({
  rating,
  size = "sm",
}: StarRatingDisplayProps) {
  const rounded = Math.round(rating);
  const sizeClass = SIZE_CLASSES[size];

  return (
    <span
      className="inline-flex items-center gap-0.5"
      role="img"
      aria-label={`${rating.toFixed(1)} de 5 estrellas`}
    >
      {[1, 2, 3, 4, 5].map((star) => {
        const filled = star <= rounded;
        return (
          <svg
            key={star}
            viewBox="0 0 24 24"
            aria-hidden="true"
            className={`${sizeClass} ${
              filled ? "fill-accent text-accent" : "fill-transparent text-border"
            }`}
            stroke="currentColor"
            strokeWidth={1.6}
          >
            <path d="M12 2.5l2.93 5.94 6.56.95-4.74 4.62 1.12 6.53L12 17.45l-5.87 3.09 1.12-6.53-4.74-4.62 6.56-.95L12 2.5z" />
          </svg>
        );
      })}
    </span>
  );
}

interface StarRatingInputProps {
  value: number;
  onChange: (next: number) => void;
  label: string;
  size?: "md" | "lg";
}

const RATING_LABELS: Record<number, string> = {
  1: "1 estrella — Mala",
  2: "2 estrellas — Regular",
  3: "3 estrellas — Buena",
  4: "4 estrellas — Muy buena",
  5: "5 estrellas — Excelente",
};

export function StarRatingInput({
  value,
  onChange,
  label,
  size = "lg",
}: StarRatingInputProps) {
  const [hovered, setHovered] = useState(0);
  const active = hovered || value;
  const iconClass = size === "lg" ? "h-8 w-8" : "h-6 w-6";

  return (
    <div
      role="radiogroup"
      aria-label={label}
      className="inline-flex items-center gap-1"
      onMouseLeave={() => setHovered(0)}
    >
      {[1, 2, 3, 4, 5].map((star) => {
        const filled = star <= active;
        const checked = star === value;
        return (
          <button
            key={star}
            type="button"
            role="radio"
            aria-checked={checked}
            aria-label={RATING_LABELS[star]}
            onMouseEnter={() => setHovered(star)}
            onClick={() => onChange(star)}
            className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-md transition-transform hover:scale-110 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <svg
              viewBox="0 0 24 24"
              aria-hidden="true"
              className={`${iconClass} ${
                filled
                  ? "fill-accent text-accent"
                  : "fill-transparent text-border"
              }`}
              stroke="currentColor"
              strokeWidth={1.6}
            >
              <path d="M12 2.5l2.93 5.94 6.56.95-4.74 4.62 1.12 6.53L12 17.45l-5.87 3.09 1.12-6.53-4.74-4.62 6.56-.95L12 2.5z" />
            </svg>
          </button>
        );
      })}
    </div>
  );
}

