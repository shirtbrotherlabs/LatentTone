/*
 * Copyright (C) 2026 martinsah
 * SPDX-License-Identifier: GPL-3.0-only
 * Author: martinsah
 * Date: 2026-07-16
 * Last-modified: 2026-12-17
 */

import { useEffect, useMemo, useRef, useState, type FormEvent, type ReactNode } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { api } from "../api/client";
import type { CatalogAlbum, CatalogArtist, CatalogTrack, NeighborTrack } from "../api/types";
import { NeighborMindMap } from "../components/NeighborMindMap";
import { TrackTable } from "../components/TrackTable";
import { useBrowseScrollRestore } from "../hooks/useBrowseScrollRestore";
import { usePlayer } from "../player/PlayerContext";
import { useLibraryOrder } from "./LibraryPage";

/** In-memory caches so Back can restore scroll before the network round-trip. */
/** Keyed by order (shuffle seed, recent) so Back to a reordered list keeps its order. */
let artistsListCache: { recent: boolean; artists: CatalogArtist[] } | null = null;
let albumsListCache: { seed: number; recent: boolean; albums: CatalogAlbum[] } | null = null;
let yearsListCache: { recent: boolean; years: { year: number; count: number }[] } | null = null;

/** Fisher–Yates shuffle driven by a seeded PRNG (mulberry32), so a seed always gives the same order. */
function seededShuffle<T>(items: T[], seed: number): T[] {
  let a = seed >>> 0;
  const next = () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
  const out = items.slice();
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(next() * (i + 1));
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}

function artistLetter(name: string): string {
  const ch = (name.trim()[0] || "#").toUpperCase();
  return ch >= "A" && ch <= "Z" ? ch : "#";
}

/** Artist / album / year text that links to its library page when the id is known. */
function MetaLink({ to, children }: { to?: string; children: ReactNode }) {
  if (!to) return <>{children}</>;
  return (
    <Link className="fp-link meta-link" to={to}>
      {children}
    </Link>
  );
}

function CoverThumb({ url, label }: { url?: string; label: string }) {
  if (url) {
    return <img className="tile-cover" src={url} alt="" loading="lazy" />;
  }
  return (
    <div className="tile-cover tile-cover-fallback" aria-hidden>
      {label.slice(0, 1).toUpperCase() || "?"}
    </div>
  );
}

export function ArtistsList() {
  const { shuffleSeed, recent } = useLibraryOrder();
  const [artists, setArtists] = useState<CatalogArtist[]>(() =>
    artistsListCache?.recent === recent ? artistsListCache.artists : [],
  );
  const [error, setError] = useState<string | null>(null);
  const sectionRefs = useRef<Record<string, HTMLElement | null>>({});
  // The A–Z index and letter anchors only make sense in alphabetical order.
  const alphabetical = !shuffleSeed && !recent;
  useBrowseScrollRestore("library/artists", artists.length > 0);

  useEffect(() => {
    let cancelled = false;
    void api
      .listArtists(recent)
      .then((r) => {
        if (cancelled) return;
        artistsListCache = { recent, artists: r.artists };
        setArtists(r.artists);
      })
      .catch((e) => {
        if (!cancelled) setError(e instanceof Error ? e.message : "failed");
      });
    return () => {
      cancelled = true;
    };
  }, [recent]);

  const letters = useMemo(() => {
    const present = new Set(artists.map((a) => artistLetter(a.name)));
    return ["#", ..."ABCDEFGHIJKLMNOPQRSTUVWXYZ".split("")].filter((l) => present.has(l));
  }, [artists]);

  const shown = useMemo(
    () => (shuffleSeed ? seededShuffle(artists, shuffleSeed) : artists),
    [artists, shuffleSeed],
  );

  const jump = (letter: string) => {
    sectionRefs.current[letter]?.scrollIntoView({ behavior: "smooth", block: "start" });
  };

  if (error) return <p className="error">{error}</p>;

  let lastLetter = "";
  return (
    <div className={alphabetical ? "artist-browse" : "artist-browse artist-browse-shuffled"}>
      {!alphabetical ? null : (
        <nav className="alpha-index" aria-label="Artist alphabet index">
          {["#", ..."ABCDEFGHIJKLMNOPQRSTUVWXYZ".split("")].map((l) => {
            const enabled = letters.includes(l);
            return (
              <button
                key={l}
                type="button"
                className={enabled ? "alpha-btn" : "alpha-btn alpha-btn-dim"}
                disabled={!enabled}
                onClick={() => jump(l)}
              >
                {l}
              </button>
            );
          })}
        </nav>
      )}
      <div className="cover-grid cover-grid-artists">
        {shown.map((a) => {
          const letter = artistLetter(a.name);
          const showAnchor = alphabetical && letter !== lastLetter;
          lastLetter = letter;
          return (
            <div key={a.id} className="artist-cell">
              {showAnchor ? (
                <span
                  className="letter-anchor"
                  ref={(el) => {
                    sectionRefs.current[letter] = el;
                  }}
                  data-letter={letter}
                />
              ) : null}
              <Link className="tile tile-cover-card" to={`/library/artists/${a.id}`}>
                <CoverThumb url={a.cover_url} label={a.name} />
                <h3>{a.name}</h3>
              </Link>
            </div>
          );
        })}
      </div>
    </div>
  );
}

