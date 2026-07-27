/*
 * Copyright (C) 2026 martinsah
 * SPDX-License-Identifier: GPL-3.0-only
 * Author: martinsah
 * Date: 2026-07-21
 */

import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../api/client";
import type { UsageStats, UsageStatsNamed, UsageStatsScope } from "../api/types";
import { TrackTable } from "../components/TrackTable";

const WEEKDAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];

function formatListenTime(ms: number): string {
  if (!ms || ms < 0) return "0m";
  const totalMin = Math.round(ms / 60_000);
  const hours = Math.floor(totalMin / 60);
  const mins = totalMin % 60;
  if (hours <= 0) return `${mins}m`;
  if (mins === 0) return `${hours}h`;
  return `${hours}h ${mins}m`;
}

function BarChart({
  label,
  buckets,
  tick,
}: {
  label: string;
  buckets: { key: number; plays: number }[];
  tick: (n: number) => string;
}) {
  const max = Math.max(1, ...buckets.map((b) => b.plays));
  return (
    <div className="tile stats-chart-tile">
      <h3>{label}</h3>
      <div className="stats-bars" role="img" aria-label={label}>
        {buckets.map((b) => (
          <div key={b.key} className="stats-bar-col">
            <div
              className="stats-bar"
              style={{ height: `${Math.max(2, (b.plays / max) * 100)}%` }}
              title={`${tick(b.key)}: ${b.plays}`}
            />
            <span className="stats-bar-label muted">{tick(b.key)}</span>
          </div>
        ))}
      </div>
    </div>
  );
}

function NamedList({
  title,
  rows,
  hrefOf,
}: {
  title: string;
  rows: UsageStatsNamed[];
  hrefOf: (row: UsageStatsNamed) => string;
}) {
  return (
    <div className="tile">
      <h3>{title}</h3>
      {rows.length === 0 ? (
        <p className="muted">No plays yet.</p>
      ) : (
        <ol className="stats-named-list">
          {rows.map((row) => (
            <li key={row.id}>
              <Link to={hrefOf(row)} className="stats-named-link">
                {row.cover_url ? (
                  <img src={row.cover_url} alt="" className="stats-named-cover" />
                ) : (
                  <span className="stats-named-cover stats-named-cover-fallback" />
                )}
                <span className="stats-named-text">
                  <strong>{row.name}</strong>
                  {row.artist ? <span className="muted">{row.artist}</span> : null}
                </span>
                <span className="stats-named-plays muted">{row.plays}</span>
              </Link>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

function ScopeSection({ title, lead, scope }: { title: string; lead: string; scope: UsageStatsScope }) {
  const hourBuckets = (scope.by_hour ?? []).map((b) => ({ key: b.hour, plays: b.plays }));
  const weekdayBuckets = (scope.by_weekday ?? []).map((b) => ({ key: b.weekday, plays: b.plays }));
  const topTracks = (scope.top_tracks ?? []).map((t) => ({
    ...t,
    play_count: t.plays ?? t.play_count,
  }));

  return (
    <section className="stats-scope">
      <h2 className="stats-scope-title">{title}</h2>
      <p className="muted" style={{ marginTop: 0 }}>
        {lead}
      </p>

      <div className="settings-grid stats-summary-grid">
        <div className="tile">
          <h3>Plays</h3>
          <p className="stats-metric">{scope.plays.toLocaleString()}</p>
        </div>
        <div className="tile">
          <h3>Distinct tracks</h3>
          <p className="stats-metric">{scope.tracks.toLocaleString()}</p>
        </div>
        <div className="tile">
          <h3>Listen time</h3>
          <p className="stats-metric">{formatListenTime(scope.listen_ms_estimated)}</p>
          <p className="muted">Estimated from listened time or track length</p>
        </div>
        {scope.plays > 0 ? (
          <div className="tile">
            <h3>Skip rate</h3>
            <p className="stats-metric">{`${Math.round((scope.skip_rate ?? 0) * 100)}%`}</p>
            <p className="muted">{(scope.skipped ?? 0).toLocaleString()} skipped</p>
          </div>
        ) : null}
      </div>

      <div className="settings-grid" style={{ marginTop: "var(--space-4)" }}>
        <BarChart
          label="By hour of day"
          buckets={hourBuckets.length ? hourBuckets : Array.from({ length: 24 }, (_, i) => ({ key: i, plays: 0 }))}
          tick={(h) => (h % 3 === 0 ? String(h) : "")}
        />
        <BarChart
          label="By weekday"
          buckets={weekdayBuckets.length ? weekdayBuckets : WEEKDAYS.map((_, i) => ({ key: i, plays: 0 }))}
          tick={(d) => WEEKDAYS[d] ?? String(d)}
        />
      </div>

      <div className="settings-grid" style={{ marginTop: "var(--space-4)" }}>
        <NamedList
          title="Top artists"
          rows={scope.top_artists ?? []}
          hrefOf={(r) => `/library/artists/${r.id}`}
        />
        <NamedList
          title="Top albums"
          rows={scope.top_albums ?? []}
          hrefOf={(r) => `/library/albums/${r.id}`}
        />
      </div>

      <div className="tile" style={{ marginTop: "var(--space-4)", gridColumn: "1 / -1" }}>
        <h3>Top tracks</h3>
        <TrackTable tracks={topTracks} showCover showYear={false} />
      </div>

      {(scope.recent_tracks ?? []).length > 0 ? (
        <div className="tile" style={{ marginTop: "var(--space-4)" }}>
          <h3>Recently played (unique)</h3>
          <TrackTable
            tracks={(scope.recent_tracks ?? []).map((t) => ({
              ...t,
              play_count: t.plays ?? t.play_count,
            }))}
            showCover
            showYear={false}
          />
        </div>
      ) : null}
    </section>
  );
}

export function UsageStatsPage() {
  const [stats, setStats] = useState<UsageStats | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    void api
      .getUsageStats()
      .then((s) => {
        if (!cancelled) setStats(s);
      })
      .catch((e: unknown) => {
        if (!cancelled) setError(e instanceof Error ? e.message : "Failed to load stats");
      });
    return () => {
      cancelled = true;
    };
  }, []);

  return (
    <section>
      <p className="muted" style={{ marginBottom: "0.35rem" }}>
        <Link to="/about">About</Link>
        {" / "}
        Usage stats
      </p>
      <h1 className="page-title">Usage stats</h1>
      <p className="page-lead">Your listening history and library-wide aggregates from play events.</p>

      {error ? <p className="error">{error}</p> : null}
      {!stats && !error ? <p className="muted">Loading…</p> : null}

      {stats ? (
        <>
          <ScopeSection
            title="Your listening"
            lead="Plays attributed to your account."
            scope={stats.me}
          />
          <ScopeSection
            title="Library (all users)"
            lead="Combined playback across every signed-in listener on this server."
            scope={stats.library}
          />
        </>
      ) : null}
    </section>
  );
}
