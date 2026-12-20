/*
 * Copyright (C) 2026 martinsah
 * SPDX-License-Identifier: GPL-3.0-only
 * Author: martinsah
 * Date: 2026-07-15
 * Last-modified: 2026-12-17
 */

import { useState } from "react";
import { NavLink, Outlet, useLocation, useOutletContext } from "react-router-dom";

/**
 * Shared with the library list routes. shuffleSeed: 0 = not shuffled, otherwise
 * the shuffle seed. recent: newest additions first. At most one is set.
 */
export type LibraryOutletContext = { shuffleSeed: number; recent: boolean };

/** Order for the current library list (by name when neither is set). */
export function useLibraryOrder(): LibraryOutletContext {
  return (
    useOutletContext<LibraryOutletContext | undefined>() ?? { shuffleSeed: 0, recent: false }
  );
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
  // Recently added stays on while switching By tabs; Random is per list.
  const [recent, setRecent] = useState(false);
  const { pathname } = useLocation();
  // Random and Recently added apply to the four list views, not to an artist/album/track/year detail page.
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
            onClick={() => {
              setRecent(false);
              setShuffleSeed(newSeed());
            }}
          >
            Random
          </button>
        ) : null}
        {onList ? (
          <button
            type="button"
            className={recent ? "active" : undefined}
            aria-pressed={recent}
            title={recent ? "Back to the usual order" : "Show the newest additions first"}
            onClick={() => {
              setShuffleSeed(0);
              setRecent((r) => !r);
            }}
          >
            Recently added
          </button>
        ) : null}
      </div>
      <Outlet context={{ shuffleSeed, recent } satisfies LibraryOutletContext} />
    </section>
  );
}