export function ArtistDetail() {
  const { id } = useParams();
  const [name, setName] = useState("");
  const [albums, setAlbums] = useState<CatalogAlbum[]>([]);
  const [error, setError] = useState<string | null>(null);
  const { startRadio } = usePlayer();
  useEffect(() => {
    const n = Number(id);
    if (!n) return;
    void api
      .getArtist(n)
      .then((r) => {
        setName(r.name);
        setAlbums(r.albums);
      })
      .catch((e) => setError(e instanceof Error ? e.message : "failed"));
  }, [id]);
  if (error) return <p className="error">{error}</p>;
  return (
    <div>
      <h2 style={{ fontFamily: "var(--font-display)", fontWeight: 400 }}>{name}</h2>
      {id ? (
        <button
          type="button"
          className="btn"
          style={{ marginTop: "0.5rem" }}
          onClick={() => void startRadio({ seed_artist_id: Number(id) })}
        >
          Start radio from artist
        </button>
      ) : null}
      {ARTIST_ALBUM_GROUPS.map((g) => {
        const group = albums.filter((al) => (al.completeness ?? "complete") === g.key);
        if (group.length === 0) return null;
        const onlyGroup = group.length === albums.length;
        return (
          <section key={g.key}>
            {onlyGroup ? null : <h3 className="section-title">{g.title}</h3>}
            <div className="cover-grid" style={{ marginTop: onlyGroup ? "1rem" : undefined }}>
              {group.map((al) => (
                <Link key={al.id} className="tile tile-cover-card" to={`/library/albums/${al.id}`}>
                  <CoverThumb url={al.cover_url} label={al.title} />
                  <h3>{al.title}</h3>
                  <p>{albumTileMeta(al)}</p>
                </Link>
              ))}
            </div>
          </section>
        );
      })}
    </div>
  );
}

/** Artist view groups, in the server's sort order (see ListAlbumsByArtist). */
const ARTIST_ALBUM_GROUPS: { key: NonNullable<CatalogAlbum["completeness"]>; title: string }[] = [
  { key: "complete", title: "Albums" },
  { key: "incomplete", title: "Incomplete albums" },
  { key: "fragment", title: "Singles & fragments" },
];

function albumTileMeta(al: CatalogAlbum): string {
  const parts = [al.year ? String(al.year) : "—"];
  if (al.completeness === "incomplete" && al.expected_tracks) {
    parts.push(`${al.present_tracks ?? 0} of ${al.expected_tracks} tracks`);
  } else if (al.completeness === "fragment" && al.song_count) {
    parts.push(al.song_count === 1 ? "1 track" : `${al.song_count} tracks`);
  }
  return parts.join(" · ");
}

