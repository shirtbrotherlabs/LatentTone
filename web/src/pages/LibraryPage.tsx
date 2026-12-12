/*
 * Copyright (C) 2026 martinsah
 * SPDX-License-Identifier: GPL-3.0-only
 * Author: martinsah
 * Date: 2026-07-15
 * Last-modified: 2026-12-10
 */

import { useState } from "react";
import { NavLink, Outlet, useLocation, useOutletContext } from "react-router-dom";

/** Shared with the library list routes: 0 = normal order, otherwise the shuffle seed. */
export type LibraryOutletContext = { shuffleSeed: number };

/** Shuffle seed for the current library list (0 when not shuffled). */
export function useLibraryShuffle(): number {
  return useOutletContext<LibraryOutletContext | undefined>()?.shuffleSeed ?? 0;
}

function newSeed(): number {
  return Math.floor(Math.random() * 2147483646) + 1;
}

const LIST_TABS = [
  { to: "/library/artists", label: "By Artist" },
  { to: "/library/albums", label: "By Album" },
  { to: "/library/tracks", label: "By Track" },
  { to: "/library/years", label: "By Year (Released)" },
];

export function LibraryPage() {
  const [shuffleSeed, setShuffleSeed] = useState(0);
  const { pathname } = useLocation();
  // Random applies to the four list views, not to an artist/album/track/year detail page.
  const onList = LIST_TABS.some((t) => pathname.replace(/\/+$/, "") === t.to);

  return (
    <section>
      <h1 className="page-title">Library</h1>
      <p className="page-lead">Browse by artist, album, track, or release year.</p>
      <div className="tabs">
        {LIST_TABS.map((t) => (
          <NavLink
            key={t.to}
            to={t.to}
            className={({ isActive }) => (isActive ? "active" : undefined)}
            onClick={() => setShuffleSeed(0)}
          >
            {t.label}
          </NavLink>
        ))}
        {onList ? (
          <button
            type="button"
            className={shuffleSeed ? "active" : undefined}
            aria-pressed={shuffleSeed !== 0}
            title={shuffleSeed ? "Shuffle again" : "Show this list in random order"}
            onClick={() => setShuffleSeed(newSeed())}
          >
            Random
          </button>
        ) : null}
      </div>
      <Outlet context={{ shuffleSeed } satisfies LibraryOutletContext} />
    </section>
  );
}
