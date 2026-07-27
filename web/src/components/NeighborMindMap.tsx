/*
 * Copyright (C) 2026 martinsah
 * SPDX-License-Identifier: GPL-3.0-only
 * Author: martinsah
 * Date: 2026-07-21
 */

import { useNavigate } from "react-router-dom";
import type { CatalogTrack, NeighborTrack } from "../api/types";

type Props = {
  seed: CatalogTrack;
  neighbors: NeighborTrack[];
};

const SIZE = 420;
const CX = SIZE / 2;
const CY = SIZE / 2;
const CENTER_R = 36;
const NODE_R = 22;
const MIN_RING = 95;
const MAX_RING = 175;

function clamp01(n: number): number {
  if (n < 0) return 0;
  if (n > 1) return 1;
  return n;
}

function scorePct(score: number): string {
  return `${Math.round(clamp01(score) * 100)}%`;
}

function truncLabel(s: string, max = 18): string {
  const t = s.trim();
  if (t.length <= max) return t;
  return `${t.slice(0, max - 1)}…`;
}

/**
 * Radial affinity mind map: center = current track; neighbors on a ring
 * scaled by cosine score (closer = higher similarity). Click navigates.
 */
export function NeighborMindMap({ seed, neighbors }: Props) {
  const navigate = useNavigate();

  if (!neighbors.length) return null;

  const scores = neighbors.map((n) => n.score);
  const minS = Math.min(...scores);
  const maxS = Math.max(...scores);
  const span = maxS - minS || 1;

  const nodes = neighbors.map((n, i) => {
    const angle = (2 * Math.PI * i) / neighbors.length - Math.PI / 2;
    // Higher score → closer to center
    const t = (n.score - minS) / span;
    const ring = MAX_RING - t * (MAX_RING - MIN_RING);
    const x = CX + Math.cos(angle) * ring;
    const y = CY + Math.sin(angle) * ring;
    return { n, x, y };
  });

  const go = (id: number) => navigate(`/library/tracks/${id}`);

  return (
    <div className="mindmap" role="img" aria-label="Acoustic neighbor mind map">
      <svg
        className="mindmap-svg"
        viewBox={`0 0 ${SIZE} ${SIZE}`}
        width="100%"
        height="auto"
      >
        <defs>
          <clipPath id="mindmap-seed-clip">
            <circle cx={CX} cy={CY} r={CENTER_R} />
          </clipPath>
          {nodes.map(({ n, x, y }) => (
            <clipPath key={`clip-${n.id}`} id={`mindmap-node-clip-${n.id}`}>
              <circle cx={x} cy={y} r={NODE_R} />
            </clipPath>
          ))}
        </defs>

        {nodes.map(({ n, x, y }) => {
          const midX = (CX + x) / 2;
          const midY = (CY + y) / 2;
          return (
            <g key={`edge-${n.id}`}>
              <line className="mindmap-edge" x1={CX} y1={CY} x2={x} y2={y} />
              <text className="mindmap-edge-label" x={midX} y={midY - 4}>
                {scorePct(n.score)}
              </text>
            </g>
          );
        })}

        <g className="mindmap-center">
          {seed.cover_url ? (
            <image
              href={seed.cover_url}
              x={CX - CENTER_R}
              y={CY - CENTER_R}
              width={CENTER_R * 2}
              height={CENTER_R * 2}
              preserveAspectRatio="xMidYMid slice"
              clipPath="url(#mindmap-seed-clip)"
            />
          ) : (
            <circle className="mindmap-node-fill" cx={CX} cy={CY} r={CENTER_R} />
          )}
          <circle
            className="mindmap-node-ring mindmap-node-ring--seed"
            cx={CX}
            cy={CY}
            r={CENTER_R}
          />
          <text className="mindmap-label mindmap-label--seed" x={CX} y={CY + CENTER_R + 14}>
            {truncLabel(seed.title, 22)}
          </text>
        </g>

        {nodes.map(({ n, x, y }) => (
          <g
            key={n.id}
            className="mindmap-node"
            role="link"
            tabIndex={0}
            onClick={() => go(n.id)}
            onKeyDown={(e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                go(n.id);
              }
            }}
          >
            <title>
              {n.title} — {n.artist} ({scorePct(n.score)})
            </title>
            {n.cover_url ? (
              <image
                href={n.cover_url}
                x={x - NODE_R}
                y={y - NODE_R}
                width={NODE_R * 2}
                height={NODE_R * 2}
                preserveAspectRatio="xMidYMid slice"
                clipPath={`url(#mindmap-node-clip-${n.id})`}
              />
            ) : (
              <circle className="mindmap-node-fill" cx={x} cy={y} r={NODE_R} />
            )}
            <circle className="mindmap-node-ring" cx={x} cy={y} r={NODE_R} />
            <text className="mindmap-label" x={x} y={y + NODE_R + 12}>
              {truncLabel(n.title)}
            </text>
          </g>
        ))}
      </svg>
    </div>
  );
}