export function AlbumsList() {
  const { shuffleSeed, recent } = useLibraryOrder();
  const [albums, setAlbums] = useState<CatalogAlbum[]>(() =>
    albumsListCache?.seed === shuffleSeed && albumsListCache.recent === recent
      ? albumsListCache.albums
      : [],
  );
  const [error, setError] = useState<string | null>(null);
  useBrowseScrollRestore("library/albums", albums.length > 0);
  useEffect(() => {
    let cancelled = false;
    // The library has more albums than one page; shuffle server-side so Random
    // samples the whole catalog, not just the first titles alphabetically.
    void api
      .listAlbums(500, shuffleSeed, recent)
      .then((r) => {
        if (cancelled) return;
        albumsListCache = { seed: shuffleSeed, recent, albums: r.albums };
        setAlbums(r.albums);
      })
      .catch((e) => {
        if (!cancelled) setError(e instanceof Error ? e.message : "failed");
      });
    return () => {
      cancelled = true;
    };
  }, [shuffleSeed, recent]);
  if (error) return <p className="error">{error}</p>;
  return (
    <div className="cover-grid">
      {albums.map((al) => (
        <Link key={al.id} className="tile tile-cover-card" to={`/library/albums/${al.id}`}>
          <CoverThumb url={al.cover_url} label={al.title} />
          <h3>{al.title}</h3>
          <p>
            {al.artist}
            {al.year ? ` · ${al.year}` : ""}
          </p>
        </Link>
      ))}
    </div>
  );
}

