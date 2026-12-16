/*
 * Copyright (C) 2026 martinsah
 * SPDX-License-Identifier: GPL-3.0-only
 * Author: martinsah
 * Date: 2026-07-17
 * Last-modified: 2026-12-15
 */

import { useState } from "react";
import { Link } from "react-router-dom";
import type { CatalogTrack, QueueTrack } from "../api/types";
import { TrackTable, type TrackTableRow } from "../components/TrackTable";
import { usePlayer } from "../player/PlayerContext";

type TimelineZone = "past" | "now" | "next";

type TimelineRow = TrackTableRow & {
  zone: TimelineZone;
  /** 0 = darkest, 1 = lightest within the zone's gradient. */
  fade: number;
};

function asTableRow(track: CatalogTrack | QueueTrack): TrackTableRow {
  const q = track as QueueTrack;
  return {
    ...track,
    id: track.id,
    feedback: q.feedback ?? track.feedback,
    play_count: q.play_count ?? track.play_count,
  };
}

/** Map index within a zone to a 0..1 fade (0 darkest → 1 lightest). */
function fadeAt(index: number, count: number, lightestFirst: boolean): number {
  if (count <= 1) return 1;
  const t = index / (count - 1);
  return lightestFirst ? 1 - t : t;
}

function buildTimelineRows(
  historyTracks: QueueTrack[],
  queueTracks: QueueTrack[],
  currentAsTrack: QueueTrack | null,
): TimelineRow[] {
  const pastCount = historyTracks.length;
  const nextCount = queueTracks.length;
  const rows: TimelineRow[] = [];

  // History is oldest → newest; lightest = most recently played (end of list).
  historyTracks.forEach((t, i) => {
    rows.push({
      ...asTableRow(t),
      zone: "past",
      fade: fadeAt(i, pastCount, false),
    });
  });

  if (currentAsTrack) {
    rows.push({
      ...asTableRow(currentAsTrack),
      zone: "now",
      fade: 1,
    });
  }

  // Queue is next-up first; lightest = next track (start of list).
  queueTracks.forEach((t, i) => {
    rows.push({
      ...asTableRow(t),
      zone: "next",
      fade: fadeAt(i, nextCount, true),
    });
  });

  return rows;
}

export function ListenPage() {
  const {
    status,
    nowTrack,
    historyTracks,
    queueTracks,
    error,
    trackFeedback,
    removeFromQueue,
    feedback,
  } = usePlayer();
  const [localError, setLocalError] = useState<string | null>(null);

  const sessionActive = status && status.status !== "stopped";
  const trackId = nowTrack?.id ?? status?.now_playing?.track_id;
  const artistId = nowTrack?.artist_id;
  const albumId = nowTrack?.album_id;
  const seedIds = status?.seed_track_ids?.length
    ? status.seed_track_ids
    : status?.seed_track_id
      ? [status.seed_track_id]
      : [];
  const isRadio = (status?.kind ?? "radio") !== "album";
  const currentAsTrack: QueueTrack | null = nowTrack
    ? {
        ...nowTrack,
        feedback: trackFeedback ?? status?.now_playing?.feedback ?? nowTrack.feedback,
        play_count: status?.now_playing?.play_count ?? nowTrack.play_count,
      }
    : trackId
      ? {
          id: trackId,
          title: `Track #${trackId}`,
          artist: "",
          album: "",
          feedback: trackFeedback ?? status?.now_playing?.feedback,
          play_count: status?.now_playing?.play_count,
        }
      : null;

  const timelineRows = buildTimelineRows(historyTracks, queueTracks, currentAsTrack);

  const onFeedback = (id: number, signal: "like" | "dislike" | "clear") => {
    setLocalError(null);
    void feedback(signal, id).catch((err) => {
      setLocalError(err instanceof Error ? err.message : "failed");
    });
  };

  return (
    <section>
      <h1 className="page-title page-title-sm">Now Playing</h1>

      {(localError || error) && <p className="error">{localError || error}</p>}

      {sessionActive ? (
        <div className="listen-now">
          <div className="np-header">
            {nowTrack?.cover_url ? (
              <img className="np-cover" src={nowTrack.cover_url} alt="" />
            ) : (
              <div className="np-cover np-cover-fallback" aria-hidden>
                LT
              </div>
            )}
            <div className="np-meta">
              <div className="np-label">Now playing</div>
              <h2 className="np-title">
                {trackId ? (
                  <Link className="fp-link" to={`/library/tracks/${trackId}`}>
                    {nowTrack?.title || `Track #${trackId}`}
                  </Link>
                ) : (
                  "…"
                )}
              </h2>
              <p className="np-links">
                {artistId ? (
                  <Link className="fp-link" to={`/library/artists/${artistId}`}>
                    {nowTrack?.artist || "Artist"}
                  </Link>
                ) : (
                  <span>{nowTrack?.artist || "Loading…"}</span>
                )}
                {nowTrack?.album ? (
                  <>
                    <span className="muted"> · </span>
                    {albumId ? (
                      <Link className="fp-link" to={`/library/albums/${albumId}`}>
                        {nowTrack.album}
                      </Link>
                    ) : (
                      <span>{nowTrack.album}</span>
                    )}
                  </>
                ) : null}
              </p>
              {isRadio && seedIds.length > 0 ? (
                <p className="np-seeds muted">
                  Seeds: {seedIds.length}
                  {seedIds.length > 1 ? " (centroid blend)" : ""}
                </p>
              ) : null}
              {!isRadio && status?.continue_radio ? (
                <p className="np-seeds muted">Radio continues after the album</p>
              ) : null}
            </div>
          </div>

          <div className="session-timeline">
            {timelineRows.length === 0 ? (
              <p className="muted">No upcoming tracks yet — affinity will fill the queue.</p>
            ) : (
              <TrackTable
                className="session-timeline-table"
                tracks={timelineRows}
                rowClassName={(t) => {
                  const zone = (t as TimelineRow).zone;
                  if (zone === "past") return "track-table-row-past";
                  if (zone === "now") return "track-table-row-now";
                  return "track-table-row-next";
                }}
                rowStyle={(t) => {
                  const row = t as TimelineRow;
                  if (row.zone === "now") return undefined;
                  return { ["--timeline-fade" as string]: String(row.fade) };
                }}
                renderTitleBadge={(t) =>
                  (t as TimelineRow).zone === "now" ? (
                    <span className="queue-badge">Playing</span>
                  ) : null
                }
                onFeedback={onFeedback}
                renderTrailing={(t) => {
                  if ((t as TimelineRow).zone !== "next") return null;
                  return (
                    <button
                      type="button"
                      className="queue-remove-btn"
                      aria-label={`Remove ${t.title} from up next`}
                      title="Remove from up next"
                      onClick={() => {
                        setLocalError(null);
                        void removeFromQueue(t.id).catch((err) => {
                          setLocalError(err instanceof Error ? err.message : "failed");
                        });
                      }}
                    >
                      ×
                    </button>
                  );
                }}
              />
            )}
          </div>
        </div>
      ) : (
        <p className="muted">
          No active station. Start one from <Link to="/radio">Radio</Link>.
        </p>
      )}
    </section>
  );
}