export function AlbumDetail() {
  const { id } = useParams();
  const navigate = useNavigate();
  const [album, setAlbum] = useState<CatalogAlbum | null>(null);
  const [tracks, setTracks] = useState<CatalogTrack[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [continueRadio, setContinueRadio] = useState(false);
  const { startRadio, playAlbum, starting } = usePlayer();
  useEffect(() => {
    // Sticky per user: the toggle opens the way it was last left.
    void api
      .getRadioPrefs()
      .then((p) => setContinueRadio(!!p.album_continue_radio))
      .catch(() => {});
  }, []);
  const onContinueRadio = (on: boolean) => {
    setContinueRadio(on);
    void api.patchRadioPrefs({ album_continue_radio: on }).catch(() => {});
  };
  useEffect(() => {
    const n = Number(id);
    if (!n) return;
    void api
      .getAlbum(n)
      .then((r) => {
        setAlbum(r.album);
        setTracks(r.tracks);
      })
      .catch((e) => setError(e instanceof Error ? e.message : "failed"));
  }, [id]);
  if (error) return <p className="error">{error}</p>;
  if (!album) return <p className="muted">Loading…</p>;
  const playable = tracks.filter((t) => !t.is_duplicate);
  return (
    <div>
      <div className="detail-hero">
        {album.cover_url ? (
          <img className="cover" src={album.cover_url} alt="" />
        ) : (
          <div className="cover cover-fallback">LT</div>
        )}
        <div>
          <h2 style={{ fontFamily: "var(--font-display)", fontWeight: 400, margin: 0 }}>
            {album.title}
          </h2>
          <p className="muted">
            <MetaLink to={album.artist_id ? `/library/artists/${album.artist_id}` : undefined}>
              {album.artist}
            </MetaLink>
            {album.year ? (
              <>
                {" · "}
                <MetaLink to={`/library/years/${album.year}`}>{album.year}</MetaLink>
              </>
            ) : null}
          </p>
          <div className="detail-actions" style={{ marginTop: "0.75rem", display: "flex", gap: "0.5rem", flexWrap: "wrap" }}>
            {playable[0] ? (
              <button
                type="button"
                className="btn"
                disabled={busy || starting}
                onClick={() => {
                  setBusy(true);
                  void playAlbum(album.id, continueRadio)
                    .then(() => navigate("/now-playing"))
                    .catch((e) => setError(e instanceof Error ? e.message : "failed"))
                    .finally(() => setBusy(false));
                }}
              >
                {busy || starting ? "Starting…" : "Play album"}
              </button>
            ) : null}
            {tracks[0] ? (
              <button
                type="button"
                className="btn btn-ghost"
                disabled={starting}
                onClick={() => void startRadio(playable[0]?.id ?? tracks[0].id)}
              >
                Start radio from album
              </button>
            ) : null}
          </div>
          {playable[0] ? (
            <label className="toggle-switch" title="After the last track, keep playing a radio station seeded from this album">
              <input
                type="checkbox"
                role="switch"
                checked={continueRadio}
                onChange={(e) => onContinueRadio(e.target.checked)}
              />
              <span className="toggle-switch-track" aria-hidden />
              <span>Continue as radio after the album</span>
            </label>
          ) : null}
        </div>
      </div>
      <TrackTable
        tracks={tracks}
        showAlbum={false}
        showYear={false}
        rowClassName={(t) => (t.is_duplicate ? "track-row-duplicate" : undefined)}
        hideActions={(t) => !!t.is_duplicate}
        renderTitleBadge={(t) =>
          t.is_duplicate ? (
            <span className="dup-badge" title="Lower-quality duplicate — skipped when playing album">
              duplicate
              {t.format ? ` · ${t.format}` : ""}
            </span>
          ) : null
        }
      />
    </div>
  );
}

export function TracksList() {
  const [q, setQ] = useState("");
  const [tracks, setTracks] = useState<CatalogTrack[]>([]);
  const [error, setError] = useState<string | null>(null);
  const { shuffleSeed, recent } = useLibraryOrder();
  const requestSeq = useRef(0);

  const load = (query = q) => {
    const seq = ++requestSeq.current;
    void api
      .listTracks({ limit: 300, q: query || undefined, shuffleSeed, recent })
      .then((r) => {
        if (seq === requestSeq.current) setTracks(r.tracks);
      })
      .catch((e) => setError(e instanceof Error ? e.message : "failed"));
  };

  // Reload when the order changes (Random, Recently added), keeping any search.
  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [shuffleSeed, recent]);

  const onSearch = (e: FormEvent) => {
    e.preventDefault();
    load(q);
  };

  return (
    <div>
      <form className="toolbar" onSubmit={onSearch}>
        <input
          type="search"
          placeholder="Search title, artist, album"
          value={q}
          onChange={(e) => setQ(e.target.value)}
        />
        <button className="btn" type="submit">
          Search
        </button>
      </form>
      {error ? <p className="error">{error}</p> : <TrackTable tracks={tracks} />}
    </div>
  );
}

export function YearsList() {
  const { shuffleSeed, recent } = useLibraryOrder();
  const [years, setYears] = useState<{ year: number; count: number }[]>(() =>
    yearsListCache?.recent === recent ? yearsListCache.years : [],
  );
  const [error, setError] = useState<string | null>(null);
  const shown = useMemo(
    () => (shuffleSeed ? seededShuffle(years, shuffleSeed) : years),
    [years, shuffleSeed],
  );
  useBrowseScrollRestore("library/years", years.length > 0);
  useEffect(() => {
    let cancelled = false;
    void api
      .listYears(recent)
      .then((r) => {
        if (cancelled) return;
        yearsListCache = { recent, years: r.years };
        setYears(r.years);
      })
      .catch((e) => {
        if (!cancelled) setError(e instanceof Error ? e.message : "failed");
      });
    return () => {
      cancelled = true;
    };
  }, [recent]);
  if (error) return <p className="error">{error}</p>;
  return (
    <div className="grid-list">
      {shown.map((y) => (
        <Link key={y.year} className="tile" to={`/library/years/${y.year}`}>
          <h3>{y.year}</h3>
          <p>
            {y.count} track{y.count === 1 ? "" : "s"}
          </p>
        </Link>
      ))}
    </div>
  );
}

export function YearDetail() {
  const { year } = useParams();
  const [tracks, setTracks] = useState<CatalogTrack[]>([]);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    const y = Number(year);
    if (!y) return;
    void api
      .listTracksByYear(y)
      .then((r) => setTracks(r.tracks))
      .catch((e) => setError(e instanceof Error ? e.message : "failed"));
  }, [year]);
  if (error) return <p className="error">{error}</p>;
  return (
    <div>
      <h2 style={{ fontFamily: "var(--font-display)", fontWeight: 400 }}>Released {year}</h2>
      <TrackTable tracks={tracks} />
    </div>
  );
}

export function TrackDetailPage() {
  const { id } = useParams();
  const [track, setTrack] = useState<CatalogTrack | null>(null);
  const [neighbors, setNeighbors] = useState<NeighborTrack[]>([]);
  const [neighborsLoading, setNeighborsLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { startRadio } = usePlayer();
  useEffect(() => {
    const n = Number(id);
    if (!n) return;
    setTrack(null);
    setNeighbors([]);
    setError(null);
    void api
      .getTrack(n)
      .then(setTrack)
      .catch((e) => setError(e instanceof Error ? e.message : "failed"));
  }, [id]);
  useEffect(() => {
    const n = Number(id);
    if (!n) return;
    const ac = new AbortController();
    setNeighborsLoading(true);
    void api
      .getTrackNeighbors(n, 12, ac.signal)
      .then((res) => {
        setNeighbors(res.neighbors ?? []);
      })
      .catch((e) => {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setNeighbors([]);
      })
      .finally(() => {
        if (!ac.signal.aborted) setNeighborsLoading(false);
      });
    return () => {
      ac.abort();
    };
  }, [id]);
  if (error) return <p className="error">{error}</p>;
  if (!track) return <p className="muted">Loading…</p>;

  const emptyNeighbors =
    !neighborsLoading && neighbors.length === 0;

  return (
    <div>
      <div className="detail-hero">
        {track.cover_url ? (
          <img className="cover" src={track.cover_url} alt="" />
        ) : (
          <div className="cover cover-fallback">LT</div>
        )}
        <div>
          <h2 style={{ fontFamily: "var(--font-display)", fontWeight: 400, margin: 0 }}>
            {track.title}
          </h2>
          <p className="muted">
            <MetaLink to={track.artist_id ? `/library/artists/${track.artist_id}` : undefined}>
              {track.artist}
            </MetaLink>
            {" · "}
            <MetaLink to={track.album_id ? `/library/albums/${track.album_id}` : undefined}>
              {track.album}
            </MetaLink>
            {track.year ? (
              <>
                {" · "}
                <MetaLink to={`/library/years/${track.year}`}>{track.year}</MetaLink>
              </>
            ) : null}
          </p>
          {track.genres ? <p className="muted">{track.genres}</p> : null}
          <div className="toolbar" style={{ marginTop: "0.75rem" }}>
            <button type="button" className="btn" onClick={() => void startRadio(track.id)}>
              Create radio station
            </button>
          </div>
        </div>
      </div>
      <TrackTable
        tracks={[track]}
        showArtist={false}
        showAlbum={false}
        showYear={false}
      />

      <section className="neighbors-section" aria-labelledby="neighbors-heading">
        <h3 id="neighbors-heading" className="neighbors-heading">
          Acoustic neighbors
        </h3>
        {neighborsLoading ? (
          <p className="muted">Loading neighbors…</p>
        ) : emptyNeighbors ? (
          <p className="muted">Acoustic identity not ready for this track.</p>
        ) : (
          <>
            <NeighborMindMap seed={track} neighbors={neighbors} />
            <TrackTable
              tracks={neighbors}
              showCover
              renderTrailing={(t) => {
                const score = (t as NeighborTrack).score;
                if (typeof score !== "number") return null;
                return (
                  <span className="neighbor-score" title="Cosine similarity">
                    {Math.round(Math.max(0, Math.min(1, score)) * 100)}%
                  </span>
                );
              }}
            />
          </>
        )}
      </section>
    </div>
  );
}
